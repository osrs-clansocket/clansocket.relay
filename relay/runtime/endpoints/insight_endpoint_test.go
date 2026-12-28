package endpoints

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func servePage(t *testing.T) *httptest.Server {
	t.Helper()
	page, err := Page()
	if err != nil {
		t.Fatalf("the page was not composed: %v", err)
	}
	assets, err := Assets()
	if err != nil {
		t.Fatalf("the assets were not read: %v", err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /{$}", page)
	mux.Handle("GET /assets/", assets)
	mux.Handle("GET /.well-known/security.txt", SecurityTxt())
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func askPage(t *testing.T, url, tag string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("the request was not built: %v", err)
	}
	req.Header.Set("If-None-Match", tag)
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatalf("the request failed: %v", err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func getPage(t *testing.T, url string) *http.Response {
	t.Helper()
	return askPage(t, url, "")
}

func TestPageRoutesAnswerUnderASelfOnlyPolicy(t *testing.T) {
	srv := servePage(t)
	page := getPage(t, srv.URL+"/")
	if page.StatusCode != http.StatusOK || !strings.Contains(page.Header.Get("Content-Security-Policy"), "default-src 'none'") {
		t.Fatalf("the page answered %d with policy %q", page.StatusCode, page.Header.Get("Content-Security-Policy"))
	}
	stated := map[string]string{
		"Cache-Control":                "no-cache",
		"Content-Type":                 "text/html; charset=utf-8",
		"X-Frame-Options":              "DENY",
		"X-XSS-Protection":             "0",
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Embedder-Policy": "require-corp",
		"Cross-Origin-Resource-Policy": "same-origin",
	}
	for name, want := range stated {
		if got := page.Header.Get(name); got != want {
			t.Errorf("the page sent %s %q, want %q", name, got, want)
		}
	}
	for _, path := range []string{"/assets/badge.asset.png", "/assets/icon.asset.ico", "/assets/theme.asset.css", "/assets/insight.asset.css", "/assets/js/presentation/entrypoints/insight.entrypoint.js", "/assets/protocol.generated.html", "/assets/contract.generated.json", "/.well-known/security.txt"} {
		if resp := getPage(t, srv.URL+path); resp.StatusCode != http.StatusOK {
			t.Errorf("%s answered %d, want 200", path, resp.StatusCode)
		}
	}
}

func TestAnAbsentAssetAndAFolderAreNotFound(t *testing.T) {
	srv := servePage(t)
	for _, path := range []string{"absent.css", "", "js/", "js", "dist/", "js/presentation/"} {
		if resp := getPage(t, srv.URL+"/assets/"+path); resp.StatusCode != http.StatusNotFound {
			t.Errorf("/assets/%s answered %d, want 404", path, resp.StatusCode)
		}
	}
}

func TestAKeptCopyIsAskedForByItsDigest(t *testing.T) {
	srv := servePage(t)
	tags := map[string]string{}
	for _, path := range []string{"/", "/assets/theme.asset.css", "/assets/insight.asset.css"} {
		tag := getPage(t, srv.URL+path).Header.Get("ETag")
		if other, held := tags[tag]; held || len(tag) < 2 {
			t.Errorf("%s has the tag %q, as %q", path, tag, other)
		}
		tags[tag] = path
		if resp := askPage(t, srv.URL+path, tag); resp.StatusCode != http.StatusNotModified {
			t.Errorf("%s answered %d to its own tag, want 304", path, resp.StatusCode)
		}
		if resp := askPage(t, srv.URL+path, `"another"`); resp.StatusCode != http.StatusOK {
			t.Errorf("%s answered %d to another tag, want 200", path, resp.StatusCode)
		}
	}
}
