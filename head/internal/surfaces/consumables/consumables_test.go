package consumables

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type stubQuerier struct {
	meta      oracle2.BuildMeta
	metaErr   error
	opts      BrowseOptions
	optsErr   error
	rows      []BrowseRow
	page2Rows []BrowseRow
	total     int64
	browseErr error
	lastFilt  BrowseFilter
}

func (s *stubQuerier) BuildMeta(context.Context) (oracle2.BuildMeta, error) {
	if s.metaErr != nil {
		return oracle2.BuildMeta{}, s.metaErr
	}
	return s.meta, nil
}

func (s *stubQuerier) BrowseOptions(context.Context) (BrowseOptions, error) {
	if s.optsErr != nil {
		return BrowseOptions{}, s.optsErr
	}
	return s.opts, nil
}

func (s *stubQuerier) Browse(_ context.Context, f BrowseFilter) (BrowseResult, error) {
	s.lastFilt = f
	if s.browseErr != nil {
		return BrowseResult{}, s.browseErr
	}
	if f.Query == "zzzznomatch" {
		return BrowseResult{Total: 0, Page: f.Page, PageSize: f.PageSize}, nil
	}
	if s.total <= 0 {
		return BrowseResult{Total: 0, Page: f.Page, PageSize: f.PageSize}, nil
	}
	// Realistic stub: pages past the last page return zero rows while the
	// true total is still reported, as the live query does.
	if f.Page > consumablesLastPage(s.total, f.PageSize) {
		return BrowseResult{Total: s.total, Page: f.Page, PageSize: f.PageSize}, nil
	}
	rows := s.rows
	if f.Page > 1 && s.page2Rows != nil {
		rows = s.page2Rows
	}
	return BrowseResult{Rows: rows, Total: s.total, Page: f.Page, PageSize: f.PageSize}, nil
}

func intPtr(v int) *int { return &v }

func newTestRouter(q Querier) http.Handler {
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
		})
	}
	return platform.NewRouterWithPinger(nil, mw, Routes())
}

func sampleQuerier() *stubQuerier {
	return &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		opts: BrowseOptions{Qualities: []int{1, 2, 3}, Slots: []int{0, 5}},
		rows: []BrowseRow{
			{ID: "117", Name: "Tough Jerky", Quality: intPtr(1), ItemLevel: intPtr(5), RequiredLevel: intPtr(1), IconID: 133972},
			{ID: "118", Name: "Minor Healing Potion", Quality: intPtr(2), ItemLevel: intPtr(5), RequiredLevel: intPtr(1), IconID: 134829},
		},
		page2Rows: []BrowseRow{
			{ID: "159", Name: "Refreshing Spring Water", Quality: intPtr(1), ItemLevel: intPtr(5), RequiredLevel: intPtr(1), IconID: 132794},
		},
		total: 120,
	}
}

func TestRoutesRegistersConsumablesIndexOnly(t *testing.T) {
	rts := Routes()
	if len(rts) != 1 {
		t.Fatalf("Routes() len = %d, want 1 (no API surface, no detail copy)", len(rts))
	}
	if rts[0].Method != http.MethodGet || rts[0].Pattern != "/consumables" {
		t.Fatalf("Routes()[0] = %s %q, want GET /consumables", rts[0].Method, rts[0].Pattern)
	}
}

