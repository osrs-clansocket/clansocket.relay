package endpoints

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"relay/core/declarations"
	"relay/presentation/assets"
	"relay/presentation/writers"
)

const (
	contentSecurityPolicy = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	assetsRoute           = "/assets/"
	scriptsPrefix         = "js/"
	contractName          = "contract.generated.json"
)

type asset struct {
	file string
	tag  string
}

func tagOf(data []byte) string {
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

func Page() (http.Handler, error) {
	page, err := writers.InsightHTML(assets.Files, assets.PageFile)
	if err != nil {
		return nil, err
	}
	tag := tagOf(page)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageHeaders(w, tag)
		http.ServeContent(w, r, assets.PageFile, time.Time{}, bytes.NewReader(page))
	}), nil
}

func embedded() (map[string]asset, error) {
	held := map[string]asset{}
	err := fs.WalkDir(assets.Files, ".", func(file string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := assets.Files.ReadFile(file)
		if err != nil {
			return err
		}
		name := file
		if script, ok := strings.CutPrefix(file, assets.ScriptsDir+"/"); ok {
			name = scriptsPrefix + script
		}
		held[name] = asset{file: file, tag: tagOf(data)}
		return nil
	})
	held[contractName] = held[assets.ProtocolFile]
	return held, err
}

func Assets() (http.Handler, error) {
	held, err := embedded()
	if err != nil {
		return nil, err
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		found, ok := held[strings.TrimPrefix(r.URL.Path, assetsRoute)]
		if !ok {
			http.NotFound(w, r)
			return
		}
		pageHeaders(w, found.tag)
		http.ServeFileFS(w, r, assets.Files, found.file)
	}), nil
}

func plain(file string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		http.ServeFileFS(w, r, assets.Files, file)
	})
}

func SecurityTxt() http.Handler {
	return plain(assets.DisclosureFile)
}

func AgentTxt() http.Handler {
	return plain(assets.AgentFile)
}

func Reference() http.Handler {
	text := declarations.Contract()
	tag := tagOf(text)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageHeaders(w, tag)
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(text))
	})
}

func pageHeaders(w http.ResponseWriter, tag string) {
	h := w.Header()
	h.Set("Cache-Control", "no-cache")
	h.Set("ETag", tag)
	h.Set("Content-Security-Policy", contentSecurityPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=(), payment=(), usb=()")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-XSS-Protection", "0")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Embedder-Policy", "require-corp")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
}
