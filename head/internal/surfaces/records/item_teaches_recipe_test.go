package records

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type fakeItemRecipeTeachQuerier struct {
	learn  map[int64][]oracle2.SpellLearnEdge
	recipe map[int64]oracle2.HeldRecipeTeach
	stmts  []oracle2.StatementRow
}

func (f fakeItemRecipeTeachQuerier) QueryStatementsByKinds(_ context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	ks := map[string]bool{}
	for _, k := range kinds {
		ks[k] = true
	}
	is := map[string]bool{}
	for _, id := range entityIDs {
		is[id] = true
	}
	var out []oracle2.StatementRow
	for _, st := range f.stmts {
		if ks[st.Kind] && is[st.EntityID] {
			out = append(out, st)
		}
	}
	return out, nil
}

func (f fakeItemRecipeTeachQuerier) ItemLearnEdges(context.Context) (map[int64][]oracle2.SpellLearnEdge, error) {
	return f.learn, nil
}

func (f fakeItemRecipeTeachQuerier) ItemRecipeTeachMap(context.Context) (map[int64]oracle2.HeldRecipeTeach, error) {
	return f.recipe, nil
}

func syntheticRecipeTeach(itemID int64, spellIDs ...int64) oracle2.HeldRecipeTeach {
	return oracle2.HeldRecipeTeach{
		ItemID:              itemID,
		SpellIDs:            spellIDs,
		DeclaredCount:       len(spellIDs),
		Attribution:         oracle2.ForeverFraddonsAttribution,
		Source:              "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe.i",
		TargetBuild:         "1.60.1.71542",
		SliceBuild:          "2026-12-29",
		ClientCorroboration: "all spell_ids verified in client ItemEffect TriggerType=6 on 1.60.1.71619",
		Layer:               "annot:foreverfraddons",
	}
}

// TestItemTeachesForDetailRecipeBookMerge proves the additive item.recipe_teaches
// links merge into the Teaches block with explicit recipe-book provenance and
// that item 3090 (no recipe_teaches row) still resolves nil.
func TestItemTeachesForDetailRecipeBookMerge(t *testing.T) {
	q := fakeItemRecipeTeachQuerier{
		learn: map[int64][]oracle2.SpellLearnEdge{},
		recipe: map[int64]oracle2.HeldRecipeTeach{
			728:  syntheticRecipeTeach(728, 2543),
			4000: syntheticRecipeTeach(4000, 9001),
		},
		stmts: []oracle2.StatementRow{
			{Kind: "spell", EntityID: "2543", Property: "name", ValueJSON: `"Synthetic Recipe Alpha"`, Layer: "client", TargetBuild: "1.60.1.71619"},
			{Kind: "spell", EntityID: "2543", Property: "subtext", ValueJSON: `"Rank 1"`, Layer: "client", TargetBuild: "1.60.1.71619"},
		},
	}
	res := ItemTeachesForDetail(context.Background(), "728", q)
	if res == nil {
		t.Fatal("item 728 recipe_book Teaches block is nil")
	}
	if res.Total != 1 || len(res.Spells) != 1 {
		t.Fatalf("item 728 Total=%d rows=%d, want 1", res.Total, len(res.Spells))
	}
	if res.Rule != ItemRecipeTeachRule {
		t.Errorf("Rule = %q, want %q (never the learned_from_items gate rule)", res.Rule, ItemRecipeTeachRule)
	}
	if strings.Contains(res.Rule, ItemLearnedFromGateRule) {
		t.Errorf("recipe-book-only block must not carry the learned_from_items gate rule: %q", res.Rule)
	}
	if res.Layer != "annot:foreverfraddons" || res.Build != "1.60.1.71542" ||
		!strings.HasSuffix(res.Source, "/ recipe.i") {
		t.Errorf("provenance = layer %q build %q source %q", res.Layer, res.Build, res.Source)
	}
	for _, needle := range []string{
		"foreverfraddons/forever-db", "ItemEffect", "TriggerType=6", "1.60.1.71619", "item 3090",
	} {
		if !strings.Contains(res.Note, needle) {
			t.Errorf("Note missing %q: %s", needle, res.Note)
		}
	}
	row := res.Spells[0]
	if row.SpellID != 2543 || row.Name != "Synthetic Recipe Alpha" || row.Href != "/spells/2543" || row.RankText != "Rank 1" {
		t.Errorf("row = %+v", row)
	}
	var buf bytes.Buffer
	if err := ItemTeachesSection(*res).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	for _, needle := range []string{`data-section="item-teaches"`, `data-teaches-spell="2543"`, `href="/spells/2543"`, "[Synthetic Recipe Alpha]", "annot:foreverfraddons", "1.60.1.71542"} {
		if !strings.Contains(html, needle) {
			t.Errorf("Teaches HTML missing %q: %s", needle, html)
		}
	}
	if strings.Contains(html, ItemLearnedFromGateRule) {
		t.Errorf("recipe-book Teaches HTML mislabeled with gate rule: %s", html)
	}

	// Item 3090 has no recipe_teaches statement -> nil block (zero-source links
	// never render; the learned_from_items gate is untouched).
	if got := ItemTeachesForDetail(context.Background(), "3090", q); got != nil {
		t.Errorf("item 3090 must resolve nil, got %+v", got)
	}
}

