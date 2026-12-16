//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/catalog"
	"github.com/fredyaranmx/musicapp/internal/library"
	"github.com/fredyaranmx/musicapp/pkg/normalize"
)

func loginListener(t *testing.T, h http.Handler, username, password string) loginResponse {
	t.Helper()
	rr := doJSON(t, h, http.MethodPost, "/v1/auth/login", "", map[string]string{
		"username":    username,
		"password":    password,
		"device_name": "integration-library",
	})
	if rr.Code != http.StatusOK {
		t.Fatalf("login listener = %d: %s", rr.Code, rr.Body.String())
	}
	var login loginResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &login); err != nil {
		t.Fatal(err)
	}
	return login
}

func TestLibraryHTTPFlowAgainstPostgres(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	service, tokens := newAuthService(p)
	h := testHandler(p, service, tokens, presignStore{}, nil)

	suffix := uniqueSuffix(t)
	owner, err := service.CreateUser(ctx, "itlib_"+suffix, testPassword, auth.RoleListener)
	if err != nil {
		t.Fatal(err)
	}
	other, err := service.CreateUser(ctx, "itlib2_"+suffix, testPassword, auth.RoleListener)
	if err != nil {
		t.Fatal(err)
	}

	title := "IT Library " + suffix
	var rec1, rec2 string
	for i, id := range []*string{&rec1, &rec2} {
		recTitle := title
		if i == 1 {
			recTitle += " B"
		}
		if err := p.QueryRow(ctx, `
			INSERT INTO recordings (title, title_norm, duration_ms)
			VALUES ($1, $2, $3) RETURNING id`,
			recTitle, normalize.Key(recTitle), 180000+i).Scan(id); err != nil {
			t.Fatalf("crear grabación: %v", err)
		}
	}

	// Una edición con archivo y carátula para comprobar `has_file` y `art_url`.
	artKey := "art/it-library-" + suffix + ".jpg"
	artSha := strings.Repeat("a", 64)
	var releaseID, trackID, fileID string
	if err := p.QueryRow(ctx, `
		INSERT INTO releases (title, title_norm)
		VALUES ($1, $2) RETURNING id`,
		title, normalize.Key(title)).Scan(&releaseID); err != nil {
		t.Fatalf("crear edición: %v", err)
	}
	if err := p.QueryRow(ctx, `
		INSERT INTO release_tracks (release_id, recording_id, track_no)
		VALUES ($1, $2, 1) RETURNING id`,
		releaseID, rec1).Scan(&trackID); err != nil {
		t.Fatalf("crear pista de edición: %v", err)
	}
	if err := p.QueryRow(ctx, `
		INSERT INTO track_files (sha256, size_bytes, storage_key, art_key)
		VALUES ($1, 1024, $2, $3) RETURNING id`,
		artSha, "audio/it-library-"+suffix+".mp3", artKey).Scan(&fileID); err != nil {
		t.Fatalf("crear archivo de pista: %v", err)
	}
	if _, err := p.Exec(ctx, `
		INSERT INTO release_track_files (release_track_id, track_file_id)
		VALUES ($1, $2)`, trackID, fileID); err != nil {
		t.Fatalf("vincular archivo con pista: %v", err)
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if _, err := p.Exec(cleanupCtx,
			`DELETE FROM playlists WHERE owner_id = ANY($1::uuid[])`,
			[]string{owner.User.ID, other.User.ID}); err != nil {
			t.Logf("limpieza de listas: %v", err)
		}
		if _, err := p.Exec(cleanupCtx,
			`DELETE FROM releases WHERE id = $1`, releaseID); err != nil {
			t.Logf("limpieza de edición: %v", err)
		}
		if _, err := p.Exec(cleanupCtx,
			`DELETE FROM track_files WHERE sha256 = $1`, artSha); err != nil {
			t.Logf("limpieza de archivo: %v", err)
		}
		if _, err := p.Exec(cleanupCtx,
			`DELETE FROM recordings WHERE id = ANY($1::uuid[])`,
			[]string{rec1, rec2}); err != nil {
			t.Logf("limpieza de grabaciones: %v", err)
		}
		deleteUsers(t, p, owner.User.ID, other.User.ID)
	}()

	login := loginListener(t, h, owner.User.Username, testPassword)
	otherLogin := loginListener(t, h, other.User.Username, testPassword)
	bearer := login.AccessToken

	// Sin token no hay acceso a la biblioteca.
	if rr := doJSON(t, h, http.MethodGet, "/v1/favorites", "", nil); rr.Code != http.StatusUnauthorized {
		t.Fatalf("favoritos sin token = %d", rr.Code)
	}

	// Favoritos vacíos: el JSON debe ser un arreglo, no null.
	rr := doJSON(t, h, http.MethodGet, "/v1/favorites", bearer, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("favoritos iniciales = %d: %s", rr.Code, rr.Body.String())
	}
	var favPage struct {
		Favorites []library.Recording `json:"favorites"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &favPage); err != nil {
		t.Fatal(err)
	}
	if favPage.Favorites == nil || len(favPage.Favorites) != 0 {
		t.Fatalf("favoritos iniciales = %+v", favPage.Favorites)
	}

	// Alta idempotente y validación de ids.
	for i := 0; i < 2; i++ {
		rr = doJSON(t, h, http.MethodPut, "/v1/favorites/"+rec1, bearer, nil)
		if rr.Code != http.StatusNoContent {
			t.Fatalf("marcar favorito #%d = %d: %s", i, rr.Code, rr.Body.String())
		}
	}
	if rr = doJSON(t, h, http.MethodPut,
		"/v1/favorites/00000000-0000-0000-0000-000000000000", bearer, nil); rr.Code != http.StatusNotFound {
		t.Fatalf("favorito inexistente = %d", rr.Code)
	}
	if rr = doJSON(t, h, http.MethodPut, "/v1/favorites/no-es-uuid", bearer, nil); rr.Code != http.StatusBadRequest {
		t.Fatalf("favorito con id inválido = %d", rr.Code)
	}

	rr = doJSON(t, h, http.MethodGet, "/v1/favorites", bearer, nil)
	if err := json.Unmarshal(rr.Body.Bytes(), &favPage); err != nil {
		t.Fatal(err)
	}
	if len(favPage.Favorites) != 1 || favPage.Favorites[0].ID != rec1 {
		t.Fatalf("favoritos = %+v", favPage.Favorites)
	}
	if favPage.Favorites[0].Title != title {
		t.Fatalf("favorito con datos incompletos: %+v", favPage.Favorites[0])
	}
	if !favPage.Favorites[0].HasFile {
		t.Fatalf("el favorito debería tener archivo: %+v", favPage.Favorites[0])
	}
	if !strings.Contains(favPage.Favorites[0].ArtURL, artKey) {
		t.Fatalf("art_url del favorito = %q, se esperaba la clave %q",
			favPage.Favorites[0].ArtURL, artKey)
	}

	if rr = doJSON(t, h, http.MethodDelete, "/v1/favorites/"+rec1, bearer, nil); rr.Code != http.StatusNoContent {
		t.Fatalf("quitar favorito = %d", rr.Code)
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/favorites", bearer, nil)
	if err := json.Unmarshal(rr.Body.Bytes(), &favPage); err != nil {
		t.Fatal(err)
	}
	if len(favPage.Favorites) != 0 {
		t.Fatalf("favoritos tras borrar = %+v", favPage.Favorites)
	}

	// Biblioteca de álbumes: el flag viaja en el detalle y es por usuario.
	if rr = doJSON(t, h, http.MethodPut,
		"/v1/releases/"+releaseID+"/favorite", "", nil); rr.Code != http.StatusUnauthorized {
		t.Fatalf("biblioteca de álbumes sin token = %d", rr.Code)
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/releases/"+releaseID, bearer, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("detalle de edición = %d: %s", rr.Code, rr.Body.String())
	}
	var releaseDetail catalog.ReleaseDetail
	if err := json.Unmarshal(rr.Body.Bytes(), &releaseDetail); err != nil {
		t.Fatal(err)
	}
	if releaseDetail.Favorited {
		t.Fatalf("la edición no debería estar en la biblioteca: %+v", releaseDetail)
	}
	for i := 0; i < 2; i++ {
		rr = doJSON(t, h, http.MethodPut, "/v1/releases/"+releaseID+"/favorite", bearer, nil)
		if rr.Code != http.StatusNoContent {
			t.Fatalf("guardar edición #%d = %d: %s", i, rr.Code, rr.Body.String())
		}
	}
	if rr = doJSON(t, h, http.MethodPut,
		"/v1/releases/00000000-0000-0000-0000-000000000000/favorite", bearer, nil); rr.Code != http.StatusNotFound {
		t.Fatalf("edición inexistente en biblioteca = %d", rr.Code)
	}
	if rr = doJSON(t, h, http.MethodPut, "/v1/releases/no-es-uuid/favorite", bearer, nil); rr.Code != http.StatusBadRequest {
		t.Fatalf("edición con id inválido = %d", rr.Code)
	}

	rr = doJSON(t, h, http.MethodGet, "/v1/releases/"+releaseID, bearer, nil)
	if err := json.Unmarshal(rr.Body.Bytes(), &releaseDetail); err != nil {
		t.Fatal(err)
	}
	if !releaseDetail.Favorited {
		t.Fatalf("la edición debería estar en la biblioteca: %+v", releaseDetail)
	}
	if len(releaseDetail.Tracks) != 1 {
		t.Fatalf("pistas de la edición = %d", len(releaseDetail.Tracks))
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/releases/"+releaseID, otherLogin.AccessToken, nil)
	if err := json.Unmarshal(rr.Body.Bytes(), &releaseDetail); err != nil {
		t.Fatal(err)
	}
	if releaseDetail.Favorited {
		t.Fatalf("otro usuario ve la edición en su biblioteca: %+v", releaseDetail)
	}
	if rr = doJSON(t, h, http.MethodDelete,
		"/v1/releases/"+releaseID+"/favorite", bearer, nil); rr.Code != http.StatusNoContent {
		t.Fatalf("quitar edición de biblioteca = %d", rr.Code)
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/releases/"+releaseID, bearer, nil)
	if err := json.Unmarshal(rr.Body.Bytes(), &releaseDetail); err != nil {
		t.Fatal(err)
	}
	if releaseDetail.Favorited {
		t.Fatalf("la edición sigue en la biblioteca: %+v", releaseDetail)
	}

	// Listas: crear, añadir, leer, renombrar y borrar.
	rr = doJSON(t, h, http.MethodPost, "/v1/playlists", bearer, map[string]string{
		"title":       "  Mi lista " + suffix + "  ",
		"description": "pruebas",
	})
	if rr.Code != http.StatusCreated {
		t.Fatalf("crear lista = %d: %s", rr.Code, rr.Body.String())
	}
	var playlist library.Playlist
	if err := json.Unmarshal(rr.Body.Bytes(), &playlist); err != nil {
		t.Fatal(err)
	}
	if playlist.ID == "" || playlist.Title != "Mi lista "+suffix || playlist.ItemCount != 0 {
		t.Fatalf("lista creada = %+v", playlist)
	}

	if rr = doJSON(t, h, http.MethodPost, "/v1/playlists", bearer,
		map[string]string{"title": "   "}); rr.Code != http.StatusBadRequest {
		t.Fatalf("lista con título vacío = %d", rr.Code)
	}

	for i, rec := range []string{rec1, rec2} {
		rr = doJSON(t, h, http.MethodPost, "/v1/playlists/"+playlist.ID+"/items", bearer,
			map[string]string{"recording_id": rec})
		if rr.Code != http.StatusCreated {
			t.Fatalf("agregar pista %d = %d: %s", i, rr.Code, rr.Body.String())
		}
		var item library.PlaylistItem
		if err := json.Unmarshal(rr.Body.Bytes(), &item); err != nil {
			t.Fatal(err)
		}
		if item.Position != i+1 || item.RecordingID != rec {
			t.Fatalf("pista agregada = %+v", item)
		}
	}
	if rr = doJSON(t, h, http.MethodPost, "/v1/playlists/"+playlist.ID+"/items", bearer,
		map[string]string{"recording_id": "00000000-0000-0000-0000-000000000000"}); rr.Code != http.StatusNotFound {
		t.Fatalf("pista inexistente = %d", rr.Code)
	}

	rr = doJSON(t, h, http.MethodGet, "/v1/playlists/"+playlist.ID, bearer, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("detalle de lista = %d: %s", rr.Code, rr.Body.String())
	}
	var detail library.PlaylistDetail
	if err := json.Unmarshal(rr.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.ItemCount != 2 || len(detail.Items) != 2 {
		t.Fatalf("detalle de lista = %+v", detail)
	}
	if detail.Items[0].RecordingID != rec1 || detail.Items[1].RecordingID != rec2 {
		t.Fatalf("orden de la lista = %+v", detail.Items)
	}
	if !detail.Items[0].HasFile || !strings.Contains(detail.Items[0].ArtURL, artKey) {
		t.Fatalf("pista de lista sin archivo o carátula: %+v", detail.Items[0])
	}

	// Otro usuario no puede ver ni tocar la lista.
	if rr = doJSON(t, h, http.MethodGet,
		"/v1/playlists/"+playlist.ID, otherLogin.AccessToken, nil); rr.Code != http.StatusNotFound {
		t.Fatalf("lista ajena = %d", rr.Code)
	}
	if rr = doJSON(t, h, http.MethodDelete,
		"/v1/playlists/"+playlist.ID, otherLogin.AccessToken, nil); rr.Code != http.StatusNotFound {
		t.Fatalf("borrar lista ajena = %d", rr.Code)
	}

	rr = doJSON(t, h, http.MethodGet, "/v1/playlists", bearer, nil)
	var listPage struct {
		Playlists []library.Playlist `json:"playlists"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &listPage); err != nil {
		t.Fatal(err)
	}
	if len(listPage.Playlists) != 1 || listPage.Playlists[0].ItemCount != 2 {
		t.Fatalf("listado de listas = %+v", listPage.Playlists)
	}

	rr = doJSON(t, h, http.MethodPatch, "/v1/playlists/"+playlist.ID, bearer,
		map[string]string{"title": "Renombrada " + suffix})
	if rr.Code != http.StatusOK {
		t.Fatalf("renombrar lista = %d: %s", rr.Code, rr.Body.String())
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &playlist); err != nil {
		t.Fatal(err)
	}
	if playlist.Title != "Renombrada "+suffix {
		t.Fatalf("lista renombrada = %+v", playlist)
	}
	if rr = doJSON(t, h, http.MethodPatch, "/v1/playlists/"+playlist.ID, bearer,
		map[string]string{}); rr.Code != http.StatusBadRequest {
		t.Fatalf("patch vacío = %d", rr.Code)
	}

	// Quitar una pista y borrar la lista.
	itemID := detail.Items[0].ID
	if rr = doJSON(t, h, http.MethodDelete,
		"/v1/playlists/"+playlist.ID+"/items/"+itemID, bearer, nil); rr.Code != http.StatusNoContent {
		t.Fatalf("quitar pista = %d: %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/playlists/"+playlist.ID, bearer, nil)
	if err := json.Unmarshal(rr.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.ItemCount != 1 || len(detail.Items) != 1 || detail.Items[0].RecordingID != rec2 {
		t.Fatalf("lista tras quitar pista = %+v", detail)
	}

	if rr = doJSON(t, h, http.MethodDelete, "/v1/playlists/"+playlist.ID, bearer, nil); rr.Code != http.StatusNoContent {
		t.Fatalf("borrar lista = %d", rr.Code)
	}
	if rr = doJSON(t, h, http.MethodGet, "/v1/playlists/"+playlist.ID, bearer, nil); rr.Code != http.StatusNotFound {
		t.Fatalf("lista borrada = %d", rr.Code)
	}
}
