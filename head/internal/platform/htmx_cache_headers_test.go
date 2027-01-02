package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func htmxCacheTestTokenCount(h http.Header, key, token string) int {
	count := 0
	for _, v := range h.Values(key) {
		for _, tok := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), token) {
				count++
			}
		}
	}
	return count
}

func TestHtmxCacheHeadersDirect(t *testing.T) {
	t.Run("hx get preserves existing vary and inner token-add does not duplicate", func(t *testing.T) {
		inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			addVaryToken(w.Header(), "HX-Request")
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Cache-Control", "no-store")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("fragment-body"))
		})
		h := htmxCacheHeaders(inner)
		req := httptest.NewRequest(http.MethodGet, "/item-sets?set_diff=new_in_forever", nil)
		req.Header.Set("HX-Request", "true")
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		// Simulate upstream compression proxy / handler pre-setting Vary: Accept-Encoding.
		rec.Header().Set("Vary", "Accept-Encoding")
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if rec.Body.String() != "fragment-body" {
			t.Errorf("body = %q, want fragment-body", rec.Body.String())
		}
		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
			t.Errorf("Cache-Control = %q, want no-store", cc)
		}
		if n := htmxCacheTestTokenCount(rec.Header(), "Vary", "HX-Request"); n != 1 {
			t.Errorf("Vary HX-Request token count = %d, want 1 (Vary=%v)", n, rec.Header().Values("Vary"))
		}
		if n := htmxCacheTestTokenCount(rec.Header(), "Vary", "Accept-Encoding"); n < 1 {
			t.Errorf("Vary missing Accept-Encoding: %v", rec.Header().Values("Vary"))
		}
		if n := htmxCacheTestTokenCount(rec.Header(), "Vary", "Origin"); n != 1 {
			t.Errorf("Vary Origin not preserved: %v", rec.Header().Values("Vary"))
		}
	})

	t.Run("case-insensitive pre-existing vary token not duplicated", func(t *testing.T) {
		h := htmxCacheHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		req := httptest.NewRequest(http.MethodGet, "/rares", nil)
		req.Header.Set("HX-Request", "true")
		rec := httptest.NewRecorder()
		rec.Header().Add("Vary", "accept-encoding, hx-request")
		h.ServeHTTP(rec, req)
		if n := htmxCacheTestTokenCount(rec.Header(), "Vary", "HX-Request"); n != 1 {
			t.Errorf("Vary HX-Request count = %d, want 1 (Vary=%v)", n, rec.Header().Values("Vary"))
		}
		if n := htmxCacheTestTokenCount(rec.Header(), "Vary", "Accept-Encoding"); n != 1 {
			t.Errorf("Vary Accept-Encoding count = %d, want 1", n)
		}
	})

	t.Run("non-hx get adds vary but never touches cache-control", func(t *testing.T) {
		for _, innerCC := range []string{"", "public, max-age=42"} {
			inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if innerCC != "" {
					w.Header().Set("Cache-Control", innerCC)
				}
				w.Header().Add("Vary", "Accept-Encoding")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("full-page"))
			})
			h := htmxCacheHeaders(inner)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/consumables", nil))
			if got := rec.Header().Get("Cache-Control"); got != innerCC {
				t.Errorf("non-HX Cache-Control = %q, want %q", got, innerCC)
			}
			if n := htmxCacheTestTokenCount(rec.Header(), "Vary", "HX-Request"); n != 1 {
				t.Errorf("non-HX Vary HX-Request count = %d, want 1 (Vary=%v)", n, rec.Header().Values("Vary"))
			}
			if n := htmxCacheTestTokenCount(rec.Header(), "Vary", "Accept-Encoding"); n != 1 {
				t.Errorf("Vary Accept-Encoding count = %d, want 1 (Vary=%v)", n, rec.Header().Values("Vary"))
			}
			if rec.Body.String() != "full-page" {
				t.Errorf("body = %q, want full-page", rec.Body.String())
			}
		}
	})

	t.Run("hx-request header value other than true leaves cache-control alone", func(t *testing.T) {
		h := htmxCacheHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=10")
		}))
		req := httptest.NewRequest(http.MethodGet, "/dungeons", nil)
		req.Header.Set("HX-Request", "false")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=10" {
			t.Errorf("Cache-Control = %q, want public, max-age=10", got)
		}
		if n := htmxCacheTestTokenCount(rec.Header(), "Vary", "HX-Request"); n != 1 {
			t.Errorf("Vary HX-Request count = %d, want 1", n)
		}
	})

	t.Run("head request on non-excluded path handled like get", func(t *testing.T) {
		h := htmxCacheHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
		req := httptest.NewRequest(http.MethodHead, "/reputation", nil)
		req.Header.Set("HX-Request", "true")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNoContent {
			t.Errorf("status = %d, want 204 (middleware must not touch status)", rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
			t.Errorf("HEAD HX Cache-Control = %q, want no-store", cc)
		}
		if n := htmxCacheTestTokenCount(rec.Header(), "Vary", "HX-Request"); n != 1 {
			t.Errorf("HEAD HX Vary HX-Request count = %d, want 1", n)
		}
	})

	t.Run("non-get-head methods untouched", func(t *testing.T) {
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodOptions, http.MethodDelete} {
			h := htmxCacheHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "private")
			}))
			req := httptest.NewRequest(method, "/items", nil)
			req.Header.Set("HX-Request", "true")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if got := rec.Header().Get("Cache-Control"); got != "private" {
				t.Errorf("%s Cache-Control = %q, want private", method, got)
			}
			if n := htmxCacheTestTokenCount(rec.Header(), "Vary", "HX-Request"); n != 0 {
				t.Errorf("%s Vary HX-Request count = %d, want 0", method, n)
			}
		}
	})

	t.Run("excluded asset and non-html paths keep inner cache-control byte-for-byte", func(t *testing.T) {
		cases := []struct{ path, cc string }{
			{"/static/app.css", "public, max-age=3600"},
			{"/embed/tooltips.js", "public, max-age=300"},
			{"/embed/tooltip/item-stats/19019", "public, max-age=300"},
			{"/map-art/zone/art/1458.png", "public, max-age=604800, immutable"},
			{"/icons/1.png", "public, max-age=604800, immutable"},
			{"/model-files/models/item/1.glb", "public, max-age=31536000, immutable"},
			{"/talent-art/composites/x.png", "public, max-age=604800, immutable"},
			{"/api/v1/items/1", "public, max-age=300"},
			{"/api/v1/openapi.json", "public, max-age=300"},
			{"/admin/jobs", "no-cache"},
			{"/debug/pprof/", "no-cache"},
			{"/favicon.ico", "public, max-age=86400"},
			{"/robots.txt", ""},
			{"/sitemap.xml", ""},
			{"/sitemap-pages.xml", "public, max-age=60"},
		}
		for _, tc := range cases {
			h := htmxCacheHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.cc != "" {
					w.Header().Set("Cache-Control", tc.cc)
				}
				w.Header().Add("Vary", "Origin")
			}))
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Header.Set("HX-Request", "true")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if got := rec.Header().Get("Cache-Control"); got != tc.cc {
				t.Errorf("excluded %s Cache-Control = %q, want exact %q", tc.path, got, tc.cc)
			}
			if n := htmxCacheTestTokenCount(rec.Header(), "Vary", "HX-Request"); n != 0 {
				t.Errorf("excluded %s Vary HX-Request count = %d, want 0 (Vary=%v)", tc.path, n, rec.Header().Values("Vary"))
			}
			if n := htmxCacheTestTokenCount(rec.Header(), "Vary", "Origin"); n != 1 {
				t.Errorf("excluded %s Vary Origin lost: %v", tc.path, rec.Header().Values("Vary"))
			}
		}
	})
}

