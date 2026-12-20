package auth

import (
	"context"
	"testing"
	"time"
)

type countingStore struct {
	user       User
	session    Session
	users      []User
	sessions   []Session
	userGets   int
	sessionGet int
	revokes    int
}

func (s *countingStore) GetUserByUsername(context.Context, string) (User, error) {
	return s.user, nil
}

func (s *countingStore) GetUserByID(context.Context, string) (User, error) {
	s.userGets++
	return s.user, nil
}

func (s *countingStore) CreateUser(context.Context, User) error { return nil }

func (s *countingStore) ListUsers(context.Context) ([]User, error) {
	if len(s.users) > 0 {
		return s.users, nil
	}
	return []User{s.user}, nil
}

func (s *countingStore) UpdateUser(_ context.Context, u UpdateUser) (User, error) {
	if u.Disabled != nil {
		s.user.Disabled = *u.Disabled
	}
	if u.Role != nil {
		s.user.Role = *u.Role
	}
	return s.user, nil
}

func (s *countingStore) CreateSession(context.Context, Session) error { return nil }

func (s *countingStore) GetSessionByRefreshHash(context.Context, []byte) (Session, error) {
	return s.session, nil
}

func (s *countingStore) RotateSession(context.Context, string, []byte, time.Time, string, string) error {
	return nil
}

func (s *countingStore) RevokeSession(context.Context, string) error {
	s.revokes++
	now := time.Now()
	s.session.RevokedAt = &now
	return nil
}

func (s *countingStore) ListSessions(context.Context, string) ([]Session, error) {
	if len(s.sessions) > 0 {
		return s.sessions, nil
	}
	return []Session{s.session}, nil
}

func (s *countingStore) GetSessionByID(context.Context, string) (Session, error) {
	s.sessionGet++
	if s.session.ID == "" {
		return Session{}, ErrNotFound
	}
	return s.session, nil
}

func newCacheTestService(store *countingStore, now *time.Time) *Service {
	tokens := NewTokenManager("secreto-de-prueba-suficientemente-largo", "test", time.Minute)
	svc := NewService(store, tokens, time.Hour)
	svc.now = func() time.Time { return *now }
	return svc
}

func cacheFixture(now time.Time) (*countingStore, *time.Time) {
	store := &countingStore{
		user: User{ID: "u1", Username: "ana", Role: RoleListener},
		session: Session{
			ID: "s1", UserID: "u1", ExpiresAt: now.Add(time.Hour),
		},
	}
	t := now
	return store, &t
}

