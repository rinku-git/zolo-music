// Package catalog expone las consultas de lectura del catálogo: artistas,
// ediciones, grabaciones y búsqueda.
package catalog

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fredyaranmx/musicapp/pkg/normalize"
)

// ErrNotFound indica que el recurso no existe o está borrado.
var ErrNotFound = errors.New("no encontrado")

// ErrInvalidCursor indica un cursor de paginación mal formado.
var ErrInvalidCursor = errors.New("cursor inválido")

// ErrEmptyQuery indica una búsqueda sin texto.
var ErrEmptyQuery = errors.New("consulta vacía")

// DefaultLimit y MaxLimit acotan la paginación.
const (
	DefaultLimit = 50
	MaxLimit     = 200
)

// Service consulta el catálogo en PostgreSQL.
type Service struct {
	pool *pgxpool.Pool
}

// New construye el servicio.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// ArtistRef es la vista mínima de un artista.
type ArtistRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Artist es un artista con datos de catálogo.
type Artist struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	SortName     string `json:"sort_name,omitempty"`
	ReleaseCount int    `json:"release_count"`
	HasArt       bool   `json:"has_art"`
	ImageSHA256  string `json:"image_sha256,omitempty"`
	ArtURL       string `json:"art_url,omitempty"`
	norm         string
}

// ArtistPage es una página de artistas.
type ArtistPage struct {
	Artists   []Artist `json:"artists"`
	NextAfter string   `json:"next_after,omitempty"`
}

// Release es una edición en un listado.
type Release struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Type        string     `json:"type"`
	Year        *int       `json:"year,omitempty"`
	AlbumArtist *ArtistRef `json:"album_artist,omitempty"`
	TrackCount  int        `json:"track_count"`
	DiscCount   int        `json:"disc_count"`
	HasArt      bool       `json:"has_art"`
	ArtURL      string     `json:"art_url,omitempty"`
	norm        string
}

// ReleasePage es una página de ediciones.
type ReleasePage struct {
	Releases  []Release `json:"releases"`
	NextAfter string    `json:"next_after,omitempty"`
}

// ReleaseTrack es una posición dentro de una edición.
type ReleaseTrack struct {
	ID           string   `json:"id"`
	RecordingID  string   `json:"recording_id"`
	Title        string   `json:"title"`
	Artists      []string `json:"artists,omitempty"`
	DiscNo       *int     `json:"disc_no,omitempty"`
	TrackNo      *int     `json:"track_no,omitempty"`
	DurationMS   *int     `json:"duration_ms,omitempty"`
	HasFile      bool     `json:"has_file"`
	IsPrimaryArt bool     `json:"-"`
}

// ReleaseDetail es una edición con sus pistas.
type ReleaseDetail struct {
	Release
	Tracks []ReleaseTrack `json:"tracks"`
	// Favorited indica si la edición está guardada en la biblioteca del usuario
	// que hace la petición. El catálogo no conoce usuarios: lo rellena la API.
	Favorited bool `json:"favorited"`
}

// Appearance describe una edición donde aparece una grabación.
type Appearance struct {
	ReleaseID   string     `json:"release_id"`
	Title       string     `json:"title"`
	Type        string     `json:"type"`
	Year        *int       `json:"year,omitempty"`
	AlbumArtist *ArtistRef `json:"album_artist,omitempty"`
	DiscNo      *int       `json:"disc_no,omitempty"`
	TrackNo     *int       `json:"track_no,omitempty"`
}

// Recording es una grabación con sus artistas y apariciones.
type Recording struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	DurationMS  *int         `json:"duration_ms,omitempty"`
	Genre       string       `json:"genre,omitempty"`
	Artists     []ArtistRef  `json:"artists"`
	Appearances []Appearance `json:"appearances"`
	HasFile     bool         `json:"has_file"`
}

// RecordingSummary es una grabación en resultados de búsqueda.
type RecordingSummary struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Artists    []string `json:"artists,omitempty"`
	DurationMS *int     `json:"duration_ms,omitempty"`
	HasFile    bool     `json:"has_file"`
	ArtURL     string   `json:"art_url,omitempty"`
}

// SearchResults agrupa los resultados por tipo.
type SearchResults struct {
	Query      string             `json:"query"`
	Artists    []Artist           `json:"artists"`
	Releases   []Release          `json:"releases"`
	Recordings []RecordingSummary `json:"recordings"`
}