func TestHtmxCacheHeadersWiredInRouters(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Mirror records.go setBrowseVaryHXRequest token-idempotent behavior.
		addVaryToken(w.Header(), "HX-Request")
		if r.Header.Get("HX-Request") == "true" {
			w.Header().Set("Cache-Control", "no-store")
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<div id=\"browse-results\">ok</div>"))
	})
	assetHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=300")
		_, _ = w.Write([]byte("asset"))
	})
	routes := []Route{
		{Method: http.MethodGet, Pattern: "/item-sets", Handler: handler},
		{Method: http.MethodGet, Pattern: "/api/v1/items/{id}", Handler: assetHandler},
	}

	builders := map[string]func() http.Handler{
		"NewRouter": func() http.Handler {
			return NewRouter(nil, routes)
		},
		"NewRouterWithPinger": func() http.Handler {
			return NewRouterWithPinger(nil, nil, routes)
		},
	}

	for name, build := range builders {
		t.Run(name, func(t *testing.T) {
			router := build()

			hxReq := httptest.NewRequest(http.MethodGet, "/item-sets?set_diff=new_in_forever", nil)
			hxReq.Header.Set("HX-Request", "true")
			hxRec := httptest.NewRecorder()
			router.ServeHTTP(hxRec, hxReq)
			if hxRec.Code != http.StatusOK {
				t.Fatalf("HX status = %d, want 200", hxRec.Code)
			}
			if !strings.Contains(hxRec.Header().Get("Cache-Control"), "no-store") {
				t.Errorf("HX Cache-Control = %q, want no-store", hxRec.Header().Get("Cache-Control"))
			}
			if n := htmxCacheTestTokenCount(hxRec.Header(), "Vary", "HX-Request"); n != 1 {
				t.Errorf("HX Vary HX-Request count = %d, want 1 (Vary=%v)", n, hxRec.Header().Values("Vary"))
			}
			if hxRec.Body.String() != "<div id=\"browse-results\">ok</div>" {
				t.Errorf("HX body = %q", hxRec.Body.String())
			}

			fullRec := httptest.NewRecorder()
			router.ServeHTTP(fullRec, httptest.NewRequest(http.MethodGet, "/item-sets", nil))
			if fullRec.Code != http.StatusOK {
				t.Fatalf("full status = %d, want 200", fullRec.Code)
			}
			if n := htmxCacheTestTokenCount(fullRec.Header(), "Vary", "HX-Request"); n != 1 {
				t.Errorf("full Vary HX-Request count = %d, want 1 (Vary=%v)", n, fullRec.Header().Values("Vary"))
			}
			if strings.Contains(fullRec.Header().Get("Cache-Control"), "no-store") {
				t.Errorf("full Cache-Control = %q, want no no-store on non-HX", fullRec.Header().Get("Cache-Control"))
			}

			apiReq := httptest.NewRequest(http.MethodGet, "/api/v1/items/1", nil)
			apiReq.Header.Set("HX-Request", "true")
			apiRec := httptest.NewRecorder()
			router.ServeHTTP(apiRec, apiReq)
			if got := apiRec.Header().Get("Cache-Control"); got != "public, max-age=300" {
				t.Errorf("api HX Cache-Control = %q, want public, max-age=300", got)
			}
		})
	}
}
