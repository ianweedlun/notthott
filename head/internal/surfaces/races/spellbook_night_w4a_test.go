package races

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func assertW4aRaceAnchorsResolve(t *testing.T, doc *goquery.Document) {
	t.Helper()
	anchors := doc.Find(`a[href^="#"]`)
	if anchors.Length() == 0 {
		t.Fatal("expected at least one in-page anchor (skip link) on full page")
	}
	anchors.Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		id := strings.TrimPrefix(href, "#")
		if id == "" || doc.Find(`[id="`+id+`"]`).Length() != 1 {
			t.Errorf("href %q does not resolve to an existing unique DOM id", href)
		}
	})
}

func assertW4aRaceDetailHouseSheet(t *testing.T, body, wantH1, wantTitle string) *goquery.Document {
	t.Helper()
	doc := semtest.ParseHTML(t, body)
	main := doc.Find("main#main-content")
	if main.Length() != 1 || main.Closest(".sp").Length() != 1 {
		t.Fatalf("record must render inside W1 .sp sheet with single main#main-content (main=%d, .sp ancestor=%d)", main.Length(), main.Closest(".sp").Length())
	}
	cols := main.Find(".cols")
	if cols.Length() != 1 || cols.Find(".main").Length() != 1 || cols.Find(".margin").Length() != 1 {
		t.Errorf("house .cols > .main + .margin layout missing: cols=%d main=%d margin=%d", cols.Length(), cols.Find(".main").Length(), cols.Find(".margin").Length())
	}
	h1 := main.Find("h1")
	if h1.Length() != 1 {
		t.Fatalf("record h1 count = %d, want 1", h1.Length())
	}
	if got := strings.TrimSpace(h1.Text()); got != wantH1 {
		t.Errorf("h1 text = %q, want %q", got, wantH1)
	}
	if !h1.Next().HasClass("krow") {
		t.Errorf("dateline .krow must immediately follow <h1>, got next element %q", h1.Next().Get(0).Data)
	}
	h1Idx, krowIdx := -1, -1
	main.Find("*").Each(func(i int, s *goquery.Selection) {
		if s.Is("h1") && h1Idx == -1 {
			h1Idx = i
		}
		if s.HasClass("krow") && krowIdx == -1 {
			krowIdx = i
		}
	})
	if h1Idx < 0 || krowIdx < 0 || krowIdx < h1Idx {
		t.Errorf("dateline .krow must come after <h1> in DOM order (h1Idx=%d krowIdx=%d)", h1Idx, krowIdx)
	}
	if strings.Contains(main.Find(".krow").First().Text(), "1.60") {
		t.Errorf("build 1.60 string leaked into dateline krow: %q", main.Find(".krow").First().Text())
	}
	margin := cols.Find(".margin").First()
	if !strings.Contains(margin.Text(), "Quick facts") {
		t.Errorf("margin missing Quick facts block: %q", margin.Text())
	}
	if margin.Find(".kv").Length() == 0 {
		t.Error("Quick facts margin must carry .kv fact rows")
	}
	if strings.Contains(body, "prov-drawer") || strings.Contains(body, "PageProvFooter") {
		t.Error("provenance drawer or PageProvFooter markup rendered on record page")
	}
	if doc.Find(".prov-drawer").Length() != 0 || strings.Contains(body, "conflict (") {
		t.Error("provenance drawer or conflict chip rendered on record page")
	}
	if doc.Find(".map, .mappin").Length() != 0 {
		t.Error("map plate rendered on race record without coordinates")
	}
	if got := strings.TrimSpace(doc.Find("title").First().Text()); got != wantTitle {
		t.Errorf("<title> = %q, want %q", got, wantTitle)
	}
	if strings.Contains(body, "fonts.googleapis") || strings.Contains(body, "fonts.gstatic") {
		t.Error("external font stylesheet link emitted")
	}
	assertW4aRaceAnchorsResolve(t, doc)
	return doc
}

func TestW4aRaceRecordHouseSheet(t *testing.T) {
	q := sampleFixtures(t)
	rec, _ := serveTest(t, q, "/races/1")
	if rec.Code != 200 {
		t.Fatalf("GET /races/1 status = %d, want 200", rec.Code)
	}
	doc := assertW4aRaceDetailHouseSheet(t, rec.Body.String(), "Human", "Human — Notthott")
	if doc.Find("#fields").Closest("details").Length() != 0 {
		t.Error("race #fields house table should render directly in .main outside provenance <details>")
	}
	if doc.Find("#fields table.grid tbody tr[data-field]").Length() != len(q.recs[0].Fields) {
		t.Errorf("race field rows = %d, want %d", doc.Find("#fields table.grid tbody tr[data-field]").Length(), len(q.recs[0].Fields))
	}
	doc.Find("th, #fields tbody tr td:first-child").Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(s.Text(), "_") {
			t.Errorf("snake_case field label rendered: %q", s.Text())
		}
	})
	if got := strings.Count(rec.Body.String(), `<script src="/embed/tooltips.js" defer></script>`); got != 1 {
		t.Errorf("tooltips script count on race detail with spell hooks = %d, want 1", got)
	}
}

func TestW4aRaceBrowseHouseIndexSinglePage(t *testing.T) {
	q := sampleFixtures(t)
	rec, _ := serveTest(t, q, "/races")
	if rec.Code != 200 {
		t.Fatalf("GET /races status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	h1 := doc.Find("main h1")
	if h1.Length() != 1 || strings.TrimSpace(h1.Text()) != "Races" {
		t.Fatalf("browse h1 = %q (count %d), want Races", h1.Text(), h1.Length())
	}
	if !h1.Next().HasClass("meta") {
		t.Error("mono count .meta line must sit directly under browse <h1>")
	}
	if doc.Find("form.bfilters.filters[method='get']").Length() != 1 {
		t.Error("house filter bar must layer .filters onto form.bfilters")
	}
	if doc.Find("section.card[data-faction-group]").Length() != 2 || doc.Find("section.matrix-card.card").Length() != 1 {
		t.Error("house .card classes missing on race faction/matrix cards")
	}
	if doc.Find("table.matrix-table.grid[data-matrix='race-class']").Length() != 1 {
		t.Error("house .grid missing on race matrix table")
	}
	if doc.Find("[data-race-card]").Length() != 2 || doc.Find("tr[data-matrix-race]").Length() != 2 {
		t.Error("data-race-card or tr[data-matrix-race] functional hooks lost")
	}
	if doc.Find("a[data-races-toggle]").Length() != 1 || doc.Find("[data-race-shown]").Length() != 1 {
		t.Error("races toggle or data-race-shown functional hook lost")
	}
	if doc.Find("nav.pager").Length() != 0 || doc.Find("a[rel='prev'], a[rel='next']").Length() != 0 {
		t.Error("single-page race list must render count only with no pager links")
	}
	assertW4aRaceAnchorsResolve(t, doc)

	_, emptyDoc := serveTest(t, q, "/races?faction=neutral")
	if emptyDoc.Find("[data-empty-results]").Length() != 1 {
		t.Error("filter-empty state [data-empty-results] hook lost")
	}
}
