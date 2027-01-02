package itemsets

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func w4bNorm(s string) string { return strings.Join(strings.Fields(s), " ") }

func w4bGet(router http.Handler, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func w4bAssertCleanShell(t *testing.T, body string, doc *goquery.Document) {
	t.Helper()
	if doc.Find("main").Length() != 1 {
		t.Errorf("main landmark count = %d, want exactly 1", doc.Find("main").Length())
	}
	if doc.Find("main#main-content").Closest(".sp").Length() != 1 {
		t.Error("page content must render inside the W1 .sp sheet")
	}
	if doc.Find(".prov-drawer, details.prov-drawer").Length() != 0 {
		t.Error("provenance drawer markup rendered on itemsets page")
	}
	if strings.Contains(body, "prov-drawer") || strings.Contains(body, "PageProvFooter") {
		t.Error("provenance drawer or PageProvFooter markup rendered on itemsets page")
	}
	if strings.Contains(body, "conflict (") {
		t.Error("conflict chip text rendered on itemsets page")
	}
	if strings.Contains(body, "fonts.googleapis") || strings.Contains(body, "fonts.gstatic") {
		t.Error("external font stylesheet link emitted")
	}
	doc.Find("th").Each(func(_ int, s *goquery.Selection) {
		if got := w4bNorm(s.Text()); strings.EqualFold(got, "Source") {
			t.Error("browse/table header must not carry a Source column")
		}
	})
	if doc.Find(".w4b-itemsets").Length() != 1 {
		t.Errorf(".w4b-itemsets wrapper count = %d, want 1", doc.Find(".w4b-itemsets").Length())
	}
	if strings.Count(body, `<script src="/embed/tooltips.js" defer>`) > 1 {
		t.Error("tooltips.js script rendered more than once")
	}
}

func w4bAssertHeaderOrder(t *testing.T, doc *goquery.Document, wantH1 string) {
	t.Helper()
	main := doc.Find("main").First()
	h1 := main.Find("h1")
	if h1.Length() != 1 {
		t.Fatalf("h1 count = %d, want 1", h1.Length())
	}
	if got := w4bNorm(h1.First().Text()); got != wantH1 {
		t.Errorf("h1 text = %q, want %q", got, wantH1)
	}
	if main.Find(".krow").Length() == 0 {
		t.Error("dateline .krow missing")
	}
	if !h1.First().Next().HasClass("krow") {
		t.Errorf("dateline .krow must immediately follow <h1>, got %q", h1.First().Next().Get(0).Data)
	}
	if strings.Contains(main.Find(".krow").First().Text(), "1.60") {
		t.Errorf("build 1.60 string leaked into dateline: %q", main.Find(".krow").First().Text())
	}
	h1Idx, krowIdx, lblIdx := -1, -1, -1
	main.Find("*").Each(func(i int, s *goquery.Selection) {
		if s.Is("h1") && h1Idx == -1 {
			h1Idx = i
		}
		if s.HasClass("krow") && krowIdx == -1 {
			krowIdx = i
		}
		if s.HasClass("lbl") && lblIdx == -1 {
			lblIdx = i
		}
	})
	if h1Idx < 0 || krowIdx < 0 || krowIdx < h1Idx {
		t.Errorf("dateline .krow must come after <h1> in DOM order (h1Idx=%d krowIdx=%d)", h1Idx, krowIdx)
	}
	if lblIdx >= 0 && lblIdx < h1Idx {
		t.Error("uppercase .lbl sits above the h1 (eyebrow ban)")
	}
}

func w4bAssertNoBuildString(t *testing.T, doc *goquery.Document) *goquery.Document {
	t.Helper()
	sel := doc.Find(".w4b-itemsets").First()
	inner, err := sel.Html()
	if err != nil {
		t.Fatalf("read .w4b-itemsets html: %v", err)
	}
	sub := semtest.ParseHTML(t, inner)
	sub.Find("details").Remove()
	txt := sub.Text()
	if strings.Contains(txt, "1.60") {
		t.Errorf("build 1.60 string rendered outside details in .w4b-itemsets: %q", w4bNorm(txt))
	}
	if strings.Contains(txt, "world:") || strings.Contains(txt, "annot:") {
		t.Errorf("raw provenance source token rendered in visible copy: %q", w4bNorm(txt))
	}
	return sub
}

func w4bAssertIconImgs(t *testing.T, doc *goquery.Document) {
	t.Helper()
	doc.Find("img[src]").Each(func(_ int, s *goquery.Selection) {
		src, _ := s.Attr("src")
		if !strings.HasPrefix(src, "/icons/") {
			t.Errorf("img src = %q, want /icons/... path", src)
			return
		}
		if src == "/icons/.png" || src == "/icons/0.png" {
			t.Errorf("img src = %q is not a real icon id", src)
		}
	})
}

func w4bAssertAnchorsResolve(t *testing.T, doc *goquery.Document) {
	t.Helper()
	ids := map[string]bool{}
	doc.Find("[id]").Each(func(_ int, s *goquery.Selection) {
		if id, ok := s.Attr("id"); ok {
			ids[id] = true
		}
	})
	doc.Find(`a[href^="#"]`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if href == "#" {
			t.Error("placeholder href=\"#\" rendered")
			return
		}
		if !ids[strings.TrimPrefix(href, "#")] {
			t.Errorf("in-page anchor %q does not resolve to an element id", href)
		}
	})
}

