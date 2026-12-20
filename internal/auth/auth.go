// Package auth implementa autenticación y sesiones: Argon2id, JWT de acceso,
// refresh tokens rotativos con hash en base de datos, TOTP para el admin y
// revocación por dispositivo.
package auth

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Role es el rol de un usuario.
type Role string

const (
	RoleAdmin    Role = "admin"
	RoleListener Role = "listener"
)

// Valid indica si el rol es reconocido.
func (r Role) Valid() bool { return r == RoleAdmin || r == RoleListener }

// Errores de dominio. La capa HTTP los traduce a códigos concretos.
var (
	ErrInvalidCredentials = errors.New("credenciales inválidas")
	ErrUserDisabled       = errors.New("usuario desactivado")
	ErrTOTPRequired       = errors.New("se requiere código TOTP")
	ErrTOTPInvalid        = errors.New("código TOTP inválido")
	ErrTOTPNotConfigured  = errors.New("el administrador no tiene TOTP configurado")
	ErrSessionInvalid     = errors.New("sesión inválida o expirada")
	ErrNotFound           = errors.New("no encontrado")
	ErrUsernameTaken      = errors.New("el nombre de usuario ya existe")
	ErrWeakPassword       = errors.New("contraseña demasiado corta")
	ErrInvalidUsername    = errors.New("nombre de usuario inválido")
	ErrInvalidRole        = errors.New("rol inválido")
)

// User es la fila completa de users. Nunca se serializa tal cual.
type User struct {
	ID           string
	Username     string
	PasswordHash string
	Role         Role
	TOTPSecret   string
	Disabled     bool
	AvatarSHA    string
	CreatedAt    time.Time
}

// PublicUser es la vista segura de un usuario para la API.
type PublicUser struct {
	ID          string    `json:"id"`
	Username    string    `json:"username"`
	Role        Role      `json:"role"`
	Disabled    bool      `json:"disabled"`
	TOTPEnabled bool      `json:"totp_enabled"`
	CreatedAt   time.Time `json:"created_at"`
	// AvatarSHA es interno: la API lo usa para firmar avatar_url.
	AvatarSHA string `json:"-"`
}

// Public devuelve la vista sin secretos.
func (u User) Public() PublicUser {
	return PublicUser{
		ID:          u.ID,
		Username:    u.Username,
		Role:        u.Role,
		Disabled:    u.Disabled,
		TOTPEnabled: u.TOTPSecret != "",
		CreatedAt:   u.CreatedAt,
		AvatarSHA:   u.AvatarSHA,
	}
}

// Session es una sesión de dispositivo. RefreshHash nunca sale de la DB.
type Session struct {
	ID          string
	UserID      string
	RefreshHash []byte
	DeviceName  string
	Platform    string
	ExpiresAt   time.Time
	LastSeen    time.Time
	CreatedAt   time.Time
	RevokedAt   *time.Time
}

// UpdateUser describe los cambios permitidos desde administración.
type UpdateUser struct {
	ID           string
	Role         *Role
	Disabled     *bool
	PasswordHash *string
	TOTPSecret   *string
	AvatarSHA    *string
}

// Store es la persistencia que necesita auth. La implementa internal/db.
type Store interface {
	GetUserByUsername(ctx context.Context, username string) (User, error)
	GetUserByID(ctx context.Context, id string) (User, error)
	CreateUser(ctx context.Context, user User) error
	ListUsers(ctx context.Context) ([]User, error)
	UpdateUser(ctx context.Context, update UpdateUser) (User, error)

	CreateSession(ctx context.Context, session Session) error
	GetSessionByRefreshHash(ctx context.Context, hash []byte) (Session, error)
	RotateSession(ctx context.Context, id string, refreshHash []byte, expiresAt time.Time, deviceName, platform string) error
	RevokeSession(ctx context.Context, id string) error
	ListSessions(ctx context.Context, userID string) ([]Session, error)
}

// SessionLookupStore es una extensión opcional de Store para validar el sid
// del access token sin consultar PostgreSQL en cada petición.
type SessionLookupStore interface {
	GetSessionByID(ctx context.Context, id string) (Session, error)
}

// UserPageStore permite listar usuarios con LIMIT/OFFSET en SQL. Si el Store
// no lo implementa, Service pagina en memoria como respaldo.
type UserPageStore interface {
	ListUsersPage(ctx context.Context, limit, offset int) ([]User, error)
}

