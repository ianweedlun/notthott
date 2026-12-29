package oracle

import (
	"encoding/json"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline/cjber"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
)

var (
	wantRef116  = []int64{198, 328, 331, 944, 1228, 2124, 2128, 3047, 3048, 3049, 4566, 4567, 4568, 5144, 5145, 5146, 5497, 5498, 5880, 5882, 5883, 5884, 5885, 7311, 7312, 246797, 251379, 252373, 254086}
	wantRef205  = []int64{328, 331, 1228, 2128, 3047, 3048, 3049, 4566, 4567, 4568, 5144, 5145, 5146, 5497, 5498, 5880, 5882, 5883, 5885, 7311, 7312, 246797, 252373, 254086}
	wantRef5143 = []int64{328, 331, 1228, 2128, 3047, 3048, 3049, 4566, 4567, 4568, 5144, 5145, 5146, 5497, 5498, 5880, 5882, 5883, 5885, 7311, 7312, 246797, 252373, 254086}
	wantRef591  = []int64{375, 376, 377, 837, 1226, 2123, 2129, 3044, 3045, 3046, 3595, 3600, 3706, 3707, 4090, 4091, 4092, 4606, 4607, 4608, 5141, 5142, 5143, 5484, 5489, 6014, 6018, 11397, 11401, 11406, 258785}
)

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

// syntheticCurriculum builds the annot:cjber ClassSpells.lua namespace shape
// for tests (class -> trainers + spells rows).
func syntheticCurriculum(t *testing.T, classes map[string]struct {
	Trainers []int64
	Spells   [][4]int64
}) *cjber.Data {
	t.Helper()
	cs := map[string]any{}
	for name, c := range classes {
		tr := make([]any, 0, len(c.Trainers))
		for _, n := range c.Trainers {
			tr = append(tr, n)
		}
		sp := make([]any, 0, len(c.Spells))
		for _, row := range c.Spells {
			sp = append(sp, []any{row[0], row[1], row[2], row[3]})
		}
		cs[name] = map[string]any{"trainers": tr, "spells": sp}
	}
	return &cjber.Data{
		Layer:       cjber.Layer,
		SourceBuild: cjber.SourceBuild,
		Namespaces: map[string]map[string]any{
			"tweaks-forever/Data/ClassSpells.lua": {"ClassSpells": cs},
		},
	}
}

func testReferenceCurriculum(t *testing.T) *cjber.Data {
	t.Helper()
	mageExtra := []int64{2492, 5957, 5958, 313, 2485, 2489, 4165, 7488}
	mageTrainers := append(append([]int64{}, wantRef116...), mageExtra...)
	priestExtra := []int64{5994}
	priestTrainers := append(append([]int64{}, wantRef591...), priestExtra...)
	return syntheticCurriculum(t, map[string]struct {
		Trainers []int64
		Spells   [][4]int64
	}{
		"MAGE": {
			Trainers: mageTrainers,
			Spells:   [][4]int64{{116, 4, 100, 6}, {205, 8, 200, 6}, {5143, 8, 200, 237}},
		},
		"PRIEST": {
			Trainers: priestTrainers,
			Spells:   [][4]int64{{591, 6, 100, 56}},
		},
	})
}

func testReferenceEGTrainers() []eglink.TrainerRow {
	rank := "Rank 1"
	zero := int64(0)
	return []eglink.TrainerRow{
		{NPCID: 3047, Services: []eglink.TrainerServiceRow{
			{SpellID: 116, RankText: &rank, Level: &zero, Costs: map[string]any{"6": int64(90)}},
		}},
		{NPCID: 4568, Services: []eglink.TrainerServiceRow{
			{SpellID: 116, RankText: &rank, Level: &zero, Costs: map[string]any{"6": int64(90)}},
		}},
		// Portal specialists: 2 EG services each, neither is 116.
		{NPCID: 2492, Services: []eglink.TrainerServiceRow{
			{SpellID: 3561, Costs: map[string]any{"6": int64(3600)}},
			{SpellID: 3562, Costs: map[string]any{"6": int64(3600)}},
		}},
		{NPCID: 5957, Services: []eglink.TrainerServiceRow{
			{SpellID: 3563, Costs: map[string]any{"6": int64(3600)}},
			{SpellID: 3565, Costs: map[string]any{"6": int64(3600)}},
		}},
		{NPCID: 5958, Services: []eglink.TrainerServiceRow{
			{SpellID: 3566, Costs: map[string]any{"6": int64(3600)}},
			{SpellID: 3567, Costs: map[string]any{"6": int64(3600)}},
		}},
	}
}

