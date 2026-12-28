package coordinators

import (
	"testing"
	"time"

	"relay/core/policies"
	"relay/core/rules"
	"relay/core/types"
	"relay/runtime/fixtures"
)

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
