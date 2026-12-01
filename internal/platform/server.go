package platform

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

type Server struct {
	store        *Store
	web          embed.FS
	integrations *Integrations
	auth         *Auth
	metrics      *Metrics
	limiter      *RateLimiter
}

func NewServer(store *Store, web embed.FS) *Server {
	auth := NewAuth(os.Getenv("RASAD_SESSION_SECRET"), envURL("RASAD_SECURE_COOKIE", "0") == "1")
	auth.demo = envURL("RASAD_DEMO_AUTH", "1") == "1"
	if issuer := os.Getenv("OIDC_ISSUER"); issuer != "" {
		_ = auth.ConfigureOIDC(context.Background(), issuer, os.Getenv("OIDC_CLIENT_ID"), os.Getenv("OIDC_CLIENT_SECRET"), os.Getenv("OIDC_REDIRECT_URL"))
	}
	return &Server{store: store, web: web, integrations: NewIntegrations(
		envURL("NIZAM_URL", "https://nizam.zohdi-portfolio.workers.dev"),
		envURL("MIYAR_URL", "https://miyar.zohdi-portfolio.workers.dev"),
	), auth: auth, metrics: NewMetrics(), limiter: NewRateLimiter(envInt("RASAD_RATE_LIMIT", 0), 10*time.Minute)}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/demo", func(w http.ResponseWriter, r *http.Request) {
		if err := s.auth.DemoLogin(w, r); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
		}
	})
	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, _ *http.Request) {
		s.auth.Logout(w)
		writeJSON(w, 200, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /api/auth/config", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]bool{"oidc": s.auth.OIDCEnabled(), "demo": s.auth.DemoEnabled()})
	})
	mux.HandleFunc("GET /api/auth/oidc", s.auth.BeginOIDC)
	mux.HandleFunc("GET /api/auth/oidc/callback", func(w http.ResponseWriter, r *http.Request) {
		if err := s.auth.OIDCCallback(w, r); err != nil {
			writeJSON(w, 400, map[string]string{"error": err.Error()})
			return
		}
		http.Redirect(w, r, "/", http.StatusFound)
	})
	mux.HandleFunc("GET /api/auth/me", func(w http.ResponseWriter, r *http.Request) {
		user, ok := s.auth.User(r)
		if !ok {
			writeJSON(w, 401, map[string]string{"error": "sign in required"})
			return
		}
		writeJSON(w, 200, user)
	})
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"status": "ok", "service": "rasad-control-plane", "storage": s.store.StorageReady(r.Context()), "time": time.Now().UTC()})
	})
	mux.HandleFunc("GET /metrics", s.metrics.Handler)
	mux.HandleFunc("GET /api/v1/overview", s.auth.Middleware(RoleViewer, func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, s.store.Overview()) }))
	mux.HandleFunc("GET /api/v1/agents", s.auth.Middleware(RoleViewer, func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, s.store.Agents()) }))
	mux.HandleFunc("GET /api/v1/traces", s.auth.Middleware(RoleViewer, func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, s.store.Traces()) }))
	mux.HandleFunc("GET /api/v1/evaluations", s.auth.Middleware(RoleViewer, func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, s.store.Evaluations()) }))
	mux.HandleFunc("GET /api/v1/deployments", s.auth.Middleware(RoleViewer, func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, s.store.Deployments()) }))
	mux.HandleFunc("GET /api/v1/observability", s.auth.Middleware(RoleViewer, func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, 200, s.metrics.Snapshot()) }))
	mux.HandleFunc("GET /api/v1/audit/verify", s.auth.Middleware(RoleAdmin, func(w http.ResponseWriter, r *http.Request) {
		result, err := s.store.VerifyAudit(r.Context())
		if err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, 200, result)
	}))
	mux.HandleFunc("GET /api/v1/integrations", s.auth.Middleware(RoleViewer, func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, s.integrations.Status(r.Context())) }))
	mux.HandleFunc("POST /api/v1/routes", s.auth.Middleware(RoleOperator, s.route))
	mux.HandleFunc("POST /api/v1/deployments", s.auth.Middleware(RoleRelease, s.deploy))
	mux.HandleFunc("POST /api/v1/deployments/{id}/approve", s.auth.Middleware(RoleRelease, s.approveDeployment))
	mux.HandleFunc("POST /api/v1/integrations/nizam/search", s.auth.Middleware(RoleOperator, s.nizamSearch))
	mux.HandleFunc("POST /api/v1/evaluations/miyar", s.auth.Middleware(RoleOperator, s.miyarEvaluation))
	assets, _ := fs.Sub(s.web, "web")
	mux.Handle("/", http.FileServer(http.FS(assets)))
	return requestMiddleware(TelemetryMiddleware(s.metrics.Middleware(s.limiter.Middleware(mux))))
}

func (s *Server) nizamSearch(w http.ResponseWriter, r *http.Request) {
	var input NizamSearchRequest
	if err := decode(w, r, &input); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	result, err := s.integrations.SearchNizam(r.Context(), input)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, result)
}

func (s *Server) miyarEvaluation(w http.ResponseWriter, r *http.Request) {
	var input MiyarRunRequest
	if err := decode(w, r, &input); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	evaluation, err := s.integrations.RunMiyar(r.Context(), input)
	if err != nil {
		writeJSON(w, 502, map[string]string{"error": err.Error()})
		return
	}
	if err := s.store.ApplyEvaluation(evaluation); err != nil {
		writeJSON(w, 422, map[string]string{"error": err.Error()})
		return
	}
	items := s.store.Evaluations()
	if len(items) > 0 {
		evaluation = items[0]
	}
	writeJSON(w, 201, evaluation)
}

func (s *Server) route(w http.ResponseWriter, r *http.Request) {
	var req RouteRequest
	if err := decode(w, r, &req); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	decision := s.store.Route(req)
	status := 200
	if !decision.Allowed {
		status = 422
	}
	writeJSON(w, status, decision)
}

func (s *Server) deploy(w http.ResponseWriter, r *http.Request) {
	var req DeploymentRequest
	if err := decode(w, r, &req); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	deployment, err := s.store.RequestDeployment(req, CurrentUser(r.Context()).ID)
	if err != nil {
		writeJSON(w, 422, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 201, deployment)
}

func (s *Server) approveDeployment(w http.ResponseWriter, r *http.Request) {
	deployment, err := s.store.ApproveDeployment(r.PathValue("id"), CurrentUser(r.Context()).ID)
	if err != nil {
		writeJSON(w, 422, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, deployment)
}

func decode(w http.ResponseWriter, r *http.Request, value any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	return decoder.Decode(value)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func requestMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

func envURL(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil {
		return fallback
	}
	return value
}