func TestBrowsePageHouseConventions(t *testing.T) {
	router := newTestRouter(sampleQuerier())
	req := httptest.NewRequest(http.MethodGet, "/consumables", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /consumables status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	if doc.Find("nav a[href='/']").Length() == 0 {
		t.Error("browse page shell has no home nav link")
	}
	if !strings.Contains(body, `class="bfilters`) {
		t.Error("browse page does not carry the house bfilters form")
	}
	if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Consumables" {
		t.Errorf("h1 = %q, want Consumables", got)
	}
	crumb := doc.Find(".breadcrumbs").First().Text()
	if !strings.Contains(crumb, "Home") || !strings.Contains(crumb, "Consumables") {
		t.Errorf("breadcrumbs = %q, want Home > Consumables", crumb)
	}

	// Every item link is a bracket link to the records detail surface with a
	// matching data-notthott kind:id spec.
	links := doc.Find(`main a[href^="/items/"]`)
	if links.Length() != 2 {
		t.Fatalf("item links = %d, want 2", links.Length())
	}
	for _, want := range []struct {
		id    string
		name  string
		color string
	}{
		{id: "117", name: "[Tough Jerky]", color: "#ffffff"},
		{id: "118", name: "[Minor Healing Potion]", color: "#1eff00"},
	} {
		sel := doc.Find(`a[href="/items/` + want.id + `"]`)
		if sel.Length() != 1 {
			t.Fatalf("item link /items/%s count = %d, want 1", want.id, sel.Length())
		}
		if dn, ok := sel.Attr("data-notthott"); !ok || dn != "item:"+want.id {
			t.Errorf("item link /items/%s data-notthott = %q (ok=%v), want %q", want.id, dn, ok, "item:"+want.id)
		}
		if got := strings.TrimSpace(sel.Text()); got != want.name {
			t.Errorf("item link /items/%s text = %q, want %q", want.id, got, want.name)
		}
		if style, _ := sel.Attr("style"); !strings.Contains(style, want.color) {
			t.Errorf("item link /items/%s style = %q, want quality color %s", want.id, style, want.color)
		}
	}

	semtest.AssertRawContainsAll(t, body,
		`<th scope="col">Item</th>`,
		`<th scope="col" style="text-align:right">iLvl</th>`,
		`<th scope="col" style="text-align:right">Req level</th>`,
		"of <strong>120</strong> results",
		"<strong>1–2</strong>",
		`<img src="/icons/133972.png" alt="Tough Jerky" loading="lazy"`,
		`<img src="/icons/134829.png" alt="Minor Healing Potion" loading="lazy"`,
	)
	if strings.Contains(body, "/icons/0.png") {
		t.Error("rendered HTML must not emit /icons/0.png")
	}
	if strings.Contains(body, ">CONSUMABLE<") {
		t.Error("consumables table must not repeat the CONSUMABLE pill per row")
	}
	if strings.Contains(body, "Req lvl") {
		t.Error("consumables table must not render the legacy Req lvl string")
	}
	// Clean aligned table: 3 headers (Item | iLvl | Req level), 3 cells per row;
	// the muted #id sits inline after the item link (never a clipped 4th column).
	ths := doc.Find("table thead th")
	if ths.Length() != 3 {
		t.Errorf("consumables table has %d <th> elements, want 3 (Item, iLvl, Req level)", ths.Length())
	}
	wantHeads := []string{"Item", "iLvl", "Req level"}
	for i, want := range wantHeads {
		if got := strings.TrimSpace(ths.Eq(i).Text()); got != want {
			t.Errorf("table header[%d] = %q, want %q", i, got, want)
		}
	}
	rows := doc.Find("table tbody tr")
	if rows.Length() != 2 {
		t.Fatalf("consumables table rows = %d, want 2", rows.Length())
	}
	rows.Each(func(_ int, tr *goquery.Selection) {
		if got := tr.Find("td").Length(); got != 3 {
			t.Errorf("table row cells = %d, want 3", got)
		}
	})
	row117 := findTableRow(doc, "/items/117")
	if row117 == nil {
		t.Fatal("row for item 117 not found in table")
	}
	cells := row117.Find("td")
	if got := strings.TrimSpace(cells.Eq(1).Text()); got != "5" {
		t.Errorf("item 117 iLvl cell = %q, want 5", got)
	}
	if got := strings.TrimSpace(cells.Eq(2).Text()); got != "1" {
		t.Errorf("item 117 Req level cell = %q, want 1", got)
	}
	if got := strings.TrimSpace(row117.Find("span.id").Text()); got != "#117" {
		t.Errorf("item 117 inline ID = %q, want #117", got)
	}

	// Single tooltip script on the full page.
	if n := strings.Count(body, `<script src="/embed/tooltips.js" defer>`); n != 1 {
		t.Errorf("tooltips.js script tag count = %d, want 1", n)
	}
	if doc.Find(`script[src="/embed/tooltips.js"][defer]`).Length() != 1 {
		t.Error("expected exactly 1 <script src=\"/embed/tooltips.js\" defer> element")
	}

	// JS-off pagination links.
	next := doc.Find("nav.pager a[rel='next']")
	if next.Length() != 1 {
		t.Fatalf("next pagination link count = %d, want 1", next.Length())
	}
	if href, _ := next.Attr("href"); !strings.Contains(href, "page=2") {
		t.Errorf("next href = %q, want page=2", href)
	}
	if doc.Find("nav.pager a[rel='prev']").Length() != 0 {
		t.Error("page 1 must not carry a prev link")
	}
	if strings.Contains(body, "/api/v1/consumables") {
		t.Error("index must not link to a consumables API (no API surface)")
	}
	if doc.Find(`a[href="/api/v1/items"]`).Length() != 1 {
		t.Error("index must link to the existing items API (/api/v1/items)")
	}
}

