package home

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// curatedStubQuerier extends mockQuerier with the optional CuratedQuerier so
// the hermetic home page renders the curated primaries + scope chips.
type curatedStubQuerier struct {
	mockQuerier
	curated map[string]int64
}

func (m curatedStubQuerier) QueryCuratedCounts(context.Context) (map[string]int64, error) {
	return m.curated, nil
}

// liveMeasuredCounts is the raw public.entities row-count map measured at the
// pinned prod DB (oracle_v3_f1_b777b9da, build 1.60.1.71619, 2026-12-29).
func liveMeasuredCounts() map[string]int64 {
	return map[string]int64{
		"quest":    6362,
		"spell":    33200,
		"item":     32104,
		"npc":      15817,
		"object":   14716,
		"zone":     1460,
		"dungeon":  48,
		"item_set": 545,
		"talent":   432,
		"title":    41,
		"mount":    144,
		"holiday":  23,
		"faction":  253,
	}
}

// ruledCuratedCounts are the orchestrator-ruled curated primaries (2026-12-29),
// each verified live against the pinned prod DB by curatedCountsSQL.
func ruledCuratedCounts() map[string]int64 {
	return map[string]int64{
		"zone":    45,
		"faction": 73,
		"item":    26169,
		"spell":   32099,
		"title":   40,
		"mount":   139,
		"holiday": 15,
		"dungeon": 47,
	}
}

func serveCuratedHome(t *testing.T, counts, curated map[string]int64) (*httptest.ResponseRecorder, *goquery.Document) {
	t.Helper()
	q := curatedStubQuerier{
		mockQuerier: mockQuerier{counts: counts, meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 870588}},
		curated:     curated,
	}
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
		})
	}
	h := platform.NewRouterWithPinger(okPinger{}, mw, Routes())
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	return rec, doc
}

func TestCuratedPrimariesAndScopeChips(t *testing.T) {
	rec, doc := serveCuratedHome(t, liveMeasuredCounts(), ruledCuratedCounts())
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d; body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	// Every curated primary replaces the raw figure on its card.
	wantPrimary := map[string]string{
		"zone":    "45",
		"faction": "73",
		"item":    "26,169",
		"spell":   "32,099",
		"title":   "40",
		"mount":   "139",
		"holiday": "15",
		"dungeon": "47",
	}
	for kind, want := range wantPrimary {
		sel := doc.Find(`.icount[data-count-kind="` + kind + `"]`)
		if sel.Length() != 1 {
			t.Fatalf("card for kind %s: icount count = %d, want 1", kind, sel.Length())
		}
		if got := strings.TrimSpace(sel.Text()); got != want {
			t.Errorf("curated primary for %s = %q, want %q", kind, got, want)
		}
	}

	// Uncurated kinds keep their raw count (quests stay the world-layer union).
	for kind, want := range map[string]string{"quest": "6,362", "npc": "15,817", "object": "14,716", "item_set": "545", "talent": "432"} {
		sel := doc.Find(`.icount[data-count-kind="` + kind + `"]`)
		if got := strings.TrimSpace(sel.Text()); got != want {
			t.Errorf("raw count for %s = %q, want %q (unchanged this slice)", kind, got, want)
		}
	}

	// Cards without a count keep the Browse label (vendors, races, pets).
	for _, label := range []string{"Vendors", "Races"} {
		var found bool
		doc.Find(".intent-card").Each(func(_ int, s *goquery.Selection) {
			if strings.TrimSpace(s.Find(".iname").Text()) == label {
				found = true
				if got := strings.TrimSpace(s.Find(".icount").Text()); got != "Browse" {
					t.Errorf("%s card count = %q, want Browse", label, got)
				}
			}
		})
		if !found {
			t.Errorf("%s card not found", label)
		}
	}

	// Scope chips: one closed <details> per curated card + the talents note,
	// each beside its card, JS-off intact (no open attribute, server-rendered).
	chips := doc.Find("details.iscope")
	if chips.Length() != 9 {
		t.Fatalf("scope chips = %d, want 9 (8 curated kinds + talents note)", chips.Length())
	}
	wantRaw := map[string]string{
		"zone":    "1,460 client areas",
		"faction": "253 client rows",
		"item":    "32,104 client rows",
		"spell":   "33,200 client rows",
		"title":   "41 client rows",
		"mount":   "144 client rows",
		"holiday": "23 client rows",
		"dungeon": "48 client rows",
	}
	chips.Each(func(_ int, s *goquery.Selection) {
		kind, _ := s.Attr("data-scope-kind")
		if _, ok := s.Attr("open"); ok {
			t.Errorf("scope chip for %s must render closed", kind)
		}
		summary := strings.TrimSpace(s.Find("summary").Text())
		if summary != "scope" {
			t.Errorf("scope chip summary for %s = %q, want short 'scope'", kind, summary)
		}
		bodyText := strings.TrimSpace(s.Find("p").Text())
		if want, ok := wantRaw[kind]; ok {
			if !strings.Contains(bodyText, want) {
				t.Errorf("scope chip for %s = %q, want raw disclosure containing %q", kind, bodyText, want)
			}
		}
		if kind == "talent" && !strings.Contains(bodyText, "Forever talents from the pinned client Trait tables") {
			t.Errorf("talents scope chip = %q, want the Trait-table provenance note", bodyText)
		}
	})

	// OD-2 exclusions are disclosed, not silently dropped.
	for kind, frag := range map[string]string{
		"zone":    "excludes capital cities and instanced battlegrounds",
		"faction": "excludes one client test row",
		"item":    "excludes test and placeholder names",
		"mount":   "excludes unnamed rows",
	} {
		if !strings.Contains(body, frag) {
			t.Errorf("missing OD-2 exclusion disclosure for %s: %q", kind, frag)
		}
	}

	// Density: the closed chips keep the home page inside the untouched 235
	// Reading pin (C2=B: only the short summary counts as Method M reading).
	counts := semtest.MeasureHTML(body)
	if err := semtest.CheckBudget(counts, 235, 0); err != nil {
		t.Fatalf("home density budget failed: %v (counts=%+v)", err, counts)
	}
	if counts.ClosedDetails < 9 {
		t.Errorf("closed details = %d, want >= 9 scope chips", counts.ClosedDetails)
	}
	t.Logf("curated home density counts: %+v", counts)
}

