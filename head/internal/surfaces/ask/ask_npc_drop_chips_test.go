package ask

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func pairKeys(pairs []FieldPair) map[string]FieldPair {
	out := map[string]FieldPair{}
	for _, p := range pairs {
		out[p.Key] = p
	}
	return out
}

func TestTidyNPCDropPrimaryPairs(t *testing.T) {
	// both_count=0 and the corpus-wide held count leave primary for detail.
	primary := []FieldPair{
		{Key: "both_count", Value: "0"},
		{Key: "item_source_npcs_held", Value: "6761"},
		{Key: "total_matching", Value: "1"},
	}
	gotP, gotD := tidyNPCDropPrimaryPairs("npc_drops", primary, nil)
	pk, dk := pairKeys(gotP), pairKeys(gotD)
	if _, ok := pk["both_count"]; ok {
		t.Errorf("both_count=0 still in primary: %v", gotP)
	}
	if _, ok := pk["item_source_npcs_held"]; ok {
		t.Errorf("item_source_npcs_held still in primary: %v", gotP)
	}
	if _, ok := pk["total_matching"]; !ok {
		t.Errorf("total_matching lost from primary: %v", gotP)
	}
	if d, ok := dk["item_source_npcs_held"]; !ok || d.Value != "6761" {
		t.Errorf("item_source_npcs_held missing/mangled in detail: %v", gotD)
	}
	if d, ok := dk["both_count"]; !ok || d.Value != "0" {
		t.Errorf("both_count=0 missing in detail: %v", gotD)
	}
	if got := fieldDisplayLabel("item_source_npcs_held"); got != "NPCs with recorded loot data" {
		t.Errorf("item_source_npcs_held label = %q, want %q", got, "NPCs with recorded loot data")
	}
	if got := fieldDisplayLabel("both_count"); got != "In both sources" {
		t.Errorf("both_count label = %q, want %q", got, "In both sources")
	}

	// Non-zero both_count stays in primary with the clean label.
	primary3 := []FieldPair{
		{Key: "both_count", Value: "3"},
		{Key: "item_source_npcs_held", Value: "6761"},
	}
	gotP3, gotD3 := tidyNPCDropPrimaryPairs("npc_drops", primary3, nil)
	pk3 := pairKeys(gotP3)
	if p, ok := pk3["both_count"]; !ok || p.Value != "3" {
		t.Errorf("both_count=3 not kept in primary: %v", gotP3)
	}
	if _, ok := pk3["item_source_npcs_held"]; ok {
		t.Errorf("item_source_npcs_held=6761 still in primary: %v", gotP3)
	}
	if _, ok := pairKeys(gotD3)["item_source_npcs_held"]; !ok {
		t.Errorf("item_source_npcs_held missing in detail (both=3 case): %v", gotD3)
	}

	// Non-npc_drops modes return inputs unchanged.
	other := []FieldPair{{Key: "both_count", Value: "0"}, {Key: "item_source_npcs_held", Value: "6761"}}
	detailIn := []FieldPair{{Key: "mode", Value: "x"}}
	gotPO, gotDO := tidyNPCDropPrimaryPairs("quest_rewards", other, detailIn)
	if len(gotPO) != 2 || gotPO[0] != other[0] || gotPO[1] != other[1] {
		t.Errorf("non-npc_drops primary changed: %v", gotPO)
	}
	if len(gotDO) != 1 || gotDO[0] != detailIn[0] {
		t.Errorf("non-npc_drops detail changed: %v", gotDO)
	}

	// Already in detail: no duplicate on a second (idempotent) pass, and a
	// primary copy is still dropped from primary.
	detailDup := []FieldPair{{Key: "item_source_npcs_held", Value: "6761"}}
	againP, againD := tidyNPCDropPrimaryPairs("npc_drops", primary, detailDup)
	count := 0
	for _, p := range againD {
		if p.Key == "item_source_npcs_held" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("item_source_npcs_held duplicated in detail: %v", againD)
	}
	if _, ok := pairKeys(againP)["item_source_npcs_held"]; ok {
		t.Errorf("item_source_npcs_held still in primary on second pass: %v", againP)
	}
	// Second tidy on tidied output is a no-op in shape.
	secondP, secondD := tidyNPCDropPrimaryPairs("npc_drops", gotP, gotD)
	if len(secondP) != len(gotP) || len(secondD) != len(gotD) {
		t.Errorf("tidy not idempotent: primary %v -> %v, detail %v -> %v", gotP, secondP, gotD, secondD)
	}
}

