package policies

import "testing"

func TestEligibleRanks(t *testing.T) {
	eligible := []string{"Owner", "Deputy Owner", "owner", "DEPUTY OWNER", "  Owner  "}
	for _, r := range eligible {
		if !RankEligible(r) {
			t.Errorf("rank %q refused, want eligible", r)
		}
	}

	// Every other in-game clan rank is an ordinary member as far as authority
	// goes. A clan's own titles are decoration; only these two carry authority.
	refused := []string{"", " ", "Administrator", "Moderator", "Member", "General", "Captain", "Recruit"}
	for _, r := range refused {
		if RankEligible(r) {
			t.Errorf("rank %q accepted, want refused", r)
		}
	}
}

func TestMayAuthorizeRequiresBothConditions(t *testing.T) {
	cases := []struct {
		name string
		auth Authority
		clan string
		want bool
	}{
		{"owner of the clan", Authority{"clan-1", "Owner"}, "clan-1", true},
		{"deputy of the clan", Authority{"clan-1", "Deputy Owner"}, "clan-1", true},
		{"owner of another clan", Authority{"clan-2", "Owner"}, "clan-1", false},
		{"member of the clan", Authority{"clan-1", "Member"}, "clan-1", false},
		{"no rank", Authority{"clan-1", ""}, "clan-1", false},
		{"no clan on socket", Authority{"", "Owner"}, "clan-1", false},
		{"empty target clan", Authority{"clan-1", "Owner"}, "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.auth.MayAuthorize(tc.clan); got != tc.want {
				t.Fatalf("MayAuthorize = %v, want %v", got, tc.want)
			}
		})
	}
}

// An Owner of clan A must never authorize against clan B. This is the condition
// that stops a ranked member of any clan acting on every clan.
func TestRankAloneIsNotEnough(t *testing.T) {
	a := Authority{SocketClanID: "clan-a", ClanRank: "Owner"}
	if a.MayAuthorize("clan-b") {
		t.Fatal("an Owner of one clan authorized against another")
	}
}
