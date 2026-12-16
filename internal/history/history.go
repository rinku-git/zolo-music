// Package history guarda las escuchas de cada usuario y expone su historial reciente.
// Las escuchas son la base de populares y similares: los agregados se calculan sobre
// esta tabla, nunca se devuelve el historial de un usuario a otro.
package history

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// MaxBatch limita cuántas escuchas acepta una sola petición.
const MaxBatch = 200

// maxFutureSkew tolera relojes de dispositivo ligeramente adelantados.
const maxFutureSkew = 5 * time.Minute

// ErrInvalid indica una escucha con datos imposibles.
var ErrInvalid = errors.New("escucha inválida")

// PlayEvent es una escucha tal como la envía el cliente.
type PlayEvent struct {
	ClientEventID string
	RecordingID   string
	PlayedAt      time.Time
	MsPlayed      int
	Completed     bool
}

// Recent es una grabación del historial del usuario, de la más reciente a la más antigua.
type Recent struct {
	ID         string    `json:"id"`
	Title      string    `json:"title"`
	Artists    []string  `json:"artists,omitempty"`
	DurationMS *int      `json:"duration_ms,omitempty"`
	HasFile    bool      `json:"has_file"`
	ArtURL     string    `json:"art_url,omitempty"`
	PlayedAt   time.Time `json:"played_at"`
}

// Service lee y escribe el historial de escuchas.
type Service struct {
	pool *pgxpool.Pool
}

// New construye el servicio.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Record guarda un lote de escuchas y devuelve cuántas se insertaron. Las que ya
// existían (mismo client_event_id) se actualizan con la posición final, así que un
// reenvío no duplica la escucha. Las grabaciones inexistentes se ignoran.
func (s *Service) Record(ctx context.Context, userID string, events []PlayEvent) (int, error) {
	if len(events) > MaxBatch {
		return 0, ErrInvalid
	}
	now := time.Now().UTC()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	inserted := 0
	for _, ev := range events {
		if ev.PlayedAt.After(now.Add(maxFutureSkew)) {
			return 0, ErrInvalid
		}
		// El mismo `client_event_id` puede reenviarse: al cruzar el umbral se crea la
		// escucha y al terminar la pista se completa con la posición final.
		var isNew bool
		err := tx.QueryRow(ctx, `
			INSERT INTO play_history (user_id, recording_id, played_at, ms_played, completed, client_event_id)
			SELECT $1, rec.id, $3, $4, $5, $6
			FROM recordings rec
			WHERE rec.id = $2 AND rec.deleted_at IS NULL
			ON CONFLICT (user_id, client_event_id) WHERE client_event_id IS NOT NULL
			DO UPDATE SET
				ms_played = GREATEST(play_history.ms_played, EXCLUDED.ms_played),
				completed = play_history.completed OR EXCLUDED.completed
			RETURNING (xmax = 0)`,
			userID, ev.RecordingID, ev.PlayedAt, ev.MsPlayed, ev.Completed, ev.ClientEventID).Scan(&isNew)
		if errors.Is(err, pgx.ErrNoRows) {
			// La grabación no existe: se ignora sin tumbar el lote.
			continue
		}
		if err != nil {
			return 0, err
		}
		if isNew {
			inserted++
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return inserted, nil
}

// Recent devuelve las últimas grabaciones distintas escuchadas por el usuario.
func (s *Service) Recent(ctx context.Context, userID string, limit int) ([]Recent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT rec.id, rec.title, rec.duration_ms,
			COALESCE(array_agg(DISTINCT ar.name) FILTER (WHERE ar.name IS NOT NULL), '{}'),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				WHERE rt.recording_id = rec.id
			),
			h.last_played
		FROM (
			SELECT recording_id, max(played_at) AS last_played
			FROM play_history
			WHERE user_id = $1
			GROUP BY recording_id
			ORDER BY last_played DESC
			LIMIT $2
		) h
		JOIN recordings rec ON rec.id = h.recording_id AND rec.deleted_at IS NULL
		LEFT JOIN recording_artists ra ON ra.recording_id = rec.id AND ra.role = 'primary'
		LEFT JOIN artists ar ON ar.id = ra.artist_id
		GROUP BY rec.id, h.last_played
		ORDER BY h.last_played DESC`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []Recent{}
	for rows.Next() {
		var r Recent
		if err := rows.Scan(&r.ID, &r.Title, &r.DurationMS, &r.Artists, &r.HasFile, &r.PlayedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ValidClientEventID comprueba que el identificador de evento sea un UUID.
func ValidClientEventID(id string) bool {
	_, err := uuid.Parse(id)
	return err == nil
}
