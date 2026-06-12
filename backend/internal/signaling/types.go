package signaling

import "encoding/json"

// Типы сообщений для сигналинга
const (
	TypeJoinRoom     = "join_room"
	TypeLeaveRoom    = "leave_room"
	TypeOffer        = "offer"
	TypeAnswer       = "answer"
	TypeICECandidate = "ice_candidate"
	TypeChatMessage  = "chat_message"
	TypeWebRTCOffer  = "webrtc_offer"
	TypeWebRTCICE    = "webrtc_ice"

	TypeWebRTCRenegotiateAnswer = "webrtc_renegotiate_answer"
	// Клиент применил первый webrtc_answer; SFU может делать вторую ренегоциацию
	TypeWebRTCAnswerApplied = "webrtc_answer_applied"
)

// Envelope — входящее сообщение от клиента (WebSocket)
type Envelope struct {
	Type    string          `json:"type"`
	RoomID  string          `json:"room_id"`
	From    string          `json:"from"`
	Target  string          `json:"target,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

// ServerPush — исходящее сообщение от сервера клиентам
type ServerPush struct {
	Type    string          `json:"type"`
	RoomID  string          `json:"room_id,omitempty"`
	From    string          `json:"from,omitempty"`
	Target  string          `json:"target,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}
