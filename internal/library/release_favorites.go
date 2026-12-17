package library

import "context"

// AddReleaseFavorite guarda una edición en la biblioteca del usuario. Es idempotente.
func (s *Service) AddReleaseFavorite(ctx context.Context, userID, releaseID string) error {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO release_favorites (user_id, release_id)
		SELECT $1, id FROM releases WHERE id = $2 AND deleted_at IS NULL
		ON CONFLICT DO NOTHING`, userID, releaseID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	var exists bool
	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM releases WHERE id = $1 AND deleted_at IS NULL)`,
		releaseID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return nil
}

// RemoveReleaseFavorite quita una edición de la biblioteca. Es idempotente.
func (s *Service) RemoveReleaseFavorite(ctx context.Context, userID, releaseID string) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM release_favorites WHERE user_id = $1 AND release_id = $2`,
		userID, releaseID)
	return err
}

// IsReleaseFavorite indica si la edición está guardada en la biblioteca del usuario.
func (s *Service) IsReleaseFavorite(ctx context.Context, userID, releaseID string) (bool, error) {
	var favorited bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM release_favorites WHERE user_id = $1 AND release_id = $2)`,
		userID, releaseID).Scan(&favorited)
	return favorited, err
}

// ReleaseFavorites devuelve los IDs de las ediciones guardadas, de la más
// reciente a la más antigua.
func (s *Service) ReleaseFavorites(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT rf.release_id::text
		FROM release_favorites rf
		JOIN releases r ON r.id = rf.release_id AND r.deleted_at IS NULL
		WHERE rf.user_id = $1
		ORDER BY rf.created_at DESC, r.title_norm`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
