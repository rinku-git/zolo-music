package auth_test

import (
	"testing"
	"time"

	"github.com/pquerna/otp/totp"

	"github.com/fredyaranmx/musicapp/internal/auth"
)

func TestAccessTokenRoundTrip(t *testing.T) {
	tm := auth.NewTokenManager("un-secreto-de-prueba-suficientemente-largo", "musicapp-test", 15*time.Minute)
	raw, exp, err := tm.Issue("user-1", auth.RoleListener, "session-1")
	if err != nil {
		t.Fatal(err)
	}
	if time.Until(exp) <= 0 {
		t.Fatal("expiración en el pasado")
	}
	claims, err := tm.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "user-1" || claims.Role != auth.RoleListener || claims.SessionID != "session-1" {
		t.Fatalf("claims = %+v", claims)
	}
}

func TestAccessTokenRejectsWrongSecret(t *testing.T) {
	a := auth.NewTokenManager("secreto-a", "musicapp-test", time.Minute)
	b := auth.NewTokenManager("secreto-b", "musicapp-test", time.Minute)
	raw, _, err := a.Issue("u", auth.RoleAdmin, "s")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Parse(raw); err == nil {
		t.Fatal("token aceptado con otro secreto")
	}
}

func TestExpiredAccessToken(t *testing.T) {
	tm := auth.NewTokenManager("secreto", "musicapp-test", -time.Minute)
	raw, _, err := tm.Issue("u", auth.RoleListener, "s")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tm.Parse(raw); err == nil {
		t.Fatal("token expirado aceptado")
	}
}

func TestRefreshTokenHash(t *testing.T) {
	a, ha, err := auth.NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	b, hb, err := auth.NewRefreshToken()
	if err != nil {
		t.Fatal(err)
	}
	if a == b || string(ha) == string(hb) {
		t.Fatal("tokens repetidos")
	}
	if string(auth.HashRefreshToken(a)) != string(ha) {
		t.Fatal("hash inconsistente")
	}
	if len(ha) != 32 {
		t.Fatalf("hash = %d bytes", len(ha))
	}
}

func TestTOTP(t *testing.T) {
	secret, url, err := auth.GenerateTOTP("MusicApp", "ana")
	if err != nil {
		t.Fatal(err)
	}
	if secret == "" || url == "" {
		t.Fatal("TOTP vacío")
	}
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !auth.ValidateTOTP(secret, code, time.Now()) {
		t.Fatal("código válido rechazado")
	}
	if auth.ValidateTOTP(secret, "000000", time.Now()) {
		t.Fatal("código inválido aceptado")
	}
}
