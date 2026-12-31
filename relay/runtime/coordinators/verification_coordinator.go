package coordinators

import (
	"relay/core/rules"
	"relay/runtime/registries"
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
	pending *registries.Pending[verification]
}

func NewVerifier() *Verifier {
	return &Verifier{pending: registries.NewPending[verification]()}
}

func (v *Verifier) Open(clanName, requestedRSN string) (int64, <-chan VerifyResult) {
	return v.open(verification{clanName: clanName, requestedRSN: rules.FoldRSN(requestedRSN)})
}

func (v *Verifier) OpenAnyClan(requestedRSN string) (int64, <-chan VerifyResult) {
	return v.open(verification{anyClan: true, requestedRSN: rules.FoldRSN(requestedRSN)})
}

func (v *Verifier) open(entry verification) (int64, <-chan VerifyResult) {
	entry.result = make(chan VerifyResult, 1)
	return v.pending.Open(entry), entry.result
}

func (v *Verifier) Cancel(id int64) {
	v.pending.Cancel(id)
}

func (v *Verifier) Complete(id int64, respondingClan, rsn, accountHash string) bool {
	c, ok := v.pending.Take(id, func(waiting verification) bool {
		return (waiting.anyClan || waiting.clanName == respondingClan) && rules.FoldRSN(rsn) == waiting.requestedRSN
	})
	if !ok {
		return false
	}

	c.result <- VerifyResult{RSN: rsn, AccountHash: accountHash}
	return true
}
