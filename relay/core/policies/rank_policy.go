package policies

import "strings"

var eligibleRanks = map[string]bool{
	"owner":        true,
	"deputy owner": true,
}

type Authority struct {
	SocketClanID string
	ClanRank     string
}

func (a Authority) MayAuthorize(clanID string) bool {
	if clanID == "" || a.SocketClanID != clanID {
		return false
	}
	return RankEligible(a.ClanRank)
}

func RankEligible(rank string) bool {
	return eligibleRanks[strings.ToLower(strings.TrimSpace(rank))]
}
