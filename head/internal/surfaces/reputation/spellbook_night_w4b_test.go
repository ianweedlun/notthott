package reputation

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// w4bReputationGet renders a reputation route through the shared test router
// (platform.NewRouterWithPinger + WithQuerier middleware) so the full Shell
// page with its single <main> landmark is exercised.
func w4bReputationGet(t *testing.T, q Querier, target string) *httptest.ResponseRecorder {
	t.Helper()
	router := newReputationTestRouter(q)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// w4bPageHygiene asserts the page-wide clean-UI and accessibility invariants.
func w4bPageHygiene(t *testing.T, label string, doc *goquery.Document) {
	t.Helper()
	if got := doc.Find("main").Length(); got != 1 {
		t.Errorf("%s: main landmark count = %d, want 1", label, got)
	}
	if got := doc.Find(".prov-drawer").Length(); got != 0 {
		t.Errorf("%s: .prov-drawer element count = %d, want 0", label, got)
	}
	if got := doc.Find("details.prov-drawer, [data-page-prov-footer]").Length(); got != 0 {
		t.Errorf("%s: provenance drawer/footer nodes = %d, want 0", label, got)
	}
	doc.Find("th").Each(func(_ int, th *goquery.Selection) {
		if strings.EqualFold(strings.TrimSpace(th.Text()), "Source") {
			t.Errorf("%s: provenance Source table header rendered", label)
		}
	})
	allowed := []string{"item:", "spell:", "quest:", "npc:", "mount:", "title:"}
	doc.Find("[data-notthott]").Each(func(_ int, s *goquery.Selection) {
		val, _ := s.Attr("data-notthott")
		if strings.HasPrefix(val, "faction:") {
			t.Errorf("%s: data-notthott=%q must never target faction", label, val)
		}
		ok := false
		for _, prefix := range allowed {
			if strings.HasPrefix(val, prefix) {
				ok = true
			}
		}
		if !ok {
			t.Errorf("%s: data-notthott=%q carries an unsupported tooltip kind", label, val)
		}
	})
	ids := map[string]bool{}
	doc.Find("[id]").Each(func(_ int, s *goquery.Selection) {
		if id, ok := s.Attr("id"); ok && id != "" {
			ids[id] = true
		}
	})
	anchors := doc.Find(`a[href^="#"]`)
	if anchors.Length() == 0 {
		t.Fatalf("%s: expected at least the skip link in-page anchor", label)
	}
	anchors.Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		if href == "#" {
			t.Errorf("%s: dead href=\"#\" anchor rendered", label)
			return
		}
		if !ids[strings.TrimPrefix(href, "#")] {
			t.Errorf("%s: in-page anchor %q does not resolve to an existing DOM id", label, href)
		}
	})
}

// w4bNoBuildOutsideDetails asserts the pinned client build string never leaks
// into visible copy outside a <details> disclosure.
func w4bNoBuildOutsideDetails(t *testing.T, label string, doc *goquery.Document) {
	t.Helper()
	wrapper := doc.Find(".w4b-reputation")
	if wrapper.Length() != 1 {
		t.Fatalf("%s: .w4b-reputation wrapper count = %d, want 1", label, wrapper.Length())
		return
	}
	clone := wrapper.Clone()
	clone.Find("details").Remove()
	if txt := normalizeWS(clone.Text()); strings.Contains(txt, "1.60") {
		t.Errorf("%s: build 1.60 string leaked outside <details>: %q", label, txt)
	}
}

