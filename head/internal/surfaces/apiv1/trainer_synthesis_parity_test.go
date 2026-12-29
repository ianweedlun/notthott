package apiv1

import (
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Shared rules-v1.6 trainer_service fixture (same JSON literal used by
// askengine/trainer_synthesis_parity_test.go): API taught_by_total must equal
// the Ask trainer count for the same synthesized relation statement.
const trainerSynthParityFixture = `[
	{"npc_id":3047,"spell_id":116,"level":0,"rank_text":"Rank 1","costs":{"6":90},"derivation":"per_npc_recorded","eg_observed":true,"source_layer":"annot:foreverfraddons","source_build":"1.60.1.71542","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","sources":[{"layer":"annot:foreverfraddons","build":"1.60.1.71542","provenance":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / tspell.learn","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","cost_copper":100,"level":4},{"layer":"world:eglink","build":"1.60.1.71542","provenance":"world:eglink trainers.json","attribution":"Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0."}]},
	{"npc_id":331,"spell_id":116,"level":4,"cost_copper":100,"derivation":"per_npc_recorded","source_layer":"annot:foreverfraddons","source_build":"1.60.1.71542","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","sources":[{"layer":"annot:foreverfraddons","build":"1.60.1.71542","provenance":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / tspell.learn","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","cost_copper":100,"level":4}]},
	{"npc_id":4568,"spell_id":116,"level":0,"rank_text":"Rank 1","costs":{"6":90},"derivation":"per_npc_recorded","eg_observed":true,"source_layer":"annot:foreverfraddons","source_build":"1.60.1.71542","sources":[{"layer":"annot:foreverfraddons","build":"1.60.1.71542","provenance":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / tspell.learn","cost_copper":100,"level":4},{"layer":"world:eglink","build":"1.60.1.71542","provenance":"world:eglink trainers.json"}]}
]`

func TestAPITaughtByMatchesSynthesizedRelationFixture(t *testing.T) {
	stmts := []oracle2.StatementRow{
		{
			Kind: "trainer_service", EntityID: "116", Property: "trainers",
			ValueJSON:   trainerSynthParityFixture,
			Rank:        "normal",
			Layer:       "oracle:synth-trainer",
			TargetBuild: "1.60.1.71619",
			Source:      "oracle:synth-trainer trainer-synthesis-v1.6",
		},
		{
			Kind: "trainer_service", EntityID: "116", Property: "synthesis",
			ValueJSON:   `{"rule":"trainer-synthesis-v1.6.1","exact_layer":"annot:foreverfraddons","exact_build":"1.60.1.71542","slice_build":"2026-12-29","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","trainer_count":3,"per_npc_recorded_count":3,"eg_observed_count":2,"excluded_count":0}`,
			Rank:        "normal",
			Layer:       "oracle:synth-trainer",
			TargetBuild: "1.60.1.71619",
			Source:      "oracle:synth-trainer trainer-synthesis-v1.6",
		},
	}
	sq := fakeSpellLearnQuerier{stmts: stmts}
	fields := map[string]any{}
	attachSectionTaughtBy(context.Background(), sq, "116", stmts, fields)
	rows, ok := fields["taught_by"].([]map[string]any)
	if !ok || len(rows) != 3 {
		t.Fatalf("taught_by rows = %#v, want 3", fields["taught_by"])
	}
	if fields["taught_by_total"].(int) != 3 {
		t.Fatalf("taught_by_total = %v, want 3 (must equal Ask trainer count 3)", fields["taught_by_total"])
	}
	r0 := rows[0]
	if r0["npc_id"].(int64) != 3047 || r0["derivation"] != "per_npc_recorded" ||
		r0["eg_observed"] != true || r0["source_layer"] != "annot:foreverfraddons" ||
		r0["source_build"] != "1.60.1.71542" || r0["cost_text"] != "6: 90c" {
		t.Errorf("row0 = %#v", r0)
	}
	sources, ok := r0["sources"].([]map[string]any)
	if !ok || len(sources) != 2 || sources[0]["layer"] != "annot:foreverfraddons" || sources[1]["layer"] != "world:eglink" {
		t.Errorf("row0 sources = %#v", r0["sources"])
	}
	r1 := rows[1]
	if r1["npc_id"].(int64) != 331 || r1["cost_text"] != "1s" || !strings.Contains(r1["attribution"].(string), "foreverfraddons/forever-db") {
		t.Errorf("row1 = %#v", r1)
	}
	synth, ok := fields["taught_by_synthesis"].(map[string]any)
	if !ok || synth["exact_layer"] != "annot:foreverfraddons" || synth["exact_build"] != "1.60.1.71542" {
		t.Errorf("taught_by_synthesis = %#v", fields["taught_by_synthesis"])
	}
	if _, has := fields["taught_by_synthesis"].(map[string]any)["excluded_count"]; !has {
		t.Errorf("taught_by_synthesis missing excluded_count")
	}
}
