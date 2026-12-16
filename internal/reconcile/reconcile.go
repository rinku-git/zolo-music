// Package reconcile mantiene el catálogo coherente después de la ingesta.
//
// El CLI ya normaliza y valida los tags al registrar un archivo; este paquete
// hace la pasada de mantenimiento que puede repetirse sin efectos secundarios:
//
//   - rellena el vector de búsqueda con título, artistas y ediciones;
//   - ajusta el tipo de edición (single/EP/álbum) con una heurística;
//   - envía a la cola de revisión los tags problemáticos, las posiciones
//     duplicadas y las duraciones que no cuadran;
//   - crea candidatos de grabaciones parecidas para que un humano decida.
//
// Todo es idempotente. Se ejecuta desde `cmd/worker`, desde `admin reconcile`
// y desde el endpoint POST /v1/admin/reconcile.
package reconcile

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Service ejecuta la reconciliación sobre PostgreSQL.
type Service struct {
	pool *pgxpool.Pool
}

// New construye el servicio.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Summary resume lo que cambió en una pasada.
type Summary struct {
	SearchVectors  int64         `json:"search_vectors"`
	ReleaseTypes   int64         `json:"release_types"`
	ReleaseDiscs   int64         `json:"release_discs"`
	ReviewItems    int64         `json:"review_items"`
	Candidates     int64         `json:"candidates"`
	Duration       time.Duration `json:"-"`
	DurationMillis int64         `json:"duration_ms"`
	FinishedAt     time.Time     `json:"finished_at"`
}

// Run ejecuta todas las etapas. Si una falla, devuelve el resumen parcial y el
// error para que el operador sepa hasta dónde llegó.
func (s *Service) Run(ctx context.Context) (Summary, error) {
	start := time.Now()
	var sum Summary

	steps := []struct {
		name string
		dst  *int64
		sql  string
	}{
		{"search_vector", &sum.SearchVectors, searchVectorSQL},
		{"release_type", &sum.ReleaseTypes, releaseTypeSQL},
		{"release_discs", &sum.ReleaseDiscs, releaseDiscCountSQL},
		{"review_problems", &sum.ReviewItems, reviewProblemsSQL},
		{"review_positions", &sum.ReviewItems, reviewPositionsSQL},
		{"review_durations", &sum.ReviewItems, reviewDurationsSQL},
		{"candidates", &sum.Candidates, candidatesSQL},
	}
	for _, step := range steps {
		tag, err := s.pool.Exec(ctx, step.sql)
		if err != nil {
			sum.Duration = time.Since(start)
			sum.DurationMillis = sum.Duration.Milliseconds()
			sum.FinishedAt = time.Now().UTC()
			return sum, &stepError{step: step.name, err: err}
		}
		*step.dst += tag.RowsAffected()
	}

	sum.Duration = time.Since(start)
	sum.DurationMillis = sum.Duration.Milliseconds()
	sum.FinishedAt = time.Now().UTC()
	return sum, nil
}

type stepError struct {
	step string
	err  error
}

func (e *stepError) Error() string { return "reconciliar " + e.step + ": " + e.err.Error() }
func (e *stepError) Unwrap() error { return e.err }

// Touch actualiza la búsqueda de una grabación recién registrada y el tipo de
// su edición sin esperar a la pasada completa. Los avisos de curaduría los
// sigue creando Run.
func (s *Service) Touch(ctx context.Context, recordingID, releaseID string) error {
	if recordingID != "" {
		if _, err := s.pool.Exec(ctx, `
UPDATE recordings rec SET search_vector = `+searchVectorExpr+`
WHERE rec.id = $1::uuid AND rec.deleted_at IS NULL
  AND rec.search_vector IS DISTINCT FROM `+searchVectorExpr, recordingID); err != nil {
			return fmt.Errorf("actualizar búsqueda: %w", err)
		}
	}
	if releaseID != "" {
		if _, err := s.pool.Exec(ctx, touchReleaseTypeSQL, releaseID); err != nil {
			return fmt.Errorf("ajustar tipo de edición: %w", err)
		}
		if _, err := s.pool.Exec(ctx, touchReleaseDiscSQL, releaseID); err != nil {
			return fmt.Errorf("ajustar discos de la edición: %w", err)
		}
	}
	return nil
}

