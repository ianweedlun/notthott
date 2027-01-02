package records

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
)

type sbBrowseQuerier struct {
	total int64
}

func (q sbBrowseQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 1000}, nil
}

func (q sbBrowseQuerier) QueryBrowseOptions(context.Context, string) (oracle2.BrowseOptions, error) {
	return oracle2.BrowseOptions{ZoneNames: map[int]string{331: "Ashenvale"}, Qualities: []int{1, 2, 3, 4}, Slots: []int{5, 13}, Zones: []int{331}, Sides: []int{1, 2}}, nil
}

func (q sbBrowseQuerier) QueryBrowseRecords(_ context.Context, kind string, f oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	if f.Query == "zzzznomatch" || f.Quality == "4" || f.Zone != "" || f.Side != "" || f.ClassSet != "" {
		return oracle2.BrowseResult{Total: 0, Page: f.Page, PageSize: f.PageSize}, nil
	}
	n := int(q.total)
	if n <= 0 {
		n = 2
	}
	if n > 50 {
		n = 50
	}
	rows := make([]oracle2.BrowseRow, 0, n)
	lvl := 30
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("%d", 100+i)
		rows = append(rows, oracle2.BrowseRow{ID: id, Name: fmt.Sprintf("Sample %s %d", kind, i), Level: &lvl})
	}
	ps := f.PageSize
	if ps <= 0 {
		ps = 50
	}
	return oracle2.BrowseResult{Rows: rows, Total: q.total, Page: f.Page, PageSize: ps}, nil
}

func (q sbBrowseQuerier) QueryEntityExists(context.Context, string, string) (bool, error) {
	return false, nil
}
func (q sbBrowseQuerier) QueryFieldProvenance(context.Context, string, string) ([]oracle2.FieldRow, error) {
	return nil, nil
}
func (q sbBrowseQuerier) QueryEntityStatements(context.Context, string, string) ([]oracle2.StatementRow, error) {
	return nil, nil
}
func (q sbBrowseQuerier) ResolveEntityNames(context.Context, []oracle2.EntityRef) (map[oracle2.EntityRef]string, error) {
	return nil, nil
}

func sbBrowseRouter(q Querier) http.Handler {
	base := platform.NewRouter(nil, Routes())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
	})
}

func sbGet(t *testing.T, h http.Handler, target string, hx bool) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if hx {
		req.Header.Set("HX-Request", "true")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s (hx=%v) status = %d, want 200: %s", target, hx, rec.Code, rec.Body.String())
	}
	return rec.Body.String()
}

func sbParse(t *testing.T, raw string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	return doc
}