func TestW4bItemsetsBrowseHouseIndex(t *testing.T) {
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows: []oracle2.ItemSetBrowseRow{
			{ID: "1001", Name: "Duskweave", MemberCount: 2, IconID: int64Ptr(132724), RequiredSkill: int64Ptr(197)},
			{ID: "1002", Name: "No Icon Set", MemberCount: 5},
		},
		total:  2,
		skills: []int64{197},
	}
	rec := w4bGet(newItemsetsTestRouter(q), "/item-sets")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /item-sets status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	w4bAssertCleanShell(t, body, doc)
	w4bAssertHeaderOrder(t, doc, "Item sets")
	w4bAssertNoBuildString(t, doc)
	w4bAssertIconImgs(t, doc)
	w4bAssertAnchorsResolve(t, doc)

	form := doc.Find("form.bfilters.filters")
	if form.Length() != 1 {
		t.Errorf("form.bfilters.filters count = %d, want 1", form.Length())
	}
	if got := form.AttrOr("method", ""); got != "get" {
		t.Errorf("filter form method = %q, want get", got)
	}
	if got := form.AttrOr("hx-target", ""); got != "#browse-results" {
		t.Errorf("filter form hx-target = %q, want #browse-results", got)
	}
	if got := form.AttrOr("hx-swap", ""); got != "outerHTML" {
		t.Errorf("filter form hx-swap = %q, want outerHTML", got)
	}
	if got := doc.Find("#bf-clear-slot").Length(); got != 1 {
		t.Errorf("#bf-clear-slot count = %d, want 1", got)
	}
	if doc.Find("main nav a[href='/']").Length() == 0 && doc.Find("nav a[href='/']").Length() == 0 {
		t.Error("browse page missing a home nav link")
	}
	if doc.Find("main nav.w4b-breadcrumb a[href='/']").Length() == 0 {
		t.Error("browse page missing in-page Home breadcrumb nav")
	}

	table := doc.Find("table.grid")
	if table.Length() != 1 {
		t.Fatalf("table.grid count = %d, want 1", table.Length())
	}
	if !table.HasClass("browse-table") || !table.HasClass("results") {
		t.Errorf("browse table classes = %q, want browse-table + results + grid", table.AttrOr("class", ""))
	}
	var headers []string
	table.Find("thead th").Each(func(_ int, s *goquery.Selection) {
		headers = append(headers, w4bNorm(s.Text()))
	})
	if strings.Join(headers, "|") != "Item set|Pieces|Required skill" {
		t.Errorf("browse table headers = %v, want [Item set Pieces Required skill]", headers)
	}
	rows := table.Find("tbody tr")
	if rows.Length() != 2 {
		t.Fatalf("browse row count = %d, want 2", rows.Length())
	}
	first := rows.Eq(0)
	if first.Find("a[href='/item-sets/1001']").Length() != 1 {
		t.Error("first row missing [Duskweave] record link")
	}
	if got := w4bNorm(first.Find("a[href='/item-sets/1001']").Text()); got != "[Duskweave]" {
		t.Errorf("first row link text = %q, want [Duskweave]", got)
	}
	if first.Find("img[src='/icons/132724.png']").Length() != 1 {
		t.Error("first row missing /icons/132724.png icon image")
	}
	if got := w4bNorm(first.Find("td").Eq(1).Text()); got != "2" {
		t.Errorf("first row Pieces cell = %q, want 2", got)
	}
	second := rows.Eq(1)
	if second.Find("img").Length() != 0 {
		t.Errorf("iconless row renders %d <img> elements, want 0", second.Find("img").Length())
	}
	if second.Find("a[href='/item-sets/1002']").Length() != 1 {
		t.Error("second row missing [No Icon Set] record link")
	}
	if got := w4bNorm(second.Find("td").Eq(2).Text()); got != "–" {
		t.Errorf("second row Required skill cell = %q, want dash", got)
	}
	if got := w4bNorm(doc.Find("p.rmeta").First().Text()); !strings.Contains(got, "Showing 1–2 of 2 results") {
		t.Errorf("count line = %q, want Showing 1–2 of 2 results", got)
	}
}

