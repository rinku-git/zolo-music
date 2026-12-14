//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/internal/storage"
	"github.com/fredyaranmx/musicapp/internal/testutil"
	"github.com/fredyaranmx/musicapp/pkg/normalize"
)

// TestArtistImageEndToEnd sube una imagen por multipart, comprueba las dos
// variantes en B2, la sirve con caché, la ve en el listado y la borra.
func TestArtistImageEndToEnd(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()

	bucket := os.Getenv("MUSICAPP_TEST_B2_BUCKET")
	keyID := os.Getenv("MUSICAPP_TEST_B2_KEY_ID")
	appKey := os.Getenv("MUSICAPP_TEST_B2_APP_KEY")
	if bucket == "" || keyID == "" || appKey == "" {
		t.Skip("faltan MUSICAPP_TEST_B2_BUCKET/KEY_ID/APP_KEY; se omite la imagen de artista")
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
	username := "itart_" + suffix
	created, err := service.CreateUser(ctx, username, testPassword, auth.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteUsers(t, p, created.User.ID)
	login := mustLoginAdmin(t, h, username, testPassword, created.TOTPSecret)

	name := "IT Image Artist " + suffix
	var artistID string
	if err := p.QueryRow(ctx, `
		INSERT INTO artists (name, name_norm) VALUES ($1, $2) RETURNING id`,
		name, normalize.Key(name)).Scan(&artistID); err != nil {
		t.Fatalf("crear artista: %v", err)
	}

	keys := map[string]string{}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		for _, key := range keys {
			if err := client.DeleteObject(cleanup, key); err != nil {
				t.Logf("limpieza B2 %s: %v", key, err)
			}
		}
		if _, err := p.Exec(cleanup, `DELETE FROM artists WHERE id = $1::uuid`, artistID); err != nil {
			t.Logf("limpieza artista: %v", err)
		}
	}()

	// 1. Subida multipart como la hace el panel.
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("art", "artist.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(testutil.JPEG(800, 600)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/admin/artists/"+artistID+"/art", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+login.AccessToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("subir imagen = %d: %s", rec.Code, rec.Body.String())
	}
	var uploaded struct {
		SHA256 string `json:"sha256"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	if len(uploaded.SHA256) != 64 {
		t.Fatalf("sha inesperado: %q", uploaded.SHA256)
	}

	var sha string
	var variantsRaw []byte
	if err := p.QueryRow(ctx, `
		SELECT image_sha256, image_variants FROM artists WHERE id = $1::uuid`,
		artistID).Scan(&sha, &variantsRaw); err != nil {
		t.Fatalf("leer imagen del artista: %v", err)
	}
	if sha != uploaded.SHA256 {
		t.Fatalf("sha en base = %q, API = %q", sha, uploaded.SHA256)
	}
	var variants map[string]string
	if err := json.Unmarshal(variantsRaw, &variants); err != nil {
		t.Fatal(err)
	}
	for _, variant := range []string{"thumb", "full"} {
		key := variants[variant]
		if key == "" {
			t.Fatalf("falta la variante %s: %v", variant, variants)
		}
		keys[variant] = key
		if err := client.HeadObject(ctx, key); err != nil {
			t.Fatalf("objeto %s no está en B2: %v", key, err)
		}
	}

	// 2. Se sirve con caché inmutable y responde 304 con el mismo ETag.
	artReq := httptest.NewRequest(http.MethodGet, "/v1/artists/"+artistID+"/art?variant=thumb", nil)
	artReq.Header.Set("Authorization", "Bearer "+login.AccessToken)
	artRec := httptest.NewRecorder()
	h.ServeHTTP(artRec, artReq)
	if artRec.Code != http.StatusOK {
		t.Fatalf("servir imagen = %d: %s", artRec.Code, artRec.Body.String())
	}
	if ct := artRec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Fatalf("content-type = %q", ct)
	}
	if cache := artRec.Header().Get("Cache-Control"); !strings.Contains(cache, "immutable") {
		t.Fatalf("cache-control = %q", cache)
	}
	etag := artRec.Header().Get("ETag")
	if etag == "" || artRec.Body.Len() == 0 {
		t.Fatalf("respuesta vacía: etag=%q bytes=%d", etag, artRec.Body.Len())
	}
	notModified := httptest.NewRequest(http.MethodGet, "/v1/artists/"+artistID+"/art?variant=thumb", nil)
	notModified.Header.Set("Authorization", "Bearer "+login.AccessToken)
	notModified.Header.Set("If-None-Match", etag)
	nr := httptest.NewRecorder()
	h.ServeHTTP(nr, notModified)
	if nr.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match = %d", nr.Code)
	}

	// 3. El listado por nombre incluye el sha de la imagen.
	listReq := httptest.NewRequest(http.MethodGet, "/v1/artists?limit=50&q="+url.QueryEscape(suffix), nil)
	listReq.Header.Set("Authorization", "Bearer "+login.AccessToken)
	lr := httptest.NewRecorder()
	h.ServeHTTP(lr, listReq)
	if lr.Code != http.StatusOK {
		t.Fatalf("listar artistas = %d: %s", lr.Code, lr.Body.String())
	}
	var page struct {
		Artists []struct {
			ID          string `json:"id"`
			ImageSHA256 string `json:"image_sha256"`
		} `json:"artists"`
	}
	if err := json.Unmarshal(lr.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range page.Artists {
		if a.ID == artistID {
			found = true
			if a.ImageSHA256 != uploaded.SHA256 {
				t.Fatalf("listado sin sha: %+v", a)
			}
		}
	}
	if !found {
		t.Fatalf("el artista no aparece en la búsqueda: %s", lr.Body.String())
	}

	var audits int
	if err := p.QueryRow(ctx, `
		SELECT count(*) FROM admin_audit_log
		WHERE action = 'artist.image.set' AND target_id = $1`, artistID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("auditoría artist.image.set = %d", audits)
	}

	// 4. Borrado: deja de servirse y desaparece del artista.
	delReq := httptest.NewRequest(http.MethodDelete, "/v1/admin/artists/"+artistID+"/art", nil)
	delReq.Header.Set("Authorization", "Bearer "+login.AccessToken)
	dr := httptest.NewRecorder()
	h.ServeHTTP(dr, delReq)
	if dr.Code != http.StatusNoContent {
		t.Fatalf("borrar imagen = %d: %s", dr.Code, dr.Body.String())
	}
	after := httptest.NewRequest(http.MethodGet, "/v1/artists/"+artistID+"/art?variant=thumb", nil)
	after.Header.Set("Authorization", "Bearer "+login.AccessToken)
	ar := httptest.NewRecorder()
	h.ServeHTTP(ar, after)
	if ar.Code != http.StatusNotFound {
		t.Fatalf("imagen tras borrar = %d", ar.Code)
	}
}
