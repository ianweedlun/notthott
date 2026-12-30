package oracle2

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestParseQuestNPCFillValueAndAny(t *testing.T) {
	valid := `{"npc_ids":[300,100,200,100,0,-5],"count":3,"derivation":"server_qg_npc_giver_fill","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / qg NPC giver fill","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	parsed, ok := ParseQuestNPCFillValue(valid)
	if !ok || parsed == nil {
		t.Fatalf("ParseQuestNPCFillValue(valid) failed")
	}
	if want := []int64{100, 200, 300}; !reflect.DeepEqual(parsed.NPCIDs, want) {
		t.Errorf("NPCIDs = %v, want sorted unique %v", parsed.NPCIDs, want)
	}
	if parsed.DeclaredCount != 3 || parsed.Derivation != QuestGiverFillDerivation ||
		parsed.Source != QuestGiverFillSource || parsed.TargetBuild != QuestNPCFillBuild ||
		parsed.SliceBuild != QuestNPCFillSliceBuild || parsed.SourceCommit != QuestNPCFillSourceCommit {
		t.Errorf("parsed metadata = %+v", parsed)
	}
	if _, ok := ParseQuestNPCFillValue(`{"npc_ids":[],"count":0}`); ok {
		t.Errorf("empty npc_ids must parse ok=false")
	}
	if _, ok := ParseQuestNPCFillValue(`not-json`); ok {
		t.Errorf("malformed value must parse ok=false")
	}

	// Decoded map shape (RecordData fields) and bare list/string forms.
	anyParsed, ok := ParseQuestNPCFillAny(map[string]any{
		"npc_ids":      []any{float64(200), int64(100), "300"},
		"count":        float64(3),
		"derivation":   QuestGiverFillDerivation,
		"attribution":  ForeverFraddonsAttribution,
		"source":       QuestGiverFillSource,
		"target_build": QuestNPCFillBuild,
	})
	if !ok || anyParsed == nil {
		t.Fatalf("ParseQuestNPCFillAny(map) failed")
	}
	if want := []int64{100, 200, 300}; !reflect.DeepEqual(anyParsed.NPCIDs, want) {
		t.Errorf("map npc_ids = %v, want %v", anyParsed.NPCIDs, want)
	}
	if got := QuestNPCFillIDsAny(map[string]any{"npc_ids": []any{float64(7), int64(3)}}); !reflect.DeepEqual(got, []int64{3, 7}) {
		t.Errorf("QuestNPCFillIDsAny(map) = %v, want [3 7]", got)
	}
	if got := QuestNPCFillIDsAny(`{"npc_ids":[9,4]}`); !reflect.DeepEqual(got, []int64{4, 9}) {
		t.Errorf("QuestNPCFillIDsAny(string) = %v, want [4 9]", got)
	}
	if got := QuestNPCFillIDsAny(nil); len(got) != 0 {
		t.Errorf("QuestNPCFillIDsAny(nil) = %v, want nil", got)
	}
}

func TestSelectQuestNPCFillStatementPrefersAnnotLayer(t *testing.T) {
	stmts := []StatementRow{
		{GUID: "b", Kind: "quest", EntityID: "42", Property: QuestGiverFillProperty, Layer: "world:questie", ValueJSON: `{"npc_ids":[1]}`},
		{GUID: "a", Kind: "quest", EntityID: "42", Property: QuestGiverFillProperty, Layer: QuestNPCFillLayer, ValueJSON: `{"npc_ids":[5,3]}`},
		{GUID: "c", Kind: "quest", EntityID: "43", Property: QuestGiverFillProperty, Layer: QuestNPCFillLayer, ValueJSON: `{"npc_ids":[9]}`},
	}
	st, parsed, ok := SelectQuestNPCFillStatement(42, QuestGiverFillProperty, stmts)
	if !ok || parsed == nil {
		t.Fatalf("SelectQuestNPCFillStatement failed")
	}
	if st.Layer != QuestNPCFillLayer || parsed.Layer != QuestNPCFillLayer {
		t.Errorf("selected layer = %s / %s, want %s", st.Layer, parsed.Layer, QuestNPCFillLayer)
	}
	if want := []int64{3, 5}; !reflect.DeepEqual(parsed.NPCIDs, want) {
		t.Errorf("npc ids = %v, want %v", parsed.NPCIDs, want)
	}
	if parsed.QuestID != 42 {
		t.Errorf("quest id = %d, want 42", parsed.QuestID)
	}
	if _, _, ok := SelectQuestNPCFillStatement(99, QuestGiverFillProperty, stmts); ok {
		t.Errorf("unknown quest must not select a statement")
	}
	if got, ok := QuestNPCFillForQuestFromStatements(42, QuestGiverFillProperty, stmts); !ok || len(got.NPCIDs) != 2 {
		t.Errorf("QuestNPCFillForQuestFromStatements = %+v ok=%v", got, ok)
	}
}

func TestMergeQuestNPCRefsDedupesByKindAndID(t *testing.T) {
	base := []QuestNPCRef{
		{ID: 100, Kind: "item"},
		{ID: 55, Kind: "npc"},
		{ID: 7, Kind: "object"},
		{ID: 55, Kind: "npc"},
	}
	got := MergeQuestNPCRefs(base, []int64{200, 100, 55, 200, 0})
	want := []QuestNPCRef{
		{ID: 100, Kind: "item"}, // item 100 preserved
		{ID: 55, Kind: "npc"},
		{ID: 7, Kind: "object"},
		{ID: 100, Kind: "npc"}, // NPC 100 is net-new even though item 100 exists
		{ID: 200, Kind: "npc"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("MergeQuestNPCRefs = %v, want %v", got, want)
	}
	// Deterministic order: net-new NPC ids appended sorted ascending.
	if got := QuestNPCRefsNPCIDs(got); !reflect.DeepEqual(got, []int64{55, 100, 200}) {
		t.Errorf("QuestNPCRefsNPCIDs = %v, want [55 100 200]", got)
	}
	// Idempotent when fill ids already overlap.
	again := MergeQuestNPCRefs(got, []int64{200, 100})
	if !reflect.DeepEqual(again, got) {
		t.Errorf("merge not idempotent: %v vs %v", again, got)
	}
}

func TestApplyQuestNPCFillToRefMapsPreservesBaseAndClones(t *testing.T) {
	base := []map[string]any{
		{"id": int64(100), "kind": "item", "name": "Synthetic Item 100"},
		{"id": float64(55), "kind": "npc", "name": "Synthetic NPC 55"},
		{"id": int64(7), "kind": "object"},
	}
	origCopy := []map[string]any{
		{"id": int64(100), "kind": "item", "name": "Synthetic Item 100"},
		{"id": float64(55), "kind": "npc", "name": "Synthetic NPC 55"},
		{"id": int64(7), "kind": "object"},
	}
	got := ApplyQuestNPCFillToRefMaps(base, []int64{200, 100, 55})
	if len(got) != 5 {
		t.Fatalf("merged len = %d, want 5: %+v", len(got), got)
	}
	if got[0]["kind"] != "item" || got[0]["name"] != "Synthetic Item 100" || got[0]["id"] != int64(100) {
		t.Errorf("base item entry mutated: %+v", got[0])
	}
	if got[1]["kind"] != "npc" || got[1]["name"] != "Synthetic NPC 55" {
		t.Errorf("base npc entry mutated: %+v", got[1])
	}
	if got[2]["kind"] != "object" || got[2]["id"] != int64(7) {
		t.Errorf("base object entry mutated: %+v", got[2])
	}
	if got[3]["id"] != int64(100) || got[3]["kind"] != "npc" {
		t.Errorf("appended npc 100 = %+v", got[3])
	}
	if got[4]["id"] != int64(200) || got[4]["kind"] != "npc" {
		t.Errorf("appended npc 200 = %+v", got[4])
	}
	// Base maps must not have been mutated.
	if !reflect.DeepEqual(base, origCopy) {
		t.Errorf("base mutated: %+v vs %+v", base, origCopy)
	}
	// Mutating the result clone must not affect the base.
	got[0]["name"] = "Changed"
	if base[0]["name"] != "Synthetic Item 100" {
		t.Errorf("result shares map with base")
	}

	// []any form keeps existing consumers' element types and non-map entries.
	anyBase := []any{
		map[string]any{"id": json.Number("55"), "kind": "npc"},
		map[string]any{"id": float64(100), "kind": "item"},
	}
	anyOut := ApplyQuestNPCFillToRefAny(anyBase, []int64{100, 200})
	if len(anyOut) != 4 {
		t.Fatalf("ApplyQuestNPCFillToRefAny len = %d, want 4: %+v", len(anyOut), anyOut)
	}
	if m := anyOut[2].(map[string]any); m["kind"] != "npc" || m["id"] != int64(100) {
		t.Errorf("anyOut[2] = %+v", anyOut[2])
	}
	if m := anyOut[3].(map[string]any); m["kind"] != "npc" || m["id"] != int64(200) {
		t.Errorf("anyOut[3] = %+v", anyOut[3])
	}
}

func TestExtractQuestNPCRefs(t *testing.T) {
	refs := ExtractQuestNPCRefs(`[{"id":5,"kind":"npc"},{"id":6,"kind":"item"},{"id":7}]`)
	want := []QuestNPCRef{{ID: 5, Kind: "npc"}, {ID: 6, Kind: "item"}, {ID: 7, Kind: "npc"}}
	if !reflect.DeepEqual(refs, want) {
		t.Errorf("ExtractQuestNPCRefs = %v, want %v", refs, want)
	}
	if got := ExtractQuestNPCRefs(nil); got != nil {
		t.Errorf("ExtractQuestNPCRefs(nil) = %v", got)
	}
}

func TestQuestNPCFillNotesHonest(t *testing.T) {
	for _, note := range []string{QuestGiverFillNote, QuestFinisherFillNote} {
		if !strings.Contains(note, "annot:foreverfraddons") || strings.Contains(strings.ToLower(note), "wowhead") {
			t.Errorf("note = %q", note)
		}
	}
}
