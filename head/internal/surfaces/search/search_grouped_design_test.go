package search

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// S2 Variant C (owner-locked) design-lock tests for /search: kind quick-tabs,
// grouped-by-kind default sections, Ranked list toggle, progressive
// enhancement, spell icon enrichment (HTML-only, batched) and the Ask strip.

func renderSearchResultsHTML(t *testing.T, vm SearchViewModel) string {
	t.Helper()
	var buf bytes.Buffer
	if err := SearchResults(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("SearchResults.Render: %v", err)
	}
	return buf.String()
}

func renderSearchPageHTML(t *testing.T, metaTitle string, vm SearchViewModel) string {
	t.Helper()
	var buf strings.Builder
	if err := SearchPage(render.PageMeta{Title: metaTitle}, vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("SearchPage.Render: %v", err)
	}
	return buf.String()
}

func parseSearchDoc(t *testing.T, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	return doc
}

func TestSearchKindQuickTabsLinksOutsideForm(t *testing.T) {
	q5 := 5
	vm := SearchViewModel{
		Query:      "frost bolt",
		LiveKinds:  []string{"item", "spell", "quest", "npc", "object", "zone", "faction"},
		KindFilter: "spell",
		Hits: []oracle2.SearchHit{
			{Kind: "spell", ID: "116", Name: "Frostbolt", Href: "/spells/116"},
			{Kind: "item", ID: "19019", Name: "Thunderfury", Quality: &q5, Href: "/items/19019"},
		},
	}
	html := renderSearchPageHTML(t, "Search", vm)
	doc := parseSearchDoc(t, html)

	if doc.Find("form nav.kind-tabs").Length() != 0 || doc.Find("form .ktab").Length() != 0 {
		t.Fatal("kind quick-tabs must live OUTSIDE <form> so select[name=kind] options stay intact")
	}
	tabs := doc.Find("nav.kind-tabs a.ktab")
	if tabs.Length() != 7 {
		t.Fatalf("kind quick-tab count = %d, want 7 (All + 6 live quick kinds)", tabs.Length())
	}
	var gotLabels, gotHrefs []string
	tabs.Each(func(_ int, s *goquery.Selection) {
		gotLabels = append(gotLabels, strings.TrimSpace(s.Text()))
		href, _ := s.Attr("href")
		gotHrefs = append(gotHrefs, href)
	})
	wantLabels := []string{"All", "Items", "Spells", "Quests", "NPCs", "Objects", "Zones"}
	if strings.Join(gotLabels, "|") != strings.Join(wantLabels, "|") {
		t.Fatalf("quick-tab labels = %v, want %v", gotLabels, wantLabels)
	}
	wantHrefs := []string{
		"/search?q=frost+bolt",
		"/search?q=frost+bolt&kind=item",
		"/search?q=frost+bolt&kind=spell",
		"/search?q=frost+bolt&kind=quest",
		"/search?q=frost+bolt&kind=npc",
		"/search?q=frost+bolt&kind=object",
		"/search?q=frost+bolt&kind=zone",
	}
	if strings.Join(gotHrefs, "|") != strings.Join(wantHrefs, "|") {
		t.Fatalf("quick-tab hrefs = %v, want %v", gotHrefs, wantHrefs)
	}
	// faction is live but not one of the seven locked quick tabs.
	if doc.Find(`nav.kind-tabs a[href*="kind=faction"]`).Length() != 0 {
		t.Fatal("faction must not be a quick-tab")
	}
	if doc.Find(`a[href="#"]`).Length() != 0 {
		t.Fatal("no dead href=\"#\" anchors allowed")
	}
	if doc.Find("nav.kind-tabs a.ktab.on").Length() != 1 {
		t.Fatalf("active quick-tab count = %d, want 1", doc.Find("nav.kind-tabs a.ktab.on").Length())
	}
	active := doc.Find("nav.kind-tabs a.ktab.on").First()
	if href, _ := active.Attr("href"); href != "/search?q=frost+bolt&kind=spell" {
		t.Fatalf("active tab href = %q, want spell filter link", href)
	}
	// Active tab style: mint text + 2px mint bottom border in scoped CSS.
	for _, want := range []string{
		".search-page .ktab.on { color: #5eb98a; border-bottom-color: #5eb98a; }",
		".search-page .ktab { display: inline-flex;",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("CSS missing %q", want)
		}
	}
	// The select still carries every live kind option with raw values.
	tabs.Remove()
	var optionVals []string
	doc.Find(`select[name="kind"] option`).Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("value")
		optionVals = append(optionVals, v)
	})
	wantOpts := []string{"", "item", "spell", "quest", "npc", "object", "zone", "faction"}
	if strings.Join(optionVals, "|") != strings.Join(wantOpts, "|") {
		t.Fatalf("select option values = %v, want raw values %v", optionVals, wantOpts)
	}
}

