package diff

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBuildDiffJSONValidationErrors400(t *testing.T) {
	pa, pb := buildDiffBaseFixture(t)
	buildDiffSetEnv(t, pa, pb)

	jsonCases := []struct {
		target string
		want   string
	}{
		{"/diff?mode=build&format=json&view=bogus", "view must be directional or omitted"},
		{"/diff?mode=build&format=json&page=abc", "page must be a positive whole number"},
		{"/diff?mode=build&format=json&page=0", "page must be a positive whole number"},
		{"/diff?mode=build&format=json&table=NotATable", "table is not one of the compared build-diff tables"},
		{"/diff?mode=build&format=json&table=Spell;DROP", "invalid query string"},
	}
	for _, tc := range jsonCases {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		w := httptest.NewRecorder()
		handleDiff(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", tc.target, w.Code)
		}
		if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("%s: Content-Type = %q, want application/json", tc.target, ct)
		}
		var body map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Errorf("%s: body not valid JSON: %v (body=%q)", tc.target, err, w.Body.String())
			continue
		}
		if got, _ := body["error"].(string); got != tc.want {
			t.Errorf("%s: error = %q, want %q", tc.target, got, tc.want)
		}
	}

	plainCases := []struct {
		target string
		want   string
	}{
		{"/diff?mode=build&view=bogus", "view must be directional or omitted\n"},
		{"/diff?mode=build&page=abc", "page must be a positive whole number\n"},
		{"/diff?mode=build&page=0", "page must be a positive whole number\n"},
		{"/diff?mode=build&table=NotATable", "table is not one of the compared build-diff tables\n"},
		{"/diff?mode=build&table=Spell;DROP", "invalid query string\n"},
	}
	for _, tc := range plainCases {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		w := httptest.NewRecorder()
		handleDiff(w, req)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", tc.target, w.Code)
		}
		if ct := w.Header().Get("Content-Type"); ct != "text/plain; charset=utf-8" {
			t.Errorf("%s: Content-Type = %q, want text/plain; charset=utf-8", tc.target, ct)
		}
		if got := w.Body.String(); got != tc.want {
			t.Errorf("%s: body = %q, want %q", tc.target, got, tc.want)
		}
	}
}
