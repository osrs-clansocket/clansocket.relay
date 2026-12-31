package rules

import (
	"errors"
	"net"

	"github.com/coder/websocket"

	"relay/core/constants"
)

func PeerCause(err error) constants.Cause {
	if websocket.CloseStatus(err) != -1 || errors.Is(err, net.ErrClosed) {
		return constants.CauseClientClosed
	}
	return constants.CauseConnectionLost
}
