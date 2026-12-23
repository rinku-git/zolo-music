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

func TestDefaultWorkerMetricsAddrHonorsPORT(t *testing.T) {
	t.Setenv("PORT", "10000")
	if got := defaultWorkerMetricsAddr(); got != ":10000" {
		t.Fatalf("defaultWorkerMetricsAddr = %q", got)
	}
	t.Setenv("PORT", "")
	if got := defaultWorkerMetricsAddr(); got != ":9091" {
		t.Fatalf("defaultWorkerMetricsAddr sin PORT = %q", got)
	}
}

func TestEffectiveScalabilityDefaults(t *testing.T) {
	var c Config
	if c.EffectiveDBMaxConns() != DefaultDBMaxConns || c.EffectiveDBMinConns() != DefaultDBMinConns {
		t.Fatalf("pool = %d/%d", c.EffectiveDBMaxConns(), c.EffectiveDBMinConns())
	}
	if c.EffectiveDBMaxConnIdleTime() != DefaultDBMaxConnIdle ||
		c.EffectiveDBMaxConnLifetime() != DefaultDBMaxConnLifetime ||
		c.EffectiveDBStatementTimeout() != DefaultDBStatementTimeout {
		t.Fatal("timeouts por defecto incorrectos")
	}
	if c.EffectiveDBQueryExecMode() != DefaultDBQueryExecMode {
		t.Fatalf("exec mode = %q", c.EffectiveDBQueryExecMode())
	}
	if c.EffectiveReadyCacheTTL() != DefaultReadyCacheTTL {
		t.Fatalf("ready cache = %v", c.EffectiveReadyCacheTTL())
	}
	if c.EffectiveMaxBodyBytes() != DefaultMaxBodyBytes {
		t.Fatalf("max body = %d", c.EffectiveMaxBodyBytes())
	}
	if c.EffectiveArgon2Concurrency() != DefaultArgon2Concurrency {
		t.Fatalf("argon2 = %d", c.EffectiveArgon2Concurrency())
	}
	if c.EffectiveReconcileInterval() != 60*time.Minute ||
		c.EffectiveRetentionDays() != 365 || c.EffectivePartitionAheadDays() != 62 {
		t.Fatal("valores del worker por defecto incorrectos")
	}
	if c.EffectiveStatsCacheTTL() != 15*time.Second {
		t.Fatalf("stats cache = %v", c.EffectiveStatsCacheTTL())
	}
	neg := Config{ReadyCacheTTL: -1, StatsCacheTTL: -1}
	if neg.EffectiveReadyCacheTTL() != 0 || neg.EffectiveStatsCacheTTL() != 0 {
		t.Fatal("TTL negativo debía desactivar la caché")
	}
}

func TestLoadNegativeTTLDisablesCaches(t *testing.T) {
	t.Setenv("MUSICAPP_READYZ_CACHE_SECONDS", "-1")
	t.Setenv("MUSICAPP_STATS_CACHE_SECONDS", "-1")
	c := Load()
	if c.EffectiveReadyCacheTTL() != 0 || c.EffectiveStatsCacheTTL() != 0 {
		t.Fatalf("TTL desactivado = %v/%v", c.EffectiveReadyCacheTTL(), c.EffectiveStatsCacheTTL())
	}
}

func TestParseQueryExecMode(t *testing.T) {
	for _, mode := range []string{"exec", "simple_protocol", "cache_statement", "cache_describe", "describe_exec"} {
		if got, err := ParseQueryExecMode(mode); err != nil || got != mode {
			t.Errorf("modo %q = (%q, %v)", mode, got, err)
		}
	}
	if got, err := ParseQueryExecMode(""); err != nil || got != DefaultDBQueryExecMode {
		t.Errorf("modo vacío = (%q, %v)", got, err)
	}
	if _, err := ParseQueryExecMode("cache_plan"); err == nil {
		t.Error("modo inválido aceptado")
	}
	c := validConfig()
	c.DBQueryExecMode = "cache_plan"
	if err := c.Validate(); err == nil {
		t.Error("Validate aceptó DBQueryExecMode inválido")
	}
}

