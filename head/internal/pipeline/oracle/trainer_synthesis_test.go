package oracle

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
	"github.com/ianweedlun/notthott/head/internal/pipeline/foreverdb"
)

var (
	wantFF116  = []int64{198, 328, 331, 944, 1228, 2124, 2128, 3047, 3048, 3049, 4566, 4567, 4568, 5144, 5145, 5146, 5497, 5498, 5880, 5882, 5883, 5884, 5885, 7311, 7312, 7488}
	wantFF205  = []int64{328, 331, 1228, 2128, 3047, 3048, 3049, 4566, 4567, 4568, 5144, 5145, 5146, 5497, 5498, 5880, 5882, 5883, 5885, 7311, 7312, 7488}
	wantFF5143 = []int64{328, 331, 1228, 2128, 3047, 3048, 3049, 4566, 4567, 4568, 5144, 5145, 5146, 5497, 5498, 5880, 5882, 5883, 5885, 7311, 7312, 7488}
	wantFF591  = []int64{375, 376, 377, 837, 1226, 2123, 2129, 3044, 3045, 3046, 3595, 3600, 3706, 3707, 4090, 4091, 4092, 4606, 4607, 4608, 5141, 5142, 5143, 5484, 5489, 5994, 6014, 6018, 11397, 11401, 11406}
	wantFF1020 = []int64{927, 928, 1232, 5147, 5148, 5149, 5491, 5492, 8140}
)

func int64Ptr(v int64) *int64 { return &v }

func int64SetEqual(got, want []int64) bool {
	if len(got) != len(want) {
		return false
	}
	seen := map[int64]bool{}
	for _, v := range got {
		seen[v] = true
	}
	for _, v := range want {
		if !seen[v] {
			return false
		}
	}
	return len(seen) == len(want)
}

func entryNPCIDs(entries []trainerEntryOut) []int64 {
	out := make([]int64, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.NPCID)
	}
	return out
}

func containsID(ids []int64, id int64) bool {
	for _, v := range ids {
		if v == id {
			return true
		}
	}
	return false
}

func docNPCIDs(rows []foreverTrainerRefRow) []int64 {
	out := make([]int64, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.NPCID)
	}
	return out
}

func TestForeverFraddonsTrainerLayerExactSetsOnPinnedSnapshot(t *testing.T) {
	if _, err := os.Stat(DefaultForeverFraddonsDB); err != nil {
		t.Skip("pinned foreverfraddons sqlite not present on this host")
	}
	if _, err := os.Stat(client.DefaultClientDB); err != nil {
		t.Skip("pinned client export not present on this host")
	}
	doc, err := loadForeverFraddonsTrainers("", "")
	if err != nil {
		t.Fatalf("loadForeverFraddonsTrainers: %v", err)
	}
	for _, tc := range []struct {
		spell int64
		want  []int64
	}{
		{116, wantFF116},
		{205, wantFF205},
		{5143, wantFF5143},
		{591, wantFF591},
		{1020, wantFF1020},
	} {
		got := docNPCIDs(doc.Spells[tc.spell])
		if len(got) != len(tc.want) || !int64SetEqual(got, tc.want) {
			t.Errorf("spell %d NPC ids = %v (n=%d), want %v (n=%d)", tc.spell, got, len(got), tc.want, len(tc.want))
		}
	}
	// Tuple decode: 331 teaches 116 at 100 copper / required level 4.
	var found bool
	for _, r := range doc.Spells[116] {
		if r.NPCID == 331 {
			found = true
			if r.CostCopper == nil || *r.CostCopper != 100 {
				t.Errorf("npc 331 cost_copper = %v, want 100", r.CostCopper)
			}
			if r.Level == nil || *r.Level != 4 {
				t.Errorf("npc 331 level = %v, want 4", r.Level)
			}
		}
	}
	if !found {
		t.Error("npc 331 missing from spell 116 ff rows")
	}
	// Negative decode test: raw trainer-spell key 15147 (npc 10086) must never
	// be emitted as a spell id; the decoded learn target 14923 must be.
	if _, ok := doc.Spells[15147]; ok {
		t.Error("raw s key 15147 emitted as a spell id (must decode via tspell.learn)")
	}
	var got14923 bool
	for _, r := range doc.Spells[14923] {
		if r.NPCID == 10086 {
			got14923 = true
			if r.CostCopper == nil || *r.CostCopper != 440 {
				t.Errorf("npc 10086 cost_copper = %v, want 440", r.CostCopper)
			}
		}
	}
	if !got14923 {
		t.Error("decoded learn target 14923 missing for npc 10086 (raw key 15147 maps here)")
	}
	// 5994 belongs to the exact 591 set (it is a real priest trainer row).
	if !containsID(docNPCIDs(doc.Spells[591]), 5994) {
		t.Error("spell 591 exact set must include npc 5994")
	}
	// Portal specialists are NOT in the exact 116 set.
	for _, bad := range []int64{2492, 5957, 5958} {
		if containsID(docNPCIDs(doc.Spells[116]), bad) {
			t.Errorf("portal specialist %d must not be in exact 116 set", bad)
		}
	}
}