func TestW4bReputationOverviewHouseLayout(t *testing.T) {
	// Multi-page curated fixture (70 playable rows over 2 pages) so the pager
	// branch renders inside the .pfoot row.
	rec := w4bReputationGet(t, newCuratedStub(), "/reputation")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /reputation status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	if got := doc.Find("div.w4b-reputation").Length(); got != 1 {
		t.Errorf("overview .w4b-reputation wrapper count = %d, want 1", got)
	}
	if doc.Find("main#main-content").Closest(".sp").Length() != 1 {
		t.Error("overview must render inside the house .sp sheet with a single main#main-content")
	}

	h1 := doc.Find("main h1")
	if h1.Length() != 1 || strings.TrimSpace(h1.Text()) != "Reputation" {
		t.Fatalf("overview h1 = %q (count %d), want Reputation", strings.TrimSpace(h1.Text()), h1.Length())
	}
	krow := doc.Find("main .krow")
	if krow.Length() != 1 {
		t.Fatalf("overview .krow dateline count = %d, want 1", krow.Length())
	}
	if !h1.Next().HasClass("krow") {
		t.Errorf("overview dateline .krow must immediately follow <h1>, got %q", h1.Next().Get(0).Data)
	}

	if got := doc.Find("form.bfilters.filters").Length(); got != 1 {
		t.Errorf("overview house filter bar form.bfilters.filters count = %d, want 1", got)
	}
	if got := doc.Find("form.bfilters.filters[method='get']").Length(); got != 1 {
		t.Errorf("overview filter form must keep method=get, count = %d, want 1", got)
	}
	if got := doc.Find("form.bfilters.filters[hx-target='#browse-results'][hx-swap='outerHTML']").Length(); got != 1 {
		t.Errorf("overview filter form must keep hx-target=#browse-results + hx-swap=outerHTML, count = %d, want 1", got)
	}
	if got := doc.Find("table.grid").Length(); got != 1 {
		t.Errorf("overview house .grid table count = %d, want 1", got)
	}
	if got := doc.Find("table.table-sm.grid tbody tr").Length(); got != 50 {
		t.Errorf("overview grid result rows = %d, want 50 (page 1 of the curated view)", got)
	}
	if got := doc.Find("nav.pager.pfoot").Length(); got != 1 {
		t.Errorf("overview .pfoot pager count = %d, want 1 on a multi-page list", got)
	}

	links := doc.Find("table.grid tbody tr td a[href^='/factions/']")
	if links.Length() == 0 {
		t.Error("overview missing faction record links")
	}
	links.Each(func(_ int, a *goquery.Selection) {
		if strings.TrimSpace(a.Text()) == "" {
			t.Errorf("overview faction link %q has an empty label", a.AttrOr("href", ""))
		}
	})

	// Current behavior: the overview index carries no tooltip hooks/script
	// (faction links are unsupported tooltip kinds); never emit a second one.
	if got := doc.Find(`script[src="/embed/tooltips.js"]`).Length(); got != 0 {
		t.Errorf("overview tooltip script count = %d, want 0 (faction links carry no tooltips)", got)
	}
	if strings.Contains(body, `/embed/tooltips.js`) {
		t.Error("overview must not load /embed/tooltips.js")
	}

	w4bPageHygiene(t, "overview", doc)
	w4bNoBuildOutsideDetails(t, "overview", doc)

	vis := normalizeWS(doc.Find(".w4b-reputation").Text())
	for _, banned := range []string{"annot:", "world:", "layer:", "conflict ("} {
		if strings.Contains(vis, banned) {
			t.Errorf("overview visible text contains provenance chrome %q", banned)
		}
	}

	// House single-page rule: a one-page list keeps the count row and renders
	// no page links.
	single := w4bReputationGet(t, reputationSampleQuerier(), "/reputation")
	if single.Code != http.StatusOK {
		t.Fatalf("GET /reputation (single page) status = %d, want 200", single.Code)
	}
	singleDoc := semtest.ParseHTML(t, single.Body.String())
	if got := singleDoc.Find("nav.pager").Length(); got != 0 {
		t.Errorf("single-page overview pager count = %d, want 0", got)
	}
	if got := singleDoc.Find("a[rel='next'], a[rel='prev']").Length(); got != 0 {
		t.Errorf("single-page overview page link count = %d, want 0", got)
	}
	if !strings.Contains(normalizeWS(singleDoc.Find("main").Text()), "Showing 1–1 of 1 results") {
		t.Error("single-page overview lost its Showing count row")
	}
}

