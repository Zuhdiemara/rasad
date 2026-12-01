package platform

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type RateLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func NewRateLimiter(max int, window time.Duration) *RateLimiter {
	return &RateLimiter{max: max, window: window, hits: make(map[string][]time.Time)}
}

func (l *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if l.max <= 0 || r.Method == http.MethodGet || !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		key := clientIP(r)
		now := time.Now()
		cutoff := now.Add(-l.window)
		l.mu.Lock()
		recent := l.hits[key][:0]
		for _, hit := range l.hits[key] {
			if hit.After(cutoff) {
				recent = append(recent, hit)
			}
		}
		if len(recent) >= l.max {
			l.hits[key] = recent
			l.mu.Unlock()
			w.Header().Set("Retry-After", "600")
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "request budget exhausted; try again later"})
			return
		}
		l.hits[key] = append(recent, now)
		l.mu.Unlock()
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-For"), ",")[0]); forwarded != "" {
		return forwarded
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
