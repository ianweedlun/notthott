package oracle

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
)

func newSyntheticRecipeKV(t *testing.T, recipes map[string]string) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ff-recipe-synthetic.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open synthetic sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE kv (tbl TEXT, entity_key TEXT, value_json TEXT, PRIMARY KEY(tbl, entity_key))`); err != nil {
		t.Fatalf("create kv: %v", err)
	}
	for k, v := range recipes {
		if _, err := db.Exec(`INSERT INTO kv(tbl, entity_key, value_json) VALUES ('recipe', ?, ?)`, k, v); err != nil {
			t.Fatalf("insert recipe %s: %v", k, err)
		}
	}
	return db
}

func TestForeverFraddonsRecipeDecodeJoinGatesAndAggregation(t *testing.T) {
	db := newSyntheticRecipeKV(t, map[string]string{
		// Item 500: two recipes; recipe 9001 k absent, 9002 k=2.
		"9001": `{"s":164,"l":100,"y":105,"g":110,"r":115,"m":500,"re":{"100":2,"101":1,"999":3},"t":[7,8,999],"i":[300,999]}`,
		"9002": `{"s":171,"l":0,"y":0,"g":0,"r":0,"k":2,"m":500,"re":{"100":4},"t":[7],"i":[]}`,
		// Item 501: single recipe, k=1 (trainer observed), skill line 197 absent from client map.
		"9003": `{"s":197,"l":150,"y":155,"g":160,"r":165,"k":1,"m":501,"re":{"101":1},"t":[999],"i":[300]}`,
		// Row missing m -> skipped defensively.
		"9004": `{"s":164,"l":1,"y":2,"g":3,"r":4,"re":{"100":1}}`,
		// Malformed key -> skipped.
		"oops": `{"s":164,"l":1,"y":2,"g":3,"r":4,"m":500,"re":{"100":1}}`,
	})
	skillNames := map[int64]string{164: "Synthetic Prof A", 171: "Synthetic Prof B"}
	doc, err := decodeForeverFraddonsRecipes(db, skillNames)
	if err != nil {
		t.Fatalf("decodeForeverFraddonsRecipes: %v", err)
	}
	if doc.TotalRows != 5 || doc.SkippedBadKey != 1 || doc.SkippedBadMade != 1 || len(doc.Entries) != 3 {
		t.Fatalf("decode counts = total %d badkey %d badmade %d entries %d, want 5/1/1/3",
			doc.TotalRows, doc.SkippedBadKey, doc.SkippedBadMade, len(doc.Entries))
	}

	b := newBuilder("1.60.1.71619")
	for _, id := range []int64{500, 501, 100, 101, 300} {
		if err := b.addBase("item", id, "name", "Synthetic item", "client"); err != nil {
			t.Fatalf("add item %d: %v", id, err)
		}
	}
	for _, id := range []int64{7, 8} {
		if err := b.addBase("npc", id, "name", "Synthetic NPC", "client"); err != nil {
			t.Fatalf("add npc %d: %v", id, err)
		}
	}
	// Pre-existing statements must stay byte-identical.
	mustAdd := func(kind string, id int64, prop string, val any, src string) {
		t.Helper()
		if err := b.addBase(kind, id, prop, val, src); err != nil {
			t.Fatalf("add %s %d %s: %v", kind, id, prop, err)
		}
	}
	mustAdd("item_source", 500, "sold_by", map[string]any{"npc_ids": []int64{7}, "count": 1}, "annot:foreverfraddons")
	mustAdd("item_source", 500, "designed", []map[string]any{{"chance": 12.5, "source_id": 7, "source_kind": "npc"}}, "world:polestar item_source")
	snapshot := append([]oracle2.StatementInput(nil), b.stmts...)
	before := len(b.stmts)

	// Client SkillLineAbility yellow/grey breakpoints (first-party tier 0).
	doc.SkillAbilities = &foreverSkillAbilityLookup{
		Rows: 3, DistinctSpells: 3,
		BySpell: map[int64]foreverSkillThreshold{
			9001: {Yellow: 105, Grey: 115},
			9002: {Yellow: 0, Grey: 0},
			9003: {Yellow: 155, Grey: 165},
		},
	}
	acct, err := addForeverFraddonsRecipes(b, doc)
	if err != nil {
		t.Fatalf("addForeverFraddonsRecipes: %v", err)
	}
	if acct.SkillThresholdsResolved != 3 || acct.SkillThresholdMismatches != 0 {
		t.Errorf("skill threshold accounting = resolved %d mismatches %d, want 3/0", acct.SkillThresholdsResolved, acct.SkillThresholdMismatches)
	}
	if acct.CraftedByItems != 2 || acct.MultiRecipeItems != 1 || acct.RecipesEmitted != 3 {
		t.Fatalf("emission accounting = %+v, want 2 items / 1 multi / 3 recipes", acct)
	}
	if acct.ReagentEntriesValid != 4 || acct.ReagentEntriesSkipped != 1 {
		t.Errorf("reagent accounting = valid %d skipped %d, want 4/1", acct.ReagentEntriesValid, acct.ReagentEntriesSkipped)
	}
	if acct.TrainerRefsValid != 3 || acct.TrainerRefsSkipped != 2 {
		t.Errorf("trainer ref accounting = valid %d skipped %d, want 3/2", acct.TrainerRefsValid, acct.TrainerRefsSkipped)
	}
	if acct.RecipeItemRefsValid != 2 || acct.RecipeItemRefsSkipped != 1 {
		t.Errorf("recipe item ref accounting = valid %d skipped %d, want 2/1", acct.RecipeItemRefsValid, acct.RecipeItemRefsSkipped)
	}
	if got := len(b.stmts) - before; got != 2 {
		t.Fatalf("emitted %d statements, want 2 (one crafted_by per item)", got)
	}
	for _, old := range snapshot {
		var kept *oracle2.StatementInput
		for i := range b.stmts {
			if b.stmts[i].GUID == old.GUID {
				kept = &b.stmts[i]
				break
			}
		}
		if kept == nil || !reflect.DeepEqual(*kept, old) {
			t.Errorf("pre-existing statement %s changed or removed", old.GUID)
		}
	}

	st := findStatementByEntity(b.stmts, "item_source", "500", "crafted_by")
	if st == nil {
		t.Fatal("missing crafted_by for item 500")
	}
	if st.Layer != foreverFillsLayer || st.TargetBuild != "1.60.1.71542" || st.SourceCommit != trainerExactSourceCommit {
		t.Errorf("crafted_by layer/build/commit = %s/%s/%v", st.Layer, st.TargetBuild, st.SourceCommit)
	}
	if !strings.HasSuffix(stValueString(st), "/ recipe") {
		t.Errorf("crafted_by source = %q, want .../ recipe", stValueString(st))
	}
	if strings.Contains(strings.ToLower(st.ValueJSON), "wowhead") {
		t.Errorf("crafted_by value must never mention wowhead: %s", st.ValueJSON)
	}
	var v foreverCraftedByValue
	if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil {
		t.Fatalf("decode crafted_by value: %v", err)
	}
	if v.Count != 2 || len(v.Recipes) != 2 {
		t.Fatalf("crafted_by[500] count=%d recipes=%d, want 2/2", v.Count, len(v.Recipes))
	}
	if v.Recipes[0].RecipeSpellID != 9001 || v.Recipes[1].RecipeSpellID != 9002 {
		t.Fatalf("recipes order = %d,%d, want 9001,9002", v.Recipes[0].RecipeSpellID, v.Recipes[1].RecipeSpellID)
	}
	r1 := v.Recipes[0]
	if r1.SkillLine != 164 || r1.SkillLineName != "Synthetic Prof A" ||
		r1.LearnableSkill != 100 || r1.YellowSkill != 105 || r1.GreySkill != 115 {
		t.Errorf("recipe 9001 fields = %+v", r1)
	}
	if r1.SkillThresholdSource != foreverSkillThresholdLabel {
		t.Errorf("recipe 9001 skill_threshold_source = %q, want %q", r1.SkillThresholdSource, foreverSkillThresholdLabel)
	}
	if r1.LearnableSkillSource != "server_derived" {
		t.Errorf("recipe 9001 k-missing source = %q, want server_derived", r1.LearnableSkillSource)
	}
	if !reflect.DeepEqual(r1.TrainerNPCIDs, []int64{7, 8}) {
		t.Errorf("recipe 9001 trainers = %v, want [7 8] (unknown 999 filtered)", r1.TrainerNPCIDs)
	}
	if !reflect.DeepEqual(r1.RecipeItemIDs, []int64{300}) {
		t.Errorf("recipe 9001 recipe items = %v, want [300] (unknown 999 filtered)", r1.RecipeItemIDs)
	}
	wantReagents := []foreverRecipeReagent{{ItemID: 100, Count: 2}, {ItemID: 101, Count: 1}}
	if !reflect.DeepEqual(r1.Reagents, wantReagents) {
		t.Errorf("recipe 9001 reagents = %+v, want %+v (unknown 999 filtered, exact counts)", r1.Reagents, wantReagents)
	}
	r2 := v.Recipes[1]
	if r2.LearnableSkillSource != "warcraft_wiki_forever" || r2.SkillLineName != "Synthetic Prof B" {
		t.Errorf("recipe 9002 = %+v, want warcraft_wiki_forever + Synthetic Prof B", r2)
	}
	if r2.RecipeItemIDs == nil || r2.TrainerNPCIDs == nil || r2.Reagents == nil {
		t.Errorf("recipe 9002 arrays must be [] not null: %s", st.ValueJSON)
	}
	if v.Attribution != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" ||
		v.TargetBuild != "1.60.1.71542" || v.SliceBuild != "2026-12-29" ||
		v.SourceCommit != trainerExactSourceCommit || v.SkillLineNameSource == "" {
		t.Errorf("crafted_by provenance metadata = %+v", v)
	}

	st501 := findStatementByEntity(b.stmts, "item_source", "501", "crafted_by")
	if st501 == nil {
		t.Fatal("missing crafted_by for item 501")
	}
	var v501 foreverCraftedByValue
	if err := json.Unmarshal([]byte(st501.ValueJSON), &v501); err != nil {
		t.Fatalf("decode crafted_by 501: %v", err)
	}
	r := v501.Recipes[0]
	if r.LearnableSkillSource != "trainer_observed" {
		t.Errorf("k=1 source = %q, want trainer_observed", r.LearnableSkillSource)
	}
	if r.SkillLine != 197 || r.SkillLineName != "" {
		t.Errorf("absent client SkillLine 197 must keep empty name: %+v", r)
	}
	if len(r.TrainerNPCIDs) != 0 || len(r.RecipeItemIDs) != 1 || r.RecipeItemIDs[0] != 300 {
		t.Errorf("recipe 9003 refs = trainers %v items %v, want no held trainers + item 300", r.TrainerNPCIDs, r.RecipeItemIDs)
	}
}

func stValueString(st *oracle2.StatementInput) string {
	if st == nil {
		return ""
	}
	if s, ok := st.Source.(string); ok {
		return s
	}
	return ""
}

func TestForeverFraddonsRecipeRealSliceDecode(t *testing.T) {
	if _, err := os.Stat(DefaultForeverFraddonsDB); err != nil {
		t.Skip("pinned foreverfraddons sqlite not present on this host")
	}
	skillNames, err := loadClientSkillLineNames(client.DefaultClientDB)
	if err != nil {
		t.Skipf("client SkillLine not available: %v", err)
	}
	db, err := openPinnedForeverFraddons("")
	if err != nil {
		t.Fatalf("openPinnedForeverFraddons: %v", err)
	}
	defer db.Close()
	doc, err := decodeForeverFraddonsRecipes(db, skillNames)
	if err != nil {
		t.Fatalf("decodeForeverFraddonsRecipes: %v", err)
	}
	if doc.TotalRows != 2255 {
		t.Fatalf("recipe rows = %d, want 2255", doc.TotalRows)
	}
	if doc.SkippedBadMade != 6 || len(doc.Entries) != 2249 {
		t.Fatalf("bad-made skipped=%d entries=%d, want 6/2249", doc.SkippedBadMade, len(doc.Entries))
	}
	skillLines := map[int64]bool{}
	byMade := map[int64]int{}
	trainers, recipeItems, reagents := 0, 0, 0
	for _, e := range doc.Entries {
		skillLines[e.SkillLine] = true
		byMade[e.ItemMade]++
		trainers += len(e.TrainerNPCIDs)
		recipeItems += len(e.RecipeItemIDs)
		reagents += len(e.Reagents)
		if e.SkillLine > 0 && e.SkillLineName == "" {
			t.Errorf("skill line %d must resolve a non-empty name from client SkillLine", e.SkillLine)
		}
	}
	if len(skillLines) != 12 {
		t.Errorf("distinct skill lines = %d, want 12", len(skillLines))
	}
	if len(byMade) != 2242 {
		t.Errorf("distinct crafted items = %d, want 2242", len(byMade))
	}
	multi := 0
	for _, n := range byMade {
		if n > 1 {
			multi++
		}
	}
	if multi != 7 {
		t.Errorf("multi-recipe items = %d, want 7", multi)
	}
	if trainers != 3809 || recipeItems != 1814 || reagents != 7482 {
		t.Errorf("joined inner refs = trainers %d recipe-items %d reagents %d, want 3809/1814/7482",
			trainers, recipeItems, reagents)
	}
	// Spot-check a 2-recipe item (6037: recipes 10098 + 11480) gets both, sorted.
	var sample []foreverRecipeEntry
	for _, e := range doc.Entries {
		if e.ItemMade == 6037 {
			sample = append(sample, e)
		}
	}
	if len(sample) != 2 || sample[0].RecipeSpellID != 10098 || sample[1].RecipeSpellID != 11480 {
		t.Fatalf("item 6037 recipes = %+v, want 10098 then 11480", sample)
	}
	// k badges preserved accurately.
	counts := map[string]int{}
	for _, e := range doc.Entries {
		counts[e.LearnableSkillSource]++
	}
	if counts["trainer_observed"] == 0 || counts["warcraft_wiki_forever"] == 0 || counts["server_derived"] == 0 {
		t.Errorf("learnable skill source counts = %v, want all three classes present", counts)
	}
}