func TestSearchQuickTabsOnlySupportedKinds(t *testing.T) {
	vm := SearchViewModel{Query: "x", LiveKinds: []string{"item", "quest"}}
	doc := parseSearchDoc(t, renderSearchPageHTML(t, "Search", vm))
	var labels []string
	doc.Find("nav.kind-tabs a.ktab").Each(func(_ int, s *goquery.Selection) {
		labels = append(labels, strings.TrimSpace(s.Text()))
	})
	if got, want := strings.Join(labels, "|"), "All|Items|Quests"; got != want {
		t.Fatalf("tabs = %q, want %q (only handler-supported kinds)", got, want)
	}
}

func TestSearchQuickTabCountBadgesOnlyUncappedExactTotals(t *testing.T) {
	// Uncapped complete set (counts below the 50 cap): badges appear.
	vm := SearchViewModel{
		Query:     "hogger",
		Limit:     50,
		LiveKinds: []string{"item", "spell", "quest", "npc", "object", "zone"},
		KindCounts: map[string]int{
			"npc": 3, "item": 1, "spell": 7, "quest": 1,
		},
	}
	doc := parseSearchDoc(t, renderSearchPageHTML(t, "Search", vm))
	badge := func(sel string) string {
		return strings.TrimSpace(doc.Find("nav.kind-tabs a" + sel + " .cnt").Text())
	}
	if got := badge(`[href$="kind=npc"]`); got != "3" {
		t.Errorf("NPCs badge = %q, want 3", got)
	}
	if got := badge(`[href$="kind=spell"]`); got != "7" {
		t.Errorf("Spells badge = %q, want 7", got)
	}
	if got := badge(`[href$="kind=zone"]`); got != "" {
		t.Errorf("Zones badge = %q, want none for zero/missing count", got)
	}
	if got := badge(`[href="/search?q=hogger"]`); got != "" {
		t.Errorf("All tab badge = %q, want none", got)
	}

	// Capped page (KindCounts nil): NEVER render a page-cap number as a count.
	capped := SearchViewModel{
		Query:     "frostbolt",
		Limit:     50,
		LiveKinds: []string{"item", "spell", "quest", "npc", "object", "zone"},
	}
	doc2 := parseSearchDoc(t, renderSearchPageHTML(t, "Search", capped))
	if got := doc2.Find("nav.kind-tabs .cnt").Length(); got != 0 {
		t.Fatalf("capped page rendered %d count badges, want 0 (never print a page cap as exact count)", got)
	}
	if strings.Contains(doc2.Find("nav.kind-tabs").Text(), "50") {
		t.Fatal("capped page printed the 50 page cap inside kind tabs")
	}

	// A count equal to the page cap is not an uncapped exact total.
	atCap := SearchViewModel{
		Query:      "frostbolt",
		Limit:      50,
		LiveKinds:  []string{"item", "spell"},
		KindCounts: map[string]int{"spell": 50, "item": 4},
	}
	doc3 := parseSearchDoc(t, renderSearchPageHTML(t, "Search", atCap))
	if got := strings.TrimSpace(doc3.Find(`nav.kind-tabs a[href$="kind=spell"] .cnt`).Text()); got != "" {
		t.Errorf("count == pageCap rendered badge %q; must be hidden", got)
	}
	if got := strings.TrimSpace(doc3.Find(`nav.kind-tabs a[href$="kind=item"] .cnt`).Text()); got != "4" {
		t.Errorf("uncapped item badge = %q, want 4", got)
	}
}

