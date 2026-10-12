package coordinators

import (
	"sync"

	"clansocket-go-app/internal/ingest/types"
)

type VerifyResult struct {
	RSN         string
	AccountHash string
}

type verification struct {
	clanName     string
	anyClan      bool
	requestedRSN string
	result       chan VerifyResult
}

type Verifier struct {
	mu      sync.Mutex
	pending map[int64]verification
	next    int64
}

func NewVerifier() *Verifier {
	return &Verifier{pending: make(map[int64]verification)}
}

func (v *Verifier) Open(clanName, requestedRSN string) (int64, <-chan VerifyResult) {
	return v.open(verification{clanName: clanName, requestedRSN: types.FoldRSN(requestedRSN)})
}

func (v *Verifier) OpenAnyClan(requestedRSN string) (int64, <-chan VerifyResult) {
	return v.open(verification{anyClan: true, requestedRSN: types.FoldRSN(requestedRSN)})
}

func (v *Verifier) open(pending verification) (int64, <-chan VerifyResult) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.next++
	id := v.next
	pending.result = make(chan VerifyResult, 1)
	v.pending[id] = pending
	return id, pending.result
}

func (v *Verifier) Cancel(id int64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.pending, id)
}

func (v *Verifier) Complete(id int64, respondingClan, rsn, accountHash string) bool {
	v.mu.Lock()
	c, ok := v.pending[id]
	if ok {
		delete(v.pending, id)
	}
	v.mu.Unlock()

	if !ok || (!c.anyClan && c.clanName != respondingClan) || types.FoldRSN(rsn) != c.requestedRSN {
		return false
	}

	c.result <- VerifyResult{RSN: rsn, AccountHash: accountHash}
	return true
}