// SessionPageStore permite listar sesiones con LIMIT/OFFSET en SQL.
type SessionPageStore interface {
	ListSessionsPage(ctx context.Context, userID string, limit, offset int) ([]Session, error)
}

// Service contiene la lógica de autenticación.
type Service struct {
	store      Store
	tokens     *TokenManager
	refreshTTL time.Duration
	now        func() time.Time

	cacheMu      sync.RWMutex
	userCache    map[string]userCacheEntry
	sessionCache map[string]sessionCacheEntry
	userTTL      time.Duration
	sessionTTL   time.Duration
}

type userCacheEntry struct {
	user    User
	expires time.Time
}

type sessionCacheEntry struct {
	session Session
	expires time.Time
}

// NewService construye el servicio.
func NewService(store Store, tokens *TokenManager, refreshTTL time.Duration) *Service {
	return &Service{
		store:        store,
		tokens:       tokens,
		refreshTTL:   refreshTTL,
		now:          time.Now,
		userCache:    map[string]userCacheEntry{},
		sessionCache: map[string]sessionCacheEntry{},
		userTTL:      10 * time.Second,
		sessionTTL:   5 * time.Second,
	}
}

// SetCacheTTL ajusta el TTL de las cachés locales de usuario y sesión. Un
// valor <= 0 desactiva la caché correspondiente.
func (s *Service) SetCacheTTL(userTTL, sessionTTL time.Duration) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	s.userTTL = userTTL
	s.sessionTTL = sessionTTL
	if userTTL <= 0 {
		s.userCache = map[string]userCacheEntry{}
	}
	if sessionTTL <= 0 {
		s.sessionCache = map[string]sessionCacheEntry{}
	}
}

func (s *Service) cachedUser(id string) (User, bool) {
	s.cacheMu.RLock()
	e, ok := s.userCache[id]
	s.cacheMu.RUnlock()
	if !ok || !s.now().Before(e.expires) {
		return User{}, false
	}
	return e.user, true
}

func (s *Service) putUser(u User) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if s.userTTL <= 0 {
		delete(s.userCache, u.ID)
		return
	}
	if len(s.userCache) > 20_000 {
		now := s.now()
		for id, e := range s.userCache {
			if !now.Before(e.expires) {
				delete(s.userCache, id)
			}
		}
	}
	s.userCache[u.ID] = userCacheEntry{user: u, expires: s.now().Add(s.userTTL)}
}

func (s *Service) dropUser(id string) {
	s.cacheMu.Lock()
	delete(s.userCache, id)
	s.cacheMu.Unlock()
}

func (s *Service) userByID(ctx context.Context, id string) (User, error) {
	if u, ok := s.cachedUser(id); ok {
		return u, nil
	}
	u, err := s.store.GetUserByID(ctx, id)
	if err != nil {
		return User{}, err
	}
	s.putUser(u)
	return u, nil
}

func (s *Service) cachedSession(id string) (Session, bool) {
	s.cacheMu.RLock()
	e, ok := s.sessionCache[id]
	s.cacheMu.RUnlock()
	if !ok || !s.now().Before(e.expires) {
		return Session{}, false
	}
	return e.session, true
}

func (s *Service) putSession(sess Session) {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	if s.sessionTTL <= 0 {
		delete(s.sessionCache, sess.ID)
		return
	}
	if len(s.sessionCache) > 50_000 {
		now := s.now()
		for id, e := range s.sessionCache {
			if !now.Before(e.expires) {
				delete(s.sessionCache, id)
			}
		}
	}
	s.sessionCache[sess.ID] = sessionCacheEntry{session: sess, expires: s.now().Add(s.sessionTTL)}
}

func (s *Service) dropSession(id string) {
	s.cacheMu.Lock()
	delete(s.sessionCache, id)
	s.cacheMu.Unlock()
}