const searchVectorExpr = `
        setweight(to_tsvector('simple', unaccent(coalesce(rec.title, ''))), 'A') ||
        setweight(to_tsvector('simple', unaccent(coalesce(rec.composer, ''))), 'C') ||
        setweight(to_tsvector('simple', unaccent(coalesce((
            SELECT string_agg(a.name, ' ')
            FROM recording_artists ra
            JOIN artists a ON a.id = ra.artist_id
            WHERE ra.recording_id = rec.id
        ), ''))), 'B') ||
        setweight(to_tsvector('simple', unaccent(coalesce((
            SELECT string_agg(r.title, ' ')
            FROM release_tracks rt
            JOIN releases r ON r.id = rt.release_id
            WHERE rt.recording_id = rec.id AND r.deleted_at IS NULL
        ), ''))), 'C')`

const searchVectorSQL = `
WITH doc AS (
    SELECT rec.id,
        ` + searchVectorExpr + ` AS vec
    FROM recordings rec
    WHERE rec.deleted_at IS NULL
)
UPDATE recordings rec SET search_vector = doc.vec
FROM doc
WHERE rec.id = doc.id AND rec.search_vector IS DISTINCT FROM doc.vec`

const touchReleaseTypeSQL = `
WITH counts AS (
    SELECT count(*) AS n
    FROM release_tracks rt
    JOIN releases r ON r.id = rt.release_id AND r.deleted_at IS NULL
    WHERE rt.release_id = $1::uuid
)
UPDATE releases r
SET release_type = CASE
    WHEN c.n <= 1 THEN 'single'
    WHEN c.n <= 3 THEN 'ep'
    ELSE 'album'
END
FROM counts c
WHERE r.id = $1::uuid
  AND r.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM release_overrides o
      WHERE o.release_id = r.id AND o.field = 'release_type'
  )
  AND r.release_type IS DISTINCT FROM CASE
      WHEN c.n <= 1 THEN 'single'
      WHEN c.n <= 3 THEN 'ep'
      ELSE 'album'
  END`

const releaseDiscCountSQL = `
WITH counts AS (
    SELECT r.id AS release_id,
           GREATEST(1, count(DISTINCT COALESCE(rt.disc_no, 1))) AS n
    FROM releases r
    LEFT JOIN release_tracks rt ON rt.release_id = r.id
    WHERE r.deleted_at IS NULL
    GROUP BY r.id
)
UPDATE releases r
SET disc_count = c.n
FROM counts c
WHERE r.id = c.release_id
  AND r.disc_count IS DISTINCT FROM c.n`

const touchReleaseDiscSQL = `
WITH counts AS (
    SELECT GREATEST(1, count(DISTINCT COALESCE(disc_no, 1))) AS n
    FROM release_tracks
    WHERE release_id = $1::uuid
)
UPDATE releases r
SET disc_count = c.n
FROM counts c
WHERE r.id = $1::uuid
  AND r.disc_count IS DISTINCT FROM c.n`

const releaseTypeSQL = `
WITH counts AS (
    SELECT rt.release_id, count(*) AS n
    FROM release_tracks rt
    JOIN releases r ON r.id = rt.release_id AND r.deleted_at IS NULL
    GROUP BY rt.release_id
)
UPDATE releases r
SET release_type = CASE
    WHEN c.n <= 1 THEN 'single'
    WHEN c.n <= 3 THEN 'ep'
    ELSE 'album'
END
FROM counts c
WHERE r.id = c.release_id
  AND NOT EXISTS (
      SELECT 1 FROM release_overrides o
      WHERE o.release_id = r.id AND o.field = 'release_type'
  )
  AND r.release_type IS DISTINCT FROM CASE
      WHEN c.n <= 1 THEN 'single'
      WHEN c.n <= 3 THEN 'ep'
      ELSE 'album'
  END`

