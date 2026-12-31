package constants

import "github.com/coder/websocket"

const (
	CloseAuthTimeout = websocket.StatusCode(4001)
	ClosePongTimeout = websocket.StatusInternalError
)