// ValidateSession comprueba que el sid del access token siga activo y
// pertenezca al usuario. Usa la caché local; si el store no implementa
// SessionLookupStore se omite (compatibilidad con stores de prueba).
func (s *Service) ValidateSession(ctx context.Context, sessionID, userID string) bool {
	if sessionID == "" {
		return false
	}
	now := s.now()
	if sess, ok := s.cachedSession(sessionID); ok {
		return sess.RevokedAt == nil && sess.UserID == userID && now.Before(sess.ExpiresAt)
	}
	lookup, ok := s.store.(SessionLookupStore)
	if !ok {
		return true
	}
	sess, err := lookup.GetSessionByID(ctx, sessionID)
	if err != nil {
		return false
	}
	s.putSession(sess)
	return sess.RevokedAt == nil && sess.UserID == userID && now.Before(sess.ExpiresAt)
}

// LoginInput son las credenciales de entrada.
type LoginInput struct {
	Username   string
	Password   string
	TOTPCode   string
	DeviceName string
	Platform   string
}

// LoginResult contiene los tokens emitidos.
type LoginResult struct {
	User             PublicUser
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
}

// Login valida credenciales, exige TOTP al admin y abre una sesión.
func (s *Service) Login(ctx context.Context, in LoginInput) (*LoginResult, error) {
	username := strings.TrimSpace(in.Username)
	if username == "" || in.Password == "" {
		return nil, ErrInvalidCredentials
	}

	user, err := s.store.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			verifyDummy(in.Password)
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	ok, err := VerifyPassword(user.PasswordHash, in.Password)
	if err != nil || !ok {
		return nil, ErrInvalidCredentials
	}
	if user.Disabled {
		return nil, ErrUserDisabled
	}
	s.putUser(user)

	if user.TOTPSecret != "" {
		if strings.TrimSpace(in.TOTPCode) == "" {
			return nil, ErrTOTPRequired
		}
		if !ValidateTOTP(user.TOTPSecret, in.TOTPCode, s.now()) {
			return nil, ErrTOTPInvalid
		}
	} else if user.Role == RoleAdmin {
		return nil, ErrTOTPNotConfigured
	}

	refresh, hash, err := NewRefreshToken()
	if err != nil {
		return nil, err
	}
	session := Session{
		ID:          uuid.NewString(),
		UserID:      user.ID,
		RefreshHash: hash,
		DeviceName:  cleanDevice(in.DeviceName),
		Platform:    cleanDevice(in.Platform),
		ExpiresAt:   s.now().Add(s.refreshTTL),
	}
	if err := s.store.CreateSession(ctx, session); err != nil {
		return nil, err
	}
	s.putSession(session)

	access, accessExp, err := s.tokens.Issue(user.ID, user.Role, session.ID)
	if err != nil {
		_ = s.store.RevokeSession(ctx, session.ID)
		return nil, err
	}

	return &LoginResult{
		User:             user.Public(),
		AccessToken:      access,
		AccessExpiresAt:  accessExp,
		RefreshToken:     refresh,
		RefreshExpiresAt: session.ExpiresAt,
	}, nil
}

// RefreshInput es la petición de renovación.
type RefreshInput struct {
	RefreshToken string
	DeviceName   string
	Platform     string
}

// Refresh rota el refresh token y emite un access token nuevo.
func (s *Service) Refresh(ctx context.Context, in RefreshInput) (*LoginResult, error) {
	if strings.TrimSpace(in.RefreshToken) == "" {
		return nil, ErrSessionInvalid
	}
	hash := HashRefreshToken(in.RefreshToken)
	session, err := s.store.GetSessionByRefreshHash(ctx, hash)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, ErrSessionInvalid
		}
		return nil, err
	}
	if session.RevokedAt != nil || !s.now().Before(session.ExpiresAt) {
		return nil, ErrSessionInvalid
	}

	user, err := s.userByID(ctx, session.UserID)
	if err != nil || user.Disabled {
		_ = s.store.RevokeSession(ctx, session.ID)
		s.dropSession(session.ID)
		return nil, ErrSessionInvalid
	}

	refresh, newHash, err := NewRefreshToken()
	if err != nil {
		return nil, err
	}
	expiresAt := s.now().Add(s.refreshTTL)
	if err := s.store.RotateSession(ctx, session.ID, newHash, expiresAt, in.DeviceName, in.Platform); err != nil {
		if errors.Is(err, ErrSessionInvalid) {
			return nil, ErrSessionInvalid
		}
		return nil, err
	}
	s.dropSession(session.ID)

	access, accessExp, err := s.tokens.Issue(user.ID, user.Role, session.ID)
	if err != nil {
		return nil, err
	}

	return &LoginResult{
		User:             user.Public(),
		AccessToken:      access,
		AccessExpiresAt:  accessExp,
		RefreshToken:     refresh,
		RefreshExpiresAt: expiresAt,
	}, nil
}

