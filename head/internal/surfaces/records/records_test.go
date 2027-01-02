package records_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/models"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
	"github.com/jackc/pgx/v5/pgxpool"
)

type stubQuerier struct{}

func (stubQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 348239}, nil
}

func (stubQuerier) QueryBrowseOptions(_ context.Context, kind string) (oracle2.BrowseOptions, error) {
	opts := oracle2.BrowseOptions{ZoneNames: map[int]string{331: "Ashenvale"}}
	switch kind {
	case "item":
		opts.Qualities = []int{1, 2, 3, 4}
		opts.Slots = []int{5, 13}
	case "quest":
		opts.Zones = []int{331}
		opts.Sides = []int{1, 2}
		opts.HasNullZone = true
	case "npc", "object":
		opts.Zones = []int{331}
	}
	return opts, nil
}

func (stubQuerier) QueryBrowseRecords(_ context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	if platform.PageOffsetOverflows(f.Page, f.PageSize) {
		return oracle2.BrowseResult{}, errors.New("ERROR: OFFSET must not be negative (SQLSTATE 2201X)")
	}
	if f.Query == "zzzznomatch" {
		return oracle2.BrowseResult{Total: 0, Page: f.Page, PageSize: f.PageSize}, nil
	}
	// Realistic stub: the index has one total row; pages past the last page
	// return zero rows with the true total still reported (as the live query
	// does via a separate count).
	if f.Page > 1 {
		return oracle2.BrowseResult{Total: 1, Page: f.Page, PageSize: f.PageSize}, nil
	}
	q := 2
	lvl := 30
	z := 331
	slot := 5
	side := 2
	var iconID int64
	if kind == "item" || kind == "spell" {
		iconID = 132724
	}
	return oracle2.BrowseResult{
		Rows: []oracle2.BrowseRow{
			{
				ID:      "10057",
				Name:    "Duskwoven Tunic",
				Quality: &q,
				Level:   &lvl,
				ZoneID:  &z,
				Slot:    &slot,
				Side:    &side,
				IconID:  iconID,
			},
		},
		Total:    1,
		Page:     f.Page,
		PageSize: f.PageSize,
	}, nil
}

func (stubQuerier) QueryEntityExists(_ context.Context, kind, entityID string) (bool, error) {
	if kind == "spell" {
		return entityID == "116", nil
	}
	return entityID == "10057" || entityID == "2", nil
}

