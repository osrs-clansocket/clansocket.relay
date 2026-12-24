package assets

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConsumerDirectoryHasItsShape(t *testing.T) {
	data, err := Files.ReadFile("consumer.asset.json")
	if err != nil {
		t.Fatalf("the consumer directory is not embedded: %v", err)
	}
	var directory struct {
		Schema    int `json:"schema"`
		Consumers []struct {
			Name    string `json:"name"`
			URL     string `json:"url"`
			Summary string `json:"summary"`
		} `json:"consumers"`
	}
	if err := json.Unmarshal(data, &directory); err != nil {
		t.Fatalf("the consumer directory does not parse: %v", err)
	}
	if directory.Schema != 1 || len(directory.Consumers) == 0 {
		t.Fatalf("the directory reads schema %d with %d consumers", directory.Schema, len(directory.Consumers))
	}
	for _, c := range directory.Consumers {
		if c.Name == "" || !strings.HasPrefix(c.URL, "https://") || c.Summary == "" {
			t.Errorf("consumer %+v lacks a name, an https URL or a summary", c)
		}
	}
	if directory.Consumers[0].URL != "https://osrsclans.cc" {
		t.Errorf("the first consumer is %q, want osrsclans.cc", directory.Consumers[0].URL)
	}
}

func TestEveryPanelTheNavigationNamesIsEmbedded(t *testing.T) {
	index, err := Files.ReadFile(PageFile)
	if err != nil {
		t.Fatalf("the page is not embedded: %v", err)
	}
	const marker = `data-panel="`
	panels := 0
	for rest := string(index); strings.Contains(rest, marker); {
		_, after, _ := strings.Cut(rest, marker)
		name, tail, _ := strings.Cut(after, `"`)
		if _, err := Files.ReadFile(name + ".asset.html"); err != nil {
			t.Errorf("the panel %q has no asset file", name)
		}
		panels++
		rest = tail
	}
	if tabs := strings.Count(string(index), `data-tab="`); panels != tabs {
		t.Errorf("the navigation names %d panels for %d tabs", panels, tabs)
	}
}
