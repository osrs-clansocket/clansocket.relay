package generators

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"relay/core/types"
)

func untold(fields map[string]types.FieldDoc) []string {
	var names []string
	for name, f := range fields {
		if f.Meaning == "" {
			names = append(names, name)
		}
	}
	return names
}

func TestAnEventFieldIsToldOrDeclaredSelfEvident(t *testing.T) {
	planted := map[string]types.FieldDoc{
		"told": {Type: "integer", Meaning: "a condition"}, "evident": {Type: "integer", Meaning: types.SelfEvident}, "missed": {Type: "integer"},
	}
	if got := untold(planted); len(got) != 1 || got[0] != "missed" {
		t.Fatalf("the reading found %v in the plant", got)
	}
	if got := untold(testDocs(t).Common); len(got) != 0 {
		t.Errorf("the common fields %v have no meaning", got)
	}
	docs := types.EventDocs{Events: map[string]types.EventDoc{"event": {Fields: planted}}}
	for name, want := range map[string]string{"told": "a condition", "evident": ""} {
		if f, ok := docs.Field("event", name); !ok || f.Meaning != want {
			t.Errorf("field %q publishes %q, want %q", name, f.Meaning, want)
		}
	}
}

var (
	nameParts    = regexp.MustCompile(`[A-Z]?[a-z]+|[A-Z]+|[0-9]+`)
	functionWord = setOf([]string{"a", "all", "an", "and", "are", "each", "every", "for", "in", "is", "of", "s", "that", "the", "this", "to"})
)

func stems(text string) []string {
	var out []string
	for _, word := range nameParts.FindAllString(text, -1) {
		word = strings.ToLower(word)
		if !functionWord[word] {
			out = append(out, strings.TrimSuffix(word, "s"))
		}
	}
	return out
}

const sharedStem = 5

func related(a, b string) bool {
	return a == b || len(a) >= sharedStem && len(b) >= sharedStem && a[:sharedStem] == b[:sharedStem]
}

func restates(told string, names ...string) bool {
	known := stems(strings.Join(names, " "))
	for _, word := range stems(told) {
		if !slices.ContainsFunc(known, func(name string) bool { return related(name, word) }) {
			return false
		}
	}
	return told != types.SelfEvident && told != ""
}

func TestNoDescriptionOnlyRestatesItsName(t *testing.T) {
	for told, name := range map[string]string{
		"The task's name.": "taskName", "number of open streams": "openStreamsNumber", "Every completed task.": "completedTasks",
		"the validation of the record": "recordValidator",
	} {
		if !restates(told, name) {
			t.Errorf("%q passes beside %q", told, name)
		}
	}
	for told, name := range map[string]string{
		"Null for a player.": "targetName", "every reconnect counts": "pluginConnections", types.SelfEvident: "world",
	} {
		if restates(told, name) {
			t.Errorf("%q is refused beside %q", told, name)
		}
	}
	for event, doc := range testDocs(t).Events {
		for name, f := range doc.Fields {
			if restates(f.Meaning, name, event, "player") {
				t.Errorf("the meaning of %s.%s only restates its name; write what the name leaves open, or %q", event, name, types.SelfEvident)
			}
		}
	}
	for _, f := range StatsFields(reflect.TypeOf(types.Stats{}), "") {
		if restates(f.Note, f.JSON) {
			t.Errorf("the description of %s only restates its name; write what the name leaves open, or %q", f.JSON, types.SelfEvident)
		}
	}
}

func undecided(of reflect.Type) []string {
	var names []string
	for i := 0; i < of.NumField(); i++ {
		f := of.Field(i)
		if f.Tag.Get("desc") == "" {
			names = append(names, of.Name()+"."+f.Name)
		}
		if f.Type.Kind() == reflect.Struct {
			names = append(names, undecided(f.Type)...)
		}
	}
	return names
}

func TestEveryStatsFieldIsDescribedOrDeclaredSelfEvident(t *testing.T) {
	type planted struct {
		Told    int `desc:"a condition"`
		Evident int `desc:"-"`
		Missed  int
	}
	if got := undecided(reflect.TypeOf(planted{})); len(got) != 1 || got[0] != "planted.Missed" {
		t.Fatalf("the reading found %v in the plant", got)
	}
	for _, name := range undecided(reflect.TypeOf(types.Stats{})) {
		t.Errorf("stats field %s has no desc tag; write what its name leaves open, or %q", name, types.SelfEvident)
	}
}

func TestASelfEvidentFieldPublishesNoMeaning(t *testing.T) {
	type planted struct {
		Told    int `json:"told" desc:"a condition"`
		Evident int `json:"evident" desc:"-"`
	}
	fields := StatsFields(reflect.TypeOf(planted{}), "")
	if len(fields) != 2 || fields[0].Note != "a condition" || fields[1].Note != "" {
		t.Fatalf("the fields read %+v", fields)
	}
}
