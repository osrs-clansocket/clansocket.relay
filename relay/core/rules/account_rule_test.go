package rules

import "testing"

func TestAPlayersKeyIsNoClansKey(t *testing.T) {
	key := PlayerKey("7")
	if !IsPlayerKey(key) || key == PlayerKey("8") {
		t.Errorf("the key %q names no single player", key)
	}
	if PlayerKey("") != "" || IsPlayerKey("") {
		t.Error("a missing account has a key")
	}
	for _, clan := range []string{key, "PLAYER7", "player7", " Player 7 "} {
		if folded := FoldClan(clan); IsPlayerKey(folded) {
			t.Errorf("a clan named %q takes the key of a player: %q", clan, folded)
		}
	}
}
