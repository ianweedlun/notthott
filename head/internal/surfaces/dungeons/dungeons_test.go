package dungeons

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type stubQuerier struct {
	meta  oracle2.BuildMeta
	rows  []oracle2.DungeonBrowseRow
	total int64
	types []string
	rec   *oracle2.DungeonRecord

	uimapZones map[int64]uimapZoneStub
	uimapCalls []int64

	resolvedZones map[string]ZoneRef
}

func (s *stubQuerier) ResolveDungeonBrowseZones(_ context.Context, ids []string) (map[string]ZoneRef, error) {
	var out map[string]ZoneRef
	for _, id := range ids {
		if z, ok := s.resolvedZones[id]; ok {
			if out == nil {
				out = map[string]ZoneRef{}
			}
			out[id] = z
		}
	}
	return out, nil
}

type uimapZoneStub struct {
	id   int64
	name string
}

func (s *stubQuerier) ZoneByUIMap(_ context.Context, uimapID int64) (int64, string, error) {
	s.uimapCalls = append(s.uimapCalls, uimapID)
	z := s.uimapZones[uimapID]
	return z.id, z.name, nil
}

func (s *stubQuerier) BuildMeta(context.Context) (oracle2.BuildMeta, error) { return s.meta, nil }

func (s *stubQuerier) Browse(_ context.Context, f oracle2.DungeonBrowseFilter) (oracle2.DungeonBrowseResult, error) {
	if (f.Page-1)*f.PageSize < 0 {
		return oracle2.DungeonBrowseResult{}, errors.New("ERROR: OFFSET must not be negative (SQLSTATE 2201X)")
	}
	if f.Query == "zzzznomatch" {
		return oracle2.DungeonBrowseResult{Total: 0, Page: f.Page, PageSize: f.PageSize, TypeOptions: s.types}, nil
	}
	// Realistic stub: pages past the last page return zero rows while the true
	// total is still reported, as the live query does.
	if s.total > 0 && f.Page > lastPageNum(s.total, f.PageSize) {
		return oracle2.DungeonBrowseResult{Total: s.total, Page: f.Page, PageSize: f.PageSize, TypeOptions: s.types}, nil
	}
	if s.total == 0 {
		return oracle2.DungeonBrowseResult{Total: 0, Page: f.Page, PageSize: f.PageSize, TypeOptions: s.types}, nil
	}
	return oracle2.DungeonBrowseResult{Rows: s.rows, Total: s.total, Page: f.Page, PageSize: f.PageSize, TypeOptions: s.types}, nil
}