func TestTrainerReferenceFileIsValidAndExact(t *testing.T) {
	ref, err := loadTrainerReference()
	if err != nil {
		t.Fatalf("loadTrainerReference: %v", err)
	}
	if ref.Layer != "reference:wowhead-forever" || ref.TargetBuild != "1.60.1.71619" || ref.RetrievedAt != "2026-12-29" {
		t.Fatalf("ref header = %q/%q/%q", ref.Layer, ref.TargetBuild, ref.RetrievedAt)
	}
	if len(ref.Spells) != 4 {
		t.Fatalf("ref spells = %d, want 4", len(ref.Spells))
	}
	cases := map[string]struct {
		ids []int64
		url string
	}{
		"116":  {wantRef116, "https://www.wowhead.com/forever/spell=116/frostbolt"},
		"205":  {wantRef205, "https://www.wowhead.com/forever/spell=205/frostbolt"},
		"5143": {wantRef5143, "https://www.wowhead.com/forever/spell=5143/arcane-missiles"},
		"591":  {wantRef591, "https://www.wowhead.com/forever/spell=591/smite"},
	}
	for key, want := range cases {
		sp, ok := ref.Spells[key]
		if !ok {
			t.Fatalf("ref missing spell %s", key)
		}
		if !int64SetEqual(sp.TrainerNPCIDs, want.ids) {
			t.Errorf("ref %s ids = %v, want %d exact ids", key, sp.TrainerNPCIDs, len(want.ids))
		}
		if sp.SourceURL != want.url || sp.RetrievedAt != "2026-12-29" || sp.TargetBuild != "1.60.1.71619" || sp.Layer != "reference:wowhead-forever" {
			t.Errorf("ref %s metadata = %+v", key, sp)
		}
	}
	if len(ref.Spells["116"].TrainerNPCIDs) != 29 || len(ref.Spells["205"].TrainerNPCIDs) != 24 ||
		len(ref.Spells["5143"].TrainerNPCIDs) != 24 || len(ref.Spells["591"].TrainerNPCIDs) != 31 {
		t.Fatalf("ref counts 116=%d 205=%d 5143=%d 591=%d", len(ref.Spells["116"].TrainerNPCIDs),
			len(ref.Spells["205"].TrainerNPCIDs), len(ref.Spells["5143"].TrainerNPCIDs), len(ref.Spells["591"].TrainerNPCIDs))
	}
	// 1300 (Journeyman Tailor on the Wowhead page) and 5994 (High Priest)
	// are deliberately NOT part of the verified sets.
	if containsID(ref.Spells["116"].TrainerNPCIDs, 1300) || containsID(ref.Spells["591"].TrainerNPCIDs, 5994) {
		t.Fatal("reference set includes an excluded non-trainer NPC")
	}
}

