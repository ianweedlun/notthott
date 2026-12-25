package oracle

import (
	"encoding/json"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/pipeline/cjber"
	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
	"github.com/ianweedlun/notthott/head/internal/pipeline/polestar"
	"github.com/ianweedlun/notthott/head/internal/pipeline/questie"
)

// TestBuilderProvenanceLayerBuildAndArrays is the offline regression test for
// Q1 RED-1/RED-5: addBase must stamp the importer layer and its pinned build
// (not client/1.60.1.71619), and array values must be stored as JSON arrays
// rather than double-encoded JSON strings.
func TestBuilderProvenanceLayerBuildAndArrays(t *testing.T) {
	b := newBuilder(DefaultTargetBuild)

	cases := []struct {
		src        string
		wantLayer  string
		wantBuild  string
		wantSource string
	}{
		{questie.Layer, questie.Layer, questie.TargetBuild, questie.Layer},
		{polestar.Layer, polestar.Layer, polestar.TargetBuild, polestar.Layer},
		{eglink.Layer, eglink.Layer, eglink.TargetBuild, eglink.Layer},
		{"client", "client", DefaultTargetBuild, "client"},
		{"client:AreaTable.AreaName_lang", "client", DefaultTargetBuild, "client:AreaTable.AreaName_lang"},
	}
	for i, tc := range cases {
		if err := b.addBase("quest", int64(i+1), "title", "x", tc.src); err != nil {
			t.Fatalf("addBase(%s): %v", tc.src, err)
		}
		st := b.stmts[len(b.stmts)-1]
		if st.Layer != tc.wantLayer {
			t.Errorf("src %q layer = %q, want %q", tc.src, st.Layer, tc.wantLayer)
		}
		if st.TargetBuild != tc.wantBuild {
			t.Errorf("src %q target_build = %q, want %q", tc.src, st.TargetBuild, tc.wantBuild)
		}
		if got, _ := st.Source.(string); got != tc.wantSource {
			t.Errorf("src %q source = %v, want %q", tc.src, st.Source, tc.wantSource)
		}
	}

	// annot:cjber pins to the annotation source build.
	if err := b.addBase("dungeon", 70, "entrance", map[string]any{"x": 1.5}, cjber.Layer); err != nil {
		t.Fatalf("addBase(cjber): %v", err)
	}
	cj := b.stmts[len(b.stmts)-1]
	if cj.Layer != cjber.Layer || cj.TargetBuild != cjber.SourceBuild {
		t.Errorf("cjber layer/build = %q/%q, want %q/%q", cj.Layer, cj.TargetBuild, cjber.Layer, cjber.SourceBuild)
	}

	// Array values are stored as JSON arrays, never as quoted JSON strings.
	if err := b.addBase("quest", 5, "reputation_rewards", [][]int64{{72, 25}}, questie.Layer); err != nil {
		t.Fatalf("addBase(array): %v", err)
	}
	arr := b.stmts[len(b.stmts)-1]
	if arr.ValueJSON != "[[72,25]]" {
		t.Errorf("array value_json = %s, want [[72,25]] (not a quoted JSON string)", arr.ValueJSON)
	}
	var asJSON any
	if err := json.Unmarshal([]byte(arr.ValueJSON), &asJSON); err != nil {
		t.Fatalf("array value_json is not valid JSON: %v", err)
	}
	if _, ok := asJSON.([]any); !ok {
		t.Errorf("array value_json decodes to %T, want []any", asJSON)
	}

	// Conflict rows carry the losing layer and its pinned build; the qualifier
	// names the winning layer so it agrees with the winner row.
	if err := b.addConflict("quest", 5, "reputation_rewards", questie.Layer, polestar.Layer, [][]int64{{72, 25}}); err != nil {
		t.Fatalf("addConflict: %v", err)
	}
	cs := b.stmts[len(b.stmts)-1]
	if cs.Layer != polestar.Layer || cs.TargetBuild != polestar.TargetBuild {
		t.Errorf("conflict layer/build = %q/%q, want %q/%q", cs.Layer, cs.TargetBuild, polestar.Layer, polestar.TargetBuild)
	}
	if cs.ValueJSON != "[[72,25]]" {
		t.Errorf("conflict value_json = %s, want [[72,25]]", cs.ValueJSON)
	}
	q := b.quals[len(b.quals)-1]
	if q.ValueJSON != `"world:questie"` {
		t.Errorf("conflict_with_layer = %s, want \"world:questie\"", q.ValueJSON)
	}
}
