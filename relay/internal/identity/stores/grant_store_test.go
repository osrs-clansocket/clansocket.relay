package stores

import (
	"testing"
	"time"
)

func TestRevokedGrantStaysRevokedUntilItsExpiry(t *testing.T) {
	revocations := NewRevocations()
	now := time.Now()
	revocations.Revoke("grant-1", now.Add(time.Minute).UnixMilli(), now)

	if !revocations.Revoked("grant-1", now) {
		t.Fatal("a revoked grant was not refused before its expiry")
	}
	if revocations.Revoked("grant-2", now) {
		t.Fatal("a grant that was never revoked was refused")
	}
	if revocations.Revoked("grant-1", now.Add(2*time.Minute)) || revocations.Count() != 0 {
		t.Fatal("a revocation outlived the grant's own expiry")
	}
}
