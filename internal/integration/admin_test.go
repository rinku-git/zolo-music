//go:build integration

package integration_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/fredyaranmx/musicapp/internal/admin"
	"github.com/fredyaranmx/musicapp/internal/auth"
	"github.com/fredyaranmx/musicapp/internal/ingest"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
)

// TestAdminCatalogEndToEnd recorre reconciliación, cola de revisión, candidatos,
// edición masiva y overrides contra PostgreSQL real.
func TestAdminCatalogEndToEnd(t *testing.T) {
	p := requireDB(t)
	ctx := context.Background()
	service, tokens := newAuthService(p)
	h := testHandler(p, service, tokens, nil, ingest.New(p))

	suffix := uniqueSuffix(t)
	username := "itadm_" + suffix
	created, err := service.CreateUser(ctx, username, testPassword, auth.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	defer deleteUsers(t, p, created.User.ID)
	login := mustLoginAdmin(t, h, username, testPassword, created.TOTPSecret)

	artist := "IT Admin Artist " + suffix
	album := "IT Admin Album " + suffix
	genre := "ITAdminGenre " + suffix
	shas := make([]string, 4)
	for i := range shas {
		var b [32]byte
		if _, err := rand.Read(b[:]); err != nil {
			t.Fatal(err)
		}
		shas[i] = hex.EncodeToString(b[:])
	}
	baseTags := manifest.Tags{
		Version: "ID3v2.3", Artist: artist, AlbumArtist: artist,
		Album: album, Date: "2026", Genre: genre, Disc: "1/1",
	}
	makeTrack := func(i int, title, track string, seconds float64, problems []string) manifest.Track {
		t := manifest.Track{
			SHA256: shas[i],
			Path:   fmt.Sprintf(`C:\admin\%d.mp3`, i),
			Size:   1000 + int64(i),
			Tech: manifest.Tech{
				DurationSec: seconds, Bitrate: 320, SampleRate: 44100, Channels: 2,
			},
			Tags: baseTags,
		}
		t.Tags.Title = title
		t.Tags.Track = track
		t.Tags.Problems = problems
		return t
	}

	// Dos pistas con la misma posición (revisión), dos grabaciones con el mismo
	// título y duración distinta (candidatos) y una duración de archivo que no
	// coincide con la grabación (revisión).
	t1 := makeTrack(0, "Misma Cancion", "1/4", 100, []string{"problema de prueba"})
	t2 := makeTrack(1, "Otra Cancion", "1/4", 120, nil)
	t3 := makeTrack(2, "Misma Cancion", "3/4", 104, nil)
	t4 := makeTrack(3, "Cuarta Cancion", "4/4", 130, nil)

	svc := ingest.New(p)
	res1, err := svc.Register(ctx, t1)
	if err != nil {
		t.Fatal(err)
	}
	res2, err := svc.Register(ctx, t2)
	if err != nil {
		t.Fatal(err)
	}
	res3, err := svc.Register(ctx, t3)
	if err != nil {
		t.Fatal(err)
	}
	res4, err := svc.Register(ctx, t4)
	if err != nil {
		t.Fatal(err)
	}
	recordingIDs := []string{res1.RecordingID, res2.RecordingID, res3.RecordingID, res4.RecordingID}
	var artistID string
	if err := p.QueryRow(ctx, `SELECT id::text FROM artists WHERE name = $1`, artist).Scan(&artistID); err != nil {
		t.Fatal(err)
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
		exec(`DELETE FROM recordings WHERE id = ANY($1::uuid[])`, recordingIDs)
		exec(`DELETE FROM artists WHERE name = $1`, artist)
		exec(`DELETE FROM genres WHERE name = $1`, genre)
	}()

	// La duración del archivo queda 50 s por debajo de la grabación.
	if _, err := p.Exec(ctx, `UPDATE track_files SET duration_ms = 50000 WHERE sha256 = $1`, shas[0]); err != nil {
		t.Fatal(err)
	}

	// Reconciliación vía HTTP.
	rr := doJSON(t, h, http.MethodPost, "/v1/admin/reconcile", login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("reconcile = %d: %s", rr.Code, rr.Body.String())
	}
	var summary struct {
		ReviewItems int64 `json:"review_items"`
		Candidates  int64 `json:"candidates"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &summary); err != nil {
		t.Fatal(err)
	}
	if summary.ReviewItems < 3 {
		t.Fatalf("review_items = %d", summary.ReviewItems)
	}
	if summary.Candidates < 1 {
		var recs []string
		rows, qerr := p.Query(ctx, `
			SELECT rec.id::text || '|' || rec.title || '|' || COALESCE(rec.duration_ms::text, '') || '|' || rec.deleted_at::text
			FROM recordings rec
			JOIN release_tracks rt ON rt.recording_id = rec.id
			JOIN releases r ON r.id = rt.release_id
			WHERE r.title = $1
			ORDER BY rec.id`, album)
		if qerr == nil {
			for rows.Next() {
				var s string
				_ = rows.Scan(&s)
				recs = append(recs, s)
			}
			rows.Close()
		}
		t.Fatalf("candidates = %d; rec1=%s rec3=%s; recs=%v", summary.Candidates,
			res1.RecordingID, res3.RecordingID, recs)
	}

	// Estadísticas.
	rr = doJSON(t, h, http.MethodGet, "/v1/admin/stats", login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("stats = %d: %s", rr.Code, rr.Body.String())
	}
	var stats admin.Stats
	if err := json.Unmarshal(rr.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if stats.Artists < 1 || stats.ReviewOpen < 3 || stats.CandidatesPending < 1 {
		t.Fatalf("stats = %+v", stats)
	}

	// Cola de revisión.
	rr = doJSON(t, h, http.MethodGet, "/v1/admin/review-queue?status=open&limit=200", login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("review queue = %d: %s", rr.Code, rr.Body.String())
	}
	var queue admin.ReviewPage
	if err := json.Unmarshal(rr.Body.Bytes(), &queue); err != nil {
		t.Fatal(err)
	}
	if len(queue.Items) < 3 || queue.OpenTotal < 3 {
		t.Fatalf("cola = %+v", queue)
	}
	fields := map[string]bool{}
	for _, item := range queue.Items {
		fields[item.Field] = true
		if item.File.SHA256 == "" {
			t.Fatalf("item sin archivo: %+v", item)
		}
		if item.Track == nil || item.Track.ReleaseID == "" {
			t.Fatalf("item sin edición: %+v", item)
		}
	}
	for _, want := range []string{"tags", "position", "duration"} {
		if !fields[want] {
			t.Errorf("falta revisión de tipo %s: %v", want, fields)
		}
	}

	// Resolver el primer aviso y comprobar que baja el total abierto.
	before := queue.OpenTotal
	rr = doJSON(t, h, http.MethodPost,
		fmt.Sprintf("/v1/admin/review-queue/%d/resolve", queue.Items[0].ID), login.AccessToken, nil)
	if rr.Code != http.StatusNoContent {
		t.Fatalf("resolve review = %d: %s", rr.Code, rr.Body.String())
	}
	rr = doJSON(t, h, http.MethodGet, "/v1/admin/stats", login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("stats tras resolver = %d", rr.Code)
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &stats); err != nil {
		t.Fatal(err)
	}
	if stats.ReviewOpen != before-1 {
		t.Errorf("review_open = %d, esperaba %d", stats.ReviewOpen, before-1)
	}

	// Candidatos: aceptar el que tiene a res1 como grabación base.
	rr = doJSON(t, h, http.MethodGet, "/v1/admin/recording-candidates?status=pending&limit=200", login.AccessToken, nil)
	if rr.Code != http.StatusOK {
		t.Fatalf("candidates = %d: %s", rr.Code, rr.Body.String())
	}
	var candidates admin.CandidatePage
	if err := json.Unmarshal(rr.Body.Bytes(), &candidates); err != nil {
		t.Fatal(err)
	}
	var chosen *admin.Candidate
	for i := range candidates.Candidates {
		if candidates.Candidates[i].BaseRecordingID == res1.RecordingID {
			chosen = &candidates.Candidates[i]
			break
		}
	}
	if chosen == nil {
		t.Fatalf("no hay candidato con base res1: %+v", candidates.Candidates)
	}
	rr = doJSON(t, h, http.MethodPost,
		fmt.Sprintf("/v1/admin/recording-candidates/%d/resolve", chosen.ID),
		login.AccessToken, map[string]any{"accept": true})
	if rr.Code != http.StatusNoContent {
		t.Fatalf("resolve candidate = %d: %s", rr.Code, rr.Body.String())
	}
	var deleted bool
	if err := p.QueryRow(ctx, `SELECT deleted_at IS NOT NULL FROM recordings WHERE id = $1::uuid`,
		chosen.CandidateRecordingID).Scan(&deleted); err != nil {
		t.Fatal(err)
	}
	if !deleted {
		t.Errorf("la grabación candidata %s no quedó borrada", chosen.CandidateRecordingID)
	}
	var baseTracks int
	if err := p.QueryRow(ctx, `
		SELECT count(*) FROM release_tracks WHERE recording_id = $1::uuid`,
		res1.RecordingID).Scan(&baseTracks); err != nil {
		t.Fatal(err)
	}
	if baseTracks < 2 {
		t.Errorf("release_tracks de la base = %d", baseTracks)
	}

	// Edición masiva del compositor para todas las grabaciones del artista.
	rr = doJSON(t, h, http.MethodPost, "/v1/admin/recordings/bulk-edit", login.AccessToken,
		map[string]any{
			"filter": map[string]any{"artist_id": artistID},
			"set":    map[string]any{"composer": "Compositor Masivo"},
		})
	if rr.Code != http.StatusOK {
		t.Fatalf("bulk edit = %d: %s", rr.Code, rr.Body.String())
	}
	var bulk struct {
		Updated int64 `json:"updated"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &bulk); err != nil {
		t.Fatal(err)
	}
	if bulk.Updated < 2 {
		t.Fatalf("updated = %d", bulk.Updated)
	}
	var withComposer int
	if err := p.QueryRow(ctx, `
		SELECT count(*) FROM recordings rec
		JOIN recording_artists ra ON ra.recording_id = rec.id
		WHERE ra.artist_id = $1::uuid AND rec.composer = 'Compositor Masivo'`,
		artistID).Scan(&withComposer); err != nil {
		t.Fatal(err)
	}
	if withComposer < 2 {
		t.Errorf("grabaciones con compositor = %d", withComposer)
	}
	var overrides int
	if err := p.QueryRow(ctx, `
		SELECT count(*) FROM recording_overrides WHERE field = 'composer' AND value = 'Compositor Masivo'`).
		Scan(&overrides); err != nil {
		t.Fatal(err)
	}
	if overrides < 2 {
		t.Errorf("overrides de compositor = %d", overrides)
	}

	// Override manual de la edición.
	rr = doJSON(t, h, http.MethodPost,
		"/v1/admin/releases/"+res1.ReleaseID+"/overrides", login.AccessToken,
		map[string]string{"field": "release_type", "value": "ep"})
	if rr.Code != http.StatusOK {
		t.Fatalf("release override = %d: %s", rr.Code, rr.Body.String())
	}
	var releaseType string
	if err := p.QueryRow(ctx, `SELECT release_type FROM releases WHERE id = $1::uuid`, res1.ReleaseID).
		Scan(&releaseType); err != nil {
		t.Fatal(err)
	}
	if releaseType != "ep" {
		t.Errorf("release_type = %s", releaseType)
	}

	// Override manual de una grabación.
	rr = doJSON(t, h, http.MethodPost,
		"/v1/admin/recordings/"+res1.RecordingID+"/overrides", login.AccessToken,
		map[string]string{"field": "title", "value": "Titulo Manual"})
	if rr.Code != http.StatusOK {
		t.Fatalf("recording override = %d: %s", rr.Code, rr.Body.String())
	}
	var title, titleNorm string
	if err := p.QueryRow(ctx, `SELECT title, title_norm FROM recordings WHERE id = $1::uuid`, res1.RecordingID).
		Scan(&title, &titleNorm); err != nil {
		t.Fatal(err)
	}
	if title != "Titulo Manual" || titleNorm != "titulo manual" {
		t.Errorf("título = %q norm = %q", title, titleNorm)
	}
}
