package parsers

import (
	"slices"
	"strings"
	"testing"

	"relay/core/constants"
	"relay/core/declarations"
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

func TestTheRelayKnowsEachSwitchOfThePlugin(t *testing.T) {
	wire, err := ParseWire(declarations.Wire())
	if err != nil || len(wire.Switches) == 0 {
		t.Fatalf("the plugin wire declaration gives %d switches (%v)", len(wire.Switches), err)
	}
	var keys []string
	for _, s := range wire.Switches {
		keys = append(keys, s.Key)
	}
	known := slices.Sorted(slices.Values(constants.StreamSwitches))
	if !slices.Equal(known, slices.Sorted(slices.Values(keys))) {
		t.Errorf("the relay names %v and the plugin %v", constants.StreamSwitches, keys)
	}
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
