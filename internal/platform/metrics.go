package platform

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type Metrics struct {
	mu       sync.RWMutex
	requests map[string]uint64
	errors   map[string]uint64
	rejected map[string]uint64
	duration map[string]time.Duration
}

func NewMetrics() *Metrics {
	return &Metrics{requests: make(map[string]uint64), errors: make(map[string]uint64), rejected: make(map[string]uint64), duration: make(map[string]time.Duration)}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		writer := &statusWriter{ResponseWriter: w, status: 200}
		next.ServeHTTP(writer, r)
		pattern := r.Pattern
		if pattern == "" {
			pattern = "unmatched"
		}
		key := r.Method + " " + pattern
		m.mu.Lock()
		m.requests[key]++
		m.duration[key] += time.Since(started)
		if writer.status >= 500 {
			m.errors[key]++
		} else if writer.status >= 400 {
			m.rejected[key]++
		}
		m.mu.Unlock()
	})
}

func (m *Metrics) Handler(w http.ResponseWriter, _ *http.Request) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	_, _ = fmt.Fprintln(w, "# HELP rasad_http_requests_total HTTP requests by route.")
	_, _ = fmt.Fprintln(w, "# TYPE rasad_http_requests_total counter")
	keys := make([]string, 0, len(m.requests))
	for key := range m.requests {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		parts := strings.SplitN(key, " ", 2)
		labels := fmt.Sprintf(`method="%s",route="%s"`, parts[0], parts[1])
		_, _ = fmt.Fprintf(w, "rasad_http_requests_total{%s} %d\n", labels, m.requests[key])
		_, _ = fmt.Fprintf(w, "rasad_http_errors_total{%s} %d\n", labels, m.errors[key])
		_, _ = fmt.Fprintf(w, "rasad_http_rejected_total{%s} %d\n", labels, m.rejected[key])
		_, _ = fmt.Fprintf(w, "rasad_http_duration_seconds_sum{%s} %.6f\n", labels, m.duration[key].Seconds())
	}
}

func (m *Metrics) Snapshot() map[string]any {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var requests, errors uint64
	var duration time.Duration
	for key, count := range m.requests {
		requests += count
		errors += m.errors[key]
		duration += m.duration[key]
	}
	availability := 1.0
	if requests > 0 {
		availability = 1 - float64(errors)/float64(requests)
	}
	averageMS := float64(0)
	if requests > 0 {
		averageMS = float64(duration.Microseconds()) / 1000 / float64(requests)
	}
	return map[string]any{"requests": requests, "errors": errors, "availability": availability, "average_ms": averageMS, "slo_target": .995, "slo_met": availability >= .995}
}
