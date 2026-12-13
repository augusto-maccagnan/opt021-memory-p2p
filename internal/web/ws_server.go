package web

import (
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"memory-p2p/internal/game"
	"memory-p2p/internal/network"
)

// Command é o que o navegador envia para o servidor local.
type Command struct {
	Action   string `json:"action"` // "scan", "create", "join", "start", "flip"
	Name     string `json:"name,omitempty"`
	HostAddr string `json:"host_addr,omitempty"`
	Index    int    `json:"index,omitempty"`
}

// Update é o que o servidor local envia para o navegador.
type Update struct {
	MyID  string              `json:"my_id,omitempty"`
	State *game.State         `json:"state,omitempty"`
	Rooms *[]network.RoomInfo `json:"rooms,omitempty"`
	Left  bool                `json:"left,omitempty"`
	Error string              `json:"error,omitempty"`
}

// Server liga a página HTML (por WebSocket) com o peer local.
type Server struct {
	upgrader websocket.Upgrader

	mu    sync.Mutex
	peer  *network.Peer
	conns map[*websocket.Conn]bool
	last  *Update
}

// NewServer cria um novo servidor WebSocket.
func NewServer() *Server {
	return &Server{
		conns: make(map[*websocket.Conn]bool),
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

// Start serve os arquivos da pasta web e o WebSocket em /ws.
func (s *Server) Start(port string) error {
	http.Handle("/", http.FileServer(http.Dir("web")))
	http.HandleFunc("/ws", s.handleWS)

	fmt.Printf("[WEB] Abra no navegador: http://localhost:%s\n", port)
	return http.ListenAndServe("127.0.0.1:"+port, nil)
}

// handleWS trata a conexão WebSocket com a página HTML.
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
		case "scan":
			go func() {
				rooms := network.ScanRooms(1500 * time.Millisecond)
				s.mu.Lock()
				_ = conn.WriteJSON(&Update{Rooms: &rooms})
				s.mu.Unlock()
			}()

		case "create":
			s.createRoom(cmd.Name)

		case "join":
			s.joinRoom(cmd.Name, cmd.HostAddr)

		case "start":
			if p := s.getPeer(); p != nil {
				p.StartGame()
			}
		case "leave":
			s.leaveRoom()
		case "flip":
			if p := s.getPeer(); p != nil {
				p.SendFlip(cmd.Index)
			}
		}
	}
}

// getPeer retorna o peer local, se houver.
func (s *Server) getPeer() *network.Peer {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.peer
}

// createRoom cria um Super-Peer local e envia o estado inicial para a página.
func (s *Server) createRoom(name string) {
	if name == "" {
		name = "Host"
	}
	lanIP := network.GetLocalLANIP()
	id := fmt.Sprintf("%s-%d", name, time.Now().UnixNano()%10000)
	p := network.NewPeer(id, name, lanIP+":0", true)
	p.OnState = s.SendState
	p.OnError = s.SendError

	if err := p.StartServer(); err != nil {
		s.SendError("Erro ao iniciar servidor TCP: " + err.Error())
		return
	}
	p.StartDiscoveryResponder()

	s.mu.Lock()
	s.peer = p
	s.mu.Unlock()

	p.ShowState()
}

// joinRoom conecta o peer local a um Super-Peer existente e envia o estado inicial para a página.
func (s *Server) joinRoom(name, hostAddr string) {
	if name == "" {
		name = "Jogador"
	}
	if hostAddr == "" {
		s.SendError("Informe o endereço da sala.")
		return
	}
	lanIP := network.GetLocalLANIP()
	id := fmt.Sprintf("%s-%d", name, time.Now().UnixNano()%10000)
	p := network.NewPeer(id, name, lanIP+":0", false)
	p.OnState = s.SendState
	p.OnError = s.SendError

	if err := p.StartServer(); err != nil {
		s.SendError("Erro ao iniciar porta TCP local: " + err.Error())
		return
	}

	s.mu.Lock()
	s.peer = p
	s.mu.Unlock()

	if err := p.ConnectToHost(hostAddr); err != nil {
		s.mu.Lock()
		s.peer = nil
		s.mu.Unlock()
		s.SendError("Não foi possível conectar em " + hostAddr + ": " + err.Error())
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
	st.Players = append([]game.Player{}, st.Players...)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.peer == nil {
		return
	}
	s.last = &Update{MyID: s.peer.ID, State: &st}
	s.send(s.last)
}

// SendError envia uma mensagem de erro para a página.
func (s *Server) SendError(text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	myID := ""
	if s.peer != nil {
		myID = s.peer.ID
	}
	s.send(&Update{MyID: myID, Error: text})
}

// send envia a mensagem para todos os clientes conectados.
func (s *Server) send(u *Update) {
	for conn := range s.conns {
		_ = conn.WriteJSON(u)
	}
}

// leaveRoom fecha a conexão com o peer local e envia um update para a página.
func (s *Server) leaveRoom() {
	s.mu.Lock()
	p := s.peer
	s.peer = nil
	s.last = nil
	s.mu.Unlock()

	if p != nil {
		p.Close()
	}

	s.mu.Lock()
	s.send(&Update{Left: true})
	s.mu.Unlock()
}
