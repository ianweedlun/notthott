package coverage_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"

	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/coverage"
)

// TestCoverageDesignKPIAndMobileAccordionsMatchMatrix guards the locked S6
// /coverage design: the 4 KPI tiles and the mobile per-type <details>
// accordions must be derived from the exact same matrix cell states the
// desktop matrix table renders. Nothing may be hardcoded or drift apart.
func TestCoverageDesignKPIAndMobileAccordionsMatchMatrix(t *testing.T) {
	isolateMapTestIcons(t)
	facts := mapTruthFacts()
	rep := coverage.BuildReport(facts)
	body, _ := serveCoverageHTML(t, plainFactsQuerier{facts: facts})
	doc := semtest.ParseHTML(t, body)

	// Matrix truth: 100 data cells, data-state multiset equals the VM.
	cells := doc.Find("main table.cov-table td[data-cell]")
	if cells.Length() != 100 {
		t.Fatalf("matrix data cells = %d, want 100", cells.Length())
	}
	stateByCell := map[string]string{}
	tdStateCounts := map[string]int{}
	tdStatusCounts := map[string]int{}
	rowStates := map[string]map[string]int{}
	rowLabels := map[string]string{}
	rowRecords := map[string]string{}
	kindOrder := []string{}

	doc.Find("main table.cov-table tr[data-kind]").Each(func(_ int, tr *goquery.Selection) {
		kind, _ := tr.Attr("data-kind")
		kindOrder = append(kindOrder, kind)
		rowLabels[kind] = strings.TrimSpace(tr.Find("th").First().Text())
		rowRecords[kind] = strings.TrimSpace(tr.Find("td").First().Text())
		rowStates[kind] = map[string]int{}
		tr.Find("td[data-cell]").Each(func(_ int, td *goquery.Selection) {
			cell, _ := td.Attr("data-cell")
			state, _ := td.Attr("data-state")
			status, _ := td.Attr("data-status")
			stateByCell[cell] = state
			tdStateCounts[state]++
			tdStatusCounts[status]++
			rowStates[kind][state]++
		})
	})
	for state, n := range rep.StateCounts {
		if tdStateCounts[state] != n {
			t.Errorf("matrix data-state %q = %d, VM StateCounts = %d", state, tdStateCounts[state], n)
		}
	}
	for _, kind := range kindOrder {
		for _, s := range []string{"nav", "search_api", "search_tab", "browse", "record", "record_api", "media_icon", "media_map", "media_model", "media_tooltip"} {
			ref := kind + "." + s
			c := rep.Matrix[kind][s]
			if got := tdStatusCounts[c.Status]; got == 0 {
				t.Errorf("matrix data-status %q for %s not rendered", c.Status, ref)
			}
			if stateByCell[ref] == "" {
				t.Errorf("matrix cell %s missing data-state", ref)
			}
		}
	}
	// data-status multiset must match the VM matrix Status values exactly.
	vmStatus := map[string]int{}
	for _, kind := range kindOrder {
		for _, s := range []string{"nav", "search_api", "search_tab", "browse", "record", "record_api", "media_icon", "media_map", "media_model", "media_tooltip"} {
			vmStatus[rep.Matrix[kind][s].Status]++
		}
	}
	for status, n := range vmStatus {
		if tdStatusCounts[status] != n {
			t.Errorf("matrix data-status %q count = %d, VM matrix = %d", status, tdStatusCounts[status], n)
		}
	}

	// KPI tiles: numbers must equal matrix data-state counts and sum to all cells.
	kpis := doc.Find("main .cov-kpis .cov-kpi")
	if kpis.Length() != 4 {
		t.Fatalf("KPI tiles = %d, want 4", kpis.Length())
	}
	labelState := map[string]string{
		"Working":        "ok",
		"Missing":        "missing",
		"Planned":        "held_pending_slice",
		"Not applicable": "by_design",
	}
	kpiSum := 0
	kpis.Each(func(_ int, s *goquery.Selection) {
		label := strings.TrimSpace(s.Find(".cov-kpi-label").Text())
		val := strings.TrimSpace(s.Find(".cov-kpi-value").Text())
		state, ok := labelState[label]
		if !ok {
			t.Errorf("unexpected KPI label %q", label)
			return
		}
		want := fmt.Sprintf("%d", tdStateCounts[state])
		if val != want {
			t.Errorf("KPI %q = %s, want %s (matrix data-state count)", label, val, want)
		}
		var n int
		if _, err := fmt.Sscanf(val, "%d", &n); err == nil {
			kpiSum += n
		}
	})
	if kpiSum != cells.Length() {
		t.Errorf("KPI numbers sum to %d, want %d matrix data cells", kpiSum, cells.Length())
	}

	// Mobile accordions: one per matrix row, same labels/records/statuses.
	accs := doc.Find("main .cov-mob-list details.type-acc")
	if accs.Length() != len(kindOrder) {
		t.Fatalf("mobile accordions = %d, want %d (matrix rows)", accs.Length(), len(kindOrder))
	}
	accTotals := map[string]int{}
	accWorking := map[string]int{}
	accMissing := map[string]int{}
	accPlanned := map[string]int{}
	accNA := map[string]int{}
	accs.Each(func(i int, d *goquery.Selection) {
		if i >= len(kindOrder) {
			return
		}
		kind := kindOrder[i]
		if got := strings.TrimSpace(d.Find("summary .ta-name").Text()); got != rowLabels[kind] {
			t.Errorf("accordion %d name = %q, want matrix row label %q", i, got, rowLabels[kind])
		}
		if got := strings.TrimSpace(d.Find("summary .ta-rec").Text()); got != rowRecords[kind] {
			t.Errorf("accordion %d records = %q, want matrix Records %q", i, got, rowRecords[kind])
		}
		frows := d.Find("dl.ta-dl .fkv-row")
		if frows.Length() != 10 {
			t.Errorf("accordion %s feature rows = %d, want 10", kind, frows.Length())
		}
		frows.Each(func(_ int, r *goquery.Selection) {
			dt := strings.TrimSpace(r.Find("dt").Text())
			dd := strings.TrimSpace(r.Find("dd").Text())
			if dt == "" {
				t.Errorf("accordion %s has empty feature label", kind)
			}
			state := ""
			for st, lbl := range rep.StateLabels {
				if dd == lbl {
					state = st
				}
			}
			if state == "" {
				t.Errorf("accordion %s status word %q not a known state label", kind, dd)
				return
			}
			accTotals[kind]++
			switch state {
			case "ok":
				accWorking[kind]++
			case "missing":
				accMissing[kind]++
			case "held_pending_slice":
				accPlanned[kind]++
			case "by_design":
				accNA[kind]++
			}
		})
		// Per-row accordion counts must equal the matrix row's data-state counts.
		for state, got := range map[string]int{
			"ok":                 accWorking[kind],
			"missing":            accMissing[kind],
			"held_pending_slice": accPlanned[kind],
			"by_design":          accNA[kind],
		} {
			if want := rowStates[kind][state]; got != want {
				t.Errorf("accordion %s %s count = %d, matrix row data-state count = %d", kind, state, got, want)
			}
		}
		// Summary pills must agree with the computed counts.
		pills := d.Find("summary .ta-pills").Text()
		wantWorking := fmt.Sprintf("%d/%d working", rowStates[kind]["ok"], rowStates[kind]["ok"]+rowStates[kind]["missing"]+rowStates[kind]["held_pending_slice"]+rowStates[kind]["by_design"])
		if !strings.Contains(pills, wantWorking) {
			t.Errorf("accordion %s summary pills = %q, want %q", kind, pills, wantWorking)
		}
		if rowStates[kind]["missing"] > 0 && !strings.Contains(pills, fmt.Sprintf("%d missing", rowStates[kind]["missing"])) {
			t.Errorf("accordion %s summary pills = %q, want %d missing", kind, pills, rowStates[kind]["missing"])
		}
		if rowStates[kind]["held_pending_slice"] > 0 && !strings.Contains(pills, fmt.Sprintf("%d planned", rowStates[kind]["held_pending_slice"])) {
			t.Errorf("accordion %s summary pills = %q, want %d planned", kind, pills, rowStates[kind]["held_pending_slice"])
		}
	})

	// Sum of accordion status counts across all rows equals matrix data-state counts.
	accAll := map[string]int{}
	for kind := range rowStates {
		accAll["ok"] += accWorking[kind]
		accAll["missing"] += accMissing[kind]
		accAll["held_pending_slice"] += accPlanned[kind]
		accAll["by_design"] += accNA[kind]
		if accTotals[kind] != len(rowStates[kind]) && accTotals[kind] != 0 {
			// rowStates counts include every data cell; kindOrder guarantees 10
			if accTotals[kind] != 10 {
				t.Errorf("accordion %s total rows = %d, want 10", kind, accTotals[kind])
			}
		}
	}
	for state, want := range tdStateCounts {
		if got := accAll[state]; got != want {
			t.Errorf("all accordions %q = %d, matrix data-state = %d", state, got, want)
		}
	}

	// VM accordion view model must carry the same per-row counts.
	if len(rep.TypeAccordions) != len(kindOrder) {
		t.Fatalf("rep.TypeAccordions = %d, want %d", len(rep.TypeAccordions), len(kindOrder))
	}
	for i, row := range rep.TypeAccordions {
		kind := kindOrder[i]
		if row.Working != rowStates[kind]["ok"] || row.Missing != rowStates[kind]["missing"] ||
			row.Planned != rowStates[kind]["held_pending_slice"] || row.NotApplicable != rowStates[kind]["by_design"] {
			t.Errorf("VM accordion %s counts = %+v, want matrix row %v", kind, row, rowStates[kind])
		}
		if row.Total != 10 || row.Working+row.Missing+row.Planned+row.NotApplicable != row.Total {
			t.Errorf("VM accordion %s totals broken: %+v", kind, row)
		}
	}
}
