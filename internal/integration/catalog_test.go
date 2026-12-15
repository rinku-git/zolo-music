//go:build integration

package integration_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/catalog"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/internal/storage"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
	"github.com/fredyaranmx/musicapp/pkg/normalize"
)

// presignStore solo implementa lo que usa el catálogo; el resto no se llama.
type presignStore struct{}

func (presignStore) Ready(context.Context) error { return nil }
func (presignStore) PresignPut(context.Context, string, time.Duration) (string, error) {
	return "", nil
}
func (presignStore) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://b2.test/" + key + "?firmado=1", nil
}
func (presignStore) CreateMultipart(context.Context, string, string) (string, error) { return "", nil }
func (presignStore) PresignPart(context.Context, string, string, int32, time.Duration) (string, error) {
	return "", nil
}
func (presignStore) CompleteMultipart(context.Context, string, string, []storage.CompletedPart) error {
	return nil
}
func (presignStore) AbortMultipart(context.Context, string, string) error { return nil }
func (presignStore) HeadObject(context.Context, string) error             { return nil }
func (presignStore) ReadObject(context.Context, string, int64) ([]byte, error) {
	return nil, nil
}
func (presignStore) PutObject(context.Context, string, string, []byte) error { return nil }
func (presignStore) DeleteObject(context.Context, string) error              { return nil }

