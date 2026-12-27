package coordinators

import (
	"crypto/ed25519"
	"encoding/json"
	"testing"
	"time"

	"relay/core/policies"
	"relay/core/types"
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

func confirmedBy(rank string) types.Confirmer {
	return types.Confirmer{RSN: "Bane", ClanRank: rank, ClanProof: json.RawMessage(`{"roster":["Bane"]}`)}
}

func TestNotaryMintsAGrantOnOwnerConsent(t *testing.T) {
	notary, authority := testNotary(t)
	key := consumerKey(t)
	now := time.Now()

	id, result := notary.Open("varietyz", key)
	if !notary.Complete(id, "varietyz", confirmedBy("Owner"), now) {
		t.Fatal("an owner consent did not mint a grant")
	}

	claimed := <-result
	grant, ok := authority.Verify(claimed.Grant, now)
	if !ok || grant.ClanName != "varietyz" || string(grant.ConsumerKey) != string(key) {
		t.Fatalf("the minted grant did not match the claim: %+v", grant)
	}
	if claimed.Confirmer.RSN != "Bane" || claimed.Confirmer.ClanRank != "Owner" || string(claimed.Confirmer.ClanProof) != `{"roster":["Bane"]}` {
		t.Fatalf("the claim answer did not carry its confirmer: %+v", claimed.Confirmer)
	}
}

func TestNotaryRefusesAnIneligibleRank(t *testing.T) {
	notary, _ := testNotary(t)
	id, result := notary.Open("varietyz", consumerKey(t))

	if notary.Complete(id, "varietyz", confirmedBy("Member"), time.Now()) {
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

	if notary.Complete(id, "other-clan", confirmedBy("Owner"), time.Now()) {
		t.Fatal("a consent from another clan minted a grant")
	}
}

func TestNotaryRefusesAClaimOfNoClan(t *testing.T) {
	notary, _ := testNotary(t)
	id, _ := notary.Open("", consumerKey(t))

	if notary.Complete(id, "", confirmedBy("Owner"), time.Now()) {
		t.Fatal("an owner outside every clan minted a grant")
	}
}

func TestNotaryKeepsAClaimARefusedAnswerNamed(t *testing.T) {
	notary, _ := testNotary(t)
	id, result := notary.Open("varietyz", consumerKey(t))

	if notary.Complete(id, "other-clan", confirmedBy("Owner"), time.Now()) {
		t.Fatal("a consent from another clan minted a grant")
	}
	if notary.Complete(id, "varietyz", confirmedBy("Member"), time.Now()) {
		t.Fatal("a member rank minted a grant")
	}
	if !notary.Complete(id, "varietyz", confirmedBy("Owner"), time.Now()) {
		t.Fatal("a refused answer ended a claim that waited for its owner")
	}
	if claimed := <-result; claimed.Confirmer.ClanRank != "Owner" {
		t.Fatalf("the claim was answered by %+v, want the owner", claimed.Confirmer)
	}
}

func TestNotaryRefusesAnUnknownRequest(t *testing.T) {
	notary, _ := testNotary(t)
	if notary.Complete(999, "varietyz", confirmedBy("Owner"), time.Now()) {
		t.Fatal("an unknown request id minted a grant")
	}
}

func TestNotaryCompletesEachRequestOnce(t *testing.T) {
	notary, _ := testNotary(t)
	id, _ := notary.Open("varietyz", consumerKey(t))

	if !notary.Complete(id, "varietyz", confirmedBy("Deputy Owner"), time.Now()) {
		t.Fatal("a deputy owner consent did not mint a grant")
	}
	if notary.Complete(id, "varietyz", confirmedBy("Owner"), time.Now()) {
		t.Fatal("the same request minted a second grant")
	}
}