func TestW4bItemsetsBrowseFilterEmptyState(t *testing.T) {
	q := itemsetsSampleQuerier()
	rec := w4bGet(newItemsetsTestRouter(q), "/item-sets?q=zzzznomatch")
	if rec.Code != http.StatusOK {
		t.Fatalf("filtered GET /item-sets status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	w4bAssertCleanShell(t, body, doc)
	w4bAssertHeaderOrder(t, doc, "Item sets")
	w4bAssertAnchorsResolve(t, doc)

	if got := doc.Find("#browse-results").Length(); got != 1 {
		t.Errorf("#browse-results count = %d, want 1", got)
	}
	if doc.Find("table.grid").Length() != 0 {
		t.Error("filter-empty state should not render the results table")
	}
	note := doc.Find(".empty-note")
	if note.Length() == 0 || w4bNorm(note.First().Text()) == "" {
		t.Fatal("filter-empty state missing a plain-language note")
	}
	clear := doc.Find("form.bfilters #bf-clear-slot a.bf-clear[href='/item-sets']")
	if clear.Length() != 1 || w4bNorm(clear.Text()) != "Clear filters" {
		t.Errorf("filter form clear link = %d (%q), want 1 Clear filters", clear.Length(), clear.Text())
	}
	if doc.Find(".w4b-empty a[href='/item-sets']").Length() == 0 {
		t.Error("filter-empty card missing a Clear filters link to /item-sets")
	}
	if !strings.Contains(w4bNorm(doc.Find("p.rmeta").First().Text()), "0") {
		t.Errorf("filter-empty rmeta = %q, want a 0 count", doc.Find("p.rmeta").First().Text())
	}
}

func TestW4bItemsetsDetailHouseRecord(t *testing.T) {
	q := &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001}, rec: newTestRec()}
	res := newDetailReq(t, "/item-sets/1001", q)
	if res.Code != http.StatusOK {
		t.Fatalf("detail status = %d, want 200 (body: %s)", res.Code, res.Body.String())
	}
	body := res.Body.String()
	doc := semtest.ParseHTML(t, body)

	w4bAssertCleanShell(t, body, doc)
	w4bAssertHeaderOrder(t, doc, "Duskweave")
	w4bAssertNoBuildString(t, doc)
	w4bAssertIconImgs(t, doc)
	w4bAssertAnchorsResolve(t, doc)

	cols := doc.Find("main .cols")
	if cols.Length() != 1 {
		t.Fatalf(".cols count = %d, want 1", cols.Length())
	}
	if cols.Find("div.main").Length() != 1 || cols.Find("aside.margin").Length() != 1 {
		t.Errorf(".cols must hold one div.main and one aside.margin (main=%d margin=%d)", cols.Find("div.main").Length(), cols.Find("aside.margin").Length())
	}
	margin := cols.Find("aside.margin").First()
	if !strings.Contains(margin.Text(), "Quick facts") {
		t.Errorf("margin missing Quick facts label: %q", margin.Text())
	}
	if got := margin.Find(".kv").Length(); got == 0 {
		t.Error("Quick facts margin carries no .kv rows")
	}
	if doc.Find(".map, .mappin").Length() != 0 {
		t.Error("map plate rendered on item-set record without coordinates")
	}
	if got := doc.Find("img[src='/icons/132724.png']").Length(); got != 1 {
		t.Errorf("hero icon /icons/132724.png count = %d, want 1", got)
	}
	if got := strings.Count(body, `<script src="/embed/tooltips.js" defer>`); got != 1 {
		t.Errorf("tooltips.js script tag count = %d, want 1", got)
	}
	members := doc.Find("ul.results li.w4b-member")
	if got := members.Length(); got != 2 {
		t.Fatalf("member rows = %d, want 2", got)
	}
	if got := doc.Find("a[href='/items/10057']").Length(); got != 1 {
		t.Errorf("member link count = %d, want 1", got)
	}
	bonus := doc.Find("table.w4b-bonus-table")
	if bonus.Length() != 1 {
		t.Fatalf("bonus table count = %d, want 1", bonus.Length())
	}
	if got := bonus.Find(`a[href='/spells/500'][data-notthott='spell:500']`).Length(); got != 1 {
		t.Errorf("bonus spell tooltip link count = %d, want 1", got)
	}
	if got := doc.Find("tr[data-field]").Length(); got != 3 {
		t.Errorf("field rows = %d, want 3", got)
	}
	if got := doc.Find("tr[data-field='name'] td").Eq(1).Text(); strings.TrimSpace(got) != "Duskweave" {
		t.Errorf("name field value = %q, want Duskweave", got)
	}
	if got := doc.Find("a.btn[href='/api/v1/item-sets/1001']").Length(); got != 1 {
		t.Errorf("JSON link count = %d, want 1", got)
	}
}

