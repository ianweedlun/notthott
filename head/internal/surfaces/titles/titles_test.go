package titles

import (
	"context"
	"errors"
	"fmt"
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
	meta      oracle2.BuildMeta
	titles    []TitleRecord
	stmts     map[string][]oracle2.StatementRow
	metaErr   error
	titlesErr error
	titleErr  error
	stmtsErr  error
}

func (s *stubQuerier) BuildMeta(context.Context) (oracle2.BuildMeta, error) {
	if s.metaErr != nil {
		return oracle2.BuildMeta{}, s.metaErr
	}
	return s.meta, nil
}

func (s *stubQuerier) Titles(context.Context) ([]TitleRecord, error) {
	if s.titlesErr != nil {
		return nil, s.titlesErr
	}
	return s.titles, nil
}

func (s *stubQuerier) Title(_ context.Context, id string) (*TitleRecord, error) {
	if s.titleErr != nil {
		return nil, s.titleErr
	}
	for i := range s.titles {
		if s.titles[i].ID == id {
			rec := s.titles[i]
			return &rec, nil
		}
	}
	return nil, nil
}

func (s *stubQuerier) Statements(_ context.Context, id string) ([]oracle2.StatementRow, error) {
	if s.stmtsErr != nil {
		return nil, s.stmtsErr
	}
	return s.stmts[id], nil
}

func testMeta() oracle2.BuildMeta {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 868731}
}

func fieldRow(id, prop, valueJSON string) oracle2.FieldRow {
	return oracle2.FieldRow{
		Kind:           "title",
		EntityID:       id,
		Property:       prop,
		ValueJSON:      valueJSON,
		Rank:           "normal",
		Layer:          "client",
		Source:         "client:CharTitles." + prop,
		TargetBuild:    "1.60.1.71619",
		StatementCount: 1,
	}
}

func sampleTitles() []TitleRecord {
	out := []TitleRecord{
		{
			ID: "144", Name: "Bloodsail Admiral %s", MaskID: "111",
			Fields: []oracle2.FieldRow{
				fieldRow("144", "mask_id", `111`),
				fieldRow("144", "name", `"Bloodsail Admiral %s"`),
			},
		},
		{
			ID: "1017", Name: "%s of the Magram", MaskID: "1", Flags: 4, FlagsSet: true,
			Fields: []oracle2.FieldRow{
				fieldRow("1017", "flags", `4`),
				fieldRow("1017", "mask_id", `1`),
				fieldRow("1017", "name", `"%s of the Magram"`),
			},
		},
		{
			ID: "1312", Name: "[DNT] Test %s", NameAlt: "DNT Test %s", MaskID: "36",
			Fields: []oracle2.FieldRow{
				fieldRow("1312", "mask_id", `36`),
				fieldRow("1312", "name", `"[DNT] Test %s"`),
				fieldRow("1312", "name_alt", `"DNT Test %s"`),
			},
		},
	}
	for i := 0; i < 38; i++ {
		id := fmt.Sprintf("%d", 2000+i)
		nm := fmt.Sprintf("Rank Title %d %%s", i+1)
		out = append(out, TitleRecord{
			ID: id, Name: nm, MaskID: "2",
			Fields: []oracle2.FieldRow{
				fieldRow(id, "mask_id", `2`),
				fieldRow(id, "name", `"`+nm+`"`),
			},
		})
	}
	return out
}

func doBrowse(t *testing.T, target string, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	return rec
}

