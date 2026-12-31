package apiv1

import (
	"encoding/json"
	"net/http"
	"testing"
)

// TestReputationMinimumBoundsEnforced pins the documented OpenAPI minimums
// on /api/v1/reputation: parent >= 0 and min_rep_quests >= 0 on the factions
// view, faction >= 1 on the quests view. Omitted or empty params must keep
// returning 200 for the unfiltered/boundary cases.
func TestReputationMinimumBoundsEnforced(t *testing.T) {
	store := newFixtureStore()
	cfg := Config{Limiter: NewRateLimiter(), AskRateLimit: 1000}

	okCases := []string{
		"/api/v1/reputation",
		"/api/v1/reputation?parent=0",
		"/api/v1/reputation?min_rep_quests=0",
		"/api/v1/reputation?parent=2",
		"/api/v1/reputation?view=quests",
		"/api/v1/reputation?view=quests&faction=72",
	}
	for _, path := range okCases {
		code, body, _ := doRouter(t, store, cfg, path)
		if code != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%v, want 200", path, code, body)
		}
	}

	badCases := []struct {
		path    string
		wantErr string
	}{
		{"/api/v1/reputation?parent=-1", "invalid_parent"},
		{"/api/v1/reputation?view=factions&parent=-1", "invalid_parent"},
		{"/api/v1/reputation?min_rep_quests=-1", "invalid_min_rep_quests"},
		{"/api/v1/reputation?view=factions&min_rep_quests=-1", "invalid_min_rep_quests"},
		{"/api/v1/reputation?view=quests&faction=0", "invalid_faction"},
		{"/api/v1/reputation?view=quests&faction=-5", "invalid_faction"},
		{"/api/v1/reputation?parent=abc", "invalid_parent"},
		{"/api/v1/reputation?min_rep_quests=abc", "invalid_min_rep_quests"},
		{"/api/v1/reputation?view=quests&faction=abc", "invalid_faction"},
	}
	for _, tc := range badCases {
		code, body, _ := doRouter(t, store, cfg, tc.path)
		if code != http.StatusBadRequest {
			t.Fatalf("GET %s status=%d body=%v, want 400", tc.path, code, body)
		}
		if got, _ := body["error"].(string); got != tc.wantErr {
			t.Fatalf("GET %s error=%v, want %q", tc.path, body["error"], tc.wantErr)
		}
		detail, _ := body["detail"].(string)
		if detail == "" {
			t.Fatalf("GET %s missing non-empty detail: %v", tc.path, body)
		}
		validateSchema(t, body, "Error")
	}
}

// TestReputationMinimumOpenAPISpecAlignment pins the embedded OpenAPI spec
// fix: /api/v1/corrections page no longer contradicts its own description
// (values <1 or non-integer default to 1, never 400), while the reputation
// param minimums stay in the spec and match the runtime checks.
func TestReputationMinimumOpenAPISpecAlignment(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal(openapiSpecJSON, &doc); err != nil {
		t.Fatalf("unmarshal embedded openapi.json: %v", err)
	}
	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		t.Fatal("openapi paths missing")
	}
	paramsOf := func(path string) []any {
		t.Helper()
		item, ok := paths[path].(map[string]any)
		if !ok {
			t.Fatalf("openapi path %s missing", path)
		}
		get, ok := item["get"].(map[string]any)
		if !ok {
			t.Fatalf("openapi path %s get missing", path)
		}
		params, ok := get["parameters"].([]any)
		if !ok {
			t.Fatalf("openapi path %s parameters missing", path)
		}
		return params
	}
	findParam := func(path, name string) map[string]any {
		t.Helper()
		for _, raw := range paramsOf(path) {
			p, _ := raw.(map[string]any)
			if p["name"] == name {
				return p
			}
		}
		t.Fatalf("openapi path %s param %s missing", path, name)
		return nil
	}
	schemaOf := func(param map[string]any) map[string]any {
		t.Helper()
		s, ok := param["schema"].(map[string]any)
		if !ok {
			t.Fatalf("param %v schema missing", param["name"])
		}
		return s
	}

	corrPage := schemaOf(findParam("/api/v1/corrections", "page"))
	if _, hasMin := corrPage["minimum"]; hasMin {
		t.Fatalf("/api/v1/corrections page schema still has minimum: %v", corrPage)
	}
	if corrPage["type"] != "integer" {
		t.Fatalf("/api/v1/corrections page schema type=%v, want integer", corrPage["type"])
	}

	checks := []struct {
		name string
		want float64
	}{
		{"faction", 1},
		{"parent", 0},
		{"min_rep_quests", 0},
	}
	for _, tc := range checks {
		sch := schemaOf(findParam("/api/v1/reputation", tc.name))
		minVal, ok := sch["minimum"].(float64)
		if !ok || minVal != tc.want {
			t.Fatalf("/api/v1/reputation %s schema minimum=%v, want %v", tc.name, sch["minimum"], tc.want)
		}
	}
}