func TestBrowsePaginationPage2(t *testing.T) {
	q := sampleQuerier()
	router := newTestRouter(q)
	req := httptest.NewRequest(http.MethodGet, "/consumables?page=2", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /consumables?page=2 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	if doc.Find(`a[href="/items/159"][data-notthott="item:159"]`).Length() != 1 {
		t.Error("page 2 missing [Refreshing Spring Water] item link with item:159 tooltip spec")
	}
	if doc.Find(`a[href="/items/117"]`).Length() != 0 {
		t.Error("page 2 must not repeat page 1 rows")
	}
	prev := doc.Find("nav.pager a[rel='prev']")
	if prev.Length() != 1 {
		t.Fatalf("page 2 prev link count = %d, want 1", prev.Length())
	}
	if href, _ := prev.Attr("href"); !strings.Contains(href, "page=1") {
		t.Errorf("prev href = %q, want page=1", href)
	}
	if strings.Contains(body, "<strong>51–51</strong>") == false {
		t.Errorf("page 2 range text missing: %s", "Showing <strong>51–51</strong>")
	}
	if q.lastFilt.Page != 2 {
		t.Errorf("querier page = %d, want 2", q.lastFilt.Page)
	}
}

func TestBrowseFiltersMirrorItemsVocabulary(t *testing.T) {
	q := sampleQuerier()
	router := newTestRouter(q)
	target := "/consumables?q=heal&quality=2&slot=0&level_min=5&level_max=20&page=1&page_size=25"
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", target, rec.Code)
	}
	f := q.lastFilt
	if f.Query != "heal" || f.Quality != "2" || f.Slot != "0" || f.PageSize != 25 || f.Page != 1 {
		t.Errorf("parsed filter = %+v, want q=heal quality=2 slot=0 page_size=25 page=1", f)
	}
	if f.LevelMin == nil || *f.LevelMin != 5 || f.LevelMax == nil || *f.LevelMax != 20 {
		t.Errorf("parsed levels = %v..%v, want 5..20", f.LevelMin, f.LevelMax)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	if doc.Find(`select[name='quality'] option[value='2'][selected]`).Length() != 1 {
		t.Error("quality select does not keep the selected filter")
	}
	if doc.Find(`select[name='slot'] option[value='0'][selected]`).Length() != 1 {
		t.Error("slot select does not keep the selected filter")
	}
	if !strings.Contains(body, `href="/consumables"`) || !strings.Contains(body, "Clear filters") {
		t.Error("filtered page missing Clear filters link")
	}
	next := doc.Find("nav.pager a[rel='next']")
	if next.Length() != 1 {
		t.Fatalf("next link count = %d, want 1", next.Length())
	}
	href, _ := next.Attr("href")
	u, err := url.Parse(href)
	if err != nil {
		t.Fatalf("parse next href %q: %v", href, err)
	}
	qs := u.Query()
	want := map[string]string{
		"q": "heal", "quality": "2", "slot": "0",
		"level_min": "5", "level_max": "20", "page": "2", "page_size": "25",
	}
	for k, v := range want {
		if got := qs.Get(k); got != v {
			t.Errorf("next href param %s = %q, want %q (href=%s)", k, got, v, href)
		}
	}
}

func TestBrowseInvalidParamsReturn400(t *testing.T) {
	router := newTestRouter(sampleQuerier())
	bad := []string{
		"/consumables?page=abc",
		"/consumables?page=0",
		"/consumables?page=-1",
		"/consumables?page_size=abc",
		"/consumables?page_size=0",
		"/consumables?page_size=101",
		"/consumables?quality=abc",
		"/consumables?slot=abc",
		"/consumables?level_min=abc",
		"/consumables?level_min=-1",
		"/consumables?level_max=abc",
	}
	for _, target := range bad {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400", target, rec.Code)
		}
	}
}