func doDetail(t *testing.T, target string, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	router := chi.NewRouter()
	router.Get("/titles/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func visibleMainText(t *testing.T, body string) string {
	t.Helper()
	doc := semtest.ParseHTML(t, body)
	doc.Find("script, style, noscript, template, details, svg").Remove()
	return doc.Find("main").Text()
}

func TestRoutesRegistersBrowseAndDetail(t *testing.T) {
	routes := Routes()
	if len(routes) != 2 || routes[0].Pattern != "/titles" || routes[1].Pattern != "/titles/{id}" {
		t.Fatalf("unexpected routes: %+v", routes)
	}
	for _, rt := range routes {
		if rt.Method != http.MethodGet {
			t.Errorf("route %s method = %s", rt.Pattern, rt.Method)
		}
		if strings.HasPrefix(rt.Pattern, "/api/") {
			t.Errorf("no API routes allowed, got %s", rt.Pattern)
		}
	}
}

func TestBrowseRenders41TitlesWithPercentPlaceholder(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), titles: sampleTitles()}
	if len(q.titles) != 41 {
		t.Fatalf("fixture has %d titles, want 41", len(q.titles))
	}
	rec := doBrowse(t, "/titles", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /titles status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>Titles — Notthott</title>") {
		t.Error("browse page missing <title>Titles — Notthott</title>")
	}
	doc := semtest.ParseHTML(t, body)
	if h1 := strings.TrimSpace(doc.Find("h1").Text()); h1 != "Titles" {
		t.Errorf("h1 = %q, want Titles", h1)
	}
	if rows := doc.Find("tr.title-row").Length(); rows != 41 {
		t.Fatalf("title row count = %d, want 41", rows)
	}
	if !strings.Contains(body, "41 titles from the client CharTitles table") {
		t.Error("missing honest total line")
	}
	if got := strings.Count(body, `<script src="/embed/tooltips.js" defer></script>`); got != 1 {
		t.Errorf("tooltips script count = %d, want 1", got)
	}
	link := doc.Find("tr.title-row[data-title-id='144'] a[href='/titles/144']")
	if link.Length() != 1 {
		t.Fatal("title 144 link not found")
	}
	if v, _ := link.Attr("data-notthott"); v != "title:144" {
		t.Errorf("title 144 data-notthott = %q, want title:144 on index link", v)
	}
	if text := strings.TrimSpace(link.Text()); text != "[Bloodsail Admiral]" {
		t.Errorf("title 144 link text = %q, want [Bloodsail Admiral]", text)
	}
	if code := link.Find("code"); code.Length() != 0 {
		t.Errorf("title 144 link must not contain a raw %%s code span; count=%d", code.Length())
	}
	if got := doc.Find("tr.title-row code").Length(); got != 0 {
		t.Errorf("raw %%s code spans in title rows = %d, want 0 (clean labels outside details)", got)
	}
	// The second placeholder position renders clean too: "[of the Magram]".
	link2 := doc.Find("tr.title-row[data-title-id='1017'] a[href='/titles/1017']")
	if text := strings.TrimSpace(link2.Text()); text != "[of the Magram]" {
		t.Errorf("title 1017 link text = %q, want [of the Magram]", text)
	}
	// Raw client strings live verbatim inside the closed "Raw game title strings" drawer.
	var rawDrawer *goquery.Selection
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(s.ChildrenFiltered("summary").Text(), "Raw game title strings") {
			rawDrawer = s
		}
	})
	if rawDrawer == nil {
		t.Fatal("Raw game title strings drawer not found")
	}
	if rawDrawer.Find("li[data-raw-title-id]").Length() != 41 {
		t.Errorf("raw title list items = %d, want 41", rawDrawer.Find("li[data-raw-title-id]").Length())
	}
	for _, raw := range []string{"Bloodsail Admiral %s", "%s of the Magram", "[DNT] Test %s", "Rank Title 1 %s"} {
		if !strings.Contains(rawDrawer.Text(), raw) {
			t.Errorf("raw title drawer missing %q", raw)
		}
	}
	// Every row link stays identical (41 links, same sequence) and the raw HTML
	// keeps the original %s strings only inside <details>.
	if got := doc.Find(`tr.title-row a[href^='/titles/']`).Length(); got != 41 {
		t.Errorf("title row link count = %d, want 41", got)
	}
	// 5-style honest gap: no quest links exist anywhere because no linkage is held.
	if strings.Contains(body, "/quests/") || strings.Contains(body, `data-notthott="quest:`) {
		t.Error("titles page must not fabricate quest links (no linkage is held)")
	}
	if got := doc.Find("tr.title-row .how-earn").Length(); got != 0 {
		t.Errorf("per-row how-to-earn cells = %d, want 0 (stated once in the notes drawer)", got)
	}
	if !strings.Contains(body, "How to earn: not recorded") {
		t.Error("missing honest how-to-earn gap text")
	}
	if !strings.Contains(body, "Client build 1.60.1.71619") {
		t.Error("build string missing from the notes drawer")
	}
	// Clean aligned table: Title | ID headers, 2 cells per row.
	if got := doc.Find("table thead th").Length(); got != 2 {
		t.Errorf("index table headers = %d, want 2 (Title, ID)", got)
	}
	if got := strings.TrimSpace(doc.Find("table thead th").Eq(0).Text()); got != "Title" {
		t.Errorf("first column header = %q, want Title", got)
	}
	if got := strings.TrimSpace(doc.Find("table thead th").Eq(1).Text()); got != "ID" {
		t.Errorf("second column header = %q, want ID", got)
	}
	if got := doc.Find("tr.title-row").First().Find("td").Length(); got != 2 {
		t.Errorf("title row cells = %d, want 2", got)
	}
	// Outside-details surface: no build/caveat strings, no raw %s token, no
	// internal "held" vocabulary, and a calmer word count.
	visible := visibleMainText(t, body)
	for _, banned := range []string{"1.60.", "annot:", "world:", "Data from", "%s", "held"} {
		if strings.Contains(visible, banned) {
			t.Errorf("visible main text contains %q", banned)
		}
	}
	if strings.Contains(visible, "How to earn: not recorded") {
		t.Error("how-to-earn literal repeated outside details")
	}
	if n := len(strings.Fields(visible)); n > 280 {
		t.Errorf("visible words outside details = %d, want <= 280", n)
	}
	// Filtering by name works over held name/name_alt.
	rec = doBrowse(t, "/titles?q=magram", q)
	doc = semtest.ParseHTML(t, rec.Body.String())
	if rows := doc.Find("tr.title-row").Length(); rows != 1 {
		t.Errorf("q=magram rows = %d, want 1", rows)
	}
	if !strings.Contains(rec.Body.String(), "How-to-earn is not recorded") {
		t.Error("missing page-level how-to-earn disclosure")
	}
	if visible := visibleMainText(t, body); strings.Contains(visible, "_") {
		t.Errorf("visible main text contains underscore: %q", visible[:minInt(len(visible), 120)])
	}
}