// Options de listado.
type ListOptions struct {
	After        string
	Limit        int
	Type         string
	ArtistID     string
	Query        string
	Sort         string
	MissingImage bool
	WithReleases bool
}

// SearchOptions configura una búsqueda.
type SearchOptions struct {
	Query string
	Type  string
	Limit int
}

func clampLimit(n int) int {
	if n <= 0 {
		return DefaultLimit
	}
	if n > MaxLimit {
		return MaxLimit
	}
	return n
}

const cursorSep = "\x1f"

func encodeCursor(parts ...string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strings.Join(parts, cursorSep)))
}

func decodeCursor(s string) ([]string, bool) {
	if s == "" {
		return nil, true
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, false
	}
	parts := strings.Split(string(raw), cursorSep)
	if len(parts) != 2 || parts[1] == "" {
		return nil, false
	}
	return parts, true
}

// Artists devuelve artistas ordenados por nombre normalizado.
func (s *Service) Artists(ctx context.Context, opts ListOptions) (ArtistPage, error) {
	limit := clampLimit(opts.Limit)
	cursor, ok := decodeCursor(opts.After)
	if !ok {
		return ArtistPage{}, ErrInvalidCursor
	}

	sql := `
		SELECT a.id, a.name, COALESCE(a.sort_name, ''),
			(SELECT count(*) FROM releases r
			 WHERE r.album_artist_id = a.id AND r.deleted_at IS NULL),
			EXISTS (
				SELECT 1 FROM releases r
				JOIN release_tracks rt ON rt.release_id = r.id
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				JOIN track_files tf ON tf.id = rtf.track_file_id
				WHERE r.album_artist_id = a.id AND tf.art_key IS NOT NULL
			), COALESCE(a.image_sha256, ''), a.name_norm
		FROM artists a`
	args := []any{}
	where := []string{}
	if key := normalize.Key(opts.Query); key != "" {
		args = append(args, "%"+escapeLike(key)+"%")
		where = append(where, fmt.Sprintf(`a.name_norm LIKE $%d ESCAPE '\'`, len(args)))
	}
	if opts.MissingImage {
		where = append(where, `a.image_sha256 IS NULL`)
	}
	if opts.WithReleases {
		where = append(where, `EXISTS (
			SELECT 1 FROM releases r
			WHERE r.album_artist_id = a.id AND r.deleted_at IS NULL
		)`)
	}
	if cursor != nil {
		args = append(args, cursor[0], cursor[1])
		where = append(where, fmt.Sprintf(`(a.name_norm, a.id) > ($%d, $%d)`, len(args)-1, len(args)))
	}
	if len(where) > 0 {
		sql += ` WHERE ` + strings.Join(where, ` AND `)
	}
	sql += fmt.Sprintf(` ORDER BY a.name_norm, a.id LIMIT %d`, limit+1)

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return ArtistPage{}, err
	}
	defer rows.Close()

	page := ArtistPage{Artists: []Artist{}}
	for rows.Next() {
		var a Artist
		if err := rows.Scan(&a.ID, &a.Name, &a.SortName, &a.ReleaseCount, &a.HasArt, &a.ImageSHA256, &a.norm); err != nil {
			return ArtistPage{}, err
		}
		page.Artists = append(page.Artists, a)
	}
	if err := rows.Err(); err != nil {
		return ArtistPage{}, err
	}
	if len(page.Artists) > limit {
		page.Artists = page.Artists[:limit]
		last := page.Artists[limit-1]
		page.NextAfter = encodeCursor(last.norm, last.ID)
	}
	return page, nil
}

