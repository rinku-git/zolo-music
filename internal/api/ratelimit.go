package api

import (
	"sync"
	"time"
)

// loginLimiter es un limitador de ventana fija por clave (IP o usuario).
// Para 6–15 personas no hace falta un token bucket distribuido; en una
// instancia con varias máquinas se sustituirá por PostgreSQL o un proxy.
type loginLimiter struct {
	mu      sync.Mutex
	entries map[string]limitEntry
}

type limitEntry struct {
	count int
	reset time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{entries: map[string]limitEntry{}}
}

func (l *loginLimiter) allow(key string, max int, window time.Duration, now time.Time) bool {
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
