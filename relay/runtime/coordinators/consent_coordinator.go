package coordinators

import (
	"context"
	"time"
)

type Outcome int

const (
	Answered Outcome = iota
	TimedOut
	Gone
)

func Await[T any](ctx context.Context, result <-chan T, wait time.Duration, withdraw func()) (T, Outcome) {
	var none T
	select {
	case answer := <-result:
		return answer, Answered
	case <-time.After(wait):
		withdraw()
		return none, TimedOut
	case <-ctx.Done():
		withdraw()
		return none, Gone
	}
}
