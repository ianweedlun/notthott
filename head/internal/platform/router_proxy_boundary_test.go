package platform_test

import (
	"bytes"
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/static"
)

type okPinger struct{}

func (okPinger) Ping(ctx context.Context) error { return nil }

func TestProxyBoundaryHealthNoCompression(t *testing.T) {
	router := platform.NewRouterWithPinger(okPinger{}, nil)
	for _, path := range []string{"/health", "/healthz"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept-Encoding", "gzip, zstd")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
			t.Errorf("GET %s Content-Type = %q, want application/json; charset=utf-8", path, ct)
		}
		if ce := rec.Header().Get("Content-Encoding"); ce != "" {
			t.Errorf("GET %s Content-Encoding = %q, want empty (Nginx compresses)", path, ce)
		}
		if body := rec.Body.String(); !strings.Contains(body, `"status":"ok"`) {
			t.Errorf("GET %s body = %q, want contains %q", path, body, `"status":"ok"`)
		}
	}
}

func TestProxyBoundaryStaticNoCompression(t *testing.T) {
	router := platform.NewRouterWithPinger(okPinger{}, nil)
	wantBytes, err := fs.ReadFile(static.FS, "app.css")
	if err != nil {
		t.Fatalf("read embedded app.css: %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/static/app.css", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /static/app.css status = %d, want 200", rec.Code)
	}
	if ce := rec.Header().Get("Content-Encoding"); ce != "" {
		t.Errorf("GET /static/app.css Content-Encoding = %q, want empty (Nginx compresses)", ce)
	}
	if !bytes.Equal(rec.Body.Bytes(), wantBytes) {
		t.Errorf("GET /static/app.css body mismatch: got %d bytes, want %d bytes", rec.Body.Len(), len(wantBytes))
	}
}

func TestIconsChi404MatchesHTTPNotFound(t *testing.T) {
	router := platform.NewRouter(nil)
	req := httptest.NewRequest(http.MethodGet, "/icons/123.png", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /icons/123.png status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
		t.Errorf("GET /icons/123.png Content-Type = %q, want text/plain; charset=utf-8", ct)
	}
	if body := rec.Body.String(); body != "404 page not found\n" {
		t.Errorf("GET /icons/123.png body = %q, want %q", body, "404 page not found\n")
	}
}
