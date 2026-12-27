package layerindex

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type fakeRareQuerier struct {
	rows        []RareListRow
	details     map[int64]*RareDetailData
	zones       []RareZoneOption
	gotQ        string
	gotZone     string
	gotPage     int
	gotPageSize int
	err         error
}

func (f *fakeRareQuerier) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612}, nil
}

func (f *fakeRareQuerier) RareList(ctx context.Context, q, zone string, page, pageSize int) ([]RareListRow, int64, error) {
	f.gotQ, f.gotZone, f.gotPage, f.gotPageSize = q, zone, page, pageSize
	if f.err != nil {
		return nil, 0, f.err
	}
	var kept []RareListRow
	for _, r := range f.rows {
		if q != "" && !strings.Contains(strings.ToLower(r.Name), strings.ToLower(q)) {
			continue
		}
		kept = append(kept, r)
	}
	total := int64(len(kept))
	start := (page - 1) * pageSize
	if start > len(kept) {
		start = len(kept)
	}
	end := start + pageSize
	if end > len(kept) {
		end = len(kept)
	}
	return kept[start:end], total, nil
}

func (f *fakeRareQuerier) RareZoneOptions(ctx context.Context) ([]RareZoneOption, error) {
	return f.zones, nil
}

func (f *fakeRareQuerier) RareDetail(ctx context.Context, id int64) (*RareDetailData, error) {
	if f.err != nil {
		return nil, f.err
	}
	if d, ok := f.details[id]; ok {
		return d, nil
	}
	return nil, nil
}

func rareTestQuerier() *fakeRareQuerier {
	rows := make([]RareListRow, 0, 60)
	for i := 1; i <= 60; i++ {
		rows = append(rows, RareListRow{
			ID:         int64(1000 + i),
			Name:       fmt.Sprintf("Test Rare %d", i),
			LevelMin:   10 + (i % 2),
			LevelMax:   11,
			HasLevel:   i%3 != 0,
			ZoneName:   "Durotar",
			SpawnCount: i % 4,
		})
	}
	provStatus := oracle2.FieldRow{
		Kind: "npc_rare", EntityID: "1001", Property: "status", ValueJSON: `"listed"`,
		Rank: "normal", Layer: "community:foreverdb", TargetBuild: "1.60.1.71619", StatementCount: 1,
	}
	provSpawn := oracle2.FieldRow{
		Kind: "npc_spawn", EntityID: "1001", Property: "points", ValueJSON: `[{"x":43.18,"y":52.09,"map":17}]`,
		Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.69893", StatementCount: 1,
	}
	z1 := 50.25
	details := map[int64]*RareDetailData{
		1001: {
			ID: 1001, Name: "Gruff Swiftbite", Subname: "Blackhand Legion", HasSubname: true,
			LevelMin: 12, LevelMax: 12, HasLevel: true, ZoneName: "Durotar",
			StatusProv: provStatus, HasStatusProv: true, SpawnProv: provSpawn, HasSpawnProv: true,
			Points: []RarePoint{{X: 43.18, Y: 52.09, Map: 17}, {X: 44.0, Y: 53.5, Z: &z1, Map: 17}},
		},
		1002: {
			ID: 1002, Name: "Zero Spawn Rare", LevelMin: 20, LevelMax: 21, HasLevel: true,
			StatusProv: provStatus, HasStatusProv: true,
		},
	}
	// Only keep the details as an explicit map for detail tests; index filters over rows.
	return &fakeRareQuerier{rows: rows, details: details, zones: []RareZoneOption{{ID: "17", Name: "Durotar", Count: 60}}}
}

func rareGet(store RareQuerier, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if store != nil {
		req = req.WithContext(WithRareQuerier(req.Context(), store))
	}
	rec := httptest.NewRecorder()
	switch {
	case strings.HasPrefix(target, "/rares/"):
		handleRareDetail(rec, req)
	default:
		handleRareIndex(rec, req)
	}
	return rec
}

func TestRareRoutesRegistered(t *testing.T) {
	got := map[string]bool{}
	for _, r := range Routes() {
		got[r.Method+" "+r.Pattern] = true
	}
	if !got["GET /rares"] || !got["GET /rares/{id}"] {
		t.Fatalf("missing /rares routes in Routes(): %v", got)
	}
}

func TestRarePoolNilReturns503(t *testing.T) {
	if rec := rareGet(nil, "/rares"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("/rares with nil pool status = %d, want 503", rec.Code)
	}
	if rec := rareGet(nil, "/rares/1001"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("/rares/1001 with nil pool status = %d, want 503", rec.Code)
	}
}