func TestNPCDropsChipsCleanOutsideDetails(t *testing.T) {
	resp := askengine.Response{
		Status: "answered", Intent: "npc.drops", Build: "1.60.1.71619",
		Provenance: []string{"annot:whatitdrops (1.60.1.71619)"},
		Fields: map[string]any{
			"both_count":            int64(0),
			"item_source_npcs_held": int64(6761),
			"total_matching":        int64(1),
			"dropped_by_count":      int64(1),
			"designed_only_count":   int64(0),
		},
		View: &askengine.ViewPayload{
			Kind: "npc_drops", Mode: "npc_drops", Cap: 200,
			Rows: []map[string]any{{
				"item_id": int64(1205), "name": "Melon Juice", "href": "/items/1205",
				"in_dropped_by": true, "designed": false,
				"source_origin": "dropped_by", "rate": "5%",
				"provenance": "annot:whatitdrops (1.60.1.71619)",
			}},
			Provenance: []string{"annot:whatitdrops (1.60.1.71619)"},
		},
	}
	vm := AskViewModel{
		HasResult: true, Query: "what does Jitters drop", Resp: resp,
		Main: "Jitters (#288): 1 loot-drop items",
	}
	// Mirror handleAsk assembly: partition -> redundant filter -> tidy -> finalize.
	primary, detail := partitionFieldPairs(resp.Fields, nil)
	vm.FieldPairs, vm.DetailFieldPairs = filterRedundantPrimaryPairs(resp.Intent, primary, detail)
	vm.FieldPairs, vm.DetailFieldPairs = tidyNPCDropPrimaryPairs(resp.View.Mode, vm.FieldPairs, vm.DetailFieldPairs)
	finalizeAskPresentation(&vm)

	// HTML view-model tidy must never touch resp.Fields (API JSON surface).
	if resp.Fields["both_count"] != int64(0) || resp.Fields["item_source_npcs_held"] != int64(6761) {
		t.Fatalf("resp.Fields mutated by HTML tidy: %v", resp.Fields)
	}
	if _, ok := pairKeys(vm.FieldPairs)["both_count"]; ok {
		t.Errorf("both_count in primary FieldPairs after assembly: %v", vm.FieldPairs)
	}
	if _, ok := pairKeys(vm.FieldPairs)["item_source_npcs_held"]; ok {
		t.Errorf("item_source_npcs_held in primary FieldPairs after assembly: %v", vm.FieldPairs)
	}

	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	visText := visDoc.Text()
	for _, bad := range []string{"Both count", "Item source", "6761", "dropped_by"} {
		if strings.Contains(visText, bad) {
			t.Errorf("visible text outside <details> leaks %q: %s", bad, visText)
		}
	}
	if !strings.Contains(visText, "Total matching") {
		t.Errorf("visible summary lost Total matching: %s", visText)
	}
	if !strings.Contains(visText, "Drop table") {
		t.Errorf("visible summary lost Drop table label: %s", visText)
	}
	det := fullDoc.Find("details").Text()
	if !strings.Contains(det, "NPCs with recorded loot data") {
		t.Errorf("drawer missing clean held label: %s", det)
	}
	if !strings.Contains(det, "6761") {
		t.Errorf("drawer missing held value 6761: %s", det)
	}
	if !strings.Contains(det, "In both sources") {
		t.Errorf("drawer missing clean both_count label: %s", det)
	}
	_ = raw
}