func TestReferenceBackedTrainerSynthesisExactSets(t *testing.T) {
	ref, err := loadTrainerReference()
	if err != nil {
		t.Fatalf("loadTrainerReference: %v", err)
	}
	cur := parseTrainerCurriculum(testReferenceCurriculum(t))
	res := synthesizeTrainerServices(testReferenceEGTrainers(), cur, ref)

	for _, tc := range []struct {
		spell int64
		want  []int64
	}{
		{116, wantRef116},
		{205, wantRef205},
		{5143, wantRef5143},
		{591, wantRef591},
	} {
		entries := res.services[tc.spell]
		if len(entries) != len(tc.want) {
			t.Errorf("spell %d trainers = %d, want %d", tc.spell, len(entries), len(tc.want))
		}
		if got := entryNPCIDs(entries); !int64SetEqual(got, tc.want) {
			t.Errorf("spell %d trainer ids = %v, want exact reference set", tc.spell, got)
		}
		// cjber-only / specialist NPCs must never appear.
		for _, banned := range []int64{2492, 5957, 5958, 313, 2485, 2489, 4165, 7488, 5994} {
			if containsID(entryNPCIDs(entries), banned) {
				t.Errorf("spell %d includes excluded non-reference NPC %d", tc.spell, banned)
			}
		}
		for _, e := range entries {
			if e.Derivation != trainerDerivReference {
				t.Errorf("spell %d npc %d derivation = %q", tc.spell, e.NPCID, e.Derivation)
			}
			if len(e.Sources) == 0 || e.Sources[0].Layer != trainerRefLayer {
				t.Errorf("spell %d npc %d missing reference source: %+v", tc.spell, e.NPCID, e.Sources)
			}
			if e.SourceLayer != trainerRefLayer || e.SourceBuild != "1.60.1.71619" {
				t.Errorf("spell %d npc %d source layer/build = %q/%q", tc.spell, e.NPCID, e.SourceLayer, e.SourceBuild)
			}
		}
	}

	// EG corroboration on Shymm (3047) & Anastasia (4568), absent from the rest.
	e116 := res.services[116]
	byNPC := map[int64]trainerEntryOut{}
	for _, e := range e116 {
		byNPC[e.NPCID] = e
	}
	for _, id := range []int64{3047, 4568} {
		e := byNPC[id]
		if !e.EGPObserved {
			t.Errorf("npc %d must be eg_observed", id)
		}
		if e.CostCopper == nil || *e.CostCopper != 90 {
			t.Errorf("npc %d cost_copper = %v, want 90", id, e.CostCopper)
		}
		hasEGSource := false
		for _, s := range e.Sources {
			if s.Layer == eglink.Layer && s.Build == eglink.TargetBuild {
				hasEGSource = true
			}
		}
		if !hasEGSource {
			t.Errorf("npc %d sources missing EG corroboration: %+v", id, e.Sources)
		}
	}
	if byNPC[331].EGPObserved {
		t.Errorf("npc 331 must not be marked eg_observed (not in EG trainers)")
	}
	if byNPC[331].Derivation != trainerDerivReference {
		t.Errorf("npc 331 derivation = %q", byNPC[331].Derivation)
	}

	sum := res.summaries[116]
	if !sum.ReferenceBacked || sum.TrainerCount != 29 || sum.EGPObservedCount != 2 ||
		sum.ReferenceURL != "https://www.wowhead.com/forever/spell=116/frostbolt" ||
		sum.ReferenceRetrievedAt != "2026-12-29" || sum.ReferenceTargetBuild != "1.60.1.71619" {
		t.Errorf("spell 116 summary = %+v", sum)
	}
	if sum.ExcludedCount != 8 {
		t.Errorf("spell 116 excluded_count = %d, want 8 (cjber-only mage trainers)", sum.ExcludedCount)
	}
	for _, bad := range []int64{2492, 5957, 5958} {
		if !containsID(sum.ExcludedNPCs, bad) {
			t.Errorf("spell 116 excluded_npcs missing %d: %v", bad, sum.ExcludedNPCs)
		}
	}
	if sum.ConflictSummary["reference_vs_cjber_class_inference_excluded"] != 8 {
		t.Errorf("spell 116 conflict_summary = %v", sum.ConflictSummary)
	}
	if s591 := res.summaries[591]; s591.TrainerCount != 31 || s591.ExcludedCount != 1 || !containsID(s591.ExcludedNPCs, 5994) {
		t.Errorf("spell 591 summary = %+v", s591)
	}
}

func TestUnlistedSpellSynthesisMergesObservedAndCurriculumWithGuard(t *testing.T) {
	cur := parseTrainerCurriculum(syntheticCurriculum(t, map[string]struct {
		Trainers []int64
		Spells   [][4]int64
	}{
		"MAGE": {
			Trainers: []int64{100, 101, 102},
			Spells:   [][4]int64{{90001, 8, 200, 6}, {90002, 12, 600, 6}},
		},
		"PRIEST": {
			Trainers: []int64{200, 201},
			Spells:   [][4]int64{{90001, 4, 100, 56}},
		},
	}))
	egTrainers := []eglink.TrainerRow{
		// 100 observed teaching 90001 AND 90002.
		{NPCID: 100, Services: []eglink.TrainerServiceRow{
			{SpellID: 90001, Costs: map[string]any{"5": int64(500)}},
			{SpellID: 90002, Costs: map[string]any{"5": int64(900)}},
		}},
		// 101 observed specialist: services omit 90001 -> must NOT be inferred.
		{NPCID: 101, Services: []eglink.TrainerServiceRow{
			{SpellID: 90002, Costs: map[string]any{"5": int64(900)}},
		}},
		// 200 observed specialist: services omit 90001 -> must NOT be inferred.
		{NPCID: 200, Services: []eglink.TrainerServiceRow{
			{SpellID: 90003, Costs: map[string]any{"5": int64(50)}},
		}},
		// 300 observed trainer not in any curriculum, teaches 90001.
		{NPCID: 300, Services: []eglink.TrainerServiceRow{
			{SpellID: 90001, Costs: map[string]any{"5": int64(500)}},
		}},
	}
	res := synthesizeTrainerServices(egTrainers, cur, &trainerRefDoc{Layer: trainerRefLayer})

	entries := res.services[90001]
	ids := entryNPCIDs(entries)
	// 100 & 300 observed; 102 inferred (MAGE); 101 & 200 excluded by guard; 201 inferred (PRIEST).
	want := []int64{100, 102, 201, 300}
	if !int64SetEqual(ids, want) {
		t.Fatalf("spell 90001 ids = %v, want %v", ids, want)
	}
	byNPC := map[int64]trainerEntryOut{}
	for _, e := range entries {
		byNPC[e.NPCID] = e
	}
	if byNPC[100].Derivation != trainerDerivObserved || !byNPC[100].EGPObserved || byNPC[100].SourceLayer != eglink.Layer {
		t.Errorf("npc 100 entry = %+v", byNPC[100])
	}
	if byNPC[300].Derivation != trainerDerivObserved {
		t.Errorf("npc 300 entry = %+v", byNPC[300])
	}
	for _, id := range []int64{102, 201} {
		e := byNPC[id]
		if e.Derivation != trainerDerivCJBERInferred {
			t.Errorf("npc %d derivation = %q, want %q", id, e.Derivation, trainerDerivCJBERInferred)
		}
		if e.SourceLayer != cjber.Layer || e.SourceBuild != cjber.SourceBuild {
			t.Errorf("npc %d layer/build = %q/%q", id, e.SourceLayer, e.SourceBuild)
		}
		if e.Level == nil || *e.Level != 4 && *e.Level != 8 {
			t.Errorf("npc %d level = %v, want class_spells level", id, e.Level)
		}
		if e.CostCopper == nil || (*e.CostCopper != 100 && *e.CostCopper != 200) {
			t.Errorf("npc %d cost_copper = %v, want class_spells fee", id, e.CostCopper)
		}
		if e.Attribution != cjberAttribution {
			t.Errorf("npc %d attribution = %q", id, e.Attribution)
		}
		if len(e.Sources) == 0 || e.Sources[0].Layer != cjber.Layer {
			t.Errorf("npc %d sources = %+v", id, e.Sources)
		}
	}
	if _, has := byNPC[101]; has {
		t.Error("observed-specialist guard failed: inferred 101")
	}
	if _, has := byNPC[200]; has {
		t.Error("observed-specialist guard failed: inferred 200")
	}
	sum := res.summaries[90001]
	if sum.ReferenceBacked {
		t.Error("unlisted spell must not be reference_backed")
	}
	if sum.TrainerCount != 4 || sum.EGPObservedCount != 2 || sum.ClassCurriculumInferredCount != 2 {
		t.Errorf("summary = %+v", sum)
	}
	if sum.ObservedSpecialistGuardExcluded != 2 || !containsID(sum.ExcludedNPCs, 101) || !containsID(sum.ExcludedNPCs, 200) {
		t.Errorf("guard excluded = %+v", sum)
	}
}

