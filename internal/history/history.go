package history

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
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
//
// Se hace en una sola sentencia SQL por lote: play_history_events conserva la
// idempotencia global aunque play_history esté particionada por mes.
type preparedEvent struct {
	clientEventID string
	recordingID   string
	playedAt      time.Time
	msPlayed      int32
	completed     bool
}

// prepareEvents valida las fechas y deduplica client_event_id dentro del lote,
// conservando el primer played_at/recording_id y acumulando ms_played y
// completed igual que haría el bucle anterior al chocar con el ON CONFLICT.
func prepareEvents(events []PlayEvent, now time.Time) ([]preparedEvent, error) {
	idx := make(map[string]int, len(events))
	out := make([]preparedEvent, 0, len(events))
	for _, ev := range events {
		if ev.PlayedAt.After(now.Add(maxFutureSkew)) {
			return nil, ErrInvalid
		}
		if i, ok := idx[ev.ClientEventID]; ok {
			if ev.MsPlayed > int(out[i].msPlayed) {
				out[i].msPlayed = int32(ev.MsPlayed)
			}
			out[i].completed = out[i].completed || ev.Completed
			continue
		}
		idx[ev.ClientEventID] = len(out)
		out = append(out, preparedEvent{
			clientEventID: ev.ClientEventID,
			recordingID:   ev.RecordingID,
			playedAt:      ev.PlayedAt.UTC(),
			msPlayed:      int32(ev.MsPlayed),
			completed:     ev.Completed,
		})
	}
	return out, nil
}

func (s *Service) Record(ctx context.Context, userID string, events []PlayEvent) (int, error) {
	if len(events) > MaxBatch {
		return 0, ErrInvalid
	}
	if len(events) == 0 {
		return 0, nil
	}
	dedup, err := prepareEvents(events, time.Now().UTC())
	if err != nil {
		return 0, err
	}

	clientIDs := make([]string, len(dedup))
	recordingIDs := make([]string, len(dedup))
	playedAt := make([]time.Time, len(dedup))
	msPlayed := make([]int32, len(dedup))
	completed := make([]bool, len(dedup))
	for i, ev := range dedup {
		clientIDs[i] = ev.clientEventID
		recordingIDs[i] = ev.recordingID
		playedAt[i] = ev.playedAt
		msPlayed[i] = ev.msPlayed
		completed[i] = ev.completed
	}

	var accepted int
	err = s.pool.QueryRow(ctx, `
		WITH input AS (
			SELECT * FROM unnest(
				$2::text[], $3::text[], $4::timestamptz[], $5::int[], $6::boolean[]
			) AS t(client_event_id, recording_id, played_at, ms_played, completed)
		),
		valid AS (
			SELECT i.client_event_id::uuid AS client_event_id,
				i.recording_id::uuid AS recording_id,
				i.played_at, i.ms_played, i.completed
			FROM input i
			JOIN recordings rec ON rec.id = i.recording_id::uuid AND rec.deleted_at IS NULL
		),
		claim AS (
			INSERT INTO play_history_events (user_id, client_event_id, played_at)
			SELECT $1::uuid, v.client_event_id, v.played_at
			FROM valid v
			ON CONFLICT (user_id, client_event_id) DO UPDATE
			SET played_at = play_history_events.played_at
			RETURNING client_event_id, played_at, (xmax = 0) AS is_new
		),
		inserted AS (
			INSERT INTO play_history
				(user_id, recording_id, played_at, ms_played, completed, client_event_id)
			SELECT $1::uuid, v.recording_id, c.played_at, v.ms_played, v.completed, v.client_event_id
			FROM claim c
			JOIN valid v ON v.client_event_id = c.client_event_id
			WHERE c.is_new
			RETURNING 1
		),
		updated AS (
			UPDATE play_history ph
			SET ms_played = GREATEST(ph.ms_played, v.ms_played),
				completed = ph.completed OR v.completed
			FROM claim c
			JOIN valid v ON v.client_event_id = c.client_event_id
			WHERE NOT c.is_new
			  AND ph.user_id = $1::uuid
			  AND ph.client_event_id = c.client_event_id
			  AND ph.played_at = c.played_at
			RETURNING 1
		)
		SELECT (SELECT count(*) FROM inserted)::int`,
		userID, clientIDs, recordingIDs, playedAt, msPlayed, completed).Scan(&accepted)
	if err != nil {
		return 0, err
	}
	return accepted, nil
}

// Recent devuelve las últimas grabaciones distintas escuchadas por el usuario.
// Usa el rollup user_recording_history mantenido por trigger.
func (s *Service) Recent(ctx context.Context, userID string, limit int) ([]Recent, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT rec.id, rec.title, rec.duration_ms,
			COALESCE(array_agg(DISTINCT ar.name) FILTER (WHERE ar.name IS NOT NULL), '{}'),
			EXISTS (
				SELECT 1 FROM release_tracks rt
				JOIN release_track_files rtf ON rtf.release_track_id = rt.id
				WHERE rt.recording_id = rec.id
			),
			urh.last_played_at
		FROM user_recording_history urh
		JOIN recordings rec ON rec.id = urh.recording_id AND rec.deleted_at IS NULL
		LEFT JOIN recording_artists ra ON ra.recording_id = rec.id AND ra.role = 'primary'
		LEFT JOIN artists ar ON ar.id = ra.artist_id
		WHERE urh.user_id = $1
		GROUP BY rec.id, urh.last_played_at
		ORDER BY urh.last_played_at DESC
		LIMIT $2`, userID, limit)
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
