// Package config carga la configuración desde variables de entorno.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config contiene toda la configuración del backend.
type Config struct {
	Env           string
	HTTPAddr      string
	PublicBaseURL string
	CORSOrigins   []string

	DatabaseURL string

	B2Endpoint     string
	B2Region       string
	B2Bucket       string
	B2KeyID        string
	B2AppKey       string
	B2UsePathStyle bool
	CDNBaseURL     string

	JWTSecret  string
	JWTIssuer  string
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

// Load lee la configuración del entorno aplicando valores por defecto de
// desarrollo.
func Load() Config {
	loadDotEnv(".env")
	return Config{
		Env:           getenv("MUSICAPP_ENV", "development"),
		HTTPAddr:      getenv("MUSICAPP_HTTP_ADDR", defaultHTTPAddr()),
		PublicBaseURL: getenv("MUSICAPP_PUBLIC_BASE_URL", "http://localhost:8080"),
		CORSOrigins:   csvEnv("MUSICAPP_CORS_ORIGINS", []string{"http://localhost:5173", "http://localhost:5174"}),

		DatabaseURL: getenv("MUSICAPP_DATABASE_URL",
			"postgres://musicapp:musicapp@localhost:5432/musicapp?sslmode=disable"),

		B2Endpoint:     getenv("MUSICAPP_B2_ENDPOINT", "http://localhost:9000"),
		B2Region:       getenv("MUSICAPP_B2_REGION", "us-east-1"),
		B2Bucket:       getenv("MUSICAPP_B2_BUCKET", "musicapp"),
		B2KeyID:        getenv("MUSICAPP_B2_KEY_ID", ""),
		B2AppKey:       getenv("MUSICAPP_B2_APP_KEY", ""),
		B2UsePathStyle: boolEnv("MUSICAPP_B2_PATH_STYLE", true),
		CDNBaseURL:     getenv("MUSICAPP_CDN_BASE_URL", ""),

		JWTSecret:  getenv("MUSICAPP_JWT_SECRET", "dev-insecure-secret"),
		JWTIssuer:  getenv("MUSICAPP_JWT_ISSUER", "musicapp"),
		AccessTTL:  durationEnv("MUSICAPP_ACCESS_TTL_MINUTES", 15*time.Minute),
		RefreshTTL: durationEnv("MUSICAPP_REFRESH_TTL_DAYS", 60*24*time.Hour),
	}
}

// Validate comprueba que la configuración mínima sea coherente. En producción
// exige secretos reales para evitar arrancar con valores de desarrollo.
func (c Config) Validate() error {
	if strings.TrimSpace(c.DatabaseURL) == "" {
		return errors.New("MUSICAPP_DATABASE_URL es obligatoria")
	}
	if strings.TrimSpace(c.JWTSecret) == "" {
		return errors.New("MUSICAPP_JWT_SECRET es obligatoria")
	}
	if c.AccessTTL <= 0 || c.RefreshTTL <= 0 {
		return errors.New("los TTL de acceso y refresh deben ser positivos")
	}
	if c.RefreshTTL <= c.AccessTTL {
		return errors.New("MUSICAPP_REFRESH_TTL_DAYS debe ser mayor que MUSICAPP_ACCESS_TTL_MINUTES")
	}
	if c.Env == "production" {
		if c.JWTSecret == "dev-insecure-secret" || len(c.JWTSecret) < 32 {
			return errors.New("MUSICAPP_JWT_SECRET debe tener al menos 32 caracteres en producción")
		}
		if c.B2KeyID == "" || c.B2AppKey == "" {
			return errors.New("MUSICAPP_B2_KEY_ID y MUSICAPP_B2_APP_KEY son obligatorias en producción")
		}
		if !strings.HasPrefix(c.PublicBaseURL, "https://") {
			return errors.New("MUSICAPP_PUBLIC_BASE_URL debe usar https en producción")
		}
	}
	return nil
}

// defaultHTTPAddr respeta el puerto que inyectan PaaS como Render o Railway.
func defaultHTTPAddr() string {
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		return ":" + port
	}
	return ":8080"
}

// loadDotEnv carga .env en desarrollo sin pisar variables ya definidas. En
// producción las variables vienen del entorno del proceso y este archivo no
// existe.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if key == "" {
			continue
		}
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') ||
				(value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, value)
		}
	}
}

func getenv(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func csvEnv(key string, def []string) []string {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return def
	}
	return out
}

func boolEnv(key string, def bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func durationEnv(key string, def time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	switch key {
	case "MUSICAPP_ACCESS_TTL_MINUTES":
		if n, err := strconv.Atoi(v); err == nil {
			return time.Duration(n) * time.Minute
		}
	case "MUSICAPP_REFRESH_TTL_DAYS":
		if n, err := strconv.Atoi(v); err == nil {
			return time.Duration(n) * 24 * time.Hour
		}
	}
	return def
}

// String devuelve una descripción segura para logs (sin secretos).
func (c Config) String() string {
	return fmt.Sprintf("env=%s addr=%s bucket=%s", c.Env, c.HTTPAddr, c.B2Bucket)
}
