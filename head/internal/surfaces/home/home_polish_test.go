package home

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestHomeHeroCopyAndQuietDataScope pins presentation polish C: the hero shows
// one calm human line, and the stacked meta/provenance sentences (search hint,
// trust line, raw DB statement counts) move intact into the collapsed Data
// scope details below the browse grid.
func TestHomeHeroCopyAndQuietDataScope(t *testing.T) {
	rec, doc := serveCuratedHome(t, liveMeasuredCounts(), ruledCuratedCounts())
	if rec.Code != 200 {
		t.Fatalf("GET / status = %d; body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	// 1. One calm hero subtitle line.
	sub := strings.Join(strings.Fields(doc.Find("p.sub").Text()), " ")
	if want := "Reference for WoW: Forever — items, spells, quests, NPCs and more."; sub != want {
		t.Errorf("p.sub = %q, want %q", sub, want)
	}

	// 2. Stacked meta/provenance sentences are not visible outside <details>.
	vis := goquery.CloneDocument(doc)
	vis.Find("details").Remove()
	visibleText := vis.Text()
	for _, banned := range []string{
		"every answer cites its source",
		"Deterministic answers — never written by an AI",
		"statements ·",
		"search kinds",
		"Search covers items",
	} {
		if strings.Contains(visibleText, banned) {
			t.Errorf("visible page text still contains %q outside <details>", banned)
		}
	}

	// 3. The shared Counts & scope disclosure is closed and carries the
	// preserved strings, the consolidated per-card scope entries, and the
	// DB-metrics paragraph with its data-* attributes intact.
	scope := doc.Find("details.data-scope.counts-scope")
	if scope.Length() != 1 {
		t.Fatalf("details.data-scope.counts-scope count = %d, want 1", scope.Length())
	}
	if _, open := scope.Attr("open"); open {
		t.Error("details.data-scope must render closed")
	}
	if got := strings.TrimSpace(scope.Find("summary").Text()); got != "Counts & scope" {
		t.Errorf("data-scope summary = %q, want Counts & scope", got)
	}
	scopeText := strings.Join(strings.Fields(scope.Text()), " ")
	for _, want := range []string{
		"Search covers items, spells, quests, NPCs, vendors, trainers, and objects by name or ID, or ask a question.",
		"No ads, no third-party scripts, no trackers, no news feed. Deterministic answers — never written by an AI. Data from the pinned WoW Forever client build.",
		"870,588 statements",
		"13 search kinds",
	} {
		if !strings.Contains(scopeText, want) {
			t.Errorf("data-scope contents missing %q (got %q)", want, scopeText)
		}
	}
	bstats := scope.Find("p.bstats")
	if bstats.Length() != 1 {
		t.Fatalf("data-scope p.bstats count = %d, want 1", bstats.Length())
	}
	for attr, want := range map[string]string{
		"data-statements": "870588",
		"data-kinds":      "13",
		"data-surfaces":   "",
	} {
		got, _ := bstats.Attr(attr)
		if want != "" && got != want {
			t.Errorf("p.bstats %s = %q, want %q", attr, got, want)
		}
		if want == "" && got == "" {
			t.Errorf("p.bstats %s missing", attr)
		}
	}

	// 4. Every browse cell is a pure card (one card anchor, no inline scope
	// disclosure); all 9 scope entries live inside the single shared
	// Counts & scope details below the grid. Card count stays unchanged (22).
	cells := doc.Find(".intent-cell")
	if cells.Length() != 22 {
		t.Fatalf(".intent-cell count = %d, want 22 (unchanged browse card count)", cells.Length())
	}
	if got := doc.Find(".intent-card").Length(); got != cells.Length() {
		t.Errorf(".intent-card count = %d, want %d (one per cell)", got, cells.Length())
	}
	cells.Each(func(i int, s *goquery.Selection) {
		if s.Find(".intent-card").Length() != 1 {
			t.Errorf("intent-cell %d: .intent-card count = %d, want 1", i, s.Find(".intent-card").Length())
		}
		if s.Find("details, summary, .iscope, .iscope-slot").Length() != 0 {
			t.Errorf("intent-cell %d: inline disclosure markup count = %d, want 0", i, s.Find("details, summary, .iscope, .iscope-slot").Length())
		}
	})
	entries := doc.Find("details.data-scope.counts-scope .scope-entry[data-scope-kind]")
	if entries.Length() != 9 {
		t.Fatalf("scope entries inside shared details = %d, want 9", entries.Length())
	}
	if got := doc.Find(".scope-entry[data-scope-kind]").Length(); got != entries.Length() {
		t.Errorf("scope entries outside shared details = %d, want 0", got-entries.Length())
	}
	if got := doc.Find("details.iscope, .iscope-slot").Length(); got != 0 {
		t.Errorf("legacy per-card scope markup count = %d, want 0", got)
	}

	// 5. Density budget still holds with the scope details closed.
	counts := semtest.MeasureHTML(body)
	if err := semtest.CheckBudget(counts, 235, 0); err != nil {
		t.Fatalf("home density budget failed: %v (counts=%+v)", err, counts)
	}
}
