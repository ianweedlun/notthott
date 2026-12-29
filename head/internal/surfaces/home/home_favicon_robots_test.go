package home

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

// TestFaviconRobotsSitemapNoLonger404 pins dwight F12: /favicon.ico,
// /robots.txt and /sitemap.xml used to 404 on live prod. The favicon serves
// the embedded SVG glyph, robots.txt references the sitemap index, and
// /sitemap.xml redirects to the existing /sitemap-pages.xml.
func TestFaviconRobotsSitemapNoLonger404(t *testing.T) {
	router := platform.NewRouter(nil, Routes())

	// /favicon.ico serves the embedded SVG favicon (200, not 404).
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/favicon.ico", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("GET /favicon.ico status=%d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "image/svg+xml") {
		t.Errorf("GET /favicon.ico Content-Type=%q, want image/svg+xml", ct)
	}
	if !strings.Contains(rec.Body.String(), "<svg") {
		t.Errorf("GET /favicon.ico body is not the SVG glyph")
	}

	// /robots.txt allows all and points at the sitemap index.
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/robots.txt", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Host = "notthott.weedlun.me"
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("GET /robots.txt status=%d, want 200", rec.Code)
	}
	if body := rec.Body.String(); !strings.Contains(body, "User-agent: *") ||
		!strings.Contains(body, "Sitemap: https://notthott.weedlun.me/sitemap.xml") {
		t.Errorf("GET /robots.txt body = %q, want allow-all + absolute sitemap URL", body)
	}

	// /sitemap.xml redirects to the existing /sitemap-pages.xml.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sitemap.xml", nil))
	if rec.Code != http.StatusMovedPermanently {
		t.Errorf("GET /sitemap.xml status=%d, want 301", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/sitemap-pages.xml" {
		t.Errorf("GET /sitemap.xml Location=%q, want /sitemap-pages.xml", loc)
	}
}
