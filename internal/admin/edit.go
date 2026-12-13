package admin

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/fredyaranmx/musicapp/pkg/normalize"
)

// RecordingFilter selecciona grabaciones para una edición masiva. Al menos uno
// de los campos debe estar presente.
type RecordingFilter struct {
	IDs       []string `json:"ids,omitempty"`
	ReleaseID string   `json:"release_id,omitempty"`
	ArtistID  string   `json:"artist_id,omitempty"`
	GenreID   string   `json:"genre_id,omitempty"`
}

// RecordingSet son los campos que se aplican a todas las grabaciones filtradas.
// Un puntero a cadena vacía limpia el campo.
type RecordingSet struct {
	GenreID  *string `json:"genre_id,omitempty"`
	Composer *string `json:"composer,omitempty"`
}

// RecordingBulkEdit agrupa filtro y cambios.
type RecordingBulkEdit struct {
	Filter RecordingFilter `json:"filter"`
	Set    RecordingSet    `json:"set"`
}

// BulkEditRecordings aplica cambios a un máximo de BulkEditMax grabaciones y
// guarda cada campo en recording_overrides para que un re-scan no lo pise.
func (s *Service) BulkEditRecordings(ctx context.Context, userID string, in RecordingBulkEdit) (int64, error) {
	if in.Set.GenreID == nil && in.Set.Composer == nil {
		return 0, fmt.Errorf("%w: no hay campos para actualizar", ErrInvalidInput)
	}
	if in.Set.Composer != nil && len(*in.Set.Composer) > 1000 {
		return 0, fmt.Errorf("%w: composer demasiado largo", ErrInvalidInput)
	}
	if in.Set.GenreID != nil {
		value := strings.TrimSpace(*in.Set.GenreID)
		if value != "" {
			if _, err := uuid.Parse(value); err != nil {
				return 0, fmt.Errorf("%w: genre_id inválido", ErrInvalidInput)
			}
			var exists bool
			if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM genres WHERE id = $1::uuid)`, value).
				Scan(&exists); err != nil {
				return 0, err
			}
			if !exists {
				return 0, fmt.Errorf("%w: el género no existe", ErrInvalidInput)
			}
		}
	}

	where := []string{"rec.deleted_at IS NULL"}
	args := []any{}
	add := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	if len(in.Filter.IDs) > 0 {
		for _, id := range in.Filter.IDs {
			if _, err := uuid.Parse(id); err != nil {
				return 0, fmt.Errorf("%w: id inválido %q", ErrInvalidInput, id)
			}
		}
		where = append(where, "rec.id = ANY("+add(in.Filter.IDs)+"::uuid[])")
	}
	if id := strings.TrimSpace(in.Filter.ReleaseID); id != "" {
		if _, err := uuid.Parse(id); err != nil {
			return 0, fmt.Errorf("%w: release_id inválido", ErrInvalidInput)
		}
		where = append(where, "EXISTS (SELECT 1 FROM release_tracks rt WHERE rt.recording_id = rec.id AND rt.release_id = "+add(id)+"::uuid)")
	}
	if id := strings.TrimSpace(in.Filter.ArtistID); id != "" {
		if _, err := uuid.Parse(id); err != nil {
			return 0, fmt.Errorf("%w: artist_id inválido", ErrInvalidInput)
		}
		where = append(where, "EXISTS (SELECT 1 FROM recording_artists ra WHERE ra.recording_id = rec.id AND ra.artist_id = "+add(id)+"::uuid)")
	}
	if id := strings.TrimSpace(in.Filter.GenreID); id != "" {
		if _, err := uuid.Parse(id); err != nil {
			return 0, fmt.Errorf("%w: genre_id inválido", ErrInvalidInput)
		}
		where = append(where, "rec.genre_id = "+add(id)+"::uuid")
	}
	if len(args) == 0 {
		return 0, fmt.Errorf("%w: el filtro no puede estar vacío", ErrInvalidInput)
	}

	query := `SELECT rec.id::text FROM recordings rec WHERE ` +
		strings.Join(where, " AND ") + ` ORDER BY rec.id LIMIT ` + strconv.Itoa(BulkEditMax+1)
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return 0, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(ids) > BulkEditMax {
		return 0, fmt.Errorf("%w: el filtro supera %d grabaciones", ErrTooMany, BulkEditMax)
	}
	if len(ids) == 0 {
		return 0, nil
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if in.Set.GenreID != nil {
		value := strings.TrimSpace(*in.Set.GenreID)
		if err := upsertRecordingOverride(ctx, tx, ids, "genre_id", value, userID); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE recordings SET genre_id = NULLIF($2, '')::uuid
			WHERE id = ANY($1::uuid[])`, ids, value); err != nil {
			return 0, err
		}
	}
	if in.Set.Composer != nil {
		value := normalize.CleanName(strings.TrimSpace(*in.Set.Composer))
		if err := upsertRecordingOverride(ctx, tx, ids, "composer", value, userID); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE recordings SET composer = NULLIF($2, '')
			WHERE id = ANY($1::uuid[])`, ids, value); err != nil {
			return 0, err
		}
	}

	if err := audit(ctx, tx, userID, "recordings.bulk_edit", "recording", "", map[string]any{
		"filter": in.Filter,
		"set":    in.Set,
		"count":  len(ids),
	}); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return int64(len(ids)), nil
}

func upsertRecordingOverride(ctx context.Context, tx pgx.Tx, ids []string, field, value, userID string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO recording_overrides (recording_id, field, value, updated_by, updated_at)
		SELECT id, $2, $3, NULLIF($4, '')::uuid, now()
		FROM unnest($1::uuid[]) AS id
		ON CONFLICT (recording_id, field) DO UPDATE
		SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		ids, field, value, userID)
	return err
}

// OverrideInput es una corrección manual de un campo.
type OverrideInput struct {
	Field string `json:"field"`
	Value string `json:"value"`
}

// SetRecordingOverride corrige una grabación y guarda el override para que
// sobreviva a futuros re-scans.
func (s *Service) SetRecordingOverride(ctx context.Context, recordingID, userID string, in OverrideInput) (string, error) {
	field := strings.TrimSpace(in.Field)
	value := strings.TrimSpace(in.Value)
	switch field {
	case "title", "composer", "genre_id":
	default:
		return "", fmt.Errorf("%w: campo no editable %q", ErrInvalidInput, field)
	}
	if field == "genre_id" && value != "" {
		if _, err := uuid.Parse(value); err != nil {
			return "", fmt.Errorf("%w: genre_id inválido", ErrInvalidInput)
		}
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM recordings WHERE id = $1::uuid AND deleted_at IS NULL)`,
		recordingID).Scan(&exists); err != nil {
		return "", err
	}
	if !exists {
		return "", ErrNotFound
	}

	applied := value
	switch field {
	case "title":
		applied = normalize.CleanTagTitle(value)
		if applied == "" {
			return "", fmt.Errorf("%w: el título no puede quedar vacío", ErrInvalidInput)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE recordings SET title = $2, title_norm = $3 WHERE id = $1::uuid`,
			recordingID, applied, normalize.Key(applied)); err != nil {
			return "", err
		}
	case "composer":
		applied = normalize.CleanName(value)
		if _, err := tx.Exec(ctx, `
			UPDATE recordings SET composer = NULLIF($2, '') WHERE id = $1::uuid`,
			recordingID, applied); err != nil {
			return "", err
		}
	case "genre_id":
		if applied != "" {
			var name string
			if err := tx.QueryRow(ctx, `SELECT name FROM genres WHERE id = $1::uuid`, applied).Scan(&name); err != nil {
				if err == pgx.ErrNoRows {
					return "", fmt.Errorf("%w: el género no existe", ErrInvalidInput)
				}
				return "", err
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE recordings SET genre_id = NULLIF($2, '')::uuid WHERE id = $1::uuid`,
			recordingID, applied); err != nil {
			return "", err
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO recording_overrides (recording_id, field, value, updated_by, updated_at)
		VALUES ($1::uuid, $2, $3, NULLIF($4, '')::uuid, now())
		ON CONFLICT (recording_id, field) DO UPDATE
		SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		recordingID, field, applied, userID); err != nil {
		return "", err
	}
	if err := audit(ctx, tx, userID, "recording.override", "recording", recordingID, map[string]any{
		"field": field,
		"value": applied,
	}); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return applied, nil
}

