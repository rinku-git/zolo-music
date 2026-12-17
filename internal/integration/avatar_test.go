//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/storage"
	"github.com/fredyaranmx/musicapp/internal/testutil"
)

// avatarStore envuelve presignStore y registra las escrituras y borrados para
// comprobar el ciclo de vida de la foto sin depender de B2 real.
type avatarStore struct {
	presignStore
	mu      sync.Mutex
	puts    map[string][]byte
	deleted []string
}

func newAvatarStore() *avatarStore {
	return &avatarStore{puts: map[string][]byte{}}
}

func (a *avatarStore) PutObject(_ context.Context, key, _ string, data []byte) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.puts[key] = append([]byte(nil), data...)
	return nil
}

func (a *avatarStore) DeleteObject(_ context.Context, key string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.deleted = append(a.deleted, key)
	delete(a.puts, key)
	return nil
}

func (a *avatarStore) wasDeleted(key string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, k := range a.deleted {
		if k == key {
			return true
		}
	}
	return false
}

func (a *avatarStore) putBytes(key string) []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.puts[key]
}

func uploadAvatarReq(t *testing.T, bearer string, data []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("avatar", "avatar.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPut, "/v1/me/avatar", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+bearer)
	return req
}

func TestAvatarHTTPFlow(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	service, tokens := newAuthService(p)
	store := newAvatarStore()
	h := testHandler(p, service, tokens, store, nil)

	suffix := uniqueSuffix(t)
	user, err := service.CreateUser(ctx, "itavatar_"+suffix, testPassword, auth.RoleListener)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteUsers(t, p, user.User.ID)

	type userJSON struct {
		ID        string `json:"id"`
		Username  string `json:"username"`
		AvatarURL string `json:"avatar_url"`
	}
	type loginJSON struct {
		AccessToken string   `json:"access_token"`
		User        userJSON `json:"user"`
	}
	type userWrapper struct {
		User userJSON `json:"user"`
	}
	type meWrapper struct {
		User userJSON `json:"user"`
	}
	doLogin := func() loginJSON {
		rr := doJSON(t, h, http.MethodPost, "/v1/auth/login", "", map[string]string{
			"username": user.User.Username,
			"password": testPassword,
			"platform": "android",
		})
		if rr.Code != http.StatusOK {
			t.Fatalf("login = %d: %s", rr.Code, rr.Body.String())
		}
		var out loginJSON
		if err := json.Unmarshal(rr.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	login := doLogin()
	if login.User.AvatarURL != "" {
		t.Fatalf("avatar_url inicial = %q, quiero vacío", login.User.AvatarURL)
	}
	bearer := login.AccessToken

	// Subir una foto válida.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, uploadAvatarReq(t, bearer, testutil.JPEG(800, 600)))
	if rec.Code != http.StatusOK {
		t.Fatalf("subir avatar = %d: %s", rec.Code, rec.Body.String())
	}
	var uploaded userWrapper
	if err := json.Unmarshal(rec.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	var sha1 string
	if err := p.QueryRow(ctx, `SELECT avatar_sha256 FROM users WHERE id = $1::uuid`, user.User.ID).Scan(&sha1); err != nil {
		t.Fatalf("leer avatar_sha256: %v", err)
	}
	key1 := storage.AvatarKey(user.User.ID, sha1)
	wantURLPart := "https://b2.test/" + key1 + "?firmado=1"
	if uploaded.User.AvatarURL != wantURLPart {
		t.Fatalf("avatar_url = %q, quiero %q", uploaded.User.AvatarURL, wantURLPart)
	}
	put := store.putBytes(key1)
	if len(put) < 4 || put[0] != 0xFF || put[1] != 0xD8 {
		t.Fatalf("la imagen guardada no parece JPEG (%d bytes)", len(put))
	}

	// /v1/me y un login nuevo devuelven la URL firmada actual.
	rr := doJSON(t, h, http.MethodGet, "/v1/me", bearer, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /v1/me = %d: %s", rr.Code, rr.Body.String())
	}
	var me meWrapper
	if err := json.Unmarshal(rr.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if me.User.AvatarURL != wantURLPart {
		t.Fatalf("/v1/me avatar_url = %q", me.User.AvatarURL)
	}
	relogin := doLogin()
	if relogin.User.AvatarURL != wantURLPart {
		t.Fatalf("login avatar_url = %q", relogin.User.AvatarURL)
	}

	// Reemplazar la foto borra la anterior.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, uploadAvatarReq(t, bearer, testutil.JPEG(500, 500)))
	if rec.Code != http.StatusOK {
		t.Fatalf("reemplazar avatar = %d: %s", rec.Code, rec.Body.String())
	}
	var sha2 string
	if err := p.QueryRow(ctx, `SELECT avatar_sha256 FROM users WHERE id = $1::uuid`, user.User.ID).Scan(&sha2); err != nil {
		t.Fatalf("leer avatar_sha256: %v", err)
	}
	if sha2 == "" || sha2 == sha1 {
		t.Fatalf("sha tras reemplazo = %q (antes %q)", sha2, sha1)
	}
	key2 := storage.AvatarKey(user.User.ID, sha2)
	if !store.wasDeleted(key1) {
		t.Fatalf("no se borró la clave anterior %s", key1)
	}
	if len(store.putBytes(key2)) == 0 {
		t.Fatalf("no se guardó la clave nueva %s", key2)
	}

	// Una imagen inválida se rechaza sin tocar la foto actual.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, uploadAvatarReq(t, bearer, []byte("no soy una imagen")))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("avatar inválido = %d: %s", rec.Code, rec.Body.String())
	}
	var afterInvalid string
	if err := p.QueryRow(ctx, `SELECT avatar_sha256 FROM users WHERE id = $1::uuid`, user.User.ID).Scan(&afterInvalid); err != nil {
		t.Fatal(err)
	}
	if afterInvalid != sha2 {
		t.Fatalf("avatar_sha256 cambió tras imagen inválida: %q", afterInvalid)
	}

	// Quitar la foto limpia la columna, borra B2 y devuelve la URL vacía.
	rr = doJSON(t, h, http.MethodDelete, "/v1/me/avatar", bearer, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("DELETE /v1/me/avatar = %d: %s", rr.Code, rr.Body.String())
	}
	var removed userWrapper
	if err := json.Unmarshal(rr.Body.Bytes(), &removed); err != nil {
		t.Fatal(err)
	}
	if removed.User.AvatarURL != "" {
		t.Fatalf("avatar_url tras borrar = %q", removed.User.AvatarURL)
	}
	if !store.wasDeleted(key2) {
		t.Fatalf("no se borró la clave %s", key2)
	}
	var remaining *string
	if err := p.QueryRow(ctx, `SELECT avatar_sha256 FROM users WHERE id = $1::uuid`, user.User.ID).Scan(&remaining); err != nil {
		t.Fatalf("leer avatar_sha256 tras borrar: %v", err)
	}
	if remaining != nil {
		t.Fatalf("avatar_sha256 tras borrar = %q, quiero NULL", *remaining)
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/me", bearer, nil)
	var meAfter meWrapper
	if err := json.Unmarshal(rr.Body.Bytes(), &meAfter); err != nil {
		t.Fatal(err)
	}
	if meAfter.User.AvatarURL != "" {
		t.Fatalf("/v1/me avatar_url tras borrar = %q", meAfter.User.AvatarURL)
	}
	if strings.Contains(string(rr.Body.Bytes()), "avatar_sha256") {
		t.Fatalf("la respuesta expone avatar_sha256: %s", rr.Body.String())
	}
}
