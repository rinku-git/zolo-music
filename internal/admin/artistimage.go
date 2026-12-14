package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ArtistImage describe las variantes activas de la imagen de un artista.
type ArtistImage struct {
	SHA256   string            `json:"sha256"`
	Variants map[string]string `json:"variants"`
}

// SetArtistImage guarda la imagen nueva y devuelve las variantes anteriores
// para que el llamador pueda borrar los objetos viejos de B2.
func (s *Service) SetArtistImage(ctx context.Context, artistID, userID, sha string, variants map[string]string) (ArtistImage, error) {
	if _, err := uuid.Parse(artistID); err != nil {
		return ArtistImage{}, fmt.Errorf("%w: artist_id inválido", ErrInvalidInput)
	}
	if sha == "" || variants["thumb"] == "" || variants["full"] == "" {
		return ArtistImage{}, fmt.Errorf("%w: faltan variantes de imagen", ErrInvalidInput)
	}
	raw, err := json.Marshal(variants)
	if err != nil {
		return ArtistImage{}, err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ArtistImage{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prev ArtistImage
	var prevRaw []byte
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(image_sha256, ''), image_variants
		FROM artists WHERE id = $1::uuid
		FOR UPDATE`, artistID).Scan(&prev.SHA256, &prevRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return ArtistImage{}, ErrNotFound
	}
	if err != nil {
		return ArtistImage{}, err
	}
	if len(prevRaw) > 0 {
		if err := json.Unmarshal(prevRaw, &prev.Variants); err != nil {
			return ArtistImage{}, fmt.Errorf("leer variantes anteriores: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE artists
		SET image_sha256 = $2, image_variants = $3::jsonb, image_updated_at = now()
		WHERE id = $1::uuid`, artistID, sha, string(raw)); err != nil {
		return ArtistImage{}, err
	}
	if err := audit(ctx, tx, userID, "artist.image.set", "artist", artistID,
		map[string]string{"sha256": sha}); err != nil {
		return ArtistImage{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ArtistImage{}, err
	}
	return prev, nil
}

// ClearArtistImage elimina la imagen y devuelve sus variantes para borrarlas
// del almacenamiento.
func (s *Service) ClearArtistImage(ctx context.Context, artistID, userID string) (ArtistImage, error) {
	if _, err := uuid.Parse(artistID); err != nil {
		return ArtistImage{}, fmt.Errorf("%w: artist_id inválido", ErrInvalidInput)
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return ArtistImage{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prev ArtistImage
	var prevRaw []byte
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(image_sha256, ''), image_variants
		FROM artists WHERE id = $1::uuid
		FOR UPDATE`, artistID).Scan(&prev.SHA256, &prevRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return ArtistImage{}, ErrNotFound
	}
	if err != nil {
		return ArtistImage{}, err
	}
	if len(prevRaw) > 0 {
		if err := json.Unmarshal(prevRaw, &prev.Variants); err != nil {
			return ArtistImage{}, fmt.Errorf("leer variantes anteriores: %w", err)
		}
	}
	if prev.SHA256 == "" {
		return ArtistImage{}, fmt.Errorf("%w: el artista no tiene imagen", ErrConflict)
	}

	if _, err := tx.Exec(ctx, `
		UPDATE artists
		SET image_sha256 = NULL, image_variants = '{}'::jsonb, image_updated_at = now()
		WHERE id = $1::uuid`, artistID); err != nil {
		return ArtistImage{}, err
	}
	if err := audit(ctx, tx, userID, "artist.image.clear", "artist", artistID, nil); err != nil {
		return ArtistImage{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ArtistImage{}, err
	}
	return prev, nil
}
