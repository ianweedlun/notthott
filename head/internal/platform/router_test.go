package platform_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

func TestIconsRoute(t *testing.T) {
	dir := t.TempDir()
	pngBytes := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	if err := os.WriteFile(filepath.Join(dir, "135349.png"), pngBytes, 0o644); err != nil {
		t.Fatalf("write icon: %v", err)
	}

	router := platform.NewRouter(nil, platform.IconsRoutes(dir))

	// Valid icon -> 200, image/png, Cache-Control
	req := httptest.NewRequest(http.MethodGet, "/icons/135349.png", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /icons/135349.png status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Errorf("Content-Type = %q, want image/png", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc == "" {
		t.Errorf("expected non-empty Cache-Control header")
	}

	// Missing icon -> 404
	missReq := httptest.NewRequest(http.MethodGet, "/icons/99999999.png", nil)
	missRec := httptest.NewRecorder()
	router.ServeHTTP(missRec, missReq)
	if missRec.Code != http.StatusNotFound {
		t.Errorf("GET /icons/99999999.png status = %d, want 404", missRec.Code)
	}

	// Non-numeric / traversal -> 404
	for _, bad := range []string{"/icons/foo.png", "/icons/135349.txt", "/icons/..%2fetc%2fpasswd"} {
		badReq := httptest.NewRequest(http.MethodGet, bad, nil)
		badRec := httptest.NewRecorder()
		router.ServeHTTP(badRec, badReq)
		if badRec.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", bad, badRec.Code)
		}
	}
}
