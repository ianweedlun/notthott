package apiv1

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// TestFactionsQuestsOpenAPIErrorSchema pins the embedded OpenAPI contract for
// /api/v1/factions/{factionId}/quests 404: the live handler returns
// {"error":"faction_not_found"}, which conforms to components.schemas.Error,
// while the detail route keeps its not_available FactionRecord 404 body.
func TestFactionsQuestsOpenAPIErrorSchema(t *testing.T) {
	var doc map[string]any
	if err := json.Unmarshal(openapiSpecJSON, &doc); err != nil {
		t.Fatalf("unmarshal embedded openapi.json: %v", err)
	}
	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		t.Fatal("openapi paths missing")
	}
	getOp := func(path string) map[string]any {
		t.Helper()
		item, ok := paths[path].(map[string]any)
		if !ok {
			t.Fatalf("openapi path %s missing", path)
		}
		get, ok := item["get"].(map[string]any)
		if !ok {
			t.Fatalf("openapi path %s get missing", path)
		}
		return get
	}
	refOf404 := func(op map[string]any) string {
		t.Helper()
		responses, ok := op["responses"].(map[string]any)
		if !ok {
			t.Fatal("openapi responses missing")
		}
		r404, ok := responses["404"].(map[string]any)
		if !ok {
			t.Fatal("openapi 404 response missing")
		}
		content, ok := r404["content"].(map[string]any)
		if !ok {
			t.Fatal("openapi 404 content missing")
		}
		appJSON, ok := content["application/json"].(map[string]any)
		if !ok {
			t.Fatal("openapi 404 application/json missing")
		}
		schema, ok := appJSON["schema"].(map[string]any)
		if !ok {
			t.Fatal("openapi 404 schema missing")
		}
		ref, _ := schema["$ref"].(string)
		return ref
	}

	quests := getOp("/api/v1/factions/{factionId}/quests")
	if got := refOf404(quests); got != "#/components/schemas/Error" {
		t.Fatalf("/api/v1/factions/{factionId}/quests 404 $ref = %q, want #/components/schemas/Error", got)
	}
	desc, _ := quests["description"].(string)
	if strings.Contains(desc, "explicit `not_available` faction record") {
		t.Fatalf("quests operation description still claims 404 returns a not_available faction record: %q", desc)
	}
	r404 := quests["responses"].(map[string]any)["404"].(map[string]any)
	r404Desc, _ := r404["description"].(string)
	if strings.Contains(r404Desc, "explicit `not_available` faction record") {
		t.Fatalf("quests 404 description still claims not_available faction record: %q", r404Desc)
	}
	if !strings.Contains(r404Desc, "faction_not_found") {
		t.Fatalf("quests 404 description %q does not mention faction_not_found", r404Desc)
	}

	detail := getOp("/api/v1/factions/{factionId}")
	if got := refOf404(detail); got != "#/components/schemas/FactionRecord" {
		t.Fatalf("/api/v1/factions/{factionId} 404 $ref = %q, want #/components/schemas/FactionRecord", got)
	}
}

// TestDataReleasesInvalidPageType pins /api/v1/data-releases invalid page 400
// bodies: parsed pages echo as integer page (matching Error.page type), and a
// non-numeric page omits the non-parsable echo instead of sending a string.
func TestDataReleasesInvalidPageType(t *testing.T) {
	fx := writePinFixture(t)
	store := newFixtureStore()
	cfg := Config{ReleaseIndexPath: fx.indexPath, Limiter: NewRateLimiter(), AskRateLimit: 1000}

	cases := []struct {
		path     string
		wantPage any // nil => page key must be absent
	}{
		{"/api/v1/data-releases?page=0&page_size=1", float64(0)},
		{"/api/v1/data-releases?page=-1&page_size=1", float64(-1)},
		{"/api/v1/data-releases?page=abc&page_size=1", nil},
	}
	for _, tc := range cases {
		code, body, _ := doRouter(t, store, cfg, tc.path)
		if code != http.StatusBadRequest {
			t.Fatalf("GET %s status=%d body=%v, want 400", tc.path, code, body)
		}
		if got, _ := body["error"].(string); got != "invalid_page" {
			t.Fatalf("GET %s error=%v, want invalid_page", tc.path, body["error"])
		}
		val, exists := body["page"]
		if tc.wantPage == nil {
			if exists {
				t.Fatalf("GET %s page=%#v present, want omitted for non-numeric input", tc.path, val)
			}
		} else {
			if !exists {
				t.Fatalf("GET %s missing page echo, want %v", tc.path, tc.wantPage)
			}
			num, ok := val.(float64)
			if !ok {
				t.Fatalf("GET %s page type=%T (%#v), want numeric JSON integer", tc.path, val, val)
			}
			if num != tc.wantPage.(float64) {
				t.Fatalf("GET %s page=%v, want %v", tc.path, num, tc.wantPage)
			}
		}
		validateSchema(t, body, "Error")
	}

	// Controls: valid page still 200 and out-of-range page still 404 with integer page.
	code, body, _ := doRouter(t, store, cfg, "/api/v1/data-releases?page=1&page_size=1")
	if code != http.StatusOK {
		t.Fatalf("GET /api/v1/data-releases?page=1&page_size=1 status=%d body=%v, want 200", code, body)
	}
	code, body, _ = doRouter(t, store, cfg, "/api/v1/data-releases?page=9999&page_size=1")
	if code != http.StatusNotFound {
		t.Fatalf("GET /api/v1/data-releases?page=9999&page_size=1 status=%d body=%v, want 404", code, body)
	}
	if body["error"] != "page_not_found" {
		t.Fatalf("page=9999 error=%v, want page_not_found", body["error"])
	}
	if num, ok := body["page"].(float64); !ok || num != 9999 {
		t.Fatalf("page=9999 page=%#v, want integer 9999", body["page"])
	}
}

// TestFactionQuestsUnknownFactionErrorBody pins the offline handler response
// for an unknown faction on the quests route: 404 {"error":"faction_not_found"},
// conforming to the Error schema now referenced by the OpenAPI 404 response.
func TestFactionQuestsUnknownFactionErrorBody(t *testing.T) {
	store := newFixtureStore()
	cfg := Config{Limiter: NewRateLimiter(), AskRateLimit: 1000}
	code, body, _ := doRouter(t, store, cfg, "/api/v1/factions/999999999/quests")
	if code != http.StatusNotFound {
		t.Fatalf("GET /api/v1/factions/999999999/quests status=%d body=%v, want 404", code, body)
	}
	if got, _ := body["error"].(string); got != "faction_not_found" {
		t.Fatalf("GET /api/v1/factions/999999999/quests error=%v, want faction_not_found", body["error"])
	}
	validateSchema(t, body, "Error")
}