// Logout revoca la sesión indicada.
func (s *Service) Logout(ctx context.Context, sessionID string) error {
	if sessionID == "" {
		return ErrSessionInvalid
	}
	if err := s.store.RevokeSession(ctx, sessionID); err != nil {
		return err
	}
	s.dropSession(sessionID)
	return nil
}

// User devuelve la vista pública de un usuario.
func (s *Service) User(ctx context.Context, id string) (PublicUser, error) {
	user, err := s.userByID(ctx, id)
	if err != nil {
		return PublicUser{}, err
	}
	return user.Public(), nil
}

// CreateUserResult incluye la contraseña temporal y el secreto TOTP, que solo
// se muestran una vez al crear la cuenta.
type CreateUserResult struct {
	User        PublicUser
	Password    string
	TOTPSecret  string
	TOTPURL     string
	GeneratedBy bool // true si la contraseña fue generada automáticamente
}

var usernameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{3,32}$`)

// CreateUser crea una cuenta. Si password viene vacía se genera una temporal.
// Los administradores reciben TOTP obligatorio en el mismo paso.
func (s *Service) CreateUser(ctx context.Context, username, password string, role Role) (*CreateUserResult, error) {
	username = strings.TrimSpace(username)
	if !usernameRe.MatchString(username) {
		return nil, ErrInvalidUsername
	}
	if !role.Valid() {
		return nil, ErrInvalidRole
	}

	generated := false
	if password == "" {
		var err error
		password, err = GeneratePassword()
		if err != nil {
			return nil, err
		}
		generated = true
	}
	if err := ValidatePassword(password); err != nil {
		return nil, err
	}

	hash, err := HashPassword(password)
	if err != nil {
		return nil, err
	}

	user := User{
		ID:           uuid.NewString(),
		Username:     username,
		PasswordHash: hash,
		Role:         role,
	}
	result := &CreateUserResult{Password: password, GeneratedBy: generated}

	if role == RoleAdmin {
		secret, url, err := GenerateTOTP("MusicApp", username)
		if err != nil {
			return nil, err
		}
		user.TOTPSecret = secret
		result.TOTPSecret = secret
		result.TOTPURL = url
	}

	if err := s.store.CreateUser(ctx, user); err != nil {
		return nil, err
	}
	result.User = user.Public()
	return result, nil
}

// AdminUpdateResult devuelve secretos nuevos si se generaron.
type AdminUpdateResult struct {
	User              PublicUser
	TemporaryPassword string
	PasswordWasReset  bool
	TOTPSecret        string
	TOTPURL           string
}

// UpdateUser aplica cambios administrativos. resetPassword genera una nueva
// contraseña temporal y la devuelve una sola vez.
func (s *Service) UpdateUser(ctx context.Context, id string, role *Role, disabled *bool, resetPassword bool) (*AdminUpdateResult, error) {
	if role != nil && !role.Valid() {
		return nil, ErrInvalidRole
	}
	update := UpdateUser{ID: id, Role: role, Disabled: disabled}
	result := &AdminUpdateResult{}

	// Promover a admin exige TOTP. Si aún no lo tiene, se genera en el acto.
	if role != nil && *role == RoleAdmin {
		user, err := s.store.GetUserByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if user.TOTPSecret == "" {
			secret, url, err := GenerateTOTP("MusicApp", user.Username)
			if err != nil {
				return nil, err
			}
			update.TOTPSecret = &secret
			result.TOTPSecret = secret
			result.TOTPURL = url
		}
	}

	if resetPassword {
		password, err := GeneratePassword()
		if err != nil {
			return nil, err
		}
		hash, err := HashPassword(password)
		if err != nil {
			return nil, err
		}
		update.PasswordHash = &hash
		result.TemporaryPassword = password
		result.PasswordWasReset = true
	}
	user, err := s.store.UpdateUser(ctx, update)
	if err != nil {
		s.dropUser(id)
		return nil, err
	}
	s.putUser(user)
	result.User = user.Public()
	return result, nil
}

// TOTPReset devuelve el secreto nuevo, que se muestra una sola vez.
type TOTPReset struct {
	User   PublicUser
	Secret string
	URL    string
}

// ResetTOTP vuelve a enrolar el segundo factor de un usuario. Sirve para
// recuperar una cuenta cuando se pierde el dispositivo.
func (s *Service) ResetTOTP(ctx context.Context, id string) (*TOTPReset, error) {
	user, err := s.store.GetUserByID(ctx, id)
	if err != nil {
		return nil, err
	}
	secret, url, err := GenerateTOTP("MusicApp", user.Username)
	if err != nil {
		return nil, err
	}
	updated, err := s.store.UpdateUser(ctx, UpdateUser{ID: id, TOTPSecret: &secret})
	if err != nil {
		s.dropUser(id)
		return nil, err
	}
	s.putUser(updated)
	return &TOTPReset{User: updated.Public(), Secret: secret, URL: url}, nil
}

// SetAvatar guarda o limpia la foto de perfil del usuario y devuelve su vista
// pública actualizada. Con sha vacío se elimina la foto.
func (s *Service) SetAvatar(ctx context.Context, userID, sha string) (PublicUser, error) {
	user, err := s.store.UpdateUser(ctx, UpdateUser{ID: userID, AvatarSHA: &sha})
	if err != nil {
		s.dropUser(userID)
		return PublicUser{}, err
	}
	s.putUser(user)
	return user.Public(), nil
}

// ListUsers devuelve todos los usuarios sin secretos.
func (s *Service) ListUsers(ctx context.Context) ([]PublicUser, error) {
	users, err := s.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PublicUser, len(users))
	for i, u := range users {
		out[i] = u.Public()
	}
	return out, nil
}

// ListUsersPage lista una página de usuarios ordenados por nombre. limit<=0
// devuelve todos desde offset (comportamiento equivalente a ListUsers).
func (s *Service) ListUsersPage(ctx context.Context, limit, offset int) ([]PublicUser, error) {
	var users []User
	var err error
	if paged, ok := s.store.(UserPageStore); ok && limit > 0 {
		users, err = paged.ListUsersPage(ctx, limit, offset)
	} else {
		users, err = s.store.ListUsers(ctx)
		if err == nil && (offset > 0 || limit > 0) {
			if offset >= len(users) {
				users = nil
			} else {
				users = users[offset:]
				if limit > 0 && limit < len(users) {
					users = users[:limit]
				}
			}
		}
	}
	if err != nil {
		return nil, err
	}
	out := make([]PublicUser, len(users))
	for i, u := range users {
		out[i] = u.Public()
	}
	return out, nil
}

// ListSessions devuelve las sesiones de un usuario (o todas si userID vacío).
func (s *Service) ListSessions(ctx context.Context, userID string) ([]Session, error) {
	return s.store.ListSessions(ctx, userID)
}

// ListSessionsPage lista una página de sesiones. limit<=0 equivale a ListSessions.
func (s *Service) ListSessionsPage(ctx context.Context, userID string, limit, offset int) ([]Session, error) {
	if paged, ok := s.store.(SessionPageStore); ok && limit > 0 {
		return paged.ListSessionsPage(ctx, userID, limit, offset)
	}
	sessions, err := s.store.ListSessions(ctx, userID)
	if err != nil {
		return nil, err
	}
	if offset >= len(sessions) {
		return []Session{}, nil
	}
	sessions = sessions[offset:]
	if limit > 0 && limit < len(sessions) {
		sessions = sessions[:limit]
	}
	return sessions, nil
}

// RevokeSession revoca una sesión concreta.
func (s *Service) RevokeSession(ctx context.Context, id string) error {
	if err := s.store.RevokeSession(ctx, id); err != nil {
		return err
	}
	s.dropSession(id)
	return nil
}

func cleanDevice(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

var (
	dummyOnce sync.Once
	dummyHash string
)

func verifyDummy(password string) {
	dummyOnce.Do(func() {
		dummyHash, _ = HashPassword("dummy-password-not-real")
	})
	if dummyHash != "" {
		_, _ = VerifyPassword(dummyHash, password)
	}
}

// String evita imprimir secretos si alguien hace fmt de una sesión.
func (s Session) String() string {
	return fmt.Sprintf("session{id:%s user:%s device:%q}", s.ID, s.UserID, s.DeviceName)
}
