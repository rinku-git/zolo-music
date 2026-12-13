package auth_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/fredyaranmx/musicapp/internal/auth"
)

type fakeStore struct {
	users    map[string]auth.User    // id -> user
	sessions map[string]auth.Session // id -> session
	refresh  map[string]string       // hash -> session id
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		users:    map[string]auth.User{},
		sessions: map[string]auth.Session{},
		refresh:  map[string]string{},
	}
}

func (f *fakeStore) GetUserByUsername(_ context.Context, username string) (auth.User, error) {
	for _, u := range f.users {
		if strings.EqualFold(u.Username, username) {
			return u, nil
		}
	}
	return auth.User{}, auth.ErrNotFound
}

func (f *fakeStore) GetUserByID(_ context.Context, id string) (auth.User, error) {
	u, ok := f.users[id]
	if !ok {
		return auth.User{}, auth.ErrNotFound
	}
	return u, nil
}

func (f *fakeStore) CreateUser(_ context.Context, user auth.User) error {
	for _, u := range f.users {
		if strings.EqualFold(u.Username, user.Username) {
			return auth.ErrUsernameTaken
		}
	}
	if user.CreatedAt.IsZero() {
		user.CreatedAt = time.Now()
	}
	f.users[user.ID] = user
	return nil
}

func (f *fakeStore) ListUsers(context.Context) ([]auth.User, error) {
	out := make([]auth.User, 0, len(f.users))
	for _, u := range f.users {
		out = append(out, u)
	}
	return out, nil
}

func (f *fakeStore) UpdateUser(_ context.Context, update auth.UpdateUser) (auth.User, error) {
	u, ok := f.users[update.ID]
	if !ok {
		return auth.User{}, auth.ErrNotFound
	}
	if update.Role != nil {
		u.Role = *update.Role
	}
	if update.Disabled != nil {
		u.Disabled = *update.Disabled
	}
	if update.PasswordHash != nil {
		u.PasswordHash = *update.PasswordHash
	}
	if update.TOTPSecret != nil {
		u.TOTPSecret = *update.TOTPSecret
	}
	f.users[u.ID] = u
	return u, nil
}

func (f *fakeStore) CreateSession(_ context.Context, session auth.Session) error {
	session.CreatedAt = time.Now()
	session.LastSeen = session.CreatedAt
	f.sessions[session.ID] = session
	f.refresh[string(session.RefreshHash)] = session.ID
	return nil
}

func (f *fakeStore) GetSessionByRefreshHash(_ context.Context, hash []byte) (auth.Session, error) {
	id, ok := f.refresh[string(hash)]
	if !ok {
		return auth.Session{}, auth.ErrNotFound
	}
	return f.sessions[id], nil
}

func (f *fakeStore) RotateSession(_ context.Context, id string, hash []byte, expires time.Time, _, _ string) error {
	s, ok := f.sessions[id]
	if !ok || s.RevokedAt != nil {
		return auth.ErrSessionInvalid
	}
	delete(f.refresh, string(s.RefreshHash))
	s.RefreshHash = hash
	s.ExpiresAt = expires
	s.LastSeen = time.Now()
	f.sessions[id] = s
	f.refresh[string(hash)] = id
	return nil
}

func (f *fakeStore) RevokeSession(_ context.Context, id string) error {
	s, ok := f.sessions[id]
	if !ok {
		return auth.ErrNotFound
	}
	now := time.Now()
	s.RevokedAt = &now
	f.sessions[id] = s
	return nil
}

func (f *fakeStore) ListSessions(_ context.Context, userID string) ([]auth.Session, error) {
	out := make([]auth.Session, 0, len(f.sessions))
	for _, s := range f.sessions {
		if userID == "" || s.UserID == userID {
			out = append(out, s)
		}
	}
	return out, nil
}

func newTestService() (*auth.Service, *fakeStore) {
	store := newFakeStore()
	tokens := auth.NewTokenManager("secreto-de-prueba-suficientemente-largo", "musicapp-test", 15*time.Minute)
	return auth.NewService(store, tokens, 24*time.Hour), store
}

