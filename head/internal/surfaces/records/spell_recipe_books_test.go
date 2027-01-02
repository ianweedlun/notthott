package records_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

// recipeExtraQuerier extends fakeExtraQuerier with the optional
// ItemRecipeTeachesQuerier so the spell page can resolve held recipe-book items
// offline from synthetic item.recipe_teaches statements.
type recipeExtraQuerier struct {
	*fakeExtraQuerier
	recipes map[int64]oracle2.HeldRecipeTeach
}

func (f *recipeExtraQuerier) ItemRecipeTeachMap(context.Context) (map[int64]oracle2.HeldRecipeTeach, error) {
	return f.recipes, nil
}

func newRecipeExtraRouter(q records.Querier) http.Handler {
	base := platform.NewRouter(nil, records.Routes())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base.ServeHTTP(w, r.WithContext(records.WithQuerier(r.Context(), q)))
	})
}

func getRecipeHTML(t *testing.T, h http.Handler, path string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200: %s", path, rec.Code, rec.Body.String()[:300])
	}
	return rec.Body.String()
}

func syntheticRecipeBookFixture(name string) *recipeExtraQuerier {
	base := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"spell:500": {fieldRow("spell", "500", "name", `"`+name+`"`)},
			"spell:600": {fieldRow("spell", "600", "name", `"Synthetic Spell Y"`)},
			"spell:116": {fieldRow("spell", "116", "name", `"Synthetic Spell Z"`)},
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "item", ID: "4001"}: "Synthetic Recipe Book A",
			{Kind: "item", ID: "4002"}: "Synthetic Recipe Book B",
		},
	}
	return &recipeExtraQuerier{
		fakeExtraQuerier: base,
		recipes: map[int64]oracle2.HeldRecipeTeach{
			4002: {ItemID: 4002, SpellIDs: []int64{500, 600}, TargetBuild: "1.60.1.71542", Layer: "annot:foreverfraddons"},
			4001: {ItemID: 4001, SpellIDs: []int64{500}, TargetBuild: "1.60.1.71542", Layer: "annot:foreverfraddons"},
		},
	}
}

func TestSpellPageRendersRecipeBooksSectionFromReverseIndex(t *testing.T) {
	q := syntheticRecipeBookFixture("Synthetic Spell X")
	body := getRecipeHTML(t, newRecipeExtraRouter(q), "/spells/500")
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	sec := doc.Find("section[data-section='spell-recipe-books']")
	if sec.Length() != 1 {
		t.Fatalf("spell-recipe-books section count = %d, want 1", sec.Length())
	}
	rows := sec.Find("li[data-recipe-book-row='1']")
	if rows.Length() != 2 {
		t.Fatalf("recipe book row count = %d, want 2", rows.Length())
	}
	a := sec.Find("a[href='/items/4001']")
	b := sec.Find("a[href='/items/4002']")
	if a.Length() != 1 || strings.TrimSpace(a.Text()) != "[Synthetic Recipe Book A]" {
		t.Errorf("book 4001 link = %d %q", a.Length(), a.Text())
	}
	if b.Length() != 1 || strings.TrimSpace(b.Text()) != "[Synthetic Recipe Book B]" {
		t.Errorf("book 4002 link = %d %q", b.Length(), b.Text())
	}
	// Clean single-winner UI: the section renders the real held recipe-book
	// count and links; provenance-only annotation strings are gone.
	if txt := sec.Text(); !strings.Contains(txt, "2 recipe books") {
		t.Errorf("recipe-books section missing clean count %q: %q", "2 recipe books", txt)
	}
	if n := doc.Find("details.prov-drawer").Length(); n != 0 {
		t.Errorf("details.prov-drawer count = %d, want 0", n)
	}
	if n := doc.Find("[data-page-prov-footer]").Length(); n != 0 {
		t.Errorf("data-page-prov-footer count = %d, want 0", n)
	}
	for _, banned := range []string{"availability gate", "wowhead", "/items/3090"} {
		if strings.Contains(strings.ToLower(body), banned) {
			t.Errorf("spell 500 page must not contain %q", banned)
		}
	}
	// Existing Taught by (trainer records) section stays intact.
	if tr := doc.Find("section[data-section='spell-trainers']"); tr.Length() != 1 {
		t.Errorf("spell-trainers section count = %d, want 1", tr.Length())
	}
}

func TestSpellPageOmitsRecipeBooksSectionWhenNone(t *testing.T) {
	q := syntheticRecipeBookFixture("Synthetic Spell X")
	body := getRecipeHTML(t, newRecipeExtraRouter(q), "/spells/116")
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	if sec := doc.Find("section[data-section='spell-recipe-books']"); sec.Length() != 0 {
		t.Fatalf("spell with 0 recipe books rendered a recipe-books section (%d)", sec.Length())
	}
	if strings.Contains(body, "Recipe books") || strings.Contains(body, "/items/4001") || strings.Contains(body, "/items/4002") {
		t.Fatalf("spell 116 page leaks recipe-book content")
	}
	// Existing trainer section still renders with its honest empty state.
	tr := doc.Find("section[data-section='spell-trainers']")
	if tr.Length() != 1 || !strings.Contains(tr.Text(), "Not taught by trainers") {
		t.Fatalf("spell-trainers section missing/empty-state wrong: %d", tr.Length())
	}
	if strings.Contains(tr.Text(), "trainer_service") {
		t.Fatalf("spell-trainers empty state still leaks trainer_service schema word: %q", tr.Text())
	}
}
