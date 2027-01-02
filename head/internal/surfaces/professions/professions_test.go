package professions

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

type fakeQuerier struct {
	summaries []ProfessionSummary
	rows      map[int][]RecipeRow
	meta      EntityMeta
	metaFn    func(itemIDs []int64) EntityMeta
}

func (f *fakeQuerier) BrowseSummary(ctx context.Context) ([]ProfessionSummary, error) {
	return append([]ProfessionSummary(nil), f.summaries...), nil
}

func (f *fakeQuerier) Recipes(ctx context.Context, skillLine int) ([]RecipeRow, error) {
	return append([]RecipeRow(nil), f.rows[skillLine]...), nil
}

func (f *fakeQuerier) LookupMeta(ctx context.Context, itemIDs []int64, spellIDs []int64) (EntityMeta, error) {
	if f.metaFn != nil {
		return f.metaFn(itemIDs), nil
	}
	return f.meta, nil
}

func serveTest(t *testing.T, q professionQuerier, path string) (int, string, *goquery.Document) {
	t.Helper()
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
		})
	}
	h := platform.NewRouterWithPinger(nil, mw, Routes())
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatalf("parse HTML for %s: %v", path, err)
	}
	return rec.Code, rec.Body.String(), doc
}

func assertCleanHTML(t *testing.T, body string) {
	t.Helper()
	lower := strings.ToLower(body)
	for _, bad := range []string{"prov-drawer", "provenance", "world:", "wowhead"} {
		if strings.Contains(lower, bad) {
			t.Errorf("rendered page contains forbidden string %q", bad)
		}
	}
}

func TestProfessionsBrowsePageFromQuerier(t *testing.T) {
	q := &fakeQuerier{
		summaries: []ProfessionSummary{
			{SkillLine: 11, Name: "Small Craft", ItemCount: 5, SampleItemID: 1001},
			{SkillLine: 22, Name: "Big Craft", ItemCount: 40, SampleItemID: 1002},
			{SkillLine: 33, Name: "Mid Craft", ItemCount: 15, SampleItemID: 1003},
		},
		meta: EntityMeta{
			Icons: map[int64]int64{1001: 11111, 1002: 0, 1003: 33333},
		},
	}
	code, body, doc := serveTest(t, q, "/professions")
	if code != http.StatusOK {
		t.Fatalf("GET /professions status = %d, want 200", code)
	}
	if !strings.Contains(body, "<h1>Professions</h1>") {
		t.Errorf("expected exact <h1>Professions</h1> in body")
	}
	if got := strings.TrimSpace(doc.Find("h1").Text()); got != "Professions" {
		t.Errorf("h1 = %q, want Professions", got)
	}
	if !strings.Contains(doc.Text(), "3 professions") {
		t.Errorf("missing 3 professions caption")
	}
	cards := doc.Find(".prof-card")
	if cards.Length() != 3 {
		t.Fatalf("prof-card count = %d, want 3", cards.Length())
	}
	wantOrder := []struct {
		id   string
		href string
	}{
		{"22", "/professions/22"},
		{"33", "/professions/33"},
		{"11", "/professions/11"},
	}
	for i, w := range wantOrder {
		c := cards.Eq(i)
		if got := c.AttrOr("data-profession-id", ""); got != w.id {
			t.Errorf("card %d id = %q, want %s (count DESC)", i, got, w.id)
		}
		if c.Find(`a[href="`+w.href+`"]`).Length() != 1 {
			t.Errorf("card %d missing link %s", i, w.href)
		}
	}
	// Card 22 (SampleItemID 1002, icon 0) must render no <img>.
	if cards.Eq(0).Find("img").Length() != 0 {
		t.Errorf("icon 0 profession rendered an <img>")
	}
	if cards.Eq(1).Find(`img[src="/icons/33333.png"]`).Length() != 1 {
		t.Errorf("icon >0 profession missing <img src=/icons/33333.png>")
	}
	if cards.Eq(2).Find(`img[src="/icons/11111.png"]`).Length() != 1 {
		t.Errorf("icon >0 profession missing <img src=/icons/11111.png>")
	}
	assertCleanHTML(t, body)
}

