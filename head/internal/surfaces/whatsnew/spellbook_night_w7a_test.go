package whatsnew

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestSpellbookNightW7aWhatsNewHouseSummaryAndChrome(t *testing.T) {
	setupEnv(t)
	h := newTestRouter(sampleQuerier())
	rec, doc := get(t, h, "/whats-new")
	if rec.Code != 200 {
		t.Fatalf("GET /whats-new status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()

	// House table carries both pinned wn-summary-table and house grid classes.
	tbl := doc.Find("table.wn-summary-table")
	if tbl.Length() != 1 || !tbl.HasClass("grid") {
		t.Fatalf("expected single table.wn-summary-table carrying grid class, got count=%d class=%q", tbl.Length(), tbl.AttrOr("class", ""))
	}
	var headers []string
	tbl.Find("thead th").Each(func(_ int, th *goquery.Selection) {
		headers = append(headers, strings.TrimSpace(th.Text()))
	})
	wantHeaders := []string{"Kind", "New in Forever", "Changed vs Classic Era", "Only in Classic Era tables"}
	if strings.Join(headers, "|") != strings.Join(wantHeaders, "|") {
		t.Errorf("summary th texts = %q, want %q", headers, wantHeaders)
	}
	tbl.Find("thead th").Each(func(i int, th *goquery.Selection) {
		if i > 0 && !th.HasClass("num") {
			t.Errorf("numeric summary th %q missing num class", strings.TrimSpace(th.Text()))
		}
	})

	// Verdict cells are never colour-only: non-empty visible text and data-cell-verdict attribute.
	cells := tbl.Find("tbody td[data-cell-verdict]")
	if cells.Length() != 15 {
		t.Fatalf("expected 15 verdict coverage cells, got %d", cells.Length())
	}
	cells.Each(func(_ int, td *goquery.Selection) {
		if strings.TrimSpace(td.Text()) == "" {
			t.Errorf("coverage verdict cell has empty visible text")
		}
		if td.AttrOr("data-cell-verdict", "") == "" {
			t.Errorf("coverage verdict cell missing data-cell-verdict attribute")
		}
		if !td.HasClass("num") {
			t.Errorf("numeric verdict cell missing num class")
		}
	})

	// Zero provenance chrome on the HTML page.
	for _, sel := range []string{".prov-drawer", ".wn-prov", "[data-provenance]", ".page-prov-footer"} {
		if n := doc.Find(sel).Length(); n != 0 {
			t.Errorf("provenance chrome selector %s matched %d nodes", sel, n)
		}
	}
	if strings.Contains(body, "prov-drawer") {
		t.Errorf("prov-drawer markup string must stay absent from /whats-new")
	}

	// CSS-literal pin invariant (rule 5): #e5e7eb base rule stays, house override follows later.
	if !strings.Contains(body, "wn-changed-details") || !strings.Contains(body, "#e5e7eb") {
		t.Errorf("wn-changed-details and #e5e7eb pin literals must both remain in HTML")
	}
	css := strings.Join(doc.Find("style").Map(func(_ int, s *goquery.Selection) string { return s.Text() }), "\n")
	baseIdx := strings.Index(css, "details.wn-changed-details > summary { color: #e5e7eb;")
	overIdx := strings.Index(css, ".wn-page details.wn-changed-details > summary { color: var(--ink);")
	if baseIdx < 0 || overIdx < 0 || overIdx < baseIdx {
		t.Errorf("house summary color override must appear after #e5e7eb base rule (base=%d over=%d)", baseIdx, overIdx)
	}

	// W1 shell sheet and untouched app.css link.
	main := semtest.ParseHTML(t, body).Find("main#main-content")
	if main.Length() != 1 || main.Closest(".sp").Length() != 1 {
		t.Errorf("whats-new main must sit inside W1 .sp sheet")
	}
	if doc.Find(`head link[rel="stylesheet"][href="/static/app.css"]`).Length() != 1 {
		t.Errorf("expected single untouched /static/app.css link")
	}
}
