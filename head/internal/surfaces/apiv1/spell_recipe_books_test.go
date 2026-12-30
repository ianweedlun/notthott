package apiv1

import (
	"context"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type fakeSpellRecipeBookStore struct {
	livePGStore
	bySpell map[int64][]oracle2.RecipeBookLink
}

func (s fakeSpellRecipeBookStore) SectionSpellRecipeBooks(_ context.Context, spellID int64) ([]oracle2.RecipeBookLink, error) {
	return s.bySpell[spellID], nil
}

func TestAttachSectionSpellRecipeBooksRowsAndTotal(t *testing.T) {
	store := fakeSpellRecipeBookStore{bySpell: map[int64][]oracle2.RecipeBookLink{
		500: {
			{ItemID: 4002, Name: "Synthetic Book B", Href: "/items/4002"},
			{ItemID: 4001, Name: "Synthetic Book A", Href: "/items/4001"},
		},
	}}
	fields := map[string]any{
		"learned_from_items":       []map[string]any{},
		"learned_from_items_total": 0,
		"taught_by":                []map[string]any{},
		"taught_by_total":          0,
	}
	attachSectionSpellRecipeBooks(context.Background(), store, "500", fields)
	rows, ok := fields["recipe_book_items"].([]map[string]any)
	if !ok {
		t.Fatalf("recipe_book_items type = %T", fields["recipe_book_items"])
	}
	if len(rows) != 2 || fields["recipe_book_items_total"].(int) != 2 {
		t.Fatalf("rows=%d total=%v, want 2/2", len(rows), fields["recipe_book_items_total"])
	}
	if rows[0]["item_id"].(int64) != 4001 || rows[1]["item_id"].(int64) != 4002 {
		t.Fatalf("rows not sorted ascending: %#v", rows)
	}
	for _, want := range []string{"item_id", "id", "name", "href", "rule", "attribution"} {
		if _, ok := rows[0][want]; !ok {
			t.Errorf("row missing %q: %#v", want, rows[0])
		}
	}
	if rows[0]["name"] != "Synthetic Book A" || rows[0]["href"] != "/items/4001" {
		t.Errorf("row0 name/href = %v / %v", rows[0]["name"], rows[0]["href"])
	}
	if rows[0]["rule"] != oracle2.RecipeBookRule || rows[0]["attribution"] != oracle2.ForeverFraddonsAttribution {
		t.Errorf("row0 rule/attribution = %v / %v", rows[0]["rule"], rows[0]["attribution"])
	}
	// learned_from_items / taught_by fields untouched.
	if fields["learned_from_items_total"].(int) != 0 || fields["taught_by_total"].(int) != 0 {
		t.Errorf("existing learn/trainer totals changed: %#v", fields)
	}

	// A spell with zero recipe books emits [] and 0 (never omitted/fabricated).
	zero := map[string]any{}
	attachSectionSpellRecipeBooks(context.Background(), store, "600", zero)
	zrows, ok := zero["recipe_book_items"].([]map[string]any)
	if !ok || len(zrows) != 0 {
		t.Fatalf("zero recipe_book_items = %#v", zero["recipe_book_items"])
	}
	if zero["recipe_book_items_total"].(int) != 0 {
		t.Fatalf("zero recipe_book_items_total = %v", zero["recipe_book_items_total"])
	}
}

// attachSectionFields must wire spell recipe books without touching the
// existing taught_by / learned_from_items fields.
func TestAttachSectionFieldsWiresSpellRecipeBooks(t *testing.T) {
	store := fakeSpellRecipeBookStore{bySpell: map[int64][]oracle2.RecipeBookLink{
		500: {{ItemID: 4001, Name: "Synthetic Book A", Href: "/items/4001"}},
	}}
	fields := map[string]any{}
	attachSectionFields(context.Background(), store, "spell", "500", nil, nil, fields)
	for _, key := range []string{"taught_by", "taught_by_total", "learned_from_items", "learned_from_items_total", "recipe_book_items", "recipe_book_items_total"} {
		if _, ok := fields[key]; !ok {
			t.Errorf("attachSectionFields missing %q", key)
		}
	}
	if fields["recipe_book_items_total"].(int) != 1 {
		t.Errorf("recipe_book_items_total = %v, want 1", fields["recipe_book_items_total"])
	}
	if fields["learned_from_items_total"].(int) != 0 || fields["taught_by_total"].(int) != 0 {
		t.Errorf("existing totals changed: %#v", fields)
	}
}
