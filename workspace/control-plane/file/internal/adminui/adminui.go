// Package adminui serves the embedded control-plane admin UI static
// assets (docs/14). Session/simulator handlers live in the controlplane
// package (server_sim.go); this package only owns the files.
package adminui

import (
	"embed"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
)

//go:embed ui
var uiFS embed.FS

func staticFileHandler(filename, contentType string) http.Handler {
	sub, err := fs.Sub(uiFS, "ui")
	if err != nil {
		panic(err)
	}
	data, err := fs.ReadFile(sub, filename)
	if err != nil {
		panic(err)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		_, _ = w.Write(data)
	})
}

// PairHandler serves the standalone phone pairing page (ui/pair.html) at
// /pair: a minimal page the operator's phone opens (QR scan or link) to
// enroll its own key — no admin session on the phone browser.
func PairHandler() http.Handler {
	return staticFileHandler("pair.html", "text/html; charset=utf-8")
}

// ManifestHandler serves the phone webapp manifest at /pair.webmanifest
// (installable "app version" of the pairing page).
func ManifestHandler() http.Handler {
	return staticFileHandler("pair.webmanifest", "application/manifest+json")
}

// IconHandler serves the phone webapp icon at /phone-icon.svg.
func IconHandler() http.Handler {
	return staticFileHandler("phone-icon.svg", "image/svg+xml")
}

// Handler serves the embedded UI files (index for /admin/ and assets).
func Handler() http.Handler {
	sub, err := fs.Sub(uiFS, "ui")
	if err != nil {
		panic(err)
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/admin")
		if path == "" || path == "/" {
			r.URL.Path = "/"
		} else {
			r.URL.Path = path
		}
		if r.URL.Path == "/" || r.URL.Path == "/index.html" ||
			strings.HasSuffix(r.URL.Path, ".css") || strings.HasSuffix(r.URL.Path, ".js") {
			w.Header().Set("Cache-Control", "no-store")
		}
		files.ServeHTTP(w, r)
	})
}