const reviewProblemsSQL = `
INSERT INTO review_queue (track_file_id, field, reason, source, details)
SELECT tf.id, 'tags', p.problem, 'id3',
       jsonb_build_object('problems', rt.data->'problems')
FROM raw_tags rt
JOIN track_files tf ON tf.id = rt.track_file_id
CROSS JOIN LATERAL jsonb_array_elements_text(
    CASE WHEN jsonb_typeof(rt.data->'problems') = 'array'
         THEN rt.data->'problems' ELSE '[]'::jsonb END
) AS p(problem)
WHERE btrim(p.problem) <> ''
ON CONFLICT DO NOTHING`

const reviewPositionsSQL = `
WITH dupes AS (
    SELECT rt.release_id, rt.disc_no, rt.track_no, count(*) AS n
    FROM release_tracks rt
    JOIN releases r ON r.id = rt.release_id AND r.deleted_at IS NULL
    WHERE rt.track_no IS NOT NULL
    GROUP BY rt.release_id, rt.disc_no, rt.track_no
    HAVING count(*) > 1
)
INSERT INTO review_queue (track_file_id, field, reason, source, details)
SELECT tf.id, 'position',
       format('posición duplicada: disco %s pista %s (%s pistas)',
              COALESCE(d.disc_no, 1), d.track_no, d.n),
       'reconcile',
       jsonb_build_object(
           'release_id', d.release_id,
           'disc_no', d.disc_no,
           'track_no', d.track_no,
           'count', d.n
       )
FROM dupes d
JOIN release_tracks rt ON rt.release_id = d.release_id
    AND rt.disc_no IS NOT DISTINCT FROM d.disc_no
    AND rt.track_no IS NOT DISTINCT FROM d.track_no
JOIN release_track_files rtf ON rtf.release_track_id = rt.id
JOIN track_files tf ON tf.id = rtf.track_file_id
ON CONFLICT DO NOTHING`

const reviewDurationsSQL = `
INSERT INTO review_queue (track_file_id, field, reason, source, details)
SELECT tf.id, 'duration',
       format('duración del archivo (%s ms) difiere de la grabación (%s ms)',
              tf.duration_ms, rec.duration_ms),
       'reconcile',
       jsonb_build_object(
           'recording_id', rec.id,
           'file_duration_ms', tf.duration_ms,
           'recording_duration_ms', rec.duration_ms
       )
FROM release_tracks rt
JOIN recordings rec ON rec.id = rt.recording_id AND rec.deleted_at IS NULL
JOIN release_track_files rtf ON rtf.release_track_id = rt.id
JOIN track_files tf ON tf.id = rtf.track_file_id
WHERE tf.duration_ms IS NOT NULL
  AND rec.duration_ms IS NOT NULL
  AND abs(tf.duration_ms - rec.duration_ms) > 5000
ON CONFLICT DO NOTHING`

const candidatesSQL = `
INSERT INTO recording_candidates
    (release_track_id, candidate_recording_id, score, duration_delta_ms, status)
SELECT rt.id, cand.id,
       CASE
           WHEN base.duration_ms IS NULL OR cand.duration_ms IS NULL THEN 0.5
           ELSE GREATEST(0.1, 1.0 - (abs(base.duration_ms - cand.duration_ms)::real / 5000.0))
       END,
       CASE
           WHEN base.duration_ms IS NULL OR cand.duration_ms IS NULL THEN NULL
           ELSE abs(base.duration_ms - cand.duration_ms)
       END,
       'pending'
FROM release_tracks rt
JOIN recordings base ON base.id = rt.recording_id AND base.deleted_at IS NULL
JOIN recording_artists bra ON bra.recording_id = base.id AND bra.role = 'primary'
JOIN recording_artists cra ON cra.artist_id = bra.artist_id AND cra.role = 'primary'
JOIN recordings cand ON cand.id = cra.recording_id
WHERE cand.id <> base.id
  AND cand.deleted_at IS NULL
  AND cand.title_norm = base.title_norm
  AND (base.duration_ms IS NULL OR cand.duration_ms IS NULL
       OR abs(base.duration_ms - cand.duration_ms) <= 5000)
ON CONFLICT (release_track_id, candidate_recording_id) DO NOTHING`