func TestSearchResultsHeaderToggleAndProgressiveEnhancement(t *testing.T) {
	q4 := 4
	hits := []oracle2.SearchHit{
		{Kind: "spell", ID: "116", Name: "Frostbolt", Href: "/spells/116"},
		{Kind: "item", ID: "3090", Name: "Tome of Frostbolt", Quality: &q4, Href: "/items/3090"},
		{Kind: "spell", ID: "205", Name: "Frostbolt", Href: "/spells/205"},
		{Kind: "npc", ID: "448", Name: "Hogger", Href: "/npcs/448"},
	}
	vm := SearchViewModel{
		Query:      "frostbolt",
		Limit:      50,
		Hits:       hits,
		SpellRanks: map[string]string{"116": "Rank 1", "205": "Rank 2"},
	}
	html := renderSearchResultsHTML(t, vm)
	doc := parseSearchDoc(t, html)

	// Results header keeps the count line.
	rmeta := doc.Find("p.rmeta").First().Text()
	if !strings.Contains(rmeta, "Showing 4 results for") || !strings.Contains(rmeta, "frostbolt") {
		t.Fatalf("rmeta = %q, want Showing 4 results for frostbolt", rmeta)
	}
	// Segmented toggle: real <button type="button">, not href="#".
	groupedBtn := doc.Find(`.view-tog button[type="button"][data-view="grouped"]`)
	rankedBtn := doc.Find(`.view-tog button[type="button"][data-view="ranked"]`)
	if groupedBtn.Length() != 1 || rankedBtn.Length() != 1 {
		t.Fatalf("toggle buttons: grouped=%d ranked=%d, want 1 each", groupedBtn.Length(), rankedBtn.Length())
	}
	if got, _ := groupedBtn.Attr("aria-pressed"); got != "true" {
		t.Errorf("Grouped by kind aria-pressed = %q, want true", got)
	}
	if got, _ := rankedBtn.Attr("aria-pressed"); got != "false" {
		t.Errorf("Ranked list aria-pressed = %q, want false", got)
	}
	if got := strings.TrimSpace(groupedBtn.Text()); got != "Grouped by kind" {
		t.Errorf("grouped button label = %q", got)
	}
	if got := strings.TrimSpace(rankedBtn.Text()); got != "Ranked list" {
		t.Errorf("ranked button label = %q", got)
	}
	if doc.Find(`a[href="#"]`).Length() != 0 {
		t.Fatal("no dead href=\"#\" anchors allowed")
	}

	// Progressive enhancement: server renders BOTH views; CSS hides the
	// Ranked block only under .js-grouped-on (and grouped under .js-ranked-on).
	if doc.Find(".search-root .search-grouped").Length() != 1 {
		t.Fatal("server must render the Grouped sections by default")
	}
	if doc.Find(".search-root .search-ranked table.search-results").Length() != 1 {
		t.Fatal("server must render the Ranked flat block (visible with JS off)")
	}
	for _, want := range []string{
		".search-page .search-root.js-grouped-on .search-ranked { display: none; }",
		".search-page .search-root.js-ranked-on .search-grouped { display: none; }",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("CSS missing progressive-enhancement rule %q", want)
		}
	}
	if strings.Contains(html, "<script") {
		t.Fatal("SearchResults partial (HTMX target) must contain 0 script tags")
	}

	// Groups follow first appearance in ranked rows: spell, item, npc.
	var kinds []string
	doc.Find(".search-grouped section.gsec").Each(func(_ int, s *goquery.Selection) {
		k, _ := s.Attr("data-kind")
		kinds = append(kinds, k)
	})
	if got, want := strings.Join(kinds, "|"), "spell|item|npc"; got != want {
		t.Fatalf("group order = %q, want first-appearance order %q", got, want)
	}
	var headings []string
	doc.Find(".search-grouped section.gsec h2").Each(func(_ int, s *goquery.Selection) {
		cnt := s.Find(".gcnt").Text()
		headings = append(headings, strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s.Text()), strings.TrimSpace(cnt))))
	})
	if got, want := strings.Join(headings, "|"), "Spells|Items|NPCs"; got != want {
		t.Fatalf("group headings = %q, want %q (NPC special-cased to NPCs)", got, want)
	}
	if strings.Contains(html, "NPC`s") {
		t.Fatal("never render NPC`s")
	}

	// Spell group keeps ranked order after grouping (116 then 205).
	var spellIDs []string
	doc.Find(`section.gsec[data-kind="spell"] a.s-name`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		spellIDs = append(spellIDs, href)
	})
	if got, want := strings.Join(spellIDs, "|"), "/spells/116|/spells/205"; got != want {
		t.Fatalf("spell group order = %q, want ranked order %q", got, want)
	}
	// Group header count matches rendered rows.
	doc.Find(".search-grouped section.gsec").Each(func(_ int, s *goquery.Selection) {
		rows := s.Find("tbody tr").Length()
		cnt := strings.TrimSpace(s.Find(".gcnt").Text())
		if want := strings.TrimSpace(strings.Replace(cnt, "shown", "", 1)); want != itoa(rows) {
			kind, _ := s.Attr("data-kind")
			t.Errorf("group %s count text = %q disagrees with %d rendered rows", kind, cnt, rows)
		}
		if !strings.HasSuffix(cnt, " shown") {
			t.Errorf("group count text = %q, want '<N> shown'", cnt)
		}
	})
	// Ranked table order matches the ranked hit order exactly.
	var rankedHrefs []string
	doc.Find("table.search-results tbody tr .search-record-row a[data-href]").Each(func(_ int, s *goquery.Selection) {
		h, _ := s.Attr("data-href")
		rankedHrefs = append(rankedHrefs, h)
	})
	if got, want := strings.Join(rankedHrefs, "|"), "/spells/116|/items/3090|/spells/205|/npcs/448"; got != want {
		t.Fatalf("ranked table order = %q, want %q", got, want)
	}
	// Ranked table headers.
	var ths []string
	doc.Find("table.search-results thead th").Each(func(_ int, s *goquery.Selection) {
		ths = append(ths, strings.TrimSpace(s.Text()))
	})
	if got, want := strings.Join(ths, "|"), "Result|Kind|ID"; got != want {
		t.Fatalf("ranked table headers = %q, want %q", got, want)
	}
	if doc.Find("table.search-results thead th.col-id").Length() != 1 || doc.Find("table.search-results tbody td.col-id").Length() != 4 {
		t.Fatal("ranked table must keep the ID column cells (th + one per row) in the DOM")
	}
}

