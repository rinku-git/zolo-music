package api_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fredyaranmx/musicapp/internal/api"
	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/webui"
)

func newHandler() http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return api.New(api.Options{Config: config.Load(), Logger: log})
}

func TestCORSAllowsAdminPanel(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Load()
	cfg.CORSOrigins = []string{"http://localhost:5173"}
	h := api.New(api.Options{Config: cfg, Logger: log})

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodOptions, "/v1/auth/login", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	h.ServeHTTP(rr, req)

	if rr.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" {
		t.Fatalf("CORS admin panel: origin header = %q", rr.Header().Get("Access-Control-Allow-Origin"))
	}
}

func TestAdminPanelMounted(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := api.New(api.Options{Config: config.Load(), Logger: log, WebUI: webui.New()})

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/admin/", nil))
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `<div id="root">`) {
		t.Fatalf("GET /admin/ = %d", rr.Code)
	}

	// La ruta profunda del cliente también devuelve el index.
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/admin/review", nil))
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `<div id="root">`) {
		t.Fatalf("GET /admin/review = %d", rr.Code)
	}

	// Un asset se sirve como archivo; si no existe, 404 (no index).
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/admin/assets/no-existe.js", nil))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("asset inexistente = %d, esperaba 404", rr.Code)
	}
}

func TestHealthz(t *testing.T) {
	rr := httptest.NewRecorder()
	newHandler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("content-type = %q", ct)
	}
}

func TestNotFoundUsesProblemJSON(t *testing.T) {
	rr := httptest.NewRecorder()
	newHandler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/no-existe", nil))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/problem+json; charset=utf-8" {
		t.Errorf("content-type = %q", ct)
	}
}
