// Package syncstate guarda el progreso local del CLI en SQLite.
//
// La tabla es la definida en docs/PLAN.md §6.4. El estado permite reanudar una
// sincronización sin volver a hashear ni subir archivos ya completados.
package syncstate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

// Estados posibles de un archivo local.
const (
	StatusPending   = "pending"
	StatusUploading = "uploading"
	StatusUploaded  = "uploaded"
	StatusSkipped   = "skipped"
	StatusError     = "error"
)

// FileState es una fila de local_files.
type FileState struct {
	Path      string
	Size      int64
	MTime     int64
	SHA256    string
	Status    string
	Error     string
	UpdatedAt int64
}

// Store envuelve la base SQLite local.
type Store struct {
	db *sql.DB
}

// Open abre (o crea) la base de estado. Si path está vacío usa
// ~/.musicapp-sync/state.db.
func Open(path string) (*Store, error) {
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		path = filepath.Join(home, ".musicapp-sync", "state.db")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, fmt.Errorf("crear directorio de estado: %w", err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// SQLite escribe con un solo escritor; evitar bloqueos entre workers.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`
		PRAGMA journal_mode = WAL;
		PRAGMA busy_timeout = 5000;
		CREATE TABLE IF NOT EXISTS local_files (
			path       TEXT PRIMARY KEY,
			size       INTEGER NOT NULL,
			mtime      INTEGER NOT NULL,
			sha256     TEXT,
			status     TEXT NOT NULL,
			error      TEXT,
			updated_at INTEGER NOT NULL
		);`); err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// Close cierra la base.
func (s *Store) Close() error { return s.db.Close() }

// Get devuelve el estado de un archivo. El booleano indica si existe.
func (s *Store) Get(ctx context.Context, path string) (FileState, bool, error) {
	var st FileState
	var sha, errText sql.NullString
	err := s.db.QueryRowContext(ctx, `
		SELECT path, size, mtime, sha256, status, error, updated_at
		FROM local_files WHERE path = ?`, path).
		Scan(&st.Path, &st.Size, &st.MTime, &sha, &st.Status, &errText, &st.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return FileState{}, false, nil
	}
	if err != nil {
		return FileState{}, false, err
	}
	st.SHA256 = sha.String
	st.Error = errText.String
	return st, true, nil
}

// Set inserta o actualiza el estado de un archivo.
func (s *Store) Set(ctx context.Context, st FileState) error {
	if st.UpdatedAt == 0 {
		st.UpdatedAt = time.Now().Unix()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO local_files (path, size, mtime, sha256, status, error, updated_at)
		VALUES (?, ?, ?, NULLIF(?, ''), ?, NULLIF(?, ''), ?)
		ON CONFLICT(path) DO UPDATE SET
			size = excluded.size,
			mtime = excluded.mtime,
			sha256 = excluded.sha256,
			status = excluded.status,
			error = excluded.error,
			updated_at = excluded.updated_at`,
		st.Path, st.Size, st.MTime, st.SHA256, st.Status, st.Error, st.UpdatedAt)
	return err
}

// CountByStatus devuelve cuántos archivos hay en cada estado.
func (s *Store) CountByStatus(ctx context.Context) (map[string]int, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT status, count(*) FROM local_files GROUP BY status`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var status string
		var n int
		if err := rows.Scan(&status, &n); err != nil {
			return nil, err
		}
		out[status] = n
	}
	return out, rows.Err()
}