func TestCreateUserAndLoginListener(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService()

	created, err := service.CreateUser(ctx, "ana", "contraseña-larga-123", auth.RoleListener)
	if err != nil {
		t.Fatal(err)
	}
	if created.User.Role != auth.RoleListener || created.User.TOTPEnabled {
		t.Fatalf("usuario = %+v", created.User)
	}

	result, err := service.Login(ctx, auth.LoginInput{
		Username: "ANA", Password: "contraseña-larga-123", DeviceName: "Pixel",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.AccessToken == "" || result.RefreshToken == "" {
		t.Fatal("tokens vacíos")
	}
	if result.User.ID != created.User.ID {
		t.Fatalf("usuario = %+v", result.User)
	}
}

func TestLoginRejectsWrongPassword(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService()
	if _, err := service.CreateUser(ctx, "ana", "contraseña-larga-123", auth.RoleListener); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Login(ctx, auth.LoginInput{Username: "ana", Password: "incorrecta"}); err != auth.ErrInvalidCredentials {
		t.Fatalf("error = %v", err)
	}
}

func TestAdminRequiresTOTP(t *testing.T) {
	ctx := context.Background()
	service, store := newTestService()
	created, err := service.CreateUser(ctx, "root", "contraseña-larga-123", auth.RoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	if created.TOTPSecret == "" || created.TOTPURL == "" {
		t.Fatal("admin sin TOTP")
	}

	if _, err := service.Login(ctx, auth.LoginInput{Username: "root", Password: "contraseña-larga-123"}); err != auth.ErrTOTPRequired {
		t.Fatalf("error = %v", err)
	}
	if _, err := service.Login(ctx, auth.LoginInput{Username: "root", Password: "contraseña-larga-123", TOTPCode: "000000"}); err != auth.ErrTOTPInvalid {
		// 000000 tiene 1/1M de ser válido; si ocurre, el test es tan improbable
		// que no merece complicar el código.
		t.Fatalf("error = %v", err)
	}

	code, err := totp.GenerateCode(created.TOTPSecret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Login(ctx, auth.LoginInput{Username: "root", Password: "contraseña-larga-123", TOTPCode: code}); err != nil {
		t.Fatal(err)
	}

	// Un admin sin secreto no puede entrar.
	user := store.users[created.User.ID]
	user.TOTPSecret = ""
	store.users[user.ID] = user
	if _, err := service.Login(ctx, auth.LoginInput{Username: "root", Password: "contraseña-larga-123"}); err != auth.ErrTOTPNotConfigured {
		t.Fatalf("error = %v", err)
	}
}

func TestRefreshRotatesAndRejectsReuse(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService()
	if _, err := service.CreateUser(ctx, "ana", "contraseña-larga-123", auth.RoleListener); err != nil {
		t.Fatal(err)
	}
	login, err := service.Login(ctx, auth.LoginInput{Username: "ana", Password: "contraseña-larga-123"})
	if err != nil {
		t.Fatal(err)
	}
	refreshed, err := service.Refresh(ctx, auth.RefreshInput{RefreshToken: login.RefreshToken})
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.RefreshToken == login.RefreshToken {
		t.Fatal("refresh token no rotó")
	}
	if _, err := service.Refresh(ctx, auth.RefreshInput{RefreshToken: login.RefreshToken}); err != auth.ErrSessionInvalid {
		t.Fatalf("token reutilizado: %v", err)
	}
	if _, err := service.Refresh(ctx, auth.RefreshInput{RefreshToken: refreshed.RefreshToken}); err != nil {
		t.Fatal(err)
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService()
	if _, err := service.CreateUser(ctx, "ana", "contraseña-larga-123", auth.RoleListener); err != nil {
		t.Fatal(err)
	}
	login, err := service.Login(ctx, auth.LoginInput{Username: "ana", Password: "contraseña-larga-123"})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := auth.NewTokenManager("secreto-de-prueba-suficientemente-largo", "musicapp-test", 15*time.Minute).Parse(login.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Logout(ctx, claims.SessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Refresh(ctx, auth.RefreshInput{RefreshToken: login.RefreshToken}); err != auth.ErrSessionInvalid {
		t.Fatalf("sesión revocada permitió refresh: %v", err)
	}
}

func TestCreateUserValidation(t *testing.T) {
	ctx := context.Background()
	service, _ := newTestService()
	if _, err := service.CreateUser(ctx, "a", "contraseña-larga-123", auth.RoleListener); err != auth.ErrInvalidUsername {
		t.Fatalf("usuario corto: %v", err)
	}
	if _, err := service.CreateUser(ctx, "ana", "corta", auth.RoleListener); err != auth.ErrWeakPassword {
		t.Fatalf("contraseña débil: %v", err)
	}
	if _, err := service.CreateUser(ctx, "ana", "contraseña-larga-123", auth.Role("super")); err != auth.ErrInvalidRole {
		t.Fatalf("rol inválido: %v", err)
	}
	if _, err := service.CreateUser(ctx, "ana", "contraseña-larga-123", auth.RoleListener); err != nil {
		t.Fatal(err)
	}
	if _, err := service.CreateUser(ctx, "ANA", "contraseña-larga-123", auth.RoleListener); err != auth.ErrUsernameTaken {
		t.Fatalf("usuario duplicado: %v", err)
	}
}
