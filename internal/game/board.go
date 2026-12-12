package game

import "math/rand"

type Card struct {
	Index   int    `json:"index"`
	Value   string `json:"value"`
	Flipped bool   `json:"flipped"`
	Matched bool   `json:"matched"`
}

// InitBoard gera um tabuleiro 4x4 (8 pares de letras A-H) embaralhado e zera os pontos.
func (s *State) InitBoard() {
	symbols := []string{"A", "B", "C", "D", "E", "F", "G", "H"}
	deck := append(symbols, symbols...)

	rand.Shuffle(len(deck), func(i, j int) {
		deck[i], deck[j] = deck[j], deck[i]
	})

	s.Cards = make([]Card, len(deck))
	for i, sym := range deck {
		s.Cards[i] = Card{Index: i, Value: sym}
	}
	for i := range s.Players {
		s.Players[i].Score = 0
	}
	s.Status = StatusPlaying
	s.TurnIndex = 0
	s.FlippedQueue = nil
	s.LastEvent = "Partida iniciada!"
}

// UnflipQueue desvira as cartas do turno atual que não formaram par.
func (s *State) UnflipQueue() {
	for _, idx := range s.FlippedQueue {
		s.Cards[idx].Flipped = false
	}
	s.FlippedQueue = nil
}

// AllMatched verifica se todas as cartas foram encontradas (jogo concluído).
func (s *State) AllMatched() bool {
	for _, c := range s.Cards {
		if !c.Matched {
			return false
		}
	}
	return len(s.Cards) > 0
}
