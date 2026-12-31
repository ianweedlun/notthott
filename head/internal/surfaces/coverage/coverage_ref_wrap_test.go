package coverage_test

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestCoverageNonOKRefCellsKeepRefsOnOneLine pins the mobile fix for the
// Missing/Planned tables: the Cell ref token ("dungeon.media_icon",
// "object.media_model") must stay byte-contiguous in one nowrap cell while the
// mobile CSS switches .cov-nonok back to table-layout:auto so column 1 sizes to
// the full ref width.
func TestCoverageNonOKRefCellsKeepRefsOnOneLine(t *testing.T) {
	isolateMapTestIcons(t)
	facts := mapTruthFacts()
	body, _ := serveCoverageHTML(t, plainFactsQuerier{facts: facts})
	doc := semtest.ParseHTML(t, body)

	// The scoped <style> carries the mobile override rules, ordered after the
	// generic gap-sec-wrap cell rule they must beat.
	var styleText string
	doc.Find("style").Each(func(_ int, s *goquery.Selection) {
		styleText += s.Text() + "\n"
	})
	genericRule := ".cov-page .gap-sec-wrap th, .cov-page .gap-sec-wrap td {"
	for _, want := range []string{
		".cov-page .gap-sec-wrap .cov-nonok { table-layout: auto !important; }",
		".cov-page .gap-sec-wrap .cov-nonok th { width: auto !important; }",
		".cov-page .gap-sec-wrap .cov-nonok td.cov-ref-cell { white-space: nowrap !important; overflow-wrap: normal !important; word-break: normal !important; }",
	} {
		idx := strings.Index(styleText, want)
		if idx < 0 {
			t.Fatalf("component <style> missing %q", want)
		}
		if g := strings.Index(styleText, genericRule); g < 0 || idx < g {
			t.Errorf("mobile rule %q must appear after %q (idx=%d generic=%d)", want, genericRule, idx, g)
		}
	}

	// Every first-column cell in the two outside-<details> nonOK tables
	// (Missing, Planned) is a nowrap cov-ref-cell with a single contiguous token.
	topTables := doc.Find("main table.cov-nonok").FilterFunction(func(_ int, table *goquery.Selection) bool {
		return table.ParentsFiltered("details").Length() == 0
	})
	if n := topTables.Length(); n != 2 {
		t.Fatalf("outside-details cov-nonok tables = %d, want 2 (Missing, Planned)", n)
	}
	refs := map[string]int{}
	cells := 0
	topTables.Find("tbody tr").Each(func(_ int, row *goquery.Selection) {
		td := row.ChildrenFiltered("td").First()
		cls, _ := td.Attr("class")
		if !strings.Contains(cls, "cov-ref-cell") {
			t.Errorf("first-column td class = %q, want cov-ref-cell", cls)
		}
		if !strings.Contains(cls, "whitespace-nowrap") {
			t.Errorf("first-column td class = %q, want whitespace-nowrap", cls)
		}
		ref := strings.TrimSpace(td.Text())
		if ref == "" {
			t.Errorf("first-column td has empty ref text")
		}
		if strings.ContainsAny(ref, "\u200b\u200c\u200d\ufeff") {
			t.Errorf("ref %q contains zero-width characters", ref)
		}
		if td.Find("wbr").Length() != 0 {
			t.Errorf("ref %q contains <wbr> (must stay byte-contiguous)", ref)
		}
		refs[ref]++
		cells++
	})
	if cells == 0 {
		t.Fatal("no cov-nonok ref cells rendered")
	}
	for _, want := range []string{"dungeon.media_icon", "object.media_model"} {
		if refs[want] == 0 {
			t.Errorf("cov-nonok ref cells missing %q (got %v)", want, refs)
		}
		if !strings.Contains(body, want) {
			t.Errorf("rendered /coverage HTML missing literal contiguous %q", want)
		}
	}
	if len(refs) == 0 {
		t.Error("no ref tokens recorded")
	}
	t.Logf("cov-nonok ref cells: %v", refs)
}
