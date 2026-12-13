package network

import (
	"fmt"
	"net"
	"sync"
	"time"

	"memory-p2p/internal/game"
)

type Peer struct {
	ID      string
	Name    string
	TCPAddr string
	IsHost  bool

	// Funções chamadas para atualizar a interface web
	OnState func(st game.State)
	OnError func(text string)

	mu            sync.Mutex
	state         *game.State
	ln            net.Listener        // Servidor TCP local
	discoveryConn *net.UDPConn        // Socket UDP de descoberta (Host)
	hostConn      net.Conn            // Usado se for Peer comum
	clients       map[string]net.Conn // Usado se for Super-Peer
	resolving     bool                // Bloqueia jogadas durante o delay de 2s ao errar um par
	closed        bool                // Indica saída voluntária da sala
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
		p.state.LastEvent = "Sala criada."
	}
	return p
}

// ShowState mostra o estado atual no terminal e na interface web.
func (p *Peer) ShowState() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.show()
}

// show faz o trabalho do ShowState. Deve ser chamada com o mutex travado.
func (p *Peer) show() {
	fmt.Print(p.state.RenderCLI(p.ID))
	p.OnState(*p.state)
}

// showError mostra um erro no terminal e na interface web.
func (p *Peer) showError(text string) {
	fmt.Printf("\n[ERRO] %s\n", text)
	p.OnError(text)
}

// StartGame inicia a partida (apenas o Host pode).
func (p *Peer) StartGame() {
	p.mu.Lock()
	if !p.IsHost {
		p.mu.Unlock()
		p.showError("Apenas o Host pode iniciar a partida.")
		return
	}
	if p.state.Status == game.StatusPlaying {
		p.mu.Unlock()
		p.showError("A partida já está em andamento.")
		return
	}
	p.state.InitBoard()
	p.mu.Unlock()
	p.broadcastState()
}

// ProcessFlip valida turno, vira a carta e verifica pares (executa apenas no Super-Peer).
func (p *Peer) ProcessFlip(senderID string, idx int) {
	p.mu.Lock()
	if !p.IsHost || p.resolving || p.state.Status != game.StatusPlaying {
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
		} else {
			// Errou o par: mostra as duas cartas por 2s, depois desvira e passa a vez
			p.resolving = true
			p.state.LastEvent = "Não formou par! Desvirando em 2s..."
			go p.finishWrongPair(senderID)
		}
	}

	p.mu.Unlock()
	p.broadcastState()
}

// finishWrongPair espera 2s, desvira as cartas e passa a vez.
func (p *Peer) finishWrongPair(playerID string) {
	time.Sleep(2 * time.Second)

	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.state.UnflipQueue()
	// Se o jogador saiu durante a espera, a vez já passou para o próximo
	if p.state.CurrentTurnPlayerID() == playerID {
		p.state.NextTurn()
	}
	p.state.LastEvent = fmt.Sprintf("Vez de %s.", p.state.Players[p.state.TurnIndex].Name)
	p.resolving = false
	p.mu.Unlock()
	p.broadcastState()
}

// Close encerra as conexões TCP/UDP do peer para sair da sala de forma limpa.
func (p *Peer) Close() {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return
	}
	p.closed = true
	ln := p.ln
	hostConn := p.hostConn
	discConn := p.discoveryConn
	clients := p.clients
	p.clients = make(map[string]net.Conn)
	p.mu.Unlock()

	if ln != nil {
		ln.Close()
	}
	if hostConn != nil {
		hostConn.Close()
	}
	if discConn != nil {
		discConn.Close()
	}
	for _, c := range clients {
		c.Close()
	}
}