func TestForeverFraddonsTrainerLayerFailClosed(t *testing.T) {
	if _, err := loadForeverFraddonsTrainers("/nonexistent/foreverfraddons.sqlite", client.DefaultClientDB); err == nil {
		t.Fatal("missing db must return an error")
	}
	path := t.TempDir() + "/wrong.sqlite"
	if err := os.WriteFile(path, []byte("not the pinned sqlite"), 0o644); err != nil {
		t.Fatalf("write temp: %v", err)
	}
	_, err := loadForeverFraddonsTrainers(path, client.DefaultClientDB)
	if err == nil {
		t.Fatal("sha256 mismatch must return an error")
	}
	if !strings.Contains(err.Error(), "sha256") {
		t.Errorf("error = %v, want explicit sha256 mismatch", err)
	}
}

func syntheticForeverDoc() *foreverTrainerDoc {
	return &foreverTrainerDoc{
		Spells: map[int64][]foreverTrainerRefRow{
			116: {
				{NPCID: 3047, CostCopper: int64Ptr(100), Level: int64Ptr(4)},
				{NPCID: 331, CostCopper: int64Ptr(100), Level: int64Ptr(4)},
			},
			777: {
				{NPCID: 5000, CostCopper: int64Ptr(50), Level: int64Ptr(10)},
			},
		},
	}
}

func testSyntheticEGTrainers() []eglink.TrainerRow {
	rank := "Rank 1"
	zero := int64(0)
	return []eglink.TrainerRow{
		{NPCID: 3047, Services: []eglink.TrainerServiceRow{
			{SpellID: 116, RankText: &rank, Level: &zero, Costs: map[string]any{"6": int64(90)}},
		}},
		{NPCID: 9000, Services: []eglink.TrainerServiceRow{
			{SpellID: 888, Costs: map[string]any{"6": int64(3600)}},
		}},
	}
}

func TestSynthesizeTrainerServicesUnionObservedAndExactOnly(t *testing.T) {
	res := synthesizeTrainerServices(testSyntheticEGTrainers(), syntheticForeverDoc())

	entries := res.services[116]
	if len(entries) != 2 || !int64SetEqual(entryNPCIDs(entries), []int64{331, 3047}) {
		t.Fatalf("spell 116 ids = %v, want [3047 331]", entryNPCIDs(entries))
	}
	byNPC := map[int64]trainerEntryOut{}
	for _, e := range entries {
		byNPC[e.NPCID] = e
	}
	// 3047 is in both sources: observed cost stays primary, both sources kept.
	e3047 := byNPC[3047]
	if e3047.Derivation != trainerDerivExact || !e3047.EGPObserved {
		t.Errorf("npc 3047 derivation/eg = %q/%v", e3047.Derivation, e3047.EGPObserved)
	}
	if e3047.CostCopper == nil || *e3047.CostCopper != 90 {
		t.Errorf("npc 3047 cost_copper = %v, want observed 90", e3047.CostCopper)
	}
	if len(e3047.Sources) != 2 ||
		e3047.Sources[0].Layer != trainerExactLayer || e3047.Sources[0].CostCopper == nil || *e3047.Sources[0].CostCopper != 100 ||
		e3047.Sources[1].Layer != eglink.Layer {
		t.Errorf("npc 3047 sources = %+v", e3047.Sources)
	}
	// 331 is per-NPC only: cost/level from tuple, attribution carried.
	e331 := byNPC[331]
	if e331.Derivation != trainerDerivExact || e331.EGPObserved || e331.SourceLayer != trainerExactLayer ||
		e331.SourceBuild != trainerExactBuild || e331.Attribution != foreverdb.SourceAttribution {
		t.Errorf("npc 331 = %+v", e331)
	}
	if e331.CostCopper == nil || *e331.CostCopper != 100 || e331.Level == nil || *e331.Level != 4 {
		t.Errorf("npc 331 cost/level = %v/%v", e331.CostCopper, e331.Level)
	}
	// 777 exact + 888 EG-only observed union.
	if got := entryNPCIDs(res.services[777]); !int64SetEqual(got, []int64{5000}) {
		t.Errorf("spell 777 ids = %v", got)
	}
	if got := res.services[888]; len(got) != 1 || got[0].Derivation != trainerDerivObserved || got[0].SourceLayer != eglink.Layer {
		t.Errorf("spell 888 entries = %+v", got)
	}
	sum := res.summaries[116]
	if sum.TrainerCount != 2 || sum.PerNPCRecordedCount != 2 || sum.EGPObservedCount != 1 {
		t.Errorf("spell 116 summary = %+v", sum)
	}
	if sum.ExactLayer != trainerExactLayer || sum.ExactBuild != trainerExactBuild || sum.SliceBuild != trainerExactSliceBuild {
		t.Errorf("spell 116 summary pin = %+v", sum)
	}
	// No cjber inference anywhere in trainer_service.
	blob, _ := json.Marshal(res.services)
	if strings.Contains(string(blob), "cjber") || strings.Contains(strings.ToLower(string(blob)), "class_curriculum_inferred") {
		t.Errorf("trainer_service must not contain cjber inference: %s", blob)
	}
}

