package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

const (
	contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
	indexFile             = "index.html"
	securityFile          = "security.txt"
	assetsDir             = "assets"
	scriptsDir            = "dist"
	scriptsRoute          = "/" + assetsDir + "/js/"
	assetsCache           = "no-cache"
)

//go:embed index.html security.txt assets dist
var files embed.FS

func subFS(dir string) fs.FS {
	sub, err := fs.Sub(files, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

func Page() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageHeaders(w)
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, files, indexFile)
	})
}

func Assets() http.Handler {
	assets := http.StripPrefix("/"+assetsDir+"/", http.FileServerFS(subFS(assetsDir)))
	scripts := http.StripPrefix(scriptsRoute, http.FileServerFS(subFS(scriptsDir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pageHeaders(w)
		w.Header().Set("Cache-Control", assetsCache)
		if strings.HasPrefix(r.URL.Path, scriptsRoute) {
			scripts.ServeHTTP(w, r)
			return
		}
		assets.ServeHTTP(w, r)
	})
}

func SecurityTxt() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		http.ServeFileFS(w, r, files, securityFile)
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
