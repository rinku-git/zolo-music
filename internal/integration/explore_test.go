//go:build integration

package integration_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/catalog"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

// Géneros, moods derivados del género y colecciones filtradas.
func TestExploreGenresAndMoods(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	suffix := uniqueSuffix(t)
	artist := "IT Explore Artist " + suffix
	album := "IT Explore Album " + suffix
	svc := ingest.New(p)

	shaFor := func(s string) string {
		sum := sha256.Sum256([]byte(s + "|" + suffix))
		return hex.EncodeToString(sum[:])
	}
	specs := []struct {
		title string
		genre string
	}{
		{"Chill Track " + suffix, "Chillout"},
		{"Reggaeton Track " + suffix, "Reggaeton"},
		{"Rock Track " + suffix, "Rock"},
		{"Sin Genero " + suffix, ""},
	}
	shas := make([]string, 0, len(specs))
	for i, sp := range specs {
		sha := shaFor(sp.title)
		shas = append(shas, sha)
		_, err := svc.Register(ctx, manifest.Track{
			SHA256: sha,
			Path:   `C:\explore\` + sp.title + `.mp3`,
			Size:   int64(200 + i),
			Tech: manifest.Tech{
				DurationSec: 190, Bitrate: 320, SampleRate: 44100, Channels: 2,
			},
			Tags: manifest.Tags{
				Version: "ID3v2.3", Title: sp.title, Artist: artist,
				AlbumArtist: artist, Album: album, Date: "2025",
				Track: "1/4", Genre: sp.genre,
			},
		})
		if err != nil {
			t.Fatalf("registrar %s: %v", sp.title, err)
		}
	}
	// Carátula de prueba para el género Chillout.
	if _, err := p.Exec(ctx, `UPDATE track_files SET art_key = $1 WHERE sha256 = $2`,
		"art/explore/"+suffix+"/600.jpg", shas[0]); err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, _ = p.Exec(cleanupCtx, `DELETE FROM releases WHERE album_artist_id = (SELECT id FROM artists WHERE name = $1)`, artist)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM track_files WHERE sha256 = ANY($1)`, shas)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM recordings WHERE title LIKE $1`, "%"+suffix)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM artists WHERE name = $1`, artist)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM genres WHERE name IN ('Chillout', 'Reggaeton', 'Rock')`)
	}()

	genres, err := catalog.New(p).Genres(ctx, 100)
	if err != nil {
		t.Fatal(err)
	}
	byName := map[string]catalog.GenreCard{}
	for _, g := range genres {
		if g.Name == "Chillout" || g.Name == "Reggaeton" || g.Name == "Rock" {
			byName[g.Name] = g
		}
	}
	for _, name := range []string{"Chillout", "Reggaeton", "Rock"} {
		g, ok := byName[name]
		if !ok {
			t.Fatalf("falta el género %s en %+v", name, genres)
		}
		if g.TrackCount != 1 {
			t.Errorf("género %s: TrackCount = %d, quiero 1", name, g.TrackCount)
		}
	}
	if byName["Chillout"].ArtRecordingID == "" {
		t.Errorf("Chillout debería tener grabación de arte")
	}
	if byName["Reggaeton"].ArtRecordingID != "" {
		t.Errorf("Reggaeton no tiene carátula; ArtRecordingID = %q", byName["Reggaeton"].ArtRecordingID)
	}

	moods, err := catalog.New(p).Moods(ctx)
	if err != nil {
		t.Fatal(err)
	}
	moodByID := map[string]catalog.MoodCard{}
	for _, m := range moods {
		moodByID[m.ID] = m
		if m.TrackCount <= 0 {
			t.Errorf("mood %s vacío", m.ID)
		}
	}
	for _, id := range []string{"entrenar", "fiesta", "concentracion", "relax", "dormir", "recuerdos"} {
		if _, ok := moodByID[id]; !ok {
			t.Errorf("se esperaba el mood %s; presentes: %v", id, keysOfMood(moodByID))
		}
	}
	if _, ok := moodByID["melancolia"]; ok {
		t.Errorf("melancolia no debería aparecer sin géneros que la alimenten")
	}

	// Colección de género.
	collection, err := catalog.New(p).GenreCollection(ctx, byName["Reggaeton"].ID, 200)
	if err != nil {
		t.Fatal(err)
	}
	if collection.Title != "Reggaeton" || collection.Kind != "genre" || collection.TrackCount != 1 {
		t.Errorf("colección Reggaeton = %+v", collection)
	}
	if len(collection.Recordings) != 1 || collection.Recordings[0].Title != "Reggaeton Track "+suffix {
		t.Errorf("recordings Reggaeton = %+v", collection.Recordings)
	}
	if !collection.Recordings[0].HasFile {
		t.Errorf("la pista debería tener archivo")
	}

	// Colección de mood: entrenar incluye Reggaeton y Rock.
	mood, err := catalog.New(p).MoodCollection(ctx, "entrenar", 200)
	if err != nil {
		t.Fatal(err)
	}
	if mood.Title != "Para entrenar" || mood.Kind != "mood" {
		t.Errorf("mood entrenar = %+v", mood)
	}
	if len(mood.Recordings) != 2 {
		t.Fatalf("mood entrenar recordings = %d: %+v", len(mood.Recordings), mood.Recordings)
	}
	got := map[string]bool{}
	for _, rec := range mood.Recordings {
		got[rec.Title] = true
	}
	if !got["Reggaeton Track "+suffix] || !got["Rock Track "+suffix] {
		t.Errorf("mood entrenar títulos = %v", got)
	}

	// Mood desconocido y género inexistente.
	if _, err := catalog.New(p).MoodCollection(ctx, "no-existe", 200); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("mood desconocido err = %v, quiero ErrNotFound", err)
	}
	if _, err := catalog.New(p).GenreCollection(ctx, "00000000-0000-0000-0000-000000000000", 200); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("género inexistente err = %v, quiero ErrNotFound", err)
	}
}

func keysOfMood(m map[string]catalog.MoodCard) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
