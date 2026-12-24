package rules

import (
	"strings"
	"unicode/utf8"

	"relay/core/constants"
)

func FoldRSN(name string) string {
	lower := strings.ToLower(strings.ReplaceAll(name, "_", " "))
	return strings.Join(strings.Fields(lower), " ")
}

func IsRSN(name string) bool {
	folded := FoldRSN(name)
	return folded != "" && utf8.RuneCountInString(folded) <= constants.RSNLength
}
