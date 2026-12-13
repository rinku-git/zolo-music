package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/api"
	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/config"
)

// memStore es un auth.Store en memoria para probar el flujo HTTP sin Postgres.
type memStore struct {
	users    map[string]auth.User
	sessions map[string]auth.Session
	refresh  map[string]string
}

func newMemStore() *memStore {
	return &memStore{
		users:    map[string]auth.User{},
		sessions: map[string]auth.Session{},
		refresh:  map[string]string{},
	}
}

func (m *memStore) GetUserByUsername(_ context.Context, username string) (auth.User, error) {
	for _, u := range m.users {
		if strings.EqualFold(u.Username, username) {
			return u, nil
		}
	}
	return auth.User{}, auth.ErrNotFound
}

func (m *memStore) GetUserByID(_ context.Context, id string) (auth.User, error) {
	u, ok := m.users[id]
	if !ok {
		return auth.User{}, auth.ErrNotFound
	}
	return u, nil
}

func (m *memStore) CreateUser(_ context.Context, user auth.User) error {
	for _, u := range m.users {
		if strings.EqualFold(u.Username, user.Username) {
			return auth.ErrUsernameTaken
		}
	}
	user.CreatedAt = time.Now()
	m.users[user.ID] = user
	return nil
}

func (m *memStore) ListUsers(context.Context) ([]auth.User, error) {
	out := make([]auth.User, 0, len(m.users))
	for _, u := range m.users {
		out = append(out, u)
	}
	return out, nil
}

func (m *memStore) UpdateUser(_ context.Context, update auth.UpdateUser) (auth.User, error) {
	u, ok := m.users[update.ID]
	if !ok {
		return auth.User{}, auth.ErrNotFound
	}
	if update.Role != nil {
		u.Role = *update.Role
	}
	if update.Disabled != nil {
		u.Disabled = *update.Disabled
	}
	if update.PasswordHash != nil {
		u.PasswordHash = *update.PasswordHash
	}
	if update.TOTPSecret != nil {
		u.TOTPSecret = *update.TOTPSecret
	}
	m.users[update.ID] = u
	return u, nil
}

func (m *memStore) CreateSession(_ context.Context, session auth.Session) error {
	session.CreatedAt = time.Now()
	session.LastSeen = session.CreatedAt
	m.sessions[session.ID] = session
	m.refresh[string(session.RefreshHash)] = session.ID
	return nil
}

func (m *memStore) GetSessionByRefreshHash(_ context.Context, hash []byte) (auth.Session, error) {
	id, ok := m.refresh[string(hash)]
	if !ok {
		return auth.Session{}, auth.ErrNotFound
	}
	return m.sessions[id], nil
}

func (m *memStore) RotateSession(_ context.Context, id string, hash []byte, expires time.Time, _, _ string) error {
	s, ok := m.sessions[id]
	if !ok || s.RevokedAt != nil {
		return auth.ErrSessionInvalid
	}
	delete(m.refresh, string(s.RefreshHash))
	s.RefreshHash = hash
	s.ExpiresAt = expires
	s.LastSeen = time.Now()
	m.sessions[id] = s
	m.refresh[string(hash)] = id
	return nil
}

func (m *memStore) RevokeSession(_ context.Context, id string) error {
	s, ok := m.sessions[id]
	if !ok {
		return auth.ErrNotFound
	}
	now := time.Now()
	s.RevokedAt = &now
	m.sessions[id] = s
	return nil
}

func (m *memStore) ListSessions(_ context.Context, userID string) ([]auth.Session, error) {
	out := make([]auth.Session, 0)
	for _, s := range m.sessions {
		if userID == "" || s.UserID == userID {
			out = append(out, s)
		}
	}
	return out, nil
}

type testServer struct {
	handler http.Handler
	service *auth.Service
	store   *memStore
}