func TestSearchGroupedPreviewCapAndViewAllLinks(t *testing.T) {
	var hits []oracle2.SearchHit
	for i := 0; i < 10; i++ {
		hits = append(hits, oracle2.SearchHit{
			Kind: "spell", ID: itoa(1000 + i), Name: "Frostbolt", Href: "/spells/" + itoa(1000+i),
		})
	}
	hits = append(hits, oracle2.SearchHit{Kind: "quest", ID: "54", Name: "Report to Goldshire", Href: "/quests/54"})
	vm := SearchViewModel{Query: "frost bolt", Hits: hits}
	html := renderSearchResultsHTML(t, vm)
	doc := parseSearchDoc(t, html)

	if got := doc.Find(`section.gsec[data-kind="spell"] tbody tr`).Length(); got != 8 {
		t.Fatalf("spell preview rows = %d, want 8 (preview cap)", got)
	}
	if got := strings.TrimSpace(doc.Find(`section.gsec[data-kind="spell"] .gcnt`).Text()); got != "8 shown" {
		t.Fatalf("spell count text = %q, want 8 shown", got)
	}
	if got := doc.Find(`section.gsec[data-kind="quest"] tbody tr`).Length(); got != 1 {
		t.Fatalf("quest preview rows = %d, want 1", got)
	}
	if got := strings.TrimSpace(doc.Find(`section.gsec[data-kind="quest"] .gcnt`).Text()); got != "1 shown" {
		t.Fatalf("quest count text = %q, want 1 shown", got)
	}
	// View all links cover the rest and URL-encode the query.
	if got, _ := doc.Find(`section.gsec[data-kind="spell"] a.gva`).Attr("href"); got != "/search?q=frost+bolt&kind=spell" {
		t.Fatalf("spell View all href = %q", got)
	}
	if got := strings.TrimSpace(doc.Find(`section.gsec[data-kind="spell"] a.gva`).Text()); got != "View all spell" {
		t.Fatalf("spell View all text = %q", got)
	}
	if got, _ := doc.Find(`section.gsec[data-kind="quest"] a.gva`).Attr("href"); got != "/search?q=frost+bolt&kind=quest" {
		t.Fatalf("quest View all href = %q", got)
	}
	if len(hits)-8 > 0 && doc.Find(`section.gsec[data-kind="spell"] a.gva`).Length() != 1 {
		t.Fatal("preview-capped group must carry a View all link")
	}
}

