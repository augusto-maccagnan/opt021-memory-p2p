package network

import (
	"encoding/json"
	"fmt"
	"net"
	"sync"
	"time"

	"memory-p2p/internal/game"
	"memory-p2p/internal/protocol"
)

type Peer struct {
	ID      string
	Name    string
	TCPAddr string
	IsHost  bool

	mu        sync.Mutex
	state     *game.State
	hostConn  net.Conn            // Usado se for Peer comum
	clients   map[string]net.Conn // Usado se for Super-Peer
	resolving bool                // Bloqueia jogadas durante o delay de 2s ao errar um par
}

// NewPeer cria uma nova instância de Peer, inicializando o estado do jogo se for Host.
func NewPeer(id, name, tcpAddr string, isHost bool) *Peer {
	p := &Peer{
		ID:      id,
		Name:    name,
		TCPAddr: tcpAddr,
		IsHost:  isHost,
		clients: make(map[string]net.Conn),
	}
	if isHost {
		p.state = game.NewState(game.Player{ID: id, Name: name, TCPAddr: tcpAddr})
	}
	return p
}

// StartServer abre a porta TCP em TODOS os peers (sejam Host ou não),
// garantindo que qualquer peer possa assumir como Super-Peer imediatamente.
func (p *Peer) StartServer() error {
	ln, err := net.Listen("tcp", p.TCPAddr)
	if err != nil {
		return err
	}
	fmt.Printf("[REDE] Escutando TCP em %s...\n", p.TCPAddr)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				continue
			}
			go p.handleClientConn(conn)
		}
	}()
	return nil
}

// ConnectToHost conecta um Peer comum ao Super-Peer.
func (p *Peer) ConnectToHost(hostAddr string) error {
	conn, err := net.Dial("tcp", hostAddr)
	if err != nil {
		return err
	}
	p.hostConn = conn

	// Envia mensagem de JOIN
	msg, _ := protocol.NewMessage(protocol.MsgJoin, p.ID, protocol.JoinPayload{
		Name:    p.Name,
		TCPAddr: p.TCPAddr,
	})
	if err := json.NewEncoder(conn).Encode(msg); err != nil {
		return err
	}

	go p.listenHost(conn)
	return nil
}

// handleClientConn lê mensagens de um peer conectado ao Super-Peer.
func (p *Peer) handleClientConn(conn net.Conn) {
	defer conn.Close()
	dec := json.NewDecoder(conn)
	var peerID string

	for {
		var msg protocol.Message
		if err := dec.Decode(&msg); err != nil {
			if peerID != "" {
				p.removePlayer(peerID)
			}
			return
		}
		peerID = msg.SenderID
		p.handleHostMessage(msg, conn)
	}
}

// listenHost lê atualizações enviadas pelo Super-Peer.
func (p *Peer) listenHost(conn net.Conn) {
	defer conn.Close()
	dec := json.NewDecoder(conn)

	for {
		var msg protocol.Message
		if err := dec.Decode(&msg); err != nil {
			fmt.Println("\n[FALHA] Conexão com o Super-Peer perdida! Iniciando eleição...")
			p.handleHostFailure()
			return
		}

		switch msg.Type {
		case protocol.MsgStateSync:
			var st game.State
			if err := json.Unmarshal(msg.Payload, &st); err == nil {
				p.mu.Lock()
				p.state = &st
				p.mu.Unlock()
				fmt.Print(st.RenderCLI(p.ID))
			}
		case protocol.MsgError:
			var errP protocol.ErrorPayload
			_ = json.Unmarshal(msg.Payload, &errP)
			fmt.Printf("\n[ERRO DO HOST] %s\n", errP.Message)
		}
	}
}

// handleHostMessage processa mensagens recebidas de Peers conectados ao Super-Peer.
func (p *Peer) handleHostMessage(msg protocol.Message, conn net.Conn) {
	switch msg.Type {
	case protocol.MsgJoin:
		var jp protocol.JoinPayload
		_ = json.Unmarshal(msg.Payload, &jp)

		p.mu.Lock()
		p.clients[msg.SenderID] = conn
		p.state.Players = append(p.state.Players, game.Player{
			ID:      msg.SenderID,
			Name:    jp.Name,
			TCPAddr: jp.TCPAddr,
		})
		p.state.LastEvent = fmt.Sprintf("%s entrou na sala.", jp.Name)
		p.mu.Unlock()

		p.broadcastState()

	case protocol.MsgFlipCard:
		var fp protocol.FlipCardPayload
		_ = json.Unmarshal(msg.Payload, &fp)
		p.ProcessFlip(msg.SenderID, fp.CardIndex)

	case protocol.MsgReconnect:
		p.mu.Lock()
		p.clients[msg.SenderID] = conn
		p.state.LastEvent = fmt.Sprintf("Peer %s reconectou ao novo Host.", msg.SenderID)
		p.mu.Unlock()
		p.broadcastState()
	}
}