func TestCatalogHTTPEndToEnd(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	service, tokens := newAuthService(p)
	h := testHandler(p, service, tokens, presignStore{}, ingest.New(p))

	suffix := uniqueSuffix(t)
	username := "itcat_" + suffix
	created, err := service.CreateUser(ctx, username, testPassword, auth.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteUsers(t, p, created.User.ID)
	login := mustLoginAdmin(t, h, username, testPassword, created.TOTPSecret)

	artist := "IT Cat Artist " + suffix
	album := "IT Cat Album " + suffix
	genre := "ITGenreCat " + suffix

	sha1 := strings.Repeat("1", 64)
	sha2 := strings.Repeat("2", 64)
	sha3 := strings.Repeat("3", 64)
	// Segundo artista con nombre que no contiene el sufijo de búsqueda, para
	// probar la paginación sin alterar los resultados esperados.
	artistB := "IT Cat Zeta B"
	albumB := "IT Cat Album B"
	// El índice único de track_files exige hashes únicos; se registran dos
	// archivos y el single reutiliza el primero.
	svc := ingest.New(p)
	baseTags := manifest.Tags{
		Version: "ID3v2.3", Artist: artist, AlbumArtist: artist,
		Date: "2026", Genre: genre,
	}
	track1 := manifest.Track{
		SHA256: sha1, Path: `C:\cat\uno.mp3`, Size: 100,
		Tech: manifest.Tech{DurationSec: 120, Bitrate: 320, SampleRate: 44100, Channels: 2},
		Tags: baseTags,
	}
	track1.Tags.Title = "Uno " + suffix
	track1.Tags.Album = album
	track1.Tags.Track = "1/2"

	track2 := track1
	track2.SHA256 = sha2
	track2.Path = `C:\cat\dos.mp3`
	track2.Tags.Title = "Dos " + suffix
	track2.Tags.Track = "2/2"

	singleTrack := track1
	singleTrack.Path = `C:\cat\single.mp3`
	singleTrack.Tags.Album = ""
	singleTrack.Tags.Track = "1/1"

	res1, err := svc.Register(ctx, track1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Register(ctx, track2); err != nil {
		t.Fatal(err)
	}
	resSingle, err := svc.Register(ctx, singleTrack)
	if err != nil {
		t.Fatal(err)
	}

	trackB := track1
	trackB.SHA256 = sha3
	trackB.Path = `C:\cat\otro.mp3`
	trackB.Tags.Title = "Otro tema B"
	trackB.Tags.Album = albumB
	trackB.Tags.Artist = artistB
	trackB.Tags.AlbumArtist = artistB
	trackB.Tags.Genre = ""
	trackB.Tags.Track = "1/1"
	if _, err := svc.Register(ctx, trackB); err != nil {
		t.Fatal(err)
	}

	// Arte de prueba: una carátula de edición y una foto de artista para
	// comprobar que las URLs firmadas viajan en los listados.
	artKey := "art/it/" + suffix + "/600.jpg"
	if _, err := p.Exec(ctx, `UPDATE track_files SET art_key = $1 WHERE sha256 = $2`, artKey, sha1); err != nil {
		t.Fatalf("art_key de prueba: %v", err)
	}
	imageSHA := strings.Repeat("9", 64)
	if _, err := p.Exec(ctx, `UPDATE artists SET image_sha256 = $1 WHERE name = $2`, imageSHA, artist); err != nil {
		t.Fatalf("imagen de artista de prueba: %v", err)
	}

	// Artista sin ediciones para comprobar el filtro with_releases. Se crea
	// después de la búsqueda para no alterar sus resultados.
	orphan := "IT Cat Orphan " + suffix

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		exec := func(sql string, args ...any) {
			if _, err := p.Exec(cleanupCtx, sql, args...); err != nil {
				t.Logf("limpieza (%s): %v", sql, err)
			}
		}
		for _, name := range []string{artist, artistB, orphan} {
			exec(`DELETE FROM releases WHERE album_artist_id = (SELECT id FROM artists WHERE name = $1)`, name)
		}
		exec(`DELETE FROM track_files WHERE sha256 = ANY($1)`, []string{sha1, sha2, sha3})
		exec(`DELETE FROM recordings WHERE title LIKE $1 OR title = $2`, "%"+suffix, "Otro tema B")
		exec(`DELETE FROM artists WHERE name = ANY($1)`, []string{artist, artistB, orphan})
		exec(`DELETE FROM genres WHERE name = $1`, genre)
	}()

	// Búsqueda por artista: encuentra artista, álbum, single y grabaciones.
	rr := doJSON(t, h, http.MethodGet, "/v1/search?q="+urlQuery(suffix), login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("search = %d: %s", rr.Code, rr.Body.String())
	}
	var search catalog.SearchResults
	if err := json.Unmarshal(rr.Body.Bytes(), &search); err != nil {
		t.Fatal(err)
	}
	if len(search.Artists) != 1 || search.Artists[0].Name != artist {
		t.Fatalf("artistas = %+v", search.Artists)
	}
	if len(search.Releases) != 2 {
		t.Errorf("ediciones = %d: %+v", len(search.Releases), search.Releases)
	}
	if len(search.Recordings) != 2 {
		t.Errorf("grabaciones = %d: %+v", len(search.Recordings), search.Recordings)
	}
	if len(search.Artists) == 1 && !strings.Contains(search.Artists[0].ArtURL, "-320.jpg") {
		t.Errorf("art_url de artista en búsqueda = %q", search.Artists[0].ArtURL)
	}
	foundArt := false
	for _, rel := range search.Releases {
		if strings.Contains(rel.ArtURL, artKey) {
			foundArt = true
		}
	}
	if !foundArt {
		t.Errorf("art_url de edición en búsqueda: %+v", search.Releases)
	}

	artistID := search.Artists[0].ID

	// El filtro with_releases excluye al artista sin ediciones.
	if _, err := p.Exec(ctx,
		`INSERT INTO artists (name, name_norm) VALUES ($1, $2)`,
		orphan, normalize.Key(orphan)); err != nil {
		t.Fatalf("crear artista sin ediciones: %v", err)
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/artists?q="+urlQuery(suffix), login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("artistas sin filtro = %d: %s", rr.Code, rr.Body.String())
	}
	var allArtists catalog.ArtistPage
	if err := json.Unmarshal(rr.Body.Bytes(), &allArtists); err != nil {
		t.Fatal(err)
	}
	if len(allArtists.Artists) != 2 {
		t.Fatalf("artistas con sufijo = %d: %+v", len(allArtists.Artists), allArtists.Artists)
	}
	rr = doJSON(t, h, http.MethodGet,
		"/v1/artists?q="+urlQuery(suffix)+"&with_releases=1", login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("artistas con ediciones = %d: %s", rr.Code, rr.Body.String())
	}
	var withReleases catalog.ArtistPage
	if err := json.Unmarshal(rr.Body.Bytes(), &withReleases); err != nil {
		t.Fatal(err)
	}
	if len(withReleases.Artists) != 1 || withReleases.Artists[0].ID != artistID {
		t.Fatalf("filtro with_releases = %+v", withReleases.Artists)
	}

	// Paginación por cursor.
	rr = doJSON(t, h, http.MethodGet, "/v1/artists?limit=1", login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("artists = %d: %s", rr.Code, rr.Body.String())
	}
	var page catalog.ArtistPage
	if err := json.Unmarshal(rr.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Artists) != 1 || page.NextAfter == "" {
		t.Fatalf("página = %+v", page)
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/artists?limit=1&after="+urlQuery(page.NextAfter), login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("segunda página = %d: %s", rr.Code, rr.Body.String())
	}

	// Artista con sus dos ediciones.
	rr = doJSON(t, h, http.MethodGet, "/v1/artists/"+artistID, login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("artist = %d: %s", rr.Code, rr.Body.String())
	}
	var ad catalog.ArtistDetail
	if err := json.Unmarshal(rr.Body.Bytes(), &ad); err != nil {
		t.Fatal(err)
	}
	if len(ad.Releases) != 2 {
		t.Errorf("releases del artista = %d", len(ad.Releases))
	}
	if !strings.Contains(ad.Artist.ArtURL, "-320.jpg") {
		t.Errorf("art_url del artista = %q", ad.Artist.ArtURL)
	}
	for _, rel := range ad.Releases {
		if rel.ID == res1.ReleaseID && !strings.Contains(rel.ArtURL, artKey) {
			t.Errorf("art_url de la edición = %q", rel.ArtURL)
		}
	}

	// Filtro por tipo y artista.
	rr = doJSON(t, h, http.MethodGet, "/v1/releases?type=album&artist_id="+artistID, login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("releases = %d: %s", rr.Code, rr.Body.String())
	}
	var rp catalog.ReleasePage
	if err := json.Unmarshal(rr.Body.Bytes(), &rp); err != nil {
		t.Fatal(err)
	}
	if len(rp.Releases) != 1 || rp.Releases[0].ID != res1.ReleaseID {
		t.Fatalf("releases = %+v", rp.Releases)
	}
	if !strings.Contains(rp.Releases[0].ArtURL, artKey) {
		t.Errorf("art_url en listado = %q", rp.Releases[0].ArtURL)
	}

	// Novedades por fecha de alta, sin paginación.
	if _, err := p.Exec(ctx,
		`UPDATE releases SET created_at = now() - interval '2 days' WHERE id = $1`,
		res1.ReleaseID); err != nil {
		t.Fatalf("created_at de prueba: %v", err)
	}
	rr = doJSON(t, h, http.MethodGet,
		"/v1/releases?artist_id="+artistID+"&sort=newest", login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("novedades = %d: %s", rr.Code, rr.Body.String())
	}
	var newest catalog.ReleasePage
	if err := json.Unmarshal(rr.Body.Bytes(), &newest); err != nil {
		t.Fatal(err)
	}
	if len(newest.Releases) != 2 || newest.Releases[0].ID != resSingle.ReleaseID {
		t.Fatalf("novedades = %+v", newest.Releases)
	}
	if newest.NextAfter != "" {
		t.Errorf("next_after en novedades = %q", newest.NextAfter)
	}
	if rr = doJSON(t, h, http.MethodGet,
		"/v1/releases?sort=reciente", login.AccessToken, nil); rr.Code != http.StatusBadRequest {
		t.Errorf("sort inválido = %d: %s", rr.Code, rr.Body.String())
	}

	// Detalle del álbum con sus dos pistas.
	rr = doJSON(t, h, http.MethodGet, "/v1/releases/"+res1.ReleaseID, login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("release = %d: %s", rr.Code, rr.Body.String())
	}
	var rd catalog.ReleaseDetail
	if err := json.Unmarshal(rr.Body.Bytes(), &rd); err != nil {
		t.Fatal(err)
	}
	if len(rd.Tracks) != 2 || !rd.Tracks[0].HasFile || rd.TrackCount != 2 {
		t.Errorf("detalle = %+v", rd)
	}
	if len(rd.Tracks[0].Artists) == 0 || rd.Tracks[0].Artists[0] != artist {
		t.Errorf("artistas de pista = %v", rd.Tracks[0].Artists)
	}
	if !strings.Contains(rd.ArtURL, artKey) {
		t.Errorf("art_url del detalle = %q", rd.ArtURL)
	}

	// La grabación aparece en el álbum y en el single.
	rr = doJSON(t, h, http.MethodGet, "/v1/recordings/"+res1.RecordingID, login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("recording = %d: %s", rr.Code, rr.Body.String())
	}
	var rec catalog.Recording
	if err := json.Unmarshal(rr.Body.Bytes(), &rec); err != nil {
		t.Fatal(err)
	}
	if len(rec.Appearances) != 2 || !rec.HasFile {
		t.Fatalf("grabación = %+v", rec)
	}
	foundSingle := false
	for _, a := range rec.Appearances {
		if a.ReleaseID == resSingle.ReleaseID {
			foundSingle = true
		}
	}
	if !foundSingle {
		t.Errorf("el single no aparece en la grabación: %+v", rec.Appearances)
	}

	// Stream: 302 a una URL firmada, sin seguir la redirección.
	rr = doJSON(t, h, http.MethodGet, "/v1/recordings/"+res1.RecordingID+"/stream", login.AccessToken, nil)
	if rr.Code != http.StatusFound {
		t.Fatalf("stream = %d: %s", rr.Code, rr.Body.String())
	}
	if loc := rr.Header().Get("Location"); !strings.Contains(loc, "audio/"+sha1) {
		t.Errorf("Location = %q", loc)
	}

	// Playback: URL firmada en JSON, sin redirección, para el cliente Roku.
	rr = doJSON(t, h, http.MethodGet, "/v1/recordings/"+res1.RecordingID+"/playback", login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("playback = %d: %s", rr.Code, rr.Body.String())
	}
	var ticket struct {
		URL       string    `json:"url"`
		ExpiresAt time.Time `json:"expires_at"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &ticket); err != nil {
		t.Fatalf("playback json: %v", err)
	}
	if !strings.Contains(ticket.URL, "audio/"+sha1) {
		t.Errorf("playback url = %q", ticket.URL)
	}
	if !ticket.ExpiresAt.After(time.Now().Add(30 * time.Minute)) {
		t.Errorf("playback expira demasiado pronto: %v", ticket.ExpiresAt)
	}

	// Grabación inexistente y cursor roto.
	rr = doJSON(t, h, http.MethodGet, "/v1/recordings/00000000-0000-0000-0000-000000000000", login.AccessToken, nil)
	if rr.Code != http.StatusNotFound {
		t.Errorf("recording inexistente = %d", rr.Code)
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/artists?after=roto", login.AccessToken, nil)
	if rr.Code != http.StatusBadRequest {
		t.Errorf("cursor roto = %d", rr.Code)
	}
}

func urlQuery(s string) string {
	return url.QueryEscape(s)
}