func TestSearchGroupedRowsIconsTooltipsAndAskStrip(t *testing.T) {
	q4 := 4
	vm := SearchViewModel{
		Query: "hogger",
		Hits: []oracle2.SearchHit{
			{Kind: "npc", ID: "448", Name: "Hogger", Href: "/npcs/448"},
			{Kind: "item", ID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker", Quality: &q4, IconID: 135349, Href: "/items/19019"},
			{Kind: "spell", ID: "116", Name: "Frostbolt", IconID: 135846, Href: "/spells/116"},
			{Kind: "zone", ID: "1519", Name: "Stormwind City", Href: "/zones/1519"},
			{Kind: "object", ID: "1732", Name: "Stormwind Mailbox", Href: "/objects/1732"},
			{Kind: "quest", ID: "54", Name: "Report to Goldshire", Href: "/quests/54"},
		},
		SpellRanks: map[string]string{"116": "Rank 1"},
	}
	html := renderSearchResultsHTML(t, vm)
	doc := parseSearchDoc(t, html)

	// 22px icon tiles: real image when icon_id held, neutral tile placeholder otherwise.
	if doc.Find(`.search-grouped .s-ic`).Length() != 6 {
		t.Fatalf("grouped icon tiles = %d, want 6", doc.Find(".search-grouped .s-ic").Length())
	}
	if got := doc.Find(`.search-grouped img[src="/icons/135349.png"]`).Length(); got != 1 {
		t.Fatalf("item icon img = %d, want 1", got)
	}
	if got := doc.Find(`.search-grouped img[src="/icons/135846.png"]`).Length(); got != 1 {
		t.Fatalf("spell icon img = %d, want 1", got)
	}
	if doc.Find(`.search-grouped .s-ic[style*="width:22px"][style*="height:22px"]`).Length() != 6 {
		t.Fatal("every grouped icon tile must be 22px")
	}
	if strings.Contains(doc.Find(".search-grouped").Text(), "? no icon") {
		t.Fatal("placeholder icon must not render '? no icon' text")
	}
	// data-notthott only on the five supported tooltip kinds; never on zone.
	for _, sel := range []struct {
		href string
		spec string
	}{
		{"/items/19019", "item:19019"},
		{"/spells/116", "spell:116"},
		{"/quests/54", "quest:54"},
		{"/npcs/448", "npc:448"},
		{"/objects/1732", "object:1732"},
	} {
		a := doc.Find(".search-grouped a[href='" + sel.href + "']")
		if a.Length() != 1 {
			t.Errorf("grouped link %s count=%d, want 1", sel.href, a.Length())
			continue
		}
		if got, _ := a.Attr("data-notthott"); got != sel.spec {
			t.Errorf("grouped link %s data-notthott=%q, want %q", sel.href, got, sel.spec)
		}
	}
	if a := doc.Find(".search-grouped a[href='/zones/1519']"); a.Length() != 1 {
		t.Error("grouped zone link missing")
	} else if _, has := a.Attr("data-notthott"); has {
		t.Error("zone link must NOT carry data-notthott")
	}
	// Bracketed record names stay intact.
	if a := doc.Find(".search-grouped a[href='/items/19019']"); strings.TrimSpace(a.Text()) != "[Thunderfury, Blessed Blade of the Windseeker]" {
		t.Errorf("item link text = %q", strings.TrimSpace(a.Text()))
	}
	// Muted rank subtext present at >=12px token.
	if got := strings.TrimSpace(doc.Find(`section.gsec[data-kind="spell"] .s-sub`).Text()); got != "Rank 1" {
		t.Errorf("spell rank subtext = %q, want Rank 1", got)
	}
	if !strings.Contains(html, ".search-page .s-sub { font-size: 12px;") {
		t.Error("subtext CSS must keep the 12px floor")
	}
	// Bottom Ask strip links to a real /ask question for the query.
	ask := doc.Find(".ask-strip a.ask-link")
	if ask.Length() != 1 {
		t.Fatalf("ask strip link count = %d, want 1", ask.Length())
	}
	if got, _ := ask.Attr("href"); got != "/ask?q=hogger" {
		t.Fatalf("ask strip href = %q, want /ask?q=hogger", got)
	}
}

func TestSearchAskStripEncodesQueryAndHiddenWhenEmpty(t *testing.T) {
	vm := SearchViewModel{Query: "who teaches frostbolt?"}
	doc := parseSearchDoc(t, renderSearchResultsHTML(t, vm))
	if got, _ := doc.Find(".ask-strip a.ask-link").Attr("href"); got != "/ask?q=who+teaches+frostbolt%3F" {
		t.Fatalf("ask href = %q", got)
	}
	empty := parseSearchDoc(t, renderSearchResultsHTML(t, SearchViewModel{}))
	if empty.Find(".ask-strip").Length() != 0 {
		t.Fatal("empty query must not render the Ask strip")
	}
}

// recordingIconQuerier wraps mockQuerier with the optional spellIconQuerier
// capability so the handler HTML-only enrichment can be asserted.
type recordingIconQuerier struct {
	mockQuerier
	icons map[string]int64
	err   error
	calls int
	ids   []string
}

func (m *recordingIconQuerier) SpellIconIDs(_ context.Context, ids []string) (map[string]int64, error) {
	m.calls++
	m.ids = append([]string{}, ids...)
	if m.err != nil {
		return nil, m.err
	}
	return m.icons, nil
}

func TestSearchHandlerEnrichesSpellIconsInHTMLOnlyBatched(t *testing.T) {
	q4 := 4
	mq := &recordingIconQuerier{
		mockQuerier: mockQuerier{resp: oracle2.SearchResponse{
			LiveKinds: []string{"spell", "item", "quest", "npc", "object", "zone"},
			Hits: []oracle2.SearchHit{
				{Kind: "spell", ID: "116", Name: "Frostbolt", Quality: &q4, Tier: 3, Href: "/spells/116"},
				{Kind: "spell", ID: "205", Name: "Frostbolt", Quality: &q4, Tier: 3, Href: "/spells/205"},
			},
		}},
		icons: map[string]int64{"116": 135846, "205": 135846},
	}
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, "/search?q=frostbolt", nil)
	req = req.WithContext(WithQuerier(req.Context(), mq))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	body := rec.Body.String()
	if mq.calls != 1 {
		t.Fatalf("SpellIconIDs calls = %d, want 1 batched query", mq.calls)
	}
	if got, want := strings.Join(mq.ids, ","), "116,205"; got != want {
		t.Fatalf("SpellIconIDs ids = %q, want %q", got, want)
	}
	if got := strings.Count(body, `src="/icons/135846.png"`); got != 4 {
		t.Fatalf("enriched spell icon img count = %d, want 4 (2 spells x 2 views)", got)
	}
	if got := strings.Count(body, `<section class="gsec"`); got != 1 {
		t.Fatalf("grouped section count = %d, want 1", got)
	}
	// The querier's own hit rows are not mutated (HTML view model only).
	if mq.resp.Hits[0].IconID != 0 || mq.resp.Hits[1].IconID != 0 {
		t.Fatal("handler must not mutate the search response hits")
	}
}

