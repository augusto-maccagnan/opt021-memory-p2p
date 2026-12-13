package network

import (
	"encoding/json"
	"fmt"
	"net"

	"memory-p2p/internal/game"
	"memory-p2p/internal/protocol"
)

// StartServer abre a porta TCP em TODOS os peers (sejam Host ou não),
// garantindo que qualquer peer possa assumir como Super-Peer imediatamente.
func (p *Peer) StartServer() error {
	ln, err := net.Listen("tcp", p.TCPAddr)
	if err != nil {
		return err
	}

	p.mu.Lock()
	p.TCPAddr = ln.Addr().String()
	if p.IsHost && p.state != nil && len(p.state.Players) > 0 {
		p.state.Players[0].TCPAddr = p.TCPAddr
	}
	p.mu.Unlock()

	fmt.Printf("[REDE] Escutando TCP em %s...\n", p.TCPAddr)

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				p.mu.Lock()
				closed := p.closed
				p.mu.Unlock()
				if closed {
					return
				}
				continue
			}
			go p.handleClientConn(conn)
		}
	}()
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

// handleHostMessage processa mensagens recebidas de Peers conectados ao Super-Peer.
func (p *Peer) handleHostMessage(msg protocol.Message, conn net.Conn) {
	switch msg.Type {
	case protocol.MsgJoin:
		var jp protocol.JoinPayload
		_ = json.Unmarshal(msg.Payload, &jp)

		p.mu.Lock()
		if !p.IsHost {
			p.mu.Unlock()
			errMsg, _ := protocol.NewMessage(protocol.MsgError, p.ID, protocol.ErrorPayload{Message: "Este peer não é o Host da sala."})
			_ = json.NewEncoder(conn).Encode(errMsg)
			conn.Close()
			return
		}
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
		// Pode chegar antes deste peer perceber que o Host caiu. Nesse caso só
		// guarda a conexão, e o estado é enviado quando ele assumir como Host.
		p.mu.Lock()
		p.clients[msg.SenderID] = conn
		isHost := p.IsHost
		if isHost {
			p.state.LastEvent = fmt.Sprintf("Jogador reconectou ao novo Host (%s).", p.Name)
		}
		p.mu.Unlock()
		if isHost {
			p.broadcastState()
		}
	}
}

// broadcastState mostra o estado atual e envia para todos os Peers conectados.
func (p *Peer) broadcastState() {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.show()
	msg, _ := protocol.NewMessage(protocol.MsgStateSync, p.ID, p.state)
	for _, c := range p.clients {
		_ = json.NewEncoder(c).Encode(msg)
	}
}

// sendError envia uma mensagem de erro para o Peer que fez a jogada inválida.
func (p *Peer) sendError(targetID, text string) {
	if targetID == p.ID {
		p.showError(text)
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
	delete(p.clients, peerID)
	if !p.IsHost || p.closed {
		p.mu.Unlock()
		return
	}
	// Se saiu no meio da própria jogada, desvira a carta que ele tinha aberto
	if p.state.CurrentTurnPlayerID() == peerID && !p.resolving {
		p.state.UnflipQueue()
	}
	p.state.RemovePlayer(peerID)
	p.mu.Unlock()
	p.broadcastState()
}
