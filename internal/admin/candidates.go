package admin

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// CandidateOptions filtra los candidatos de grabaciones parecidas.
type CandidateOptions struct {
	After  int64
	Limit  int
	Status string // pending (default), accepted, rejected, all
}

// Candidate es una posible grabación duplicada pendiente de decisión humana.
type Candidate struct {
	ID                   int64      `json:"id"`
	ReleaseTrackID       string     `json:"release_track_id"`
	ReleaseID            string     `json:"release_id"`
	ReleaseTitle         string     `json:"release_title"`
	DiscNo               *int       `json:"disc_no,omitempty"`
	TrackNo              *int       `json:"track_no,omitempty"`
	BaseRecordingID      string     `json:"base_recording_id"`
	BaseTitle            string     `json:"base_title"`
	BaseDurationMS       *int       `json:"base_duration_ms,omitempty"`
	CandidateRecordingID string     `json:"candidate_recording_id"`
	CandidateTitle       string     `json:"candidate_title"`
	CandidateDurationMS  *int       `json:"candidate_duration_ms,omitempty"`
	Artists              []string   `json:"artists,omitempty"`
	Score                float32    `json:"score"`
	DurationDeltaMS      *int       `json:"duration_delta_ms,omitempty"`
	Status               string     `json:"status"`
	CreatedAt            time.Time  `json:"created_at"`
	ResolvedAt           *time.Time `json:"resolved_at,omitempty"`
}

// CandidatePage es una página de candidatos.
type CandidatePage struct {
	Candidates []Candidate `json:"candidates"`
	NextAfter  int64       `json:"next_after,omitempty"`
}

// Candidates lista candidatos por id ascendente.
func (s *Service) Candidates(ctx context.Context, opts CandidateOptions) (CandidatePage, error) {
	limit := clampLimit(opts.Limit)
	status := cleanField(opts.Status)
	switch status {
	case "", "pending", "accepted", "rejected", "all":
	default:
		return CandidatePage{}, ErrInvalidInput
	}
	if status == "" {
		status = "pending"
	}

	filter := "TRUE"
	args := []any{}
	limitPlaceholder := "$1"
	if status != "all" {
		filter = "rc.status = $1"
		args = append(args, status)
		limitPlaceholder = "$2"
	}
	if opts.After > 0 {
		filter += " AND rc.id > " + limitPlaceholder
		args = append(args, opts.After)
		limitPlaceholder = "$" + strconv.Itoa(len(args)+1)
	}
	args = append(args, limit)

	sql := `
		SELECT rc.id, rc.release_track_id::text, rt.recording_id::text,
			rc.candidate_recording_id::text, r.id::text, r.title,
			rt.disc_no, rt.track_no,
			base.title, cand.title, base.duration_ms, cand.duration_ms,
			COALESCE(array_agg(DISTINCT a.name) FILTER (WHERE a.name IS NOT NULL), '{}'::text[]),
			rc.score, rc.duration_delta_ms, rc.status, rc.created_at, rc.resolved_at
		FROM recording_candidates rc
		JOIN release_tracks rt ON rt.id = rc.release_track_id
		JOIN recordings base ON base.id = rt.recording_id
		JOIN recordings cand ON cand.id = rc.candidate_recording_id
		JOIN releases r ON r.id = rt.release_id
		LEFT JOIN recording_artists ra ON ra.recording_id = base.id AND ra.role = 'primary'
		LEFT JOIN artists a ON a.id = ra.artist_id
		WHERE ` + filter + `
		GROUP BY rc.id, rc.release_track_id, rt.recording_id, rc.candidate_recording_id,
			r.id, r.title, rt.disc_no, rt.track_no,
			base.title, cand.title, base.duration_ms, cand.duration_ms,
			rc.score, rc.duration_delta_ms, rc.status, rc.created_at, rc.resolved_at
		ORDER BY rc.id
		LIMIT ` + limitPlaceholder
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return CandidatePage{}, err
	}
	defer rows.Close()

	page := CandidatePage{Candidates: []Candidate{}}
	for rows.Next() {
		var c Candidate
		if err := rows.Scan(&c.ID, &c.ReleaseTrackID, &c.BaseRecordingID,
			&c.CandidateRecordingID, &c.ReleaseID, &c.ReleaseTitle,
			&c.DiscNo, &c.TrackNo,
			&c.BaseTitle, &c.CandidateTitle, &c.BaseDurationMS, &c.CandidateDurationMS,
			&c.Artists, &c.Score, &c.DurationDeltaMS, &c.Status, &c.CreatedAt, &c.ResolvedAt); err != nil {
			return CandidatePage{}, err
		}
		page.Candidates = append(page.Candidates, c)
	}
	if err := rows.Err(); err != nil {
		return CandidatePage{}, err
	}
	if len(page.Candidates) == limit {
		page.NextAfter = page.Candidates[len(page.Candidates)-1].ID
	}
	return page, nil
}

