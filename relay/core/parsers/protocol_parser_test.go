package parsers

import (
	"strings"
	"testing"
)

func TestAFieldDeclarationWithAnUnknownKeyOrTrailingTextIsRefused(t *testing.T) {
	const known = `{"schema":1,"events":{"level":{"summary":"s","fields":{"skill":{"type":"string","meaning":"m"}}}}}`
	if _, err := ParseFields([]byte(known)); err != nil {
		t.Fatalf("the clean declaration was refused: %v", err)
	}
	for _, broken := range []string{strings.Replace(known, "meaning", "meanning", 1), known + "{}", known + "]"} {
		if _, err := ParseFields([]byte(broken)); err == nil {
			t.Errorf("the declaration was read: %s", broken)
		}
	}
}
