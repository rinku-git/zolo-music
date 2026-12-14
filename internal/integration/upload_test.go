//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/internal/storage"
	"github.com/fredyaranmx/musicapp/internal/testutil"
)

// TestPanelUploadEndToEnd recorre lo que hace el panel: subir el MP3 con una
// URL firmada y luego registrar el catálogo leyendo las etiquetas en el
// servidor. Requiere B2 de prueba.
func TestPanelUploadEndToEnd(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()

	bucket := os.Getenv("MUSICAPP_TEST_B2_BUCKET")
	keyID := os.Getenv("MUSICAPP_TEST_B2_KEY_ID")
	appKey := os.Getenv("MUSICAPP_TEST_B2_APP_KEY")
	if bucket == "" || keyID == "" || appKey == "" {
		t.Skip("faltan MUSICAPP_TEST_B2_BUCKET/KEY_ID/APP_KEY; se omite la subida desde el panel")
	}

	client, err := storage.New(ctx, config.Config{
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

	service, tokens := newAuthService(p)
	h := testHandler(p, service, tokens, client, ingest.New(p))

	suffix := uniqueSuffix(t)
	username := "itupload_" + suffix
	created, err := service.CreateUser(ctx, username, testPassword, auth.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteUsers(t, p, created.User.ID)
	login := mustLoginAdmin(t, h, username, testPassword, created.TOTPSecret)

	artist := "IT Upload Artist " + suffix
	album := "IT Upload Album " + suffix
	genre := "ITUploadGenre " + suffix
	tag := testutil.BuildV2(3, []testutil.TextFrame{
		{ID: "TIT2", Value: "Canción Subida", Encoding: 3},
		{ID: "TPE1", Value: artist, Encoding: 3},
		{ID: "TALB", Value: album, Encoding: 3},
		{ID: "TCON", Value: genre, Encoding: 3},
		{ID: "TRCK", Value: "1/2", Encoding: 3},
		{ID: "TYER", Value: "2026", Encoding: 3},
	}, []testutil.Picture{{
		MIME: "image/jpeg",
		Type: 3,
		Data: testutil.JPEG(600, 600),
	}}, 16)
	data := testutil.BuildMP3(tag, 4)

	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	audioKey := storage.AudioKey(sha)

	// 1. El navegador sube el archivo con la URL firmada.
	putURL, err := client.PresignPut(ctx, audioKey, 2*time.Minute)
	if err != nil {
		t.Fatalf("presign put: %v", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, putURL, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = int64(len(data))
	req.Header.Set("Content-Type", "audio/mpeg")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("PUT a B2: %v", err)
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("PUT a B2 = %d", resp.StatusCode)
	}

	var artKey string
	var recordingID, releaseID string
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
		if recordingID != "" {
			exec(`DELETE FROM recordings WHERE id = $1::uuid`, recordingID)
		}
		exec(`DELETE FROM artists WHERE name = $1`, artist)
		exec(`DELETE FROM genres WHERE name = $1`, genre)
		_ = client.DeleteObject(cleanupCtx, audioKey)
		if artKey != "" {
			_ = client.DeleteObject(cleanupCtx, artKey)
		}
	}()

	// 2. El servidor valida el objeto, extrae etiquetas y registra el catálogo.
	rr := doJSON(t, h, http.MethodPost, "/v1/admin/uploads/complete", login.AccessToken,
		map[string]any{"sha256": sha, "size": len(data), "name": "01 - Cancion.mp3"})
	if rr.Code != http.StatusCreated {
		t.Fatalf("complete = %d: %s", rr.Code, rr.Body.String())
	}
	var completed struct {
		Track struct {
			ReleaseID   string `json:"release_id"`
			RecordingID string `json:"recording_id"`
			Existing    bool   `json:"existing"`
		} `json:"track"`
		Tags struct {
			Title  string `json:"title"`
			Artist string `json:"artist"`
			Album  string `json:"album"`
		} `json:"tags"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &completed); err != nil {
		t.Fatal(err)
	}
	recordingID = completed.Track.RecordingID
	releaseID = completed.Track.ReleaseID
	if recordingID == "" || releaseID == "" || completed.Track.Existing {
		t.Fatalf("resultado inesperado: %+v", completed.Track)
	}
	if completed.Tags.Title != "Canción Subida" || completed.Tags.Artist != artist || completed.Tags.Album != album {
		t.Fatalf("tags = %+v", completed.Tags)
	}

	// 3. Catálogo: archivo con carátula, duración y búsqueda rellenada.
	var sizeBytes int64
	var durationMs *int
	var storedArtKey *string
	if err := p.QueryRow(ctx, `
		SELECT size_bytes, duration_ms, art_key FROM track_files WHERE sha256 = $1`, sha).
		Scan(&sizeBytes, &durationMs, &storedArtKey); err != nil {
		t.Fatal(err)
	}
	if sizeBytes != int64(len(data)) {
		t.Errorf("size_bytes = %d", sizeBytes)
	}
	if durationMs == nil || *durationMs < 3500 {
		t.Errorf("duration_ms = %v", durationMs)
	}
	if storedArtKey == nil || *storedArtKey == "" {
		t.Fatal("la carátula no quedó registrada")
	}
	artKey = *storedArtKey
	if err := client.HeadObject(ctx, artKey); err != nil {
		t.Errorf("la carátula no está en B2: %v", err)
	}

	var hasVector bool
	if err := p.QueryRow(ctx, `
		SELECT search_vector IS NOT NULL FROM recordings WHERE id = $1::uuid`,
		recordingID).Scan(&hasVector); err != nil {
		t.Fatal(err)
	}
	if !hasVector {
		t.Error("el vector de búsqueda no se actualizó")
	}

	var releaseType string
	if err := p.QueryRow(ctx, `SELECT release_type FROM releases WHERE id = $1::uuid`,
		releaseID).Scan(&releaseType); err != nil {
		t.Fatal(err)
	}
	if releaseType != "single" {
		t.Errorf("release_type = %s", releaseType)
	}

	// 4. Reintento idempotente: devuelve 200 y no duplica.
	rr = doJSON(t, h, http.MethodPost, "/v1/admin/uploads/complete", login.AccessToken,
		map[string]any{"sha256": sha, "size": len(data), "name": "otra-vez.mp3"})
	if rr.Code != http.StatusOK {
		t.Fatalf("reintento = %d: %s", rr.Code, rr.Body.String())
	}

	// 5. Un sha que no corresponde al contenido se rechaza.
	bogus := fmt.Sprintf("%064x", 12345)
	bogusKey := storage.AudioKey(bogus)
	if err := client.PutObject(ctx, bogusKey, "audio/mpeg", data); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = client.DeleteObject(cleanupCtx, bogusKey)
	}()
	rr = doJSON(t, h, http.MethodPost, "/v1/admin/uploads/complete", login.AccessToken,
		map[string]any{"sha256": bogus, "size": len(data), "name": "malo.mp3"})
	if rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("sha incorrecto = %d: %s", rr.Code, rr.Body.String())
	}
}
