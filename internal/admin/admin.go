// Package admin implementa las operaciones de curaduría del catálogo:
// cola de revisión, candidatos de grabaciones duplicadas, edición masiva y
// overrides manuales. Todas las acciones quedan en admin_audit_log.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	// ErrNotFound indica que el recurso no existe.
	ErrNotFound = errors.New("no encontrado")
	// ErrInvalidInput indica datos de entrada inválidos.
	ErrInvalidInput = errors.New("entrada inválida")
	// ErrConflict indica que la operación no aplica al estado actual.
	ErrConflict = errors.New("conflicto")
	// ErrTooMany indica que el filtro de edición masiva es demasiado amplio.
	ErrTooMany = errors.New("demasiados registros")
)

// DefaultLimit y MaxLimit acotan los listados administrativos.
const (
	DefaultLimit = 50
	MaxLimit     = 200
	// BulkEditMax acota una edición masiva para que sea una operación corta.
	BulkEditMax = 5000
)

// Service expone las operaciones de administración del catálogo.
type Service struct {
	pool *pgxpool.Pool
}

// New construye el servicio.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Stats resume el estado de la biblioteca.
type Stats struct {
	Artists             int64 `json:"artists"`
	ArtistsMissingImage int64 `json:"artists_missing_image"`
	Releases            int64 `json:"releases"`
	Recordings          int64 `json:"recordings"`
	Genres              int64 `json:"genres"`
	TrackFiles          int64 `json:"track_files"`
	StorageBytes        int64 `json:"storage_bytes"`
	ReviewOpen          int64 `json:"review_open"`
	CandidatesPending   int64 `json:"candidates_pending"`
}

// Stats consulta los contadores principales.
func (s *Service) Stats(ctx context.Context) (Stats, error) {
	var out Stats
	err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT count(*) FROM artists),
			(SELECT count(*) FROM artists WHERE image_sha256 IS NULL),
			(SELECT count(*) FROM releases WHERE deleted_at IS NULL),
			(SELECT count(*) FROM recordings WHERE deleted_at IS NULL),
			(SELECT count(*) FROM genres),
			(SELECT count(*) FROM track_files),
			COALESCE((SELECT sum(size_bytes) FROM track_files), 0),
			(SELECT count(*) FROM review_queue WHERE resolved_at IS NULL),
			(SELECT count(*) FROM recording_candidates WHERE status = 'pending')
	`).Scan(&out.Artists, &out.ArtistsMissingImage, &out.Releases, &out.Recordings, &out.Genres,
		&out.TrackFiles, &out.StorageBytes, &out.ReviewOpen, &out.CandidatesPending)
	return out, err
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

// audit registra una acción administrativa dentro de la transacción.
func audit(ctx context.Context, tx pgx.Tx, userID, action, targetType, targetID string, details any) error {
	var payload any
	if details != nil {
		b, err := json.Marshal(details)
		if err != nil {
			return fmt.Errorf("serializar auditoría: %w", err)
		}
		payload = string(b)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO admin_audit_log (user_id, action, target_type, target_id, details)
		VALUES (NULLIF($1, '')::uuid, $2, $3, $4, $5::jsonb)`,
		userID, action, targetType, targetID, payload)
	return err
}

func cleanField(s string) string { return strings.TrimSpace(s) }

func displayID(id int64) string { return fmt.Sprintf("%d", id) }
