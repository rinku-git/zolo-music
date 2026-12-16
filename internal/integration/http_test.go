//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp/totp"

	"github.com/fredyaranmx/musicapp/internal/admin"
	"github.com/fredyaranmx/musicapp/internal/api"
	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/catalog"
	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/history"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/internal/library"
	"github.com/fredyaranmx/musicapp/internal/reconcile"
	"github.com/fredyaranmx/musicapp/internal/storage"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

type loginResponse struct {
	AccessToken  string          `json:"access_token"`
	RefreshToken string          `json:"refresh_token"`
	TokenType    string          `json:"token_type"`
	User         auth.PublicUser `json:"user"`
}

func testHandler(p *pgxpool.Pool, service *auth.Service, tokens *auth.TokenManager, store api.ObjectStore, ingestService *ingest.Service) http.Handler {
	opts := api.Options{
		Config:  config.Config{Env: "test", JWTIssuer: "musicapp-it"},
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth:    service,
		Tokens:  tokens,
		Storage: store,
		Ingest:  ingestService,
	}
	if p != nil {
		opts.Catalog = catalog.New(p)
		opts.Library = library.New(p)
		opts.History = history.New(p)
		opts.Admin = admin.New(p)
		opts.Reconcile = reconcile.New(p)
	}
	return api.New(opts)
}