func TestW4bReputationFactionDetailHouseLayout(t *testing.T) {
	itemName := "Thunderfury, Blessed Blade of the Windseeker"
	lvl := int64(12)
	q := &factionDetailQuerier{
		stubRepQuerier: &stubRepQuerier{
			meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		},
		detail: &oracle2.FactionDetail{
			ID:           72,
			Name:         "Stormwind",
			ParentID:     469,
			ParentName:   "Alliance",
			ParentExists: true,
			Fields: []oracle2.FieldRow{
				{Property: "name", ValueJSON: `"Stormwind"`, Layer: "client_db2"},
				{Property: "parent_name", ValueJSON: `"Alliance"`, Layer: "client_db2"},
			},
			Quests: []oracle2.RepQuestRow{
				{ID: 61, Title: "Shipment to Stormwind", Level: &lvl, Amount: 250, InClient: true},
				{ID: 167, Title: "Oh Brother. . .", Level: &lvl, Amount: 150, InClient: false, Conflict: true},
			},
			ItemLinks:          []oracle2.FactionItemLink{{ID: 19019, Name: &itemName}},
			RepQuestCount:      2,
			RepPairCount:       2,
			ConflictQuestCount: 1,
		},
	}

	rec := w4bReputationGet(t, q, "/factions/72")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /factions/72 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	if got := doc.Find("div.w4b-reputation").Length(); got != 1 {
		t.Errorf("faction detail .w4b-reputation wrapper count = %d, want 1", got)
	}
	if doc.Find("main#main-content").Closest(".sp").Length() != 1 {
		t.Error("faction detail must render inside the house .sp sheet with a single main#main-content")
	}

	h1 := doc.Find("main h1")
	if h1.Length() != 1 || strings.TrimSpace(h1.Text()) != "Stormwind" {
		t.Fatalf("faction detail h1 = %q (count %d), want Stormwind", strings.TrimSpace(h1.Text()), h1.Length())
	}
	krow := doc.Find("main .krow")
	if krow.Length() != 1 {
		t.Fatalf("faction detail .krow dateline count = %d, want 1", krow.Length())
	}
	if !h1.Next().HasClass("krow") {
		t.Errorf("faction dateline .krow must immediately follow <h1>, got %q", h1.Next().Get(0).Data)
	}
	if krowText := normalizeWS(krow.Text()); krowText == "" || !strings.Contains(krowText, "Faction") {
		t.Errorf("faction dateline .krow text = %q, want a non-empty Faction dateline", krowText)
	}
	if strings.Contains(krow.Text(), "1.60") {
		t.Errorf("build 1.60 string leaked into dateline krow: %q", krow.Text())
	}

	cols := doc.Find("main .cols")
	if cols.Length() != 1 || cols.Find(".main").Length() != 1 || cols.Find(".margin").Length() != 1 {
		t.Errorf("faction detail house .cols > .main + .margin layout missing: cols=%d main=%d margin=%d",
			cols.Length(), cols.Find(".main").Length(), cols.Find(".margin").Length())
	}
	margin := cols.Find(".margin").First()
	if !strings.Contains(margin.Text(), "Quick facts") {
		t.Errorf("faction margin missing Quick facts block: %q", margin.Text())
	}
	kvRows := margin.Find(".kv")
	if kvRows.Length() < 2 {
		t.Errorf("faction Quick facts .kv rows = %d, want at least 2", kvRows.Length())
	}
	kvRows.Each(func(_ int, kv *goquery.Selection) {
		if strings.TrimSpace(kv.Text()) == "" {
			t.Error("faction Quick facts .kv row has empty label/value text")
		}
	})
	if margin.Find(".kv span:first-child").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.TrimSpace(s.Text()) == ""
	}).Length() != 0 {
		t.Error("faction Quick facts .kv label text must be non-empty")
	}

	if got := doc.Find("section[data-standing-items-section]").Length(); got != 1 {
		t.Errorf("faction standing section count = %d, want 1", got)
	}

	questLinks := doc.Find("main tr[data-quest] a[href^='/quests/']")
	if questLinks.Length() == 0 {
		t.Error("faction detail missing quest record links")
	}
	questLinks.Each(func(_ int, a *goquery.Selection) {
		if strings.TrimSpace(a.Text()) == "" {
			t.Errorf("faction quest link %q has an empty label", a.AttrOr("href", ""))
		}
	})
	doc.Find("main tr[data-quest]").Each(func(_ int, tr *goquery.Selection) {
		statusCell := strings.TrimSpace(tr.Find("td").Eq(4).Text())
		verdictCell := strings.TrimSpace(tr.Find("td").Eq(5).Text())
		if statusCell == "" || verdictCell == "" {
			t.Errorf("faction quest status/verdict labels must be non-empty text, got %q / %q", statusCell, verdictCell)
		}
	})

	// Tooltip script renders exactly once on the full faction record page.
	if got := strings.Count(body, `<script src="/embed/tooltips.js" defer>`); got != 1 {
		t.Errorf("faction detail raw tooltip script count = %d, want 1", got)
	}
	if got := doc.Find(`script[src="/embed/tooltips.js"]`).Length(); got != 1 {
		t.Errorf(`faction detail script[src="/embed/tooltips.js"] count = %d, want 1`, got)
	}

	// Faction records have no map coordinates: no map plate.
	if got := doc.Find(".map, .mappin").Length(); got != 0 {
		t.Errorf("faction record must not render a map plate, got %d node(s)", got)
	}
	if strings.Contains(body, "fonts.googleapis") || strings.Contains(body, "fonts.gstatic") {
		t.Error("external font stylesheet link emitted")
	}
	if strings.Contains(body, "wowhead") {
		t.Error("competitor brand string emitted")
	}

	w4bPageHygiene(t, "faction detail", doc)
	w4bNoBuildOutsideDetails(t, "faction detail", doc)
}

