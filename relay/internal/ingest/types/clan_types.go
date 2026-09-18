package types

import "strings"

func FoldClan(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