func newTestServer() *testServer {
	store := newMemStore()
	tokens := auth.NewTokenManager("secreto-de-prueba-suficientemente-largo", "musicapp-test", 15*time.Minute)
	service := auth.NewService(store, tokens, 24*time.Hour)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := api.New(api.Options{
		Config: config.Config{Env: "test", JWTIssuer: "musicapp-test"},
		Logger: log,
		Auth:   service,
		Tokens: tokens,
	})
	return &testServer{handler: handler, service: service, store: store}
}

func (ts *testServer) do(t *testing.T, method, path string, body any, bearer string) *httptest.ResponseRecorder {
	t.Helper()
	var buf io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		buf = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, buf)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rr := httptest.NewRecorder()
	ts.handler.ServeHTTP(rr, req)
	return rr
}

type testTokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	User         struct {
		ID       string `json:"id"`
		Username string `json:"username"`
		Role     string `json:"role"`
	} `json:"user"`
}

func TestAuthHTTPFlow(t *testing.T) {
	ts := newTestServer()
	ctx := context.Background()
	if _, err := ts.service.CreateUser(ctx, "ana", "contraseña-larga-123", auth.RoleListener); err != nil {
		t.Fatal(err)
	}

	// Credenciales incorrectas.
	rr := ts.do(t, http.MethodPost, "/v1/auth/login", map[string]string{
		"username": "ana", "password": "mala",
	}, "")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("login malo: %d %s", rr.Code, rr.Body.String())
	}

	// Login correcto.
	rr = ts.do(t, http.MethodPost, "/v1/auth/login", map[string]string{
		"username": "ana", "password": "contraseña-larga-123", "device_name": "test",
	}, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("login: %d %s", rr.Code, rr.Body.String())
	}
	var login testTokens
	if err := json.Unmarshal(rr.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	if login.AccessToken == "" || login.RefreshToken == "" || login.TokenType != "Bearer" {
		t.Fatalf("tokens = %+v", login)
	}

	// /me con access token.
	rr = ts.do(t, http.MethodGet, "/v1/me", nil, login.AccessToken)
	if rr.Code != http.StatusOK {
		t.Fatalf("me: %d %s", rr.Code, rr.Body.String())
	}

	// Un listener no puede entrar a admin.
	rr = ts.do(t, http.MethodGet, "/v1/admin/users", nil, login.AccessToken)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("admin como listener: %d", rr.Code)
	}

	// Refresh rota el token.
	rr = ts.do(t, http.MethodPost, "/v1/auth/refresh", map[string]string{
		"refresh_token": login.RefreshToken,
	}, "")
	if rr.Code != http.StatusOK {
		t.Fatalf("refresh: %d %s", rr.Code, rr.Body.String())
	}
	var refreshed testTokens
	if err := json.Unmarshal(rr.Body.Bytes(), &refreshed); err != nil {
		t.Fatal(err)
	}
	if refreshed.RefreshToken == login.RefreshToken {
		t.Fatal("refresh no rotó")
	}

	// Reutilizar el refresh viejo falla.
	rr = ts.do(t, http.MethodPost, "/v1/auth/refresh", map[string]string{
		"refresh_token": login.RefreshToken,
	}, "")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("refresh reutilizado: %d", rr.Code)
	}

	// Logout revoca la sesión.
	rr = ts.do(t, http.MethodPost, "/v1/auth/logout", nil, refreshed.AccessToken)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("logout: %d %s", rr.Code, rr.Body.String())
	}
	rr = ts.do(t, http.MethodPost, "/v1/auth/refresh", map[string]string{
		"refresh_token": refreshed.RefreshToken,
	}, "")
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("refresh tras logout: %d", rr.Code)
	}
}

func TestProtectedEndpointWithoutToken(t *testing.T) {
	ts := newTestServer()
	for _, path := range []string{"/v1/me", "/v1/admin/users", "/v1/ingest/check"} {
		method := http.MethodGet
		if path == "/v1/ingest/check" {
			method = http.MethodPost
		}
		rr := ts.do(t, method, path, nil, "")
		if rr.Code != http.StatusUnauthorized {
			t.Errorf("%s sin token = %d", path, rr.Code)
		}
	}
}
