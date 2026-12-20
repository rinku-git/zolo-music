// Package library gestiona los datos por usuario que apuntan a grabaciones:
// favoritos y listas de reproducción.
package library

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound indica que la lista o grabación no existe o no pertenece al usuario.
var ErrNotFound = errors.New("no encontrado")

// Service lee y escribe favoritos y listas en PostgreSQL.
type Service struct {
	pool *pgxpool.Pool
}

// New construye el servicio.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Recording es una grabación vista desde la biblioteca del usuario.
type Recording struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Artists    []string `json:"artists,omitempty"`
	DurationMS *int     `json:"duration_ms,omitempty"`
	HasFile    bool     `json:"has_file"`
	ArtURL     string   `json:"art_url,omitempty"`
}

// Playlist es una lista propiedad de un usuario.
type Playlist struct {
	ID          string    `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description,omitempty"`
	ItemCount   int       `json:"item_count"`
	ArtURL      string    `json:"art_url,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	// CoverRecordingID es la primera pista de la lista; la API la usa para
	// firmar ArtURL y no se serializa.
	CoverRecordingID string `json:"-"`
}

// PlaylistItem es una posición de una lista con los datos de su grabación.
type PlaylistItem struct {
	ID          string   `json:"id"`
	RecordingID string   `json:"recording_id"`
	Position    int      `json:"position"`
	Title       string   `json:"title"`
	Artists     []string `json:"artists,omitempty"`
	DurationMS  *int     `json:"duration_ms,omitempty"`
	HasFile     bool     `json:"has_file"`
	ArtURL      string   `json:"art_url,omitempty"`
}

// PlaylistDetail incluye las pistas de una lista.
type PlaylistDetail struct {
	Playlist
	Items []PlaylistItem `json:"items"`
}

// Favorites devuelve las grabaciones favoritas del usuario, de la más reciente
// a la más antigua.
func (s *Service) Favorites(ctx context.Context, userID string) ([]Recording, error) {
	return s.favorites(ctx, userID, 0, 0)
}

// FavoritesPage devuelve una página de favoritos usando LIMIT/OFFSET.
func (s *Service) FavoritesPage(ctx context.Context, userID string, limit, offset int) ([]Recording, error) {
	return s.favorites(ctx, userID, limit, offset)
}

func (s *Service) favorites(ctx context.Context, userID string, limit, offset int) ([]Recording, error) {
	query := `
		SELECT rec.id, rec.title, rec.duration_ms,
			COALESCE(array_agg(DISTINCT ar.name) FILTER (WHERE ar.name IS NOT NULL), '{}'),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				WHERE rt.recording_id = rec.id
			)
		FROM favorites f
		JOIN recordings rec ON rec.id = f.recording_id AND rec.deleted_at IS NULL
		LEFT JOIN recording_artists ra ON ra.recording_id = rec.id AND ra.role = 'primary'
		LEFT JOIN artists ar ON ar.id = ra.artist_id
		WHERE f.user_id = $1
		GROUP BY rec.id, f.created_at
		ORDER BY f.created_at DESC, rec.id`
	args := []any{userID}
	if limit > 0 {
		query += ` LIMIT $2 OFFSET $3`
		args = append(args, limit, offset)
	}
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Recording{}
	for rows.Next() {
		var rec Recording
		if err := rows.Scan(&rec.ID, &rec.Title, &rec.DurationMS, &rec.Artists, &rec.HasFile); err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// AddFavorite marca una grabación como favorita. Es idempotente.
func (s *Service) AddFavorite(ctx context.Context, userID, recordingID string) error {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO favorites (user_id, recording_id)
		SELECT $1, id FROM recordings WHERE id = $2 AND deleted_at IS NULL
		ON CONFLICT DO NOTHING`, userID, recordingID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	var exists bool
	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM recordings WHERE id = $1 AND deleted_at IS NULL)`,
		recordingID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return nil
}

// RemoveFavorite quita un favorito. Es idempotente.
func (s *Service) RemoveFavorite(ctx context.Context, userID, recordingID string) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM favorites WHERE user_id = $1 AND recording_id = $2`,
		userID, recordingID)
	return err
}

// Playlists lista las listas del usuario, primero las actualizadas más recientemente.
func (s *Service) Playlists(ctx context.Context, userID string) ([]Playlist, error) {
	return s.playlists(ctx, userID, 0, 0)
}

