package itemsets

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type stubQuerier struct {
	meta   oracle2.BuildMeta
	rows   []oracle2.ItemSetBrowseRow
	total  int64
	skills []int64
	rec    *oracle2.ItemSetRecord
}

func (s *stubQuerier) BuildMeta(context.Context) (oracle2.BuildMeta, error) { return s.meta, nil }

func (s *stubQuerier) Browse(_ context.Context, f oracle2.ItemSetBrowseFilter) (oracle2.ItemSetBrowseResult, error) {
	out := oracle2.ItemSetBrowseResult{Rows: s.rows, Total: s.total, Page: f.Page, PageSize: f.PageSize, SkillOptions: s.skills}
	return out, nil
}

func (s *stubQuerier) Detail(_ context.Context, id string) (*oracle2.ItemSetRecord, error) {
	if s.rec == nil || id != s.rec.ID {
		return nil, nil
	}
	return s.rec, nil
}

func (s *stubQuerier) Statements(_ context.Context, id string) ([]oracle2.StatementRow, error) {
	if s.rec == nil || id != s.rec.ID {
		return nil, nil
	}
	return []oracle2.StatementRow{
		{GUID: "item_set:1001:name:1", Kind: "item_set", EntityID: id, Property: "name", ValueJSON: `"Duskweave"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619"},
		{GUID: "item_set:1001:name:c1", Kind: "item_set", EntityID: id, Property: "name", ValueJSON: `"Duskweave (alt)"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", ConflictValue: `"world:items"`},
		{GUID: "item_set:1001:icon_id:1", Kind: "item_set", EntityID: id, Property: "icon_id", ValueJSON: "132724", Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619"},
	}, nil
}

func newTestRec() *oracle2.ItemSetRecord {
	skill := int64(1155)
	icon := int64(132724)
	name := "Duskweave"
	return &oracle2.ItemSetRecord{
		ID:            "1001",
		Name:          name,
		RequiredSkill: &skill,
		IconID:        &icon,
		Members: []oracle2.ItemSetMember{
			{ID: 10057, Name: strPtr("Duskwoven Tunic")},
			{ID: 10058, Name: strPtr("Duskwoven Boots")},
		},
		Bonuses: []oracle2.ItemSetBonus{
			{Threshold: 2, Spells: []oracle2.ItemSetBonusSpell{{ID: 500, Name: strPtr("Duskweave Bolt")}}},
		},
		Fields: []oracle2.FieldRow{
			{Kind: "item_set", EntityID: "1001", Property: "name", ValueJSON: `"Duskweave"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 2},
			{Kind: "item_set", EntityID: "1001", Property: "icon_id", ValueJSON: "132724", Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "item_set", EntityID: "1001", Property: "required_skill", ValueJSON: "1155", Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		},
	}
}

func strPtr(s string) *string { return &s }

func TestBrowsePageHouseConventions(t *testing.T) {
	q := &stubQuerier{
		meta:   oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:   []oracle2.ItemSetBrowseRow{{ID: "1001", Name: "Duskweave", MemberCount: 2, IconID: int64Ptr(132724)}},
		total:  1,
		skills: []int64{1155},
	}
	req := httptest.NewRequest(http.MethodGet, "/item-sets", nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("browse status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if doc.Find("nav a[href='/']").Length() == 0 {
		t.Error("browse page shell has no home nav link")
	}
	if body := rec.Body.String(); !strings.Contains(body, `class="bfilters`) {
		t.Error("browse page does not carry the house bfilters form")
	}
	if body := rec.Body.String(); !strings.Contains(body, "[Duskweave]") {
		t.Error("browse page does not render the bracket [Name] record link")
	}
	if body := rec.Body.String(); !strings.Contains(body, "/item-sets/1001") {
		t.Error("browse page does not link the record detail URL")
	}
	semtest.AssertRawContainsAll(t, rec.Body.String(), "Duskweave", "2 member(s)")
	if doc.Find("img[src='/icons/132724.png']").Length() == 0 {
		t.Error("browse row does not render the item-set icon image")
	}
}

func TestDetailPageAnd404(t *testing.T) {
	q := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: newTestRec()}

	rec := newDetailReq(t, "/item-sets/1001", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"Duskweave", "[Duskwoven Tunic]", "/items/10057", "[Duskweave Bolt]", "/spells/500", "/api/v1/item-sets/1001", "Fields"} {
		if !strings.Contains(body, want) {
			t.Errorf("detail page missing %q", want)
		}
	}
	doc := semtest.ParseHTML(t, body)
	if sel := doc.Find(`a[href="/items/10057"]`); sel.Length() != 1 {
		t.Errorf("member link renders %d times, want exactly 1 (linked name must not render twice)", sel.Length())
	}
	if doc.Find("details.prov-drawer").Length() == 0 {
		t.Error("item-set detail page renders no per-field provenance drawer")
	}
	if doc.Find("img[src='/icons/132724.png']").Length() == 0 {
		t.Error("item-set detail hero does not render the item-set icon image")
	}
	if !strings.Contains(body, "conflict (2)") {
		t.Error("item-set detail drawer does not surface the conflict statement")
	}

	rec2 := newDetailReq(t, "/item-sets/999999", q)
	if rec2.Code != http.StatusNotFound {
		t.Errorf("missing detail status = %d, want 404", rec2.Code)
	}
	if body := rec2.Body.String(); !strings.Contains(body, "does not fabricate") {
		t.Error("404 page should carry the honest not-available wording")
	}
}

func int64Ptr(v int64) *int64 { return &v }

// newDetailReq routes the request through chi so {id} URL params are populated.
func newDetailReq(t *testing.T, target string, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	router := chi.NewRouter()
	router.Get("/item-sets/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}