func lastPageNum(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

func (s *stubQuerier) Detail(_ context.Context, id string) (*oracle2.DungeonRecord, error) {
	if s.rec == nil || s.rec.ID != parseInt(id) {
		return nil, nil
	}
	return s.rec, nil
}

func (s *stubQuerier) Statements(_ context.Context, id string) ([]oracle2.StatementRow, error) {
	if s.rec == nil || s.rec.ID != parseInt(id) {
		return nil, nil
	}
	return []oracle2.StatementRow{
		{GUID: "dungeon:728:name:1", Kind: "dungeon", EntityID: id, Property: "name", ValueJSON: `"Uldaman"`, Rank: "normal", Layer: "client", Source: "client:Map.MapName_lang", TargetBuild: "1.60.1.71619"},
		{GUID: "dungeon:728:max_level_suggestion:1", Kind: "dungeon", EntityID: id, Property: "max_level_suggestion", ValueJSON: "45", Rank: "normal", Layer: "client", Source: "client:GroupFinderActivity.MaxLevelSuggestion", TargetBuild: "1.60.1.71619"},
	}, nil
}

func parseInt(s string) int64 {
	var n int64
	for _, r := range s {
		if r < '0' || r > '9' {
			return -1
		}
		n = n*10 + int64(r-'0')
	}
	return n
}

func newTestRec() *oracle2.DungeonRecord {
	return &oracle2.DungeonRecord{
		ID:                 728,
		Name:               "Uldaman",
		InstanceType:       "5",
		ZoneName:           "Uldaman",
		MinLevel:           int64Ptr(35),
		MaxLevelSuggestion: int64Ptr(45),
		Encounters: []oracle2.DungeonEncounter{
			{ID: 1, Name: "Sentinel of the Deeps", BossNPC: &oracle2.DungeonBossNPC{ID: 2, Name: "Shadow Guardian"}},
			{ID: 2, Name: "", BossNPC: nil},
		},
		GroupFinderActivities: []oracle2.DungeonActivity{
			{ID: 1, DifficultyName: "Normal", MinLevel: int64Ptr(35), MaxLevelSuggestion: int64Ptr(45), MaxPlayers: int64Ptr(5)},
		},
		Fields: []oracle2.FieldRow{
			{Kind: "dungeon", EntityID: "728", Property: "name", ValueJSON: `"Uldaman"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 2},
			{Kind: "dungeon", EntityID: "728", Property: "instance_type", ValueJSON: `"5"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "dungeon", EntityID: "728", Property: "max_level_suggestion", ValueJSON: "45", Rank: "normal", Layer: "client", Source: "client:GroupFinderActivity.MaxLevelSuggestion", TargetBuild: "1.60.1.71619", StatementCount: 1},
		},
	}
}

func int64Ptr(v int64) *int64 { return &v }

func newDetailReq(t *testing.T, target string, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	router := chi.NewRouter()
	router.Get("/dungeons/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestBrowsePageHouseConventions(t *testing.T) {
	q := &stubQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:  []oracle2.DungeonBrowseRow{{ID: "728", Name: "Uldaman", InstanceType: "dungeon", EncounterCount: int64Ptr(2), ZoneName: "Uldaman"}},
		total: 1,
		types: []string{"dungeon"},
	}
	req := httptest.NewRequest(http.MethodGet, "/dungeons", nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("browse status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `class="bfilters`) {
		t.Error("browse page does not carry the house bfilters form")
	}
	if !strings.Contains(body, "[Uldaman]") {
		t.Error("browse page does not render the bracket [Name] record link")
	}
	if !strings.Contains(body, "/dungeons/728") {
		t.Error("browse page does not link the record detail URL")
	}
	doc := semtest.ParseHTML(t, body)
	visible := doc.Find("main").Clone()
	visible.Find("script, style, noscript").Remove()
	if strings.Contains(visible.Text(), "(s)") {
		t.Error("browse page still renders raw '(s)' pluralization")
	}
	headers := doc.Find("table.results thead th")
	if headers.Length() != 4 {
		t.Fatalf("browse table header count = %d, want 4", headers.Length())
	}
	for i, want := range []string{"Dungeon", "Type", "Encounters", "Zone"} {
		if got := strings.TrimSpace(headers.Eq(i).Text()); got != want {
			t.Errorf("header %d = %q, want %q", i, got, want)
		}
	}
	rows := doc.Find("table.results tbody tr")
	if rows.Length() != 1 {
		t.Fatalf("browse rows = %d, want 1", rows.Length())
	}
	cells := rows.Eq(0).Find("td")
	if cells.Length() != 4 {
		t.Fatalf("browse row cells = %d, want 4", cells.Length())
	}
	if got := strings.TrimSpace(cells.Eq(0).Text()); !strings.Contains(got, "[Uldaman]") || !strings.Contains(got, "#728") {
		t.Errorf("dungeon cell = %q, want [Uldaman] + #728", got)
	}
	if got := strings.TrimSpace(cells.Eq(1).Text()); got != "Dungeon" {
		t.Errorf("type cell = %q, want Dungeon", got)
	}
	if got := strings.TrimSpace(cells.Eq(2).Text()); got != "2" {
		t.Errorf("encounters cell = %q, want 2", got)
	}
	if got := strings.TrimSpace(cells.Eq(3).Text()); got != "–" {
		t.Errorf("zone cell = %q, want dash placeholder when zone name equals dungeon name", got)
	}
}

func TestBrowseOutOfRangeReturnsHonest404(t *testing.T) {
	q := &stubQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:  []oracle2.DungeonBrowseRow{{ID: "728", Name: "Uldaman", InstanceType: "5", EncounterCount: int64Ptr(2), ZoneName: "Uldaman"}},
		total: 120, // page size 50 -> last page 3
		types: []string{"5"},
	}
	do := func(target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = req.WithContext(WithQuerier(req.Context(), q))
		rec := httptest.NewRecorder()
		handleBrowse(rec, req)
		return rec
	}

	rec := do("/dungeons?page=99999")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /dungeons?page=99999 status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "requested page 99999 is beyond the last page 3") {
		t.Error("out-of-range page missing explicit page/last-page wording")
	}
	if strings.Contains(body, "the export holds none of this kind") || strings.Contains(body, "No dungeons in this index") {
		t.Error("out-of-range page emitted the false zero-results empty state")
	}
	doc := semtest.ParseHTML(t, body)
	link := doc.Find("a.link-primary").First()
	href, _ := link.Attr("href")
	if href != "/dungeons?page=3" {
		t.Errorf("out-of-range link href = %q, want /dungeons?page=3", href)
	}
	lrec := do(href)
	if lrec.Code != http.StatusOK {
		t.Errorf("valid-page link %s status = %d, want 200", href, lrec.Code)
	}
	if !strings.Contains(lrec.Body.String(), "[Uldaman]") {
		t.Error("last page link did not render the index rows")
	}

	// page=1 valid-page non-regression.
	okRec := do("/dungeons")
	if okRec.Code != http.StatusOK {
		t.Errorf("GET /dungeons status = %d, want 200", okRec.Code)
	}
	if !strings.Contains(okRec.Body.String(), "[Uldaman]") {
		t.Error("GET /dungeons page=1 missing row")
	}

	// HX-request out-of-range: honest 404 fragment, not full shell.
	req := httptest.NewRequest(http.MethodGet, "/dungeons?page=99999", nil)
	req.Header.Set("HX-Request", "true")
	req = req.WithContext(WithQuerier(req.Context(), q))
	hxRec := httptest.NewRecorder()
	handleBrowse(hxRec, req)
	if hxRec.Code != http.StatusNotFound {
		t.Errorf("HX GET /dungeons?page=99999 status = %d, want 404", hxRec.Code)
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
	if strings.Contains(hxBody, "page=3") == false {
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
	rec := do("/dungeons?page=99999")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /dungeons?page=99999 (total=0) status = %d, want 404", rec.Code)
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
	if href != "/dungeons?page=1" {
		t.Errorf("total=0 out-of-range link href = %q, want /dungeons?page=1", href)
	}
	okRec := do("/dungeons")
	if okRec.Code != http.StatusOK {
		t.Fatalf("GET /dungeons (total=0) status = %d, want 200", okRec.Code)
	}
	if !strings.Contains(okRec.Body.String(), "the export holds none of this kind") {
		t.Error("total=0 page=1 should render the true empty state")
	}
}

func TestBrowseBelowRangePageStillBadRequest(t *testing.T) {
	q := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, total: 1}
	for _, target := range []string{"/dungeons?page=0", "/dungeons?page=-1"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = req.WithContext(WithQuerier(req.Context(), q))
		rec := httptest.NewRecorder()
		handleBrowse(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400", target, rec.Code)
		}
	}
}

func TestDetailPageEncountersAnd404(t *testing.T) {
	q := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: newTestRec()}

	rec := newDetailReq(t, "/dungeons/728", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"Uldaman", "Sentinel of the Deeps", "Shadow Guardian", `data-activity-id="1"`, "Normal · levels 35–45 · 5 players", "/api/v1/dungeons/728", "Fields", "Max level suggestion"} {
		if !strings.Contains(body, want) {
			t.Errorf("detail page missing %q", want)
		}
	}
	if strings.Contains(body, "Suggested max level") {
		t.Error("detail page renders the stale label 'Suggested max level' instead of the API key-aligned 'Max level suggestion'")
	}
	doc := semtest.ParseHTML(t, body)
	if doc.Find(`a[href="/dungeons/728"]`).Length() != 0 {
		t.Error("detail page must not link its own name twice")
	}
	if doc.Find("details.prov-drawer").Length() == 0 {
		t.Error("dungeon detail page renders no per-field provenance drawer")
	}
	if doc.Find(`tr[data-field='max_level_suggestion']`).Length() != 1 {
		t.Error("dungeon detail rows do not expose the API field key in data-field")
	}

	empty := &oracle2.DungeonRecord{ID: 999, Name: "No Data Dungeon", Fields: nil}
	q2 := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: empty}
	rec2 := newDetailReq(t, "/dungeons/999", q2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("empty detail status = %d, want 200", rec2.Code)
	}
	if body := rec2.Body.String(); !strings.Contains(body, "No encounters are recorded") {
		t.Error("detail page must carry the honest empty encounters state")
	}

	rec3 := newDetailReq(t, "/dungeons/999999", q)
	if rec3.Code != http.StatusNotFound {
		t.Errorf("missing detail status = %d, want 404", rec3.Code)
	}
	if body := rec3.Body.String(); !strings.Contains(body, "does not fabricate") {
		t.Error("404 page should carry the honest not-available wording")
	}
}

func TestBrowseFilteredZeroOutOfRangeAndMaxInt64(t *testing.T) {
	q := &stubQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:  []oracle2.DungeonBrowseRow{{ID: "728", Name: "Uldaman"}},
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
		rec := do("/dungeons?page=99999&q=zzzznomatch", hx)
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
		if !strings.Contains(body, "No dungeons match these filters") {
			t.Errorf("filtered OOR (hx=%v) missing filtered-empty copy", hx)
		}
		doc := semtest.ParseHTML(t, body)
		href, _ := doc.Find("a.link-primary").First().Attr("href")
		if href != "/dungeons?page=1&q=zzzznomatch" {
			t.Errorf("filtered OOR (hx=%v) link href = %q, want /dungeons?page=1&q=zzzznomatch", hx, href)
		}
		p1 := do(href, false)
		if p1.Code != http.StatusOK || !strings.Contains(p1.Body.String(), "No dungeons match these filters") {
			t.Errorf("filtered OOR recovery link %s failed: status=%d", href, p1.Code)
		}
	}

	for _, p := range []string{"9223372036854775807", "184467440737095518"} {
		rec := do("/dungeons?page="+p, false)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET /dungeons?page=%s status = %d, want 404", p, rec.Code)
		}
		body := rec.Body.String()
		if strings.Contains(body, "OFFSET must not be negative") || strings.Contains(body, "SQLSTATE") || strings.Contains(body, "database error") {
			t.Errorf("GET /dungeons?page=%s leaked SQL/driver text", p)
		}
		if !strings.Contains(body, "requested page "+p+" is beyond the last page 3") {
			t.Errorf("GET /dungeons?page=%s missing requested-page wording", p)
		}
	}

	if bad := do("/dungeons?page=9223372036854775808", false); bad.Code != http.StatusBadRequest {
		t.Errorf("GET /dungeons?page=MaxInt64+1 status = %d, want 400", bad.Code)
	}
}
