package parsers

import (
	"strings"
	"testing"
)

type parsing struct {
	known string
	key   string
	parse func([]byte) error
}

func parsingOf[T any](known, key string, parse func([]byte) (T, error)) parsing {
	return parsing{known, key, func(data []byte) error {
		_, err := parse(data)
		return err
	}}
}

func TestADeclarationWithAnUnknownKeyOrTrailingTextIsRefused(t *testing.T) {
	for _, c := range []parsing{
		parsingOf(`{"schema":1,"events":{"level":{"summary":"s","fields":{"skill":{"type":"string","meaning":"m"}}}}}`, "meaning", ParseFields),
		parsingOf(`{"lists":[{"list":"l","program":"p","words":[{"word":"w","text":"t"}]}]}`, "text", ParseVocabulary),
	} {
		if err := c.parse([]byte(c.known)); err != nil {
			t.Fatalf("the clean declaration was refused: %v", err)
		}
		misspelt := strings.Replace(c.known, `"`+c.key+`"`, `"`+c.key+`s"`, 1)
		for _, broken := range []string{misspelt, c.known + "{}", c.known + "]"} {
			if c.parse([]byte(broken)) == nil {
				t.Errorf("the declaration was read: %s", broken)
			}
		}
	}
}
