package apiv1

import (
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

// recipeTeachSectionStore layers the optional recipe-book teach extensions on
// the shared section parity fixture store.
type recipeTeachSectionStore struct {
	*sectionParityStore
	recipe map[int64]oracle2.HeldRecipeTeach
	learn  map[int64][]oracle2.SpellLearnEdge
}

func (s *recipeTeachSectionStore) SectionItemRecipeTeaches(context.Context) map[int64]oracle2.HeldRecipeTeach {
	return s.recipe
}

func (s *recipeTeachSectionStore) SectionItemLearnEdges(context.Context) map[int64][]oracle2.SpellLearnEdge {
	return s.learn
}

func buildRecipeTeachSectionStore() *recipeTeachSectionStore {
	base := buildSectionParityStore()
	base.rows["item/728"] = []oracle2.FieldRow{
		secField("item", "728", "name", `"Synthetic Recipe Book"`, "client"),
		secField("item", "728", "item_level", `1`, "client"),
	}
	base.rows["item/3090"] = []oracle2.FieldRow{
		secField("item", "3090", "name", `"Synthetic Tome"`, "client"),
		secField("item", "3090", "item_level", `1`, "client"),
	}
	base.sec = append(base.sec,
		secStmt("spell", "2543", "name", `"Synthetic Recipe Alpha"`, "client"),
		secStmt("spell", "2543", "subtext", `"Rank 1"`, "client"),
	)
	return &recipeTeachSectionStore{
		sectionParityStore: base,
		recipe: map[int64]oracle2.HeldRecipeTeach{
			728: {
				ItemID:              728,
				SpellIDs:            []int64{2543},
				DeclaredCount:       1,
				Attribution:         oracle2.ForeverFraddonsAttribution,
				Source:              "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe.i",
				TargetBuild:         "1.60.1.71542",
				SliceBuild:          "2026-12-29",
				ClientCorroboration: "all spell_ids verified in client ItemEffect TriggerType=6 on 1.60.1.71619",
				Layer:               "annot:foreverfraddons",
			},
		},
		learn: map[int64][]oracle2.SpellLearnEdge{},
	}
}

func TestSectionParityItemTeachesRecipeBookAPI(t *testing.T) {
	s := buildRecipeTeachSectionStore()
	code, body, raw := doSectionParityReq(t, s, "GET", "/api/v1/items/728")
	requireStatus(t, code, 200, "/api/v1/items/728")
	validateSchema(t, body, "ItemRecord")
	fields := body["fields"].(map[string]any)
	rows, ok := fields["teaches_spells"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("teaches_spells = %v, want 1 row", fields["teaches_spells"])
	}
	if total, _ := fields["teaches_spells_total"].(float64); int(total) != 1 {
		t.Fatalf("teaches_spells_total = %v, want 1", fields["teaches_spells_total"])
	}
	row := rows[0].(map[string]any)
	if row["spell_id"].(float64) != 2543 || row["name"] != "Synthetic Recipe Alpha" || row["href"] != "/spells/2543" || row["rank_text"] != "Rank 1" {
		t.Fatalf("teaches_spells[0] = %v", row)
	}
	meta := fields["teaches_spells_meta"].(map[string]any)
	if meta["rule"] != records.ItemRecipeTeachRule || meta["layer"] != "annot:foreverfraddons" || meta["build"] != "1.60.1.71542" {
		t.Fatalf("teaches_spells_meta = %v", meta)
	}
	note, _ := meta["note"].(string)
	for _, needle := range []string{"foreverfraddons/forever-db", "ItemEffect", "TriggerType=6", "1.60.1.71619", "item 3090"} {
		if !strings.Contains(note, needle) {
			t.Errorf("meta note missing %q: %s", needle, note)
		}
	}
	if strings.Contains(string(raw), "wowhead") {
		t.Errorf("item 728 API must not mention wowhead: %s", raw)
	}

	// Item 3090 has no recipe_teaches row -> no Teaches fields at all.
	code, body3090, raw3090 := doSectionParityReq(t, s, "GET", "/api/v1/items/3090")
	requireStatus(t, code, 200, "/api/v1/items/3090")
	validateSchema(t, body3090, "ItemRecord")
	f3090 := body3090["fields"].(map[string]any)
	for _, k := range []string{"teaches_spells", "teaches_spells_total", "teaches_spells_meta"} {
		if _, present := f3090[k]; present {
			t.Errorf("item 3090 must not carry %s: %v", k, f3090[k])
		}
	}
	if strings.Contains(string(raw3090), "2543") {
		t.Errorf("item 3090 API must not claim spell 2543: %s", raw3090)
	}
}

// TestSectionAttachItemTeachesRecipeOnlyDirect exercises the optional recipe
// interface path directly (no PG) with spell statements resolved.
func TestSectionAttachItemTeachesRecipeOnlyDirect(t *testing.T) {
	s := buildRecipeTeachSectionStore()
	fields := map[string]any{}
	attachSectionItemTeaches(context.Background(), s, s, "728", fields)
	rows, ok := fields["teaches_spells"].([]records.ItemTeachesSpell)
	if !ok || len(rows) != 1 || rows[0].SpellID != 2543 || rows[0].Href != "/spells/2543" {
		t.Fatalf("teaches_spells = %#v", fields["teaches_spells"])
	}
	meta := fields["teaches_spells_meta"].(map[string]any)
	if meta["rule"] != records.ItemRecipeTeachRule {
		t.Errorf("rule = %v, want %q", meta["rule"], records.ItemRecipeTeachRule)
	}
	plain := map[string]any{}
	attachSectionItemTeaches(context.Background(), s, s, "3090", plain)
	if len(plain) != 0 {
		t.Errorf("item 3090 must add no fields, got %#v", plain)
	}
}
