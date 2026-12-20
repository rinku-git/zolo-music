package db

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/fredyaranmx/musicapp/internal/auth"
)

// AuthStore implementa auth.Store sobre PostgreSQL.
type AuthStore struct {
	Pool *pgxpool.Pool
}

// NewAuthStore construye el repositorio.
func NewAuthStore(pool *pgxpool.Pool) *AuthStore { return &AuthStore{Pool: pool} }

const userColumns = `id::text, username, password_hash, role, coalesce(totp_secret, ''), disabled, coalesce(avatar_sha256, ''), created_at`

func scanUser(row pgx.Row) (auth.User, error) {
	var u auth.User
	var role string
	if err := row.Scan(&u.ID, &u.Username, &u.PasswordHash, &role, &u.TOTPSecret, &u.Disabled, &u.AvatarSHA, &u.CreatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.User{}, auth.ErrNotFound
		}
		return auth.User{}, err
	}
	u.Role = auth.Role(role)
	return u, nil
}

// GetUserByUsername busca por nombre sin distinguir mayúsculas.
func (s *AuthStore) GetUserByUsername(ctx context.Context, username string) (auth.User, error) {
	return scanUser(s.Pool.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE lower(username) = lower($1)`, username))
}

// GetUserByID busca por UUID.
func (s *AuthStore) GetUserByID(ctx context.Context, id string) (auth.User, error) {
	return scanUser(s.Pool.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users WHERE id = $1::uuid`, id))
}

// CreateUser inserta una cuenta nueva.
func (s *AuthStore) CreateUser(ctx context.Context, user auth.User) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO users (id, username, password_hash, role, totp_secret, disabled)
		VALUES ($1::uuid, $2, $3, $4, NULLIF($5, ''), $6)`,
		user.ID, user.Username, user.PasswordHash, string(user.Role), user.TOTPSecret, user.Disabled)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return auth.ErrUsernameTaken
		}
		return err
	}
	return nil
}

// ListUsers devuelve todos los usuarios ordenados por nombre.
func (s *AuthStore) ListUsers(ctx context.Context) ([]auth.User, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+userColumns+` FROM users ORDER BY lower(username)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []auth.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// ListUsersPage lista usuarios ordenados por nombre con LIMIT/OFFSET.
func (s *AuthStore) ListUsersPage(ctx context.Context, limit, offset int) ([]auth.User, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT `+userColumns+` FROM users ORDER BY lower(username), id LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []auth.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// UpdateUser aplica cambios parciales y devuelve la fila resultante.
func (s *AuthStore) UpdateUser(ctx context.Context, update auth.UpdateUser) (auth.User, error) {
	var sets []string
	var args []any
	add := func(expr string, value any) {
		args = append(args, value)
		sets = append(sets, fmt.Sprintf(expr, len(args)))
	}
	if update.Role != nil {
		add("role = $%d", string(*update.Role))
	}
	if update.Disabled != nil {
		add("disabled = $%d", *update.Disabled)
	}
	if update.PasswordHash != nil {
		add("password_hash = $%d", *update.PasswordHash)
	}
	if update.TOTPSecret != nil {
		add("totp_secret = NULLIF($%d, '')", *update.TOTPSecret)
	}
	if update.AvatarSHA != nil {
		add("avatar_sha256 = NULLIF($%d, '')", *update.AvatarSHA)
		sets = append(sets, "avatar_updated_at = now()")
	}
	if len(sets) == 0 {
		return s.GetUserByID(ctx, update.ID)
	}
	args = append(args, update.ID)
	query := `UPDATE users SET ` + strings.Join(sets, ", ") +
		fmt.Sprintf(` WHERE id = $%d::uuid RETURNING `, len(args)) + userColumns
	return scanUser(s.Pool.QueryRow(ctx, query, args...))
}

// CreateSession inserta una sesión con su refresh token hasheado.
func (s *AuthStore) CreateSession(ctx context.Context, session auth.Session) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO sessions (id, user_id, refresh_hash, device_name, platform, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, NULLIF($4, ''), NULLIF($5, ''), $6)`,
		session.ID, session.UserID, session.RefreshHash, session.DeviceName, session.Platform, session.ExpiresAt)
	return err
}

const sessionColumns = `id::text, user_id::text, refresh_hash, coalesce(device_name, ''),
	coalesce(platform, ''), expires_at, last_seen, created_at, revoked_at`

func scanSession(row pgx.Row) (auth.Session, error) {
	var s auth.Session
	if err := row.Scan(&s.ID, &s.UserID, &s.RefreshHash, &s.DeviceName, &s.Platform,
		&s.ExpiresAt, &s.LastSeen, &s.CreatedAt, &s.RevokedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return auth.Session{}, auth.ErrNotFound
		}
		return auth.Session{}, err
	}
	return s, nil
}

// GetSessionByRefreshHash busca una sesión por el hash del refresh token.
func (s *AuthStore) GetSessionByRefreshHash(ctx context.Context, hash []byte) (auth.Session, error) {
	return scanSession(s.Pool.QueryRow(ctx,
		`SELECT `+sessionColumns+` FROM sessions WHERE refresh_hash = $1`, hash))
}

// GetSessionByID busca una sesión por su UUID (validación de access tokens).
func (s *AuthStore) GetSessionByID(ctx context.Context, id string) (auth.Session, error) {
	return scanSession(s.Pool.QueryRow(ctx,
		`SELECT `+sessionColumns+` FROM sessions WHERE id = $1::uuid`, id))
}

// RotateSession reemplaza el refresh token. Si la sesión ya fue revocada o el
// token fue rotado por otra petición, no actualiza nada.
func (s *AuthStore) RotateSession(ctx context.Context, id string, refreshHash []byte, expiresAt time.Time, deviceName, platform string) error {
	tag, err := s.Pool.Exec(ctx, `
		UPDATE sessions SET
			refresh_hash = $2,
			expires_at = $3,
			last_seen = now(),
			device_name = COALESCE(NULLIF($4, ''), device_name),
			platform = COALESCE(NULLIF($5, ''), platform)
		WHERE id = $1::uuid AND revoked_at IS NULL`,
		id, refreshHash, expiresAt, deviceName, platform)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return auth.ErrSessionInvalid
	}
	return nil
}

// RevokeSession marca la sesión como revocada. Es idempotente.
func (s *AuthStore) RevokeSession(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE sessions SET revoked_at = now() WHERE id = $1::uuid AND revoked_at IS NULL`, id)
	return err
}

