package mounts

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func assertW4aDetailHouseSheet(t *testing.T, body, wantH1, wantTitle string) *goquery.Document {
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
		t.Error("map plate rendered on mount record without coordinates")
	}
	if got := strings.TrimSpace(doc.Find("title").First().Text()); got != wantTitle {
		t.Errorf("<title> = %q, want %q", got, wantTitle)
	}
	if strings.Contains(body, "fonts.googleapis") || strings.Contains(body, "fonts.gstatic") {
		t.Error("external font stylesheet link emitted")
	}
	assertW4aAnchorsResolve(t, doc)
	return doc
}

func assertW4aAnchorsResolve(t *testing.T, doc *goquery.Document) {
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

func TestW4aMountRecordHouseSheet(t *testing.T) {
	setupIconDir(t)
	rec := doDetail(t, "/mounts/6", newTestStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /mounts/6 status = %d, want 200", rec.Code)
	}
	doc := assertW4aDetailHouseSheet(t, rec.Body.String(), "Brown Horse", "Brown Horse — Notthott")
	if doc.Find("#fields table.grid tbody tr[data-field]").Length() != 9 {
		t.Errorf("house field table rows = %d, want 9", doc.Find("#fields table.grid tbody tr[data-field]").Length())
	}
	if doc.Find(`a[data-notthott="spell:458"]`).Length() != 2 {
		t.Errorf("spell:458 hooks on record = %d, want 2 (header + field row)", doc.Find(`a[data-notthott="spell:458"]`).Length())
	}
	if got := strings.Count(rec.Body.String(), `<script src="/embed/tooltips.js" defer></script>`); got != 1 {
		t.Errorf("tooltips script count = %d, want 1", got)
	}
}

func TestW4aMountBrowseHouseIndexSinglePage(t *testing.T) {
	setupIconDir(t)
	q := newTestStub()
	q.mounts = q.mounts[:3] // single-page list
	rec := doBrowse(t, "/mounts", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /mounts status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	h1 := doc.Find("main h1")
	if h1.Length() != 1 || strings.TrimSpace(h1.Text()) != "Mounts" {
		t.Fatalf("browse h1 = %q (count %d), want Mounts", h1.Text(), h1.Length())
	}
	if !h1.Next().HasClass("meta") {
		t.Error("mono count .meta line must sit directly under browse <h1>")
	}
	if doc.Find("form.bfilters.filters[method='get']").Length() != 1 {
		t.Error("house filter bar must layer .filters onto form.bfilters")
	}
	if doc.Find("table.m5-table.grid").Length() != 1 {
		t.Error("house .grid must layer onto mount browse table")
	}
	rows := doc.Find("tr.mount-row[data-mount-id]")
	if rows.Length() != 3 {
		t.Fatalf("single-page rows = %d, want 3", rows.Length())
	}
	rows.Each(func(_ int, tr *goquery.Selection) {
		id, _ := tr.Attr("data-mount-id")
		link := tr.Find("a.m5-name[href^='/mounts/']")
		if link.Length() != 1 || link.AttrOr("data-notthott", "") != "mount:"+id {
			t.Errorf("mount row %s missing a.m5-name tooltip/data hook", id)
		}
	})
	if doc.Find("nav.pager").Length() != 0 || doc.Find("a[rel='prev'], a[rel='next']").Length() != 0 {
		t.Error("single-page mount list must render count only with no pager links")
	}
	if !strings.Contains(doc.Find("main").Text(), "Showing 1–3 of 3 results") {
		t.Error("single-page count line missing")
	}
	assertW4aAnchorsResolve(t, doc)
}
