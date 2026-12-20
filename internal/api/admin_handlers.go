package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/fredyaranmx/musicapp/internal/auth"
)

type createUserRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type createUserResponse struct {
	User              auth.PublicUser `json:"user"`
	TemporaryPassword string          `json:"temporary_password,omitempty"`
	TOTPSecret        string          `json:"totp_secret,omitempty"`
	TOTPURL           string          `json:"totp_url,omitempty"`
}

func (s *server) createUser(w http.ResponseWriter, r *http.Request) {
	var req createUserRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	role := auth.Role(strings.TrimSpace(req.Role))
	if role == "" {
		role = auth.RoleListener
	}
	result, err := s.opts.Auth.CreateUser(r.Context(), req.Username, req.Password, role)
	if err != nil {
		s.writeAdminError(w, err)
		return
	}
	resp := createUserResponse{User: result.User, TOTPSecret: result.TOTPSecret, TOTPURL: result.TOTPURL}
	if result.GeneratedBy {
		resp.TemporaryPassword = result.Password
	}
	writeJSON(w, http.StatusCreated, resp)
}

func (s *server) listUsers(w http.ResponseWriter, r *http.Request) {
	limit, offset, paged, ok := s.pageParams(w, r, 200, 1000)
	if !ok {
		return
	}
	var (
		users any
		err   error
	)
	if paged {
		users, err = s.opts.Auth.ListUsersPage(r.Context(), limit, offset)
	} else {
		users, err = s.opts.Auth.ListUsers(r.Context())
	}
	if err != nil {
		s.writeAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

type updateUserRequest struct {
	Role          *string `json:"role"`
	Disabled      *bool   `json:"disabled"`
	ResetPassword bool    `json:"reset_password"`
}

type updateUserResponse struct {
	User              auth.PublicUser `json:"user"`
	TemporaryPassword string          `json:"temporary_password,omitempty"`
	TOTPSecret        string          `json:"totp_secret,omitempty"`
	TOTPURL           string          `json:"totp_url,omitempty"`
}

func (s *server) updateUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if badUUID(w, id) {
		return
	}
	var req updateUserRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	var role *auth.Role
	if req.Role != nil {
		r := auth.Role(strings.TrimSpace(*req.Role))
		if !r.Valid() {
			writeProblem(w, http.StatusBadRequest, "invalid_role", "rol inválido")
			return
		}
		role = &r
	}

	ac, _ := currentAuth(r.Context())
	if ac.Claims.Subject == id {
		if req.Disabled != nil && *req.Disabled {
			writeProblem(w, http.StatusBadRequest, "self_lockout", "no puedes desactivar tu propia cuenta")
			return
		}
		if role != nil && *role != auth.RoleAdmin {
			writeProblem(w, http.StatusBadRequest, "self_demote", "no puedes quitarte el rol admin")
			return
		}
	}

	result, err := s.opts.Auth.UpdateUser(r.Context(), id, role, req.Disabled, req.ResetPassword)
	if err != nil {
		s.writeAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updateUserResponse{
		User:              result.User,
		TemporaryPassword: result.TemporaryPassword,
		TOTPSecret:        result.TOTPSecret,
		TOTPURL:           result.TOTPURL,
	})
}

type sessionDTO struct {
	ID         string     `json:"id"`
	UserID     string     `json:"user_id"`
	DeviceName string     `json:"device_name,omitempty"`
	Platform   string     `json:"platform,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	LastSeen   time.Time  `json:"last_seen"`
	ExpiresAt  time.Time  `json:"expires_at"`
	RevokedAt  *time.Time `json:"revoked_at,omitempty"`
	Current    bool       `json:"current,omitempty"`
}

func (s *server) listSessions(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.URL.Query().Get("user_id"))
	if userID != "" && badUUID(w, userID) {
		return
	}
	limit, offset, paged, ok := s.pageParams(w, r, 100, 500)
	if !ok {
		return
	}
	var (
		sessions []auth.Session
		err      error
	)
	if paged {
		sessions, err = s.opts.Auth.ListSessionsPage(r.Context(), userID, limit, offset)
	} else {
		sessions, err = s.opts.Auth.ListSessions(r.Context(), userID)
	}
	if err != nil {
		s.writeAdminError(w, err)
		return
	}
	out := make([]sessionDTO, 0, len(sessions))
	for _, sess := range sessions {
		out = append(out, sessionDTO{
			ID:         sess.ID,
			UserID:     sess.UserID,
			DeviceName: sess.DeviceName,
			Platform:   sess.Platform,
			CreatedAt:  sess.CreatedAt,
			LastSeen:   sess.LastSeen,
			ExpiresAt:  sess.ExpiresAt,
			RevokedAt:  sess.RevokedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": out})
}

func (s *server) revokeSession(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if badUUID(w, id) {
		return
	}
	if err := s.opts.Auth.RevokeSession(r.Context(), id); err != nil {
		s.writeAdminError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// resetUserTOTP vuelve a enrolar el segundo factor de otro usuario. Reiniciar
// el propio dejaría al admin sin poder iniciar sesión si no guarda el secreto,
// así que se remite al CLI.
func (s *server) resetUserTOTP(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if badUUID(w, id) {
		return
	}
	ac, _ := currentAuth(r.Context())
	if ac.Claims.Subject == id {
		writeProblem(w, http.StatusBadRequest, "self_reset", "no puedes reiniciar tu propio TOTP; usa el CLI")
		return
	}
	reset, err := s.opts.Auth.ResetTOTP(r.Context(), id)
	if err != nil {
		s.writeAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":        reset.User,
		"totp_secret": reset.Secret,
		"totp_url":    reset.URL,
	})
}

func (s *server) writeAdminError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrUsernameTaken):
		writeProblem(w, http.StatusConflict, "username_taken", "el nombre de usuario ya existe")
	case errors.Is(err, auth.ErrWeakPassword):
		writeProblem(w, http.StatusBadRequest, "weak_password", "la contraseña debe tener al menos 12 caracteres")
	case errors.Is(err, auth.ErrInvalidUsername):
		writeProblem(w, http.StatusBadRequest, "invalid_username", "usa 3–32 caracteres: letras, números, punto, guion o guion bajo")
	case errors.Is(err, auth.ErrInvalidRole):
		writeProblem(w, http.StatusBadRequest, "invalid_role", "rol inválido")
	case errors.Is(err, auth.ErrNotFound):
		writeProblem(w, http.StatusNotFound, "not_found", "usuario no encontrado")
	default:
		s.log.Error("admin", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "error interno")
	}
}
