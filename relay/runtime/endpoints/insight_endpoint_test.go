package endpoints

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func servePage(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", Page())
	mux.Handle("GET /assets/", Assets())
	mux.Handle("GET /assets/contract.generated.json", Protocol())
	mux.Handle("GET /.well-known/security.txt", SecurityTxt())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func getPage(t *testing.T, url string) *http.Response {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("the request failed: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestPageRoutesAnswerUnderASelfOnlyPolicy(t *testing.T) {
	srv := servePage(t)
	page := getPage(t, srv.URL+"/")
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
	for _, path := range []string{"/assets/badge.asset.png", "/assets/icon.asset.ico", "/assets/theme.asset.css", "/assets/insight.asset.css", "/assets/js/presentation/entrypoints/insight.entrypoint.js", "/assets/overview.asset.html", "/assets/protocol.generated.html", "/assets/contract.generated.json", "/.well-known/security.txt"} {
		if resp := getPage(t, srv.URL+path); resp.StatusCode != http.StatusOK {
			t.Errorf("%s answered %d, want 200", path, resp.StatusCode)
		}
	}
}

func TestMissingAssetIsNotFound(t *testing.T) {
	if resp := getPage(t, servePage(t).URL+"/assets/absent.css"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("a missing asset answered %d, want 404", resp.StatusCode)
	}
}
