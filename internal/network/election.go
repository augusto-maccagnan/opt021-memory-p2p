package network

import (
	"fmt"
	"time"
)

// handleHostFailure executa a eleição do próximo Super-Peer.
// Todos os peers têm a mesma lista de jogadores (em ordem de entrada), então
// todos escolhem o mesmo novo Host: o primeiro da lista depois do que caiu.
func (p *Peer) handleHostFailure() {
	p.mu.Lock()
	if p.state == nil {
		p.mu.Unlock()
		p.showError("Não foi possível entrar na sala.")
		return
	}

	// 1. Remove o Host antigo e desvira as cartas abertas no turno
	p.state.UnflipQueue()
	p.state.RemovePlayer(p.state.HostID)

	// 2. Elege o primeiro jogador restante da lista
	newHost := p.state.Players[0]
	p.state.HostID = newHost.ID

	if newHost.ID == p.ID {
		p.IsHost = true
		p.state.LastEvent = fmt.Sprintf("Host anterior caiu! %s assumiu como novo HOST.", p.Name)
		p.mu.Unlock()

		fmt.Printf("[ELEIÇÃO] Você (%s) foi eleito o novo Host!\n", p.Name)
		p.StartDiscoveryResponder()
		p.broadcastState()
		go p.removeMissingPlayers()
		return
	}
	p.mu.Unlock()

	// 3. Os outros peers conectam no novo Host
	fmt.Printf("[ELEIÇÃO] Novo Host eleito: %s (%s). Reconectando...\n", newHost.Name, newHost.TCPAddr)
	for attempt := 1; attempt <= 3; attempt++ {
		if err := p.reconnectToNewHost(newHost.TCPAddr); err == nil {
			fmt.Println("[ELEIÇÃO] Reconectado ao novo Host!")
			return
		}
		time.Sleep(300 * time.Millisecond)
	}

	// 4. O eleito também caiu: repete a eleição sem ele
	fmt.Printf("[ELEIÇÃO] %s não respondeu. Elegendo o próximo...\n", newHost.Name)
	p.handleHostFailure()
}

// removeMissingPlayers roda no novo Host. Espera 5s e remove quem não
// reconectou, para o jogo não ficar parado na vez de alguém que já saiu.
func (p *Peer) removeMissingPlayers() {
	time.Sleep(5 * time.Second)

	p.mu.Lock()
	missing := []string{}
	for _, pl := range p.state.Players {
		if _, ok := p.clients[pl.ID]; !ok && pl.ID != p.ID {
			missing = append(missing, pl.ID)
		}
	}
	p.mu.Unlock()

	for _, id := range missing {
		p.removePlayer(id)
	}
}
