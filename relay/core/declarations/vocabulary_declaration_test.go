package declarations_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"relay/core/declarations"
	"relay/core/parsers"
	"relay/core/types"
)

type emittedList struct {
	list   string
	file   string
	prefix string
}

var relayEmittedLists = []emittedList{
	{"close", "../constants/cause_constants.go", "Cause"},
	{"outcome", "../rules/outcome_rule.go", "Outcome"},
	{"reason", "../predicates/session_predicate.go", "Reason"},
	{"event", "../../runtime/counters/batch_counter.go", "OtherEventType"},
}

func stringConstants(t *testing.T, file, prefix string) []string {
	t.Helper()
	tree, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
	if err != nil {
		t.Fatalf("%s does not parse: %v", file, err)
	}
	var found []string
	for _, declaration := range tree.Decls {
		group, ok := declaration.(*ast.GenDecl)
		if !ok || group.Tok != token.CONST {
			continue
		}
		for _, spec := range group.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range value.Names {
				if !strings.HasPrefix(name.Name, prefix) || i >= len(value.Values) {
					continue
				}
				literal, ok := value.Values[i].(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					continue
				}
				word, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Fatalf("%s: %s holds no plain string", file, name.Name)
				}
				found = append(found, word)
			}
		}
	}
	slices.Sort(found)
	return found
}

func wordsOf(list types.WordList) []string {
	words := make([]string, 0, len(list.Words))
	for _, entry := range list.Words {
		words = append(words, entry.Word)
	}
	slices.Sort(words)
	return words
}

func TestAPlantedCauseIsFoundInItsSource(t *testing.T) {
	planted := filepath.Join(t.TempDir(), "planted.go")
	const source = "package planted\n\nconst (\n\tCauseKnown = \"known\"\n\tCauseNew   = \"new\"\n\tOther      = \"other\"\n)\n"
	if err := os.WriteFile(planted, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if found := stringConstants(t, planted, "Cause"); !slices.Equal(found, []string{"known", "new"}) {
		t.Fatalf("the causes found are %v", found)
	}
}

func TestEachWordTheRelayEmitsHasOneTextAndNoOther(t *testing.T) {
	vocabulary, err := parsers.ParseVocabulary(declarations.Vocabulary())
	if err != nil {
		t.Fatalf("the vocabulary declaration does not parse: %v", err)
	}
	lists := map[string]types.WordList{}
	homes := map[string]string{}
	for _, list := range vocabulary.Lists {
		lists[list.List] = list
		for _, entry := range list.Words {
			if entry.Text == "" {
				t.Errorf("list %q: word %q has no text", list.List, entry.Word)
			}
			if home, taken := homes[entry.Word]; taken {
				t.Errorf("word %q stands in the lists %q and %q, and a reader looks it up by the word alone", entry.Word, home, list.List)
			}
			homes[entry.Word] = list.List
		}
	}
	for _, source := range relayEmittedLists {
		declared, ok := lists[source.list]
		if !ok {
			t.Errorf("the declaration has no list %q", source.list)
			continue
		}
		emitted := stringConstants(t, source.file, source.prefix)
		if !slices.Equal(emitted, wordsOf(declared)) {
			t.Errorf("list %q: the relay emits %v, and the declaration holds %v", source.list, emitted, wordsOf(declared))
		}
	}
}
