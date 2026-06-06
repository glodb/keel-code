package jsonmodels

// ChatPayload is sent by clients on the "chat" socket event.
type ChatPayload struct {
	RoomID  string `json:"roomId"`
	Message string `json:"message"`
}

// JoinRoomPayload is sent by clients on the "joinRoom" socket event.
type JoinRoomPayload struct {
	RoomID string `json:"roomId"`
}

// IdentifyPayload lets a client set a stable user id after connecting.
type IdentifyPayload struct {
	UserID string `json:"userId"`
}