var releaseTypes = map[string]bool{
	"album": true, "single": true, "ep": true, "compilation": true,
	"soundtrack": true, "live": true, "other": true,
}

// SetReleaseOverride corrige una edición y guarda el override.
func (s *Service) SetReleaseOverride(ctx context.Context, releaseID, userID string, in OverrideInput) (string, error) {
	field := strings.TrimSpace(in.Field)
	value := strings.TrimSpace(in.Value)
	switch field {
	case "title", "release_type", "year":
	default:
		return "", fmt.Errorf("%w: campo no editable %q", ErrInvalidInput, field)
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var exists bool
	if err := tx.QueryRow(ctx, `
		SELECT EXISTS (SELECT 1 FROM releases WHERE id = $1::uuid AND deleted_at IS NULL)`,
		releaseID).Scan(&exists); err != nil {
		return "", err
	}
	if !exists {
		return "", ErrNotFound
	}

	applied := value
	switch field {
	case "title":
		applied = normalize.CleanName(value)
		if applied == "" {
			return "", fmt.Errorf("%w: el título no puede quedar vacío", ErrInvalidInput)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE releases SET title = $2, title_norm = $3 WHERE id = $1::uuid`,
			releaseID, applied, normalize.Key(applied)); err != nil {
			return "", err
		}
	case "release_type":
		if !releaseTypes[applied] {
			return "", fmt.Errorf("%w: release_type inválido", ErrInvalidInput)
		}
		if _, err := tx.Exec(ctx, `
			UPDATE releases SET release_type = $2 WHERE id = $1::uuid`, releaseID, applied); err != nil {
			return "", err
		}
	case "year":
		year := 0
		if applied != "" {
			n, err := strconv.Atoi(applied)
			if err != nil || n < 0 || n > 3000 {
				return "", fmt.Errorf("%w: year inválido", ErrInvalidInput)
			}
			year = n
		}
		if _, err := tx.Exec(ctx, `
			UPDATE releases SET year = NULLIF($2, 0) WHERE id = $1::uuid`, releaseID, year); err != nil {
			return "", err
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO release_overrides (release_id, field, value, updated_by, updated_at)
		VALUES ($1::uuid, $2, $3, NULLIF($4, '')::uuid, now())
		ON CONFLICT (release_id, field) DO UPDATE
		SET value = EXCLUDED.value, updated_by = EXCLUDED.updated_by, updated_at = now()`,
		releaseID, field, applied, userID); err != nil {
		return "", err
	}
	if err := audit(ctx, tx, userID, "release.override", "release", releaseID, map[string]any{
		"field": field,
		"value": applied,
	}); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return applied, nil
}
