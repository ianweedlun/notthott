package oracle2

import (
	"reflect"
	"testing"
)

func TestParseObjectGiversValueDedupesSortsAndCarriesProvenance(t *testing.T) {
	raw := `{"object_ids":[300,100,200,100],"count":3,"derivation":"server_qg_object_refs","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / qg object refs","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	got, ok := ParseObjectGiversValue(raw)
	if !ok {
		t.Fatal("ParseObjectGiversValue returned ok=false")
	}
	if want := []int64{100, 200, 300}; !reflect.DeepEqual(got.ObjectIDs, want) {
		t.Errorf("object_ids = %v, want sorted unique %v", got.ObjectIDs, want)
	}
	if got.DeclaredCount != 3 {
		t.Errorf("count = %d, want 3", got.DeclaredCount)
	}
	if got.Derivation != "server_qg_object_refs" {
		t.Errorf("derivation = %q", got.Derivation)
	}
	if got.Attribution != ForeverFraddonsAttribution {
		t.Errorf("attribution = %q, want %q", got.Attribution, ForeverFraddonsAttribution)
	}
	if got.TargetBuild != "1.60.1.71542" || got.Source != ObjectGiversSource ||
		got.SliceBuild != "2026-12-29" || got.SourceCommit != ObjectGiversSourceCommit {
		t.Errorf("provenance = %+v", got)
	}
	if _, ok := ParseObjectGiversValue(`{"object_ids":[],"count":0}`); ok {
		t.Error("empty object_ids must not parse as held")
	}
	if _, ok := ParseObjectGiversValue(`not json`); ok {
		t.Error("malformed value must not parse as held")
	}
}

func TestObjectStartersForQuestFromStatementsPrefersAnnotLayer(t *testing.T) {
	val := `{"object_ids":[9,7,7],"count":2,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / qg object refs","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	stmts := []StatementRow{
		{GUID: "a", Kind: "quest", EntityID: "5", Property: "object_givers", ValueJSON: `{"object_ids":[999]}`, Layer: "annot:other"},
		{GUID: "b", Kind: "quest", EntityID: "5", Property: "object_givers", ValueJSON: val, Layer: ObjectGiversLayer},
		{GUID: "c", Kind: "quest", EntityID: "99", Property: "object_givers", ValueJSON: val, Layer: ObjectGiversLayer},
		{GUID: "d", Kind: "quest", EntityID: "5", Property: "givers", ValueJSON: `[]`, Layer: "world:questie"},
	}
	got, ok := ObjectStartersForQuestFromStatements(5, stmts)
	if !ok || got == nil {
		t.Fatal("ObjectStartersForQuestFromStatements returned none")
	}
	if want := []int64{7, 9}; !reflect.DeepEqual(got.ObjectIDs, want) {
		t.Errorf("object_ids = %v, want %v", got.ObjectIDs, want)
	}
	if got.Layer != ObjectGiversLayer || got.QuestID != 5 {
		t.Errorf("layer/quest = %q/%d", got.Layer, got.QuestID)
	}
	if _, ok := ObjectStartersForQuestFromStatements(6, stmts); ok {
		t.Error("quest 6 has no object_givers statement; must not parse")
	}
}

func TestObjectStartersForObjectUnionFlagsAndNetNew(t *testing.T) {
	objStmts := []StatementRow{
		{GUID: "o", Kind: "object", EntityID: "31", Property: "quest_ids", ValueJSON: `[10,20]`, Layer: "world:questie", Source: "world:questie quest", TargetBuild: "1.60.1.69893"},
		{GUID: "o2", Kind: "object", EntityID: "31", Property: "name", ValueJSON: `"Synthetic Object"`, Layer: "world:questie"},
	}
	mkGiver := func(guid, qid, ids, layer string) StatementRow {
		return StatementRow{
			GUID: guid, Kind: "quest", EntityID: qid, Property: "object_givers",
			ValueJSON: `{"object_ids":` + ids + `,"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / qg object refs","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`,
			Layer:     layer,
		}
	}
	giverStmts := []StatementRow{
		mkGiver("g20", "20", "[31]", ObjectGiversLayer),     // overlap with quest_ids
		mkGiver("g30", "30", "[31,100]", ObjectGiversLayer), // net-new for object 31
		mkGiver("g40", "40", "[310]", ObjectGiversLayer),    // substring decoy must not match 31
		mkGiver("g50", "50", "[100]", ObjectGiversLayer),    // other object
	}
	names := map[int64]string{10: "Quest Ten", 20: "Quest Twenty"}
	got := ObjectStartersForObjectFromStatements(31, objStmts, giverStmts, names)
	if len(got.Rows) != 3 {
		t.Fatalf("union rows = %d (%+v), want 3 (10, 20, 30)", len(got.Rows), got.Rows)
	}
	wantOrder := []int64{10, 20, 30}
	for i, r := range got.Rows {
		if r.QuestID != wantOrder[i] {
			t.Errorf("row[%d].QuestID = %d, want %d", i, r.QuestID, wantOrder[i])
		}
	}
	if !got.Rows[0].InQuestIDs || got.Rows[0].InObjectGivers {
		t.Errorf("row 10 flags = in_qids %v in_givers %v", got.Rows[0].InQuestIDs, got.Rows[0].InObjectGivers)
	}
	if !got.Rows[1].InQuestIDs || !got.Rows[1].InObjectGivers {
		t.Errorf("row 20 flags = in_qids %v in_givers %v, want both", got.Rows[1].InQuestIDs, got.Rows[1].InObjectGivers)
	}
	if got.Rows[2].InQuestIDs || !got.Rows[2].InObjectGivers {
		t.Errorf("row 30 flags = in_qids %v in_givers %v, want giver only", got.Rows[2].InQuestIDs, got.Rows[2].InObjectGivers)
	}
	if got.QuestIDsTotal != 2 || got.ObjectGiversTotal != 2 || got.OverlapTotal != 1 || got.NetNewTotal != 1 {
		t.Errorf("totals = qids %d givers %d overlap %d netnew %d, want 2/2/1/1",
			got.QuestIDsTotal, got.ObjectGiversTotal, got.OverlapTotal, got.NetNewTotal)
	}
	net := got.NetNew()
	if len(net) != 1 || net[0].QuestID != 30 || net[0].DisplayName() != "Quest 30" {
		t.Errorf("NetNew = %+v, want single quest 30 fallback name", net)
	}
	if net[0].Href() != "/quests/30" {
		t.Errorf("href = %q", net[0].Href())
	}
	apiRows := got.NetNewAPIRows()
	if len(apiRows) != 1 || apiRows[0]["quest_id"].(int64) != 30 || apiRows[0]["id"].(int64) != 30 ||
		apiRows[0]["href"] != "/quests/30" || apiRows[0]["name"] != "Quest 30" {
		t.Errorf("NetNewAPIRows = %v", apiRows)
	}
	if got.Rows[0].DisplayName() != "Quest Ten" || got.Rows[1].DisplayName() != "Quest Twenty" {
		t.Errorf("resolved names = %q/%q", got.Rows[0].DisplayName(), got.Rows[1].DisplayName())
	}
	if got.ObjectGiversLayerName() != ObjectGiversLayer || got.ObjectGiversAttribution() != ForeverFraddonsAttribution ||
		got.ObjectGiversBuildString() != ObjectGiversBuild || got.ObjectGiversSourceString() != ObjectGiversSource {
		t.Errorf("provenance defaults = %q/%q/%q/%q", got.ObjectGiversLayerName(), got.ObjectGiversAttribution(),
			got.ObjectGiversBuildString(), got.ObjectGiversSourceString())
	}
}

func TestObjectStartersForObjectGiversOnlyStillUnions(t *testing.T) {
	// Object with no quest_ids statement at all: union comes from givers only.
	giver := StatementRow{
		GUID: "g", Kind: "quest", EntityID: "77", Property: "object_givers",
		ValueJSON: `{"object_ids":[555],"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / qg object refs","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`,
		Layer:     ObjectGiversLayer,
	}
	got := ObjectStartersForObjectFromStatements(555, nil, []StatementRow{giver}, nil)
	if len(got.Rows) != 1 || got.Rows[0].QuestID != 77 || got.Rows[0].InQuestIDs || !got.Rows[0].InObjectGivers {
		t.Fatalf("givers-only union = %+v", got.Rows)
	}
	if got.QuestIDsTotal != 0 || got.ObjectGiversTotal != 1 || got.NetNewTotal != 1 {
		t.Errorf("totals = %+v", got)
	}
	if got.HasQuestIDs {
		t.Error("HasQuestIDs must be false when object has no quest_ids statement")
	}
	if !got.HasObjectGivers {
		t.Error("HasObjectGivers must be true")
	}
	layers := got.LayerNames()
	if len(layers) != 1 || layers[0] != ObjectGiversLayer {
		t.Errorf("LayerNames = %v, want [%s]", layers, ObjectGiversLayer)
	}
}
