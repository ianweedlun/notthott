package askengine

import (
	"context"
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The 12 pre-card frozen CSV files (ask-eval-13-expand.csv is additive and never
// part of the collision-freeze set).
var frozenAskEvalFiles = []string{
	"ask-eval-02.csv",
	"ask-eval-03.csv",
	"ask-eval-04.csv",
	"ask-eval-05.csv",
	"ask-eval-06.csv",
	"ask-eval-07.csv",
	"ask-eval-08.csv",
	"ask-eval-09-facts.csv",
	"ask-eval-10-view.csv",
	"ask-eval-11-rare.csv",
	"ask-eval-12-dungeon.csv",
	"ask-eval-template.csv",
}

func loadFrozen323Queries(t *testing.T) []string {
	t.Helper()
	dir := filepath.Join("..", "..", "..", "toolkit", "validation")
	var queries []string
	for _, name := range frozenAskEvalFiles {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("open frozen %s: %v", name, err)
		}
		r := csv.NewReader(f)
		r.FieldsPerRecord = -1
		recs, err := r.ReadAll()
		f.Close()
		if err != nil || len(recs) < 2 {
			t.Fatalf("read frozen %s: err=%v rows=%d", name, err, len(recs))
		}
		qi := -1
		for i, h := range recs[0] {
			if h == "query" {
				qi = i
				break
			}
		}
		if qi < 0 {
			t.Fatalf("no query column in %s", name)
		}
		for _, row := range recs[1:] {
			if qi < len(row) {
				queries = append(queries, row[qi])
			}
		}
	}
	if len(queries) != 323 {
		t.Fatalf("frozen query count = %d, want 323", len(queries))
	}
	return queries
}

func TestExpandPatternsMatchZeroFrozenQueries(t *testing.T) {
	queries := loadFrozen323Queries(t)
	patterns := expandAllPatterns()
	if len(patterns) == 0 {
		t.Fatal("no expansion patterns registered")
	}
	for i, re := range patterns {
		for _, q := range queries {
			if re.MatchString(q) {
				t.Errorf("expandAllPatterns[%d] %s matches frozen query %q", i, re.String(), q)
			}
		}
	}
	for _, q := range queries {
		if rule, _, ok := matchExpandRule(q); ok {
			t.Errorf("matchExpandRule matched frozen query %q (rule kind=%s intent=%s)", q, rule.kind, rule.intent)
		}
	}
	t.Logf("collision check: %d expansion regexes x %d frozen queries -> 0 collisions", len(patterns), len(queries))
}

func TestExpandD5JittersAndRoutingShapes(t *testing.T) {
	// Frozen Jitters phrasing must never be claimed by npc.drops (D5).
	if _, ok := expandPreDispatch(context.Background(), nil, "what does Jitters drop?"); ok {
		t.Fatal("expandPreDispatch claimed frozen 'what does Jitters drop?'")
	}
	if rule, _, ok := matchExpandRule("what does Jitters drop?"); ok {
		t.Fatalf("matchExpandRule matched frozen Jitters phrasing: %+v", rule)
	}
	cases := []struct {
		q      string
		intent string
		kind   string
	}{
		{"who trains Mining in Orgrimmar?", intentProfTrainer, "profession"},
		{"where is the mining trainer in Orgrimmar?", intentProfTrainer, "profession"},
		{"what does Brother Wilhelm teach?", intentTrainerSpells, "trainer_spells"},
		{"which spells does Brother Wilhelm teach?", intentTrainerSpells, "trainer_spells"},
		{"how much does training Frostbolt cost?", intentTrainerSpells, "trainer_cost"},
		{"what does Tharynn Bouden sell?", intentVendorStock, "vendor_stock"},
		{"how many items does Tharynn Bouden sell?", intentVendorStock, "vendor_stock"},
		{"what is on vendor 66's stock?", intentVendorStock, "vendor_stock"},
		{"what can Jitters drop?", intentNPCDrops, "npc_drops"},
		{"what can NPC 288 drop?", intentNPCDrops, "npc_drops"},
		{"how much does Coarse Thread cost?", intentItemPrice, "item_price"},
		{"what does item 2320 sell for?", intentItemPrice, "item_price"},
		{"how much is item 2320?", intentItemPrice, "item_price"},
		{"what does Coarse Thread cost?", intentItemPrice, "item_price"},
		{"what profession makes a Linen Bag?", intentUnheldDomain, "unheld"},
	}
	for _, tc := range cases {
		rule, _, ok := matchExpandRule(tc.q)
		if !ok || rule.intent != tc.intent || rule.kind != tc.kind {
			t.Errorf("%q -> rule=%+v ok=%v, want intent=%s kind=%s", tc.q, rule, ok, tc.intent, tc.kind)
		}
	}
}

func TestExpandExactResolutionFailClosed(t *testing.T) {
	st := &memStore{
		build: "1.60.1.71619",
		records: map[string]map[int64]*RecordData{
			"item": {
				19019: {Kind: "item", ID: 19019, Name: "Thunderfury, Blessed Blade of the Windseeker"},
				2320:  {Kind: "item", ID: 2320, Name: "Coarse Thread"},
				11:    {Kind: "item", ID: 11, Name: "Amethyst Phial"},
				12:    {Kind: "item", ID: 12, Name: "Amethyst Phial"},
			},
			"npc": {
				288: {Kind: "npc", ID: 288, Name: "Jitters"},
				927: {Kind: "npc", ID: 927, Name: "Brother Wilhelm"},
			},
		},
	}
	ctx := context.Background()

	// D4: short prefix of a longer stored name must NOT resolve.
	if _, _, stCode := resolveExpandExact(ctx, st, "item", "Thunderfury"); stCode != "not_found" {
		t.Errorf("short name Thunderfury resolved with status %s, want not_found (D4 exact only)", stCode)
	}
	// Exact name resolves the unique match.
	rec, _, stCode := resolveExpandExact(ctx, st, "item", "Coarse Thread")
	if stCode != "ok" || rec == nil || rec.ID != 2320 {
		t.Fatalf("Coarse Thread -> rec=%v status=%s", rec, stCode)
	}
	// Exact duplicate names stay ambiguous with sorted candidates, never first-ID.
	_, cands, stCode := resolveExpandExact(ctx, st, "item", "Amethyst Phial")
	if stCode != "ambiguous" || len(cands) != 2 || cands[0].ID != 11 || cands[1].ID != 12 {
		t.Errorf("Amethyst Phial -> status=%s cands=%v, want 2 sorted candidates", stCode, cands)
	}
	// ID resolution works for 'item 2320' and bare digits.
	if rec, _, stCode := resolveExpandExact(ctx, st, "item", "item 2320"); stCode != "ok" || rec.ID != 2320 {
		t.Errorf("item 2320 -> status=%s", stCode)
	}
	// Offline memStore miss still preserves the new intent (never quest.money / item.fact).
	for _, q := range []string{"how much does Coarse Thread cost?", "what does Coarse Thread cost?"} {
		r, ok := expandPreDispatch(ctx, st, q)
		if !ok || r.Intent != intentItemPrice {
			t.Errorf("%q -> ok=%v intent=%q, want item.price", q, ok, r.Intent)
		}
	}
	r, ok := expandPreDispatch(ctx, st, "how much does training Frostbolt cost?")
	if !ok || r.Intent != intentTrainerSpells {
		t.Errorf("training cost offline -> intent=%q, want trainer.spells_taught_by", r.Intent)
	}
}

func TestExpandMissCopyHonestyAndDomainSpec(t *testing.T) {
	domainMains := map[string]string{
		"no_recipe_data":                     "We hold no recipe or profession-craft data",
		"no_item_teaches_spell_data":         "We hold no item-teaches-spell data",
		"no_item_rep_requirement_data":       "We hold no item reputation-requirement data",
		"no_dungeon_loot_data":               "We hold no dungeon loot mapping",
		"no_profession_trainer_service_data": "We hold no trainer-service rows for professions (npc trainer labels are held)",
		"no_spell_learn_level_data":          "We hold no spell learn-level table",
	}
	for reason, wantMain := range domainMains {
		resp := Response{Status: "not_found", Intent: intentUnheldDomain, Reason: reason, Build: "1.60.1.71619",
			Entities: []Entity{{Kind: "item", ID: 4238, Name: "Linen Bag", Href: "/items/4238"}}}
		m, b := Headline(resp)
		if m != wantMain {
			t.Errorf("reason %s main = %q, want %q", reason, m, wantMain)
		}
		assertHonestMissBody(t, reason, m, b)
		if reason == "no_recipe_data" && !strings.Contains(b, "[Linen Bag]") {
			t.Errorf("crafting miss body missing held Linen Bag reference: %s", b)
		}
	}

	missCases := []Response{
		{Status: "not_found", Intent: intentProfTrainer, Reason: "zone_not_found", Build: "1.60.1.71619"},
		{Status: "not_found", Intent: intentProfTrainer, Reason: "profession_trainer_not_recorded", Fields: map[string]any{"skill": "Engineering Trainer", "zone": "Orgrimmar"}, Build: "1.60.1.71619"},
		{Status: "not_found", Intent: intentTrainerSpells, Reason: "trainer_services_not_recorded", Entity: &Entity{Kind: "npc", ID: 3357, Name: "Makaru"}, Build: "1.60.1.71619"},
		{Status: "not_found", Intent: intentTrainerSpells, Reason: "npc_not_found"},
		{Status: "not_found", Intent: intentTrainerSpells, Reason: "spell_not_found"},
		{Status: "not_found", Intent: intentTrainerSpells, Reason: "trainer_service_cost_not_recorded"},
		{Status: "not_found", Intent: intentVendorStock, Reason: "vendor_stock_not_recorded", Entity: &Entity{Kind: "npc", ID: 197, Name: "Marshal McBride"}},
		{Status: "not_found", Intent: intentNPCDrops, Reason: "npc_drop_sources_not_recorded", Entity: &Entity{Kind: "npc", ID: 288, Name: "Jitters"}},
		{Status: "not_found", Intent: intentItemPrice, Reason: "item_not_found"},
		{Status: "not_found", Intent: intentItemPrice, Reason: "item_price_not_recorded"},
		{Status: "ambiguous", Intent: intentItemPrice, Reason: "item_ambiguous", Candidates: []Candidate{{Kind: "item", ID: 11, Name: "Amethyst Phial"}, {Kind: "item", ID: 12, Name: "Amethyst Phial"}}},
		{Status: "ambiguous", Intent: intentProfTrainer, Reason: "zone_ambiguous"},
	}
	for _, resp := range missCases {
		m, b := Headline(resp)
		assertHonestMissBody(t, resp.Reason, m, b)
	}
}

func assertHonestMissBody(t *testing.T, ctxLabel, m, b string) {
	t.Helper()
	lb := strings.ToLower(b)
	lm := strings.ToLower(m)
	if !strings.Contains(b, "Reported, not guessed.") {
		t.Errorf("%s: body missing 'Reported, not guessed.': %s", ctxLabel, b)
	}
	if !strings.Contains(lb, "held") && !strings.Contains(lb, "not recorded") {
		t.Errorf("%s: body missing held/not recorded language: %s", ctxLabel, b)
	}
	for _, bad := range []string{"does not exist", "never", "sells nothing", "nobody trains"} {
		if strings.Contains(lb, bad) || strings.Contains(lm, bad) {
			t.Errorf("%s: found forbidden phrase %q in %q / %q", ctxLabel, bad, m, b)
		}
	}
}

func TestExpandCopperFormattingAndAltCap(t *testing.T) {
	cases := map[int64]string{
		0:       "0c",
		2:       "2c",
		10:      "10c",
		90:      "90c",
		105:     "1s 5c",
		1234:    "12s 34c",
		1276777: "127g 67s 77c",
	}
	for in, want := range cases {
		if got := formatCopperGSC(in); got != want {
			t.Errorf("formatCopperGSC(%d) = %q, want %q", in, got, want)
		}
	}
	long := strings.Repeat("x", 300)
	if got := clampExpandAlt(long); len([]rune(got)) > 240 {
		t.Errorf("clampExpandAlt returned %d runes, want <= 240", len([]rune(got)))
	}
}
