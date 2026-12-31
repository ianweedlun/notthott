package whatsnew

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// TestDesignS8BWhatsNewDashboardLayout pins the owner-locked S8 B Dashboard
// Workspace structure on /whats-new (2026-12-30): a 5-card KPI strip computed
// from held kind summary rows, the kind filter form, an unframed two-column
// pair grid holding New finds (left) and Changed (right), the full-width Kind
// coverage table below it, and the bottom drawers.
func TestDesignS8BWhatsNewDashboardLayout(t *testing.T) {
	setupEnv(t)
	h := newTestRouter(sampleQuerier())
	rec, doc := get(t, h, "/whats-new")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}

	// --- KPI strip: 5 cards, one per held kind, in display order. ---
	wantKinds := []string{"item", "spell", "quest", "npc", "object"}
	wantLabels := []string{"Items", "Spells", "Quests", "NPCs", "Objects"}
	kpis := doc.Find(".wn-kpis a.wn-kpi")
	if kpis.Length() != len(wantKinds) {
		t.Fatalf("KPI card count = %d, want %d", kpis.Length(), len(wantKinds))
	}
	kpis.Each(func(i int, s *goquery.Selection) {
		if i >= len(wantKinds) {
			return
		}
		kind := wantKinds[i]
		if got := s.AttrOr("data-kpi-kind", ""); got != kind {
			t.Errorf("KPI %d kind = %q, want %q", i, got, kind)
		}
		if got, _ := s.Attr("href"); got != "/diff?kind="+kind {
			t.Errorf("KPI %d href = %q, want /diff?kind=%s", i, got, kind)
		}
		if got := strings.TrimSpace(s.Find(".wn-kpi-k").Text()); got != wantLabels[i] {
			t.Errorf("KPI %d label = %q, want %q", i, got, wantLabels[i])
		}
		if got := strings.TrimSpace(s.Find(".wn-kpi-s").Text()); got != "new in Forever" {
			t.Errorf("KPI %d sublabel = %q, want new in Forever", i, got)
		}
		// The KPI number must equal the same kind's only_live coverage cell,
		// formatted identically (no hardcoded counts in the template).
		cell := doc.Find(`[data-coverage-kind="` + kind + `"] td[data-cell-verdict="only_live"]`)
		if cell.Length() != 1 {
			t.Fatalf("missing only_live coverage cell for %s", kind)
		}
		raw := cell.AttrOr("data-cell-count", "")
		if got := strings.TrimSpace(s.Find(".wn-kpi-v").Text()); got != strings.ReplaceAll(raw, ",", "") && got != raw {
			t.Errorf("KPI %d count = %q, does not match coverage cell data-cell-count %q", i, got, raw)
		}
		if strings.ReplaceAll(strings.TrimSpace(s.Find(".wn-kpi-v").Text()), ",", "") != raw {
			t.Errorf("KPI %d count digits = %q, want %q", i, s.Find(".wn-kpi-v").Text(), raw)
		}
	})

	// --- Pair grid: unframed wrapper with New finds then Changed. ---
	grid := doc.Find(".wn-pair-grid")
	if grid.Length() != 1 {
		t.Fatalf(".wn-pair-grid count = %d, want 1", grid.Length())
	}
	if cls, _ := grid.Attr("class"); strings.Contains(cls, "wn-card") || strings.Contains(cls, "wn-cov") || strings.Contains(cls, "panel") {
		t.Errorf("pair grid wrapper must be unframed, got class %q", cls)
	}
	cols := grid.ChildrenFiltered("section")
	if cols.Length() != 2 {
		t.Fatalf("pair grid direct section children = %d, want 2", cols.Length())
	}
	if got, _ := cols.Eq(0).Attr("id"); got != "new-finds" {
		t.Errorf("pair grid left column id = %q, want new-finds", got)
	}
	if got, _ := cols.Eq(1).Attr("id"); got != "changed" {
		t.Errorf("pair grid right column id = %q, want changed", got)
	}
	// Every per-kind new/changed block sits inside the pair grid, and the
	// data-section attributes stay on the per-kind blocks (not the wrappers).
	if n := grid.Find(`[data-section="new"]`).Length(); n != 5 {
		t.Errorf("new kind blocks inside pair grid = %d, want 5", n)
	}
	if n := grid.Find(`[data-section="changed"]`).Length(); n != 5 {
		t.Errorf("changed kind blocks inside pair grid = %d, want 5", n)
	}
	if doc.Find(`[data-section="new"]`).Length() != 5 || doc.Find(`[data-section="changed"]`).Length() != 5 {
		t.Errorf("data-section attributes must live only on per-kind blocks")
	}
	if doc.Find(`section#new-finds[data-section]`).Length() != 0 || doc.Find(`section#changed[data-section]`).Length() != 0 {
		t.Errorf("outer section wrappers must not carry data-section")
	}

	// --- Kind coverage sits below the pair grid, not nested in any card block. ---
	cov := doc.Find(`section#kind-coverage`)
	if cov.Length() != 1 {
		t.Fatalf("section#kind-coverage count = %d, want 1", cov.Length())
	}
	if cov.ParentsFiltered(`.wn-pair-grid`).Length() != 0 {
		t.Errorf("kind coverage must not be inside the pair grid")
	}
	if cov.Find(`table.wn-summary-table`).Length() != 1 {
		t.Errorf("kind coverage must hold exactly one table.wn-summary-table")
	}
	if cov.ParentsFiltered(`.wn-kind-block`).Length() != 0 {
		t.Errorf("kind coverage table must not be nested inside a kind block")
	}
	if doc.Find(`.wn-summary-table`).Length() != 1 {
		t.Errorf(".wn-summary-table count = %d, want 1", doc.Find(`.wn-summary-table`).Length())
	}
	for _, id := range []string{"new-finds", "changed", "kind-coverage", "build-changelog", "buffs-nerfs"} {
		if n := doc.Find(`section#` + id).Length(); n != 1 {
			t.Errorf("section#%s count = %d, want 1", id, n)
		}
	}
	two := doc.Find(`.wn-two-grid > section`)
	if two.Length() != 2 {
		t.Errorf(".wn-two-grid direct section count = %d, want 2", two.Length())
	}

	// --- Kind filter form keeps the exact 6 option values in DOM order. ---
	form := doc.Find(`form.wn-bfilters select[name="kind"]`)
	if form.Length() != 1 {
		t.Fatalf("kind filter select count = %d, want 1", form.Length())
	}
	var wantOpts = []string{"", "item", "spell", "quest", "npc", "object"}
	var gotOpts []string
	form.Find("option").Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("value")
		gotOpts = append(gotOpts, v)
	})
	if strings.Join(gotOpts, "|") != strings.Join(wantOpts, "|") {
		t.Errorf("kind filter option values = %v, want %v", gotOpts, wantOpts)
	}

	// --- Changed summaries keep their live label + changed-count text. ---
	for _, want := range []string{"Items (2 changed)", "Spells (1 changed)", "Quests (0 changed)", "NPCs (0 changed)", "Objects (0 changed)"} {
		found := false
		doc.Find(`details.wn-changed-details > summary`).Each(func(_ int, s *goquery.Selection) {
			if strings.Contains(strings.Join(strings.Fields(s.Text()), " "), want) {
				found = true
			}
		})
		if !found {
			t.Errorf("changed summary %q missing", want)
		}
	}
}

