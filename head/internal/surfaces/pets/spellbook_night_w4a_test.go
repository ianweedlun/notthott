package pets

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func assertW4aPetAnchorsResolve(t *testing.T, doc *goquery.Document) {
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

func assertW4aPetDetailHouseSheet(t *testing.T, body, wantH1, wantTitle string) *goquery.Document {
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
		t.Error("map plate rendered on pet record without coordinates")
	}
	if doc.Find("#fields table.grid tbody tr").Length() == 0 {
		t.Error("house .grid field table with <tbody><tr> rows missing")
	}
	if got := strings.TrimSpace(doc.Find("title").First().Text()); got != wantTitle {
		t.Errorf("<title> = %q, want %q", got, wantTitle)
	}
	if strings.Contains(body, "fonts.googleapis") || strings.Contains(body, "fonts.gstatic") {
		t.Error("external font stylesheet link emitted")
	}
	assertW4aPetAnchorsResolve(t, doc)
	return doc
}

func TestW4aPetRecordHouseSheet(t *testing.T) {
	q := sampleQuerier(t)
	rec, _ := serveTest(t, q, "/pets/1")
	if rec.Code != 200 {
		t.Fatalf("GET /pets/1 status = %d, want 200", rec.Code)
	}
	doc := assertW4aPetDetailHouseSheet(t, rec.Body.String(), "Wolf", "Wolf — Notthott")
	diet := doc.Find("main [data-pet-diet]")
	if diet.Length() == 0 || diet.Closest("details").Length() != 0 {
		t.Error("nonzero pet diet badge/line must render visibly outside <details>")
	}
}

func TestW4aPetBrowseHouseIndexSinglePage(t *testing.T) {
	q := sampleQuerier(t)
	rec, _ := serveTest(t, q, "/pets")
	if rec.Code != 200 {
		t.Fatalf("GET /pets status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	h1 := doc.Find("main h1")
	if h1.Length() != 1 || strings.TrimSpace(h1.Text()) != "Hunter pet families" {
		t.Fatalf("browse h1 = %q (count %d), want Hunter pet families", h1.Text(), h1.Length())
	}
	if !h1.Next().HasClass("meta") {
		t.Error("mono count .meta line must sit directly under browse <h1>")
	}
	if doc.Find("form.bfilters.filters[method='get']").Length() != 1 {
		t.Error("house filter bar must layer .filters onto form.bfilters")
	}
	if doc.Find("article.p5-card.card[data-family-card]").Length() != 2 {
		t.Errorf("house .card family cards = %d, want 2", doc.Find("article.p5-card.card[data-family-card]").Length())
	}
	wolfLink := doc.Find(`[data-family-card="1"] a.p5-name[href="/pets/1"]`)
	if wolfLink.Length() != 1 {
		t.Errorf("pet family hook a.p5-name link count = %d, want 1", wolfLink.Length())
	}
	if got := doc.Find(`[data-family-card="1"] [data-pet-diet]`); got.Length() != 1 || got.Closest("details").Length() != 0 {
		t.Error("nonzero diet badge must stay visible outside <details> on card")
	}
	if got := doc.Find(`[data-family-card="28"] [data-pet-diet]`); got.Length() != 0 {
		t.Error("mask-0 family must render no diet badge")
	}
	if doc.Find("nav.pager").Length() != 0 || doc.Find("a[rel='prev'], a[rel='next']").Length() != 0 {
		t.Error("single-page pet family list must render count only with no pager links")
	}
	if !strings.Contains(doc.Find("main").Text(), "Showing 2 of 2 family cards") {
		t.Error("single-page count line missing")
	}
	assertW4aPetAnchorsResolve(t, doc)
}
