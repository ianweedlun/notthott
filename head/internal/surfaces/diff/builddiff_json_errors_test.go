package diff

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestBuildDiffJSONValidationErrors400(t *testing.T) {
	// Hermetic validation cases (rejected before any sidecar load). The
	// table-whitelist case additionally runs against the seeded sidecars
	// when BUILDDIFF_TEST_PG_DSN is set.
	pool := buildDiffTestPoolMaybe(t)

	type errCase struct {
		target string
		want   string
	}
	jsonCases := []errCase{
		{"/diff?mode=build&format=json&view=bogus", "view must be directional or omitted"},
		{"/diff?mode=build&format=json&page=abc", "page must be a positive whole number"},
		{"/diff?mode=build&format=json&page=0", "page must be a positive whole number"},
		{"/diff?mode=build&format=json&table=Spell;DROP", "invalid query string"},
	}
	plainCases := []errCase{
		{"/diff?mode=build&view=bogus", "view must be directional or omitted\n"},
		{"/diff?mode=build&page=abc", "page must be a positive whole number\n"},
		{"/diff?mode=build&page=0", "page must be a positive whole number\n"},
		{"/diff?mode=build&table=Spell;DROP", "invalid query string\n"},
	}
	if pool != nil {
		jsonCases = append(jsonCases, errCase{"/diff?mode=build&format=json&table=NotATable", "table is not one of the compared build-diff tables"})
		plainCases = append(plainCases, errCase{"/diff?mode=build&table=NotATable", "table is not one of the compared build-diff tables\n"})
	}

	for _, tc := range jsonCases {
		w, _ := buildDiffGetPool(t, tc.target, pool)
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

	for _, tc := range plainCases {
		w, _ := buildDiffGetPool(t, tc.target, pool)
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
