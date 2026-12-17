package library

import "context"

// FollowArtist hace que el usuario siga a un artista. Es idempotente.
func (s *Service) FollowArtist(ctx context.Context, userID, artistID string) error {
	tag, err := s.pool.Exec(ctx, `
		INSERT INTO artist_follows (user_id, artist_id)
		SELECT $1, id FROM artists WHERE id = $2
		ON CONFLICT DO NOTHING`, userID, artistID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	var exists bool
	if err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM artists WHERE id = $1)`, artistID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return nil
}

// UnfollowArtist deja de seguir a un artista. Es idempotente.
func (s *Service) UnfollowArtist(ctx context.Context, userID, artistID string) error {
	_, err := s.pool.Exec(ctx,
		`DELETE FROM artist_follows WHERE user_id = $1 AND artist_id = $2`,
		userID, artistID)
	return err
}

// IsFollowing indica si el usuario sigue al artista.
func (s *Service) IsFollowing(ctx context.Context, userID, artistID string) (bool, error) {
	var following bool
	err := s.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM artist_follows WHERE user_id = $1 AND artist_id = $2)`,
		userID, artistID).Scan(&following)
	return following, err
}

// FollowedArtistIDs devuelve los artistas seguidos, del más reciente al más antiguo.
func (s *Service) FollowedArtistIDs(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT af.artist_id::text
		FROM artist_follows af
		JOIN artists a ON a.id = af.artist_id
		WHERE af.user_id = $1
		ORDER BY af.created_at DESC, a.name_norm`, userID)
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
