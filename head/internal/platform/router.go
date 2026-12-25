package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Route declares an HTTP endpoint exported by a surface package.
// Keeping Route abstract allows the underlying router implementation to be swapped
// in this package without touching any surface.
type Route struct {
	Method  string
	Pattern string
	Handler http.HandlerFunc
}

// Pinger checks database connectivity for health endpoints.
type Pinger interface {
	Ping(ctx context.Context) error
}

type poolContextKey struct{}

// WithPool attaches a *pgxpool.Pool to ctx.
func WithPool(ctx context.Context, pool *pgxpool.Pool) context.Context {
	return context.WithValue(ctx, poolContextKey{}, pool)
}

// PoolFromContext retrieves the *pgxpool.Pool attached by platform middleware, if any.
func PoolFromContext(ctx context.Context) *pgxpool.Pool {
	p, _ := ctx.Value(poolContextKey{}).(*pgxpool.Pool)
	return p
}

// NewRouter builds the HTTP handler for the server, registering /health, /healthz,
// and every surface route group, and injecting pool into request contexts.
func NewRouter(pool *pgxpool.Pool, routeGroups ...[]Route) http.Handler {
	var pinger Pinger
	if pool != nil {
		pinger = pool
	}
	return NewRouterWithPinger(pinger, func(next http.Handler) http.Handler {
		if pool == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithPool(r.Context(), pool)))
		})
	}, routeGroups...)
}

// NewRouterWithPinger builds the HTTP handler with an explicit Pinger and optional
// middleware (useful for offline unit tests).
func NewRouterWithPinger(pinger Pinger, mw func(http.Handler) http.Handler, routeGroups ...[]Route) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", HealthHandler(pinger))
	mux.HandleFunc("GET /healthz", HealthHandler(pinger))

	for _, group := range routeGroups {
		for _, rt := range group {
			pattern := rt.Pattern
			if rt.Method != "" && !strings.HasPrefix(pattern, rt.Method+" ") {
				pattern = rt.Method + " " + pattern
			}
			mux.HandleFunc(pattern, rt.Handler)
		}
	}

	if mw != nil {
		return mw(mux)
	}
	return mux
}

// HealthHandler returns a JSON health check handler backed by Pinger.
func HealthHandler(pinger Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if pinger == nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"status": "error",
				"db":     "not configured",
			})
			return
		}
		if err := pinger.Ping(r.Context()); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"status": "error",
				"db":     err.Error(),
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]string{
			"status": "ok",
			"db":     "ok",
		})
	}
}