// TestBuildItemTeachesMergedUnionDedupe proves the union rule: kept learn edges
// and recipe-book edges dedupe by spell_id and sort deterministically, with a
// combined provenance rule when both sources contribute.
func TestBuildItemTeachesMergedUnionDedupe(t *testing.T) {
	learn := []oracle2.SpellLearnEdge{{
		SpellID: 116, ItemID: 4000, RequiredLevel: 4, ItemEffectID: 9001,
		Layer: "client", Source: oracle2.SpellLearnedFromItemsSource, TargetBuild: "1.60.1.71619",
	}}
	rec := syntheticRecipeTeach(4000, 116, 65)
	rec.SpellIDs = []int64{65, 116}
	stmts := []oracle2.StatementRow{
		{Kind: "spell", EntityID: "65", Property: "name", ValueJSON: `"Synthetic Spell A"`, Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "spell", EntityID: "116", Property: "name", ValueJSON: `"Synthetic Spell B"`, Layer: "client", TargetBuild: "1.60.1.71619"},
	}
	res := BuildItemTeachesMerged(learn, &rec, stmts)
	if res == nil {
		t.Fatal("merged block is nil")
	}
	if res.Total != 2 || len(res.Spells) != 2 {
		t.Fatalf("merged Total=%d rows=%d, want 2 (deduped spell 116)", res.Total, len(res.Spells))
	}
	if res.Spells[0].SpellID != 65 || res.Spells[1].SpellID != 116 {
		t.Errorf("order = %d,%d, want 65,116 sorted", res.Spells[0].SpellID, res.Spells[1].SpellID)
	}
	wantRule := ItemRecipeTeachRule + "+" + ItemLearnedFromGateRule
	if res.Rule != wantRule {
		t.Errorf("mixed Rule = %q, want %q", res.Rule, wantRule)
	}
	if res.Layer != "client" || res.Build != "1.60.1.71619" {
		t.Errorf("mixed layer/build = %q/%q, want learn-edge provenance", res.Layer, res.Build)
	}
	// Recipe-only call through the same helper keeps the recipe rule.
	recOnly := syntheticRecipeTeach(728, 2543)
	resOnly := BuildItemTeachesMerged(nil, &recOnly, nil)
	if resOnly == nil || resOnly.Rule != ItemRecipeTeachRule || resOnly.Spells[0].Href != "/spells/2543" {
		t.Errorf("recipe-only block = %+v", resOnly)
	}
	// No learned_from_items edges, no recipe payload -> nil.
	if got := BuildItemTeachesMerged(nil, nil, nil); got != nil {
		t.Errorf("empty merged block must be nil, got %+v", got)
	}
}

// TestItemTeachesForDetailStubWithoutRecipeInterface proves a hermetic stub
// that only implements ItemLearnEdgeQuerier (no ItemRecipeTeachesQuerier) keeps
// its exact pre-existing behavior (recipe edges = 0).
func TestItemTeachesForDetailStubWithoutRecipeInterface(t *testing.T) {
	q := fakeItemLearnQuerier{
		edges: map[int64][]oracle2.SpellLearnEdge{},
	}
	if res := ItemTeachesForDetail(context.Background(), "728", q); res != nil {
		t.Errorf("stub without recipe interface must resolve nil (0 recipe edges), got %+v", res)
	}
}