func TestBrowseEmptyStates(t *testing.T) {
	router := newTestRouter(sampleQuerier())

	// Filter yielding zero rows: honest filtered empty state.
	req := httptest.NewRequest(http.MethodGet, "/consumables?q=zzzznomatch", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("filtered empty status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	semtest.AssertRawContainsAll(t, body, "No consumables match these filters", "<strong>0</strong> results matching these filters")
	if doc.Find("ul.results").Length() != 0 {
		t.Error("filtered empty page must render 0 result rows")
	}
	if doc.Find(`a[href^="/items/"]`).Length() != 0 {
		t.Error("filtered empty page must not render item links")
	}

	// Index holding zero class-0 rows with no filters.
	empty := newTestRouter(&stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}})
	req = httptest.NewRequest(http.MethodGet, "/consumables", nil)
	rec = httptest.NewRecorder()
	empty.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty index status = %d, want 200", rec.Code)
	}
	semtest.AssertRawContainsAll(t, rec.Body.String(), "No consumables in this index", "<strong>0</strong> results")
}

func TestBrowseOutOfRangeIsHonest404(t *testing.T) {
	router := newTestRouter(sampleQuerier())

	req := httptest.NewRequest(http.MethodGet, "/consumables?page=999", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("out-of-range status = %d, want 404 (mirrors /items?page=999)", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	semtest.AssertRawContainsAll(t, body,
		"Out of range — requested page 999 is beyond the last page 3.",
		"This index holds consumables; this page number is just past its end.",
	)
	if doc.Find(`a[href^="/items/"]`).Length() != 0 {
		t.Error("out-of-range page must not render item rows")
	}
	if doc.Find(`a[href="/consumables?page=3"]`).Length() != 1 {
		t.Error("out-of-range page missing link to the last page")
	}

	// Filtered empty filter + page 2: page 1 is the only valid page.
	req = httptest.NewRequest(http.MethodGet, "/consumables?q=zzzznomatch&page=2", nil)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("filtered out-of-range status = %d, want 404", rec.Code)
	}
	semtest.AssertRawContainsAll(t, rec.Body.String(),
		"No consumables match these filters; page 1 is the only valid page.",
		"Clear filters",
	)
}

func TestBrowseHXFragment(t *testing.T) {
	router := newTestRouter(sampleQuerier())
	req := httptest.NewRequest(http.MethodGet, "/consumables", nil)
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("htmx GET /consumables status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "<!DOCTYPE html>") {
		t.Error("htmx fragment unexpectedly rendered full document")
	}
	if !strings.Contains(rec.Body.String(), `id="browse-results"`) {
		t.Error("htmx fragment missing browse-results container")
	}
}

func TestBrowseMissingFieldStatesStayHonest(t *testing.T) {
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		opts: BrowseOptions{Qualities: []int{1}, Slots: []int{0}},
		rows: []BrowseRow{
			{ID: "900", Name: "", Quality: nil, ItemLevel: nil, RequiredLevel: nil, IconID: 0},
		},
		total: 1,
	}
	router := newTestRouter(q)
	req := httptest.NewRequest(http.MethodGet, "/consumables", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /consumables status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	semtest.AssertRawContainsAll(t, body,
		"[(name not available)]",
		`<span class="dashcell" title="Item level not recorded"></span>`,
		`<span class="dashcell" title="Required level not recorded"></span>`,
		`#900</span>`,
		`.consumables-table .dashcell::after { content: "\2014"`,
		`data-notthott="item:900"`,
	)
	if strings.Contains(body, "Req lvl") {
		t.Error("missing level must not render the legacy Req lvl string")
	}
	if strings.Contains(body, "/icons/0.png") || strings.Contains(body, "<img") {
		t.Error("missing/zero icon must not emit an <img>")
	}
	if strings.Contains(body, "style=\"color:") {
		t.Error("missing quality must not emit a quality color style")
	}
}

// TestBrowseRequiredLevelZeroRendersDash pins the UI contract: a client 0
// required level renders an em dash (never "Req lvl 0"), distinguished from a
// missing level by its title attribute, and a nonzero level renders its number.
func TestBrowseRequiredLevelZeroRendersDash(t *testing.T) {
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		opts: BrowseOptions{Qualities: []int{1}, Slots: []int{0}},
		rows: []BrowseRow{
			{ID: "4392", Name: "Advanced Target Dummy", Quality: intPtr(1), ItemLevel: intPtr(37), RequiredLevel: intPtr(0), IconID: 132760},
			{ID: "118", Name: "Minor Healing Potion", Quality: intPtr(1), ItemLevel: intPtr(5), RequiredLevel: intPtr(1), IconID: 134829},
		},
		total: 2,
	}
	router := newTestRouter(q)
	req := httptest.NewRequest(http.MethodGet, "/consumables", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /consumables status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "Req lvl") {
		t.Error("page must never render the legacy Req lvl string")
	}
	doc := semtest.ParseHTML(t, body)
	zero := findTableRow(doc, "/items/4392")
	if zero == nil {
		t.Fatal("zero-required-level row not found")
	}
	reqCell := zero.Find("td").Eq(2)
	if got := strings.TrimSpace(reqCell.Text()); got != "" {
		t.Errorf("required level 0 cell text = %q, want the CSS em-dash cell (no literal 0)", got)
	}
	if reqCell.Find("span.dashcell").Length() != 1 {
		h, _ := reqCell.Html()
		t.Errorf("required level 0 cell missing dashcell span: %s", h)
	}
	if title, _ := reqCell.Find("span.dashcell").Attr("title"); title != "No required level (client value 0)" {
		t.Errorf("required level 0 title = %q", title)
	}
	if !strings.Contains(body, `.consumables-table .dashcell::after { content: "\2014"`) {
		t.Error("rendered CSS dash rule missing for the em-dash cell")
	}
	if got := strings.TrimSpace(zero.Find("td").Eq(1).Text()); got != "37" {
		t.Errorf("iLvl cell = %q, want 37", got)
	}
	if got := strings.TrimSpace(zero.Find("span.id").Text()); got != "#4392" {
		t.Errorf("inline ID = %q, want #4392", got)
	}
	if got := zero.Find("td").Length(); got != 3 {
		t.Errorf("zero-level row cells = %d, want 3", got)
	}
	nonzero := findTableRow(doc, "/items/118")
	if nonzero == nil {
		t.Fatal("required-level-1 row not found")
	}
	if got := strings.TrimSpace(nonzero.Find("td").Eq(2).Text()); got != "1" {
		t.Errorf("required level 1 cell = %q, want 1", got)
	}
}

