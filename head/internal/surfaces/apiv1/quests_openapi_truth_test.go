package apiv1

import (
	"encoding/json"
	"testing"
)

// TestQuestsOpenAPIParamsMatchLiveTruth pins the live /api/v1/quests contract:
// level_min/level_max accept any non-negative integer (parseLevel clamps quest
// values above 60 to 60), and side accepts any integer (parseSelect keeps any
// whole number; integers outside 0-2 match no quests) or the string "unknown".
// The embedded OpenAPI document must not over-constrain either parameter.
func TestQuestsOpenAPIParamsMatchLiveTruth(t *testing.T) {
	var spec map[string]any
	if err := json.Unmarshal(openapiSpecJSON, &spec); err != nil {
		t.Fatalf("parse embedded openapi.json: %v", err)
	}
	paths, ok := spec["paths"].(map[string]any)
	if !ok {
		t.Fatal("openapi.json missing paths")
	}
	qpath, ok := paths["/api/v1/quests"].(map[string]any)
	if !ok {
		t.Fatal("openapi.json missing /api/v1/quests")
	}
	get, ok := qpath["get"].(map[string]any)
	if !ok {
		t.Fatal("openapi.json missing GET /api/v1/quests")
	}
	rawParams, ok := get["parameters"].([]any)
	if !ok {
		t.Fatal("openapi.json GET /api/v1/quests missing parameters")
	}
	params := map[string]map[string]any{}
	for _, raw := range rawParams {
		p, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := p["name"].(string)
		if p["in"] == "query" {
			params[name] = p
		}
	}

	for _, name := range []string{"level_min", "level_max"} {
		p, ok := params[name]
		if !ok {
			t.Fatalf("openapi.json /api/v1/quests missing query parameter %q", name)
		}
		sch, ok := p["schema"].(map[string]any)
		if !ok {
			t.Fatalf("/api/v1/quests %s missing schema", name)
		}
		if max, has := sch["maximum"]; has {
			t.Errorf("/api/v1/quests %s schema declares maximum %v; live server accepts values above 60 and clamps them to 60", name, max)
		}
		if sch["type"] != "integer" {
			t.Errorf("/api/v1/quests %s schema type = %v, want integer", name, sch["type"])
		}
		if min, ok := sch["minimum"].(float64); !ok || min != 0 {
			t.Errorf("/api/v1/quests %s schema minimum = %v, want 0", name, sch["minimum"])
		}
	}

	p, ok := params["side"]
	if !ok {
		t.Fatal("openapi.json /api/v1/quests missing query parameter \"side\"")
	}
	sch, ok := p["schema"].(map[string]any)
	if !ok {
		t.Fatal("/api/v1/quests side missing schema")
	}
	branches, ok := sch["oneOf"].([]any)
	if !ok || len(branches) != 2 {
		t.Fatalf("/api/v1/quests side schema oneOf = %v, want 2 branches", sch["oneOf"])
	}
	intBranch, ok := branches[0].(map[string]any)
	if !ok || intBranch["type"] != "integer" {
		t.Fatalf("/api/v1/quests side oneOf[0] = %v, want {type: integer}", branches[0])
	}
	if enum, has := intBranch["enum"]; has {
		t.Errorf("/api/v1/quests side integer branch restricts enum to %v; live server accepts any integer", enum)
	}
	strBranch, ok := branches[1].(map[string]any)
	if !ok || strBranch["type"] != "string" {
		t.Fatalf("/api/v1/quests side oneOf[1] = %v, want string branch", branches[1])
	}
	enumVals, ok := strBranch["enum"].([]any)
	if !ok || len(enumVals) != 1 || enumVals[0] != "unknown" {
		t.Errorf("/api/v1/quests side string branch enum = %v, want [\"unknown\"]", strBranch["enum"])
	}
}
