package dungeons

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
	meta  oracle2.BuildMeta
	rows  []oracle2.DungeonBrowseRow
	total int64
	types []string
	rec   *oracle2.DungeonRecord
}

func (s *stubQuerier) BuildMeta(context.Context) (oracle2.BuildMeta, error) { return s.meta, nil }

func (s *stubQuerier) Browse(_ context.Context, f oracle2.DungeonBrowseFilter) (oracle2.DungeonBrowseResult, error) {
	return oracle2.DungeonBrowseResult{Rows: s.rows, Total: s.total, Page: f.Page, PageSize: f.PageSize, TypeOptions: s.types}, nil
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
		rows:  []oracle2.DungeonBrowseRow{{ID: "728", Name: "Uldaman", InstanceType: "5", EncounterCount: int64Ptr(2), ZoneName: "Uldaman"}},
		total: 1,
		types: []string{"5"},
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
	semtest.AssertRawContainsAll(t, body, "Uldaman", "2 encounter(s)")
}

func TestDetailPageEncountersAnd404(t *testing.T) {
	q := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: newTestRec()}

	rec := newDetailReq(t, "/dungeons/728", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{"Uldaman", "Sentinel of the Deeps", "Shadow Guardian", "activity 1:", "/api/v1/dungeons/728", "Fields", "Max level suggestion"} {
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
