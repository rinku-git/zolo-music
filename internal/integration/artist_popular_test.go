//go:build integration

package integration_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/catalog"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

// Populares ordena por escuchas reales y rellena con los lanzamientos más
// recientes; el detalle del artista expone TrackCount, art_url_full y las
// ediciones de más reciente a más antigua.
func TestArtistPopularAndDetail(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	suffix := uniqueSuffix(t)
	artist := "IT Popular Artist " + suffix
	oldAlbum := "IT Popular Old " + suffix
	newAlbum := "IT Popular New " + suffix
	svc := ingest.New(p)
	authSvc, _ := newAuthService(p)

	created, err := authSvc.CreateUser(ctx, "itpop_"+suffix, testPassword, auth.RoleListener)
	if err != nil {
		t.Fatal(err)
	}

	shaFor := func(s string) string {
		sum := sha256.Sum256([]byte(s + "|" + suffix))
		return hex.EncodeToString(sum[:])
	}

	type reg struct {
		title string
		album string
		year  string
		track string
		id    string
	}
	register := func(r *reg, i int) {
		sha := shaFor(r.title)
		res, err := svc.Register(ctx, manifest.Track{
			SHA256: sha,
			Path:   `C:\pop\` + r.title + `.mp3`,
			Size:   int64(100 + i),
			Tech: manifest.Tech{
				DurationSec: 180, Bitrate: 320, SampleRate: 44100, Channels: 2,
			},
			Tags: manifest.Tags{
				Version: "ID3v2.3", Title: r.title, Artist: artist,
				AlbumArtist: artist, Album: r.album, Date: r.year,
				Track: r.track, Disc: "1/1",
			},
		})
		if err != nil {
			t.Fatalf("registrar %s: %v", r.title, err)
		}
		r.id = res.RecordingID
	}

	tracks := []reg{
		{title: "Old 1 " + suffix, album: oldAlbum, year: "2020", track: "1/4"},
		{title: "Old 2 " + suffix, album: oldAlbum, year: "2020", track: "2/4"},
		{title: "Old 3 " + suffix, album: oldAlbum, year: "2020", track: "3/4"},
		{title: "Old 4 " + suffix, album: oldAlbum, year: "2020", track: "4/4"},
		{title: "New 1 " + suffix, album: newAlbum, year: "2024", track: "1/3"},
		{title: "New 2 " + suffix, album: newAlbum, year: "2024", track: "2/3"},
		{title: "New 3 " + suffix, album: newAlbum, year: "2024", track: "3/3"},
	}
	for i := range tracks {
		register(&tracks[i], i)
	}

	shas := make([]string, 0, len(tracks))
	for _, tr := range tracks {
		shas = append(shas, shaFor(tr.title))
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, _ = p.Exec(cleanupCtx, `DELETE FROM releases WHERE album_artist_id = (SELECT id FROM artists WHERE name = $1)`, artist)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM track_files WHERE sha256 = ANY($1)`, shas)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM recordings WHERE title LIKE $1`, "%"+suffix)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM artists WHERE name = $1`, artist)
		deleteUsers(t, p, created.User.ID)
	}()

	// 3 escuchas para Old 1 y 1 para New 1; el resto no tiene escuchas.
	addPlays := func(recordingID, title string, n int) {
		for i := 0; i < n; i++ {
			if _, err := p.Exec(ctx, `
				INSERT INTO play_history (user_id, recording_id, ms_played, client_event_id)
				VALUES ($1::uuid, $2::uuid, 45000, gen_random_uuid())`,
				created.User.ID, recordingID); err != nil {
				t.Fatalf("insertar escucha de %s: %v", title, err)
			}
		}
	}
	addPlays(tracks[0].id, tracks[0].title, 3)
	addPlays(tracks[4].id, tracks[4].title, 1)

	var artistID string
	if err := p.QueryRow(ctx, `SELECT id::text FROM artists WHERE name = $1`, artist).Scan(&artistID); err != nil {
		t.Fatal(err)
	}

	detail, err := catalog.New(p).ArtistDetail(ctx, artistID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.TrackCount != len(tracks) {
		t.Errorf("TrackCount = %d, quiero %d", detail.TrackCount, len(tracks))
	}
	// Miembros de la edición: la más reciente primero.
	gotReleases := make([]string, 0, len(detail.Releases))
	for _, rel := range detail.Releases {
		gotReleases = append(gotReleases, rel.Title)
	}
	if len(gotReleases) != 2 || gotReleases[0] != newAlbum || gotReleases[1] != oldAlbum {
		t.Errorf("releases = %v, quiero [%s %s]", gotReleases, newAlbum, oldAlbum)
	}
	popular, err := catalog.New(p).ArtistPopular(ctx, artistID, 5)
	if err != nil {
		t.Fatal(err)
	}
	gotTitles := make([]string, 0, len(popular))
	for _, tr := range popular {
		gotTitles = append(gotTitles, tr.Title)
		if !tr.HasFile {
			t.Errorf("%s: HasFile = false", tr.Title)
		}
	}
	want := []string{
		"Old 1 " + suffix, // 3 escuchas
		"New 1 " + suffix, // 1 escucha
		"New 2 " + suffix, // sin escuchas: lanzamiento más reciente
		"New 3 " + suffix,
		"Old 2 " + suffix,
	}
	if len(gotTitles) != len(want) {
		t.Fatalf("populares = %v, quiero %v", gotTitles, want)
	}
	for i := range want {
		if gotTitles[i] != want[i] {
			t.Errorf("populares[%d] = %q, quiero %q (lista %v)", i, gotTitles[i], want[i], gotTitles)
		}
	}

	// El límite se respeta.
	three, err := catalog.New(p).ArtistPopular(ctx, artistID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(three) != 3 || three[0].Title != want[0] || three[2].Title != want[2] {
		t.Errorf("limit 3 = %v", three)
	}

	// Un artista sin pistas devuelve una lista vacía (no nil).
	other := "IT Popular Empty " + suffix
	if _, err := p.Exec(ctx, `INSERT INTO artists (name, name_norm) VALUES ($1, $2)`, other, "it popular empty "+suffix); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = p.Exec(context.Background(), `DELETE FROM artists WHERE name = $1`, other) }()
	var otherID string
	if err := p.QueryRow(ctx, `SELECT id::text FROM artists WHERE name = $1`, other).Scan(&otherID); err != nil {
		t.Fatal(err)
	}
	empty, err := catalog.New(p).ArtistPopular(ctx, otherID, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Errorf("artista sin pistas: %v", empty)
	}
}
