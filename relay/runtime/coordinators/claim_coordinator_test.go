package coordinators

import (
	"crypto/ed25519"
	"encoding/json"
	"testing"
	"time"

	"relay/core/policies"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/fixtures"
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

func TestAPlayersOwnAnswerMintsAGrantForThatAccount(t *testing.T) {
	authority := fixtures.Authority(t)
	notary := NewNotary(authority, time.Hour)
	now := time.Now()
	id, result := notary.OpenPlayer("Some_One", "A Site", consumerKey(t))

	granted, ok := notary.CompletePlayer(id, types.Confirmer{RSN: "some one", AccountHash: "7"}, now)
	if !ok {
		t.Fatal("the named player's answer minted no grant")
	}
	token := (<-result).Grant
	grant, valid := authority.Verify(token, now)
	if !valid || grant.ClanName != rules.PlayerKey("7") {
		t.Fatalf("the grant names %q and is valid: %v", grant.ClanName, valid)
	}
	if granted.ID != policies.GrantID(token) || granted.RequestingName != "A Site" || granted.ExpiresAt != grant.ExpiresAt {
		t.Errorf("the plugin is told %+v of a grant that ends at %d", granted, grant.ExpiresAt)
	}
	if _, again := notary.CompletePlayer(id, types.Confirmer{RSN: "some one", AccountHash: "7"}, now); again {
		t.Error("the same request minted a second grant")
	}
}

func TestAPlayersClaimIsAnsweredByNobodyElse(t *testing.T) {
	notary, _ := testNotary(t)
	now := time.Now()
	id, result := notary.OpenPlayer("Bane", "A Site", consumerKey(t))

	for name, confirmer := range map[string]types.Confirmer{
		"another name":   {RSN: "Other", AccountHash: "8"},
		"no account":     {RSN: "Bane"},
		"no name at all": {AccountHash: "7"},
	} {
		if _, ok := notary.CompletePlayer(id, confirmer, now); ok {
			t.Errorf("%s answered the claim", name)
		}
	}
	for _, clan := range []string{"", "varietyz"} {
		if notary.Complete(id, clan, confirmedBy("Owner"), now) {
			t.Errorf("an owner of the clan %q answered a player's claim", clan)
		}
	}
	if len(result) != 0 {
		t.Fatal("the claim holds an answer")
	}
	if _, ok := notary.CompletePlayer(id, types.Confirmer{RSN: "Bane", AccountHash: "7"}, now); !ok {
		t.Error("a refused answer ended the claim for the player")
	}
}

func TestAPlayerCannotAnswerAClansClaim(t *testing.T) {
	notary, _ := testNotary(t)
	id, _ := notary.Open("varietyz", consumerKey(t))
	for _, rsn := range []string{"Bane", ""} {
		if _, ok := notary.CompletePlayer(id, types.Confirmer{RSN: rsn, AccountHash: "7"}, time.Now()); ok {
			t.Errorf("the player %q answered the claim of a clan", rsn)
		}
	}
}
