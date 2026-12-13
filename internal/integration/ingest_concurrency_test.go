//go:build integration

package integration_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
	"github.com/fredyaranmx/musicapp/pkg/normalize"
)

// TestIngestConcurrentArtist reproduces el fallo real de un sync con varios
// workers: todos intentan crear el mismo artista a la vez. Ninguno debe fallar.
func TestIngestConcurrentArtist(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	svc := ingest.New(p)

	suffix := uniqueSuffix(t)
	artist := "IT Concurrent Artist " + suffix
	album := "IT Concurrent Album " + suffix
	albumArtist := artist

	shas := make([]string, 0, 8)
	for i := 0; i < 8; i++ {
		shas = append(shas, fmt.Sprintf("%064x", i+1))
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		exec := func(sql string, args ...any) {
			if _, err := p.Exec(cleanupCtx, sql, args...); err != nil {
				t.Logf("limpieza (%s): %v", sql, err)
			}
		}
		exec(`DELETE FROM releases WHERE album_artist_id = (SELECT id FROM artists WHERE name = $1)`, artist)
		exec(`DELETE FROM track_files WHERE sha256 = ANY($1)`, shas)
		exec(`DELETE FROM recordings WHERE title LIKE $1`, "%"+suffix)
		exec(`DELETE FROM artists WHERE name = $1`, artist)
	}()

	var wg sync.WaitGroup
	errCh := make(chan error, len(shas))
	for i, sha := range shas {
		wg.Add(1)
		go func(i int, sha string) {
			defer wg.Done()
			track := manifest.Track{
				SHA256: sha,
				Path:   fmt.Sprintf(`C:\concurrent\%d.mp3`, i),
				Size:   100,
				Tech:   manifest.Tech{DurationSec: 100, Bitrate: 320, SampleRate: 44100, Channels: 2},
				Tags: manifest.Tags{
					Title:       fmt.Sprintf("Tema %d %s", i, suffix),
					Artist:      artist,
					AlbumArtist: albumArtist,
					Album:       album,
					Track:       fmt.Sprintf("%d/8", i+1),
				},
			}
			if _, err := svc.Register(ctx, track); err != nil {
				errCh <- err
			}
		}(i, sha)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Errorf("Register concurrente: %v", err)
	}

	var artists, releases, tracks int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM artists WHERE name_norm = $1`,
		normalize.Key(artist)).Scan(&artists); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, `SELECT count(*) FROM releases WHERE title = $1`, album).Scan(&releases); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, `
		SELECT count(*) FROM release_tracks rt
		JOIN releases r ON r.id = rt.release_id
		WHERE r.title = $1`, album).Scan(&tracks); err != nil {
		t.Fatal(err)
	}
	if artists != 1 || releases != 1 || tracks != len(shas) {
		t.Fatalf("artists=%d releases=%d tracks=%d", artists, releases, tracks)
	}
}
