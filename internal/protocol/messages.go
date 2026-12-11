package protocol

import "encoding/json"

const (
	MsgJoin      = "JOIN"
	MsgReconnect = "RECONNECT" // Novo: peer reconectando ao novo Super-Peer
	MsgStartGame = "START_GAME"
	MsgFlipCard  = "FLIP_CARD"
	MsgStateSync = "STATE_SYNC"
	MsgError     = "ERROR"
)

// Message é o envelope padrão enviado como NDJSON (um JSON por linha) sobre TCP.
type Message struct {
	Type     string          `json:"type"`
	SenderID string          `json:"sender_id"`
	Payload  json.RawMessage `json:"payload,omitempty"`
}

type JoinPayload struct {
	Name    string `json:"name"`
	TCPAddr string `json:"tcp_addr"`
}

type FlipCardPayload struct {
	CardIndex int `json:"card_index"`
}

type ErrorPayload struct {
	Message string `json:"message"`
}

// NewMessage cria um envelope já serializando o payload.
func NewMessage(msgType, senderID string, payload any) (Message, error) {
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return Message{}, err
		}
		raw = b
	}
	return Message{
		Type:     msgType,
		SenderID: senderID,
		Payload:  raw,
	}, nil
}
