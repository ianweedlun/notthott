package platform

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/ianweedlun/notthott/head/static"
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

// URLParam extracts a chi URL parameter from r.
func URLParam(r *http.Request, key string) string {
	return chi.URLParam(r, key)
}

// NewRouter builds the HTTP handler for the server, registering /health, /healthz,
// /static/*, and every surface route group, and injecting pool into request contexts.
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
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Logger)
	r.Use(middleware.Compress(5))
	if mw != nil {
		r.Use(mw)
	}

	r.Get("/health", HealthHandler(pinger))
	r.Get("/healthz", HealthHandler(pinger))

	staticFS := http.StripPrefix("/static/", http.FileServer(http.FS(noDirFS{static.FS})))
	r.Get("/static/*", staticFS.ServeHTTP)

	var apiRoutes []Route
	for _, group := range routeGroups {
		for _, rt := range group {
			if strings.HasPrefix(rt.Pattern, "/api/v1/") || rt.Pattern == "/api/v1" {
				apiRoutes = append(apiRoutes, rt)
				continue
			}
			method := rt.Method
			if method == "" {
				method = http.MethodGet
			}
			r.Method(method, rt.Pattern, rt.Handler)
		}
	}

	if len(apiRoutes) > 0 {
		api := chi.NewRouter()
		for _, rt := range apiRoutes {
			sub := strings.TrimPrefix(rt.Pattern, "/api/v1")
			if sub == "" {
				sub = "/"
			}
			method := rt.Method
			if method == "" {
				method = http.MethodGet
			}
			api.Method(method, sub, rt.Handler)
		}
		r.Mount("/api/v1", api)
	}

	return r
}

var validIconFileRe = regexp.MustCompile(`^[0-9]+\.png$`)

// IconsRoutes returns a route group serving <icon_id>.png sidecars from dir.
func IconsRoutes(dir string) []Route {
	return []Route{
		{Method: http.MethodGet, Pattern: "/icons/{file}", Handler: IconsHandler(dir)},
	}
}

// IconsHandler serves display-only <icon_id>.png files from dir with cache headers.
func IconsHandler(dir string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if dir == "" {
			http.NotFound(w, r)
			return
		}
		file := chi.URLParam(r, "file")
		if !validIconFileRe.MatchString(file) {
			http.NotFound(w, r)
			return
		}
		full := filepath.Join(dir, file)
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
		http.ServeFile(w, r, full)
	}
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

// noDirFS wraps an fs.FS and rejects directory opens as fs.ErrNotExist so
// http.FileServer never renders HTML directory indexes or directory redirects.
type noDirFS struct {
	fs.FS
}

func (n noDirFS) Open(name string) (fs.File, error) {
	f, err := n.FS.Open(name)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		_ = f.Close()
		return nil, fs.ErrNotExist
	}
	return f, nil
}