func TestAddTrainerServicesEmitsSynthesizedStatements(t *testing.T) {
	b := newBuilder(DefaultTargetBuild)
	if err := addTrainerServices(b, testSyntheticEGTrainers(), syntheticForeverDoc()); err != nil {
		t.Fatalf("addTrainerServices: %v", err)
	}
	var trainersStmt, synthStmt *oracle2.StatementInput
	for i := range b.stmts {
		st := &b.stmts[i]
		if st.Kind != "trainer_service" || st.EntityID != "116" {
			continue
		}
		switch st.Property {
		case "trainers":
			trainersStmt = st
		case "synthesis":
			synthStmt = st
		}
	}
	if trainersStmt == nil || synthStmt == nil {
		t.Fatalf("missing synthesized statements: trainers=%v synthesis=%v", trainersStmt, synthStmt)
	}
	for _, st := range []*oracle2.StatementInput{trainersStmt, synthStmt} {
		if st.Layer != trainerSynthLayer || st.TargetBuild != DefaultTargetBuild {
			t.Errorf("%s layer/build = %q/%q", st.Property, st.Layer, st.TargetBuild)
		}
	}
	var entries []trainerEntryOut
	if err := json.Unmarshal([]byte(trainersStmt.ValueJSON), &entries); err != nil {
		t.Fatalf("decode trainers: %v", err)
	}
	if len(entries) != 2 || !int64SetEqual(entryNPCIDs(entries), []int64{331, 3047}) {
		t.Errorf("emitted 116 trainers = %d %v", len(entries), entryNPCIDs(entries))
	}
	var sum trainerSynthesisSummary
	if err := json.Unmarshal([]byte(synthStmt.ValueJSON), &sum); err != nil {
		t.Fatalf("decode synthesis: %v", err)
	}
	if sum.Rule != trainerSynthRule || sum.TrainerCount != 2 || sum.PerNPCRecordedCount != 2 || sum.ExactLayer != trainerExactLayer {
		t.Errorf("emitted synthesis summary = %+v", sum)
	}
	// Zero Wowhead anywhere in emitted statements (layer, source, value).
	for _, st := range b.stmts {
		joined := strings.ToLower(st.Layer + " " + st.ValueJSON)
		if src, ok := st.Source.(string); ok {
			joined += " " + strings.ToLower(src)
		}
		if strings.Contains(joined, "wowhead") {
			t.Errorf("emitted statement contains wowhead: %s/%s %s", st.Kind, st.EntityID, st.ValueJSON)
		}
	}
}