// TestDesignS8BWhatsNewCoverageCellTextMatchesAttr pins that every coverage
// cell's visible number is the comma-formatted form of its data-cell-count
// attribute (the attribute is the exact integer string).
func TestDesignS8BWhatsNewCoverageCellTextMatchesAttr(t *testing.T) {
	setupEnv(t)
	h := newTestRouter(sampleQuerier())
	rec, doc := get(t, h, "/whats-new")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if n := doc.Find(`[data-coverage-kind]`).Length(); n != 5 {
		t.Fatalf("coverage rows = %d, want 5", n)
	}
	cells := 0
	doc.Find(`[data-coverage-kind] td[data-cell-verdict]`).Each(func(_ int, s *goquery.Selection) {
		cells++
		raw := s.AttrOr("data-cell-count", "")
		text := strings.TrimSpace(s.Text())
		if strings.ReplaceAll(text, ",", "") != raw {
			t.Errorf("coverage cell text %q does not strip-commas to data-cell-count %q", text, raw)
		}
		if raw == "" || strings.TrimSpace(raw) != raw || strings.Contains(raw, ",") {
			t.Errorf("data-cell-count %q is not a bare integer string", raw)
		}
	})
	if cells != 15 {
		t.Errorf("coverage verdict cells = %d, want 15 (5 kinds x 3 verdicts)", cells)
	}
}

// TestDesignS8BWhatsNewFilteredKeepsStripAndCoverage pins that a kind-filtered
// view keeps the 5 KPI cards and the 5-row coverage table while restricting the
// per-kind New finds and Changed blocks to the selected kind.
func TestDesignS8BWhatsNewFilteredKeepsStripAndCoverage(t *testing.T) {
	setupEnv(t)
	h := newTestRouter(sampleQuerier())
	rec, doc := get(t, h, "/whats-new?kind=spell")
	if rec.Code != http.StatusOK {
		t.Fatalf("filtered status = %d", rec.Code)
	}
	if n := doc.Find(`.wn-kpis a.wn-kpi`).Length(); n != 5 {
		t.Errorf("filtered KPI cards = %d, want 5", n)
	}
	if n := doc.Find(`[data-coverage-kind]`).Length(); n != 5 {
		t.Errorf("filtered coverage rows = %d, want 5", n)
	}
	if n := doc.Find(`[data-section="new"]`).Length(); n != 1 {
		t.Errorf("filtered new blocks = %d, want 1", n)
	}
	if n := doc.Find(`[data-section="new"][data-kind="spell"]`).Length(); n != 1 {
		t.Errorf("filtered spell new block missing")
	}
	if n := doc.Find(`[data-section="changed"]`).Length(); n != 1 {
		t.Errorf("filtered changed blocks = %d, want 1", n)
	}
	if n := doc.Find(`[data-section="changed"][data-kind="spell"]`).Length(); n != 1 {
		t.Errorf("filtered spell changed block missing")
	}
	sel := doc.Find(`form.wn-bfilters select[name="kind"] option[value="spell"]`)
	if sel.Length() != 1 {
		t.Fatalf("spell option missing")
	}
	if _, ok := sel.Attr("selected"); !ok {
		t.Errorf("filtered select does not keep spell selected")
	}
	// KPI and coverage links stay full-width and intact when filtered.
	var gotHrefs []string
	doc.Find(`.wn-kpis a.wn-kpi`).Each(func(_ int, s *goquery.Selection) {
		v, _ := s.Attr("href")
		gotHrefs = append(gotHrefs, v)
	})
	wantHrefs := "/diff?kind=item|/diff?kind=spell|/diff?kind=quest|/diff?kind=npc|/diff?kind=object"
	if strings.Join(gotHrefs, "|") != wantHrefs {
		t.Errorf("filtered KPI hrefs = %v, want %s", gotHrefs, wantHrefs)
	}
}
