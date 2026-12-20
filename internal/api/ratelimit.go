package api

import (
	"context"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/fredyaranmx/musicapp/internal/metrics"
)

// rateLimitScript incrementa la ventana fija y le pone expiración en la primera
// llamada. Es atómico, así que varias réplicas comparten el mismo contador.
var rateLimitScript = redis.NewScript(`
local current = redis.call('INCR', KEYS[1])
if current == 1 then
  redis.call('PEXPIRE', KEYS[1], ARGV[1])
end
return current
`)

const rateLimitRedisTimeout = 300 * time.Millisecond

// limiter abstrae el rate limit por clave. Con Redis usa ventanas compartidas
// entre réplicas; si Redis falla o no está configurado cae a memoria local.
type limiter struct {
	rdb      *redis.Client
	prefix   string
	fallback *memoryLimiter
	metrics  *metrics.Metrics
}

func newLimiter(rdb *redis.Client, prefix string, m *metrics.Metrics) *limiter {
	if prefix == "" {
		prefix = "musicapp:rl:"
	}
	return &limiter{rdb: rdb, prefix: prefix, fallback: newMemoryLimiter(), metrics: m}
}

func (l *limiter) allow(ctx context.Context, key string, max int, window time.Duration) bool {
	if l.rdb != nil {
		callCtx, cancel := context.WithTimeout(ctx, rateLimitRedisTimeout)
		n, err := rateLimitScript.Run(callCtx, l.rdb, []string{l.prefix + key}, window.Milliseconds()).Int64()
		cancel()
		if err == nil {
			return n <= int64(max)
		}
		if l.metrics != nil {
			l.metrics.RateLimitRedis.WithLabelValues("error").Inc()
		}
	} else if l.metrics != nil {
		l.metrics.RateLimitRedis.WithLabelValues("memory").Inc()
	}
	return l.fallback.allow(key, max, window, time.Now())
}

// memoryLimiter es un limitador de ventana fija por clave usado como respaldo.
type memoryLimiter struct {
	mu      sync.Mutex
	entries map[string]limitEntry
}

type limitEntry struct {
	count int
	reset time.Time
}

func newMemoryLimiter() *memoryLimiter {
	return &memoryLimiter{entries: map[string]limitEntry{}}
}

func (l *memoryLimiter) allow(key string, max int, window time.Duration, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.entries) > 20_000 {
		for k, e := range l.entries {
			if now.After(e.reset) {
				delete(l.entries, k)
			}
		}
	}

	e, ok := l.entries[key]
	if !ok || now.After(e.reset) {
		l.entries[key] = limitEntry{count: 1, reset: now.Add(window)}
		return true
	}
	if e.count >= max {
		return false
	}
	e.count++
	l.entries[key] = e
	return true
}
