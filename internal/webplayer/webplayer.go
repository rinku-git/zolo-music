// Package webplayer sirve el reproductor web independiente de Zolo.
// Se compila desde webplayer/ y se embebe en /music, separado de /admin.
package webplayer

import (
	"embed"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"
)

//go:embed all:dist
var content embed.FS

type Handler struct {
	files    fs.FS
	static   http.Handler
	connects string
}

func New(connectOrigins ...string) *Handler {
	sub, err := fs.Sub(content, "dist")
	if err != nil {
		panic(err)
	}
	connects := "connect-src 'self'"
	for _, raw := range connectOrigins {
		if origin := originOf(raw); origin != "" {
			connects += " " + origin
		}
	}
	return &Handler{files: sub, static: http.FileServer(http.FS(sub)), connects: connects}
}

func originOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy",
		"default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https:; media-src 'self' https: blob:; "+h.connects)

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}

	info, err := fs.Stat(h.files, name)
	if err != nil || info.IsDir() {
		if strings.HasPrefix(name, "assets/") || (path.Ext(name) != "" && name != "index.html") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		clone := r.Clone(r.Context())
		clone.URL.Path = "/"
		clone.URL.RawQuery = ""
		h.static.ServeHTTP(w, clone)
		return
	}

	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	h.static.ServeHTTP(w, r)
}