// ResolveCandidate acepta (fusiona las grabaciones) o rechaza un candidato.
func (s *Service) ResolveCandidate(ctx context.Context, id int64, userID string, accept bool) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		baseID, candidateID, status string
	)
	err = tx.QueryRow(ctx, `
		SELECT rt.recording_id::text, rc.candidate_recording_id::text, rc.status
		FROM recording_candidates rc
		JOIN release_tracks rt ON rt.id = rc.release_track_id
		WHERE rc.id = $1
		FOR UPDATE OF rc`, id).Scan(&baseID, &candidateID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "pending" {
		return ErrConflict
	}

	if !accept {
		if _, err := tx.Exec(ctx, `
			UPDATE recording_candidates
			SET status = 'rejected', resolved_at = now(), resolved_by = NULLIF($2, '')::uuid
			WHERE id = $1`, id, userID); err != nil {
			return err
		}
		if err := audit(ctx, tx, userID, "candidate.reject", "recording_candidate", displayID(id), map[string]any{
			"base_recording_id":      baseID,
			"candidate_recording_id": candidateID,
		}); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}

	if baseID != candidateID {
		if err := mergeRecordings(ctx, tx, baseID, candidateID); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE recording_candidates
		SET status = 'accepted', resolved_at = now(), resolved_by = NULLIF($2, '')::uuid
		WHERE id = $1`, id, userID); err != nil {
		return err
	}
	// El candidato ya no existe: cualquier otra propuesta que lo use, o que haya
	// quedado apuntando a su propia grabación tras mover las pistas, se rechaza.
	if _, err := tx.Exec(ctx, `
		UPDATE recording_candidates rc
		SET status = 'rejected', resolved_at = now(), resolved_by = NULLIF($2, '')::uuid
		WHERE rc.status = 'pending' AND rc.id <> $3
		  AND (
		      rc.candidate_recording_id = $1::uuid
		      OR EXISTS (
		          SELECT 1 FROM release_tracks rt
		          WHERE rt.id = rc.release_track_id
		            AND rt.recording_id = rc.candidate_recording_id
		      )
		  )`,
		candidateID, userID, id); err != nil {
		return err
	}
	if err := audit(ctx, tx, userID, "candidate.accept", "recording_candidate", displayID(id), map[string]any{
		"base_recording_id":      baseID,
		"candidate_recording_id": candidateID,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// mergeRecordings mueve todo lo que apunta a candidate hacia base y deja la
// grabación candidata soft-deleted. Se ejecuta en la transacción del llamador.
func mergeRecordings(ctx context.Context, tx pgx.Tx, baseID, candidateID string) error {
	stmts := []struct {
		sql  string
		args []any
	}{
		{`UPDATE release_tracks SET recording_id = $2::uuid WHERE recording_id = $1::uuid`,
			[]any{candidateID, baseID}},
		{`UPDATE playlist_items SET recording_id = $2::uuid WHERE recording_id = $1::uuid`,
			[]any{candidateID, baseID}},
		{`UPDATE play_history SET recording_id = $2::uuid WHERE recording_id = $1::uuid`,
			[]any{candidateID, baseID}},
		{`INSERT INTO favorites (user_id, recording_id, created_at)
		  SELECT user_id, $2::uuid, created_at FROM favorites WHERE recording_id = $1::uuid
		  ON CONFLICT DO NOTHING`, []any{candidateID, baseID}},
		{`DELETE FROM favorites WHERE recording_id = $1::uuid`, []any{candidateID}},
		{`INSERT INTO playback_positions (user_id, recording_id, position_ms, updated_at)
		  SELECT user_id, $2::uuid, position_ms, updated_at
		  FROM playback_positions WHERE recording_id = $1::uuid
		  ON CONFLICT (user_id, recording_id) DO UPDATE
		  SET position_ms = GREATEST(playback_positions.position_ms, EXCLUDED.position_ms),
		      updated_at = GREATEST(playback_positions.updated_at, EXCLUDED.updated_at)`,
			[]any{candidateID, baseID}},
		{`DELETE FROM playback_positions WHERE recording_id = $1::uuid`, []any{candidateID}},
		{`INSERT INTO recording_artists (recording_id, artist_id, position, role)
		  SELECT $2::uuid, artist_id, position, role
		  FROM recording_artists WHERE recording_id = $1::uuid
		  ON CONFLICT DO NOTHING`, []any{candidateID, baseID}},
		{`INSERT INTO recording_genres (recording_id, genre_id)
		  SELECT $2::uuid, genre_id FROM recording_genres WHERE recording_id = $1::uuid
		  ON CONFLICT DO NOTHING`, []any{candidateID, baseID}},
		{`INSERT INTO recording_overrides (recording_id, field, value, updated_by, updated_at)
		  SELECT $2::uuid, field, value, updated_by, updated_at
		  FROM recording_overrides WHERE recording_id = $1::uuid
		  ON CONFLICT (recording_id, field) DO NOTHING`, []any{candidateID, baseID}},
		{`UPDATE recordings SET deleted_at = now() WHERE id = $1::uuid AND deleted_at IS NULL`,
			[]any{candidateID}},
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(ctx, stmt.sql, stmt.args...); err != nil {
			return err
		}
	}
	return nil
}
