package platform_test

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/static"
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

func TestStaticNoDirectoryListing(t *testing.T) {
	router := platform.NewRouter(nil)

	dirPaths := []string{
		"/static/",
		"/static",
		"/static/vendor/",
		"/static/vendor",
		"/static/vendor/addons/",
		"/static/vendor/addons",
		"/static/vendor/addons/loaders/",
		"/static/vendor/addons/loaders",
		"/static/vendor/addons/utils/",
		"/static/vendor/addons/utils",
	}

	leakedMarkers := []string{
		"<a href=",
		"app.css",
		"htmx.min.js",
		"three.module.min.js",
		"GLTFLoader.js",
		"BufferGeometryUtils.js",
		"THREE-LICENSE.txt",
	}

	for _, p := range dirPaths {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404 (location=%q)", p, rec.Code, rec.Header().Get("Location"))
		}
		body := rec.Body.String()
		for _, marker := range leakedMarkers {
			if strings.Contains(body, marker) {
				t.Errorf("GET %s body leaked directory marker %q", p, marker)
			}
		}
	}

	otherNotFound := []string{
		"/static/nonexistent.js",
		"/static/..%2f..%2fetc%2fpasswd",
	}
	for _, p := range otherNotFound {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", p, rec.Code)
		}
	}
}

func TestStaticExactFilesPreserved(t *testing.T) {
	router := platform.NewRouter(nil)

	cases := []struct {
		urlPath      string
		fsPath       string
		wantCTSubstr string
	}{
		{"/static/app.css", "app.css", "text/css"},
		{"/static/htmx.min.js", "htmx.min.js", "javascript"},
		{"/static/model-viewer.js", "model-viewer.js", "javascript"},
		{"/static/vendor/three.module.min.js", "vendor/three.module.min.js", "javascript"},
		{"/static/vendor/THREE-LICENSE.txt", "vendor/THREE-LICENSE.txt", "text/plain"},
		{"/static/vendor/addons/loaders/GLTFLoader.js", "vendor/addons/loaders/GLTFLoader.js", "javascript"},
		{"/static/vendor/addons/utils/BufferGeometryUtils.js", "vendor/addons/utils/BufferGeometryUtils.js", "javascript"},
	}

	for _, tc := range cases {
		wantBytes, err := fs.ReadFile(static.FS, tc.fsPath)
		if err != nil {
			t.Fatalf("read embedded %s: %v", tc.fsPath, err)
		}

		req := httptest.NewRequest(http.MethodGet, tc.urlPath, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", tc.urlPath, rec.Code)
		}
		ct := rec.Header().Get("Content-Type")
		if !strings.Contains(ct, tc.wantCTSubstr) {
			t.Errorf("GET %s Content-Type = %q, want substring %q", tc.urlPath, ct, tc.wantCTSubstr)
		}
		if !bytes.Equal(rec.Body.Bytes(), wantBytes) {
			t.Errorf("GET %s body bytes mismatch: got %d bytes, want %d bytes", tc.urlPath, rec.Body.Len(), len(wantBytes))
		}
	}
}

func TestStaticLiveHTTP(t *testing.T) {
	srv := httptest.NewServer(platform.NewRouter(nil))
	defer srv.Close()

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	for _, p := range []string{
		"/static/",
		"/static",
		"/static/vendor/",
		"/static/vendor",
		"/static/vendor/addons/",
		"/static/vendor/addons",
		"/static/vendor/addons/loaders/",
		"/static/vendor/addons/utils/",
	} {
		resp, err := client.Get(srv.URL + p)
		if err != nil {
			t.Fatalf("GET %s: %v", p, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", p, resp.StatusCode)
		}
		if strings.Contains(string(body), "<a href=") {
			t.Errorf("GET %s body leaked directory listing", p)
		}
	}

	for _, tc := range []struct {
		urlPath string
		fsPath  string
	}{
		{"/static/app.css", "app.css"},
		{"/static/htmx.min.js", "htmx.min.js"},
		{"/static/model-viewer.js", "model-viewer.js"},
		{"/static/vendor/three.module.min.js", "vendor/three.module.min.js"},
		{"/static/vendor/addons/loaders/GLTFLoader.js", "vendor/addons/loaders/GLTFLoader.js"},
	} {
		want, err := fs.ReadFile(static.FS, tc.fsPath)
		if err != nil {
			t.Fatalf("read embedded %s: %v", tc.fsPath, err)
		}
		resp, err := client.Get(srv.URL + tc.urlPath)
		if err != nil {
			t.Fatalf("GET %s: %v", tc.urlPath, err)
		}
		got, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s status = %d, want 200", tc.urlPath, resp.StatusCode)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("GET %s bytes mismatch: got %d, want %d", tc.urlPath, len(got), len(want))
		}
	}
}
