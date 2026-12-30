package oracle

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
)

func newSyntheticClientSkillAbilityDB(t *testing.T, rows [][5]int64) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "client-skillability-synthetic.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open synthetic client sqlite: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE SkillLineAbility (
		ID INTEGER PRIMARY KEY,
		Spell INTEGER,
		MinSkillLineRank INTEGER,
		TrivialSkillLineRankLow INTEGER,
		TrivialSkillLineRankHigh INTEGER
	)`); err != nil {
		t.Fatalf("create SkillLineAbility: %v", err)
	}
	for _, r := range rows {
		if _, err := db.Exec(`INSERT INTO SkillLineAbility
			(ID, Spell, MinSkillLineRank, TrivialSkillLineRankLow, TrivialSkillLineRankHigh)
			VALUES (?, ?, ?, ?, ?)`, r[0], r[1], r[2], r[3], r[4]); err != nil {
			t.Fatalf("insert SkillLineAbility %v: %v", r, err)
		}
	}
	return path
}

func TestLoadClientSkillAbilitiesSyntheticRowsAndDuplicates(t *testing.T) {
	path := newSyntheticClientSkillAbilityDB(t, [][5]int64{
		{1, 9001, 1, 230, 255}, // first 9001 row wins
		{2, 9001, 1, 230, 255}, // identical duplicate (not conflicting)
		{3, 9002, 1, 0, 0},     // lowest ID for conflicting duplicate wins
		{4, 9002, 1, 10, 20},   // conflicting duplicate is counted, never merged
		{5, 0, 1, 50, 60},      // non-positive spell skipped
		{6, 9003, 1, 100, 120},
	})
	got, err := loadClientSkillAbilities(path)
	if err != nil {
		t.Fatalf("loadClientSkillAbilities: %v", err)
	}
	if got.Rows != 6 || got.DistinctSpells != 3 || got.DuplicateSpells != 2 || got.ConflictingDuplicates != 1 {
		t.Fatalf("lookup stats = rows %d distinct %d dup %d conflicting %d, want 6/3/2/1",
			got.Rows, got.DistinctSpells, got.DuplicateSpells, got.ConflictingDuplicates)
	}
	if got.BySpell[9001] != (foreverSkillThreshold{Yellow: 230, Grey: 255}) {
		t.Errorf("9001 threshold = %+v, want 230/255", got.BySpell[9001])
	}
	if got.BySpell[9002] != (foreverSkillThreshold{Yellow: 0, Grey: 0}) {
		t.Errorf("9002 threshold = %+v, want lowest-ID 0/0", got.BySpell[9002])
	}
	if got.BySpell[9003] != (foreverSkillThreshold{Yellow: 100, Grey: 120}) {
		t.Errorf("9003 threshold = %+v, want 100/120", got.BySpell[9003])
	}
}

func TestForeverFraddonsRecipeSkillBreakpointsFromClientDoNotTouchLearnableSkill(t *testing.T) {
	clientPath := newSyntheticClientSkillAbilityDB(t, [][5]int64{
		// MinSkillLineRank is 1 on both rows: it must NEVER surface as any emitted field.
		{10, 9101, 1, 235, 260},
		{11, 9102, 1, 100, 120},
	})
	lookup, err := loadClientSkillAbilities(clientPath)
	if err != nil {
		t.Fatalf("loadClientSkillAbilities: %v", err)
	}
	db := newSyntheticRecipeKV(t, map[string]string{
		// Recipe y/r differ from the client row on 9101: the client value wins.
		"9101": `{"s":164,"l":230,"y":240,"g":245,"r":255,"m":500,"re":{"100":2},"t":[7],"i":[300]}`,
		"9102": `{"s":171,"l":100,"y":100,"g":110,"r":120,"k":2,"m":500,"re":{"101":1},"t":[],"i":[]}`,
	})
	doc, err := decodeForeverFraddonsRecipes(db, map[int64]string{164: "Synthetic Profession A", 171: "Synthetic Profession B"})
	if err != nil {
		t.Fatalf("decodeForeverFraddonsRecipes: %v", err)
	}
	doc.SkillAbilities = lookup

	b := newBuilder("1.60.1.71619")
	for _, id := range []int64{500, 100, 101, 300} {
		if err := b.addBase("item", id, "name", "Synthetic item", "client"); err != nil {
			t.Fatalf("add item %d: %v", id, err)
		}
	}
	if err := b.addBase("npc", 7, "name", "Synthetic NPC", "client"); err != nil {
		t.Fatalf("add npc 7: %v", err)
	}
	acct, err := addForeverFraddonsRecipes(b, doc)
	if err != nil {
		t.Fatalf("addForeverFraddonsRecipes: %v", err)
	}
	if acct.CraftedByItems != 1 || acct.RecipesEmitted != 2 || acct.SkillThresholdsResolved != 2 {
		t.Fatalf("accounting = %+v, want 1 item / 2 recipes / 2 thresholds", acct)
	}
	if acct.SkillThresholdMismatches != 1 {
		t.Errorf("recipe-vs-client mismatch accounting = %d, want 1 (only 9101 differs)", acct.SkillThresholdMismatches)
	}
	st := findStatementByEntity(b.stmts, "item_source", "500", "crafted_by")
	if st == nil {
		t.Fatal("missing crafted_by for item 500")
	}
	var v foreverCraftedByValue
	if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil {
		t.Fatalf("decode crafted_by: %v", err)
	}
	if len(v.Recipes) != 2 {
		t.Fatalf("recipes = %d, want 2", len(v.Recipes))
	}
	r1 := v.Recipes[0]
	if r1.RecipeSpellID != 9101 {
		t.Fatalf("recipe[0] spell = %d, want 9101", r1.RecipeSpellID)
	}
	if r1.YellowSkill != 235 || r1.GreySkill != 260 {
		t.Errorf("recipe[0] yellow/grey = %d/%d, want client SkillLineAbility values 235/260", r1.YellowSkill, r1.GreySkill)
	}
	if r1.SkillThresholdSource != "client SkillLineAbility (1.60.1.71619)" {
		t.Errorf("recipe[0] skill_threshold_source = %q, want exact client SkillLineAbility (1.60.1.71619)", r1.SkillThresholdSource)
	}
	// Learnable skill stays Slice 4's `l` (230), never MinSkillLineRank (1).
	if r1.LearnableSkill != 230 || r1.LearnableSkill == 1 {
		t.Errorf("recipe[0] learnable_skill = %d, want unchanged 230 (never MinSkillLineRank 1)", r1.LearnableSkill)
	}
	if r1.LearnableSkillSource != "server_derived" {
		t.Errorf("recipe[0] learnable_skill_source = %q, want server_derived", r1.LearnableSkillSource)
	}
	// All non-breakpoint fields must be identical to the pre-existing recipe shape.
	got := r1
	got.YellowSkill, got.GreySkill, got.SkillThresholdSource = 0, 0, ""
	want := foreverRecipeValueRecipe{
		RecipeSpellID:        9101,
		SkillLine:            164,
		SkillLineName:        "Synthetic Profession A",
		LearnableSkill:       230,
		LearnableSkillSource: "server_derived",
		TrainerNPCIDs:        []int64{7},
		RecipeItemIDs:        []int64{300},
		Reagents:             []foreverRecipeReagent{{ItemID: 100, Count: 2}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("recipe[0] non-breakpoint fields changed:\n got=%+v\nwant=%+v", got, want)
	}
	r2 := v.Recipes[1]
	if r2.LearnableSkill != 100 || r2.YellowSkill != 100 || r2.GreySkill != 120 ||
		r2.SkillThresholdSource != foreverSkillThresholdLabel || r2.LearnableSkillSource != "warcraft_wiki_forever" {
		t.Errorf("recipe[1] = %+v", r2)
	}
	raw := strings.ToLower(st.ValueJSON)
	if strings.Contains(raw, "wowhead") || strings.Contains(raw, "minskilllinerank") {
		t.Errorf("crafted_by value must never mention wowhead/MinSkillLineRank: %s", st.ValueJSON)
	}
}

func TestForeverFraddonsRecipeMissingClientSkillAbilityFailsLoud(t *testing.T) {
	db := newSyntheticRecipeKV(t, map[string]string{
		"9999": `{"s":164,"l":230,"y":240,"g":245,"r":255,"m":500,"re":{"100":2},"t":[],"i":[]}`,
	})
	doc, err := decodeForeverFraddonsRecipes(db, map[int64]string{164: "Synthetic Profession A"})
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	b := newBuilder("1.60.1.71619")
	for _, id := range []int64{500, 100} {
		if err := b.addBase("item", id, "name", "Synthetic item", "client"); err != nil {
			t.Fatalf("add item: %v", err)
		}
	}
	// Missing lookup entirely -> loud error, nothing emitted.
	doc.SkillAbilities = nil
	if _, err := addForeverFraddonsRecipes(b, doc); err == nil || !strings.Contains(err.Error(), "SkillLineAbility") {
		t.Fatalf("nil lookup err = %v, want SkillLineAbility error", err)
	}
	// Lookup present but recipe spell absent -> loud error, never guessed.
	doc.SkillAbilities = &foreverSkillAbilityLookup{BySpell: map[int64]foreverSkillThreshold{1: {Yellow: 2, Grey: 3}}}
	if _, err := addForeverFraddonsRecipes(b, doc); err == nil || !strings.Contains(err.Error(), "9999") {
		t.Fatalf("missing recipe threshold err = %v, want error naming recipe spell 9999", err)
	}
	if st := findStatementByEntity(b.stmts, "item_source", "500", "crafted_by"); st != nil {
		t.Errorf("crafted_by must not be emitted when the client threshold is missing: %s", st.ValueJSON)
	}
}

func TestForeverFraddonsRecipeRealClientSkillLineAbilityCoverage(t *testing.T) {
	if _, err := os.Stat(client.DefaultClientDB); err != nil {
		t.Skip("pinned client sqlite not present on this host")
	}
	lookup, err := loadClientSkillAbilities(client.DefaultClientDB)
	if err != nil {
		t.Skipf("client SkillLineAbility not available: %v", err)
	}
	if lookup.Rows != 7861 || lookup.DistinctSpells != 7391 || lookup.DuplicateSpells != 72 || lookup.ConflictingDuplicates != 0 {
		t.Errorf("client SkillLineAbility lookup = rows %d distinct %d dup %d conflicting %d, want 7861/7391/72/0",
			lookup.Rows, lookup.DistinctSpells, lookup.DuplicateSpells, lookup.ConflictingDuplicates)
	}
	if _, err := os.Stat(DefaultForeverFraddonsDB); err != nil {
		t.Skip("pinned foreverfraddons sqlite not present on this host")
	}
	db, err := openPinnedForeverFraddons("")
	if err != nil {
		t.Fatalf("openPinnedForeverFraddons: %v", err)
	}
	defer db.Close()
	doc, err := decodeForeverFraddonsRecipes(db, nil)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	resolved, missing, mismatched := 0, 0, 0
	for _, e := range doc.Entries {
		th, ok := lookup.BySpell[e.RecipeSpellID]
		if !ok {
			missing++
			continue
		}
		resolved++
		if th.Yellow != e.YellowSkill || th.Grey != e.GreySkill {
			mismatched++
		}
	}
	if len(doc.Entries) != 2249 {
		t.Fatalf("recipe entries = %d, want 2249", len(doc.Entries))
	}
	if resolved != 2249 || missing != 0 || mismatched != 0 {
		t.Errorf("real slice coverage = resolved %d missing %d mismatched %d, want 2249/0/0", resolved, missing, mismatched)
	}
}
