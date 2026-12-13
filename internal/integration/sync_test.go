//go:build integration

package integration_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/fredyaranmx/musicapp/internal/apiclient"
	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/internal/storage"
	"github.com/fredyaranmx/musicapp/internal/syncer"
	"github.com/fredyaranmx/musicapp/internal/syncstate"
	"github.com/fredyaranmx/musicapp/internal/testutil"
)

// TestSyncCLIEndToEnd ejercita el camino real del CLI: login TOTP, hash y tags
// de MP3 sintéticos, presign, PUT a B2, complete en Postgres y reanudación.
func TestSyncCLIEndToEnd(t *testing.T) {
	p := requireDB(t)

	bucket := os.Getenv("MUSICAPP_TEST_B2_BUCKET")
	keyID := os.Getenv("MUSICAPP_TEST_B2_KEY_ID")
	appKey := os.Getenv("MUSICAPP_TEST_B2_APP_KEY")
	if bucket == "" || keyID == "" || appKey == "" {
		t.Skip("faltan credenciales MUSICAPP_TEST_B2_*; se omite el E2E del CLI")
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
	srv := httptest.NewServer(h)
	defer srv.Close()

	suffix := uniqueSuffix(t)
	username := "itsync_" + suffix
	created, err := service.CreateUser(ctx, username, testPassword, auth.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteUsers(t, p, created.User.ID)

	artist := "IT Sync Artist " + suffix
	album := "IT Sync Album " + suffix
	genre := "ITGenreSync " + suffix

	root := t.TempDir()
	albumDir := filepath.Join(root, artist, album)
	files := []struct {
		name  string
		title string
		art   bool
	}{
		{"01 - Uno.mp3", "Uno " + suffix, true},
		{"02 - Dos.mp3", "Dos " + suffix, false},
	}
	shas := make([]string, 0, len(files))
	for i, f := range files {
		frames := []testutil.TextFrame{
			{ID: "TIT2", Value: f.title, Encoding: 3},
			{ID: "TPE1", Value: artist, Encoding: 3},
			{ID: "TPE2", Value: artist, Encoding: 3},
			{ID: "TALB", Value: album, Encoding: 3},
			{ID: "TRCK", Value: itoaTrack(i+1, len(files)), Encoding: 3},
			{ID: "TYER", Value: "2026", Encoding: 3},
			{ID: "TCON", Value: genre, Encoding: 3},
		}
		var pics []testutil.Picture
		if f.art {
			pics = append(pics, testutil.Picture{
				MIME: "image/png", Type: 3, Data: testutil.PNG(600, 600),
			})
		}
		data := testutil.BuildMP3(testutil.BuildV2(3, frames, pics, 64), 2)
		path := filepath.Join(albumDir, f.name)
		if err := os.MkdirAll(albumDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		sha := hex.EncodeToString(sum[:])
		shas = append(shas, sha)
	}

	var artObjects []string
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		exec := func(sql string, args ...any) {
			if _, err := p.Exec(cleanupCtx, sql, args...); err != nil {
				t.Logf("limpieza (%s): %v", sql, err)
			}
		}
		exec(`DELETE FROM releases WHERE album_artist_id = (SELECT id FROM artists WHERE name = $1)`, artist)
		for _, sha := range shas {
			exec(`DELETE FROM track_files WHERE sha256 = $1`, sha)
			if err := b2.DeleteObject(cleanupCtx, storage.AudioKey(sha)); err != nil {
				t.Logf("limpieza B2 (%s): %v", sha, err)
			}
		}
		for _, key := range artObjects {
			if err := b2.DeleteObject(cleanupCtx, key); err != nil {
				t.Logf("limpieza B2 (%s): %v", key, err)
			}
		}
		exec(`DELETE FROM recordings WHERE title LIKE $1`, "%"+suffix)
		exec(`DELETE FROM artists WHERE name = $1`, artist)
		exec(`DELETE FROM genres WHERE name = $1`, genre)
	}()

	code, err := totp.GenerateCode(created.TOTPSecret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	client, err := apiclient.New(srv.URL, apiclient.Options{DeviceName: "it-sync", Platform: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Login(ctx, username, testPassword, code); err != nil {
		t.Fatalf("login: %v", err)
	}

	state, err := syncstate.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer state.Close()

	first, err := syncer.Run(ctx, syncer.Options{
		Root: root, API: client, State: state, Concurrency: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if first.Files != 2 || first.Uploaded != 2 || first.Errors != 0 {
		t.Fatalf("primera sincronización = %+v", first)
	}

	// El audio y la carátula deben existir en B2.
	for _, sha := range shas {
		if err := b2.HeadObject(ctx, storage.AudioKey(sha)); err != nil {
			t.Errorf("audio %s no está en B2: %v", sha, err)
		}
	}
	var artKeys int
	for _, sha := range shas {
		var artKey *string
		if err := p.QueryRow(ctx, `SELECT art_key FROM track_files WHERE sha256 = $1`, sha).Scan(&artKey); err != nil {
			t.Fatal(err)
		}
		if artKey != nil && *artKey != "" {
			artKeys++
			artObjects = append(artObjects, *artKey)
			if err := b2.HeadObject(ctx, *artKey); err != nil {
				t.Errorf("carátula %s no está en B2: %v", *artKey, err)
			}
		}
	}
	if artKeys != 1 {
		t.Errorf("art_keys = %d, esperaba 1", artKeys)
	}

	var releaseTracks int
	if err := p.QueryRow(ctx, `
		SELECT count(*) FROM release_tracks rt
		JOIN releases r ON r.id = rt.release_id
		WHERE r.title = $1`, album).Scan(&releaseTracks); err != nil {
		t.Fatal(err)
	}
	if releaseTracks != 2 {
		t.Errorf("release_tracks = %d, esperaba 2", releaseTracks)
	}

	// Segunda pasada: todo debe omitirse sin volver a subir.
	second, err := syncer.Run(ctx, syncer.Options{
		Root: root, API: client, State: state, Concurrency: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if second.Skipped != 2 || second.Uploaded != 0 || second.Errors != 0 {
		t.Fatalf("segunda sincronización = %+v", second)
	}

	// Borrar el estado local debe re-vincular usando lo que ya está en B2.
	state2, err := syncstate.Open(filepath.Join(t.TempDir(), "state2.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer state2.Close()
	third, err := syncer.Run(ctx, syncer.Options{
		Root: root, API: client, State: state2, Concurrency: 2, SkipExisting: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if third.Linked != 2 || third.Uploaded != 0 || third.Errors != 0 {
		t.Fatalf("tercera sincronización = %+v", third)
	}
}

func itoaTrack(n, total int) string {
	return strconv.Itoa(n) + "/" + strconv.Itoa(total)
}
