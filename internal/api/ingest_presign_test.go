package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/api"
	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/storage"
)

// fakeStore implementa api.ObjectStore sin B2.
type fakeStore struct {
	mu        sync.Mutex
	presigned []string
}

func (f *fakeStore) Ready(context.Context) error { return nil }

func (f *fakeStore) PresignPut(_ context.Context, key string, _ time.Duration) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.presigned = append(f.presigned, key)
	return "https://b2.test/" + key, nil
}

func (f *fakeStore) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://b2.test/" + key, nil
}

func (f *fakeStore) CreateMultipart(_ context.Context, key, _ string) (string, error) {
	return "upload-" + key, nil
}

func (f *fakeStore) PresignPart(_ context.Context, key, uploadID string, part int32, _ time.Duration) (string, error) {
	return "https://b2.test/" + uploadID + "/" + key + "/" + strconv.Itoa(int(part)), nil
}

func (f *fakeStore) CompleteMultipart(context.Context, string, string, []storage.CompletedPart) error {
	return nil
}

func (f *fakeStore) AbortMultipart(context.Context, string, string) error { return nil }
func (f *fakeStore) HeadObject(context.Context, string) error             { return nil }

func (f *fakeStore) ReadObject(context.Context, string, int64) ([]byte, error) {
	return nil, nil
}

func (f *fakeStore) PutObject(context.Context, string, string, []byte) error { return nil }
func (f *fakeStore) DeleteObject(context.Context, string) error              { return nil }

// newIngestServer monta un handler con un admin autenticado y almacenamiento falso.
func newIngestServer(t *testing.T) (http.Handler, string, *fakeStore) {
	t.Helper()
	store := newMemStore()
	tokens := auth.NewTokenManager("secreto-de-prueba-suficientemente-largo", "musicapp-test", 15*time.Minute)
	service := auth.NewService(store, tokens, 24*time.Hour)

	admin := auth.User{ID: "admin-1", Username: "admin", Role: auth.RoleAdmin}
	store.users[admin.ID] = admin

	fs := &fakeStore{}
	handler := api.New(api.Options{
		Config:  config.Config{Env: "test", JWTIssuer: "musicapp-test"},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:    service,
		Tokens:  tokens,
		Storage: fs,
	})
	token, _, err := tokens.Issue(admin.ID, auth.RoleAdmin, "session-1")
	if err != nil {
		t.Fatal(err)
	}
	return handler, token, fs
}

func postJSON(t *testing.T, handler http.Handler, path, bearer string, body any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(data)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+bearer)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func TestPresignArtUsesRawArtKey(t *testing.T) {
	handler, token, store := newIngestServer(t)
	sha := strings.Repeat("a", 64)

	rr := postJSON(t, handler, "/v1/ingest/presign", token, map[string]any{
		"sha256": sha, "size": 1234, "parts": 1, "kind": "art", "ext": ".png", "content_type": "image/png",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rr.Code, rr.Body.String())
	}
	var out struct {
		Mode string `json:"mode"`
		Key  string `json:"key"`
		URL  string `json:"url"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Mode != "single" || out.Key != "art/raw/"+sha+".png" || out.URL == "" {
		t.Errorf("respuesta = %+v", out)
	}
	if len(store.presigned) != 1 || store.presigned[0] != out.Key {
		t.Errorf("presign = %v", store.presigned)
	}
}

func TestPresignArtRejectsBadExtension(t *testing.T) {
	handler, token, _ := newIngestServer(t)
	rr := postJSON(t, handler, "/v1/ingest/presign", token, map[string]any{
		"sha256": strings.Repeat("b", 64), "size": 10, "kind": "art", "ext": ".exe",
	})
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status = %d: %s", rr.Code, rr.Body.String())
	}
}

func TestPresignAudioMultipart(t *testing.T) {
	handler, token, _ := newIngestServer(t)
	sha := strings.Repeat("c", 64)
	rr := postJSON(t, handler, "/v1/ingest/presign", token, map[string]any{
		"sha256": sha, "size": 10 << 20, "parts": 3,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rr.Code, rr.Body.String())
	}
	var out struct {
		Mode     string `json:"mode"`
		Key      string `json:"key"`
		UploadID string `json:"upload_id"`
		Parts    []struct {
			PartNumber int32  `json:"part_number"`
			URL        string `json:"url"`
		} `json:"parts"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Mode != "multipart" || out.Key != "audio/"+sha+".mp3" || out.UploadID == "" || len(out.Parts) != 3 {
		t.Errorf("respuesta = %+v", out)
	}
}
