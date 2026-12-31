package state

import (
	"sync/atomic"

	"relay/core/constants"
)

type Closing struct {
	cause atomic.Pointer[constants.Cause]
}

func (c *Closing) Mark(cause constants.Cause) {
	c.cause.CompareAndSwap(nil, &cause)
}

func (c *Closing) Or(fallback constants.Cause) constants.Cause {
	if held := c.cause.Load(); held != nil {
		return *held
	}
	return fallback
}
