package oracle2

import (
	"context"
	"testing"
)

func syntheticRecipeTeachesStmts() []StatementRow {
	recipe := func(itemID, spellIDsJSON string) StatementRow {
		return StatementRow{
			Kind: "item", EntityID: itemID, Property: "recipe_teaches",
			ValueJSON: `{"spell_ids":` + spellIDsJSON + `,"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"synthetic","target_build":"1.60.1.71542","slice_build":"2026-12-29","client_corroboration":"synthetic"}`,
			Layer:     "annot:foreverfraddons",
		}
	}
	return []StatementRow{
		recipe("4002", "[500, 600, 500]"),
		recipe("4001", "[500]"),
		{Kind: "item", EntityID: "4001", Property: "name", ValueJSON: `"Synthetic Recipe Book A"`},
		{Kind: "item", EntityID: "4002", Property: "name", ValueJSON: `"Synthetic Recipe Book B"`},
	}
}

func TestRecipeBookReverseMapFromSyntheticStatements(t *testing.T) {
	stmts := syntheticRecipeTeachesStmts()
	byItem := ParseRecipeTeachesStatements(stmts)
	if len(byItem) != 2 {
		t.Fatalf("byItem len = %d, want 2", len(byItem))
	}
	names := ParseItemNameStatements(stmts)

	gotX := RecipeBookLinksForSpell(500, byItem, names)
	if len(gotX) != 2 {
		t.Fatalf("spell 500 links = %d, want 2: %#v", len(gotX), gotX)
	}
	if gotX[0].ItemID != 4001 || gotX[1].ItemID != 4002 {
		t.Fatalf("spell 500 links not sorted ascending by item id: %#v", gotX)
	}
	if gotX[0].Name != "Synthetic Recipe Book A" || gotX[0].Href != "/items/4001" {
		t.Fatalf("spell 500 link[0] = %#v", gotX[0])
	}
	if gotX[1].Name != "Synthetic Recipe Book B" || gotX[1].Href != "/items/4002" {
		t.Fatalf("spell 500 link[1] = %#v", gotX[1])
	}
	gotY := RecipeBookLinksForSpell(600, byItem, names)
	if len(gotY) != 1 || gotY[0].ItemID != 4002 {
		t.Fatalf("spell 600 links = %#v, want [4002]", gotY)
	}
	if none := RecipeBookLinksForSpell(999, byItem, names); len(none) != 0 {
		t.Fatalf("spell 999 links = %#v, want empty", none)
	}
}

func TestRecipeBookItemNamesFallbackAndAPIRow(t *testing.T) {
	stmts := syntheticRecipeTeachesStmts()
	byItem := ParseRecipeTeachesStatements(stmts)
	// Missing item name statement: falls back to "Item <id>", never guessed.
	names := ParseItemNameStatements(stmts[:2])
	links := RecipeBookLinksForSpell(500, byItem, names)
	if len(links) != 2 {
		t.Fatalf("links = %d, want 2", len(links))
	}
	if links[0].Name != "Item 4001" {
		t.Fatalf("missing-name fallback = %q, want Item 4001", links[0].Name)
	}
	row := links[1].APIRow()
	for _, key := range []string{"item_id", "id", "name", "href", "rule", "attribution"} {
		if _, ok := row[key]; !ok {
			t.Errorf("APIRow missing %q: %#v", key, row)
		}
	}
	if row["item_id"] != int64(4002) || row["id"] != int64(4002) {
		t.Errorf("APIRow ids = %v / %v, want 4002/4002", row["item_id"], row["id"])
	}
	if row["rule"] != RecipeBookRule {
		t.Errorf("APIRow rule = %v, want %q", row["rule"], RecipeBookRule)
	}
	if row["attribution"] != ForeverFraddonsAttribution {
		t.Errorf("APIRow attribution = %v", row["attribution"])
	}
}

func TestRecipeBooksForSpellNilPoolIsEmptyNotError(t *testing.T) {
	links, err := RecipeBooksForSpell(context.Background(), nil, 500)
	if err != nil {
		t.Fatalf("nil pool err = %v", err)
	}
	if links == nil || len(links) != 0 {
		t.Fatalf("nil pool links = %#v, want empty non-nil", links)
	}
	m, err := RecipeBooksBySpell(context.Background(), nil, []int64{500})
	if err != nil || len(m) != 0 {
		t.Fatalf("nil pool batch = %#v err=%v", m, err)
	}
}