func TestW4bItemsetsClassicDiffBadgesAndSummary(t *testing.T) {
	seedClassicDiffTestData(t)
	rows := []oracle2.ItemSetBrowseRow{
		{ID: "1", Name: "The Gladiator", MemberCount: 5},
		{ID: "1968", Name: "Blessed Plate", MemberCount: 8, IconID: int64Ptr(132724)},
		{ID: "201", Name: "Arcanist Regalia", MemberCount: 8},
	}
	bq := &stubQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 10},
		rows:  rows,
		total: int64(len(rows)),
	}
	rec := w4bGet(newItemsetsTestRouter(bq), "/item-sets")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /item-sets status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	w4bAssertCleanShell(t, body, doc)
	w4bAssertAnchorsResolve(t, doc)

	if got := doc.Find("select[name='set_diff'] option").Length(); got != 4 {
		t.Errorf("set_diff options = %d, want 4", got)
	}
	badges := doc.Find(".set-diff-badge")
	if badges.Length() != 2 {
		t.Fatalf("browse .set-diff-badge count = %d, want 2 (new + changed, none on unchanged)", badges.Length())
	}
	badges.Each(func(_ int, s *goquery.Selection) {
		if got := w4bNorm(s.Text()); got == "" {
			t.Error("classic-diff badge has empty verdict text")
		}
		if got, _ := s.Attr("data-set-diff"); got == "" {
			t.Error("classic-diff badge has empty data-set-diff attribute")
		}
		if got := s.Closest("details").Length(); got != 0 {
			t.Error("classic-diff badge sits inside a closed details drawer")
		}
	})
	if got := doc.Find(".set-diff-badge[data-set-diff='new_in_forever']").Length(); got != 1 {
		t.Errorf("new_in_forever badge count = %d, want 1", got)
	}

	recCopy := newTestRec()
	recCopy.ID = "1968"
	dq := &stubQuerier{meta: bq.meta, rec: recCopy}
	dres := newDetailReq(t, "/item-sets/1968", dq)
	if dres.Code != http.StatusOK {
		t.Fatalf("detail 1968 status = %d, want 200", dres.Code)
	}
	dbody := dres.Body.String()
	ddoc := semtest.ParseHTML(t, dbody)
	w4bAssertCleanShell(t, dbody, ddoc)
	w4bAssertNoBuildString(t, ddoc)
	w4bAssertAnchorsResolve(t, ddoc)

	card := ddoc.Find(".classic-diff-card")
	if card.Length() != 1 {
		t.Fatalf(".classic-diff-card count = %d, want 1", card.Length())
	}
	if card.Closest("details").Length() != 0 {
		t.Error("classic-diff card sits inside a closed details drawer")
	}
	if got := card.AttrOr("data-set-diff-status", ""); got != "new_in_forever" {
		t.Errorf("card data-set-diff-status = %q, want new_in_forever", got)
	}
	dbadge := card.Find(".set-diff-badge")
	if dbadge.Length() != 1 {
		t.Fatalf("detail badge count = %d, want 1", dbadge.Length())
	}
	if got := w4bNorm(dbadge.Text()); got != "New in Forever" {
		t.Errorf("detail badge text = %q, want New in Forever", got)
	}
	if got, _ := dbadge.Attr("data-set-diff"); got != "new_in_forever" {
		t.Errorf("detail badge data-set-diff = %q, want new_in_forever", got)
	}
	summary := card.Find(".set-diff-summary")
	if summary.Length() != 1 || w4bNorm(summary.Text()) == "" {
		t.Errorf(".set-diff-summary = %d (%q), want 1 with verdict text", summary.Length(), summary.Text())
	}
	card.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if href == "" || href == "#" {
			t.Errorf("classic-diff card link has unusable href %q", href)
		}
	})
	if got := ddoc.Find("img[src='/icons/132724.png']").Length(); got != 1 {
		t.Errorf("detail hero icon count = %d, want 1", got)
	}
}

