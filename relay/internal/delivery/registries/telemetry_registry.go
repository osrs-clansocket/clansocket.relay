package registries

import (
	"encoding/json"
	"sync"

	"clansocket-go-app/internal/ingest/constants"
)

type Decision int

const (
	DecisionConfirmed Decision = iota + 1
	DecisionRejected
	DecisionGone
)

type DataRequestOpening struct {
	ClanID      string
	AccountHash string
	Switches    []string
	Snapshot    bool
}

type DataItem struct {
	Switch string          `json:"switch"`
	Event  string          `json:"event"`
	Data   json.RawMessage `json:"data"`
}

type DataAnswer struct {
	Items   []DataItem `json:"items"`
	Sent    []string   `json:"sent"`
	Missing []string   `json:"missing"`
	Gone    bool       `json:"-"`
}

type dataRequest struct {
	opening   DataRequestOpening
	wanted    map[string]bool
	decided   chan Decision
	done      chan struct{}
	answered  bool
	confirmed bool
	finished  bool
	gone      bool
	items     []DataItem
	sent      map[string]bool
	bytes     int
}

type DataRequests struct {
	mu        sync.Mutex
	maxBytes  int
	open      map[int64]*dataRequest
	byAccount map[string]int64
	next      int64
}

func NewDataRequests(maxBytes int) *DataRequests {
	return &DataRequests{maxBytes: maxBytes, open: make(map[int64]*dataRequest), byAccount: make(map[string]int64)}
}

func (d *DataRequests) Open(o DataRequestOpening) (int64, <-chan Decision, <-chan struct{}, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, busy := d.byAccount[o.AccountHash]; busy {
		return 0, nil, nil, false
	}
	d.next++
	r := &dataRequest{
		opening: o,
		wanted:  make(map[string]bool, len(o.Switches)),
		decided: make(chan Decision, 1),
		done:    make(chan struct{}),
		sent:    make(map[string]bool, len(o.Switches)),
	}
	for _, s := range o.Switches {
		r.wanted[s] = true
	}
	d.open[d.next] = r
	d.byAccount[o.AccountHash] = d.next
	return d.next, r.decided, r.done, true
}

func (d *DataRequests) Respond(id int64, clanID, accountHash, action string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	r, ok := d.addressed(id, clanID, accountHash)
	if !ok {
		return false
	}
	switch {
	case !r.confirmed && action == constants.ActionConfirm:
		r.confirmed = true
		r.decide(DecisionConfirmed)
	case !r.confirmed:
		r.decide(DecisionRejected)
	case action == constants.ActionStop:
		r.finish()
	default:
		return false
	}
	return true
}

func (d *DataRequests) Collect(id int64, clanID, accountHash, switchName string, event json.RawMessage) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	r, ok := d.addressed(id, clanID, accountHash)
	if !ok || !r.confirmed || r.finished || !r.wanted[switchName] {
		return false
	}
	if r.opening.Snapshot && r.sent[switchName] {
		return false
	}
	eventType, ok := eventTypeOf(event)
	if !ok {
		return false
	}
	if r.bytes+len(event) > d.maxBytes {
		r.finish()
		return false
	}
	r.bytes += len(event)
	r.items = append(r.items, DataItem{Switch: switchName, Event: eventType, Data: append(json.RawMessage(nil), event...)})
	r.sent[switchName] = true
	if r.opening.Snapshot && len(r.sent) == len(r.wanted) {
		r.finish()
	}
	return true
}

func (d *DataRequests) Gone(accountHash string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	id, ok := d.byAccount[accountHash]
	if !ok {
		return
	}
	r := d.open[id]
	r.gone = true
	if !r.confirmed {
		r.decide(DecisionGone)
		return
	}
	r.finish()
}

func (d *DataRequests) Close(id int64) DataAnswer {
	d.mu.Lock()
	defer d.mu.Unlock()
	r, ok := d.open[id]
	if !ok {
		return DataAnswer{}
	}
	delete(d.open, id)
	delete(d.byAccount, r.opening.AccountHash)

	answer := DataAnswer{Items: r.items, Sent: []string{}, Missing: []string{}, Gone: r.gone}
	if answer.Items == nil {
		answer.Items = []DataItem{}
	}
	for _, s := range r.opening.Switches {
		if r.sent[s] {
			answer.Sent = append(answer.Sent, s)
			continue
		}
		answer.Missing = append(answer.Missing, s)
	}
	return answer
}

func (d *DataRequests) addressed(id int64, clanID, accountHash string) (*dataRequest, bool) {
	r, ok := d.open[id]
	if !ok || r.opening.ClanID != clanID || r.opening.AccountHash != accountHash {
		return nil, false
	}
	return r, true
}

func (r *dataRequest) decide(decision Decision) {
	if r.answered {
		return
	}
	r.answered = true
	r.decided <- decision
}

func (r *dataRequest) finish() {
	if r.finished {
		return
	}
	r.finished = true
	close(r.done)
}

func eventTypeOf(event json.RawMessage) (string, bool) {
	var head struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(event, &head) != nil || head.Type == "" {
		return "", false
	}
	return head.Type, true
}