func (stubQuerier) QueryFieldProvenance(_ context.Context, kind, entityID string) ([]oracle2.FieldRow, error) {
	if kind == "spell" {
		return []oracle2.FieldRow{
			{Kind: "spell", EntityID: entityID, Property: "name", ValueJSON: `"Fireball"`, Rank: "normal", Layer: "client", Source: "client:SpellName.Name_lang", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "spell", EntityID: entityID, Property: "icon_id", ValueJSON: "135812", Rank: "normal", Layer: "client", Source: "client:SpellMisc.SpellIconFileDataID", TargetBuild: "1.60.1.71619", StatementCount: 1},
		}, nil
	}
	if kind == "item" {
		return []oracle2.FieldRow{
			{Kind: "item", EntityID: entityID, Property: "name", ValueJSON: `"Duskwoven Tunic"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 2, AllStatements: `normal:client="Duskwoven Tunic" | normal:client="world:questie"`},
			{Kind: "item", EntityID: entityID, Property: "quality", ValueJSON: "2", Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "item", EntityID: entityID, Property: "item_level", ValueJSON: "55", Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "item", EntityID: entityID, Property: "required_level", ValueJSON: "0", Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "item", EntityID: entityID, Property: "inventory_type", ValueJSON: "5", Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			{Kind: "item", EntityID: entityID, Property: "buy_price", ValueJSON: "63558", Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		}, nil
	}
	return []oracle2.FieldRow{
		{Kind: "quest", EntityID: entityID, Property: "title", ValueJSON: `"Sharptalon's Claw"`, Rank: "normal", Layer: "client", Source: "world:questie", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "level", ValueJSON: "30", Rank: "normal", Layer: "client", Source: "world:questie", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "zone", ValueJSON: "331", Rank: "normal", Layer: "client", Source: "world:questie", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "zone_name", ValueJSON: `"Ashenvale"`, Rank: "normal", Layer: "client", Source: "client:AreaTable", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "objective_text", ValueJSON: `"Bring <claw> $bTo Senani, $n."`, Rank: "normal", Layer: "client", Source: "world:eglink", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "description", ValueJSON: `""`, Rank: "normal", Layer: "client", Source: "world:eglink", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "givers", ValueJSON: `"[{\"id\":16305,\"kind\":\"item\"}]"`, Rank: "normal", Layer: "client", Source: "world:questie", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "classes", ValueJSON: `256`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "typed_objectives", ValueJSON: `"[{\"count\":1,\"kind\":\"item\",\"n\":1,\"target\":5520}]"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619", StatementCount: 2},
		{Kind: "quest", EntityID: entityID, Property: "item_rewards", ValueJSON: `[{"id":6414,"kind":"item","count":1}]`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893", StatementCount: 1},
		{Kind: "quest", EntityID: entityID, Property: "reputation_rewards", ValueJSON: `"[{\"amount\":6.25,\"faction\":47},{\"amount\":25,\"faction\":67}]"`, Rank: "normal", Layer: "client", Source: "world:questie", TargetBuild: "1.60.1.71619", StatementCount: 2},
	}, nil
}

func (stubQuerier) QueryEntityStatements(_ context.Context, kind, entityID string) ([]oracle2.StatementRow, error) {
	if kind == "item" {
		return []oracle2.StatementRow{
			{GUID: "item:10057:name:1", Kind: "item", EntityID: entityID, Property: "name", ValueJSON: `"Duskwoven Tunic"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619"},
			{GUID: "item:10057:name:c1", Kind: "item", EntityID: entityID, Property: "name", ValueJSON: `"Duskwoven Tunic of Intellect"`, Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.71619", ConflictValue: `"client"`},
		}, nil
	}
	return []oracle2.StatementRow{
		{GUID: "quest:2:typed_objectives:1", Kind: "quest", EntityID: entityID, Property: "typed_objectives", ValueJSON: `"[{\"count\":1,\"kind\":\"item\",\"n\":1,\"target\":5520}]"`, Rank: "normal", Layer: "client", Source: "client", TargetBuild: "1.60.1.71619"},
		{GUID: "quest:2:typed_objectives:c1", Kind: "quest", EntityID: entityID, Property: "typed_objectives", ValueJSON: `"[[5520,1],[5521,1]]"`, Rank: "normal", Layer: "world:eglink", TargetBuild: "1.60.1.71619", ConflictValue: `"client"`},
		{GUID: "quest:2:reputation_rewards:1", Kind: "quest", EntityID: entityID, Property: "reputation_rewards", ValueJSON: `"[{\"amount\":6.25,\"faction\":47},{\"amount\":25,\"faction\":67}]"`, Rank: "normal", Layer: "client", Source: "world:questie", TargetBuild: "1.60.1.71619"},
		{GUID: "quest:2:reputation_rewards:c1", Kind: "quest", EntityID: entityID, Property: "reputation_rewards", ValueJSON: `"[[67,25]]"`, Rank: "normal", Layer: "world:polestar", TargetBuild: "1.60.1.71619", ConflictValue: `"client"`},
	}, nil
}

func (stubQuerier) ResolveEntityNames(_ context.Context, refs []oracle2.EntityRef) (map[oracle2.EntityRef]string, error) {
	return map[oracle2.EntityRef]string{
		{Kind: "item", ID: "16305"}: "Sharptalon's Claw",
		{Kind: "item", ID: "6414"}:  "Seal of Sylvanas",
		{Kind: "faction", ID: "47"}: "Ironforge",
	}, nil
}

func newOfflineRouter() http.Handler {
	base := platform.NewRouter(nil, records.Routes())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := records.WithQuerier(r.Context(), stubQuerier{})
		base.ServeHTTP(w, r.WithContext(ctx))
	})
}

// zeroBrowseQuerier is an empty index: total zero, no rows.
type zeroBrowseQuerier struct{ stubQuerier }

func (zeroBrowseQuerier) QueryBrowseRecords(_ context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	return oracle2.BrowseResult{Total: 0, Page: f.Page, PageSize: f.PageSize}, nil
}

// Browse result rows: the list-style kinds (spells, NPCs, objects) render
// <ul class="results"><li>, while /items and /quests render the aligned
// <table class="browse-table"><tbody><tr> (NA-1 reference tables).
const browseRowSelector = "ul.results > li, table.browse-table > tbody > tr"

func browseRowsWith(desc string) string {
	return "ul.results > li " + desc + ", table.browse-table > tbody > tr " + desc
}

func browseRowsForVerdict(verdict string) string {
	return `ul.results > li[data-diff-verdict="` + verdict + `"], table.browse-table > tbody > tr[data-diff-verdict="` + verdict + `"]`
}

func browseRowsForVerdictWith(verdict, desc string) string {
	a := `ul.results > li[data-diff-verdict="` + verdict + `"]`
	b := `table.browse-table > tbody > tr[data-diff-verdict="` + verdict + `"]`
	return a + " " + desc + ", " + b + " " + desc
}

func recordedHref(doc *goquery.Document, base string, wantPage string) string {
	href := ""
	doc.Find("a.link-primary").Each(func(_ int, s *goquery.Selection) {
		if href != "" {
			return
		}
		h, ok := s.Attr("href")
		if !ok || !strings.HasPrefix(h, base+"?") {
			return
		}
		u, err := url.Parse(h)
		if err == nil && u.Query().Get("page") == wantPage {
			href = h
		}
	})
	return href
}

func TestBrowseOutOfRangeReturnsHonest404(t *testing.T) {
	router := newOfflineRouter()
	for _, base := range []string{"/items", "/quests", "/spells", "/npcs", "/objects"} {
		req := httptest.NewRequest(http.MethodGet, base+"?page=99999", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s?page=99999 status = %d, want 404", base, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "requested page 99999 is beyond the last page 1") {
			t.Errorf("GET %s?page=99999 missing explicit page/last-page wording", base)
		}
		if strings.Contains(body, "the export holds none of this kind") || strings.Contains(body, "No records in this index") {
			t.Errorf("GET %s?page=99999 emitted the false zero-results empty state", base)
		}
		doc := semtest.ParseHTML(t, body)
		href := recordedHref(doc, base, "1")
		if href == "" {
			t.Errorf("GET %s?page=99999 missing link to a valid page", base)
		} else {
			lrec := httptest.NewRecorder()
			router.ServeHTTP(lrec, httptest.NewRequest(http.MethodGet, href, nil))
			if lrec.Code != http.StatusOK {
				t.Errorf("valid-page link %s status = %d, want 200", href, lrec.Code)
			}
		}

		// page=1 remains a valid page (non-regression).
		okRec := httptest.NewRecorder()
		router.ServeHTTP(okRec, httptest.NewRequest(http.MethodGet, base, nil))
		if okRec.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want 200", base, okRec.Code)
		}
		if got := semtest.ParseHTML(t, okRec.Body.String()).Find(browseRowsWith("a")).Length(); got == 0 {
			t.Errorf("GET %s rendered %d result links, want >0", base, got)
		}

		// HX-request out-of-range also returns the honest 404 fragment.
		hxReq := httptest.NewRequest(http.MethodGet, base+"?page=99999", nil)
		hxReq.Header.Set("HX-Request", "true")
		hxRec := httptest.NewRecorder()
		router.ServeHTTP(hxRec, hxReq)
		if hxRec.Code != http.StatusNotFound {
			t.Errorf("HX GET %s?page=99999 status = %d, want 404", base, hxRec.Code)
		}
		hxBody := hxRec.Body.String()
		if !strings.Contains(hxBody, "requested page 99999 is beyond the last page 1") {
			t.Errorf("HX GET %s?page=99999 missing explicit page/last-page wording", base)
		}
		if strings.Contains(hxBody, "<!DOCTYPE html>") {
			t.Errorf("HX GET %s?page=99999 rendered the full page shell", base)
		}
		if strings.Contains(hxBody, "the export holds none of this kind") {
			t.Errorf("HX GET %s?page=99999 emitted the false empty state", base)
		}
		if href := recordedHref(semtest.ParseHTML(t, hxBody), base, "1"); href == "" {
			t.Errorf("HX GET %s?page=99999 missing link to a valid page", base)
		}
	}
}

func TestBrowseOutOfRangeTotalZeroLinksPageOne(t *testing.T) {
	base := platform.NewRouter(nil, records.Routes())
	router := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base.ServeHTTP(w, r.WithContext(records.WithQuerier(r.Context(), zeroBrowseQuerier{})))
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/items?page=99999", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /items?page=99999 (total=0) status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "requested page 99999 is beyond the last page 1") {
		t.Errorf("total=0 out-of-range missing explicit page/last-page wording")
	}
	if strings.Contains(body, "the export holds none of this kind") {
		t.Errorf("total=0 out-of-range emitted the false empty state")
	}
	doc := semtest.ParseHTML(t, body)
	if href := recordedHref(doc, "/items", "1"); href == "" {
		t.Errorf("total=0 out-of-range missing link to page 1")
	}
	okRec := httptest.NewRecorder()
	router.ServeHTTP(okRec, httptest.NewRequest(http.MethodGet, "/items", nil))
	if okRec.Code != http.StatusOK {
		t.Fatalf("GET /items (total=0, page=1) status = %d, want 200", okRec.Code)
	}
	if !strings.Contains(okRec.Body.String(), "the export holds none of this kind") {
		t.Errorf("total=0 page=1 should render the true empty state")
	}
}

func TestBrowseBelowRangePageStillBadRequest(t *testing.T) {
	router := newOfflineRouter()
	for _, p := range []string{"/items?page=0", "/items?page=-1", "/items?page=abc"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400 (existing malformed handling preserved)", p, rec.Code)
		}
	}
}

func TestRecordsRoutesDoNotOwnTrainerDetail(t *testing.T) {
	for _, r := range records.Routes() {
		if r.Pattern == "/trainers/{id}" {
			t.Fatal("records.Routes() must not own /trainers/{id}; layerindex renders the trainer surface")
		}
	}
}

func TestSpellBrowseAndDetailRenderIcons(t *testing.T) {
	router := newOfflineRouter()
	cases := map[string]string{
		"/spells":     "img[src='/icons/132724.png']",
		"/spells/116": "img[src='/icons/135812.png']",
	}
	for path, sel := range cases {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		if doc.Find(sel).Length() == 0 {
			t.Errorf("GET %s does not render the spell icon image (%s)", path, sel)
		}
	}
}

func TestOfflineBrowsePagesAndFilters(t *testing.T) {
	router := newOfflineRouter()
	for _, path := range []string{"/items", "/quests", "/npcs", "/objects"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		if doc.Find("form.bfilters[method='get']").Length() != 1 {
			t.Errorf("GET %s missing form.bfilters[method='get']", path)
		}
		if doc.Find("[data-icon-state='placeholder']").Length() != 0 {
			t.Errorf("GET %s emitted forbidden placeholder icon tile", path)
		}
		if path == "/items" {
			if doc.Find(browseRowsWith("img[src='/icons/132724.png']")).Length() == 0 {
				t.Errorf("GET /items missing <img src='/icons/132724.png'>")
			}
		} else {
			if doc.Find(browseRowsWith("img")).Length() != 0 {
				t.Errorf("GET %s unexpectedly emitted <img> without icon data", path)
			}
		}
		linkText := strings.TrimSpace(doc.Find(browseRowsWith("a")).First().Text())
		if linkText != "[Duskwoven Tunic]" {
			t.Errorf("GET %s record link = %q, want [Duskwoven Tunic]", path, linkText)
		}
		semtest.AssertRawContainsAll(t, body, "Duskwoven Tunic", "#10057")
	}

	// htmx fragment request returns #browse-results without full shell
	req := httptest.NewRequest(http.MethodGet, "/items?q=Dusk", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("htmx GET /items status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "<!DOCTYPE html>") {
		t.Errorf("htmx fragment unexpectedly rendered full document")
	}

	// Invalid filter returns 400
	badReq := httptest.NewRequest(http.MethodGet, "/items?level_min=abc", nil)
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Errorf("GET /items?level_min=abc status = %d, want 400", badRec.Code)
	}
}

func TestOfflineDetailPagesProvenanceEscapesAndEmptyMissing(t *testing.T) {
	router := newOfflineRouter()

	// Item detail: conflict drawer, 0 required_level, missing sell_price
	req := httptest.NewRequest(http.MethodGet, "/items/10057", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /items/10057 status = %d", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	// Item detail: clean DOM keeps game values; escaping stays intact.
	semtest.AssertRawContainsAll(t, body,
		"Duskwoven Tunic",
		"Uncommon (2)",
		"0 (no minimum level)",
		"not in export",
	)
	// Clean single-winner UI: provenance/conflict chrome is intentionally removed
	// from page HTML — no footer drawer, no conflict drawer, no raw layer tokens.
	for _, provOnly := range []string{"Conflicting statements:", "conflict with layer=", "world:questie", "data-page-prov-footer"} {
		if strings.Contains(body, provOnly) {
			t.Errorf("clean item detail page still rendered provenance chrome %q", provOnly)
		}
	}
	// S4-A: the record page carries a live JSON link to /api/v1/{kind}/{id}.
	if !strings.Contains(body, "/api/v1/items/10057") {
		t.Errorf("GET /items/10057 missing JSON link /api/v1/items/10057")
	}
	if !strings.Contains(body, ">Raw data (JSON)<") {
		t.Errorf("GET /items/10057 missing Raw data (JSON) link label")
	}
	if strings.Contains(body, "conflict_value=") {
		t.Errorf("GET /items/10057 still contains misleading conflict_value= label")
	}
	if got := doc.Find("footer details.prov-drawer").Length(); got != 0 {
		t.Errorf("clean UI: expected zero footer provenance drawers, got %d", got)
	}

	// Quest detail: client text escape-first + $b -> <br>, $n preserved, empty description, [Name] giver link
	qReq := httptest.NewRequest(http.MethodGet, "/quests/2", nil)
	qRec := httptest.NewRecorder()
	router.ServeHTTP(qRec, qReq)
	if qRec.Code != http.StatusOK {
		t.Fatalf("GET /quests/2 status = %d", qRec.Code)
	}
	qBody := qRec.Body.String()
	if !strings.Contains(qBody, "/api/v1/quests/2") {
		t.Errorf("GET /quests/2 missing JSON link /api/v1/quests/2")
	}
	qDoc := semtest.ParseHTML(t, qBody)
	if strings.Contains(qBody, "Bring <claw>") {
		t.Errorf("client text was not HTML-escaped before $b decode")
	}
	semtest.AssertRawContainsAll(t, qBody,
		"Bring &lt;claw&gt;",
		"<br>",
		"To Senani, $n.",
		"empty — present, no text",
		"[Sharptalon&#39;s Claw]",
	)
	// Clean single-winner UI: raw conflict/provenance values (typed_objectives
	// conflict payload 5521, world:polestar layer, conflict drawer) no longer
	// render into page HTML; the escaped game text above stays escaped.
	for _, provOnly := range []string{"Conflicting statements:", "5521", "world:polestar", "conflict with layer=", "data-page-prov-footer"} {
		if strings.Contains(qBody, provOnly) {
			t.Errorf("clean quest detail page still rendered provenance chrome %q", provOnly)
		}
	}
	if got := qDoc.Find("footer details.prov-drawer").Length(); got != 0 {
		t.Errorf("clean UI: expected zero footer provenance drawers, got %d", got)
	}
	repCell := qDoc.Find("tr[data-field='reputation_rewards'] td").First()
	if got := strings.TrimSpace(repCell.Find("a[href='/factions/47']").First().Text()); got != "[Ironforge]" {
		t.Errorf("reputation_rewards faction 47 link text = %q, want [Ironforge]", got)
	}
	if !strings.Contains(repCell.Text(), "+6.25") || strings.Contains(repCell.Text(), "Faction 47:") {
		t.Errorf("reputation_rewards cell = %q, want linked name with formatted amount and no bare Faction 47: label", repCell.Text())
	}
	if got := strings.TrimSpace(repCell.Find("a[href='/factions/67']").First().Text()); got != "[Faction 67]" {
		t.Errorf("unnamed faction fallback link text = %q, want [Faction 67]", got)
	}
	if qDoc.Find("tr[data-field='classes']").Length() != 1 {
		t.Errorf("GET /quests/2 missing generic row for classes")
	}
	if qDoc.Find("tr[data-field='typed_objectives']").Length() != 1 {
		t.Errorf("GET /quests/2 missing generic row for typed_objectives")
	}
	if qDoc.Find("tr[data-field='givers'] a[href='/items/16305']").Text() != "[Sharptalon's Claw]" {
		t.Errorf("giver link text = %q, want [Sharptalon's Claw]", qDoc.Find("tr[data-field='givers'] a[href='/items/16305']").Text())
	}

	// 404 on unknown ID
	nfReq := httptest.NewRequest(http.MethodGet, "/items/99999999", nil)
	nfRec := httptest.NewRecorder()
	router.ServeHTTP(nfRec, nfReq)
	if nfRec.Code != http.StatusNotFound {
		t.Errorf("GET /items/99999999 status = %d, want 404", nfRec.Code)
	}
}

func TestLivePGRecordParityAndDensity(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_TEST_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_TEST_DSN not set; skipping live PG record parity test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	router := platform.NewRouter(pool, records.Routes())

	// 1. Browse pages: 200 OK, bfilters, [Name] links, density <= 800
	for _, path := range []string{"/items", "/quests", "/npcs", "/objects"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("live GET %s status = %d", path, rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		if doc.Find("form.bfilters").Length() != 1 {
			t.Errorf("live GET %s missing form.bfilters", path)
		}
		if doc.Find(browseRowsWith("a")).Length() == 0 {
			t.Errorf("live GET %s returned 0 rows", path)
		}
		doc.Find(browseRowsWith("a")).Each(func(_ int, s *goquery.Selection) {
			txt := strings.TrimSpace(s.Text())
			if !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
				t.Errorf("live GET %s link %q not in [Name] bracket style", path, txt)
			}
		})
		counts := semtest.MeasureHTML(body)
		t.Logf("browse %s density counts: %+v", path, counts)
		if doc.Find("[data-icon-state='placeholder']").Length() != 0 {
			t.Errorf("live GET %s emitted forbidden placeholder icon tile", path)
		}
		if path == "/items" {
			imgCount := doc.Find(browseRowsWith("img[src^='/icons/']")).Length()
			if imgCount < 45 {
				t.Errorf("live GET /items rendered %d <img src='/icons/...'>, want >= 45", imgCount)
			}
		}
	}

	// 2. Spot-check 5 records per kind against direct SQL v_field_provenance
	kinds := []struct {
		kind   string
		plural string
		idProp string
	}{
		{"item", "items", "name"},
		{"quest", "quests", "title"},
		{"npc", "npcs", "name"},
		{"object", "objects", "name"},
	}

	for _, k := range kinds {
		rows, err := pool.Query(ctx, `
SELECT e.id
  FROM public.entities e
 WHERE e.kind = $1
 ORDER BY (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC
 LIMIT 5`, k.kind)
		if err != nil {
			t.Fatalf("query 5 %s ids: %v", k.kind, err)
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				t.Fatalf("scan id: %v", err)
			}
			ids = append(ids, id)
		}
		rows.Close()

		for _, id := range ids {
			provRows, err := oracle2.QueryFieldProvenance(ctx, pool, k.kind, id)
			if err != nil {
				t.Fatalf("QueryFieldProvenance(%s, %s): %v", k.kind, id, err)
			}
			req := httptest.NewRequest(http.MethodGet, "/"+k.plural+"/"+id, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("live GET /%s/%s status = %d: %s", k.plural, id, rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			doc := semtest.ParseHTML(t, body)

			docText := doc.Text()
			for _, pr := range provRows {
				if pr.Property == k.idProp {
					if val, ok := oracle2.DecodeJSONString(pr.ValueJSON); ok && val != "" {
						if !strings.Contains(docText, val) {
							t.Errorf("live GET /%s/%s DOM missing %s %q", k.plural, id, k.idProp, val)
						}
					}
				}
			}
			if doc.Find("details.prov-drawer").Length() == 0 && len(provRows) > 0 {
				t.Errorf("live GET /%s/%s missing provenance drawers", k.plural, id)
			}
		}
	}

	// 3. Density budget parity on canonical record routes
	densityRoutes := []struct {
		path       string
		maxReading int
	}{
		{"/quests/5", 487},
		{"/npcs/2671", 295},
		{"/items/19019", 440},
		{"/items/733", 397},
	}
	for _, dr := range densityRoutes {
		req := httptest.NewRequest(http.MethodGet, dr.path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("live GET %s status = %d", dr.path, rec.Code)
		}
		counts := semtest.MeasureHTML(rec.Body.String())
		t.Logf("density %s: %+v (max_reading=%d)", dr.path, counts, dr.maxReading)
		if err := semtest.CheckBudget(counts, dr.maxReading, 0); err != nil {
			t.Errorf("density budget failed for %s: %v (counts=%+v)", dr.path, err, counts)
		}
	}

	// 4. S2-FIX acceptance checks: every v_field_provenance row renders in DOM,
	//    quest 1038 typed_objectives conflict shows both 5520 & 5521, quest 5 rep shows 6.25.
	sampled := []struct {
		kind   string
		plural string
		id     string
	}{
		{"quest", "quests", "1038"},
		{"quest", "quests", "5"},
		{"object", "objects", "31"},
		{"object", "objects", "103773"},
		{"item", "items", "10057"},
		{"item", "items", "19019"},
		{"npc", "npcs", "2671"},
	}
	for _, s := range sampled {
		provRows, err := oracle2.QueryFieldProvenance(ctx, pool, s.kind, s.id)
		if err != nil {
			t.Fatalf("QueryFieldProvenance(%s, %s): %v", s.kind, s.id, err)
		}
		req := httptest.NewRequest(http.MethodGet, "/"+s.plural+"/"+s.id, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("live GET /%s/%s status = %d", s.plural, s.id, rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		for _, pr := range provRows {
			if doc.Find("tr[data-field='"+pr.Property+"']").Length() == 0 {
				t.Errorf("live GET /%s/%s missing tr[data-field=%q] for v_field_provenance row", s.plural, s.id, pr.Property)
			}
		}
		// S4-A: the JSON link is live, not dead.
		if !strings.Contains(body, "/api/v1/"+s.plural+"/"+s.id) {
			t.Errorf("live GET /%s/%s missing live /api/v1/%s/%s JSON link", s.plural, s.id, s.plural, s.id)
		}
		if s.kind == "quest" && s.id == "1038" {
			semtest.AssertRawContainsAll(t, body, "5520", "5521")
		}
		if s.kind == "quest" && s.id == "5" {
			semtest.AssertRawContainsAll(t, body, "6.25")
		}
	}
}

func TestQuestItemRewardsDecodeID(t *testing.T) {
	// RED-3 regression: item_rewards statements key the item id as "id"
	// (not "item"), so quest pages must render [Seal of Sylvanas] -> /items/6414
	// and never [Item 0] -> /items/0.
	router := newOfflineRouter()
	req := httptest.NewRequest(http.MethodGet, "/quests/2", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /quests/2 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	if doc.Find("a[href='/items/0']").Length() != 0 || strings.Contains(body, "[Item 0]") {
		t.Fatalf("GET /quests/2 rendered dead [Item 0] / /items/0 link")
	}
	link := doc.Find("tr[data-field='item_rewards'] a[href='/items/6414']")
	if link.Length() == 0 {
		t.Fatalf("GET /quests/2 missing /items/6414 link in item_rewards row")
	}
	if got := strings.TrimSpace(link.First().Text()); got != "[Seal of Sylvanas]" {
		t.Errorf("item_rewards link text = %q, want [Seal of Sylvanas]", got)
	}
}

func TestBrowseFilteredZeroOutOfRangeAndMaxInt64(t *testing.T) {
	router := newOfflineRouter()
	bases := []string{"/items", "/quests", "/spells", "/npcs", "/objects"}

	for _, base := range bases {
		// 1. Filtered zero-result OOR (full page + HX fragment) must not claim export is empty.
		for _, hx := range []bool{false, true} {
			req := httptest.NewRequest(http.MethodGet, base+"?page=99999&q=zzzznomatch", nil)
			if hx {
				req.Header.Set("HX-Request", "true")
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("GET %s?page=99999&q=zzzznomatch (hx=%v) status = %d, want 404", base, hx, rec.Code)
			}
			body := rec.Body.String()
			if !strings.Contains(body, "requested page 99999 is beyond the last page 1") {
				t.Errorf("%s (hx=%v) missing page/last-page wording", base, hx)
			}
			if strings.Contains(body, "This index holds no records in the pinned export") ||
				strings.Contains(body, "the export holds none of this kind") ||
				strings.Contains(body, "No records in this index") {
				t.Errorf("%s (hx=%v) emitted false export-empty claim", base, hx)
			}
			if !strings.Contains(body, "No records match these filters") {
				t.Errorf("%s (hx=%v) missing filtered-empty explanation", base, hx)
			}
			if hx && strings.Contains(body, "<!DOCTYPE html>") {
				t.Errorf("%s HX fragment rendered full HTML shell", base)
			}
			doc := semtest.ParseHTML(t, body)
			href := recordedHref(doc, base, "1")
			if href == "" {
				t.Errorf("%s (hx=%v) missing page=1 recovery link", base, hx)
			} else {
				p1 := httptest.NewRecorder()
				router.ServeHTTP(p1, httptest.NewRequest(http.MethodGet, href, nil))
				if p1.Code != http.StatusOK {
					t.Errorf("%s recovery link %s status = %d, want 200", base, href, p1.Code)
				}
				if !strings.Contains(p1.Body.String(), "No records match these filters") {
					t.Errorf("%s recovery link %s missing filtered-empty copy", base, href)
				}
			}
		}

		// 2. MaxInt64 and overflow boundary must return bounded 404 without 500/SQLSTATE leakage.
		for _, p := range []string{"9223372036854775807", "184467440737095518"} {
			req := httptest.NewRequest(http.MethodGet, base+"?page="+p, nil)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("GET %s?page=%s status = %d, want 404 (body: %s)", base, p, rec.Code, rec.Body.String())
			}
			body := rec.Body.String()
			if strings.Contains(body, "OFFSET must not be negative") || strings.Contains(body, "SQLSTATE") || strings.Contains(body, "database error") {
				t.Errorf("GET %s?page=%s leaked SQL/driver text", base, p)
			}
			if !strings.Contains(body, "requested page "+p+" is beyond the last page 1") {
				t.Errorf("GET %s?page=%s missing requested-page wording", base, p)
			}
		}

		// 3. MaxInt64+1 overflows int parsing -> 400 Bad Request.
		badRec := httptest.NewRecorder()
		router.ServeHTTP(badRec, httptest.NewRequest(http.MethodGet, base+"?page=9223372036854775808", nil))
		if badRec.Code != http.StatusBadRequest {
			t.Errorf("GET %s?page=MaxInt64+1 status = %d, want 400", base, badRec.Code)
		}
	}
}

func TestModelZeroMaterialQualifierOnRecordPages(t *testing.T) {
	dir := t.TempDir()
	glbItem := []byte("glTF-item-nonzero")
	sumItem := sha256.Sum256(glbItem)
	shaItem := hex.EncodeToString(sumItem[:])
	if err := os.WriteFile(filepath.Join(dir, "148234.glb"), glbItem, 0o644); err != nil {
		t.Fatal(err)
	}
	glbNPC := []byte("glTF-npc-zero")
	sumNPC := sha256.Sum256(glbNPC)
	shaNPC := hex.EncodeToString(sumNPC[:])
	if err := os.WriteFile(filepath.Join(dir, "126061.glb"), glbNPC, 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]any{
		"schema":    "notthott-model-manifest/1",
		"build":     "1.60.1.71542",
		"build_key": "8974db196b2e67b4609f41ce1a88f552",
		"locale":    "enUS",
		"layer":     "base",
		"counts":    map[string]any{"requested": 2, "exported": 2},
		"models": map[string]any{
			"148234": map[string]any{
				"fdid": 148234, "name": "sword_2h_ashbringer02.m2", "first_set_kind": "item",
				"file": "148234.glb", "bytes": len(glbItem), "sha256": shaItem, "status": "exported",
				"triangles": 292, "materials": 3, "textures": 3,
				"entities": []map[string]any{{"item_id": 10057}},
			},
			"126061": map[string]any{
				"fdid": 126061, "name": "squirrel.m2", "first_set_kind": "creature",
				"file": "126061.glb", "bytes": len(glbNPC), "sha256": shaNPC, "status": "exported",
				"triangles": 138, "materials": 0, "textures": 0,
				"creature_ids_sample": []int64{10057},
			},
		},
	}
	raw, _ := json.Marshal(manifest)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := models.SetDir(dir); err != nil {
		t.Fatalf("SetDir: %v", err)
	}
	t.Cleanup(func() { _ = models.SetDir("") })

	router := newOfflineRouter()
	const wantQual = "Exporter-resolved from M2-internal references only; the pinned client has display-layer textures this exporter does not apply — known gap."

	// NPC 10057 has 0/0 materials & textures -> qualifier rendered, counts preserved as 0.
	npcRec := httptest.NewRecorder()
	router.ServeHTTP(npcRec, httptest.NewRequest(http.MethodGet, "/npcs/10057", nil))
	if npcRec.Code != http.StatusOK {
		t.Fatalf("GET /npcs/10057 = %d", npcRec.Code)
	}
	npcBody := npcRec.Body.String()
	if !strings.Contains(npcBody, wantQual) {
		t.Errorf("GET /npcs/10057 missing 0/0 qualifier %q", wantQual)
	}
	npcDoc := semtest.ParseHTML(t, npcBody)
	if got := strings.TrimSpace(npcDoc.Find("table.model-table tr:contains('Materials') td").Text()); got != "0" {
		t.Errorf("GET /npcs/10057 Materials = %q, want 0", got)
	}
	if got := strings.TrimSpace(npcDoc.Find("table.model-table tr:contains('Textures') td").Text()); got != "0" {
		t.Errorf("GET /npcs/10057 Textures = %q, want 0", got)
	}

	// Item 10057 has 3/3 materials & textures -> qualifier NOT rendered.
	itemRec := httptest.NewRecorder()
	router.ServeHTTP(itemRec, httptest.NewRequest(http.MethodGet, "/items/10057", nil))
	if itemRec.Code != http.StatusOK {
		t.Fatalf("GET /items/10057 = %d", itemRec.Code)
	}
	if strings.Contains(itemRec.Body.String(), wantQual) {
		t.Errorf("GET /items/10057 (3/3 materials/textures) unexpectedly rendered 0/0 qualifier")
	}
}
