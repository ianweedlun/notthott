package platform_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

type poolHandleOkPinger struct{}

func (poolHandleOkPinger) Ping(context.Context) error { return nil }

// newLazyPool creates a pgxpool handle without dialing: pgxpool.New is lazy
// by default, so pointing at a closed local port causes no network dial.
func newLazyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), "postgres://user:pass@127.0.0.1:1/db")
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestSetDefaultPoolRoundTrip(t *testing.T) {
	t.Cleanup(func() { platform.SetDefaultPool(nil) })

	platform.SetDefaultPool(nil)
	if got := platform.DefaultPool(); got != nil {
		t.Fatalf("after SetDefaultPool(nil), DefaultPool() = %v, want nil", got)
	}

	p := newLazyPool(t)
	platform.SetDefaultPool(p)
	if got := platform.DefaultPool(); got != p {
		t.Fatalf("after SetDefaultPool(p), DefaultPool() = %v, want %v", got, p)
	}
}

func TestNewRouterSetsDefaultPool(t *testing.T) {
	t.Cleanup(func() { platform.SetDefaultPool(nil) })
	platform.SetDefaultPool(nil)

	p := newLazyPool(t)
	handler := platform.NewRouter(p, nil)
	if got := platform.DefaultPool(); got != p {
		t.Fatalf("after NewRouter(p, nil), DefaultPool() = %v, want %v", got, p)
	}

	// /health is wired to the pool as Pinger; the lazy pool points at a
	// closed port, so Ping fails and the handler answers 503 JSON rather
	// than 404. That proves the route works without a network dial success.
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /health status = %d, want %d (body %q)", rec.Code, http.StatusServiceUnavailable, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("GET /health Content-Type = %q, want application/json", ct)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"db"`) {
		t.Errorf("GET /health body = %q, want JSON db field", body)
	}

	// A succeeding pinger makes /health answer 200.
	okHandler := platform.NewRouterWithPinger(poolHandleOkPinger{}, nil)
	okReq := httptest.NewRequest(http.MethodGet, "/health", nil)
	okRec := httptest.NewRecorder()
	okHandler.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("GET /health with ok pinger status = %d, want %d (body %q)", okRec.Code, http.StatusOK, okRec.Body.String())
	}
	if body := okRec.Body.String(); !strings.Contains(body, `"status":"ok"`) {
		t.Errorf("GET /health with ok pinger body = %q, want status ok", body)
	}
}

func TestNewRouterNilPreservesDefaultPool(t *testing.T) {
	t.Cleanup(func() { platform.SetDefaultPool(nil) })

	// NewRouter(nil) does not clear an existing non-nil default pool:
	// it only registers a pool when pool != nil.
	p1 := newLazyPool(t)
	platform.SetDefaultPool(p1)
	_ = platform.NewRouter(nil)
	if got := platform.DefaultPool(); got != p1 {
		t.Fatalf("after NewRouter(nil), DefaultPool() = %v, want %v (unchanged)", got, p1)
	}
}