// ListSessionsPage lista sesiones con LIMIT/OFFSET y orden estable.
func (s *AuthStore) ListSessionsPage(ctx context.Context, userID string, limit, offset int) ([]auth.Session, error) {
	var rows pgx.Rows
	var err error
	if userID == "" {
		rows, err = s.Pool.Query(ctx,
			`SELECT `+sessionColumns+` FROM sessions ORDER BY created_at DESC, id DESC LIMIT $1 OFFSET $2`,
			limit, offset)
	} else {
		rows, err = s.Pool.Query(ctx,
			`SELECT `+sessionColumns+` FROM sessions WHERE user_id = $1::uuid ORDER BY created_at DESC, id DESC LIMIT $2 OFFSET $3`,
			userID, limit, offset)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []auth.Session
	for rows.Next() {
		session, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, session)
	}
	return out, rows.Err()
}

// ListSessions lista todas las sesiones o las de un usuario.
func (s *AuthStore) ListSessions(ctx context.Context, userID string) ([]auth.Session, error) {
	var rows pgx.Rows
	var err error
	if userID == "" {
		rows, err = s.Pool.Query(ctx, `SELECT `+sessionColumns+` FROM sessions ORDER BY created_at DESC LIMIT 500`)
	} else {
		rows, err = s.Pool.Query(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE user_id = $1::uuid ORDER BY created_at DESC LIMIT 500`, userID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []auth.Session
	for rows.Next() {
		session, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, session)
	}
	return out, rows.Err()
}