func TestBrowseParamsAndEmpty(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), titles: sampleTitles()}
	rec := doBrowse(t, "/titles?q=zzzznomatch", q)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "No titles match these filters.") {
		t.Errorf("filtered empty state wrong: code=%d", rec.Code)
	}
	for _, target := range []string{"/titles?page=abc", "/titles?page=0", "/titles?page=-1"} {
		rec = doBrowse(t, target, q)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", target, rec.Code)
		}
	}
	rec = doBrowse(t, "/titles?page=2", q)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("/titles?page=2 status = %d, want 404 (only one page of 41)", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Out of range") || strings.Contains(rec.Body.String(), "li.title-row") {
		t.Error("out-of-range page is not honest")
	}
	rec = doBrowse(t, "/titles", &stubQuerier{meta: testMeta()})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "No titles are recorded for this build.") {
		t.Errorf("empty-store state wrong: code=%d", rec.Code)
	}
}

func TestDetailRendersStatementsAndDrawers(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), titles: sampleTitles()}
	q.stmts = map[string][]oracle2.StatementRow{
		"1017": {{
			GUID: "title:1017:flags:1", Kind: "title", EntityID: "1017", Property: "flags",
			ValueJSON: `4`, Rank: "normal", Layer: "client",
			Source: "client:CharTitles.Flags", TargetBuild: "1.60.1.71619",
		}},
	}
	rec := doDetail(t, "/titles/1017", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /titles/1017 status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>of the Magram — Notthott</title>") {
		t.Errorf("detail title missing; body head: %s", body[:minInt(len(body), 300)])
	}
	doc := semtest.ParseHTML(t, body)
	if h1 := strings.TrimSpace(doc.Find("h1").Text()); h1 != "of the Magram" {
		t.Errorf("h1 = %q, want of the Magram", h1)
	}
	if h1code := doc.Find("h1 code"); h1code.Length() != 0 {
		t.Errorf("h1 raw %%s code span count=%d, want 0 (clean display label)", h1code.Length())
	}
	// The raw "%s" string stays verbatim inside the field provenance drawer.
	if drawerText := doc.Find("footer").Text(); !strings.Contains(drawerText, "%s of the Magram") {
		t.Errorf("raw %%s title string missing from the provenance drawer")
	}
	if vis := visibleMainText(t, body); strings.Contains(vis, "%s") {
		t.Errorf("detail visible main text (outside details) contains raw %%s: %q", vis)
	}
	rows := doc.Find("tr[data-field]")
	if rows.Length() != 3 {
		t.Fatalf("detail statement rows = %d, want 3", rows.Length())
	}
	seen := map[string]bool{}
	rows.Each(func(_ int, s *goquery.Selection) {
		prop, _ := s.Attr("data-field")
		seen[prop] = true
		label := strings.TrimSpace(s.Find("td").Eq(0).Text())
		if label == "" || strings.Contains(label, "_") {
			t.Errorf("property %s label = %q", prop, label)
		}
		if doc.Find("footer div[data-field='" + prop + "']").Length() != 1 {
			t.Errorf("property %s missing provenance drawer", prop)
		}
	})
	for _, want := range []string{"name", "mask_id", "flags"} {
		if !seen[want] {
			t.Errorf("missing field row %q", want)
		}
	}
	flagsRow := doc.Find("tr[data-field='flags']")
	if val := strings.TrimSpace(flagsRow.Find("td").Eq(1).Text()); val != "Earned/lost chat message suppressed" {
		t.Errorf("flags value = %q", val)
	}
	if raw := strings.TrimSpace(doc.Find("footer div[data-field='flags'] code").First().Text()); raw != "4" {
		t.Errorf("flags drawer raw = %q, want 4", raw)
	}
	if !strings.Contains(body, "How to earn") || !strings.Contains(body, "no quest, achievement or unlock column") {
		t.Error("detail missing honest how-to-earn gap section")
	}
	// The build string stays in raw HTML inside details, never visible outside it.
	if visible := visibleMainText(t, body); strings.Contains(visible, "1.60.") {
		t.Errorf("detail visible text contains build string: %q", visible)
	}
	if !strings.Contains(body, "Build 1.60.1.71619") {
		t.Error("detail missing build string inside the how-to-earn details drawer")
	}
	if strings.Contains(body, "/quests/") || strings.Contains(body, `data-notthott="quest:`) {
		t.Error("detail must not fabricate a quest link")
	}
	if visible := visibleMainText(t, body); strings.Contains(visible, "_") {
		t.Errorf("visible main text contains underscore: %q", visible[:minInt(len(visible), 120)])
	}
	if strings.Count(body, `<script src="/embed/tooltips.js" defer></script>`) != 1 {
		t.Error("detail page must load tooltips script exactly once")
	}
}

