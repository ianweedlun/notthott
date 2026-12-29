package events

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

// TestHolidaysRedirectsToEvents pins the /holidays alias: a permanent redirect
// to /events, leaving the events surface and its content untouched.
func TestHolidaysRedirectsToEvents(t *testing.T) {
	router := chi.NewRouter()
	for _, rt := range Routes() {
		router.Method(rt.Method, rt.Pattern, rt.Handler)
	}
	for _, target := range []string{"/holidays"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusMovedPermanently {
			t.Fatalf("%s = %d, want 301", target, rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "/events" {
			t.Fatalf("%s Location = %q, want /events", target, loc)
		}
	}
}
