package game

import (
	"fmt"
	"strings"
)

const (
	StatusLobby    = "LOBBY"
	StatusPlaying  = "PLAYING"
	StatusFinished = "FINISHED"
)

type Player struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	TCPAddr string `json:"tcp_addr"`
	Score   int    `json:"score"`
}

type State struct {
	Status       string   `json:"status"`
	HostID       string   `json:"host_id"`
	Players      []Player `json:"players"`
	TurnIndex    int      `json:"turn_index"`
	Cards        []Card   `json:"cards"`
	FlippedQueue []int    `json:"flipped_queue"` // Índices das cartas viradas no turno atual (máx 2)
	LastEvent    string   `json:"last_event"`
}

func NewState(host Player) *State {
	return &State{
		Status:  StatusLobby,
		HostID:  host.ID,
		Players: []Player{host},
	}
}

// CurrentTurnPlayerID retorna o ID do jogador que deve jogar no turno atual.
func (s *State) CurrentTurnPlayerID() string {
	if len(s.Players) == 0 {
		return ""
	}
	return s.Players[s.TurnIndex%len(s.Players)].ID
}

// NextTurn avança para o próximo jogador na lista.
func (s *State) NextTurn() {
	if len(s.Players) > 0 {
		s.TurnIndex = (s.TurnIndex + 1) % len(s.Players)
	}
}

// RenderCLI imprime o estado atual do jogo de forma legível no terminal.
func (s *State) RenderCLI(localPeerID string) string {
	var sb strings.Builder
	sb.WriteString("\n================ JOGO DA MEMÓRIA P2P ================\n")
	sb.WriteString(fmt.Sprintf("Status: %s | Evento: %s\n", s.Status, s.LastEvent))

	sb.WriteString("Jogadores: ")
	for i, p := range s.Players {
		marker := ""
		if s.Status == StatusPlaying && i == s.TurnIndex {
			marker = "(*) "
		}
		role := ""
		if p.ID == s.HostID {
			role = "[HOST]"
		}
		sb.WriteString(fmt.Sprintf("%s%s%s: %d pts | ", marker, p.Name, role, p.Score))
	}
	sb.WriteString("\n\n")

	if len(s.Cards) > 0 {
		for i, c := range s.Cards {
			if c.Matched || c.Flipped {
				sb.WriteString(fmt.Sprintf("[%02d: %s ] ", c.Index, c.Value))
			} else {
				sb.WriteString(fmt.Sprintf("[%02d: ? ] ", c.Index))
			}
			if (i+1)%4 == 0 {
				sb.WriteString("\n")
			}
		}
	}

	if s.Status == StatusPlaying {
		if s.CurrentTurnPlayerID() == localPeerID {
			sb.WriteString("\n>> SUA VEZ! Digite: flip <indice>\n")
		} else {
			sb.WriteString(fmt.Sprintf("\n>> Aguardando jogada de %s...\n", s.Players[s.TurnIndex].Name))
		}
	}
	sb.WriteString("=====================================================\n")
	return sb.String()
}

// RemovePlayer tira um jogador da lista sem bagunçar a vez dos outros.
func (s *State) RemovePlayer(id string) {
	for i, p := range s.Players {
		if p.ID != id {
			continue
		}
		s.Players = append(s.Players[:i], s.Players[i+1:]...)
		if i < s.TurnIndex {
			s.TurnIndex--
		}
		if s.TurnIndex >= len(s.Players) {
			s.TurnIndex = 0
		}
		s.LastEvent = fmt.Sprintf("%s desconectou.", p.Name)
		return
	}
}
