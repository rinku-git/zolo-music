//go:build integration

// Tests de integración contra PostgreSQL real (y B2 si hay credenciales).
//
// Ejecutar con:
//
//	$env:MUSICAPP_TEST_DATABASE_URL = "postgres://musicapp:...@localhost:5432/musicapp_test?sslmode=disable"
//	go test -tags=integration ./internal/integration
//
// Sin MUSICAPP_TEST_DATABASE_URL los tests se saltan, para que `go test ./...`
// siga funcionando en máquinas sin PostgreSQL.
package integration_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp/totp"

	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/db"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/internal/storage"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

const testPassword = "integration-password-123"

var (
	poolOnce sync.Once
	pool     *pgxpool.Pool
	poolErr  error
)

// requireDB devuelve el pool de test, aplicando migraciones una sola vez.
func requireDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := strings.TrimSpace(os.Getenv("MUSICAPP_TEST_DATABASE_URL"))
	if url == "" {
		t.Skip("MUSICAPP_TEST_DATABASE_URL no está definida; se omiten los tests de integración")
	}

	poolOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := db.MigrateUp(ctx, url); err != nil {
			poolErr = fmt.Errorf("migraciones: %w", err)
			return
		}
		pool, poolErr = db.Open(ctx, url)
	})
	if poolErr != nil {
		t.Fatalf("preparar base de test: %v", poolErr)
	}
	return pool
}

func uniqueSuffix(t *testing.T) string {
	t.Helper()
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(b[:])
}

func newAuthService(p *pgxpool.Pool) (*auth.Service, *auth.TokenManager) {
	tokens := auth.NewTokenManager("integration-secret-suficientemente-largo", "musicapp-it", 15*time.Minute)
	return auth.NewService(db.NewAuthStore(p), tokens, time.Hour), tokens
}

func deleteUsers(t *testing.T, p *pgxpool.Pool, ids ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, id := range ids {
		if _, err := p.Exec(ctx, `DELETE FROM users WHERE id = $1::uuid`, id); err != nil {
			t.Logf("limpieza de usuario %s: %v", id, err)
		}
	}
}

func TestAuthAgainstPostgres(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	service, tokens := newAuthService(p)

	suffix := uniqueSuffix(t)
	username := "it_" + suffix
	created, err := service.CreateUser(ctx, username, testPassword, auth.RoleListener)
	if err != nil {
		t.Fatalf("crear usuario: %v", err)
	}
	defer deleteUsers(t, p, created.User.ID)

	// Credenciales incorrectas.
	if _, err := service.Login(ctx, auth.LoginInput{Username: username, Password: "incorrecta"}); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("login con contraseña mala: %v", err)
	}

	login, err := service.Login(ctx, auth.LoginInput{
		Username:   strings.ToUpper(username),
		Password:   testPassword,
		DeviceName: "integration-test",
		Platform:   "windows",
	})
	if err != nil {
		t.Fatalf("login: %v", err)
	}

	claims, err := tokens.Parse(login.AccessToken)
	if err != nil {
		t.Fatalf("parse access token: %v", err)
	}
	if claims.Subject != created.User.ID || claims.Role != auth.RoleListener || claims.SessionID == "" {
		t.Fatalf("claims inesperados: %+v", claims)
	}

	// El refresh rota y el anterior deja de servir.
	refreshed, err := service.Refresh(ctx, auth.RefreshInput{RefreshToken: login.RefreshToken})
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if refreshed.RefreshToken == login.RefreshToken {
		t.Fatal("el refresh token no rotó")
	}
	if _, err := service.Refresh(ctx, auth.RefreshInput{RefreshToken: login.RefreshToken}); !errors.Is(err, auth.ErrSessionInvalid) {
		t.Fatalf("reuso del refresh viejo: %v", err)
	}

	// Logout revoca la sesión y el refresh deja de funcionar.
	if err := service.Logout(ctx, claims.SessionID); err != nil {
		t.Fatalf("logout: %v", err)
	}
	var revoked bool
	if err := p.QueryRow(ctx, `SELECT revoked_at IS NOT NULL FROM sessions WHERE id = $1::uuid`, claims.SessionID).Scan(&revoked); err != nil {
		t.Fatalf("leer sesión: %v", err)
	}
	if !revoked {
		t.Fatal("la sesión no quedó revocada")
	}
	if _, err := service.Refresh(ctx, auth.RefreshInput{RefreshToken: refreshed.RefreshToken}); !errors.Is(err, auth.ErrSessionInvalid) {
		t.Fatalf("refresh tras logout: %v", err)
	}
}

