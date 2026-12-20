package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/fredyaranmx/musicapp/internal/config"
	"github.com/fredyaranmx/musicapp/internal/metrics"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestParseTrustedProxiesAndClientIP(t *testing.T) {
	s := &server{trustedProxies: parseTrustedProxies([]string{"10.0.0.0/8", "192.0.2.10", "no-es-ip"})}
	if len(s.trustedProxies) != 2 {
		t.Fatalf("proxies = %d", len(s.trustedProxies))
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "203.0.113.5:1234"
	req.Header.Set("X-Forwarded-For", "198.51.100.7")
	if got := s.clientIP(req); got != "203.0.113.5" {
		t.Fatalf("proxy no confiable: ip = %q", got)
	}

	req.RemoteAddr = "10.0.0.2:1234"
	req.Header.Set("X-Forwarded-For", "198.51.100.7, 10.0.0.3")
	if got := s.clientIP(req); got != "198.51.100.7" {
		t.Fatalf("XFF desde proxy confiable: ip = %q", got)
	}

	req.Header.Set("Fly-Client-IP", "198.51.100.9")
	if got := s.clientIP(req); got != "198.51.100.9" {
		t.Fatalf("Fly-Client-IP: ip = %q", got)
	}

	req.RemoteAddr = "192.0.2.10:9999"
	req.Header.Del("Fly-Client-IP")
	req.Header.Set("X-Forwarded-For", "basura")
	if got := s.clientIP(req); got != "192.0.2.10" {
		t.Fatalf("sin cabecera válida: ip = %q", got)
	}
}

func TestCachedReadyCoalescesAndExpires(t *testing.T) {
	cfg := config.Config{ReadyCacheTTL: time.Hour}
	s := &server{opts: Options{Config: cfg}, ready: map[string]readyState{}}
	calls := 0
	check := func(context.Context) error {
		calls++
		return nil
	}
	if !s.cachedReady("postgres", check) || !s.cachedReady("postgres", check) {
		t.Fatal("readyz debía estar ok")
	}
	if calls != 1 {
		t.Fatalf("comprobaciones = %d, esperaba 1", calls)
	}

	// Un fallo también se cachea para no golpear la dependencia en cada scrape.
	failCalls := 0
	fail := func(context.Context) error {
		failCalls++
		return errors.New("caído")
	}
	for i := 0; i < 3; i++ {
		if s.cachedReady("storage", fail) {
			t.Fatal("readyz debía estar caído")
		}
	}
	if failCalls != 1 {
		t.Fatalf("comprobaciones fallidas = %d, esperaba 1", failCalls)
	}
}

func TestCachedReadyDisabledWithZeroTTL(t *testing.T) {
	cfg := config.Config{ReadyCacheTTL: -1}
	s := &server{opts: Options{Config: cfg}}
	calls := 0
	check := func(context.Context) error { calls++; return nil }
	_ = s.cachedReady("postgres", check)
	_ = s.cachedReady("postgres", check)
	if calls != 2 {
		t.Fatalf("con TTL desactivado, comprobaciones = %d", calls)
	}
}

func TestDecodeJSONBodyLimit(t *testing.T) {
	cfg := config.Config{MaxBodyBytes: 8}
	s := &server{opts: Options{Config: cfg}, log: discardLogger()}
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"a":"123456789"}`))
	rr := httptest.NewRecorder()
	var dst struct {
		A string `json:"a"`
	}
	if s.decodeJSON(rr, req, &dst) {
		t.Fatal("decodeJSON aceptó un cuerpo mayor al límite")
	}
	if rr.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d", rr.Code)
	}
}

func TestMetricsAndPprofTokenGuards(t *testing.T) {
	m := metrics.New(nil)
	m.JobRuns.WithLabelValues("reconcile", "ok").Inc()
	h := New(Options{
		Config:  config.Config{MetricsToken: "tok-m", PprofEnabled: true, PprofToken: "tok-p"},
		Logger:  discardLogger(),
		Metrics: m,
	})

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("/metrics sin token = %d", rr.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("Authorization", "Bearer tok-m")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "musicapp_job_runs_total") {
		t.Fatalf("/metrics con token = %d", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil))
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("/debug/pprof sin token = %d", rr.Code)
	}
	req = httptest.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	req.Header.Set("X-Metrics-Token", "tok-p")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("/debug/pprof con token = %d", rr.Code)
	}
}

func TestMemoryLimiterWindowAndCleanup(t *testing.T) {
	base := time.Unix(1_000, 0)
	l := newMemoryLimiter()
	if !l.allow("k", 2, time.Minute, base) || !l.allow("k", 2, time.Minute, base) {
		t.Fatal("primeras dos peticiones debían pasar")
	}
	if l.allow("k", 2, time.Minute, base) {
		t.Fatal("tercera petición debía limitarse")
	}
	if !l.allow("k", 2, time.Minute, base.Add(time.Minute+time.Second)) {
		t.Fatal("la ventana debía reiniciarse")
	}
}

func TestLimiterFallsBackToMemoryWhenRedisFails(t *testing.T) {
	rdb := redis.NewClient(&redis.Options{
		Addr:        "127.0.0.1:1",
		DialTimeout: 50 * time.Millisecond,
		MaxRetries:  -1,
	})
	defer rdb.Close()
	l := newLimiter(rdb, "test:", nil)
	ctx := context.Background()
	if !l.allow(ctx, "k", 1, time.Minute) {
		t.Fatal("primera petición debía pasar")
	}
	if l.allow(ctx, "k", 1, time.Minute) {
		t.Fatal("el fallback en memoria debía limitar la segunda")
	}
}
