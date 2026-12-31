package policies

import (
	"crypto/ed25519"
	"testing"
	"time"
)

var fixedNow = time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

func testAuthority(t *testing.T) *GrantAuthority {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("could not generate a signing key: %v", err)
	}
	return NewGrantAuthority(priv)
}

func testConsumer(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("could not generate a consumer key: %v", err)
	}
	return pub, priv
}

func TestGrantRoundTrips(t *testing.T) {
	authority := testAuthority(t)
	consumerKey, _ := testConsumer(t)
	now := fixedNow

	grant := Grant{ClanName: "varietyz", ConsumerKey: consumerKey, IssuedAt: now.UnixMilli(), ExpiresAt: now.Add(time.Hour).UnixMilli()}
	token := authority.Sign(grant)

	got, ok := authority.Verify(token, now)
	if !ok {
		t.Fatal("a freshly signed grant did not verify")
	}
	if got.ClanName != "varietyz" || string(got.ConsumerKey) != string(consumerKey) {
		t.Fatalf("the grant did not round-trip: %+v", got)
	}
}

func TestTamperedGrantFails(t *testing.T) {
	authority := testAuthority(t)
	consumerKey, _ := testConsumer(t)
	now := fixedNow

	token := authority.Sign(Grant{ClanName: "varietyz", ConsumerKey: consumerKey, ExpiresAt: now.Add(time.Hour).UnixMilli()})

	swap := byte('A')
	if token[len(token)-1] == 'A' {
		swap = 'B'
	}
	tampered := token[:len(token)-1] + string(swap)
	if _, ok := authority.Verify(tampered, now); ok {
		t.Fatal("a tampered grant verified")
	}
}

func TestGrantFromAnotherAuthorityFails(t *testing.T) {
	issuer := testAuthority(t)
	other := testAuthority(t)
	consumerKey, _ := testConsumer(t)
	now := fixedNow

	token := issuer.Sign(Grant{ClanName: "varietyz", ConsumerKey: consumerKey, ExpiresAt: now.Add(time.Hour).UnixMilli()})
	if _, ok := other.Verify(token, now); ok {
		t.Fatal("a grant verified against a different authority's key")
	}
}

func TestExpiredGrantFails(t *testing.T) {
	authority := testAuthority(t)
	consumerKey, _ := testConsumer(t)
	now := fixedNow

	token := authority.Sign(Grant{ClanName: "varietyz", ConsumerKey: consumerKey, ExpiresAt: now.Add(-time.Second).UnixMilli()})
	if _, ok := authority.Verify(token, now); ok {
		t.Fatal("an expired grant verified")
	}
}

func TestPossessionProof(t *testing.T) {
	consumerKey, consumerPriv := testConsumer(t)
	nonce := []byte("a-server-issued-nonce")

	sig := ed25519.Sign(consumerPriv, nonce)
	if !VerifyPossession(consumerKey, nonce, sig) {
		t.Fatal("a valid possession proof was rejected")
	}

	otherKey, _ := testConsumer(t)
	if VerifyPossession(otherKey, nonce, sig) {
		t.Fatal("a possession proof verified against the wrong key")
	}
	if VerifyPossession(consumerKey, []byte("a-different-nonce"), sig) {
		t.Fatal("a possession proof verified against the wrong nonce")
	}
}

func TestSeedRoundTrips(t *testing.T) {
	if _, err := GrantAuthorityFromSeed("not-a-valid-seed"); err == nil {
		t.Fatal("an invalid seed was accepted")
	}
}
