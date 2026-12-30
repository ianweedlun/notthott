package coverage_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/coverage"
)

// TestCoverageKPIStripMatchesMatrixAndDrawers pins the calm dashboard layout:
// the four KPI tiles carry the exact StateCounts totals, the matrix agrees with
// the ok KPI, the matrix + Missing/Held sections stay outside <details>, and the
// verbose sections stay in the HTML inside closed drawers (all 8 tables kept).
func TestCoverageKPIStripMatchesMatrixAndDrawers(t *testing.T) {
	isolateMapTestIcons(t)
	facts := mapTruthFacts()
	rep := coverage.BuildReport(facts)
	body, _ := serveCoverageHTML(t, plainFactsQuerier{facts: facts})
	doc := semtest.ParseHTML(t, body)

	tiles := doc.Find("main .cov-kpis .cov-kpi")
	if tiles.Length() != 4 {
		t.Fatalf("KPI tiles = %d, want 4", tiles.Length())
	}
	gotKPI := map[string]string{}
	tiles.Each(func(_ int, s *goquery.Selection) {
		val := strings.TrimSpace(s.Find(".cov-kpi-value").Text())
		label := strings.TrimSpace(s.Find(".cov-kpi-label").Text())
		gotKPI[label] = val
	})
	// KPI tiles must agree with the VM StateCounts (never hardcoded numbers).
	wantKPI := map[string]string{
		"Working":        fmt.Sprintf("%d", rep.StateCounts["ok"]),
		"Missing":        fmt.Sprintf("%d", rep.StateCounts["missing"]),
		"Planned":        fmt.Sprintf("%d", rep.StateCounts["held_pending_slice"]),
		"Not applicable": fmt.Sprintf("%d", rep.StateCounts["by_design"]),
	}
	for label, want := range wantKPI {
		if gotKPI[label] != want {
			t.Errorf("KPI tile %q = %q, want %q (VM StateCounts)", label, gotKPI[label], want)
		}
	}
	for _, label := range []string{"Working", "Missing", "Planned", "Not applicable"} {
		if _, ok := gotKPI[label]; !ok {
			t.Errorf("KPI tile label %q missing (got %v)", label, gotKPI)
		}
	}

	// Cross-check: the matrix table has exactly as many ok-labelled cells as
	// the ok KPI, and 100 data cells total.
	cells := doc.Find("main table.cov-table td[data-cell]")
	if cells.Length() != 100 {
		t.Errorf("matrix data cells = %d, want 100", cells.Length())
	}
	okCells := 0
	cells.Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Find("span.cov-ok").Text()) == "working" {
			okCells++
		}
	})
	if okCells != rep.StateCounts["ok"] {
		t.Errorf("matrix ok cells = %d, KPI ok = %d", okCells, rep.StateCounts["ok"])
	}

	// All 8 tables stay in the HTML.
	if n := doc.Find("main table").Length(); n != 8 {
		t.Errorf("main table count = %d, want 8 (no table deleted)", n)
	}

	// Matrix + Missing + Planned stay outside <details>; verbose sections are
	// inside closed drawers.
	if n := doc.Find("main details table.cov-table").Length(); n != 0 {
		t.Errorf("matrix table must not sit inside <details>, found %d", n)
	}
	for _, label := range []string{"Missing", "Planned"} {
		sec := doc.Find("main section[aria-label='" + label + "']")
		if sec.Length() != 1 {
			t.Fatalf("section %q missing", label)
		}
		if sec.ParentsFiltered("details").Length() != 0 {
			t.Errorf("section %q must stay outside <details>", label)
		}
	}
	for _, label := range []string{"By design", "Surface definitions", "Gaps registry", "Serving layers"} {
		if n := doc.Find("main details section[aria-label='" + label + "']").Length(); n != 1 {
			t.Errorf("section %q inside <details> count = %d, want 1", label, n)
		}
	}
	drawers := doc.Find("main details.cov-drawer")
	if drawers.Length() != 4 {
		t.Errorf("coverage drawers = %d, want 4 (N/A by design, glossary, manifest gaps, serving layers)", drawers.Length())
	}
	drawers.Each(func(i int, s *goquery.Selection) {
		if _, open := s.Attr("open"); open {
			t.Errorf("drawer %d must be closed by default", i)
		}
	})

	// Missing KPI links to the Missing section anchor.
	if href, _ := doc.Find("main a.cov-kpi").Attr("href"); href != "#missing" {
		t.Errorf("missing KPI href = %q, want #missing", href)
	}
	if n := doc.Find("main section#missing[aria-label='Missing']").Length(); n != 1 {
		t.Errorf("Missing section anchor id=missing count = %d, want 1", n)
	}

	// Build/release provenance moved into the footer provenance drawer.
	footerProv := doc.Find("footer details.prov-drawer").Text()
	if !strings.Contains(footerProv, "Build 1.60.1.71619") {
		t.Errorf("footer provenance drawer missing build pin")
	}
	if !strings.Contains(footerProv, "1,000 statements") {
		t.Errorf("footer provenance drawer missing statement count")
	}
}