func TestSearchHandlerSpellIconLookupFailureDegradesGracefully(t *testing.T) {
	mq := &recordingIconQuerier{
		mockQuerier: mockQuerier{resp: oracle2.SearchResponse{
			LiveKinds: []string{"spell"},
			Hits:      []oracle2.SearchHit{{Kind: "spell", ID: "116", Name: "Frostbolt", Tier: 3, Href: "/spells/116"}},
		}},
		err: errors.New("boom"),
	}
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, "/search?q=frostbolt", nil)
	req = req.WithContext(WithQuerier(req.Context(), mq))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200 with placeholder icon", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `/icons/135846.png`) {
		t.Fatal("failed icon lookup must fall back to the neutral tile")
	}
	if !strings.Contains(rec.Body.String(), `class="s-ic s-ic-off"`) {
		t.Fatal("missing neutral placeholder tile on icon lookup failure")
	}
}

func TestSearchHandlerKindCountsOnlyWhenUncapped(t *testing.T) {
	// Fewer hits than the cap -> exact per-kind counts drive tab badges.
	var few []oracle2.SearchHit
	few = append(few,
		oracle2.SearchHit{Kind: "spell", ID: "1", Name: "Frostbolt", Href: "/spells/1"},
		oracle2.SearchHit{Kind: "npc", ID: "2", Name: "Frostbolt", Href: "/npcs/2"},
	)
	mq := mockQuerier{resp: oracle2.SearchResponse{
		LiveKinds: []string{"spell", "npc"},
		Hits:      few,
	}}
	router := platform.NewRouter(nil, Routes())
	request := func(q string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/search?q="+q, nil)
		req = req.WithContext(WithQuerier(req.Context(), mq))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	doc := parseSearchDoc(t, request("frostbolt").Body.String())
	if got := strings.TrimSpace(doc.Find(`nav.kind-tabs a[href$="kind=spell"] .cnt`).Text()); got != "1" {
		t.Fatalf("uncapped spell tab badge = %q, want 1", got)
	}

	// A full page (len == limit) is capped -> no badges at all.
	var full []oracle2.SearchHit
	for i := 0; i < 5; i++ {
		full = append(full, oracle2.SearchHit{Kind: "spell", ID: itoa(i + 1), Name: "Frostbolt", Href: "/spells/" + itoa(i+1)})
	}
	mqFull := mockQuerier{resp: oracle2.SearchResponse{LiveKinds: []string{"spell"}, Hits: full}}
	req := httptest.NewRequest(http.MethodGet, "/search?q=frostbolt&limit=5", nil)
	req = req.WithContext(WithQuerier(req.Context(), mqFull))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	docFull := parseSearchDoc(t, rec.Body.String())
	if got := docFull.Find("nav.kind-tabs .cnt").Length(); got != 0 {
		t.Fatalf("capped-at-limit page rendered %d badges, want 0", got)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
