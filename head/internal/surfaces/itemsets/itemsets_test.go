package itemsets

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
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
	if (f.Page-1)*f.PageSize < 0 {
		return oracle2.ItemSetBrowseResult{}, errors.New("ERROR: OFFSET must not be negative (SQLSTATE 2201X)")
	}
	if f.Query == "zzzznomatch" {
		return oracle2.ItemSetBrowseResult{Total: 0, Page: f.Page, PageSize: f.PageSize, SkillOptions: s.skills}, nil
	}
	// Realistic stub: pages past the last page return zero rows while the true
	// total is still reported, as the live query does.
	if s.total > 0 && f.Page > itemSetLastPageNum(s.total, f.PageSize) {
		return oracle2.ItemSetBrowseResult{Total: s.total, Page: f.Page, PageSize: f.PageSize, SkillOptions: s.skills}, nil
	}
	if s.total == 0 {
		return oracle2.ItemSetBrowseResult{Total: 0, Page: f.Page, PageSize: f.PageSize, SkillOptions: s.skills}, nil
	}
	out := oracle2.ItemSetBrowseResult{Rows: s.rows, Total: s.total, Page: f.Page, PageSize: f.PageSize, SkillOptions: s.skills}
	return out, nil
}

func itemSetLastPageNum(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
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
	semtest.AssertRawContainsAll(t, rec.Body.String(), "Duskweave", "allowable_class")
	var headers []string
	doc.Find("table thead th").Each(func(_ int, s *goquery.Selection) {
		headers = append(headers, strings.TrimSpace(s.Text()))
	})
	if strings.Join(headers, "|") != "Item set|Pieces|Required skill" {
		t.Errorf("browse table headers = %v, want [Item set Pieces Required skill]", headers)
	}
	rows := doc.Find("table tbody tr")
	if rows.Length() != 1 {
		t.Fatalf("browse table rows = %d, want 1", rows.Length())
	}
	cells := rows.First().Find("td")
	if cells.Length() != 3 {
		t.Fatalf("browse row cells = %d, want 3", cells.Length())
	}
	if got := strings.TrimSpace(cells.Eq(1).Text()); got != "2" {
		t.Errorf("browse row Pieces cell = %q, want %q", got, "2")
	}
	if got := strings.TrimSpace(cells.Eq(2).Text()); got != "–" {
		t.Errorf("browse row Required skill cell = %q, want %q for nil skill", got, "–")
	}
	doc.Find("script, style").Remove()
	visible := doc.Text()
	for _, banned := range []string{"ITEM SET", "member(s)", "(s)", "skill 0"} {
		if strings.Contains(visible, banned) {
			t.Errorf("browse page still renders %q outside the columnar table contract", banned)
		}
	}
	if doc.Find("img[src='/icons/132724.png']").Length() == 0 {
		t.Error("browse row does not render the item-set icon image")
	}
}

func TestBrowseOutOfRangeReturnsHonest404(t *testing.T) {
	q := &stubQuerier{
		meta:   oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:   []oracle2.ItemSetBrowseRow{{ID: "1001", Name: "Duskweave", MemberCount: 2, IconID: int64Ptr(132724)}},
		total:  120, // page size 50 -> last page 3
		skills: []int64{1155},
	}
	do := func(target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = req.WithContext(WithQuerier(req.Context(), q))
		rec := httptest.NewRecorder()
		handleBrowse(rec, req)
		return rec
	}

	rec := do("/item-sets?page=99999")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /item-sets?page=99999 status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "requested page 99999 is beyond the last page 3") {
		t.Error("out-of-range page missing explicit page/last-page wording")
	}
	if strings.Contains(body, "the export holds none of this kind") || strings.Contains(body, "No item sets in this index") {
		t.Error("out-of-range page emitted the false zero-results empty state")
	}
	doc := semtest.ParseHTML(t, body)
	href, _ := doc.Find("a.link-primary").First().Attr("href")
	if href != "/item-sets?page=3" {
		t.Errorf("out-of-range link href = %q, want /item-sets?page=3", href)
	}
	lrec := do(href)
	if lrec.Code != http.StatusOK {
		t.Errorf("valid-page link %s status = %d, want 200", href, lrec.Code)
	}
	if !strings.Contains(lrec.Body.String(), "[Duskweave]") {
		t.Error("last page link did not render the index rows")
	}

	// page=1 valid-page non-regression.
	okRec := do("/item-sets")
	if okRec.Code != http.StatusOK {
		t.Errorf("GET /item-sets status = %d, want 200", okRec.Code)
	}
	if !strings.Contains(okRec.Body.String(), "[Duskweave]") {
		t.Error("GET /item-sets page=1 missing row")
	}

	// HX-request out-of-range: honest 404 fragment, not full shell.
	req := httptest.NewRequest(http.MethodGet, "/item-sets?page=99999", nil)
	req.Header.Set("HX-Request", "true")
	req = req.WithContext(WithQuerier(req.Context(), q))
	hxRec := httptest.NewRecorder()
	handleBrowse(hxRec, req)
	if hxRec.Code != http.StatusNotFound {
		t.Errorf("HX GET /item-sets?page=99999 status = %d, want 404", hxRec.Code)
	}
	hxBody := hxRec.Body.String()
	if !strings.Contains(hxBody, "requested page 99999 is beyond the last page 3") {
		t.Error("HX out-of-range page missing explicit page/last-page wording")
	}
	if strings.Contains(hxBody, "<!DOCTYPE html>") {
		t.Error("HX out-of-range page rendered the full page shell")
	}
	if strings.Contains(hxBody, "the export holds none of this kind") {
		t.Error("HX out-of-range page emitted the false empty state")
	}
	if !strings.Contains(hxBody, "page=3") {
		t.Error("HX out-of-range page missing link to the last page")
	}
}

