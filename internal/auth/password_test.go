package auth_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/fredyaranmx/musicapp/internal/auth"
)

func TestPasswordRoundTrip(t *testing.T) {
	hash, err := auth.HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("hash inesperado: %s", hash)
	}
	ok, err := auth.VerifyPassword(hash, "correct horse battery staple")
	if err != nil || !ok {
		t.Fatalf("verificación correcta falló: ok=%v err=%v", ok, err)
	}
	ok, err = auth.VerifyPassword(hash, "otra cosa")
	if err != nil || ok {
		t.Fatalf("contraseña incorrecta aceptada: ok=%v err=%v", ok, err)
	}
}

func TestPasswordSaltsDiffer(t *testing.T) {
	a, err := auth.HashPassword("misma contraseña larga")
	if err != nil {
		t.Fatal(err)
	}
	b, err := auth.HashPassword("misma contraseña larga")
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("dos hashes iguales: falta sal aleatoria")
	}
}

func TestPasswordMalformedHash(t *testing.T) {
	if _, err := auth.VerifyPassword("no-es-un-hash", "x"); !errors.Is(err, auth.ErrPasswordHash) {
		t.Fatalf("error = %v", err)
	}
}

func TestValidatePassword(t *testing.T) {
	if err := auth.ValidatePassword("corta"); !errors.Is(err, auth.ErrWeakPassword) {
		t.Fatalf("error = %v", err)
	}
	if err := auth.ValidatePassword("una frase suficientemente larga"); err != nil {
		t.Fatal(err)
	}
	if p, err := auth.GeneratePassword(); err != nil || len(p) != 20 {
		t.Fatalf("password generada = %q, err=%v", p, err)
	}
}