// StartGame (chamado via CLI no Host) inicia a partida.
func (p *Peer) StartGame() {
	if !p.IsHost {
		fmt.Println("Apenas o Super-Peer (Host) pode iniciar a partida.")
		return
	}
	p.mu.Lock()
	p.state.InitBoard()
	p.mu.Unlock()
	p.broadcastState()
}

// SendFlip envia a jogada (se Peer) ou processa direto (se Host).
func (p *Peer) SendFlip(index int) {
	if p.IsHost {
		p.ProcessFlip(p.ID, index)
		return
	}
	msg, _ := protocol.NewMessage(protocol.MsgFlipCard, p.ID, protocol.FlipCardPayload{CardIndex: index})
	_ = json.NewEncoder(p.hostConn).Encode(msg)
}

// ProcessFlip valida turno, vira a carta e verifica pares (executa apenas no Super-Peer).
func (p *Peer) ProcessFlip(senderID string, idx int) {
	p.mu.Lock()
	if p.resolving || p.state.Status != game.StatusPlaying {
		p.mu.Unlock()
		return
	}
	if p.state.CurrentTurnPlayerID() != senderID {
		p.mu.Unlock()
		p.sendError(senderID, "Não é a sua vez!")
		return
	}
	if idx < 0 || idx >= len(p.state.Cards) || p.state.Cards[idx].Flipped || p.state.Cards[idx].Matched {
		p.mu.Unlock()
		p.sendError(senderID, "Carta inválida ou já virada.")
		return
	}

	p.state.Cards[idx].Flipped = true
	p.state.FlippedQueue = append(p.state.FlippedQueue, idx)
	p.state.LastEvent = fmt.Sprintf("Carta %02d virada (%s)", idx, p.state.Cards[idx].Value)

	// Se virou a segunda carta do turno, avalia o par
	if len(p.state.FlippedQueue) == 2 {
		i1, i2 := p.state.FlippedQueue[0], p.state.FlippedQueue[1]
		if p.state.Cards[i1].Value == p.state.Cards[i2].Value {
			p.state.Cards[i1].Matched = true
			p.state.Cards[i2].Matched = true
			p.state.Players[p.state.TurnIndex].Score++
			p.state.FlippedQueue = nil
			p.state.LastEvent = fmt.Sprintf("PAR ENCONTRADO (%s)! +1 ponto.", p.state.Cards[i1].Value)
			if p.state.AllMatched() {
				p.state.Status = game.StatusFinished
				p.state.LastEvent = "FIM DE JOGO!"
			}
			p.mu.Unlock()
			p.broadcastState()
			return
		}

		// Errou o par: mostra as duas cartas por 2s, depois desvira e passa a vez
		p.resolving = true
		p.state.LastEvent = "Não formou par! Desvirando em 2s..."
		p.mu.Unlock()
		p.broadcastState()

		go func(c1, c2 int) {
			time.Sleep(2 * time.Second)
			p.mu.Lock()
			p.state.Cards[c1].Flipped = false
			p.state.Cards[c2].Flipped = false
			p.state.FlippedQueue = nil
			p.state.NextTurn()
			p.state.LastEvent = fmt.Sprintf("Vez de %s.", p.state.Players[p.state.TurnIndex].Name)
			p.resolving = false
			p.mu.Unlock()
			p.broadcastState()
		}(i1, i2)
		return
	}

	p.mu.Unlock()
	p.broadcastState()
}

// broadcastState envia o estado atual do jogo para todos os Peers conectados (ou imprime no CLI se for Peer comum).
func (p *Peer) broadcastState() {
	p.mu.Lock()
	msg, _ := protocol.NewMessage(protocol.MsgStateSync, p.ID, p.state)
	cliView := p.state.RenderCLI(p.ID)
	conns := make([]net.Conn, 0, len(p.clients))
	for _, c := range p.clients {
		conns = append(conns, c)
	}
	p.mu.Unlock()

	fmt.Print(cliView)
	for _, c := range conns {
		_ = json.NewEncoder(c).Encode(msg)
	}
}