func TestBrowseOutOfRangeTotalZeroLinksPageOne(t *testing.T) {
	q := &stubQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		total: 0,
	}
	do := func(target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = req.WithContext(WithQuerier(req.Context(), q))
		rec := httptest.NewRecorder()
		handleBrowse(rec, req)
		return rec
	}
	rec := do("/item-sets?page=99999")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /item-sets?page=99999 (total=0) status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "requested page 99999 is beyond the last page 1") {
		t.Error("total=0 out-of-range missing explicit page/last-page wording")
	}
	if strings.Contains(body, "the export holds none of this kind") {
		t.Error("total=0 out-of-range emitted the false empty state")
	}
	doc := semtest.ParseHTML(t, body)
	href, _ := doc.Find("a.link-primary").First().Attr("href")
	if href != "/item-sets?page=1" {
		t.Errorf("total=0 out-of-range link href = %q, want /item-sets?page=1", href)
	}
	okRec := do("/item-sets")
	if okRec.Code != http.StatusOK {
		t.Fatalf("GET /item-sets (total=0) status = %d, want 200", okRec.Code)
	}
	if !strings.Contains(okRec.Body.String(), "the export holds none of this kind") {
		t.Error("total=0 page=1 should render the true empty state")
	}
}

func TestBrowseBelowRangePageStillBadRequest(t *testing.T) {
	q := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, total: 1}
	for _, target := range []string{"/item-sets?page=0", "/item-sets?page=-1"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = req.WithContext(WithQuerier(req.Context(), q))
		rec := httptest.NewRecorder()
		handleBrowse(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400", target, rec.Code)
		}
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

func TestBrowseFilteredZeroOutOfRangeAndMaxInt64(t *testing.T) {
	q := &stubQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:  []oracle2.ItemSetBrowseRow{{ID: "1001", Name: "Duskweave"}},
		total: 120,
	}
	do := func(target string, hx bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if hx {
			req.Header.Set("HX-Request", "true")
		}
		req = req.WithContext(WithQuerier(req.Context(), q))
		rec := httptest.NewRecorder()
		handleBrowse(rec, req)
		return rec
	}

	for _, hx := range []bool{false, true} {
		rec := do("/item-sets?page=99999&q=zzzznomatch", hx)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("filtered OOR (hx=%v) status = %d, want 404", hx, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "requested page 99999 is beyond the last page 1") {
			t.Errorf("filtered OOR (hx=%v) missing page/last-page wording", hx)
		}
		if strings.Contains(body, "This index holds no records in the pinned export") ||
			strings.Contains(body, "the export holds none of this kind") {
			t.Errorf("filtered OOR (hx=%v) emitted false export-empty claim", hx)
		}
		if !strings.Contains(body, "No item sets match these filters") {
			t.Errorf("filtered OOR (hx=%v) missing filtered-empty copy", hx)
		}
		doc := semtest.ParseHTML(t, body)
		href, _ := doc.Find("a.link-primary").First().Attr("href")
		if href != "/item-sets?page=1&q=zzzznomatch" {
			t.Errorf("filtered OOR (hx=%v) link href = %q, want /item-sets?page=1&q=zzzznomatch", hx, href)
		}
		p1 := do(href, false)
		if p1.Code != http.StatusOK || !strings.Contains(p1.Body.String(), "No item sets match these filters") {
			t.Errorf("filtered OOR recovery link %s failed: status=%d", href, p1.Code)
		}
	}

	for _, p := range []string{"9223372036854775807", "184467440737095518"} {
		rec := do("/item-sets?page="+p, false)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET /item-sets?page=%s status = %d, want 404", p, rec.Code)
		}
		body := rec.Body.String()
		if strings.Contains(body, "OFFSET must not be negative") || strings.Contains(body, "SQLSTATE") || strings.Contains(body, "database error") {
			t.Errorf("GET /item-sets?page=%s leaked SQL/driver text", p)
		}
		if !strings.Contains(body, "requested page "+p+" is beyond the last page 3") {
			t.Errorf("GET /item-sets?page=%s missing requested-page wording", p)
		}
	}

	if bad := do("/item-sets?page=9223372036854775808", false); bad.Code != http.StatusBadRequest {
		t.Errorf("GET /item-sets?page=MaxInt64+1 status = %d, want 400", bad.Code)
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
