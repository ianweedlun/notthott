package apiv1

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestOpenAPIMetaTruth pins the served OpenAPI document's top-level metadata:
// generated clients must default to the canonical public production origin
// (never the placeholder example.invalid host), and info.description must
// describe the actual (42-path) surface rather than the stale
// "deliberately small" vertical-slice text. Parsing the whole embedded
// document here also proves paths/components survive the metadata edit.
func TestOpenAPIMetaTruth(t *testing.T) {
	if strings.Contains(string(openapiSpecJSON), "example.invalid") {
		t.Fatal("openapi.json contains placeholder host example.invalid")
	}
	var doc map[string]any
	if err := json.Unmarshal(openapiSpecJSON, &doc); err != nil {
		t.Fatalf("parse embedded openapi.json: %v", err)
	}

	servers, ok := doc["servers"].([]any)
	if !ok || len(servers) == 0 {
		t.Fatalf("openapi.json servers missing or empty: %v", doc["servers"])
	}
	first, ok := servers[0].(map[string]any)
	if !ok {
		t.Fatalf("openapi.json servers[0] is not an object: %v", servers[0])
	}
	if got := first["url"]; got != "https://notthott.bot" {
		t.Fatalf("openapi.json servers[0].url = %v, want https://notthott.bot", got)
	}

	info, ok := doc["info"].(map[string]any)
	if !ok {
		t.Fatal("openapi.json missing info object")
	}
	desc, _ := info["description"].(string)
	if len(desc) <= 40 {
		t.Fatalf("openapi.json info.description too short (%d chars): %q", len(desc), desc)
	}
	if strings.Contains(desc, "deliberately small") {
		t.Fatalf("openapi.json info.description still claims the surface is deliberately small: %q", desc)
	}
	if title, _ := info["title"].(string); title == "" {
		t.Fatal("openapi.json info.title empty")
	}
	if version, _ := info["version"].(string); version == "" {
		t.Fatal("openapi.json info.version empty")
	}

	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		t.Fatal("openapi.json missing paths")
	}
	if len(paths) < 40 {
		t.Fatalf("openapi.json paths count = %d, want >= 40 (actual spec has 42)", len(paths))
	}
	t.Logf("openapi.json paths count = %d", len(paths))

	components, ok := doc["components"].(map[string]any)
	if !ok {
		t.Fatal("openapi.json missing components")
	}
	schemas, ok := components["schemas"].(map[string]any)
	if !ok || len(schemas) == 0 {
		t.Fatalf("openapi.json components.schemas missing or empty: %v", components["schemas"])
	}
}
