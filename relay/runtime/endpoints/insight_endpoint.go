package endpoints

import (
	"io/fs"
	"net/http"
	"strings"

	"relay/presentation/assets"
)

const (
	contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	assetsRoute           = "/assets/"
	scriptsRoute          = assetsRoute + "js/"
	assetsCache           = "no-cache"
)

func scriptsFS() fs.FS {
	sub, err := fs.Sub(assets.Files, assets.ScriptsDir)
	if err != nil {
		panic(err)
	}
	return sub
}

func Page() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageHeaders(w)
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, assets.Files, assets.PageFile)
	})
}

func Assets() http.Handler {
	files := http.StripPrefix(assetsRoute, http.FileServerFS(assets.Files))
	scripts := http.StripPrefix(scriptsRoute, http.FileServerFS(scriptsFS()))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageHeaders(w)
		w.Header().Set("Cache-Control", assetsCache)
		if strings.HasPrefix(r.URL.Path, scriptsRoute) {
			scripts.ServeHTTP(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})
}

func Protocol() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageHeaders(w)
		w.Header().Set("Cache-Control", assetsCache)
		http.ServeFileFS(w, r, assets.Files, assets.ProtocolFile)
	})
}

func SecurityTxt() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		http.ServeFileFS(w, r, assets.Files, assets.DisclosureFile)
	})
}

func pageHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", contentSecurityPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "interest-cohort=()")
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-XSS-Protection", "0")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Embedder-Policy", "require-corp")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
}
