package askengine

import (
	"encoding/json"
	"testing"
)

// Shared rules-v1.6 trainer_service fixture (same JSON literal used by
// apiv1/trainer_synthesis_parity_test.go): Ask trainer count must equal the API
// taught_by_total for the same synthesized relation statement.
const trainerSynthParityFixture = `[
	{"npc_id":3047,"spell_id":116,"class_name":"MAGE","level":0,"rank_text":"Rank 1","costs":{"6":90},"derivation":"cross_checked_reference","eg_observed":true,"source_layer":"reference:wowhead-forever","source_build":"1.60.1.71619","sources":[{"layer":"reference:wowhead-forever","build":"1.60.1.71619","provenance":"wowhead-forever cross-reference 2026-12-29","url":"https://www.wowhead.com/forever/spell=116/frostbolt"},{"layer":"world:eglink","build":"1.60.1.71542","provenance":"world:eglink trainers.json"}]},
	{"npc_id":331,"spell_id":116,"class_name":"MAGE","level":4,"cost_copper":100,"derivation":"cross_checked_reference","source_layer":"reference:wowhead-forever","source_build":"1.60.1.71619","attribution":"cjber (GPL-3.0-or-later; CMaNGOS classic-db server-derived)","sources":[{"layer":"reference:wowhead-forever","build":"1.60.1.71619","provenance":"wowhead-forever cross-reference 2026-12-29"},{"layer":"annot:cjber","build":"1.60.1.71542","provenance":"cjber (GPL-3.0-or-later; CMaNGOS classic-db server-derived)"}]},
	{"npc_id":4568,"spell_id":116,"class_name":"MAGE","level":40,"rank_text":"Rank 1","costs":{"6":90},"derivation":"cross_checked_reference","eg_observed":true,"source_layer":"reference:wowhead-forever","source_build":"1.60.1.71619","sources":[{"layer":"reference:wowhead-forever","build":"1.60.1.71619","provenance":"wowhead-forever cross-reference 2026-12-29"},{"layer":"world:eglink","build":"1.60.1.71542","provenance":"world:eglink trainers.json"}]}
]`

func TestAskTrainerCountMatchesSynthesizedRelationFixture(t *testing.T) {
	var els []json.RawMessage
	if err := json.Unmarshal([]byte(trainerSynthParityFixture), &els); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	var rows []expandTrainerRow
	for _, el := range els {
		rows = append(rows, parseExpandTrainerElement(el, 116, 0))
	}
	ids := trainerNPCIDs(rows)
	if len(ids) != 3 || len(els) != 3 {
		t.Fatalf("Ask trainer count = %d (elements %d), want 3", len(ids), len(els))
	}
	byNPC := map[int64]expandTrainerRow{}
	for _, r := range rows {
		byNPC[r.NPCID] = r
	}
	if byNPC[3047].Derivation != "cross_checked_reference" || !byNPC[3047].EGPObserved ||
		byNPC[3047].SourceLayer != "reference:wowhead-forever" || byNPC[3047].CostCopper == nil || *byNPC[3047].CostCopper != 90 {
		t.Errorf("npc 3047 parsed row = %+v", byNPC[3047])
	}
	if byNPC[331].CostCopper == nil || *byNPC[331].CostCopper != 100 || byNPC[331].Attribution == "" {
		t.Errorf("npc 331 parsed row = %+v", byNPC[331])
	}
	prov := trainerRowProvenance(byNPC[3047])
	for _, want := range []string{"reference:wowhead-forever (build 1.60.1.71619)", "world:eglink (build 1.60.1.71542)", "derivation cross_checked_reference", "EG observed"} {
		if !contains(prov, want) {
			t.Errorf("provenance missing %q: %q", want, prov)
		}
	}

	// Headline count/copy from the same fixture.
	viewRows := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		viewRows = append(viewRows, map[string]any{
			"npc_id": id, "name": "Trainer", "href": "/npcs/" + intStr(id),
			"derivation": byNPC[id].Derivation, "source_layer": byNPC[id].SourceLayer,
			"source_build": byNPC[id].SourceBuild,
		})
	}
	resp := Response{
		Status: "answered", Intent: "trainers.taught_by",
		Entity: &Entity{Kind: "spell", ID: 116, Name: "Frostbolt", Href: "/spells/116"},
		Fields: map[string]any{
			"recorded_count":    len(ids),
			"trainer_classes":   []string{"MAGE"},
			"eg_observed_count": 2,
			"trainer_synthesis": map[string]any{
				"reference_backed": true, "reference_layer": "reference:wowhead-forever",
				"reference_retrieved_at": "2026-12-29",
				"eg_observed_count":      float64(2),
			},
			"learned_from_items": []map[string]any{}, "learned_from_items_total": 0,
		},
		View: &ViewPayload{Kind: "trainers_taught_by", Rows: viewRows},
	}
	main, body := trainersHeadline(resp)
	if main != "3 Mage trainers teach Frostbolt" {
		t.Errorf("headline main = %q", main)
	}
	if !contains(body, "3 cross-checked trainer NPCs") || !contains(body, "EG recorded corroboration (2 NPCs") {
		t.Errorf("headline body = %q", body)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func intStr(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [24]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
