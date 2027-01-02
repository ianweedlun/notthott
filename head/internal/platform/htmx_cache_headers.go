package platform

import (
	"net/http"
	"strings"
)

var htmxCacheExcludedPrefixes = []string{
	"/api/",
	"/admin/",
	"/debug/",
	"/static/",
	"/icons/",
	"/map-art/",
	"/model-files/",
	"/talent-art/",
	"/embed/",
}

// htmxCacheExcludedPath reports non-HTML/asset paths whose Cache-Control and Vary
// headers must not be altered by the browse htmx cache middleware.
func htmxCacheExcludedPath(p string) bool {
	for _, prefix := range htmxCacheExcludedPrefixes {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return p == "/favicon.ico" || p == "/robots.txt" || strings.HasSuffix(p, ".xml")
}

// addVaryToken appends token to Vary unless it already appears (case-insensitive,
// across comma-separated tokens in all Vary values), preserving existing tokens.
func addVaryToken(h http.Header, token string) {
	for _, v := range h.Values("Vary") {
		for _, tok := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), token) {
				return
			}
		}
	}
	h.Add("Vary", token)
}

// htmxCacheHeaders keeps browser caches from reusing an htmx fragment response for
// a full-document navigation (and vice versa) on HTML GET/HEAD requests. It writes
// only Vary and, for HX-Request: true, Cache-Control: no-store before next runs;
// it never buffers bodies or touches status codes.
func htmxCacheHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && !htmxCacheExcludedPath(r.URL.Path) {
			h := w.Header()
			addVaryToken(h, "HX-Request")
			if r.Header.Get("HX-Request") == "true" {
				h.Set("Cache-Control", "no-store")
			}
		}
		next.ServeHTTP(w, r)
	})
}