func tailoringLikeFake() *fakeQuerier {
	rows := make([]RecipeRow, 0, 60)
	itemNames := map[int64]string{}
	spellNames := map[int64]string{}
	icons := map[int64]int64{}
	for i := 0; i < 60; i++ {
		itemID := int64(10000 + i)
		name := fmt.Sprintf("Silk Vest %d", i)
		if i < 55 {
			name = fmt.Sprintf("Linen Vest %d", i)
		}
		if i == 0 {
			itemID = 12001
			name = "Custom Linen Robe"
		}
		skill := 175 + i
		rows = append(rows, RecipeRow{
			ItemID:         itemID,
			SkillLineName:  "Custom Test Craft",
			LearnableSkill: skill,
			YellowSkill:    skill + 15,
			GreySkill:      skill + 45,
			RecipeSpellID:  int64(80000 + i),
			Reagents: []Reagent{
				{ItemID: 4339, Count: 3},
				{ItemID: 8343, Count: 1},
			},
		})
		itemNames[itemID] = name
		spellNames[int64(80000+i)] = fmt.Sprintf("Custom Craft Spell %d", i)
		icons[itemID] = int64(130000 + i)
	}
	itemNames[4339] = "Bolt of Mageweave"
	itemNames[8343] = "Heavy Silken Thread"
	return &fakeQuerier{
		rows: map[int][]RecipeRow{999: rows},
		meta: EntityMeta{ItemNames: itemNames, Icons: icons, SpellNames: spellNames},
	}
}

func TestProfessionsDetailPageFromPGFieldsAndPagination(t *testing.T) {
	q := tailoringLikeFake()
	code, body, doc := serveTest(t, q, "/professions/999")
	if code != http.StatusOK {
		t.Fatalf("GET /professions/999 status = %d, want 200", code)
	}
	if got := strings.TrimSpace(doc.Find("h1").Text()); got != "Custom Test Craft" {
		t.Fatalf("h1 = %q, want Custom Test Craft (from PG row, not hardcoded)", got)
	}
	if !strings.Contains(doc.Text(), "60 items") {
		t.Errorf("missing 60 items caption")
	}
	rowsSel := doc.Find("tr.profession-recipe-row")
	if rowsSel.Length() != 50 {
		t.Fatalf("page 1 rows = %d, want 50", rowsSel.Length())
	}
	// First row is lowest skill (i=0): item 12001.
	r0 := rowsSel.Eq(0)
	if got := r0.AttrOr("data-item-id", ""); got != "12001" {
		t.Errorf("first row item id = %s, want 12001 (lowest skill sort)", got)
	}
	if r0.Find(`img[src="/icons/130000.png"]`).Length() != 1 {
		t.Errorf("row missing item icon")
	}
	if r0.Find(`td a[href="/items/12001"]`).Length() != 1 || !strings.Contains(r0.Text(), "[Custom Linen Robe]") {
		t.Errorf("row missing item [Name] link")
	}
	if r0.Find(`a[href="/spells/80000"]`).Length() != 1 || !strings.Contains(r0.Text(), "[Custom Craft Spell 0]") {
		t.Errorf("row missing spell [Name] link: %s", r0.Text())
	}
	if !strings.Contains(r0.Text(), "[Bolt of Mageweave]") || !strings.Contains(r0.Text(), "× 3") {
		t.Errorf("row missing reagent [Name] × count: %s", r0.Text())
	}
	tds := r0.Find("td")
	if strings.TrimSpace(tds.Eq(1).Text()) != "175" || strings.TrimSpace(tds.Eq(2).Text()) != "190" || strings.TrimSpace(tds.Eq(3).Text()) != "220" {
		t.Errorf("skill thresholds = %q / %q / %q, want 175 / 190 / 220",
			tds.Eq(1).Text(), tds.Eq(2).Text(), tds.Eq(3).Text())
	}
	if !strings.Contains(doc.Text(), "Showing 1–50") {
		t.Errorf("missing Showing 1–50 text")
	}
	assertCleanHTML(t, body)

	code2, body2, doc2 := serveTest(t, q, "/professions/999?page=2")
	if code2 != http.StatusOK {
		t.Fatalf("page 2 status = %d, want 200", code2)
	}
	if got := doc2.Find("tr.profession-recipe-row").Length(); got != 10 {
		t.Errorf("page 2 rows = %d, want 10", got)
	}
	if !strings.Contains(doc2.Text(), "Showing 51–60") {
		t.Errorf("page 2 missing Showing 51–60 text (body len %d)", len(body2))
	}
	assertCleanHTML(t, body2)
}