// findTableRow returns the tbody row whose first link points at href, or nil.
func findTableRow(doc *goquery.Document, href string) *goquery.Selection {
	var found *goquery.Selection
	doc.Find("table tbody tr").EachWithBreak(func(_ int, tr *goquery.Selection) bool {
		if tr.Find(`a[href="` + href + `"]`).Length() == 1 {
			found = tr
			return false
		}
		return true
	})
	return found
}

func TestBrowseDatabaseErrors(t *testing.T) {
	cases := []struct {
		name string
		q    *stubQuerier
	}{
		{name: "build_meta", q: &stubQuerier{metaErr: errors.New("boom")}},
		{name: "options", q: &stubQuerier{optsErr: errors.New("boom")}},
		{name: "browse", q: &stubQuerier{browseErr: errors.New("boom")}},
	}
	for _, tc := range cases {
		router := newTestRouter(tc.q)
		req := httptest.NewRequest(http.MethodGet, "/consumables", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("%s: status = %d, want 500", tc.name, rec.Code)
		}
	}
}

func TestBrowseNoPoolIs503(t *testing.T) {
	// No stub querier and no pool in context.
	h := platform.NewRouterWithPinger(nil, nil, Routes())
	req := httptest.NewRequest(http.MethodGet, "/consumables", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("no-pool status = %d, want 503", rec.Code)
	}
}
