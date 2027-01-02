package platform_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/platform"
	_ "github.com/ianweedlun/notthott/head/internal/render" // register HTML 404 handler
)

func TestNotFoundHTMLBrowserPage(t *testing.T) {
	routers := map[string]http.Handler{
		"NewRouter":           platform.NewRouter(nil),
		"NewRouterWithPinger": platform.NewRouterWithPinger(nil, nil),
	}
	for name, router := range routers {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/definitely-not-a-route-w8a", nil)
			req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want 404", rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
				t.Fatalf("Content-Type = %q, want text/html", ct)
			}
			doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
			if err != nil {
				t.Fatalf("parse HTML: %v", err)
			}
			if doc.Find("nav.site-nav").Length() != 1 {
				t.Errorf("house shell nav count = %d, want 1", doc.Find("nav.site-nav").Length())
			}
			h1 := doc.Find("h1")
			if h1.Length() != 1 || strings.TrimSpace(h1.Text()) != "Page not found" {
				t.Errorf("h1 = %q (count %d), want single 'Page not found'", h1.Text(), h1.Length())
			}
			form := doc.Find(`main form[action="/search"]`)
			if form.Length() != 1 {
				t.Fatalf(`form[action="/search"] count = %d, want 1`, form.Length())
			}
			if method := strings.ToLower(form.AttrOr("method", "")); method != "get" {
				t.Errorf("search form method = %q, want get", method)
			}
			if form.Find(`input[type="search"][name="q"]`).Length() != 1 {
				t.Errorf(`search input[type="search"][name="q"] missing in form`)
			}
			for _, href := range []string{"/items", "/spells", "/quests", "/npcs", "/dungeons", "/zones", "/"} {
				if doc.Find(`main a[href="`+href+`"]`).Length() == 0 {
					t.Errorf("missing link %q inside main", href)
				}
			}
			if got := doc.Find("[data-omni]").Length(); got != 1 {
				t.Errorf("[data-omni] count = %d, want 1", got)
			}
			if got := doc.Find(`[id="nav-omni-listbox"]`).Length(); got != 1 {
				t.Errorf("#nav-omni-listbox count = %d, want 1", got)
			}
			if title := strings.TrimSpace(doc.Find("title").Text()); title != "Page not found — Notthott" {
				t.Errorf("title = %q, want %q", title, "Page not found — Notthott")
			}
			doc.Find(`a[href^="#"]`).Each(func(_ int, s *goquery.Selection) {
				href := s.AttrOr("href", "")
				if len(href) > 1 && doc.Find(`[id="`+href[1:]+`"]`).Length() == 0 {
					t.Errorf("anchor %q has no matching id", href)
				}
			})
		})
	}
}

func TestNotFoundHTMLDoesNotReflectScriptTag(t *testing.T) {
	router := platform.NewRouter(nil)
	for _, target := range []string{"/%3Cscript%3Ealert(1)%3C/script%3E", "/not-found-<script>alert(1)</script>"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.Header.Set("Accept", "text/html")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %q status = %d, want 404", target, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "<script>alert(1)</script>") {
			t.Errorf("GET %q rendered raw unescaped script tag from path", target)
		}
	}
}

func TestNotFoundPlainAndExcludedPrefixesPreserved(t *testing.T) {
	groups := [][]platform.Route{{
		{Method: http.MethodGet, Pattern: "/api/v1/ping", Handler: func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }},
	}}
	routers := map[string]http.Handler{
		"NewRouter":           platform.NewRouter(nil, groups...),
		"NewRouterWithPinger": platform.NewRouterWithPinger(nil, nil, groups...),
	}
	for name, router := range routers {
		t.Run(name, func(t *testing.T) {
			cases := []struct {
				path   string
				accept string
			}{
				{"/definitely-not-a-route-w8a", ""},
				{"/definitely-not-a-route-w8a", "*/*"},
				{"/api/v1/nonexistent", "text/html,application/xhtml+xml"},
				{"/static/missing-w8a.js", "text/html"},
				{"/icons/123.png", "text/html"},
			}
			for _, tc := range cases {
				req := httptest.NewRequest(http.MethodGet, tc.path, nil)
				if tc.accept != "" {
					req.Header.Set("Accept", tc.accept)
				}
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)
				if rec.Code != http.StatusNotFound {
					t.Errorf("GET %s (Accept %q) status = %d, want 404", tc.path, tc.accept, rec.Code)
				}
				if ct := rec.Header().Get("Content-Type"); strings.Contains(ct, "text/html") {
					t.Errorf("GET %s Content-Type = %q, must not be HTML", tc.path, ct)
				}
				if body := rec.Body.String(); body != "404 page not found\n" {
					t.Errorf("GET %s (Accept %q) body = %q, want plain %q", tc.path, tc.accept, body, "404 page not found\n")
				}
			}
		})
	}
}

func TestMethodNotAllowedUnchanged(t *testing.T) {
	router := platform.NewRouter(nil)
	req := httptest.NewRequest(http.MethodPost, "/health", nil)
	req.Header.Set("Accept", "text/html")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /health status = %d, want 405 (MethodNotAllowed untouched)", rec.Code)
	}
}