func TestProfessionsDetailNotFoundAndFilter(t *testing.T) {
	q := tailoringLikeFake()
	for _, path := range []string{"/professions/abc", "/professions/999999", "/professions/0"} {
		code, body, doc := serveTest(t, q, path)
		if code != http.StatusNotFound {
			t.Errorf("GET %s status = %d, want 404", path, code)
		}
		if strings.TrimSpace(doc.Find("h1").Text()) == "" {
			t.Errorf("GET %s 404 page missing non-empty h1", path)
		}
		assertCleanHTML(t, body)
	}

	code, body, doc := serveTest(t, q, "/professions/999?q=linen")
	if code != http.StatusOK {
		t.Fatalf("filtered status = %d, want 200", code)
	}
	if got := doc.Find("tr.profession-recipe-row").Length(); got != 50 {
		t.Errorf("filtered page 1 rows = %d, want 50 (of 55 linen matches)", got)
	}
	nextHref := doc.Find(`nav a[rel="next"]`).AttrOr("href", "")
	if !strings.Contains(nextHref, "q=linen") {
		t.Errorf("pagination Next href %q does not preserve q=linen", nextHref)
	}
	code2, _, doc2 := serveTest(t, q, nextHref)
	if code2 != http.StatusOK {
		t.Fatalf("filtered page 2 status = %d, want 200", code2)
	}
	if got := doc2.Find("tr.profession-recipe-row").Length(); got != 5 {
		t.Errorf("filtered page 2 rows = %d, want 5", got)
	}
	assertCleanHTML(t, body)
}

func TestProfessionsSQLContract(t *testing.T) {
	for name, sqlText := range map[string]string{
		"browse": browseSummarySQL,
		"detail": recipesBySkillSQL,
		"lookup": lookupMetaSQL,
	} {
		if !strings.Contains(sqlText, "public.field_provenance_mat") {
			t.Errorf("%s SQL does not query public.field_provenance_mat", name)
		}
		lower := strings.ToLower(sqlText)
		for _, bad := range []string{"sqlite", "insert ", "update ", "delete ", "create temp", "drop "} {
			if strings.Contains(lower, bad) {
				t.Errorf("%s SQL contains forbidden token %q", name, bad)
			}
		}
	}
	for name, sqlText := range map[string]string{"browse": browseSummarySQL, "detail": recipesBySkillSQL} {
		if !strings.Contains(sqlText, `'^[0-9]+$'`) {
			t.Errorf("%s SQL missing numeric regex guard before ::int cast", name)
		}
		if !strings.Contains(sqlText, "v.kind = 'item_source'") || !strings.Contains(sqlText, "v.property = 'crafted_by'") {
			t.Errorf("%s SQL missing kind/property filter", name)
		}
	}
	if !strings.Contains(recipesBySkillSQL, "(e.r->>'skill_line')::int = $1") {
		t.Errorf("detail SQL must filter skill_line = $1 server-side")
	}
	if !strings.Contains(lookupMetaSQL, "entity_id = ANY($1::text[])") {
		t.Errorf("lookup SQL must use batched entity_id = ANY($1::text[])")
	}
	if strconv.Itoa(defaultPageSize) != "50" {
		t.Errorf("defaultPageSize = %d, want 50", defaultPageSize)
	}
}

func TestProfessionsRoutesShape(t *testing.T) {
	rts := Routes()
	got := map[string]bool{}
	for _, r := range rts {
		got[r.Method+" "+r.Pattern] = true
	}
	if !got["GET /professions"] || !got["GET /professions/{id}"] {
		t.Errorf("Routes() = %+v, missing /professions or /professions/{id}", rts)
	}
}