func doJSON(t *testing.T, h http.Handler, method, path, bearer string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func mustLoginAdmin(t *testing.T, h http.Handler, username, password, secret string) loginResponse {
	t.Helper()
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rr := doJSON(t, h, http.MethodPost, "/v1/auth/login", "", map[string]string{
		"username":    username,
		"password":    password,
		"totp_code":   code,
		"device_name": "integration-http",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("login admin = %d: %s", rr.Code, rr.Body.String())
	}
	var login loginResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	if login.AccessToken == "" || login.RefreshToken == "" {
		t.Fatalf("tokens vacíos: %+v", login)
	}
	return login
}

func TestAdminHTTPFlowAgainstPostgres(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	service, tokens := newAuthService(p)
	h := testHandler(p, service, tokens, nil, nil)

	username := "itweb_" + uniqueSuffix(t)
	created, err := service.CreateUser(ctx, username, testPassword, auth.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteUsers(t, p, created.User.ID)

	// TOTP incorrecto.
	rr := doJSON(t, h, http.MethodPost, "/v1/auth/login", "", map[string]string{
		"username": username, "password": testPassword, "totp_code": "000000",
	})
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("login con TOTP malo = %d", rr.Code)
	}

	login := mustLoginAdmin(t, h, username, testPassword, created.TOTPSecret)
	if login.User.Username != username || login.User.Role != auth.RoleAdmin {
		t.Fatalf("usuario de login = %+v", login.User)
	}

	// /v1/me
	rr = doJSON(t, h, http.MethodGet, "/v1/me", login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("me = %d: %s", rr.Code, rr.Body.String())
	}

	// Listado de usuarios como admin.
	rr = doJSON(t, h, http.MethodGet, "/v1/admin/users", login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("admin users = %d: %s", rr.Code, rr.Body.String())
	}
	var users struct {
		Users []auth.PublicUser `json:"users"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &users); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, u := range users.Users {
		if u.ID == created.User.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("el admin recién creado no aparece en el listado")
	}

	// Reset de TOTP de otro usuario: no puede reiniciarse el propio.
	rr = doJSON(t, h, http.MethodPost, "/v1/admin/users/"+created.User.ID+"/totp/reset", login.AccessToken, nil)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("reset TOTP propio = %d: %s", rr.Code, rr.Body.String())
	}
	listenerName := "itlst_" + uniqueSuffix(t)
	listener, err := service.CreateUser(ctx, listenerName, testPassword, auth.RoleListener)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteUsers(t, p, listener.User.ID)
	rr = doJSON(t, h, http.MethodPost, "/v1/admin/users/"+listener.User.ID+"/totp/reset", login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("reset TOTP ajeno = %d: %s", rr.Code, rr.Body.String())
	}
	var reset struct {
		TOTPSecret string `json:"totp_secret"`
		TOTPURL    string `json:"totp_url"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &reset); err != nil {
		t.Fatal(err)
	}
	if reset.TOTPSecret == "" || reset.TOTPSecret == listener.TOTPSecret || reset.TOTPURL == "" {
		t.Fatalf("reset TOTP inesperado: %+v", reset)
	}
	code, err := totp.GenerateCode(reset.TOTPSecret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	rr = doJSON(t, h, http.MethodPost, "/v1/auth/login", "", map[string]string{
		"username": listenerName, "password": testPassword, "totp_code": code,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("login con TOTP nuevo = %d: %s", rr.Code, rr.Body.String())
	}

	// Logout revoca y el refresh deja de servir.
	rr = doJSON(t, h, http.MethodPost, "/v1/auth/logout", login.AccessToken, nil)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("logout = %d", rr.Code)
	}
	rr = doJSON(t, h, http.MethodPost, "/v1/auth/refresh", "", map[string]string{
		"refresh_token": login.RefreshToken,
	})
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("refresh tras logout = %d", rr.Code)
	}
}

// TestIngestHTTPEndToEnd recorre el flujo real que usará el CLI: autenticación
// de admin, check por SHA, presign, PUT a B2, complete y verificación en DB.
func TestIngestHTTPEndToEnd(t *testing.T) {
	p := requireDB(t)

	bucket := os.Getenv("MUSICAPP_TEST_B2_BUCKET")
	keyID := os.Getenv("MUSICAPP_TEST_B2_KEY_ID")
	appKey := os.Getenv("MUSICAPP_TEST_B2_APP_KEY")
	if bucket == "" || keyID == "" || appKey == "" {
		t.Skip("faltan credenciales MUSICAPP_TEST_B2_*; se omite el E2E de ingesta")
	}

	ctx := context.Background()
	service, tokens := newAuthService(p)
	b2, err := storage.New(ctx, config.Config{
		B2Endpoint:     os.Getenv("MUSICAPP_TEST_B2_ENDPOINT"),
		B2Region:       os.Getenv("MUSICAPP_TEST_B2_REGION"),
		B2Bucket:       bucket,
		B2KeyID:        keyID,
		B2AppKey:       appKey,
		B2UsePathStyle: true,
	})
	if err != nil {
		t.Fatalf("cliente B2: %v", err)
	}
	h := testHandler(p, service, tokens, b2, ingest.New(p))

	suffix := uniqueSuffix(t)
	username := "ite2e_" + suffix
	created, err := service.CreateUser(ctx, username, testPassword, auth.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteUsers(t, p, created.User.ID)
	login := mustLoginAdmin(t, h, username, testPassword, created.TOTPSecret)

	artist := "IT E2E Artist " + suffix
	album := "IT E2E Album " + suffix
	genre := "ITGenreE2E " + suffix
	var shaBytes [32]byte
	if _, err := rand.Read(shaBytes[:]); err != nil {
		t.Fatal(err)
	}
	sha := hex.EncodeToString(shaBytes[:])
	payload := []byte("ID3\x03\x00\x00\x00\x00\x00\x00 e2e-integration-audio")

	track := manifest.Track{
		SHA256: sha,
		Path:   `C:\test\` + suffix + `\01 - E2E.mp3`,
		Size:   int64(len(payload)),
		Tech: manifest.Tech{
			DurationSec: 200.25,
			Bitrate:     320,
			SampleRate:  44100,
			Channels:    2,
		},
		Tags: manifest.Tags{
			Version:     "ID3v2.3",
			Title:       "E2E " + suffix,
			Artist:      artist,
			AlbumArtist: artist,
			Album:       album,
			Date:        "2026",
			Genre:       genre,
			Track:       "1/1",
			Disc:        "1/1",
		},
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		exec := func(sql string, args ...any) {
			if _, err := p.Exec(cleanupCtx, sql, args...); err != nil {
				t.Logf("limpieza (%s): %v", sql, err)
			}
		}
		exec(`DELETE FROM releases WHERE album_artist_id = (SELECT id FROM artists WHERE name = $1)`, artist)
		exec(`DELETE FROM track_files WHERE sha256 = $1`, sha)
		exec(`DELETE FROM recordings WHERE id = (SELECT id FROM recordings WHERE title = $1)`, track.Tags.Title)
		exec(`DELETE FROM artists WHERE name = $1`, artist)
		exec(`DELETE FROM genres WHERE name = $1`, genre)
		if err := b2.DeleteObject(cleanupCtx, storage.AudioKey(sha)); err != nil {
			t.Logf("limpieza B2: %v", err)
		}
	}()

	// check: debe faltar.
	rr := doJSON(t, h, http.MethodPost, "/v1/ingest/check", login.AccessToken, map[string]any{"hashes": []string{sha}})
	if rr.Code != http.StatusOK {
		t.Fatalf("check = %d: %s", rr.Code, rr.Body.String())
	}
	var check struct {
		Existing []string `json:"existing"`
		Missing  []string `json:"missing"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &check); err != nil {
		t.Fatal(err)
	}
	if len(check.Missing) != 1 || len(check.Existing) != 0 {
		t.Fatalf("check inicial = %+v", check)
	}

	// presign simple.
	rr = doJSON(t, h, http.MethodPost, "/v1/ingest/presign", login.AccessToken, map[string]any{
		"sha256": sha,
		"size":   len(payload),
		"parts":  1,
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("presign = %d: %s", rr.Code, rr.Body.String())
	}
	var presign struct {
		Mode string `json:"mode"`
		Key  string `json:"key"`
		URL  string `json:"url"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &presign); err != nil {
		t.Fatal(err)
	}
	if presign.Mode != "single" || presign.URL == "" || presign.Key != storage.AudioKey(sha) {
		t.Fatalf("presign inesperado = %+v", presign)
	}

	// PUT real a B2.
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, presign.URL, bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = int64(len(payload))
	req.Header.Set("Content-Type", "audio/mpeg")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT a B2: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("PUT a B2 = %d: %s", resp.StatusCode, body)
	}

	// complete.
	rr = doJSON(t, h, http.MethodPost, "/v1/ingest/complete", login.AccessToken, track)
	if rr.Code != http.StatusCreated {
		t.Fatalf("complete = %d: %s", rr.Code, rr.Body.String())
	}
	var completed struct {
		Track ingest.Result `json:"track"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &completed); err != nil {
		t.Fatal(err)
	}
	if completed.Track.ReleaseID == "" || completed.Track.TrackFileID == "" {
		t.Fatalf("resultado incompleto = %+v", completed.Track)
	}
	if completed.Track.Existing {
		t.Fatal("el primer complete no debería ser existente")
	}

	// Repetir complete es idempotente.
	rr = doJSON(t, h, http.MethodPost, "/v1/ingest/complete", login.AccessToken, track)
	if rr.Code != http.StatusOK {
		t.Fatalf("complete repetido = %d: %s", rr.Code, rr.Body.String())
	}
	var repeated struct {
		Track ingest.Result `json:"track"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &repeated); err != nil {
		t.Fatal(err)
	}
	if !repeated.Track.Existing || repeated.Track.TrackFileID != completed.Track.TrackFileID {
		t.Fatalf("complete repetido = %+v", repeated.Track)
	}

	var files, links int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM track_files WHERE sha256 = $1`, sha).Scan(&files); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, `
		SELECT count(*) FROM release_track_files rf
		JOIN track_files tf ON tf.id = rf.track_file_id
		WHERE tf.sha256 = $1`, sha).Scan(&links); err != nil {
		t.Fatal(err)
	}
	if files != 1 || links != 1 {
		t.Fatalf("esperaba files=1 links=1, obtuve %d/%d", files, links)
	}
}