// PlaylistsPage devuelve una página de listas usando LIMIT/OFFSET.
func (s *Service) PlaylistsPage(ctx context.Context, userID string, limit, offset int) ([]Playlist, error) {
	return s.playlists(ctx, userID, limit, offset)
}

func (s *Service) playlists(ctx context.Context, userID string, limit, offset int) ([]Playlist, error) {
	query := `
		SELECT p.id, p.title, COALESCE(p.description, ''),
			(SELECT count(*) FROM playlist_items pi WHERE pi.playlist_id = p.id),
			p.created_at, p.updated_at,
			(
				SELECT pi.recording_id::text
				FROM playlist_items pi
				JOIN recordings rec ON rec.id = pi.recording_id AND rec.deleted_at IS NULL
				WHERE pi.playlist_id = p.id
				ORDER BY pi.position, pi.added_at
				LIMIT 1
			)
		FROM playlists p
		WHERE p.owner_id = $1
		ORDER BY p.updated_at DESC, p.title, p.id`
	args := []any{userID}
	if limit > 0 {
		query += ` LIMIT $2 OFFSET $3`
		args = append(args, limit, offset)
	}
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Playlist{}
	for rows.Next() {
		var p Playlist
		var cover *string
		if err := rows.Scan(&p.ID, &p.Title, &p.Description, &p.ItemCount,
			&p.CreatedAt, &p.UpdatedAt, &cover); err != nil {
			return nil, err
		}
		if cover != nil {
			p.CoverRecordingID = *cover
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreatePlaylist crea una lista vacía.
func (s *Service) CreatePlaylist(ctx context.Context, userID, title, description string) (Playlist, error) {
	var p Playlist
	err := s.pool.QueryRow(ctx, `
		INSERT INTO playlists (owner_id, title, description)
		VALUES ($1, $2, NULLIF($3, ''))
		RETURNING id, title, COALESCE(description, ''), 0, created_at, updated_at`,
		userID, title, description).
		Scan(&p.ID, &p.Title, &p.Description, &p.ItemCount, &p.CreatedAt, &p.UpdatedAt)
	return p, err
}

// Playlist devuelve una lista con sus pistas. Solo el propietario puede verla.
func (s *Service) Playlist(ctx context.Context, userID, playlistID string) (PlaylistDetail, error) {
	var d PlaylistDetail
	err := s.pool.QueryRow(ctx, `
		SELECT p.id, p.title, COALESCE(p.description, ''),
			(SELECT count(*) FROM playlist_items pi WHERE pi.playlist_id = p.id),
			p.created_at, p.updated_at
		FROM playlists p
		WHERE p.id = $1 AND p.owner_id = $2`, playlistID, userID).
		Scan(&d.ID, &d.Title, &d.Description, &d.ItemCount, &d.CreatedAt, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return PlaylistDetail{}, ErrNotFound
	}
	if err != nil {
		return PlaylistDetail{}, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT pi.id, pi.recording_id, pi.position, rec.title, rec.duration_ms,
			COALESCE(array_agg(DISTINCT ar.name) FILTER (WHERE ar.name IS NOT NULL), '{}'),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				WHERE rt.recording_id = rec.id
			)
		FROM playlist_items pi
		JOIN recordings rec ON rec.id = pi.recording_id AND rec.deleted_at IS NULL
		LEFT JOIN recording_artists ra ON ra.recording_id = rec.id AND ra.role = 'primary'
		LEFT JOIN artists ar ON ar.id = ra.artist_id
		WHERE pi.playlist_id = $1
		GROUP BY pi.id, rec.id
		ORDER BY pi.position, pi.added_at`, playlistID)
	if err != nil {
		return PlaylistDetail{}, err
	}
	defer rows.Close()

	d.Items = []PlaylistItem{}
	for rows.Next() {
		var it PlaylistItem
		if err := rows.Scan(&it.ID, &it.RecordingID, &it.Position, &it.Title,
			&it.DurationMS, &it.Artists, &it.HasFile); err != nil {
			return PlaylistDetail{}, err
		}
		d.Items = append(d.Items, it)
	}
	if err := rows.Err(); err != nil {
		return PlaylistDetail{}, err
	}
	return d, nil
}

// UpdatePlaylist cambia título y/o descripción. Los punteros nulos no se tocan.
func (s *Service) UpdatePlaylist(ctx context.Context, userID, playlistID string, title, description *string) (Playlist, error) {
	var p Playlist
	err := s.pool.QueryRow(ctx, `
		UPDATE playlists
		SET title = COALESCE($3, title),
			description = COALESCE($4, description)
		WHERE id = $1 AND owner_id = $2
		RETURNING id, title, COALESCE(description, ''),
			(SELECT count(*) FROM playlist_items pi WHERE pi.playlist_id = playlists.id),
			created_at, updated_at`, playlistID, userID, title, description).
		Scan(&p.ID, &p.Title, &p.Description, &p.ItemCount, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Playlist{}, ErrNotFound
	}
	return p, err
}

// DeletePlaylist borra una lista y sus pistas.
func (s *Service) DeletePlaylist(ctx context.Context, userID, playlistID string) error {
	tag, err := s.pool.Exec(ctx,
		`DELETE FROM playlists WHERE id = $1 AND owner_id = $2`, playlistID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// AddPlaylistItem añade una grabación al final de la lista.
func (s *Service) AddPlaylistItem(ctx context.Context, userID, playlistID, recordingID string) (PlaylistItem, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return PlaylistItem{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists int
	if err := tx.QueryRow(ctx,
		`SELECT 1 FROM playlists WHERE id = $1 AND owner_id = $2 FOR UPDATE`,
		playlistID, userID).Scan(&exists); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PlaylistItem{}, ErrNotFound
		}
		return PlaylistItem{}, err
	}

	var recordingExists bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM recordings WHERE id = $1 AND deleted_at IS NULL)`,
		recordingID).Scan(&recordingExists); err != nil {
		return PlaylistItem{}, err
	}
	if !recordingExists {
		return PlaylistItem{}, ErrNotFound
	}

	var itemID string
	var position int
	err = tx.QueryRow(ctx, `
		INSERT INTO playlist_items (playlist_id, recording_id, position)
		SELECT $1, $2, COALESCE(MAX(position), 0) + 1
		FROM playlist_items WHERE playlist_id = $1
		RETURNING id, position`, playlistID, recordingID).Scan(&itemID, &position)
	if err != nil {
		return PlaylistItem{}, err
	}

	if _, err := tx.Exec(ctx,
		`UPDATE playlists SET updated_at = now() WHERE id = $1`, playlistID); err != nil {
		return PlaylistItem{}, err
	}

	item, err := playlistItem(ctx, tx, itemID)
	if err != nil {
		return PlaylistItem{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return PlaylistItem{}, err
	}
	return item, nil
}

// RemovePlaylistItem quita una pista de una lista del usuario.
func (s *Service) RemovePlaylistItem(ctx context.Context, userID, playlistID, itemID string) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM playlist_items pi
		WHERE pi.id = $1 AND pi.playlist_id = $2
		  AND EXISTS (
			SELECT 1 FROM playlists p
			WHERE p.id = pi.playlist_id AND p.owner_id = $3
		  )`, itemID, playlistID, userID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, err = s.pool.Exec(ctx,
		`UPDATE playlists SET updated_at = now() WHERE id = $1 AND owner_id = $2`,
		playlistID, userID)
	return err
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func playlistItem(ctx context.Context, q querier, itemID string) (PlaylistItem, error) {
	rows, err := q.Query(ctx, `
		SELECT pi.id, pi.recording_id, pi.position, rec.title, rec.duration_ms,
			COALESCE(array_agg(DISTINCT ar.name) FILTER (WHERE ar.name IS NOT NULL), '{}'),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				WHERE rt.recording_id = rec.id
			)
		FROM playlist_items pi
		JOIN recordings rec ON rec.id = pi.recording_id AND rec.deleted_at IS NULL
		LEFT JOIN recording_artists ra ON ra.recording_id = rec.id AND ra.role = 'primary'
		LEFT JOIN artists ar ON ar.id = ra.artist_id
		WHERE pi.id = $1
		GROUP BY pi.id, rec.id`, itemID)
	if err != nil {
		return PlaylistItem{}, err
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return PlaylistItem{}, err
		}
		return PlaylistItem{}, ErrNotFound
	}
	var it PlaylistItem
	if err := rows.Scan(&it.ID, &it.RecordingID, &it.Position, &it.Title,
		&it.DurationMS, &it.Artists, &it.HasFile); err != nil {
		return PlaylistItem{}, err
	}
	return it, rows.Err()
}