func TestW4bReputationFactionStandingGroupsHouseLayout(t *testing.T) {
	sp := func(s string) *string { return &s }
	items := []StandingRequirementItem{
		{ItemID: 9999102, Name: sp("Top Item"), MinReputation: 7, MinFactionID: 509, MinReputationLabel: "Exalted"},
		{ItemID: 9999101, Name: sp("Alpha Item"), MinReputation: 5, MinFactionID: 509, MinReputationLabel: "Honored"},
		{ItemID: 9999104, Name: nil, MinReputation: 5, MinFactionID: 509, MinReputationLabel: "Honored"},
		{ItemID: 9999103, Name: sp("Low Item"), MinReputation: 4, MinFactionID: 509, MinReputationLabel: "Friendly"},
	}
	vm := FactionViewModel{
		ID:              "509",
		Name:            "Ironforge",
		Title:           "Ironforge",
		TargetBuild:     "1.60.1.71619",
		SummaryLine:     "Faction ID 509 · 3 distinct quests reward this faction (3 faction–quest pairs); 0 of them carry a ledger conflict marker.",
		GroupNote:       "none recorded",
		QuestEmpty:      true,
		ItemEmpty:       true,
		StandingGroups:  GroupStandingItems(items),
		StandingSummary: standingItemsSummary(items),
		StandingBuild:   StandingItemsClientBuild,
		JSONHref:        "/api/v1/factions/509",
		QuestJSONHref:   "/api/v1/factions/509/quests",
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/factions/509", nil)
	meta := render.PageMeta{Title: "Ironforge", Build: "1.60.1.71619", StatementCount: 863001}
	if err := FactionPage(meta, vm).Render(req.Context(), rec); err != nil {
		t.Fatalf("render FactionPage: %v", err)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())

	sec := doc.Find("section[data-standing-items-section]")
	if sec.Length() != 1 {
		t.Fatalf("standing section count = %d, want 1", sec.Length())
	}
	groups := sec.Find("[data-standing-group]")
	if groups.Length() != 3 {
		t.Fatalf("standing group count = %d, want 3", groups.Length())
	}
	prevTier := 1 << 30
	groups.Each(func(_ int, g *goquery.Selection) {
		raw, _ := g.Attr("data-standing-group")
		tier, err := strconv.Atoi(raw)
		if err != nil {
			t.Errorf("standing group tier %q is not numeric", raw)
		}
		if tier >= prevTier {
			t.Errorf("standing group tier %d did not follow descending order after %d", tier, prevTier)
		}
		prevTier = tier
		head := g.Find("[data-standing-heading]")
		if head.Length() != 1 || strings.TrimSpace(head.Text()) == "" {
			t.Errorf("standing group tier %d heading missing or empty (count=%d)", tier, head.Length())
		}
		links := g.Find("a[href^='/items/']")
		if links.Length() == 0 {
			t.Errorf("standing group tier %d carries no item links", tier)
		}
		links.Each(func(_ int, a *goquery.Selection) {
			txt := strings.TrimSpace(a.Text())
			if txt == "" {
				t.Error("standing item link label is empty")
			}
			if !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
				t.Errorf("standing item link text %q is not house [Name]", txt)
			}
			if got, _ := a.Attr("data-notthott"); !strings.HasPrefix(got, "item:") {
				t.Errorf("standing item link data-notthott=%q, want item:<id>", got)
			}
		})
		g.Find("li[data-item-id]").Each(func(_ int, li *goquery.Selection) {
			if strings.TrimSpace(li.Text()) == "" {
				t.Errorf("standing item row data-item-id=%q has an empty label", li.AttrOr("data-item-id", ""))
			}
		})
	})
	if !strings.Contains(sec.Text(), "(name not recorded)") {
		t.Error("unnamed standing item must carry a plain text label")
	}

	if got := doc.Find(`script[src="/embed/tooltips.js"]`).Length(); got != 1 {
		t.Errorf(`standing fixture script[src="/embed/tooltips.js"] count = %d, want 1`, got)
	}
	w4bPageHygiene(t, "faction standing fixture", doc)
	w4bNoBuildOutsideDetails(t, "faction standing fixture", doc)
}