func TestCuratedFallbackWithoutCuratedQuerier(t *testing.T) {
	// Hermetic stubs that do not implement CuratedQuerier keep the raw counts
	// and render no scope chips (the legacy rendering is unchanged).
	q := mockQuerier{counts: map[string]int64{
		"quest": 6362, "item": 32104, "npc": 15817, "object": 14716,
		"zone": 1460, "talent": 432,
	}}
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
		})
	}
	h := platform.NewRouterWithPinger(okPinger{}, mw, Routes())
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d", rec.Code)
	}
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if got := strings.TrimSpace(doc.Find(`.icount[data-count-kind="item"]`).Text()); got != "32,104" {
		t.Errorf("item fallback count = %q, want raw 32,104", got)
	}
	// No curated-kind scope chips without a CuratedQuerier; the talents
	// provenance note still renders because it needs no curated figure.
	chips := doc.Find("details.iscope")
	if chips.Length() != 1 {
		t.Errorf("scope chips without curated data = %d, want 1 (talents note only)", chips.Length())
	}
	if kind, _ := chips.First().Attr("data-scope-kind"); chips.Length() == 1 && kind != "talent" {
		t.Errorf("scope chip kind = %q, want talent", kind)
	}
}

func TestApplyCardCountRules(t *testing.T) {
	// Curated kind: primary = curated, scope chip composed from both figures.
	ic := IntentCard{}
	applyCardCount(&ic, "zone", map[string]int64{"zone": 1460}, map[string]int64{"zone": 45})
	if ic.CountText != "45" || !ic.HasCount || ic.CountKind != "zone" {
		t.Fatalf("curated card = %+v", ic)
	}
	if !ic.HasScope || ic.ScopeSummary != "scope" || ic.ScopeBody != "45 world zones · 1,460 client areas · excludes capital cities and instanced battlegrounds" {
		t.Fatalf("curated scope chip = %+v", ic)
	}

	// Missing curated entry falls back to the raw count with no chip.
	ic2 := IntentCard{}
	applyCardCount(&ic2, "zone", map[string]int64{"zone": 1460}, nil)
	if ic2.CountText != "1,460" || ic2.HasScope {
		t.Fatalf("fallback card = %+v", ic2)
	}

	// Talents: raw count kept, provenance note attached, no count change.
	ic3 := IntentCard{}
	applyCardCount(&ic3, "talent", map[string]int64{"talent": 432}, nil)
	if ic3.CountText != "432" || !ic3.HasScope || ic3.ScopeBody != "432 Forever talents from the pinned client Trait tables (not the residual Classic-Era Talent/TalentTab rows)" {
		t.Fatalf("talent card = %+v", ic3)
	}

	// Missing raw count entirely: Browse, never invented values.
	ic4 := IntentCard{CountText: "Browse"}
	applyCardCount(&ic4, "zone", nil, map[string]int64{"zone": 45})
	if ic4.CountText != "Browse" || ic4.HasCount || ic4.HasScope {
		t.Fatalf("missing-raw card = %+v", ic4)
	}
}
