package admin

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ReviewOptions filtra la cola de revisión.
type ReviewOptions struct {
	After  int64
	Limit  int
	Status string // open (default), resolved o all
}

// ReviewFile es el archivo físico asociado al problema.
type ReviewFile struct {
	SHA256     string  `json:"sha256"`
	StorageKey string  `json:"storage_key"`
	ArtKey     *string `json:"art_key,omitempty"`
	SizeBytes  int64   `json:"size_bytes"`
	DurationMS *int    `json:"duration_ms,omitempty"`
}

// ReviewTrack describe la posición de edición y la grabación afectadas.
type ReviewTrack struct {
	ReleaseID      string   `json:"release_id"`
	ReleaseTitle   string   `json:"release_title"`
	ReleaseTrackID string   `json:"release_track_id"`
	RecordingID    string   `json:"recording_id"`
	RecordingTitle string   `json:"recording_title"`
	DiscNo         *int     `json:"disc_no,omitempty"`
	TrackNo        *int     `json:"track_no,omitempty"`
	Artists        []string `json:"artists,omitempty"`
}

// ReviewItem es una fila de la cola con contexto suficiente para el panel.
type ReviewItem struct {
	ID         int64           `json:"id"`
	File       ReviewFile      `json:"file"`
	Field      string          `json:"field"`
	Reason     string          `json:"reason"`
	Source     string          `json:"source"`
	Details    json.RawMessage `json:"details,omitempty"`
	RawTags    json.RawMessage `json:"raw_tags,omitempty"`
	Track      *ReviewTrack    `json:"track,omitempty"`
	CreatedAt  time.Time       `json:"created_at"`
	ResolvedAt *time.Time      `json:"resolved_at,omitempty"`
}

// ReviewPage es una página de la cola.
type ReviewPage struct {
	Items     []ReviewItem `json:"items"`
	NextAfter int64        `json:"next_after,omitempty"`
	OpenTotal int64        `json:"open_total"`
}

// ReviewQueue lista la cola de revisión por id ascendente.
func (s *Service) ReviewQueue(ctx context.Context, opts ReviewOptions) (ReviewPage, error) {
	limit := clampLimit(opts.Limit)
	status := cleanField(opts.Status)
	switch status {
	case "", "open", "resolved", "all":
	default:
		return ReviewPage{}, ErrInvalidInput
	}
	if status == "" {
		status = "open"
	}

	var filter string
	switch status {
	case "open":
		filter = "rq.resolved_at IS NULL"
	case "resolved":
		filter = "rq.resolved_at IS NOT NULL"
	default:
		filter = "TRUE"
	}
	args := []any{}
	limitPlaceholder := "$1"
	if opts.After > 0 {
		filter += " AND rq.id > $1"
		args = append(args, opts.After)
		limitPlaceholder = "$2"
	}
	args = append(args, limit)

	sql := `
		SELECT rq.id, rq.field, rq.reason, rq.source, rq.details,
			rq.created_at, rq.resolved_at,
			tf.id::text, tf.sha256, tf.storage_key, tf.art_key, tf.size_bytes, tf.duration_ms,
			rt.data,
			x.release_id, x.release_title, x.release_track_id, x.recording_id,
			x.recording_title, x.disc_no, x.track_no, COALESCE(x.artists, '{}'::text[])
		FROM review_queue rq
		JOIN track_files tf ON tf.id = rq.track_file_id
		LEFT JOIN raw_tags rt ON rt.track_file_id = tf.id
		LEFT JOIN LATERAL (
			SELECT r.id AS release_id, r.title AS release_title,
				rt2.id AS release_track_id, rec.id AS recording_id,
				rec.title AS recording_title, rt2.disc_no, rt2.track_no,
				COALESCE(array_agg(DISTINCT a.name) FILTER (WHERE a.name IS NOT NULL), '{}'::text[]) AS artists
			FROM release_track_files rtf
			JOIN release_tracks rt2 ON rt2.id = rtf.release_track_id
			JOIN releases r ON r.id = rt2.release_id
			JOIN recordings rec ON rec.id = rt2.recording_id
			LEFT JOIN recording_artists ra ON ra.recording_id = rec.id AND ra.role = 'primary'
			LEFT JOIN artists a ON a.id = ra.artist_id
			WHERE rtf.track_file_id = tf.id AND r.deleted_at IS NULL
			GROUP BY r.id, r.title, rt2.id, rec.id, rec.title, rt2.disc_no, rt2.track_no
			ORDER BY bool_or(rtf.is_primary) DESC, rt2.disc_no NULLS FIRST, rt2.track_no NULLS FIRST
			LIMIT 1
		) x ON TRUE
		WHERE ` + filter + `
		ORDER BY rq.id
		LIMIT ` + limitPlaceholder
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return ReviewPage{}, err
	}
	defer rows.Close()

	page := ReviewPage{Items: []ReviewItem{}}
	for rows.Next() {
		var (
			item                                    ReviewItem
			trackFileID                             string
			details, rawTags                        []byte
			releaseID, releaseTitle, releaseTrackID *string
			recordingID, recordingTitle             *string
			discNo, trackNo                         *int
			artists                                 []string
		)
		if err := rows.Scan(&item.ID, &item.Field, &item.Reason, &item.Source, &details,
			&item.CreatedAt, &item.ResolvedAt,
			&trackFileID, &item.File.SHA256, &item.File.StorageKey, &item.File.ArtKey,
			&item.File.SizeBytes, &item.File.DurationMS,
			&rawTags,
			&releaseID, &releaseTitle, &releaseTrackID, &recordingID,
			&recordingTitle, &discNo, &trackNo, &artists); err != nil {
			return ReviewPage{}, err
		}
		if details != nil {
			item.Details = json.RawMessage(details)
		}
		if rawTags != nil {
			item.RawTags = json.RawMessage(rawTags)
		}
		if releaseID != nil {
			item.Track = &ReviewTrack{
				ReleaseID:      *releaseID,
				ReleaseTitle:   deref(releaseTitle),
				ReleaseTrackID: deref(releaseTrackID),
				RecordingID:    deref(recordingID),
				RecordingTitle: deref(recordingTitle),
				DiscNo:         discNo,
				TrackNo:        trackNo,
				Artists:        artists,
			}
		}
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return ReviewPage{}, err
	}
	if len(page.Items) == limit {
		page.NextAfter = page.Items[len(page.Items)-1].ID
	}
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM review_queue WHERE resolved_at IS NULL`).
		Scan(&page.OpenTotal); err != nil {
		return ReviewPage{}, err
	}
	return page, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// ResolveReview marca un elemento como resuelto. No modifica metadatos: para
// corregir un campo se usa el endpoint de overrides.
func (s *Service) ResolveReview(ctx context.Context, id int64, userID string) error {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var trackFileID, field string
	err = tx.QueryRow(ctx, `
		UPDATE review_queue SET resolved_at = now()
		WHERE id = $1 AND resolved_at IS NULL
		RETURNING track_file_id::text, field`, id).Scan(&trackFileID, &field)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM review_queue WHERE id = $1)`, id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}
		return ErrConflict
	}
	if err != nil {
		return err
	}
	if err := audit(ctx, tx, userID, "review.resolve", "review_queue", displayID(id), map[string]any{
		"track_file_id": trackFileID,
		"field":         field,
	}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
