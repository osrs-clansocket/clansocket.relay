package coordinators

import (
	"crypto/ed25519"
	"testing"
	"time"

	"clansocket-go-app/internal/identity/policies"
)

func testNotary(t *testing.T) (*Notary, *policies.GrantAuthority) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("could not generate a signing key: %v", err)
	}
	authority := policies.NewGrantAuthority(priv)
	return NewNotary(authority, time.Hour), authority
}

func consumerKey(t *testing.T) ed25519.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("could not generate a consumer key: %v", err)
	}
	return pub
}

func TestNotaryMintsAGrantOnOwnerConsent(t *testing.T) {
	notary, authority := testNotary(t)
	key := consumerKey(t)
	now := time.Now()

	id, result := notary.Open("varietyz", key)
	if !notary.Complete(id, "varietyz", "Owner", now) {
		t.Fatal("an owner consent did not mint a grant")
	}

	grant, ok := authority.Verify(<-result, now)
	if !ok || grant.ClanName != "varietyz" || string(grant.ConsumerKey) != string(key) {
		t.Fatalf("the minted grant did not match the claim: %+v", grant)
	}
}

func TestNotaryRefusesAnIneligibleRank(t *testing.T) {
	notary, _ := testNotary(t)
	id, result := notary.Open("varietyz", consumerKey(t))

	if notary.Complete(id, "varietyz", "Member", time.Now()) {
		t.Fatal("a member rank minted a grant")
	}
	select {
	case <-result:
		t.Fatal("a grant was delivered for an ineligible rank")
	default:
	}
}

func TestNotaryRefusesAClanMismatch(t *testing.T) {
	notary, _ := testNotary(t)
	id, _ := notary.Open("varietyz", consumerKey(t))

	if notary.Complete(id, "other-clan", "Owner", time.Now()) {
		t.Fatal("a consent from another clan minted a grant")
	}
}

func TestNotaryRefusesAnUnknownRequest(t *testing.T) {
	notary, _ := testNotary(t)
	if notary.Complete(999, "varietyz", "Owner", time.Now()) {
		t.Fatal("an unknown request id minted a grant")
	}
}

func TestNotaryCompletesEachRequestOnce(t *testing.T) {
	notary, _ := testNotary(t)
	id, _ := notary.Open("varietyz", consumerKey(t))

	if !notary.Complete(id, "varietyz", "Deputy Owner", time.Now()) {
		t.Fatal("a deputy owner consent did not mint a grant")
	}
	if notary.Complete(id, "varietyz", "Owner", time.Now()) {
		t.Fatal("the same request minted a second grant")
	}
}