func TestAddTrainerServicesEmitsSynthesizedStatements(t *testing.T) {
	ref, err := loadTrainerReference()
	if err != nil {
		t.Fatalf("loadTrainerReference: %v", err)
	}
	b := newBuilder(DefaultTargetBuild)
	if err := addTrainerServices(b, testReferenceEGTrainers(), testReferenceCurriculum(t)); err != nil {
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
	if len(entries) != 29 || !int64SetEqual(entryNPCIDs(entries), wantRef116) {
		t.Errorf("emitted 116 trainers = %d %v", len(entries), entryNPCIDs(entries))
	}
	var sum trainerSynthesisSummary
	if err := json.Unmarshal([]byte(synthStmt.ValueJSON), &sum); err != nil {
		t.Fatalf("decode synthesis: %v", err)
	}
	if !sum.ReferenceBacked || sum.TrainerCount != 29 || sum.ReferenceURL == "" {
		t.Errorf("emitted synthesis summary = %+v", sum)
	}
	if len(ref.Spells) != 4 {
		t.Errorf("reference spell count = %d", len(ref.Spells))
	}
	// Unlisted spell statements must also be emitted with the oracle layer.
	var unlisted *oracle2.StatementInput
	cur := syntheticCurriculum(t, map[string]struct {
		Trainers []int64
		Spells   [][4]int64
	}{
		"WARRIOR": {Trainers: []int64{400, 401}, Spells: [][4]int64{{6673, 1, 10, 26}}},
	})
	b2 := newBuilder(DefaultTargetBuild)
	if err := addTrainerServices(b2, nil, cur); err != nil {
		t.Fatalf("addTrainerServices(unlisted): %v", err)
	}
	for i := range b2.stmts {
		if b2.stmts[i].Kind == "trainer_service" && b2.stmts[i].EntityID == "6673" && b2.stmts[i].Property == "trainers" {
			unlisted = &b2.stmts[i]
		}
	}
	if unlisted == nil {
		t.Fatal("unlisted spell 6673 statement not emitted from class curriculum")
	}
	var unlistedEntries []trainerEntryOut
	if err := json.Unmarshal([]byte(unlisted.ValueJSON), &unlistedEntries); err != nil {
		t.Fatalf("decode unlisted: %v", err)
	}
	if len(unlistedEntries) != 2 || unlistedEntries[0].Derivation != trainerDerivCJBERInferred {
		t.Errorf("unlisted entries = %+v", unlistedEntries)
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
