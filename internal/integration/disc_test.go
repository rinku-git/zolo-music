//go:build integration

package integration_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/catalog"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/internal/reconcile"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

// Un álbum de 3 discos debe quedar identificado como multi-disco: disc_count=3,
// pistas ordenadas por disco y pista, y la reconciliación debe rellenar el
// contador si faltara.
func TestMultiDiscReleaseDetection(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	suffix := uniqueSuffix(t)
	artist := "IT Disc Artist " + suffix
	album := "IT Disc Box " + suffix
	svc := ingest.New(p)

	shaFor := func(s string) string {
		sum := sha256.Sum256([]byte(s + "|" + suffix))
		return hex.EncodeToString(sum[:])
	}
	specs := []struct {
		title string
		track string
		disc  string
	}{
		{"D1T1 " + suffix, "1/2", "1/3"},
		{"D1T2 " + suffix, "2/2", "1/3"},
		{"D2T1 " + suffix, "1/2", "2/3"},
		{"D2T2 " + suffix, "2/2", "2/3"},
		{"D3T1 " + suffix, "1/1", "3/3"},
	}
	shas := make([]string, 0, len(specs))
	var releaseID string
	for i, sp := range specs {
		sha := shaFor(sp.title)
		shas = append(shas, sha)
		track := manifest.Track{
			SHA256: sha,
			Path:   `C:\disc\` + sp.title + `.mp3`,
			Size:   int64(100 + i),
			Tech: manifest.Tech{
				DurationSec: 120, Bitrate: 320, SampleRate: 44100, Channels: 2,
			},
			Tags: manifest.Tags{
				Version: "ID3v2.3", Title: sp.title, Artist: artist,
				AlbumArtist: artist, Album: album, Date: "2026",
				Track: sp.track, Disc: sp.disc,
			},
		}
		res, err := svc.Register(ctx, track)
		if err != nil {
			t.Fatalf("registrar %s: %v", sp.title, err)
		}
		releaseID = res.ReleaseID
	}

	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_, _ = p.Exec(cleanupCtx, `DELETE FROM releases WHERE id = $1::uuid`, releaseID)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM track_files WHERE sha256 = ANY($1)`, shas)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM recordings WHERE title LIKE $1`, "%"+suffix)
		_, _ = p.Exec(cleanupCtx, `DELETE FROM artists WHERE name = $1`, artist)
	}()

	var discCount int
	if err := p.QueryRow(ctx, `SELECT disc_count FROM releases WHERE id = $1::uuid`,
		releaseID).Scan(&discCount); err != nil {
		t.Fatal(err)
	}
	if discCount != 3 {
		t.Fatalf("disc_count tras ingesta = %d, quiero 3", discCount)
	}

	detail, err := catalog.New(p).ReleaseDetail(ctx, releaseID)
	if err != nil {
		t.Fatal(err)
	}
	if detail.DiscCount != 3 {
		t.Errorf("DiscCount del detalle = %d, quiero 3", detail.DiscCount)
	}
	if len(detail.Tracks) != len(specs) {
		t.Fatalf("pistas = %d, quiero %d", len(detail.Tracks), len(specs))
	}
	wantDiscs := []int{1, 1, 2, 2, 3}
	for i, tr := range detail.Tracks {
		if tr.DiscNo == nil || *tr.DiscNo != wantDiscs[i] {
			t.Fatalf("pista %d: disc_no = %v, quiero %d", i, tr.DiscNo, wantDiscs[i])
		}
	}

	page, err := catalog.New(p).Releases(ctx, catalog.ListOptions{ArtistID: detail.AlbumArtist.ID, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, rel := range page.Releases {
		if rel.ID == releaseID {
			found = true
			if rel.DiscCount != 3 {
				t.Errorf("DiscCount del listado = %d, quiero 3", rel.DiscCount)
			}
		}
	}
	if !found {
		t.Fatalf("la edición no apareció en el listado del artista")
	}

	// Reconcile.Touch también debe rellenar disc_count si la columna quedó vacía.
	if _, err := p.Exec(ctx, `UPDATE releases SET disc_count = NULL WHERE id = $1::uuid`, releaseID); err != nil {
		t.Fatal(err)
	}
	if err := reconcile.New(p).Touch(ctx, "", releaseID); err != nil {
		t.Fatal(err)
	}
	if err := p.QueryRow(ctx, `SELECT disc_count FROM releases WHERE id = $1::uuid`,
		releaseID).Scan(&discCount); err != nil {
		t.Fatal(err)
	}
	if discCount != 3 {
		t.Fatalf("disc_count tras reconcile.Touch = %d, quiero 3", discCount)
	}
}
