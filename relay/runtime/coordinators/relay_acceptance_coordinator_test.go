package coordinators

import (
	"testing"
	"time"

	"relay/core/types"
	"relay/runtime/adapters"
	"relay/runtime/fixtures"
)

func TestTheNextRelayServesWhereTheFormerOneEndsAtTheLastStep(t *testing.T) {
	bounds := Bounds{Asked: time.Second, Proved: time.Second, Rested: time.Second, Answered: 2 * time.Second}
	for name, last := range map[string]struct {
		end   func(*adapters.Passage) error
		takes bool
	}{
		"its process ends": {end: (*adapters.Passage).Close, takes: true},
		"it goes on": {end: func(p *adapters.Passage) error {
			return p.Send(types.RelayPart{Kind: types.PartStay}, nil, time.Second)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			listener := fixtures.Listener(t)
			defer func() { _ = listener.Close() }()
			givingEnd, takingEnd := fixtures.Passages(t)
			go func() {
				_, _, _ = givingEnd.Receive(time.Second)
				file, err := listener.File()
				if err != nil {
					return
				}
				_ = givingEnd.Send(types.RelayPart{Kind: types.PartListener}, file, time.Second)
				_ = file.Close()
				_ = givingEnd.Send(types.RelayPart{Kind: types.PartWhole}, nil, time.Second)
				_, _, _ = givingEnd.Receive(time.Second)
				_ = last.end(givingEnd)
			}()
			_, err := Taker{Bounds: bounds}.Take(takingEnd)
			if (err == nil) != last.takes {
				t.Fatalf("the next relay serves: %v", err)
			}
		})
	}
}