func (s *Service) artist(ctx context.Context, id string) (*Artist, error) {
	var a Artist
	err := s.pool.QueryRow(ctx, `
		SELECT a.id, a.name, COALESCE(a.sort_name, ''),
			(SELECT count(*) FROM releases r
			 WHERE r.album_artist_id = a.id AND r.deleted_at IS NULL),
			COALESCE(a.image_sha256, ''), a.name_norm
		FROM artists a WHERE a.id = $1`, id).
		Scan(&a.ID, &a.Name, &a.SortName, &a.ReleaseCount, &a.ImageSHA256, &a.norm)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

// ArtistDetail es un artista con sus ediciones.
type ArtistDetail struct {
	Artist
	// TrackCount cuenta grabaciones distintas en los lanzamientos del artista.
	TrackCount int `json:"track_count"`
	// ArtURLFull es la variante grande de la foto del artista; la rellena la API.
	ArtURLFull string    `json:"art_url_full,omitempty"`
	Following  bool      `json:"following"`
	Releases   []Release `json:"releases"`
}

// Artist devuelve un artista con sus ediciones.
func (s *Service) ArtistDetail(ctx context.Context, id string) (ArtistDetail, error) {
	a, err := s.artist(ctx, id)
	if err != nil {
		return ArtistDetail{}, err
	}
	releases, err := s.releasesByArtist(ctx, id, 500)
	if err != nil {
		return ArtistDetail{}, err
	}
	var trackCount int
	if err := s.pool.QueryRow(ctx, `
		SELECT count(DISTINCT rt.recording_id)
		FROM release_tracks rt
		JOIN releases r ON r.id = rt.release_id
		WHERE r.album_artist_id = $1::uuid AND r.deleted_at IS NULL`, id).
		Scan(&trackCount); err != nil {
		return ArtistDetail{}, err
	}
	return ArtistDetail{Artist: *a, TrackCount: trackCount, Releases: releases}, nil
}

// PopularTrack es una pista destacada de un artista.
type PopularTrack struct {
	RecordingID  string   `json:"recording_id"`
	Title        string   `json:"title"`
	Artists      []string `json:"artists,omitempty"`
	DurationMS   *int     `json:"duration_ms,omitempty"`
	HasFile      bool     `json:"has_file"`
	ReleaseID    string   `json:"release_id,omitempty"`
	ReleaseTitle string   `json:"release_title,omitempty"`
	ArtURL       string   `json:"art_url,omitempty"`
}

// ArtistPopular devuelve las pistas del artista ordenadas por escuchas reales
// en play_history. Las pistas sin escuchas se rellenan por lanzamiento más
// reciente (y dentro de él, por disco y pista) para que la sección siempre
// tenga contenido. Solo incluye grabaciones con archivo reproducible.
func (s *Service) ArtistPopular(ctx context.Context, artistID string, limit int) ([]PopularTrack, error) {
	if limit <= 0 || limit > 50 {
		limit = 5
	}
	rows, err := s.pool.Query(ctx, `
		WITH artist_recordings AS (
			SELECT DISTINCT rec.id, rec.title, rec.title_norm, rec.duration_ms
			FROM recordings rec
			JOIN recording_artists ra ON ra.recording_id = rec.id AND ra.artist_id = $1::uuid
			WHERE rec.deleted_at IS NULL
			  AND EXISTS (
				SELECT 1
				FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				WHERE rt.recording_id = rec.id
			  )
		),
		plays AS (
			SELECT rs.recording_id, rs.plays, rs.last_played_at AS last_played
			FROM recording_stats rs
			JOIN artist_recordings ar ON ar.id = rs.recording_id
		),
		primary_release AS (
			SELECT DISTINCT ON (rt.recording_id)
				rt.recording_id, r.id AS release_id, r.title AS release_title,
				r.year, rt.disc_no, rt.track_no
			FROM release_tracks rt
			JOIN releases r ON r.id = rt.release_id AND r.deleted_at IS NULL
			JOIN artist_recordings ar ON ar.id = rt.recording_id
			ORDER BY rt.recording_id,
				(r.album_artist_id IS NOT DISTINCT FROM $1::uuid) DESC,
				r.year DESC NULLS LAST,
				rt.disc_no NULLS FIRST, rt.track_no NULLS FIRST,
				r.created_at DESC
		)
		SELECT ar.id, ar.title,
			COALESCE((
				SELECT array_agg(DISTINCT a.name)
				FROM recording_artists ra2
				JOIN artists a ON a.id = ra2.artist_id
				WHERE ra2.recording_id = ar.id
			), '{}'),
			ar.duration_ms,
			pr.release_id, pr.release_title
		FROM artist_recordings ar
		LEFT JOIN plays p ON p.recording_id = ar.id
		LEFT JOIN primary_release pr ON pr.recording_id = ar.id
		ORDER BY COALESCE(p.plays, 0) DESC,
			p.last_played DESC NULLS LAST,
			pr.year DESC NULLS LAST,
			pr.disc_no NULLS FIRST, pr.track_no NULLS FIRST,
			ar.title_norm, ar.id
		LIMIT $2`, artistID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []PopularTrack{}
	for rows.Next() {
		var t PopularTrack
		var releaseID, releaseTitle *string
		if err := rows.Scan(&t.RecordingID, &t.Title, &t.Artists, &t.DurationMS,
			&releaseID, &releaseTitle); err != nil {
			return nil, err
		}
		t.HasFile = true
		if releaseID != nil {
			t.ReleaseID = *releaseID
		}
		if releaseTitle != nil {
			t.ReleaseTitle = *releaseTitle
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ArtistImage es la imagen manual de un artista con sus variantes en B2.
type ArtistImage struct {
	SHA256   string            `json:"sha256"`
	Variants map[string]string `json:"variants"`
}

// ArtistImage devuelve la imagen activa. ErrNotFound si el artista no tiene.
func (s *Service) ArtistImage(ctx context.Context, id string) (ArtistImage, error) {
	var out ArtistImage
	var raw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT COALESCE(image_sha256, ''), image_variants
		FROM artists WHERE id = $1`, id).Scan(&out.SHA256, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return ArtistImage{}, ErrNotFound
	}
	if err != nil {
		return ArtistImage{}, err
	}
	if out.SHA256 == "" || len(raw) == 0 {
		return ArtistImage{}, ErrNotFound
	}
	if err := json.Unmarshal(raw, &out.Variants); err != nil {
		return ArtistImage{}, err
	}
	if out.Variants["thumb"] == "" || out.Variants["full"] == "" {
		return ArtistImage{}, ErrNotFound
	}
	return out, nil
}

func (s *Service) releasesByArtist(ctx context.Context, artistID string, limit int) ([]Release, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.title, r.title_norm, r.release_type, r.year, ar.id, ar.name,
			(SELECT count(*) FROM release_tracks rt WHERE rt.release_id = r.id),
			COALESCE(r.disc_count, 1),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				JOIN track_files tf ON tf.id = rtf.track_file_id
				WHERE rt.release_id = r.id AND tf.art_key IS NOT NULL
			)
		FROM releases r
		LEFT JOIN artists ar ON ar.id = r.album_artist_id
		WHERE r.album_artist_id = $1 AND r.deleted_at IS NULL
		ORDER BY r.year DESC NULLS LAST, r.title_norm, r.id
		LIMIT $2`, artistID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReleases(rows)
}

func scanReleases(rows pgx.Rows) ([]Release, error) {
	out := []Release{}
	for rows.Next() {
		var r Release
		var artistID, artistName *string
		if err := rows.Scan(&r.ID, &r.Title, &r.norm, &r.Type, &r.Year, &artistID, &artistName,
			&r.TrackCount, &r.DiscCount, &r.HasArt); err != nil {
			return nil, err
		}
		if artistID != nil && artistName != nil {
			r.AlbumArtist = &ArtistRef{ID: *artistID, Name: *artistName}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Releases devuelve ediciones paginadas.
func (s *Service) Releases(ctx context.Context, opts ListOptions) (ReleasePage, error) {
	limit := clampLimit(opts.Limit)
	newest := opts.Sort == "newest"
	var cursor []string
	if newest {
		// Novedades por fecha de alta: no hay cursor, se pide una sola página.
		if opts.After != "" {
			return ReleasePage{}, ErrInvalidCursor
		}
	} else {
		var ok bool
		cursor, ok = decodeCursor(opts.After)
		if !ok {
			return ReleasePage{}, ErrInvalidCursor
		}
	}

	var where []string
	var args []any
	add := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if opts.Type != "" {
		where = append(where, "r.release_type = "+add(opts.Type))
	}
	if opts.ArtistID != "" {
		where = append(where, "r.album_artist_id = "+add(opts.ArtistID))
	}
	if cursor != nil {
		p1, p2 := add(cursor[0]), add(cursor[1])
		where = append(where, fmt.Sprintf("(r.title_norm, r.id) > (%s, %s)", p1, p2))
	}
	where = append(where, "r.deleted_at IS NULL")

	order := "r.title_norm, r.id"
	if newest {
		order = "r.created_at DESC, r.id DESC"
	}

	sql := `
		SELECT r.id, r.title, r.title_norm, r.release_type, r.year, ar.id, ar.name,
			(SELECT count(*) FROM release_tracks rt WHERE rt.release_id = r.id),
			COALESCE(r.disc_count, 1),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				JOIN track_files tf ON tf.id = rtf.track_file_id
				WHERE rt.release_id = r.id AND tf.art_key IS NOT NULL
			)
		FROM releases r
		LEFT JOIN artists ar ON ar.id = r.album_artist_id
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY ` + order + `
		LIMIT ` + fmt.Sprint(limit+1)
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return ReleasePage{}, err
	}
	defer rows.Close()

	list, err := scanReleases(rows)
	if err != nil {
		return ReleasePage{}, err
	}
	page := ReleasePage{Releases: list}
	if len(list) > limit {
		page.Releases = list[:limit]
		last := page.Releases[limit-1]
		if !newest {
			page.NextAfter = encodeCursor(last.norm, last.ID)
		}
	}
	return page, nil
}

// ReleasesByIDs devuelve las ediciones indicadas respetando el orden de los IDs.
func (s *Service) ReleasesByIDs(ctx context.Context, ids []string) ([]Release, error) {
	if len(ids) == 0 {
		return []Release{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT r.id, r.title, r.title_norm, r.release_type, r.year, ar.id, ar.name,
			(SELECT count(*) FROM release_tracks rt WHERE rt.release_id = r.id),
			COALESCE(r.disc_count, 1),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				JOIN track_files tf ON tf.id = rtf.track_file_id
				WHERE rt.release_id = r.id AND tf.art_key IS NOT NULL
			)
		FROM releases r
		LEFT JOIN artists ar ON ar.id = r.album_artist_id
		WHERE r.id = ANY($1) AND r.deleted_at IS NULL`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list, err := scanReleases(rows)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Release, len(list))
	for _, rel := range list {
		byID[rel.ID] = rel
	}
	out := make([]Release, 0, len(list))
	for _, id := range ids {
		if rel, ok := byID[id]; ok {
			out = append(out, rel)
		}
	}
	return out, nil
}

// ArtistsByIDs devuelve los artistas indicados respetando el orden de los IDs.
func (s *Service) ArtistsByIDs(ctx context.Context, ids []string) ([]Artist, error) {
	if len(ids) == 0 {
		return []Artist{}, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.name, COALESCE(a.sort_name, ''),
			(SELECT count(*) FROM releases r
			 WHERE r.album_artist_id = a.id AND r.deleted_at IS NULL),
			EXISTS (
				SELECT 1 FROM releases r
				JOIN release_tracks rt ON rt.release_id = r.id
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				JOIN track_files tf ON tf.id = rtf.track_file_id
				WHERE r.album_artist_id = a.id AND tf.art_key IS NOT NULL
			), COALESCE(a.image_sha256, ''), a.name_norm
		FROM artists a
		WHERE a.id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := make(map[string]Artist, len(ids))
	for rows.Next() {
		var a Artist
		if err := rows.Scan(&a.ID, &a.Name, &a.SortName, &a.ReleaseCount, &a.HasArt,
			&a.ImageSHA256, &a.norm); err != nil {
			return nil, err
		}
		byID[a.ID] = a
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]Artist, 0, len(byID))
	for _, id := range ids {
		if a, ok := byID[id]; ok {
			out = append(out, a)
		}
	}
	return out, nil
}

// Release devuelve una edición con sus pistas.
func (s *Service) ReleaseDetail(ctx context.Context, id string) (ReleaseDetail, error) {
	var d ReleaseDetail
	var artistID, artistName *string
	err := s.pool.QueryRow(ctx, `
		SELECT r.id, r.title, r.title_norm, r.release_type, r.year, ar.id, ar.name,
			(SELECT count(*) FROM release_tracks rt WHERE rt.release_id = r.id),
			COALESCE(r.disc_count, 1),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				JOIN track_files tf ON tf.id = rtf.track_file_id
				WHERE rt.release_id = r.id AND tf.art_key IS NOT NULL
			)
		FROM releases r
		LEFT JOIN artists ar ON ar.id = r.album_artist_id
		WHERE r.id = $1 AND r.deleted_at IS NULL`, id).
		Scan(&d.ID, &d.Title, &d.norm, &d.Type, &d.Year, &artistID, &artistName, &d.TrackCount, &d.DiscCount, &d.HasArt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ReleaseDetail{}, ErrNotFound
	}
	if err != nil {
		return ReleaseDetail{}, err
	}
	if artistID != nil && artistName != nil {
		d.AlbumArtist = &ArtistRef{ID: *artistID, Name: *artistName}
	}

	rows, err := s.pool.Query(ctx, `
		SELECT rt.id, rt.recording_id, COALESCE(rt.title, rec.title),
			COALESCE(array_agg(DISTINCT ar.name) FILTER (WHERE ar.name IS NOT NULL), '{}'),
			rt.disc_no, rt.track_no, rec.duration_ms,
			EXISTS (SELECT 1 FROM release_track_files rtf WHERE rtf.release_track_id = rt.id)
		FROM release_tracks rt
		JOIN recordings rec ON rec.id = rt.recording_id
		LEFT JOIN recording_artists ra ON ra.recording_id = rec.id AND ra.role = 'primary'
		LEFT JOIN artists ar ON ar.id = ra.artist_id
		WHERE rt.release_id = $1
		GROUP BY rt.id, rec.title, rec.duration_ms
		ORDER BY rt.disc_no NULLS FIRST, rt.track_no NULLS FIRST, rt.created_at`, id)
	if err != nil {
		return ReleaseDetail{}, err
	}
	defer rows.Close()

	d.Tracks = []ReleaseTrack{}
	for rows.Next() {
		var t ReleaseTrack
		if err := rows.Scan(&t.ID, &t.RecordingID, &t.Title, &t.Artists,
			&t.DiscNo, &t.TrackNo, &t.DurationMS, &t.HasFile); err != nil {
			return ReleaseDetail{}, err
		}
		d.Tracks = append(d.Tracks, t)
	}
	if err := rows.Err(); err != nil {
		return ReleaseDetail{}, err
	}
	return d, nil
}

// RecordingDetail devuelve una grabación con artistas y apariciones.
func (s *Service) RecordingDetail(ctx context.Context, id string) (Recording, error) {
	var r Recording
	err := s.pool.QueryRow(ctx, `
		SELECT rec.id, rec.title, rec.duration_ms, COALESCE(g.name, ''),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				WHERE rt.recording_id = rec.id
			)
		FROM recordings rec
		LEFT JOIN genres g ON g.id = rec.genre_id
		WHERE rec.id = $1 AND rec.deleted_at IS NULL`, id).
		Scan(&r.ID, &r.Title, &r.DurationMS, &r.Genre, &r.HasFile)
	if errors.Is(err, pgx.ErrNoRows) {
		return Recording{}, ErrNotFound
	}
	if err != nil {
		return Recording{}, err
	}

	arRows, err := s.pool.Query(ctx, `
		SELECT a.id, a.name FROM recording_artists ra
		JOIN artists a ON a.id = ra.artist_id
		WHERE ra.recording_id = $1
		ORDER BY ra.position, a.name`, id)
	if err != nil {
		return Recording{}, err
	}
	defer arRows.Close()
	r.Artists = []ArtistRef{}
	for arRows.Next() {
		var a ArtistRef
		if err := arRows.Scan(&a.ID, &a.Name); err != nil {
			return Recording{}, err
		}
		r.Artists = append(r.Artists, a)
	}
	if err := arRows.Err(); err != nil {
		return Recording{}, err
	}

	apRows, err := s.pool.Query(ctx, `
		SELECT r.id, r.title, r.release_type, r.year, ar.id, ar.name,
			rt.disc_no, rt.track_no
		FROM release_tracks rt
		JOIN releases r ON r.id = rt.release_id
		LEFT JOIN artists ar ON ar.id = r.album_artist_id
		WHERE rt.recording_id = $1 AND r.deleted_at IS NULL
		ORDER BY r.year NULLS LAST, r.title_norm, rt.disc_no, rt.track_no`, id)
	if err != nil {
		return Recording{}, err
	}
	defer apRows.Close()
	r.Appearances = []Appearance{}
	for apRows.Next() {
		var a Appearance
		var artistID, artistName *string
		if err := apRows.Scan(&a.ReleaseID, &a.Title, &a.Type, &a.Year,
			&artistID, &artistName, &a.DiscNo, &a.TrackNo); err != nil {
			return Recording{}, err
		}
		if artistID != nil && artistName != nil {
			a.AlbumArtist = &ArtistRef{ID: *artistID, Name: *artistName}
		}
		r.Appearances = append(r.Appearances, a)
	}
	return r, apRows.Err()
}

// StreamKey devuelve la clave del archivo preferido de una grabación.
func (s *Service) StreamKey(ctx context.Context, recordingID string) (string, error) {
	var key string
	err := s.pool.QueryRow(ctx, `
		SELECT tf.storage_key
		FROM release_tracks rt
		JOIN release_track_files rtf ON rtf.release_track_id = rt.id
		JOIN track_files tf ON tf.id = rtf.track_file_id
		WHERE rt.recording_id = $1
		ORDER BY rtf.is_primary DESC, tf.ingested_at
		LIMIT 1`, recordingID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return key, err
}

// ArtKey devuelve la clave de la carátula de una edición.
func (s *Service) ArtKey(ctx context.Context, releaseID string) (string, error) {
	var key string
	err := s.pool.QueryRow(ctx, `
		SELECT tf.art_key
		FROM release_tracks rt
		JOIN release_track_files rtf ON rtf.release_track_id = rt.id
		JOIN track_files tf ON tf.id = rtf.track_file_id
		WHERE rt.release_id = $1 AND tf.art_key IS NOT NULL
		ORDER BY rtf.is_primary DESC, rt.disc_no NULLS FIRST, rt.track_no NULLS FIRST
		LIMIT 1`, releaseID).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return key, err
}

// ArtKeys resuelve en una sola consulta la carátula principal de varias
// ediciones, para no firmar una URL por cada fila del listado.
func (s *Service) ArtKeys(ctx context.Context, releaseIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(releaseIDs))
	if len(releaseIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT ON (rt.release_id) rt.release_id, tf.art_key
		FROM release_tracks rt
		JOIN release_track_files rtf ON rtf.release_track_id = rt.id
		JOIN track_files tf ON tf.id = rtf.track_file_id
		WHERE rt.release_id = ANY($1) AND tf.art_key IS NOT NULL
		ORDER BY rt.release_id, rtf.is_primary DESC,
			rt.disc_no NULLS FIRST, rt.track_no NULLS FIRST`, releaseIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		out[id] = key
	}
	return out, rows.Err()
}

// RecordingArtKeys resuelve la carátula principal de varias grabaciones a
// partir de la primera edición que las contiene. Sirve para favoritos y listas.
func (s *Service) RecordingArtKeys(ctx context.Context, recordingIDs []string) (map[string]string, error) {
	out := make(map[string]string, len(recordingIDs))
	if len(recordingIDs) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
		SELECT DISTINCT ON (rt.recording_id) rt.recording_id, tf.art_key
		FROM release_tracks rt
		JOIN release_track_files rtf ON rtf.release_track_id = rt.id
		JOIN track_files tf ON tf.id = rtf.track_file_id
		WHERE rt.recording_id = ANY($1) AND tf.art_key IS NOT NULL
		ORDER BY rt.recording_id, rtf.is_primary DESC,
			rt.disc_no NULLS FIRST, rt.track_no NULLS FIRST`, recordingIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		out[id] = key
	}
	return out, rows.Err()
}

// Search busca artistas, ediciones y grabaciones por texto.
// escapeLike neutraliza los comodines de LIKE para buscar el texto literal.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func (s *Service) Search(ctx context.Context, opts SearchOptions) (SearchResults, error) {
	q := strings.TrimSpace(opts.Query)
	key := normalize.Key(q)
	if key == "" {
		return SearchResults{}, ErrEmptyQuery
	}
	limit := clampLimit(opts.Limit)
	if limit > 50 {
		limit = 50
	}
	pattern := "%" + escapeLike(key) + "%"
	prefix := escapeLike(key) + "%"

	out := SearchResults{Query: q, Artists: []Artist{}, Releases: []Release{}, Recordings: []RecordingSummary{}}

	if opts.Type == "" || opts.Type == "artists" {
		rows, err := s.pool.Query(ctx, `
			SELECT a.id, a.name, COALESCE(a.sort_name, ''),
				(SELECT count(*) FROM releases r
				 WHERE r.album_artist_id = a.id AND r.deleted_at IS NULL),
				COALESCE(a.image_sha256, ''), a.name_norm
			FROM artists a
			WHERE a.name_norm LIKE $1 ESCAPE '\'
			ORDER BY (a.name_norm = $2) DESC, (a.name_norm LIKE $3 ESCAPE '\') DESC,
				similarity(a.name_norm, $2) DESC, a.name_norm
			LIMIT $4`, pattern, key, prefix, limit)
		if err != nil {
			return SearchResults{}, err
		}
		for rows.Next() {
			var a Artist
			if err := rows.Scan(&a.ID, &a.Name, &a.SortName, &a.ReleaseCount, &a.ImageSHA256, &a.norm); err != nil {
				rows.Close()
				return SearchResults{}, err
			}
			out.Artists = append(out.Artists, a)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return SearchResults{}, err
		}
	}

	if opts.Type == "" || opts.Type == "releases" {
		list, err := s.searchReleases(ctx, pattern, key, prefix, limit)
		if err != nil {
			return SearchResults{}, err
		}
		out.Releases = list
	}

	if opts.Type == "" || opts.Type == "recordings" {
		list, err := s.searchRecordings(ctx, pattern, key, prefix, limit)
		if err != nil {
			return SearchResults{}, err
		}
		out.Recordings = list
	}
	return out, nil
}

// searchReleases busca por título o artista principal en dos ramas indexadas
// (trigram) unidas con UNION, en lugar de un OR que impide usar los índices.
func (s *Service) searchReleases(ctx context.Context, pattern, key, prefix string, limit int) ([]Release, error) {
	rows, err := s.pool.Query(ctx, `
		WITH matched AS (
			SELECT r.id
			FROM releases r
			WHERE r.deleted_at IS NULL
			  AND r.title_norm LIKE $1 ESCAPE '\'
			UNION
			SELECT r.id
			FROM releases r
			JOIN artists ar ON ar.id = r.album_artist_id
			WHERE r.deleted_at IS NULL
			  AND ar.name_norm LIKE $1 ESCAPE '\'
		)
		SELECT r.id, r.title, r.title_norm, r.release_type, r.year, ar.id, ar.name,
			(SELECT count(*) FROM release_tracks rt WHERE rt.release_id = r.id),
			COALESCE(r.disc_count, 1),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				JOIN track_files tf ON tf.id = rtf.track_file_id
				WHERE rt.release_id = r.id AND tf.art_key IS NOT NULL
			)
		FROM matched m
		JOIN releases r ON r.id = m.id AND r.deleted_at IS NULL
		LEFT JOIN artists ar ON ar.id = r.album_artist_id
		ORDER BY (r.title_norm = $2) DESC, (r.title_norm LIKE $3 ESCAPE '\') DESC,
			similarity(r.title_norm, $2) DESC, r.title_norm
		LIMIT $4`, pattern, key, prefix, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanReleases(rows)
}

// searchRecordings combina FTS (search_vector GIN) con fallback trigram sobre
// título y artista principal. Cada rama puede resolverse por índice; el UNION
// evita el OR que antes forzaba scans completos.
func (s *Service) searchRecordings(ctx context.Context, pattern, key, prefix string, limit int) ([]RecordingSummary, error) {
	rows, err := s.pool.Query(ctx, `
		WITH q AS (
			SELECT websearch_to_tsquery('simple', unaccent($2)) AS tsq
		),
		matched AS (
			SELECT rec.id
			FROM recordings rec, q
			WHERE rec.deleted_at IS NULL
			  AND rec.search_vector @@ q.tsq
			UNION
			SELECT rec.id
			FROM recordings rec
			WHERE rec.deleted_at IS NULL
			  AND rec.title_norm LIKE $1 ESCAPE '\'
			UNION
			SELECT ra.recording_id
			FROM recording_artists ra
			JOIN artists ar ON ar.id = ra.artist_id
			WHERE ra.role = 'primary'
			  AND ar.name_norm LIKE $1 ESCAPE '\'
		)
		SELECT rec.id, rec.title, rec.duration_ms,
			COALESCE(array_agg(DISTINCT ar.name) FILTER (WHERE ar.name IS NOT NULL), '{}'),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				WHERE rt.recording_id = rec.id
			)
		FROM matched m
		JOIN recordings rec ON rec.id = m.id AND rec.deleted_at IS NULL
		LEFT JOIN recording_artists ra ON ra.recording_id = rec.id AND ra.role = 'primary'
		LEFT JOIN artists ar ON ar.id = ra.artist_id
		GROUP BY rec.id
		ORDER BY (rec.title_norm = $2) DESC, (rec.title_norm LIKE $3 ESCAPE '\') DESC,
			similarity(rec.title_norm, $2) DESC, rec.title_norm
		LIMIT $4`, pattern, key, prefix, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []RecordingSummary{}
	for rows.Next() {
		var r RecordingSummary
		if err := rows.Scan(&r.ID, &r.Title, &r.DurationMS, &r.Artists, &r.HasFile); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