func TestW4bItemsetsNotFoundAndOutOfRangeHouseShell(t *testing.T) {
	q := &stubQuerier{
		meta:   oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:   []oracle2.ItemSetBrowseRow{{ID: "1001", Name: "Duskweave", MemberCount: 2}},
		total:  120,
		skills: []int64{197},
	}

	miss := newDetailReq(t, "/item-sets/999999", q)
	if miss.Code != http.StatusNotFound {
		t.Fatalf("missing detail status = %d, want 404", miss.Code)
	}
	mbody := miss.Body.String()
	mdoc := semtest.ParseHTML(t, mbody)
	w4bAssertCleanShell(t, mbody, mdoc)
	w4bAssertHeaderOrder(t, mdoc, "Item set not available")
	w4bAssertAnchorsResolve(t, mdoc)
	if !strings.Contains(w4bNorm(mdoc.Find("main").Text()), "does not fabricate") {
		t.Error("not-found page missing the honest not-available wording")
	}
	if mdoc.Find("main .lead").Length() != 1 {
		t.Error("not-found page missing the plain-language .lead line")
	}

	oor := w4bGet(newItemsetsTestRouter(q), "/item-sets?page=99999")
	if oor.Code != http.StatusNotFound {
		t.Fatalf("out-of-range status = %d, want 404", oor.Code)
	}
	obody := oor.Body.String()
	odoc := semtest.ParseHTML(t, obody)
	w4bAssertCleanShell(t, obody, odoc)
	w4bAssertHeaderOrder(t, odoc, "Page not available")
	w4bAssertAnchorsResolve(t, odoc)
	if got := odoc.Find("a.link-primary").First().AttrOr("href", ""); got != "/item-sets?page=3" {
		t.Errorf("out-of-range link-primary href = %q, want /item-sets?page=3", got)
	}
	if odoc.Find("nav.pager").Length() != 0 {
		t.Error("unused pager rendered on out-of-range page")
	}
}
