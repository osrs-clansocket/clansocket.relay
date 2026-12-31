package rules

import "strings"

const playerMark = "PLAYER"

func PlayerKey(accountHash string) string {
	if accountHash == "" {
		return ""
	}
	return playerMark + accountHash
}

func IsPlayerKey(key string) bool {
	return strings.HasPrefix(key, playerMark)
}
