package apiclient_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/apiclient"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

type fakeServer struct {
	t         *testing.T
	srv       *httptest.Server
	mu        sync.Mutex
	logins    int
	refreshes int
	checks    int
	uploads   map[string][]byte
	complete  manifest.Track
}

func newFakeServer(t *testing.T) *fakeServer {
	f := &fakeServer{t: t, uploads: map[string][]byte{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/auth/login", f.login)
	mux.HandleFunc("/v1/auth/refresh", f.refresh)
	mux.HandleFunc("/v1/auth/logout", f.logout)
	mux.HandleFunc("/v1/ingest/check", f.check)
	mux.HandleFunc("/v1/ingest/presign", f.presign)
	mux.HandleFunc("/v1/ingest/complete", f.completeHandler)
	mux.HandleFunc("/upload", f.upload)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeServer) writeToken(w http.ResponseWriter, access, refresh string) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token":       access,
		"refresh_token":      refresh,
		"token_type":         "Bearer",
		"expires_at":         time.Now().Add(15 * time.Minute),
		"refresh_expires_at": time.Now().Add(60 * 24 * time.Hour),
		"user":               map[string]string{"id": "u1", "username": "fredy", "role": "admin"},
	})
}

func (f *fakeServer) login(w http.ResponseWriter, r *http.Request) {
	var body map[string]string
	_ = json.NewDecoder(r.Body).Decode(&body)
	if body["password"] != "secreto" {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"code": "invalid_credentials", "detail": "credenciales inválidas"})
		return
	}
	if body["totp_code"] == "" {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{"code": "totp_required", "detail": "se requiere código TOTP"})
		return
	}
	f.mu.Lock()
	f.logins++
	f.mu.Unlock()
	f.writeToken(w, "access-1", "refresh-1")
}

func (f *fakeServer) refresh(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.refreshes++
	f.mu.Unlock()
	f.writeToken(w, "access-2", "refresh-2")
}

func (f *fakeServer) logout(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (f *fakeServer) check(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.checks++
	call := f.checks
	f.mu.Unlock()

	if r.Header.Get("Authorization") != "Bearer access-1" && r.Header.Get("Authorization") != "Bearer access-2" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if call == 1 {
		// Fuerza la renovación: token vencido en el primer intento.
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"existing": []string{"abc"},
		"missing":  []string{"def"},
	})
}

func (f *fakeServer) presign(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	kind, _ := body["kind"].(string)
	key := "audio/abc.mp3"
	if kind == "art" {
		key = "art/raw/abc.png"
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"mode": "single", "key": key, "url": f.srv.URL + "/upload", "expires_in": 600,
	})
}

func (f *fakeServer) upload(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.uploads[r.Header.Get("X-Test-Name")] = data
	f.mu.Unlock()
	w.WriteHeader(http.StatusOK)
}

func (f *fakeServer) completeHandler(w http.ResponseWriter, r *http.Request) {
	var track manifest.Track
	if err := json.NewDecoder(r.Body).Decode(&track); err != nil {
		f.t.Errorf("complete JSON: %v", err)
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.complete = track
	f.mu.Unlock()
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"track": map[string]any{"recording_id": "rec-1", "existing": false},
	})
}

func authClient(t *testing.T, f *fakeServer) *apiclient.Client {
	t.Helper()
	c, err := apiclient.New(f.srv.URL, apiclient.Options{DeviceName: "test", Platform: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLoginRequiresTOTP(t *testing.T) {
	f := newFakeServer(t)
	c := authClient(t, f)

	err := c.Login(context.Background(), "fredy", "secreto", "")
	if !apiclient.IsTOTPRequired(err) {
		t.Fatalf("err = %v, se esperaba totp_required", err)
	}
	if err := c.Login(context.Background(), "fredy", "secreto", "123456"); err != nil {
		t.Fatal(err)
	}
	if got := c.User(); got.Username != "fredy" || got.Role != "admin" {
		t.Errorf("usuario = %+v", got)
	}
}

func TestBadCredentials(t *testing.T) {
	f := newFakeServer(t)
	c := authClient(t, f)
	err := c.Login(context.Background(), "fredy", "otra", "123456")
	var apiErr *apiclient.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != "invalid_credentials" {
		t.Fatalf("err = %v", err)
	}
}

func TestCheckRefreshesExpiredToken(t *testing.T) {
	f := newFakeServer(t)
	c := authClient(t, f)
	if err := c.Login(context.Background(), "fredy", "secreto", "123456"); err != nil {
		t.Fatal(err)
	}

	existing, missing, err := c.Check(context.Background(), []string{"abc", "def"})
	if err != nil {
		t.Fatal(err)
	}
	if len(existing) != 1 || existing[0] != "abc" || len(missing) != 1 || missing[0] != "def" {
		t.Errorf("existing=%v missing=%v", existing, missing)
	}
	if f.refreshes != 1 {
		t.Errorf("refreshes = %d", f.refreshes)
	}
}

func TestPresignUploadComplete(t *testing.T) {
	f := newFakeServer(t)
	c := authClient(t, f)
	if err := c.Login(context.Background(), "fredy", "secreto", "123456"); err != nil {
		t.Fatal(err)
	}

	audio, err := c.PresignAudio(context.Background(), strings.Repeat("a", 64), 123)
	if err != nil {
		t.Fatal(err)
	}
	if audio.Key != "audio/abc.mp3" || audio.URL == "" {
		t.Errorf("audio = %+v", audio)
	}
	if err := c.Upload(context.Background(), audio.URL, []byte("mp3"), "audio/mpeg"); err != nil {
		t.Fatal(err)
	}

	art, err := c.PresignArt(context.Background(), strings.Repeat("b", 64), ".png", "image/png", 10)
	if err != nil {
		t.Fatal(err)
	}
	if art.Key != "art/raw/abc.png" {
		t.Errorf("art = %+v", art)
	}

	track := manifest.Track{
		SHA256: strings.Repeat("a", 64),
		Size:   123,
		Tags:   manifest.Tags{Title: "Tema", Artist: "Artista"},
		ArtKey: art.Key,
	}
	res, status, err := c.Complete(context.Background(), track)
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusCreated || res.RecordingID != "rec-1" {
		t.Errorf("status=%d res=%+v", status, res)
	}
	if f.complete.ArtKey != "art/raw/abc.png" || f.complete.Tags.Title != "Tema" {
		t.Errorf("complete recibido = %+v", f.complete)
	}
}
