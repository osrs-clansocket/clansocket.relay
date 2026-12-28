package endpoints

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

var (
	namedScript = regexp.MustCompile(`src="/assets/js/([^"]+)"`)
	namedModule = regexp.MustCompile(`from "\./([^"]+)"`)
	namedBinary = regexp.MustCompile(`new URL\(["']([^"']+\.wasm)["']`)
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
	mux.Handle("GET /llms.txt", AgentTxt())
	mux.Handle("GET /llms/reference.md", Reference())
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
		"Permissions-Policy":           "camera=(), geolocation=(), microphone=(), payment=(), usb=()",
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
	for _, path := range []string{"/assets/badge.asset.png", "/assets/icon.asset.ico", "/assets/theme.asset.css", "/assets/insight.asset.css", "/assets/protocol.generated.html", "/assets/contract.generated.json", "/.well-known/security.txt"} {
		if resp := getPage(t, srv.URL+path); resp.StatusCode != http.StatusOK {
			t.Errorf("%s answered %d, want 200", path, resp.StatusCode)
		}
	}
}

func TestEachLinkOfTheAgentsTextIsServed(t *testing.T) {
	srv := servePage(t)
	answer := getPage(t, srv.URL+"/llms.txt")
	text := string(bodyOf(t, answer))
	if kind := answer.Header.Get("Content-Type"); kind != "text/plain; charset=utf-8" || !strings.HasPrefix(text, "# ClanSocket\n") {
		t.Fatalf("the text is served as %q and opens with %.40q", kind, text)
	}
	links := regexp.MustCompile(`\]\(https://clansocket\.com(/[^)]*)\)`).FindAllStringSubmatch(text, -1)
	served := 0
	for _, link := range links {
		if strings.HasPrefix(link[1], "/v1/") {
			continue
		}
		served++
		if resp := getPage(t, srv.URL+link[1]); resp.StatusCode != http.StatusOK {
			t.Errorf("%s answered %d, want 200", link[1], resp.StatusCode)
		}
	}
	if served < 3 {
		t.Errorf("the text links %d files of the site, want the page, the reference and the contract", served)
	}
	reference := getPage(t, srv.URL+"/llms/reference.md")
	if kind := reference.Header.Get("Content-Type"); kind != "text/markdown; charset=utf-8" || !bytes.Contains(bodyOf(t, reference), []byte("/v1/clans/{clanId}/stream")) {
		t.Errorf("the reference is served as %q, or names no stream", kind)
	}
}

func scriptsAdmitted(t *testing.T, policy string) string {
	t.Helper()
	for part := range strings.SplitSeq(policy, ";") {
		if admitted, ok := strings.CutPrefix(strings.TrimSpace(part), "script-src "); ok {
			return admitted
		}
	}
	t.Fatalf("the policy %q names no script source", policy)
	return ""
}

func bodyOf(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("the answer was not read: %v", err)
	}
	return body
}

func TestThePageAdmitsAModuleAndNoTextAsAScript(t *testing.T) {
	page := getPage(t, servePage(t).URL+"/")
	want := "'self' 'wasm-unsafe-eval'"
	if got := scriptsAdmitted(t, page.Header.Get("Content-Security-Policy")); got != want {
		t.Fatalf("the page admits the scripts %q, want %q", got, want)
	}
	if inline := bytes.Count(bodyOf(t, page), []byte("<script>")); inline != 0 {
		t.Fatalf("the page holds %d scripts in its text", inline)
	}
}

func TestEachFileThePageStartsWithIsServedWithItsType(t *testing.T) {
	srv := servePage(t)
	text := bodyOf(t, getPage(t, srv.URL+"/"))
	for _, step := range []struct {
		named *regexp.Regexp
		kind  string
	}{
		{namedScript, "text/javascript; charset=utf-8"},
		{namedModule, "text/javascript; charset=utf-8"},
		{namedBinary, "application/wasm"},
	} {
		found := step.named.FindSubmatch(text)
		if found == nil {
			t.Fatalf("no name of the form %s was found", step.named)
		}
		resp := getPage(t, srv.URL+"/assets/js/"+string(found[1]))
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != step.kind {
			t.Fatalf("%s answered %d as %q, want 200 as %q", found[1], resp.StatusCode, resp.Header.Get("Content-Type"), step.kind)
		}
		text = bodyOf(t, resp)
	}
	if !bytes.HasPrefix(text, []byte("\x00asm")) {
		t.Fatal("the last file is no WebAssembly module")
	}
}

func TestAnAbsentAssetAndAFolderAreNotFound(t *testing.T) {
	srv := servePage(t)
	for _, path := range []string{"absent.css", "", "js/", "js", "dist/", "dist/start.js"} {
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