func TestAdminRequiresTOTPAgainstPostgres(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	service, _ := newAuthService(p)

	username := "itadmin_" + uniqueSuffix(t)
	created, err := service.CreateUser(ctx, username, testPassword, auth.RoleAdmin)
	if err != nil {
		t.Fatalf("crear admin: %v", err)
	}
	defer deleteUsers(t, p, created.User.ID)

	if created.TOTPSecret == "" || created.TOTPURL == "" {
		t.Fatal("el admin se creó sin TOTP")
	}

	if _, err := service.Login(ctx, auth.LoginInput{Username: username, Password: testPassword}); !errors.Is(err, auth.ErrTOTPRequired) {
		t.Fatalf("login de admin sin código: %v", err)
	}
	if _, err := service.Login(ctx, auth.LoginInput{Username: username, Password: testPassword, TOTPCode: "000000"}); !errors.Is(err, auth.ErrTOTPInvalid) {
		t.Fatalf("login de admin con código inválido: %v", err)
	}

	code, err := totp.GenerateCode(created.TOTPSecret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	login, err := service.Login(ctx, auth.LoginInput{Username: username, Password: testPassword, TOTPCode: code})
	if err != nil {
		t.Fatalf("login de admin con TOTP: %v", err)
	}

	// Desactivar la cuenta invalida el refresh y el usuario deja de entrar.
	disabled := true
	if _, err := service.UpdateUser(ctx, created.User.ID, nil, &disabled, false); err != nil {
		t.Fatalf("desactivar: %v", err)
	}
	if _, err := service.Refresh(ctx, auth.RefreshInput{RefreshToken: login.RefreshToken}); !errors.Is(err, auth.ErrSessionInvalid) {
		t.Fatalf("refresh de admin desactivado: %v", err)
	}
	if _, err := service.Login(ctx, auth.LoginInput{Username: username, Password: testPassword, TOTPCode: code}); !errors.Is(err, auth.ErrUserDisabled) {
		t.Fatalf("login de admin desactivado: %v", err)
	}
}

func TestIngestRegisterAgainstPostgres(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	service := ingest.New(p)

	suffix := uniqueSuffix(t)
	artist := "IT Artist " + suffix
	album := "IT Album " + suffix
	genre := "ITGenre " + suffix

	var shaBytes [32]byte
	if _, err := rand.Read(shaBytes[:]); err != nil {
		t.Fatal(err)
	}
	sha := hex.EncodeToString(shaBytes[:])

	track := manifest.Track{
		SHA256: sha,
		Path:   `C:\test\` + suffix + `\01 - Cancion.mp3`,
		Size:   123456,
		Tech: manifest.Tech{
			DurationSec: 180.5,
			Bitrate:     320,
			SampleRate:  44100,
			Channels:    2,
		},
		Tags: manifest.Tags{
			Version:     "ID3v2.3",
			Title:       "Cancion de integracion " + suffix,
			Artist:      artist,
			AlbumArtist: artist,
			Album:       album,
			Date:        "2026",
			Genre:       genre,
			Track:       "1/1",
			Disc:        "1/1",
		},
	}

	existing, missing, err := service.Check(ctx, []string{sha})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if len(existing) != 0 || len(missing) != 1 {
		t.Fatalf("check inicial: existing=%v missing=%v", existing, missing)
	}

	first, err := service.Register(ctx, track)
	if err != nil {
		t.Fatalf("registrar: %v", err)
	}
	if first.Existing {
		t.Fatal("el primer registro no debería ser existente")
	}
	if first.ReleaseID == "" || first.ReleaseTrackID == "" || first.RecordingID == "" || first.TrackFileID == "" {
		t.Fatalf("resultado incompleto: %+v", first)
	}

	// Limpieza en orden de dependencias.
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		exec := func(sql string, args ...any) {
			if _, err := p.Exec(ctx, sql, args...); err != nil {
				t.Logf("limpieza (%s): %v", sql, err)
			}
		}
		exec(`DELETE FROM releases WHERE album_artist_id = (SELECT id FROM artists WHERE name = $1)`, artist)
		exec(`DELETE FROM track_files WHERE sha256 = $1`, sha)
		exec(`DELETE FROM recordings WHERE id = $1::uuid`, first.RecordingID)
		exec(`DELETE FROM artists WHERE name = $1`, artist)
		exec(`DELETE FROM genres WHERE name = $1`, genre)
	}()

	// Reintento idempotente por sha256.
	second, err := service.Register(ctx, track)
	if err != nil {
		t.Fatalf("segundo registro: %v", err)
	}
	if !second.Existing {
		t.Fatal("el segundo registro debería ser existente")
	}
	if second.TrackFileID != first.TrackFileID || second.ReleaseTrackID != first.ReleaseTrackID {
		t.Fatalf("el reintento duplicó entidades: %+v vs %+v", first, second)
	}

	// El mismo archivo en otra edición comparte track_file.
	otherAlbum := manifest.Track{
		SHA256: sha,
		Size:   track.Size,
		Path:   `C:\test\` + suffix + `\single.mp3`,
		Tech:   track.Tech,
		Tags:   track.Tags,
	}
	otherAlbum.Tags.Album = "IT Single " + suffix
	otherAlbum.Tags.Track = "1/1"
	third, err := service.Register(ctx, otherAlbum)
	if err != nil {
		t.Fatalf("registrar en otra edición: %v", err)
	}
	if third.TrackFileID != first.TrackFileID {
		t.Fatalf("track_file distinto para el mismo audio: %s vs %s", third.TrackFileID, first.TrackFileID)
	}
	if third.ReleaseTrackID == first.ReleaseTrackID {
		t.Fatal("la segunda edición reutilizó la posición de la primera")
	}

	var files, links, rawTags int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM track_files WHERE sha256 = $1`, sha).Scan(&files); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, `
		SELECT count(*) FROM release_track_files rf
		JOIN track_files tf ON tf.id = rf.track_file_id
		WHERE tf.sha256 = $1`, sha).Scan(&links); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, `SELECT count(*) FROM raw_tags WHERE track_file_id = $1::uuid`, first.TrackFileID).Scan(&rawTags); err != nil {
		t.Fatal(err)
	}
	if files != 1 || links != 2 || rawTags != 1 {
		t.Fatalf("esperaba files=1 links=2 raw_tags=1, obtuve %d/%d/%d", files, links, rawTags)
	}

	// Check ahora lo reporta como existente.
	existing, missing, err = service.Check(ctx, []string{sha})
	if err != nil {
		t.Fatal(err)
	}
	if len(existing) != 1 || len(missing) != 0 {
		t.Fatalf("check final: existing=%v missing=%v", existing, missing)
	}
}

