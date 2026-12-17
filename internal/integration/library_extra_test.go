//go:build integration

package integration_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/catalog"
	"github.com/fredyaranmx/musicapp/pkg/normalize"
)

// Biblioteca: álbumes favoritos, seguir artistas y portada de listas.
func TestLibraryReleasesArtistsFollowAndPlaylistArt(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	authSvc, tokens := newAuthService(p)
	h := testHandler(p, authSvc, tokens, presignStore{}, nil)

	suffix := uniqueSuffix(t)
	user, err := authSvc.CreateUser(ctx, "itlibx_"+suffix, testPassword, auth.RoleListener)
	if err != nil {
		t.Fatal(err)
	}

	title := "IT LibX " + suffix
	artistName := "IT LibX Artist " + suffix
	var artistID, releaseID, recordingID, trackID, fileID string
	if err := p.QueryRow(ctx, `
		INSERT INTO artists (name, name_norm) VALUES ($1, $2) RETURNING id`,
		artistName, normalize.Key(artistName)).Scan(&artistID); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, `
		INSERT INTO recordings (title, title_norm, duration_ms)
		VALUES ($1, $2, 180000) RETURNING id`,
		title, normalize.Key(title)).Scan(&recordingID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, `
		INSERT INTO recording_artists (recording_id, artist_id, role) VALUES ($1, $2, 'primary')`,
		recordingID, artistID); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, `
		INSERT INTO releases (title, title_norm, release_type, year, album_artist_id)
		VALUES ($1, $2, 'album', 2025, $3) RETURNING id`,
		title, normalize.Key(title), artistID).Scan(&releaseID); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, `
		INSERT INTO release_tracks (release_id, recording_id, track_no) VALUES ($1, $2, 1) RETURNING id`,
		releaseID, recordingID).Scan(&trackID); err != nil {
		t.Fatal(err)
	}
	artKey := "art/it-libx-" + suffix + ".jpg"
	sum := sha256.Sum256([]byte("libx|" + suffix))
	sha := hex.EncodeToString(sum[:])
	if err := p.QueryRow(ctx, `
		INSERT INTO track_files (sha256, size_bytes, storage_key, art_key)
		VALUES ($1, 1024, $2, $3) RETURNING id`,
		sha, "audio/it-libx-"+suffix+".mp3", artKey).Scan(&fileID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Exec(ctx, `
		INSERT INTO release_track_files (release_track_id, track_file_id) VALUES ($1, $2)`,
		trackID, fileID); err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, _ = p.Exec(cleanupCtx, `DELETE FROM playlists WHERE owner_id::text = $1`, user.User.ID)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM releases WHERE id = $1`, releaseID)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM track_files WHERE sha256 = $1`, sha)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM recordings WHERE id = $1`, recordingID)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM artists WHERE id = $1`, artistID)
		deleteUsers(t, p, user.User.ID)
	}()

	login := loginListener(t, h, user.User.Username, testPassword)
	bearer := login.AccessToken

	// Álbumes favoritos: vacío al inicio, luego aparece con art_url.
	rr := doJSON(t, h, http.MethodGet, "/v1/favorites/releases", bearer, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("favoritos de ediciones = %d: %s", rr.Code, rr.Body.String())
	}
	var releasesResp struct {
		Releases []catalog.Release `json:"releases"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &releasesResp); err != nil {
		t.Fatal(err)
	}
	if len(releasesResp.Releases) != 0 {
		t.Fatalf("favoritos de ediciones inicial = %+v", releasesResp.Releases)
	}
	if rr := doJSON(t, h, http.MethodPut, "/v1/releases/"+releaseID+"/favorite", bearer, nil); rr.Code != http.StatusNoContent {
		t.Fatalf("guardar edición = %d: %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/favorites/releases", bearer, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("favoritos de ediciones = %d: %s", rr.Code, rr.Body.String())
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &releasesResp); err != nil {
		t.Fatal(err)
	}
	if len(releasesResp.Releases) != 1 || releasesResp.Releases[0].ID != releaseID {
		t.Fatalf("favoritos de ediciones = %+v", releasesResp.Releases)
	}
	if !strings.Contains(releasesResp.Releases[0].ArtURL, artKey) {
		t.Errorf("art_url de edición favorita = %q, quiero contener %q", releasesResp.Releases[0].ArtURL, artKey)
	}

	// Seguir / dejar de seguir artista.
	if rr := doJSON(t, h, http.MethodPut, "/v1/artists/"+artistID+"/follow", bearer, nil); rr.Code != http.StatusNoContent {
		t.Fatalf("seguir artista = %d: %s", rr.Code, rr.Body.String())
	}
	var artistsResp struct {
		Artists []catalog.Artist `json:"artists"`
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/library/artists", bearer, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("artistas seguidos = %d: %s", rr.Code, rr.Body.String())
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &artistsResp); err != nil {
		t.Fatal(err)
	}
	if len(artistsResp.Artists) != 1 || artistsResp.Artists[0].ID != artistID || artistsResp.Artists[0].Name != artistName {
		t.Fatalf("artistas seguidos = %+v", artistsResp.Artists)
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/artists/"+artistID, bearer, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("detalle de artista = %d: %s", rr.Code, rr.Body.String())
	}
	var detail catalog.ArtistDetail
	if err := json.Unmarshal(rr.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if !detail.Following {
		t.Errorf("following en detalle = false, quiero true")
	}
	if rr := doJSON(t, h, http.MethodDelete, "/v1/artists/"+artistID+"/follow", bearer, nil); rr.Code != http.StatusNoContent {
		t.Fatalf("dejar de seguir = %d: %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/artists/"+artistID, bearer, nil)
	if err := json.Unmarshal(rr.Body.Bytes(), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Following {
		t.Errorf("following tras dejar de seguir = true")
	}
	if rr := doJSON(t, h, http.MethodPut, "/v1/artists/00000000-0000-0000-0000-000000000000/follow", bearer, nil); rr.Code != http.StatusNotFound {
		t.Errorf("seguir artista inexistente = %d, quiero 404", rr.Code)
	}

	// Portada de lista: primera pista de la lista.
	rr = doJSON(t, h, http.MethodPost, "/v1/playlists", bearer, map[string]string{"title": "IT LibX List " + suffix})
	if rr.Code != http.StatusCreated {
		t.Fatalf("crear lista = %d: %s", rr.Code, rr.Body.String())
	}
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if rr := doJSON(t, h, http.MethodPost, "/v1/playlists/"+created.ID+"/items", bearer,
		map[string]string{"recording_id": recordingID}); rr.Code != http.StatusCreated {
		t.Fatalf("agregar pista a lista = %d: %s", rr.Code, rr.Body.String())
	}
	var playlistsResp struct {
		Playlists []struct {
			ID        string `json:"id"`
			ArtURL    string `json:"art_url"`
			ItemCount int    `json:"item_count"`
			Title     string `json:"title"`
		} `json:"playlists"`
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/playlists", bearer, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("listar listas = %d: %s", rr.Code, rr.Body.String())
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &playlistsResp); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, pl := range playlistsResp.Playlists {
		if pl.ID == created.ID {
			found = true
			if pl.ItemCount != 1 {
				t.Errorf("item_count = %d, quiero 1", pl.ItemCount)
			}
			if !strings.Contains(pl.ArtURL, artKey) {
				t.Errorf("art_url de lista = %q, quiero contener %q", pl.ArtURL, artKey)
			}
		}
	}
	if !found {
		t.Fatalf("la lista creada no apareció en /v1/playlists")
	}
}
