package config

import (
	"strings"
	"testing"
	"time"
)

func validConfig() Config {
	return Config{
		Env:           "development",
		DatabaseURL:   "postgres://localhost/db",
		JWTSecret:     "dev-insecure-secret",
		AccessTTL:     15 * time.Minute,
		RefreshTTL:    24 * time.Hour,
		B2KeyID:       "key",
		B2AppKey:      "secret",
		PublicBaseURL: "http://localhost:8080",
	}
}

func TestValidateDevelopment(t *testing.T) {
	if err := validConfig().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateProductionRequiresStrongSecret(t *testing.T) {
	c := validConfig()
	c.Env = "production"
	c.PublicBaseURL = "https://music.example.com"
	if err := c.Validate(); err == nil || !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("error = %v", err)
	}
	c.JWTSecret = strings.Repeat("x", 32)
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c.PublicBaseURL = "http://music.example.com"
	if err := c.Validate(); err == nil {
		t.Fatal("producción aceptó http")
	}
}

func TestValidateTTLs(t *testing.T) {
	c := validConfig()
	c.RefreshTTL = c.AccessTTL
	if err := c.Validate(); err == nil {
		t.Fatal("refresh <= access aceptado")
	}
}

func TestDefaultHTTPAddrHonorsPORT(t *testing.T) {
	t.Setenv("PORT", "10000")
	if got := defaultHTTPAddr(); got != ":10000" {
		t.Fatalf("defaultHTTPAddr = %q", got)
	}
	t.Setenv("PORT", "")
	if got := defaultHTTPAddr(); got != ":8080" {
		t.Fatalf("defaultHTTPAddr sin PORT = %q", got)
	}
}
