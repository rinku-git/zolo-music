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

// Valores por defecto de las opciones de escalabilidad. Se exponen como
// métodos para que una Config construida a mano (tests) conserve el
// comportamiento seguro sin obligar a rellenar todos los campos.
const (
	DefaultDBMaxConns               = 10
	DefaultDBMinConns               = 1
	DefaultDBMaxConnIdle            = 5 * time.Minute
	DefaultDBMaxConnLifetime        = time.Hour
	DefaultDBStatementTimeout       = 5 * time.Second
	DefaultDBQueryExecMode          = "exec"
	DefaultReadyCacheTTL            = 5 * time.Second
	DefaultMaxBodyBytes       int64 = 2 << 20
	DefaultArgon2Concurrency        = 2
)

// Config contiene toda la configuración del backend.
type Config struct {
	Env           string
	HTTPAddr      string
	PublicBaseURL string
	CORSOrigins   []string

	DatabaseURL string
	// Pool de PostgreSQL. Cero significa usar el valor por defecto.
	DBMaxConns         int
	DBMinConns         int
	DBMaxConnIdleTime  time.Duration
	DBMaxConnLifetime  time.Duration
	DBStatementTimeout time.Duration
	// DBQueryExecMode controla cómo pgx prepara sentencias:
	// exec (compatible con PgBouncer en transaction pooling), simple_protocol,
	// cache_statement, cache_describe o describe_exec.
	DBQueryExecMode string

	// RedisURL activa el rate limit distribuido. Vacío usa memoria local.
	RedisURL string

	// TrustedProxies son IPs o CIDR de proxies de confianza cuyas cabeceras
	// X-Forwarded-For / Fly-Client-IP se aceptan para resolver la IP cliente.
	TrustedProxies []string

	ReadyCacheTTL      time.Duration
	AccessLogDisabled  bool
	MaxBodyBytes       int64
	Argon2Concurrency  int
	MetricsEnabled     bool
	MetricsToken       string
	PprofEnabled       bool
	PprofToken         string
	WorkerMetricsAddr  string
	ReconcileInterval  time.Duration
	RetentionDays      int
	PartitionAheadDays int
	StatsCacheTTL      time.Duration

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
		CORSOrigins:   csvEnv("MUSICAPP_CORS_ORIGINS", []string{"http://localhost:5173"}),

		DatabaseURL: getenv("MUSICAPP_DATABASE_URL",
			"postgres://musicapp:musicapp@localhost:5432/musicapp?sslmode=disable"),

		DBMaxConns:         intEnv("MUSICAPP_DB_MAX_CONNS", DefaultDBMaxConns),
		DBMinConns:         intEnv("MUSICAPP_DB_MIN_CONNS", DefaultDBMinConns),
		DBMaxConnIdleTime:  durationUnitEnv("MUSICAPP_DB_MAX_CONN_IDLE_SECONDS", DefaultDBMaxConnIdle),
		DBMaxConnLifetime:  durationUnitEnv("MUSICAPP_DB_MAX_CONN_LIFETIME_SECONDS", DefaultDBMaxConnLifetime),
		DBStatementTimeout: durationUnitEnv("MUSICAPP_DB_STATEMENT_TIMEOUT_MS", DefaultDBStatementTimeout),
		DBQueryExecMode:    getenv("MUSICAPP_DB_QUERY_EXEC_MODE", DefaultDBQueryExecMode),

		RedisURL:       getenv("MUSICAPP_REDIS_URL", ""),
		TrustedProxies: csvEnv("MUSICAPP_TRUSTED_PROXIES", nil),

		ReadyCacheTTL:     durationUnitEnv("MUSICAPP_READYZ_CACHE_SECONDS", DefaultReadyCacheTTL),
		AccessLogDisabled: !boolEnv("MUSICAPP_ACCESS_LOG", true),
		MaxBodyBytes:      int64Env("MUSICAPP_MAX_BODY_BYTES", DefaultMaxBodyBytes),
		Argon2Concurrency: intEnv("MUSICAPP_ARGON2_CONCURRENCY", DefaultArgon2Concurrency),
		MetricsEnabled:    boolEnv("MUSICAPP_METRICS_ENABLED", true),
		MetricsToken:      getenv("MUSICAPP_METRICS_TOKEN", ""),
		PprofEnabled:      boolEnv("MUSICAPP_PPROF_ENABLED", false),
		PprofToken:        getenv("MUSICAPP_PPROF_TOKEN", ""),
		WorkerMetricsAddr: getenv("MUSICAPP_WORKER_METRICS_ADDR", defaultWorkerMetricsAddr()),
		// 60 minutos por defecto. Se conserva la variable histórica del worker.
		ReconcileInterval:  durationUnitEnv("MUSICAPP_RECONCILE_INTERVAL_MINUTES", 60*time.Minute),
		RetentionDays:      intEnv("MUSICAPP_HISTORY_RETENTION_DAYS", 365),
		PartitionAheadDays: intEnv("MUSICAPP_HISTORY_PARTITION_AHEAD_DAYS", 62),
		StatsCacheTTL:      durationUnitEnv("MUSICAPP_STATS_CACHE_SECONDS", 15*time.Second),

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
	if c.DBMaxConns > 0 && c.DBMinConns > 0 && c.DBMinConns > c.DBMaxConns {
		return errors.New("MUSICAPP_DB_MIN_CONNS no puede superar MUSICAPP_DB_MAX_CONNS")
	}
	if _, err := ParseQueryExecMode(c.DBQueryExecMode); err != nil {
		return err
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

// ParseQueryExecMode traduce el nombre configurado a los modos de pgx.
// El valor vacío se considera el modo por defecto (compatible con PgBouncer).
func ParseQueryExecMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode == "" {
		return DefaultDBQueryExecMode, nil
	}
	switch mode {
	case "exec", "simple_protocol", "cache_statement", "cache_describe", "describe_exec":
		return mode, nil
	default:
		return "", fmt.Errorf("MUSICAPP_DB_QUERY_EXEC_MODE inválido: %q", raw)
	}
}

// EffectiveDBMaxConns devuelve el tamaño máximo del pool.
func (c Config) EffectiveDBMaxConns() int { return positiveInt(c.DBMaxConns, DefaultDBMaxConns) }

// EffectiveDBMinConns devuelve el tamaño mínimo del pool.
func (c Config) EffectiveDBMinConns() int {
	n := c.DBMinConns
	if n < 0 {
		n = 0
	}
	if n == 0 {
		return DefaultDBMinConns
	}
	return n
}

// EffectiveDBMaxConnIdleTime devuelve el tiempo máximo de inactividad.
func (c Config) EffectiveDBMaxConnIdleTime() time.Duration {
	return positiveDuration(c.DBMaxConnIdleTime, DefaultDBMaxConnIdle)
}

// EffectiveDBMaxConnLifetime devuelve la vida máxima de una conexión.
func (c Config) EffectiveDBMaxConnLifetime() time.Duration {
	return positiveDuration(c.DBMaxConnLifetime, DefaultDBMaxConnLifetime)
}

// EffectiveDBStatementTimeout devuelve el statement_timeout de sesión.
func (c Config) EffectiveDBStatementTimeout() time.Duration {
	return positiveDuration(c.DBStatementTimeout, DefaultDBStatementTimeout)
}

// EffectiveDBQueryExecMode devuelve el modo normalizado o el defecto.
func (c Config) EffectiveDBQueryExecMode() string {
	mode, err := ParseQueryExecMode(c.DBQueryExecMode)
	if err != nil {
		return DefaultDBQueryExecMode
	}
	return mode
}

// EffectiveReadyCacheTTL devuelve el TTL de caché de /readyz.
func (c Config) EffectiveReadyCacheTTL() time.Duration {
	if c.ReadyCacheTTL < 0 {
		return 0
	}
	if c.ReadyCacheTTL == 0 {
		return DefaultReadyCacheTTL
	}
	return c.ReadyCacheTTL
}

// EffectiveMaxBodyBytes limita los cuerpos JSON de la API.
func (c Config) EffectiveMaxBodyBytes() int64 {
	if c.MaxBodyBytes <= 0 {
		return DefaultMaxBodyBytes
	}
	return c.MaxBodyBytes
}

// EffectiveArgon2Concurrency limita los hashes Argon2id simultáneos.
func (c Config) EffectiveArgon2Concurrency() int {
	return positiveInt(c.Argon2Concurrency, DefaultArgon2Concurrency)
}

// EffectiveReconcileInterval devuelve el intervalo del worker.
func (c Config) EffectiveReconcileInterval() time.Duration {
	return positiveDuration(c.ReconcileInterval, 60*time.Minute)
}

// EffectiveRetentionDays devuelve cuántos días de historial se conservan.
func (c Config) EffectiveRetentionDays() int {
	return positiveInt(c.RetentionDays, 365)
}

// EffectivePartitionAheadDays devuelve cuántas particiones futuras se crean.
func (c Config) EffectivePartitionAheadDays() int {
	return positiveInt(c.PartitionAheadDays, 62)
}

// EffectiveStatsCacheTTL devuelve el TTL de las estadisticas del panel admin.
func (c Config) EffectiveStatsCacheTTL() time.Duration {
	if c.StatsCacheTTL < 0 {
		return 0
	}
	if c.StatsCacheTTL == 0 {
		return 15 * time.Second
	}
	return c.StatsCacheTTL
}

func positiveInt(v, def int) int {
	if v <= 0 {
		return def
	}
	return v
}

func positiveDuration(v, def time.Duration) time.Duration {
	if v <= 0 {
		return def
	}
	return v
}

// defaultHTTPAddr respeta el puerto que inyectan PaaS como Render o Railway.
func defaultHTTPAddr() string {
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		return ":" + port
	}
	return ":8080"
}

// defaultWorkerMetricsAddr respeta el puerto que inyectan PaaS como Railway
// para que el healthcheck /healthz apunte al contenedor del worker.
func defaultWorkerMetricsAddr() string {
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		return ":" + port
	}
	return ":9091"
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

func intEnv(key string, def int) int {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	return n
}

func int64Env(key string, def int64) int64 {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return def
	}
	return n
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

// durationUnitEnv lee un entero en la unidad indicada por el sufijo de la
// variable (MS, SECONDS o MINUTES).
func durationUnitEnv(key string, def time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return def
	}
	switch {
	case strings.HasSuffix(key, "_MS"):
		return time.Duration(n) * time.Millisecond
	case strings.HasSuffix(key, "_SECONDS"):
		return time.Duration(n) * time.Second
	case strings.HasSuffix(key, "_MINUTES"):
		return time.Duration(n) * time.Minute
	default:
		return time.Duration(n) * time.Second
	}
}

// String devuelve una descripción segura para logs (sin secretos).
func (c Config) String() string {
	return fmt.Sprintf("env=%s addr=%s bucket=%s", c.Env, c.HTTPAddr, c.B2Bucket)
}
