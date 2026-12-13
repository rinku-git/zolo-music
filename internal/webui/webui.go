// Package webui sirve el panel React embebido en el binario de la API.
//
// El panel se compila con `npm run build` en web/ y Vite escribe en
// internal/webui/dist. Se sirve en /admin del mismo origen que /v1, así que no
// hay CORS ni un segundo despliegue. Las rutas del cliente (React Router) caen
// en index.html.
package webui

import (
	"embed"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

//go:embed all:dist
var content embed.FS

// Handler responde el panel en /admin.
type Handler struct {
	files  fs.FS
	static http.Handler
}

// New construye el handler del panel.
func New() *Handler {
	sub, err := fs.Sub(content, "dist")
	if err != nil {
		// Solo puede fallar si el embed está mal formado, y eso rompe en tests.
		panic(err)
	}
	return &Handler{files: sub, static: http.FileServer(http.FS(sub))}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "método no permitido", http.StatusMethodNotAllowed)
		return
	}

	// Cabeceras comunes. El panel no carga recursos de terceros.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy",
		"default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: https:; media-src https: blob:; connect-src 'self'")

	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}

	info, err := fs.Stat(h.files, name)
	if err != nil || info.IsDir() {
		// Un asset inexistente se responde 404: devolver HTML como JavaScript
		// confunde al navegador. El resto de rutas son del cliente.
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