// sendError envia uma mensagem de erro para o Peer que cometeu um erro (ou imprime no CLI se for o próprio Peer).
func (p *Peer) sendError(targetID, text string) {
	if targetID == p.ID {
		fmt.Printf("\n[ERRO] %s\n", text)
		return
	}
	p.mu.Lock()
	conn, ok := p.clients[targetID]
	p.mu.Unlock()
	if ok {
		msg, _ := protocol.NewMessage(protocol.MsgError, p.ID, protocol.ErrorPayload{Message: text})
		_ = json.NewEncoder(conn).Encode(msg)
	}
}

// removePlayer remove um Peer desconectado do estado do jogo e notifica os demais Peers.
func (p *Peer) removePlayer(peerID string) {
	p.mu.Lock()
	if !p.IsHost {
		p.mu.Unlock()
		return
	}
	delete(p.clients, peerID)
	for i, pl := range p.state.Players {
		if pl.ID == peerID {
			p.state.Players = append(p.state.Players[:i], p.state.Players[i+1:]...)
			p.state.LastEvent = fmt.Sprintf("%s desconectou.", pl.Name)
			break
		}
	}
	if len(p.state.Players) > 0 {
		p.state.TurnIndex = p.state.TurnIndex % len(p.state.Players)
	}
	p.mu.Unlock()
	p.broadcastState()
}

// handleHostFailure executa a eleição determinística do próximo Super-Peer.
func (p *Peer) handleHostFailure() {
	p.mu.Lock()
	if p.state == nil {
		p.mu.Unlock()
		return
	}

	oldHostID := p.state.HostID

	// 1. Remove o Host antigo da lista de jogadores
	newPlayers := make([]game.Player, 0, len(p.state.Players))
	for _, pl := range p.state.Players {
		if pl.ID != oldHostID {
			newPlayers = append(newPlayers, pl)
		}
	}
	p.state.Players = newPlayers

	if len(p.state.Players) == 0 {
		p.mu.Unlock()
		return
	}

	// 2. Limpa cartas viradas pela metade para evitar deadlock no turno
	for _, idx := range p.state.FlippedQueue {
		if idx >= 0 && idx < len(p.state.Cards) && !p.state.Cards[idx].Matched {
			p.state.Cards[idx].Flipped = false
		}
	}
	p.state.FlippedQueue = nil
	p.state.TurnIndex = p.state.TurnIndex % len(p.state.Players)
	p.resolving = false

	// 3. Elege o primeiro jogador restante da lista
	newHost := p.state.Players[0]
	p.state.HostID = newHost.ID

	if newHost.ID == p.ID {
		// Este peer foi eleito o novo Super-Peer
		p.IsHost = true
		p.hostConn = nil
		p.clients = make(map[string]net.Conn)
		p.state.LastEvent = fmt.Sprintf("Host anterior caiu! %s assumiu como novo HOST.", p.Name)
		cliView := p.state.RenderCLI(p.ID)
		p.mu.Unlock()

		fmt.Printf("\n[ELEIÇÃO] Você (%s) foi eleito o novo Super-Peer!\n", p.Name)
		fmt.Print(cliView)
		return
	}

	p.mu.Unlock()

	// 4. Peers comuns reconectam ao novo Super-Peer (com pequenas tentativas)
	fmt.Printf("[ELEIÇÃO] Novo Super-Peer eleito: %s (%s). Reconectando...\n", newHost.Name, newHost.TCPAddr)
	for attempt := 1; attempt <= 5; attempt++ {
		time.Sleep(400 * time.Millisecond)
		if err := p.reconnectToNewHost(newHost.TCPAddr); err == nil {
			fmt.Println("[ELEIÇÃO] Reconectado ao novo Super-Peer com sucesso!")
			return
		}
	}
	fmt.Println("[ERRO] Não foi possível reconectar ao novo Super-Peer.")
}

func (p *Peer) reconnectToNewHost(hostAddr string) error {
	conn, err := net.Dial("tcp", hostAddr)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.hostConn = conn
	p.mu.Unlock()

	msg, _ := protocol.NewMessage(protocol.MsgReconnect, p.ID, nil)
	if err := json.NewEncoder(conn).Encode(msg); err != nil {
		conn.Close()
		return err
	}

	go p.listenHost(conn)
	return nil
}
