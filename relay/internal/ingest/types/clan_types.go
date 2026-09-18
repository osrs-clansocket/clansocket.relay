package types

import "strings"

func FoldClan(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func FoldRSN(name string) string {
	lower := strings.ToLower(strings.ReplaceAll(name, "_", " "))
	return strings.Join(strings.Fields(lower), " ")
}
