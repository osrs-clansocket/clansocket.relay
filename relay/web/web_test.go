package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", Page())
	mux.Handle("GET /assets/", Assets())
	mux.Handle("GET /.well-known/security.txt", SecurityTxt())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func get(t *testing.T, url string) *http.Response {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("the request failed: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestConsumerDirectoryHasItsShape(t *testing.T) {
	data, err := files.ReadFile("assets/consumers.json")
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

func TestPageRoutesAnswerUnderASelfOnlyPolicy(t *testing.T) {
	srv := serve(t)
	page := get(t, srv.URL+"/")
	if page.StatusCode != http.StatusOK || !strings.Contains(page.Header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("the page answered %d with policy %q", page.StatusCode, page.Header.Get("Content-Security-Policy"))
	}
	isolation := map[string]string{
		"X-Frame-Options":              "DENY",
		"X-XSS-Protection":             "0",
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Embedder-Policy": "require-corp",
		"Cross-Origin-Resource-Policy": "same-origin",
	}
	for name, want := range isolation {
		if got := page.Header.Get(name); got != want {
			t.Errorf("the page sent %s %q, want %q", name, got, want)
		}
	}
	for _, path := range []string{"/assets/badge.png", "/assets/favicon.ico", "/assets/tokens.css", "/assets/insight.css", "/assets/js/insight.js", "/assets/panels/overview.html", "/assets/contract.generated.html", "/.well-known/security.txt"} {
		if resp := get(t, srv.URL+path); resp.StatusCode != http.StatusOK {
			t.Errorf("%s answered %d, want 200", path, resp.StatusCode)
		}
	}
}

func TestMissingAssetIsNotFound(t *testing.T) {
	if resp := get(t, serve(t).URL+"/assets/absent.css"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("a missing asset answered %d, want 404", resp.StatusCode)
	}
}

func TestEveryPanelTheNavigationNamesIsEmbedded(t *testing.T) {
	index, err := files.ReadFile(indexFile)
	if err != nil {
		t.Fatalf("the page is not embedded: %v", err)
	}
	const marker = `data-tab="`
	for rest := string(index); strings.Contains(rest, marker); {
		_, after, _ := strings.Cut(rest, marker)
		name, tail, _ := strings.Cut(after, `"`)
		if _, err := files.ReadFile("assets/panels/" + name + ".html"); err != nil {
			t.Errorf("the tab %q has no panel file", name)
		}
		rest = tail
	}
}