// TestB2PresignRoundTrip solo corre si hay credenciales de un bucket de prueba.
func TestB2PresignRoundTrip(t *testing.T) {
	bucket := os.Getenv("MUSICAPP_TEST_B2_BUCKET")
	keyID := os.Getenv("MUSICAPP_TEST_B2_KEY_ID")
	appKey := os.Getenv("MUSICAPP_TEST_B2_APP_KEY")
	if bucket == "" || keyID == "" || appKey == "" {
		t.Skip("faltan MUSICAPP_TEST_B2_BUCKET/KEY_ID/APP_KEY; se omite la prueba de B2")
	}

	cfg := config.Config{
		B2Endpoint:     os.Getenv("MUSICAPP_TEST_B2_ENDPOINT"),
		B2Region:       os.Getenv("MUSICAPP_TEST_B2_REGION"),
		B2Bucket:       bucket,
		B2KeyID:        keyID,
		B2AppKey:       appKey,
		B2UsePathStyle: true,
	}
	if cfg.B2Region == "" {
		t.Fatal("falta MUSICAPP_TEST_B2_REGION")
	}

	ctx := context.Background()
	client, err := storage.New(ctx, cfg)
	if err != nil {
		t.Fatalf("crear cliente: %v", err)
	}

	objectKey := "it/" + uniqueSuffix(t) + ".mp3"
	payload := []byte("ID3\x03\x00\x00\x00\x00\x00\x00 integration-test")

	putURL, err := client.PresignPut(ctx, objectKey, 2*time.Minute)
	if err != nil {
		t.Fatalf("presign put: %v", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, putURL, bytes.NewReader(payload))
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

	if err := client.HeadObject(ctx, objectKey); err != nil {
		t.Fatalf("head object: %v", err)
	}

	getURL, err := client.PresignGet(ctx, objectKey, 2*time.Minute)
	if err != nil {
		t.Fatalf("presign get: %v", err)
	}
	resp, err = http.Get(getURL)
	if err != nil {
		t.Fatalf("GET de B2: %v", err)
	}
	got, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Equal(got, payload) {
		t.Fatalf("GET de B2 = %d, %d bytes", resp.StatusCode, len(got))
	}

	if err := client.DeleteObject(ctx, objectKey); err != nil {
		t.Logf("limpieza del objeto %s: %v", objectKey, err)
	}
}