func TestFilterItemLearnSourcesGate(t *testing.T) {
	mkStmt := func(entity, prop, val string) oracle2.StatementInput {
		return oracle2.StatementInput{
			GUID:        "spell:" + entity + ":" + prop + ":1",
			Kind:        "spell",
			EntityID:    entity,
			Property:    "learned_from_items",
			ValueJSON:   val,
			Rank:        "normal",
			Layer:       "client",
			Source:      oracle2.SpellLearnedFromItemsSource,
			TargetBuild: DefaultTargetBuild,
		}
	}
	itemSrc := func(entity, prop, val string) oracle2.StatementInput {
		return oracle2.StatementInput{
			GUID: "item_source:" + entity + ":" + prop + ":1", Kind: "item_source", EntityID: entity,
			Property: prop, ValueJSON: val, Rank: "normal", Layer: "world:polestar", TargetBuild: DefaultTargetBuild,
		}
	}
	stmts := []oracle2.StatementInput{
		// 116: 3090 = obsolete ItemClass 9 AND no source -> dropped.
		mkStmt("116", "learned_from_items", `[{"item_id":3090,"required_level":4,"icon_id":133739,"item_effect_id":221802}]`),
		// 205: 4001 non-obsolete + item_source designed -> kept; 4002 obsolete class 4 WITH a vendor stock -> dropped (obsolete OR no source).
		mkStmt("205", "learned_from_items", `[{"item_id":4001,"required_level":8,"icon_id":1,"item_effect_id":11},{"item_id":4002,"required_level":8,"icon_id":1,"item_effect_id":12}]`),
		itemSrc("4001", "designed", `[{"source_kind":"npc","source_id":5,"chance":25}]`),
		{Kind: "vendor", EntityID: "999", Property: "stock", ValueJSON: `[{"item_id":4002}]`, Layer: "world:eglink"},
		// 5143: 4003 non-obsolete but zero sources -> dropped.
		mkStmt("5143", "learned_from_items", `[{"item_id":4003,"required_level":8,"icon_id":1,"item_effect_id":13}]`),
		// 591: 4004 non-obsolete + quest item_reward -> kept.
		mkStmt("591", "learned_from_items", `[{"item_id":4004,"required_level":6,"icon_id":1,"item_effect_id":14}]`),
		{Kind: "quest", EntityID: "77", Property: "item_rewards", ValueJSON: `[{"id":4004,"kind":"item","count":1}]`, Layer: "world:questie"},
		// 133: 4005 non-obsolete + vendor stock -> kept (vendor evidence path).
		mkStmt("133", "learned_from_items", `[{"item_id":4005,"required_level":1,"icon_id":1,"item_effect_id":15}]`),
		{Kind: "vendor", EntityID: "998", Property: "stock", ValueJSON: `[{"item_id":4005}]`, Layer: "world:eglink"},
	}
	cl := &client.Data{ItemClass: map[int64][2]int64{
		3090: {9, 0},  // Generic(OBSOLETE)
		4001: {16, 0}, // Miscellaneous
		4002: {4, 0},  // Jewelry(OBSOLETE)
		4003: {16, 0},
		4004: {16, 0},
		4005: {16, 0},
	}}
	got, err := filterItemLearnSources(stmts, cl)
	if err != nil {
		t.Fatalf("filterItemLearnSources: %v", err)
	}
	byKey := map[string]oracle2.StatementInput{}
	for _, st := range got {
		byKey[st.EntityID+"/"+st.Property] = st
	}
	if _, exists := byKey["116/learned_from_items"]; exists {
		t.Error("spell 116 primary learned_from_items for source-less obsolete item 3090 must be dropped")
	}
	note, ok := byKey["116/learned_from_items_unconfirmed"]
	if !ok {
		t.Fatal("spell 116 missing non-primary learned_from_items_unconfirmed note")
	}
	var noteVal unconfirmedLearnedFrom
	if err := json.Unmarshal([]byte(note.ValueJSON), &noteVal); err != nil {
		t.Fatalf("decode unconfirmed note: %v", err)
	}
	if len(noteVal.Items) != 1 || noteVal.Items[0].ItemID != 3090 || noteVal.Items[0].Label != unconfirmedLabel {
		t.Errorf("unconfirmed note = %+v", noteVal)
	}
	reasons := map[string]bool{}
	for _, r := range noteVal.Items[0].Reasons {
		reasons[r] = true
	}
	if !reasons["obsolete_item_class:9"] || !reasons["no_held_acquisition_source"] {
		t.Errorf("reasons = %v", noteVal.Items[0].Reasons)
	}
	var kept205 []oracle2.LearnedFromItem
	if err := json.Unmarshal([]byte(byKey["205/learned_from_items"].ValueJSON), &kept205); err != nil {
		t.Fatalf("decode 205 kept: %v", err)
	}
	if len(kept205) != 1 || kept205[0].ItemID != 4001 {
		t.Errorf("205 kept = %+v, want only 4001", kept205)
	}
	if _, ok := byKey["205/learned_from_items_unconfirmed"]; !ok {
		t.Error("205 missing unconfirmed note for obsolete 4002")
	}
	if _, ok := byKey["5143/learned_from_items"]; ok {
		t.Error("5143 zero-source item 4003 must be dropped")
	}
	var kept591 []oracle2.LearnedFromItem
	if err := json.Unmarshal([]byte(byKey["591/learned_from_items"].ValueJSON), &kept591); err != nil || len(kept591) != 1 || kept591[0].ItemID != 4004 {
		t.Errorf("591 kept = %+v err=%v, want 4004", kept591, err)
	}
	var kept133 []oracle2.LearnedFromItem
	if err := json.Unmarshal([]byte(byKey["133/learned_from_items"].ValueJSON), &kept133); err != nil || len(kept133) != 1 || kept133[0].ItemID != 4005 {
		t.Errorf("133 kept = %+v err=%v, want 4005", kept133, err)
	}
	if _, ok := byKey["591/learned_from_items_unconfirmed"]; ok {
		t.Error("source-backed 4004 must not produce an unconfirmed note")
	}
}
