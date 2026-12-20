package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/fredyaranmx/musicapp/internal/auth"
)

type loginRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	TOTPCode   string `json:"totp_code"`
	DeviceName string `json:"device_name"`
	Platform   string `json:"platform"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
	DeviceName   string `json:"device_name"`
	Platform     string `json:"platform"`
}

type tokenResponse struct {
	AccessToken      string       `json:"access_token"`
	RefreshToken     string       `json:"refresh_token"`
	TokenType        string       `json:"token_type"`
	ExpiresAt        time.Time    `json:"expires_at"`
	RefreshExpiresAt time.Time    `json:"refresh_expires_at"`
	User             userResponse `json:"user"`
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	if s.opts.Auth == nil {
		writeProblem(w, http.StatusServiceUnavailable, "auth_unavailable", "autenticación no configurada")
		return
	}
	if !s.limiter.allow(r.Context(), "ip:"+s.clientIP(r), 20, time.Minute) {
		w.Header().Set("Retry-After", "60")
		writeProblem(w, http.StatusTooManyRequests, "rate_limited", "demasiados intentos desde esta IP")
		return
	}

	var req loginRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	username := strings.TrimSpace(req.Username)
	if username != "" && !s.limiter.allow(r.Context(), "user:"+strings.ToLower(username), 8, time.Minute) {
		w.Header().Set("Retry-After", "60")
		writeProblem(w, http.StatusTooManyRequests, "rate_limited", "demasiados intentos para este usuario")
		return
	}

	result, err := s.opts.Auth.Login(r.Context(), auth.LoginInput{
		Username:   username,
		Password:   req.Password,
		TOTPCode:   req.TOTPCode,
		DeviceName: req.DeviceName,
		Platform:   req.Platform,
	})
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.tokenResponseFrom(r.Context(), result))
}

func (s *server) refresh(w http.ResponseWriter, r *http.Request) {
	if s.opts.Auth == nil {
		writeProblem(w, http.StatusServiceUnavailable, "auth_unavailable", "autenticación no configurada")
		return
	}
	if !s.limiter.allow(r.Context(), "refresh:"+s.clientIP(r), 60, time.Minute) {
		w.Header().Set("Retry-After", "60")
		writeProblem(w, http.StatusTooManyRequests, "rate_limited", "demasiadas renovaciones")
		return
	}
	var req refreshRequest
	if !s.decodeJSON(w, r, &req) {
		return
	}
	result, err := s.opts.Auth.Refresh(r.Context(), auth.RefreshInput{
		RefreshToken: req.RefreshToken,
		DeviceName:   req.DeviceName,
		Platform:     req.Platform,
	})
	if err != nil {
		s.writeAuthError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.tokenResponseFrom(r.Context(), result))
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	ac, ok := currentAuth(r.Context())
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	if err := s.opts.Auth.Logout(r.Context(), ac.Claims.SessionID); err != nil {
		s.log.Error("logout", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "no se pudo cerrar la sesión")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	ac, ok := currentAuth(r.Context())
	if !ok {
		writeProblem(w, http.StatusUnauthorized, "unauthorized", "no autenticado")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":       s.withAvatarURL(r.Context(), ac.User),
		"session_id": ac.Claims.SessionID,
		"expires_at": ac.Claims.ExpiresAt.Time,
	})
}

func (s *server) tokenResponseFrom(ctx context.Context, result *auth.LoginResult) tokenResponse {
	return tokenResponse{
		AccessToken:      result.AccessToken,
		RefreshToken:     result.RefreshToken,
		TokenType:        "Bearer",
		ExpiresAt:        result.AccessExpiresAt,
		RefreshExpiresAt: result.RefreshExpiresAt,
		User:             s.withAvatarURL(ctx, result.User),
	}
}

func (s *server) writeAuthError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrInvalidCredentials):
		writeProblem(w, http.StatusUnauthorized, "invalid_credentials", "usuario o contraseña incorrectos")
	case errors.Is(err, auth.ErrTOTPRequired):
		writeProblem(w, http.StatusUnauthorized, "totp_required", "se requiere el código TOTP")
	case errors.Is(err, auth.ErrTOTPInvalid):
		writeProblem(w, http.StatusUnauthorized, "invalid_totp", "código TOTP inválido")
	case errors.Is(err, auth.ErrTOTPNotConfigured):
		writeProblem(w, http.StatusForbidden, "totp_not_configured", "el administrador debe configurar TOTP")
	case errors.Is(err, auth.ErrUserDisabled):
		writeProblem(w, http.StatusForbidden, "user_disabled", "usuario desactivado")
	case errors.Is(err, auth.ErrSessionInvalid):
		writeProblem(w, http.StatusUnauthorized, "invalid_session", "sesión inválida o expirada")
	default:
		s.log.Error("auth", "error", err)
		writeProblem(w, http.StatusInternalServerError, "internal_error", "error interno de autenticación")
	}
}
