package apiv1

import (
	"encoding/json"
	"math"
	"testing"
)

// TestRecordBaseSourcesSchemaAllowsVendorIntegerAndItemArray pins the shared
// RecordBase.fields.sources contract: item records carry an array of source
// rows, while vendor records carry an integer source count (possibly null when
// absent, since rec.Sources is *int64). The schema must accept both shapes via
// a disjoint two-branch oneOf without loosening item validation.
func TestRecordBaseSourcesSchemaAllowsVendorIntegerAndItemArray(t *testing.T) {
	var spec map[string]any
	if err := json.Unmarshal(openapiSpecJSON, &spec); err != nil {
		t.Fatalf("parse embedded openapi.json: %v", err)
	}
	root, ok := spec["components"].(map[string]any)["schemas"].(map[string]any)
	if !ok {
		t.Fatal("openapi.json missing components.schemas")
	}
	recordBase, ok := root["RecordBase"].(map[string]any)
	if !ok {
		t.Fatal("openapi.json missing RecordBase schema")
	}
	fieldsSchema, ok := recordBase["properties"].(map[string]any)["fields"].(map[string]any)
	if !ok {
		t.Fatal("RecordBase missing properties.fields schema")
	}
	if fieldsSchema["additionalProperties"] != true {
		t.Fatalf("RecordBase.fields.additionalProperties = %v, want true (pinned)", fieldsSchema["additionalProperties"])
	}
	props, ok := fieldsSchema["properties"].(map[string]any)
	if !ok {
		t.Fatal("RecordBase.fields missing properties")
	}
	sources, ok := props["sources"].(map[string]any)
	if !ok {
		t.Fatal("RecordBase.fields.properties missing sources schema")
	}
	if _, has := sources["type"]; has {
		t.Errorf("RecordBase.fields.properties.sources has top-level type %v alongside oneOf; branches must carry the types", sources["type"])
	}
	branches, ok := sources["oneOf"].([]any)
	if !ok || len(branches) != 2 {
		t.Fatalf("RecordBase.fields.properties.sources oneOf = %v, want 2 branches", sources["oneOf"])
	}
	arrayBranch, ok := branches[0].(map[string]any)
	if !ok || arrayBranch["type"] != "array" {
		t.Fatalf("sources oneOf[0] = %v, want {type: array}", branches[0])
	}
	if _, has := arrayBranch["items"]; !has {
		t.Errorf("sources array branch missing items schema")
	}
	intBranch, ok := branches[1].(map[string]any)
	if !ok {
		t.Fatalf("sources oneOf[1] = %v, want object branch", branches[1])
	}
	intTypes, ok := intBranch["type"].([]any)
	if !ok {
		t.Fatalf("sources integer branch type = %v, want [integer, null]", intBranch["type"])
	}
	hasInteger, hasNull := false, false
	for _, tv := range intTypes {
		switch tv {
		case "integer":
			hasInteger = true
		case "null":
			hasNull = true
		}
	}
	if !hasInteger || !hasNull {
		t.Fatalf("sources integer branch type = %v, want [integer, null]", intTypes)
	}

	if !matchesSchema([]any{}, sources, root) {
		t.Errorf("empty item sources array must match sources schema")
	}
	if !matchesSchema(float64(1), sources, root) {
		t.Errorf("vendor integer sources must match sources schema")
	}
	if !matchesSchema(nil, sources, root) {
		t.Errorf("null vendor sources must match sources schema")
	}
	if matchesSchema("bad", sources, root) {
		t.Errorf("string sources must not match sources schema")
	}
	if got := oneOfMatches([]any{}, sources, root); got != 1 {
		t.Errorf("item array matches %d oneOf branches, want 1", got)
	}
	if got := oneOfMatches(float64(1), sources, root); got != 1 {
		t.Errorf("vendor integer matches %d oneOf branches, want 1", got)
	}
	if got := oneOfMatches(nil, sources, root); got != 1 {
		t.Errorf("vendor null matches %d oneOf branches, want 1", got)
	}
}

// matchesSchema implements the small JSON Schema subset needed by the sources
// schema: type (string or string-array incl. "null"), oneOf (exactly one
// branch), items, and $ref into the components.schemas map.
func matchesSchema(val any, schema map[string]any, root map[string]any) bool {
	if schema == nil {
		return true
	}
	if ref, ok := schema["$ref"].(string); ok {
		name := ref
		if idx := lastIndexByte(ref, '/'); idx >= 0 {
			name = ref[idx+1:]
		}
		target, ok := root[name].(map[string]any)
		if !ok {
			return false
		}
		return matchesSchema(val, target, root)
	}
	if _, ok := schema["oneOf"].([]any); ok {
		if oneOfMatches(val, schema, root) != 1 {
			return false
		}
	}
	if t, ok := schema["type"]; ok {
		if !matchesSchemaType(val, t) {
			return false
		}
	}
	if items, ok := schema["items"].(map[string]any); ok {
		if arr, ok := val.([]any); ok {
			for _, item := range arr {
				if !matchesSchema(item, items, root) {
					return false
				}
			}
		}
	}
	return true
}

// oneOfMatches counts how many oneOf branches of schema match val; it returns
// -1 when schema has no oneOf.
func oneOfMatches(val any, schema map[string]any, root map[string]any) int {
	branches, ok := schema["oneOf"].([]any)
	if !ok {
		return -1
	}
	hits := 0
	for _, raw := range branches {
		branch, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if matchesSchema(val, branch, root) {
			hits++
		}
	}
	return hits
}

func matchesSchemaType(val any, t any) bool {
	types := []string{}
	switch x := t.(type) {
	case string:
		types = append(types, x)
	case []any:
		for _, e := range x {
			if s, ok := e.(string); ok {
				types = append(types, s)
			}
		}
	}
	for _, typ := range types {
		switch typ {
		case "null":
			if val == nil {
				return true
			}
		case "array":
			if _, ok := val.([]any); ok {
				return true
			}
		case "integer":
			if f, ok := schemaNumeric(val); ok && f == math.Trunc(f) {
				return true
			}
		case "number":
			if _, ok := schemaNumeric(val); ok {
				return true
			}
		case "string":
			if _, ok := val.(string); ok {
				return true
			}
		case "boolean":
			if _, ok := val.(bool); ok {
				return true
			}
		case "object":
			if _, ok := val.(map[string]any); ok {
				return true
			}
		}
	}
	return false
}

func schemaNumeric(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

func lastIndexByte(s string, b byte) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == b {
			return i
		}
	}
	return -1
}