func TestSpellbookBrowseHouseHooksAndContractsAllFiveKinds(t *testing.T) {
	h := sbBrowseRouter(sbBrowseQuerier{total: 2})
	cases := []struct {
		route string
		kind  string
		label string
	}{
		{"/items", "item", "Items"},
		{"/spells", "spell", "Spells"},
		{"/quests", "quest", "Quests"},
		{"/npcs", "npc", "NPCs"},
		{"/objects", "object", "Objects"},
	}
	for _, tc := range cases {
		raw := sbGet(t, h, tc.route, false)
		doc := sbParse(t, raw)
		if got := doc.Find("div.sp > main.sp-main .b2-browse").Length(); got != 1 {
			t.Errorf("%s: .sp > main.sp-main browse wrapper count = %d, want 1", tc.route, got)
		}
		h1 := doc.Find("main h1").First()
		if !strings.HasPrefix(strings.TrimSpace(h1.Text()), tc.label) || h1.Find("span.count").Length() != 1 {
			t.Errorf("%s: h1 = %q (count spans %d), want %s + mono .count", tc.route, h1.Text(), h1.Find("span.count").Length(), tc.label)
		}
		if got := doc.Find("h1").First().ParentsFiltered("details").Length(); got != 0 {
			t.Errorf("%s: h1 inside details", tc.route)
		}

		forms := doc.Find(`form.bfilters[method="get"]`)
		if forms.Length() != 1 || doc.Find("form.bfilters.filters").Length() != 1 {
			t.Fatalf("%s: form.bfilters count=%d form.bfilters.filters count=%d", tc.route, forms.Length(), doc.Find("form.bfilters.filters").Length())
		}
		forms.Each(func(_ int, f *goquery.Selection) {
			if f.AttrOr("hx-target", "") != "#browse-results" || f.AttrOr("hx-swap", "") != "outerHTML" || f.AttrOr("hx-get", "") != tc.route {
				t.Errorf("%s: filter form hx-get=%q hx-target=%q hx-swap=%q", tc.route, f.AttrOr("hx-get", ""), f.AttrOr("hx-target", ""), f.AttrOr("hx-swap", ""))
			}
		})
		if got := doc.Find(`form.bfilters button[type="submit"]`).First().Text(); strings.TrimSpace(got) != "Apply" {
			t.Errorf("%s: submit button = %q, want Apply", tc.route, strings.TrimSpace(got))
		}
		if got := doc.Find("#browse-results form.bfilters").Length(); got != 0 {
			t.Errorf("%s: filter form inside #browse-results", tc.route)
		}

		tbl := doc.Find("table.browse-table.grid")
		if tbl.Length() != 1 || tbl.AttrOr("data-browse-table", "") != tc.kind {
			t.Errorf("%s: table.browse-table.grid count=%d data-browse-table=%q, want 1 / %s", tc.route, tbl.Length(), tbl.AttrOr("data-browse-table", ""), tc.kind)
		}
		if got := tbl.Find("tbody tr").Length(); got != 2 {
			t.Errorf("%s: tbody rows = %d, want 2", tc.route, got)
		}
		if got := doc.Find("ul.results").Length(); got != 0 {
			t.Errorf("%s: ul.results present (%d)", tc.route, got)
		}
		thLen := tbl.Find("thead th").Length()
		tbl.Find("tbody tr").Each(func(i int, tr *goquery.Selection) {
			if tr.Find("td").Length() != thLen {
				t.Errorf("%s row %d td count != th count (%d)", tc.route, i, thLen)
			}
			link := tr.Find("td.bt-name a[href]").First()
			txt := strings.TrimSpace(link.Text())
			if !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
				t.Errorf("%s row %d link text = %q, want [Name]", tc.route, i, txt)
			}
			tr.Find("td.bt-num, td.num").Each(func(_ int, td *goquery.Selection) {
				if !strings.Contains(td.AttrOr("class", ""), "tabular-nums") {
					t.Errorf("%s numeric cell missing tabular-nums: class=%q", tc.route, td.AttrOr("class", ""))
				}
			})
		})
		for _, th := range []string{"iLvl", "Lvl", "Level", "ID"} {
			tbl.Find("thead th").Each(func(_ int, s *goquery.Selection) {
				if strings.TrimSpace(s.Text()) == th && !strings.Contains(s.AttrOr("class", ""), "num") {
					t.Errorf("%s numeric header %q missing num class", tc.route, th)
				}
			})
		}
		// No Source provenance column on browse tables.
		tbl.Find("thead th").Each(func(_ int, s *goquery.Selection) {
			if strings.TrimSpace(s.Text()) == "Source" || strings.TrimSpace(s.Text()) == "Sources" {
				t.Errorf("%s browse table has provenance Source header", tc.route)
			}
		})

		// p.rmeta contract: Showing count line outside <details>, exact strong total,
		// and no other p.rmeta containing Showing.
		showing := doc.Find("p.rmeta").FilterFunction(func(_ int, s *goquery.Selection) bool {
			return strings.Contains(s.Text(), "Showing")
		})
		if showing.Length() != 1 {
			t.Errorf("%s: Showing p.rmeta count = %d, want 1", tc.route, showing.Length())
		} else {
			s := showing.First()
			if s.ParentsFiltered("details").Length() != 0 {
				t.Errorf("%s: Showing p.rmeta inside details", tc.route)
			}
			inner, _ := s.Html()
			if !strings.Contains(inner, "of <strong>2</strong> results") || !strings.HasPrefix(inner, "Showing 1–2 of ") {
				t.Errorf("%s: count p.rmeta inner html = %q, want Showing 1–2 of <strong>2</strong> results", tc.route, inner)
			}
		}
		if !strings.Contains(raw, "of <strong>2</strong> results") {
			t.Errorf("%s: raw HTML missing of <strong>2</strong> results", tc.route)
		}

		// Single-page list: no nav.pager links.
		if got := doc.Find("nav.pager a").Length(); got != 0 {
			t.Errorf("%s single-page list pager link count = %d, want 0", tc.route, got)
		}
		if got := doc.Find("nav.pager").Length(); got != 0 {
			t.Errorf("%s single-page list nav.pager count = %d, want 0", tc.route, got)
		}

		// Script contract: tooltips.js once outside #browse-results on full page.
		ts := doc.Find(`script[src="/embed/tooltips.js"]`)
		if ts.Length() != 1 || doc.Find(`#browse-results script[src="/embed/tooltips.js"]`).Length() != 0 {
			t.Errorf("%s: tooltips.js scripts=%d inside results=%d", tc.route, ts.Length(), doc.Find(`#browse-results script[src="/embed/tooltips.js"]`).Length())
		}
		if strings.Count(raw, "/* filter-history-sync */") != 1 || doc.Find("#browse-results script").Length() != 0 {
			t.Errorf("%s: history sync script placement violated", tc.route)
		}

		// Zero provenance chrome on browse HTML.
		for _, badSel := range []string{".prov-drawer", "[data-page-prov-footer]", ".diff-no-verdict-page", ".layer-chip"} {
			if doc.Find(badSel).Length() != 0 {
				t.Errorf("%s: provenance chrome selector %q present", tc.route, badSel)
			}
		}
		for _, badStr := range []string{"Source layer", "conflict (", "Source rows", "Page provenance"} {
			if strings.Contains(raw, badStr) {
				t.Errorf("%s: provenance chrome text %q present", tc.route, badStr)
			}
		}

		// HX fragment returns only #browse-results + OOB clear slot, no shell or scripts.
		hxRaw := sbGet(t, h, tc.route+"?q=Sample", true)
		hxDoc := sbParse(t, hxRaw)
		if strings.Count(hxRaw, `id="browse-results"`) != 1 || hxDoc.Find("#browse-results").Length() != 1 {
			t.Errorf("%s HX: #browse-results count != 1", tc.route)
		}
		if strings.Contains(hxRaw, "<html") || strings.Contains(hxRaw, "site-nav") || strings.Contains(hxRaw, "/embed/tooltips.js") || strings.Contains(hxRaw, "filter-history-sync") {
			t.Errorf("%s HX: fragment contains shell/tooltips/history sync", tc.route)
		}
		if hxDoc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`).Length() != 1 {
			t.Errorf("%s HX: OOB #bf-clear-slot count != 1", tc.route)
		}
	}
}

func TestSpellbookBrowseCuratedAndAllEntriesRmetaPair(t *testing.T) {
	baseVM := BrowseViewModel{
		Meta:          kindMetas["item"],
		PrimaryFields: []BrowseFilterField{{Controls: []FilterControl{{Param: "q", Label: "Name", Type: "text"}}}},
		Items:         []BrowseItem{{ID: "10057", Name: "Duskwoven Tunic", Href: "/items/10057", LevelText: "30", SlotText: "Chest"}},
		Total:         16583,
		Page:          1,
		PageSize:      50,
		Start:         1,
		End:           1,
		NextHref:      "/items?page=2",
	}

	cur := baseVM
	cur.CuratedDefault = true
	cur.RawTotal = 33200
	cur.CuratedTotal = 16583
	cur.ShowAllHref = "/items?all=1"
	var buf bytes.Buffer
	if err := BrowsePage(render.PageMeta{Title: "Items"}, cur).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	doc := sbParse(t, buf.String())
	rmetas := doc.Find("p.rmeta")
	showingCount, bannerCount := 0, 0
	for i := 0; i < rmetas.Length(); i++ {
		s := rmetas.Eq(i)
		txt := strings.Join(strings.Fields(s.Text()), " ")
		if strings.Contains(txt, "Showing") {
			showingCount++
			if s.ParentsFiltered("details").Length() != 0 || !strings.Contains(strings.Join(strings.Fields(txt), " "), "Showing 1–1 of 33,200 results") {
				t.Errorf("curated Showing rmeta malformed: inside=%d text=%q", s.ParentsFiltered("details").Length(), txt)
			}
		} else {
			bannerCount++
			if s.ParentsFiltered("details").Length() != 0 {
				t.Errorf("curated banner rmeta inside details")
			}
			if !strings.Contains(txt, "Player-facing view (internal and test entries hidden)") {
				t.Errorf("curated banner text = %q", txt)
			}
			a := s.Find("a[href]")
			if a.Length() != 1 || strings.TrimSpace(a.Text()) != "Show all items" || a.AttrOr("href", "") != "/items?all=1" {
				t.Errorf("curated banner link mismatch")
			}
		}
	}
	if showingCount != 1 || bannerCount != 1 {
		t.Errorf("curated rmeta pair: Showing=%d banner/other=%d, want 1/1", showingCount, bannerCount)
	}
	if next := doc.Find(`nav.pager a[rel="next"]`).AttrOr("href", ""); next == "" || strings.Contains(next, "all=") {
		t.Errorf("curated next href = %q, want page=2 without all", next)
	}

	allVM := baseVM
	allVM.AllEntries = true
	allVM.CuratedHref = "/items"
	buf.Reset()
	if err := BrowsePage(render.PageMeta{Title: "Items"}, allVM).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	doc = sbParse(t, buf.String())
	var allRmetaTxt string
	doc.Find("p.rmeta").Each(func(_ int, s *goquery.Selection) {
		txt := strings.Join(strings.Fields(s.Text()), " ")
		if !strings.Contains(txt, "Showing") {
			allRmetaTxt = txt
			if !strings.Contains(txt, "All entries") || strings.Contains(txt, "Showing") {
				t.Errorf("all entries banner text = %q", txt)
			}
			if a := s.Find("a[href]"); a.Length() != 1 || a.AttrOr("href", "") != "/items" {
				t.Errorf("all entries Back link href wrong")
			}
		} else {
			if !strings.Contains(txt, "(all entries)") {
				t.Errorf("all entries count line missing (all entries): %q", txt)
			}
		}
	})
	if allRmetaTxt == "" {
		t.Fatal("missing all-entries banner rmeta")
	}
	if next := doc.Find(`nav.pager a[rel="next"]`).AttrOr("href", ""); next == "" {
		t.Errorf("all entries pager next missing")
	}
}

func TestSpellbookBrowseMultiPageAndFilterEmptyStates(t *testing.T) {
	multi := sbBrowseRouter(sbBrowseQuerier{total: 120})
	doc := sbParse(t, sbGet(t, multi, "/items?class=4&all=0", false))
	next := doc.Find(`nav.pager a[rel="next"]`)
	if next.Length() != 1 || !strings.Contains(next.AttrOr("href", ""), "page=2") || !strings.Contains(next.AttrOr("href", ""), "class=4") {
		t.Errorf("multi-page next link = %v %q, want next preserving class=4", next.Length(), next.AttrOr("href", ""))
	}

	small := sbBrowseRouter(sbBrowseQuerier{total: 2})
	for _, tc := range []struct{ route, bare, otherFilter string }{
		{"/items", "/items", "?quality=4"}, {"/spells", "/spells", "?class_set=3"}, {"/quests", "/quests", "?side=2"}, {"/npcs", "/npcs", "?zone=331"}, {"/objects", "/objects", "?zone=331"},
	} {
		for _, raw := range []string{sbGet(t, small, tc.route+"?q=zzzznomatch", false), sbGet(t, small, tc.route+tc.otherFilter, false)} {
			doc := sbParse(t, raw)
			res := doc.Find("#browse-results")
			if res.Length() != 1 {
				t.Fatalf("%s filter-empty #browse-results count = %d", tc.route, res.Length())
			}
			clr := res.Find(`a[href="` + tc.bare + `"]`).FilterFunction(func(_ int, s *goquery.Selection) bool {
				return strings.TrimSpace(s.Text()) == "Clear filters"
			})
			if clr.Length() != 1 {
				t.Errorf("%s filter-empty Clear filters link to %s count = %d, want 1", tc.route, tc.bare, clr.Length())
			}
			if len(strings.TrimSpace(res.Find(".browse-empty").Text())) == 0 || !strings.Contains(res.Find(".browse-empty").Text(), "No ") {
				t.Errorf("%s filter-empty state copy missing inside #browse-results: %q", tc.route, res.Find(".browse-empty").Text())
			}
			if res.Find("table.browse-table").Length() != 0 {
				t.Errorf("%s filter-empty should replace table", tc.route)
			}
		}
	}
	// q copy shape check on /items
	qdoc := sbParse(t, sbGet(t, small, "/items?q=zzzznomatch", false))
	if txt := qdoc.Find("#browse-results .empty-note").Text(); !strings.Contains(txt, `No items match "zzzznomatch"`) {
		t.Errorf("q-empty headline = %q, want No items match \"zzzznomatch\"", txt)
	}
	fdoc := sbParse(t, sbGet(t, small, "/items?quality=4", false))
	if txt := fdoc.Find("#browse-results .empty-note").Text(); !strings.Contains(txt, "No items match these filters") {
		t.Errorf("filter-empty headline = %q, want No items match these filters", txt)
	}
}
