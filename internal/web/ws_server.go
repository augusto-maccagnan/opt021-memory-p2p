package web

import (
	"fmt"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"

	"memory-p2p/internal/game"
	"memory-p2p/internal/network"
)

// Command é o que o navegador envia para o peer.
type Command struct {
	Action string `json:"action"` // "start" ou "flip"
	Index  int    `json:"index"`
}

// Update é o que o peer envia para o navegador.
type Update struct {
	MyID  string      `json:"my_id"`
	State *game.State `json:"state,omitempty"`
	Error string      `json:"error,omitempty"`
}

// Server liga a página HTML (por WebSocket) com o peer local.
type Server struct {
	peer     *network.Peer
	upgrader websocket.Upgrader

	mu    sync.Mutex
	conns map[*websocket.Conn]bool
	last  *Update // Último estado, enviado quando a página é aberta
}

func NewServer(peer *network.Peer) *Server {
	return &Server{peer: peer, conns: make(map[*websocket.Conn]bool)}
}

// Start serve os arquivos da pasta web e o WebSocket em /ws.
func (s *Server) Start(port string) {
	http.Handle("/", http.FileServer(http.Dir("web")))
	http.HandleFunc("/ws", s.handleWS)

	fmt.Printf("[WEB] Abra no navegador: http://localhost:%s\n", port)
	go func() {
		if err := http.ListenAndServe("127.0.0.1:"+port, nil); err != nil {
			fmt.Println("[WEB] Erro ao iniciar a interface web:", err)
		}
	}()
}

// handleWS recebe os comandos do navegador e repassa para o peer.
func (s *Server) handleWS(w http.ResponseWriter, r *http.Request) {
	conn, err := s.upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	s.mu.Lock()
	s.conns[conn] = true
	if s.last != nil {
		_ = conn.WriteJSON(s.last)
	}
	s.mu.Unlock()

	for {
		var cmd Command
		if err := conn.ReadJSON(&cmd); err != nil {
			s.mu.Lock()
			delete(s.conns, conn)
			s.mu.Unlock()
			return
		}
		switch cmd.Action {
		case "start":
			s.peer.StartGame()
		case "flip":
			s.peer.SendFlip(cmd.Index)
		}
	}
}

// SendState envia o estado para a página, sem o valor das cartas fechadas.
func (s *Server) SendState(st game.State) {
	cards := make([]game.Card, len(st.Cards))
	copy(cards, st.Cards)
	for i := range cards {
		if !cards[i].Flipped && !cards[i].Matched {
			cards[i].Value = ""
		}
	}
	st.Cards = cards
	// Copia também os jogadores, porque o estado do peer continua mudando
	st.Players = append([]game.Player{}, st.Players...)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.last = &Update{MyID: s.peer.ID, State: &st}
	s.send(s.last)
}

// SendError envia uma mensagem de erro para a página.
func (s *Server) SendError(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.send(&Update{MyID: s.peer.ID, Error: text})
}

// send envia para todas as abas abertas. Deve ser chamada com o mutex travado.
func (s *Server) send(u *Update) {
	for conn := range s.conns {
		_ = conn.WriteJSON(u)
	}
}
