// Package ingest registra un archivo ya subido a B2 en el catálogo.
//
// M1 hace la parte estructural: artistas, edición, grabación, posición y
// archivo. La reconciliación fina de grabaciones duplicadas (single vs álbum,
// remixes, duraciones dudosas) se completa en M2 con recording_candidates.
package ingest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fredyaranmx/musicapp/internal/storage"
	"github.com/fredyaranmx/musicapp/pkg/manifest"
	"github.com/fredyaranmx/musicapp/pkg/normalize"
)

var (
	ErrMissingTitle  = errors.New("la etiqueta no tiene título")
	ErrMissingArtist = errors.New("la etiqueta no tiene artista")
	ErrInvalidSHA    = errors.New("sha256 inválido")
	ErrInvalidSize   = errors.New("tamaño de archivo inválido")
)

// Service registra archivos en el catálogo.
type Service struct {
	pool *pgxpool.Pool
}

// New construye el servicio.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Result identifica lo que quedó registrado.
type Result struct {
	ReleaseID      string `json:"release_id"`
	ReleaseTrackID string `json:"release_track_id"`
	RecordingID    string `json:"recording_id"`
	TrackFileID    string `json:"track_file_id"`
	Existing       bool   `json:"existing"`
}

// Check separa los hashes que ya existen de los que hay que subir.
func (s *Service) Check(ctx context.Context, hashes []string) (existing, missing []string, err error) {
	if len(hashes) == 0 {
		return nil, nil, nil
	}
	// Se devuelven arreglos vacíos, no null, para que el panel pueda iterarlos.
	existing = make([]string, 0, len(hashes))
	missing = make([]string, 0, len(hashes))
	rows, err := s.pool.Query(ctx,
		`SELECT sha256 FROM track_files WHERE sha256 = ANY($1)`, hashes)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	found := make(map[string]bool, len(hashes))
	for rows.Next() {
		var sha string
		if err := rows.Scan(&sha); err != nil {
			return nil, nil, err
		}
		found[sha] = true
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	for _, sha := range hashes {
		if found[sha] {
			existing = append(existing, sha)
		} else {
			missing = append(missing, sha)
		}
	}
	return existing, missing, nil
}

// Register inserta o reutiliza las entidades del archivo. Es idempotente por
// sha256: si el archivo ya existe, solo asegura el enlace con la posición.
func (s *Service) Register(ctx context.Context, track manifest.Track) (Result, error) {
	if !storage.ValidSHA(track.SHA256) {
		return Result{}, ErrInvalidSHA
	}
	if track.Size <= 0 {
		return Result{}, ErrInvalidSize
	}

	title := normalize.CleanTagTitle(track.Tags.Title)
	if title == "" {
		return Result{}, ErrMissingTitle
	}
	album := normalize.CleanName(track.Tags.Album)
	artistNames := cleanArtists(normalize.SplitArtists(track.Tags.Artist))
	if len(artistNames) == 0 {
		return Result{}, ErrMissingArtist
	}
	albumArtist := normalize.CleanName(track.Tags.AlbumArtist)
	if albumArtist == "" {
		albumArtist = artistNames[0]
	}

	trackNo, trackTotal, _ := normalize.ParseTrack(track.Tags.Track)
	discNo, discTotal, _ := normalize.ParseTrack(track.Tags.Disc)
	year, _ := normalize.ParseYear(track.Tags.Date)
	durationMs := int(math.Round(track.Tech.DurationSec * 1000))
	genres := normalizeGenres(track.Tags.Genre)

	rawTagsJSON, err := json.Marshal(track.Tags)
	if err != nil {
		return Result{}, fmt.Errorf("serializar tags: %w", err)
	}
	rawTags := string(rawTagsJSON)

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return Result{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	releaseTitle := album
	releaseType := "album"
	if releaseTitle == "" {
		releaseTitle = title
		releaseType = "single"
	} else if normalize.Key(releaseTitle) == normalize.Key(title) && trackTotal <= 1 {
		// Heurística conservadora para releases de una sola pista.
		releaseType = "single"
	}

	artistIDs, err := ensureArtists(ctx, tx, artistNames)
	if err != nil {
		return Result{}, err
	}
	albumArtistID, err := ensureArtist(ctx, tx, albumArtist)
	if err != nil {
		return Result{}, err
	}

	// Serializa la creación de la misma edición entre subidas concurrentes.
	lockKey := normalize.Key(releaseTitle) + "|" + normalize.Key(albumArtist) + "|" + fmt.Sprint(year)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, lockKey); err != nil {
		return Result{}, err
	}

	releaseID, err := ensureRelease(ctx, tx, releaseTitle, albumArtistID, releaseType, year)
	if err != nil {
		return Result{}, err
	}

	recordingID, err := ensureRecording(ctx, tx, title, durationMs, track.Tags.Composer, artistIDs, genres)
	if err != nil {
		return Result{}, err
	}

	releaseTrackID, err := ensureReleaseTrack(ctx, tx, releaseID, recordingID,
		nullableInt(trackNo), nullableInt(trackTotal), nullableInt(discNo), nullableInt(discTotal))
	if err != nil {
		return Result{}, err
	}

	// Identifica ediciones multi-disco contando los discos distintos usados por
	// sus posiciones (sin disc_no se asume disco 1).
	if _, err := tx.Exec(ctx, `
		UPDATE releases r
		SET disc_count = (
			SELECT GREATEST(1, count(DISTINCT COALESCE(rt.disc_no, 1)))
			FROM release_tracks rt
			WHERE rt.release_id = r.id
		)
		WHERE r.id = $1::uuid`, releaseID); err != nil {
		return Result{}, fmt.Errorf("actualizar discos de la edición: %w", err)
	}

	fileID, existing, err := ensureTrackFile(ctx, tx, track)
	if err != nil {
		return Result{}, err
	}

	if _, err := tx.Exec(ctx, `INSERT INTO raw_tags (track_file_id, data) VALUES ($1::uuid, $2)
		ON CONFLICT (track_file_id) DO UPDATE SET data = EXCLUDED.data`, fileID, rawTags); err != nil {
		return Result{}, err
	}

	// Un solo archivo primario por posición: se serializa por release_track para
	// que dos subidas concurrentes no choquen con el índice parcial.
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, releaseTrackID); err != nil {
		return Result{}, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO release_track_files (release_track_id, track_file_id, is_primary)
		VALUES ($1::uuid, $2::uuid,
			NOT EXISTS (SELECT 1 FROM release_track_files WHERE release_track_id = $1::uuid))
		ON CONFLICT (release_track_id, track_file_id) DO NOTHING`,
		releaseTrackID, fileID); err != nil {
		return Result{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return Result{}, err
	}

	return Result{
		ReleaseID:      releaseID,
		ReleaseTrackID: releaseTrackID,
		RecordingID:    recordingID,
		TrackFileID:    fileID,
		Existing:       existing,
	}, nil
}

func cleanArtists(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, a := range in {
		a = normalize.CleanName(a)
		k := normalize.Key(a)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, a)
	}
	return out
}

func normalizeGenres(raw string) []string {
	var out []string
	seen := map[string]bool{}
	for _, part := range strings.Split(raw, ";") {
		part = normalize.CleanName(part)
		if part == "" {
			continue
		}
		part = normalize.Genre(part)
		k := normalize.Key(part)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, part)
	}
	return out
}

func ensureArtist(ctx context.Context, tx pgx.Tx, name string) (string, error) {
	key := normalize.Key(name)
	var id string
	// DO UPDATE (no-op) garantiza una fila de retorno también cuando otra
	// transacción acaba de insertar el mismo artista: ON CONFLICT DO NOTHING
	// no ve la fila recién confirmada por el snapshot de la sentencia.
	err := tx.QueryRow(ctx, `
		INSERT INTO artists (name, name_norm) VALUES ($1, $2)
		ON CONFLICT (name_norm) DO UPDATE SET name_norm = EXCLUDED.name_norm
		RETURNING id::text`, name, key).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("artista %q: %w", name, err)
	}
	return id, nil
}

func ensureArtists(ctx context.Context, tx pgx.Tx, names []string) ([]string, error) {
	ids := make([]string, 0, len(names))
	for _, name := range names {
		id, err := ensureArtist(ctx, tx, name)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func ensureRelease(ctx context.Context, tx pgx.Tx, title, albumArtistID, releaseType string, year int) (string, error) {
	titleNorm := normalize.Key(title)
	var id string
	err := tx.QueryRow(ctx, `
		SELECT id::text FROM releases
		WHERE title_norm = $1 AND album_artist_id = $2::uuid
		  AND year IS NOT DISTINCT FROM $3::integer
		  AND deleted_at IS NULL
		ORDER BY created_at
		LIMIT 1`, titleNorm, albumArtistID, nullableInt(year)).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	id = uuid.NewString()
	_, err = tx.Exec(ctx, `
		INSERT INTO releases (id, title, title_norm, album_artist_id, release_type, year)
		VALUES ($1::uuid, $2, $3, $4::uuid, $5, $6)`,
		id, title, titleNorm, albumArtistID, releaseType, nullableInt(year))
	if err != nil {
		return "", err
	}
	return id, nil
}

func ensureRecording(ctx context.Context, tx pgx.Tx, title string, durationMs int, composer string, artistIDs, genres []string) (string, error) {
	titleNorm := normalize.Key(title)
	primaryArtistID := artistIDs[0]

	// Serializa la creación de la misma grabación entre subidas concurrentes
	// (por ejemplo, el mismo tema en un single y en un álbum).
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`,
		"recording|"+titleNorm+"|"+primaryArtistID); err != nil {
		return "", err
	}

	if durationMs > 0 {
		var id string
		err := tx.QueryRow(ctx, `
			SELECT r.id::text FROM recordings r
			WHERE r.title_norm = $1 AND r.deleted_at IS NULL
			  AND r.duration_ms BETWEEN $2 AND $3
			  AND EXISTS (
				SELECT 1 FROM recording_artists ra
				WHERE ra.recording_id = r.id AND ra.artist_id = $4::uuid AND ra.role = 'primary'
			  )
			ORDER BY abs(r.duration_ms - $2)
			LIMIT 1`,
			titleNorm, durationMs-2000, durationMs+2000, primaryArtistID).Scan(&id)
		if err == nil {
			return id, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
	}

	id := uuid.NewString()
	var genreID *string
	if len(genres) > 0 {
		gid, err := ensureGenre(ctx, tx, genres[0])
		if err != nil {
			return "", err
		}
		genreID = &gid
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO recordings (id, title, title_norm, duration_ms, genre_id, composer)
		VALUES ($1::uuid, $2, $3, $4, $5::uuid, NULLIF($6, ''))`,
		id, title, titleNorm, nullableInt(durationMs), genreID, normalize.CleanName(composer))
	if err != nil {
		return "", err
	}

	for i, artistID := range artistIDs {
		role := "featured"
		if i == 0 {
			role = "primary"
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO recording_artists (recording_id, artist_id, position, role)
			VALUES ($1::uuid, $2::uuid, $3, $4)
			ON CONFLICT DO NOTHING`, id, artistID, i, role); err != nil {
			return "", err
		}
	}
	for _, genre := range genres {
		gid, err := ensureGenre(ctx, tx, genre)
		if err != nil {
			return "", err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO recording_genres (recording_id, genre_id) VALUES ($1::uuid, $2::uuid)
			ON CONFLICT DO NOTHING`, id, gid); err != nil {
			return "", err
		}
	}
	return id, nil
}

func ensureGenre(ctx context.Context, tx pgx.Tx, name string) (string, error) {
	key := normalize.Key(name)
	var id string
	err := tx.QueryRow(ctx, `
		INSERT INTO genres (name, name_norm) VALUES ($1, $2)
		ON CONFLICT (name_norm) DO UPDATE SET name_norm = EXCLUDED.name_norm
		RETURNING id::text`, name, key).Scan(&id)
	if err != nil {
		return "", err
	}
	return id, nil
}

func ensureReleaseTrack(ctx context.Context, tx pgx.Tx, releaseID, recordingID string,
	trackNo, trackTotal, discNo, discTotal *int) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `
		SELECT id::text FROM release_tracks
		WHERE release_id = $1::uuid AND recording_id = $2::uuid
		  AND track_no IS NOT DISTINCT FROM $3::integer
		  AND disc_no IS NOT DISTINCT FROM $4::integer
		ORDER BY created_at
		LIMIT 1`, releaseID, recordingID, trackNo, discNo).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	id = uuid.NewString()
	_, err = tx.Exec(ctx, `
		INSERT INTO release_tracks (id, release_id, recording_id, track_no, track_total, disc_no, disc_total)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7)`,
		id, releaseID, recordingID, trackNo, trackTotal, discNo, discTotal)
	if err != nil {
		return "", err
	}
	return id, nil
}

func ensureTrackFile(ctx context.Context, tx pgx.Tx, track manifest.Track) (id string, existing bool, err error) {
	err = tx.QueryRow(ctx, `
		SELECT id::text FROM track_files WHERE sha256 = $1`, track.SHA256).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", false, err
	}

	id = uuid.NewString()
	var inserted bool
	err = tx.QueryRow(ctx, `
		INSERT INTO track_files
			(id, sha256, bitrate, sample_rate, channels, vbr, size_bytes, duration_ms, storage_key, art_key)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, ''))
		ON CONFLICT (sha256) DO UPDATE SET sha256 = EXCLUDED.sha256
		RETURNING id::text, (xmax = 0)`,
		id, track.SHA256, nullableInt(track.Tech.Bitrate), nullableInt(track.Tech.SampleRate),
		nullableInt(track.Tech.Channels), track.Tech.VBR, track.Size,
		nullableInt(int(math.Round(track.Tech.DurationSec*1000))),
		storage.AudioKey(track.SHA256), track.ArtKey).Scan(&id, &inserted)
	if err != nil {
		return "", false, err
	}
	// El ON CONFLICT pudo encontrar un archivo creado por otra subida.
	return id, !inserted, nil
}

func nullableInt(v int) *int {
	if v == 0 {
		return nil
	}
	return &v
}