func TestValidateSessionCachesLookupAndRevocationDropsIt(t *testing.T) {
	ctx := context.Background()
	store, now := cacheFixture(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	svc := newCacheTestService(store, now)

	if !svc.ValidateSession(ctx, "s1", "u1") {
		t.Fatal("sesión activa rechazada")
	}
	if !svc.ValidateSession(ctx, "s1", "u1") {
		t.Fatal("sesión activa cacheada rechazada")
	}
	if store.sessionGet != 1 {
		t.Fatalf("consultas a la sesión = %d, esperaba 1", store.sessionGet)
	}
	if svc.ValidateSession(ctx, "s1", "otro") {
		t.Fatal("la sesión se aceptó para otro usuario")
	}

	if err := svc.RevokeSession(ctx, "s1"); err != nil {
		t.Fatal(err)
	}
	if svc.ValidateSession(ctx, "s1", "u1") {
		t.Fatal("la sesión revocada siguió válida")
	}
	if store.sessionGet != 2 {
		t.Fatalf("tras revocar, consultas = %d, esperaba 2", store.sessionGet)
	}
}

func TestSessionCacheBoundedByTTLAndDisable(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	store, now := cacheFixture(start)
	svc := newCacheTestService(store, now)

	if !svc.ValidateSession(ctx, "s1", "u1") {
		t.Fatal("sesión activa rechazada")
	}
	// Otra réplica revoca directamente en DB; la caché local lo tolera hasta TTL.
	revoked := start
	store.session.RevokedAt = &revoked
	if !svc.ValidateSession(ctx, "s1", "u1") {
		t.Fatal("la caché debía seguir sirviendo dentro del TTL")
	}
	*now = start.Add(6 * time.Second) // sessionTTL por defecto = 5s
	if svc.ValidateSession(ctx, "s1", "u1") {
		t.Fatal("pasado el TTL debía releer y rechazar la sesión revocada")
	}
	if store.sessionGet != 2 {
		t.Fatalf("consultas = %d, esperaba 2", store.sessionGet)
	}

	svc.SetCacheTTL(10*time.Second, 0)
	before := store.sessionGet
	_ = svc.ValidateSession(ctx, "s1", "u1")
	_ = svc.ValidateSession(ctx, "s1", "u1")
	if store.sessionGet != before+2 {
		t.Fatalf("con caché desactivada consultas = %d, esperaba %d", store.sessionGet, before+2)
	}

	expired := start.Add(-time.Hour)
	store.session.RevokedAt = nil
	store.session.ExpiresAt = expired
	if svc.ValidateSession(ctx, "s1", "u1") {
		t.Fatal("sesión expirada aceptada")
	}
}

func TestListUsersAndSessionsPageFallback(t *testing.T) {
	ctx := context.Background()
	store, now := cacheFixture(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	store.users = []User{
		{ID: "u1", Username: "ana", Role: RoleListener},
		{ID: "u2", Username: "beto", Role: RoleListener},
		{ID: "u3", Username: "carla", Role: RoleListener},
	}
	store.sessions = []Session{
		{ID: "s1", UserID: "u1", ExpiresAt: now.Add(time.Hour)},
		{ID: "s2", UserID: "u1", ExpiresAt: now.Add(time.Hour)},
		{ID: "s3", UserID: "u1", ExpiresAt: now.Add(time.Hour)},
	}
	svc := newCacheTestService(store, now)

	page, err := svc.ListUsersPage(ctx, 2, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 || page[0].Username != "beto" || page[1].Username != "carla" {
		t.Fatalf("página de usuarios = %+v", page)
	}
	empty, err := svc.ListUsersPage(ctx, 2, 10)
	if err != nil || len(empty) != 0 {
		t.Fatalf("página fuera de rango = %+v, %v", empty, err)
	}
	all, err := svc.ListUsersPage(ctx, 0, 0)
	if err != nil || len(all) != 3 {
		t.Fatalf("todos los usuarios = %+v, %v", all, err)
	}

	sessions, err := svc.ListSessionsPage(ctx, "u1", 1, 1)
	if err != nil || len(sessions) != 1 || sessions[0].ID != "s2" {
		t.Fatalf("página de sesiones = %+v, %v", sessions, err)
	}
}

func TestUserCacheServesAndUpdateRefreshes(t *testing.T) {
	ctx := context.Background()
	store, now := cacheFixture(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC))
	svc := newCacheTestService(store, now)

	u, err := svc.User(ctx, "u1")
	if err != nil || u.Username != "ana" {
		t.Fatalf("User = %+v, %v", u, err)
	}
	if _, err := svc.User(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	if store.userGets != 1 {
		t.Fatalf("lecturas de usuario = %d, esperaba 1", store.userGets)
	}

	disabled := true
	if _, err := svc.UpdateUser(ctx, "u1", nil, &disabled, false); err != nil {
		t.Fatal(err)
	}
	u, err = svc.User(ctx, "u1")
	if err != nil || !u.Disabled {
		t.Fatalf("usuario tras desactivar = %+v, %v", u, err)
	}
	if store.userGets != 1 {
		t.Fatalf("UpdateUser debía refrescar la caché; lecturas = %d", store.userGets)
	}

	*now = now.Add(11 * time.Second) // userTTL por defecto = 10s
	if _, err := svc.User(ctx, "u1"); err != nil {
		t.Fatal(err)
	}
	if store.userGets != 2 {
		t.Fatalf("tras expirar el TTL, lecturas = %d, esperaba 2", store.userGets)
	}

	store.session.ID = ""
	if svc.ValidateSession(ctx, "s1", "u1") {
		t.Fatal("sesión inexistente aceptada")
	}
}
