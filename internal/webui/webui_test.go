package webui

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandlerServesSPA(t *testing.T) {
	h := New()
	for _, path := range []string{"/", "/review", "/users/abc"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", path, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `<div id="root">`) {
			t.Fatalf("GET %s no devolvió el index", path)
		}
		if got := rec.Header().Get("Content-Security-Policy"); got == "" {
			t.Fatalf("GET %s sin CSP", path)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Fatalf("GET %s Cache-Control = %q", path, got)
		}
	}
}

func TestHandlerServesHashedAssets(t *testing.T) {
	assets, err := fs.Glob(content, "dist/assets/*.js")
	if err != nil || len(assets) == 0 {
		t.Fatalf("no hay assets embebidos: %v", err)
	}
	path := strings.TrimPrefix(assets[0], "dist")

	rec := httptest.NewRecorder()
	New().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d", path, rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); !strings.Contains(got, "immutable") {
		t.Fatalf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "javascript") {
		t.Fatalf("Content-Type = %q", got)
	}
}

func TestHandlerAllowsB2Connect(t *testing.T) {
	rec := httptest.NewRecorder()
	New("https://s3.us-east-005.backblazeb2.com/ruta/ignorada").ServeHTTP(
		rec, httptest.NewRequest(http.MethodGet, "/", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.Contains(csp, "connect-src 'self' https://s3.us-east-005.backblazeb2.com") {
		t.Fatalf("CSP sin el origen de B2: %q", csp)
	}
}

func TestHandlerReturns404ForMissingAssets(t *testing.T) {
	rec := httptest.NewRecorder()
	New().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/assets/no-existe.js", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("asset inexistente = %d", rec.Code)
	}
}

func TestHandlerRejectsWrites(t *testing.T) {
	rec := httptest.NewRecorder()
	New().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST = %d", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != "GET, HEAD" {
		t.Fatalf("Allow = %q", got)
	}
}