func TestRareIndexRendersRowsAndFilters(t *testing.T) {
	store := rareTestQuerier()
	rec := rareGet(store, "/rares?q=Rare+1&zone=17")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `class="bfilters`) || !strings.Contains(body, `method="get"`) {
		t.Errorf("missing house bfilters GET form")
	}
	if store.gotQ != "Rare 1" || store.gotZone != "17" || store.gotPageSize != 50 {
		t.Errorf("querier args = q=%q zone=%q size=%d", store.gotQ, store.gotZone, store.gotPageSize)
	}
	doc := semtest.ParseHTML(t, body)
	links := doc.Find("table.rare-index-table tbody a")
	if links.Length() == 0 || links.First().Text() != "[Test Rare 1]" {
		t.Errorf("first bracket link = %v, want [Test Rare 1]", links.First().Text())
	}
	if strings.Contains(body, "text-[11px]") {
		t.Errorf("found forbidden text-[11px]")
	}

	// Unfiltered 60 rows -> page size 50, prev/next + total + honest cells on page 2.
	rec = rareGet(store, "/rares?page=2")
	doc = semtest.ParseHTML(t, rec.Body.String())
	if got := doc.Find("tr[data-rare-row]").Length(); got != 10 {
		t.Errorf("page 2 rows = %d, want 10", got)
	}
	if got := doc.Find(`nav a[rel="prev"]`).First().AttrOr("href", ""); !strings.Contains(got, "page=1") {
		t.Errorf("prev href = %q", got)
	}
	if got := doc.Find(`nav a[rel="next"]`).Length(); got != 0 {
		t.Errorf("page 2 of 2 should have no next link")
	}
	if !strings.Contains(bodyOrDoc(doc), "Page 2 of 2") {
		t.Errorf("missing page indicator")
	}
	// Page 1 has zero-spawn row with SpawnCount == 0 -> exact text.
	rec = rareGet(store, "/rares")
	if !strings.Contains(rec.Body.String(), "No spawn points recorded") {
		t.Errorf("missing honest zero-spawn text on index")
	}
	if !strings.Contains(rec.Body.String(), "Not recorded") {
		t.Errorf("missing honest level Not recorded text on index")
	}
}

func bodyOrDoc(doc interface{ Text() string }) string { return doc.Text() }

func TestRareIndexPageParamMatchesSiblingConventions(t *testing.T) {
	store := rareTestQuerier()
	for _, tc := range []struct {
		target string
		want   int
	}{
		{"/rares?page=abc", 200},
		{"/rares?page=0", 200},
		{"/rares?page=-4", 200},
		{"/rares?page=99", 404},
		{"/rares?page=999999999999999999999", 200},
	} {
		rec := rareGet(store, tc.target)
		if rec.Code != tc.want {
			t.Errorf("%s status = %d, want %d", tc.target, rec.Code, tc.want)
		}
	}
}

func TestRareDetailStatusCodesAndContent(t *testing.T) {
	store := rareTestQuerier()
	for _, raw := range []string{"/rares/abc", "/rares/12abc"} {
		if rec := rareGet(store, raw); rec.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", raw, rec.Code)
		}
	}
	for _, raw := range []string{"/rares/99999999", "/rares/-5", "/rares/1005"} {
		if rec := rareGet(store, raw); rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", raw, rec.Code)
		}
	}

	rec := rareGet(store, "/rares/1001")
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Gruff Swiftbite" {
		t.Errorf("h1 = %q, want Gruff Swiftbite", got)
	}
	if got := doc.Find("table.rare-points-table tbody tr.rare-point-row").Length(); got != 2 {
		t.Errorf("point rows = %d, want 2", got)
	}
	if doc.Find("details.prov-drawer").Length() < 2 {
		t.Errorf("expected provenance drawers")
	}
	drawerRe := regexp.MustCompile(`(?s)<details\b[^>]*>.*?</details>`)
	for _, m := range drawerRe.FindAllString(body, -1) {
		openTag := m[:strings.Index(m, ">")+1]
		if strings.Contains(openTag, " open") {
			t.Errorf("prov-drawer rendered open: %s", openTag)
		}
	}
	for _, want := range []string{`href="/npcs/1001"`, `href="/rares"`, `href="/api/v1/npcs/1001"`, "Static spawn locations from client data; live spawn status is not shown."} {
		if !strings.Contains(body, want) {
			t.Errorf("detail missing %q", want)
		}
	}
	if !strings.Contains(strings.TrimSpace(doc.Find("#provenance details.prov-drawer summary").First().Text()), "community:foreverdb") {
		t.Errorf("status prov-drawer summary should show community:foreverdb")
	}
	if !strings.Contains(body, "world:questie") || !strings.Contains(body, "1.60.1.69893") {
		t.Errorf("spawn drawer should carry world:questie layer and build")
	}

	// Zero-spawn rare: honest-empty block and 0 point rows.
	rec0 := rareGet(store, "/rares/1002")
	if rec0.Code != http.StatusOK {
		t.Fatalf("zero-spawn detail status = %d", rec0.Code)
	}
	doc0 := semtest.ParseHTML(t, rec0.Body.String())
	if !strings.Contains(rec0.Body.String(), "No spawn points recorded in held data") {
		t.Errorf("missing zero-spawn honest-empty text")
	}
	if got := doc0.Find("table.rare-points-table tbody tr").Length(); got != 0 {
		t.Errorf("zero-spawn point rows = %d, want 0", got)
	}

	// Extract visible text nodes outside <details>, <script>, <style> (last:
	// goquery Remove mutates the shared document nodes in place).
	clone := doc.Find("body").First()
	clone.Find("details, script, style").Remove()
	visibleOutsideDetails := clone.Text()
	for _, bad := range []string{
		"statement model", "held layer", "v_field_provenance", "winning statement", "Provenance-first",
		"respawn timer", "last seen", "loot", "drop rate",
	} {
		if strings.Contains(strings.ToLower(visibleOutsideDetails), strings.ToLower(bad)) {
			t.Errorf("banned copy outside details: %q", bad)
		}
	}
}

func TestRareErrorsReturn503(t *testing.T) {
	store := rareTestQuerier()
	store.err = errors.New("boom")
	if rec := rareGet(store, "/rares"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("/rares error status = %d, want 503", rec.Code)
	}
	if rec := rareGet(store, "/rares/1001"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("/rares/1001 error status = %d, want 503", rec.Code)
	}
}
