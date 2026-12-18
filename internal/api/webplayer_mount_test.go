package api

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/webplayer"
)

func TestWebPlayerMounted(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := New(Options{Config: config.Load(), Logger: log, WebPlayer: webplayer.New()})

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/music/", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /music/ = %d", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/music/search", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /music/search = %d", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/music/assets/no-existe.js", nil))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("asset inexistente = %d", rr.Code)
	}
}
