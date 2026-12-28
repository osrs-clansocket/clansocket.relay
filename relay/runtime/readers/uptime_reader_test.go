package readers_test

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"relay/core/types"
)

type answer struct {
	Path   string             `json:"path"`
	Fields []types.StatsField `json:"fields"`
}

var historyReaders = []string{
	"../../presentation/views/history.view.ts",
	"../../presentation/views/overview.view.ts",
	"../../presentation/builders/incident.builder.ts",
	"../../presentation/widgets/chart.widget.ts",
	"../../core/rules/incident.rule.ts",
	"uptime_reader.go",
}

var readName = regexp.MustCompile(`field\((?:[^()]|\([^()]*\))*, "(\w+)"\)|\bkey: "(\w+)"|json:"(\w+)"`)

func namesRead(text string) []string {
	var names []string
	for _, match := range readName.FindAllStringSubmatch(text, -1) {
		names = append(names, strings.Join(match[1:], ""))
	}
	return names
}

func declaredNames(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("../../core/declarations/history.declaration.json")
	if err != nil {
		t.Fatalf("the history declaration is unread: %v", err)
	}
	var declared struct {
		Answers []answer `json:"answers"`
	}
	if err := json.Unmarshal(data, &declared); err != nil {
		t.Fatalf("the history declaration does not parse: %v", err)
	}
	var names []string
	for _, a := range declared.Answers {
		for _, f := range a.Fields {
			if f.Type == "" || f.Note == "" {
				t.Errorf("%s: field %q has no type or no meaning", a.Path, f.JSON)
			}
			names = append(names, f.JSON[strings.LastIndex(f.JSON, ".")+1:])
		}
	}
	return names
}

func TestEachFieldAReaderTakesFromTheHistoryIsDeclared(t *testing.T) {
	declared := declaredNames(t)
	for _, file := range historyReaders {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("a reader of the history is unread: %v", err)
		}
		names := namesRead(string(text))
		if len(names) == 0 {
			t.Errorf("%s: no field was found in it", file)
		}
		for _, name := range names {
			if !slices.Contains(declared, name) {
				t.Errorf("%s: it reads %q, which the declaration lacks", file, name)
			}
		}
	}
}

func TestEachFormOfAReadNameIsFound(t *testing.T) {
	const text = "numberOf(field(field(history, \"peaks\"), series.key)); listOf(field(all.get(LAST), \"days\"));\n" +
		"{ key: \"plugins\" }\n" +
		"Uptime *float64 `json:\"uptime\"`"
	if found := namesRead(text); !slices.Equal(found, []string{"peaks", "days", "plugins", "uptime"}) {
		t.Fatalf("the names found are %v", found)
	}
}