func TestLoadScalabilityEnv(t *testing.T) {
	t.Setenv("MUSICAPP_DB_MAX_CONNS", "25")
	t.Setenv("MUSICAPP_DB_MIN_CONNS", "5")
	t.Setenv("MUSICAPP_DB_MAX_CONN_IDLE_SECONDS", "30")
	t.Setenv("MUSICAPP_DB_MAX_CONN_LIFETIME_SECONDS", "600")
	t.Setenv("MUSICAPP_DB_STATEMENT_TIMEOUT_MS", "1500")
	t.Setenv("MUSICAPP_DB_QUERY_EXEC_MODE", "simple_protocol")
	t.Setenv("MUSICAPP_READYZ_CACHE_SECONDS", "2")
	t.Setenv("MUSICAPP_MAX_BODY_BYTES", "4096")
	t.Setenv("MUSICAPP_ARGON2_CONCURRENCY", "4")
	t.Setenv("MUSICAPP_RECONCILE_INTERVAL_MINUTES", "15")
	t.Setenv("MUSICAPP_HISTORY_RETENTION_DAYS", "90")
	t.Setenv("MUSICAPP_HISTORY_PARTITION_AHEAD_DAYS", "120")
	t.Setenv("MUSICAPP_STATS_CACHE_SECONDS", "7")
	t.Setenv("MUSICAPP_TRUSTED_PROXIES", "10.0.0.0/8, 192.0.2.1")
	t.Setenv("MUSICAPP_ACCESS_LOG", "false")
	t.Setenv("MUSICAPP_METRICS_ENABLED", "false")
	t.Setenv("MUSICAPP_PPROF_ENABLED", "true")
	t.Setenv("MUSICAPP_WORKER_METRICS_ADDR", ":9191")

	c := Load()
	if c.EffectiveDBMaxConns() != 25 || c.EffectiveDBMinConns() != 5 {
		t.Fatalf("pool = %d/%d", c.EffectiveDBMaxConns(), c.EffectiveDBMinConns())
	}
	if c.EffectiveDBMaxConnIdleTime() != 30*time.Second ||
		c.EffectiveDBMaxConnLifetime() != 600*time.Second ||
		c.EffectiveDBStatementTimeout() != 1500*time.Millisecond {
		t.Fatalf("timeouts = %v/%v/%v", c.EffectiveDBMaxConnIdleTime(),
			c.EffectiveDBMaxConnLifetime(), c.EffectiveDBStatementTimeout())
	}
	if c.EffectiveDBQueryExecMode() != "simple_protocol" {
		t.Fatalf("exec mode = %q", c.EffectiveDBQueryExecMode())
	}
	if c.EffectiveReadyCacheTTL() != 2*time.Second || c.EffectiveMaxBodyBytes() != 4096 ||
		c.EffectiveArgon2Concurrency() != 4 {
		t.Fatalf("límites = %v/%d/%d", c.EffectiveReadyCacheTTL(),
			c.EffectiveMaxBodyBytes(), c.EffectiveArgon2Concurrency())
	}
	if c.EffectiveReconcileInterval() != 15*time.Minute || c.EffectiveRetentionDays() != 90 ||
		c.EffectivePartitionAheadDays() != 120 || c.EffectiveStatsCacheTTL() != 7*time.Second {
		t.Fatal("config del worker/estadísticas incorrecta")
	}
	if len(c.TrustedProxies) != 2 || c.TrustedProxies[0] != "10.0.0.0/8" {
		t.Fatalf("proxies = %v", c.TrustedProxies)
	}
	if !c.AccessLogDisabled || c.MetricsEnabled || !c.PprofEnabled || c.WorkerMetricsAddr != ":9191" {
		t.Fatalf("flags = %+v", c)
	}
}
