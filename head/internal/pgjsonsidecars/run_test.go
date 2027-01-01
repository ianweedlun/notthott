package pgjsonsidecars

import (
	"encoding/json"
	"testing"
)

func TestMetaTextOf(t *testing.T) {
	if got := metaTextOf(json.RawMessage(`"npc-icons/v1"`)); got != "npc-icons/v1" {
		t.Fatalf("string meta_text = %v, want npc-icons/v1", got)
	}
	if got := metaTextOf(json.RawMessage(`1`)); got != nil {
		t.Fatalf("number meta_text = %v, want nil", got)
	}
	if got := metaTextOf(json.RawMessage(`{"a":1}`)); got != nil {
		t.Fatalf("object meta_text = %v, want nil", got)
	}
}

func TestContentDigestDeterministic(t *testing.T) {
	rows := [][]any{{int64(1), "a"}, {int64(2), "b"}}
	if contentDigest(rows) != contentDigest(rows) {
		t.Fatal("digest not deterministic")
	}
}

func TestGapExtraJSON(t *testing.T) {
	m := map[string]json.RawMessage{
		"id":         json.RawMessage(`"x"`),
		"title":      json.RawMessage(`"t"`),
		"workaround": json.RawMessage(`"w"`),
		"next_step":  json.RawMessage(`"n"`),
		"sort_idx":   json.RawMessage(`3`),
	}
	var extra map[string]string
	if err := json.Unmarshal([]byte(gapExtraJSON(m)), &extra); err != nil {
		t.Fatal(err)
	}
	if len(extra) != 2 || extra["workaround"] != "w" || extra["next_step"] != "n" {
		t.Fatalf("extra = %v", extra)
	}
}
