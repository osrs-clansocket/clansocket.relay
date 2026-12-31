package listeners

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"time"

	"github.com/coder/websocket"

	"relay/core/constants"
	"relay/core/policies"
	"relay/runtime/readers"
)

const nonceSize = 32

func (l *ConsumerListener) authenticate(ctx context.Context, s *stream, clan string) (policies.Grant, string, bool) {
	timer := time.AfterFunc(l.cfg.AuthTimeout, func() {
		l.failed(s)
		s.closing.Mark(constants.CauseAuthTimeout)
		_ = s.conn.Close(constants.CloseAuthTimeout, "auth timeout")
	})
	defer timer.Stop()

	var auth struct {
		Type  string `json:"type"`
		Grant string `json:"grant"`
	}
	if !l.readJSON(ctx, s, &auth) || auth.Type != constants.TypeAuth {
		return policies.Grant{}, "", l.deny(ctx, s, constants.AuthFailAuthExpected)
	}

	grant, grantID, ok := readers.AdmitGrant(l.authority, l.revocations, auth.Grant, clan, time.Now())
	if !ok {
		return policies.Grant{}, "", l.deny(ctx, s, constants.AuthFailInvalidGrant)
	}

	nonce := newNonce()
	l.send(ctx, s, map[string]any{constants.FieldType: constants.TypeChallenge, constants.FieldNonce: nonce})

	var proof struct {
		Type      string `json:"type"`
		Signature string `json:"signature"`
	}
	if !l.readJSON(ctx, s, &proof) || proof.Type != constants.TypeProof {
		return policies.Grant{}, "", l.deny(ctx, s, constants.AuthFailProofExpected)
	}
	sig, err := base64.RawURLEncoding.Strict().DecodeString(proof.Signature)
	if err != nil || !policies.VerifyPossession(grant.ConsumerKey, []byte(nonce), sig) {
		return policies.Grant{}, "", l.deny(ctx, s, constants.AuthFailInvalidProof)
	}

	if !timer.Stop() {
		return policies.Grant{}, "", false
	}
	s.freed()
	l.send(ctx, s, map[string]any{constants.FieldType: constants.TypeAuthOK})
	return grant, grantID, true
}

func (l *ConsumerListener) deny(ctx context.Context, s *stream, reason string) bool {
	l.failed(s)
	s.closing.Mark(constants.CauseAuthFailed)
	l.counters.AuthFailed(reason)
	l.send(ctx, s, map[string]any{constants.FieldType: constants.TypeAuthFail, constants.FieldReason: reason})
	_ = s.conn.Close(websocket.StatusPolicyViolation, "auth failed")
	return false
}

func newNonce() string {
	b := make([]byte, nonceSize)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}