func TestDetailNameAltAndNotFound(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), titles: sampleTitles()}
	rec := doDetail(t, "/titles/1312", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /titles/1312 status = %d", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if rows := doc.Find("tr[data-field]").Length(); rows != 3 {
		t.Errorf("title 1312 statement rows = %d, want 3", rows)
	}
	alt := doc.Find("tr[data-field='name_alt']")
	if alt.Length() != 1 {
		t.Fatal("title 1312 missing alternate-name row")
	}
	if val := strings.TrimSpace(alt.Find("td").Eq(1).Text()); val != "DNT Test" {
		t.Errorf("name_alt value = %q, want DNT Test", val)
	}
	if valCell := alt.Find("td").Eq(1); valCell.Find("code").Length() != 0 {
		h, _ := valCell.Html()
		t.Errorf("name_alt display label must not be a raw code span; html=%s", h)
	}
	if drawerText := doc.Find("footer").Text(); !strings.Contains(drawerText, "DNT Test %s") {
		t.Errorf("name_alt raw %%s string missing from the provenance drawer")
	}

	rec = doDetail(t, "/titles/99999", q)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /titles/99999 status = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Title not available") {
		t.Error("404 page is not the honest not-found page")
	}
	rec = doDetail(t, "/titles/abc", q)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET /titles/abc status = %d, want 400", rec.Code)
	}
}

func TestCleanTitleDisplay(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"Bloodsail Admiral %s", "Bloodsail Admiral"},
		{"%s of the Magram", "of the Magram"},
		{"%s the Alchemist", "the Alchemist"},
		{"Private %s", "Private"},
		{"[DNT] Test %s", "[DNT] Test"},
		{"%s, the Great", "the Great"},
		{"  Knight   %s   ", "Knight"},
		{"", notAvailableName},
		{"%s", notAvailableName},
	}
	for _, tc := range cases {
		if got := cleanTitleDisplay(tc.raw); got != tc.want {
			t.Errorf("cleanTitleDisplay(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestDatabaseErrorsAndNoPool(t *testing.T) {
	rec := doBrowse(t, "/titles", &stubQuerier{metaErr: errors.New("boom")})
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("meta error status = %d", rec.Code)
	}
	rec = doBrowse(t, "/titles", &stubQuerier{meta: testMeta(), titlesErr: errors.New("boom")})
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("titles error status = %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/titles", nil)
	w := httptest.NewRecorder()
	handleBrowse(w, req)
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("no-pool status = %d, want 503", w.Code)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
