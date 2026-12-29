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
	{"npc_id":3047,"spell_id":116,"class_name":"MAGE","level":0,"rank_text":"Rank 1","costs":{"6":90},"derivation":"cross_checked_reference","eg_observed":true,"source_layer":"reference:wowhead-forever","source_build":"1.60.1.71619","sources":[{"layer":"reference:wowhead-forever","build":"1.60.1.71619","provenance":"wowhead-forever cross-reference 2026-12-29","url":"https://www.wowhead.com/forever/spell=116/frostbolt"},{"layer":"world:eglink","build":"1.60.1.71542","provenance":"world:eglink trainers.json"}]},
	{"npc_id":331,"spell_id":116,"class_name":"MAGE","level":4,"cost_copper":100,"derivation":"cross_checked_reference","source_layer":"reference:wowhead-forever","source_build":"1.60.1.71619","attribution":"cjber (GPL-3.0-or-later; CMaNGOS classic-db server-derived)","sources":[{"layer":"reference:wowhead-forever","build":"1.60.1.71619","provenance":"wowhead-forever cross-reference 2026-12-29"},{"layer":"annot:cjber","build":"1.60.1.71542","provenance":"cjber (GPL-3.0-or-later; CMaNGOS classic-db server-derived)"}]},
	{"npc_id":4568,"spell_id":116,"class_name":"MAGE","level":40,"rank_text":"Rank 1","costs":{"6":90},"derivation":"cross_checked_reference","eg_observed":true,"source_layer":"reference:wowhead-forever","source_build":"1.60.1.71619","sources":[{"layer":"reference:wowhead-forever","build":"1.60.1.71619","provenance":"wowhead-forever cross-reference 2026-12-29"},{"layer":"world:eglink","build":"1.60.1.71542","provenance":"world:eglink trainers.json"}]}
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
			ValueJSON:   `{"rule":"trainer-synthesis-v1.6","reference_backed":true,"reference_layer":"reference:wowhead-forever","reference_url":"https://www.wowhead.com/forever/spell=116/frostbolt","reference_retrieved_at":"2026-12-29","reference_target_build":"1.60.1.71619","trainer_count":3,"eg_observed_count":2,"excluded_count":8}`,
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
	if r0["npc_id"].(int64) != 3047 || r0["derivation"] != "cross_checked_reference" ||
		r0["eg_observed"] != true || r0["source_layer"] != "reference:wowhead-forever" ||
		r0["source_build"] != "1.60.1.71619" || r0["cost_text"] != "6: 90c" {
		t.Errorf("row0 = %#v", r0)
	}
	sources, ok := r0["sources"].([]map[string]any)
	if !ok || len(sources) != 2 || sources[0]["layer"] != "reference:wowhead-forever" || sources[1]["layer"] != "world:eglink" {
		t.Errorf("row0 sources = %#v", r0["sources"])
	}
	r1 := rows[1]
	if r1["npc_id"].(int64) != 331 || r1["cost_text"] != "1s" || !strings.Contains(r1["attribution"].(string), "CMaNGOS") {
		t.Errorf("row1 = %#v", r1)
	}
	synth, ok := fields["taught_by_synthesis"].(map[string]any)
	if !ok || synth["reference_backed"] != true || synth["reference_retrieved_at"] != "2026-12-29" {
		t.Errorf("taught_by_synthesis = %#v", fields["taught_by_synthesis"])
	}
	if _, has := fields["taught_by_synthesis"].(map[string]any)["excluded_count"]; !has {
		t.Errorf("taught_by_synthesis missing excluded_count")
	}
}
