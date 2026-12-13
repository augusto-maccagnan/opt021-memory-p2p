package network

import (
	"encoding/json"
	"fmt"
	"net"
	"time"

	"memory-p2p/internal/game"
	"memory-p2p/internal/protocol"
)

// ConnectToHost conecta um Peer comum ao Super-Peer.
func (p *Peer) ConnectToHost(hostAddr string) error {
	return p.connect(hostAddr, protocol.MsgJoin, protocol.JoinPayload{
		Name:    p.Name,
		TCPAddr: p.TCPAddr,
	})
}

// reconnectToNewHost conecta ao Super-Peer que foi eleito.
func (p *Peer) reconnectToNewHost(hostAddr string) error {
	return p.connect(hostAddr, protocol.MsgReconnect, nil)
}

// connect abre a conexão TCP, envia a primeira mensagem e começa a escutar o Host.
func (p *Peer) connect(addr, msgType string, payload any) error {
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.hostConn = conn
	p.mu.Unlock()

	msg, _ := protocol.NewMessage(msgType, p.ID, payload)
	if err := json.NewEncoder(conn).Encode(msg); err != nil {
		conn.Close()
		return err
	}

	go p.listenHost(conn)
	return nil
}

// listenHost lê atualizações enviadas pelo Super-Peer.
func (p *Peer) listenHost(conn net.Conn) {
	defer conn.Close()
	dec := json.NewDecoder(conn)

	for {
		var msg protocol.Message
		if err := dec.Decode(&msg); err != nil {
			p.mu.Lock()
			closed := p.closed
			p.mu.Unlock()
			if closed {
				return
			}
			fmt.Println("\n[FALHA] Conexão com o Host perdida!")
			p.handleHostFailure()
			return
		}

		switch msg.Type {
		case protocol.MsgStateSync:
			var st game.State
			if err := json.Unmarshal(msg.Payload, &st); err == nil {
				p.mu.Lock()
				p.state = &st
				p.show()
				p.mu.Unlock()
			}
		case protocol.MsgError:
			var errP protocol.ErrorPayload
			_ = json.Unmarshal(msg.Payload, &errP)
			p.showError(errP.Message)
		}
	}
}

// SendFlip envia a jogada (se Peer) ou processa direto (se Host).
func (p *Peer) SendFlip(index int) {
	p.mu.Lock()
	isHost, conn := p.IsHost, p.hostConn
	p.mu.Unlock()

	if isHost {
		p.ProcessFlip(p.ID, index)
		return
	}
	msg, _ := protocol.NewMessage(protocol.MsgFlipCard, p.ID, protocol.FlipCardPayload{CardIndex: index})
	if err := json.NewEncoder(conn).Encode(msg); err != nil {
		p.showError("Sem conexão com o Host.")
	}
}
