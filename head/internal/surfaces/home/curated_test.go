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
// pinned prod DB (oracle_v3_f1_b777b9da, build 1.60.1.71619, 2026-12-29). The
// talent entry is the residual Classic-Era Talent set (432); the homepage talent
// card renders the /talents-derived statement-model total (467) from
// QueryTalentCount, not this raw figure.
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

// derivedTalentCount is the /talents overview talent total from the statement
// model (the rebuilt Trait* set), as opposed to the raw 432 public.entities
// residual. Tests supply it through QueryTalentCount.
const derivedTalentCount int64 = 467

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
		mockQuerier: mockQuerier{
			counts:      counts,
			meta:        oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 870588},
			talentCount: derivedTalentCount,
		},
		curated: curated,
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

	// Every card shows the linked destination index total (fresh-eyes P0-7),
	// which is the same raw public.entities count as the destination page's
	// "Showing … of N results" line; the curated in-game population is
	// disclosed in the Counts & scope drawer, not shown as the card figure.
	wantPrimary := map[string]string{
		"zone":    "1,460",
		"faction": "253",
		"item":    "32,104",
		"spell":   "33,200",
		"title":   "41",
		"mount":   "144",
		"holiday": "23",
		"dungeon": "48",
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
	// Talents is the one exception: its card renders the /talents-derived
	// statement-model total (467), not the raw public.entities 432 residual —
	// see TestTalentCardUsesDerivedCountNotLegacy for the negative control.
	for kind, want := range map[string]string{"quest": "6,362", "npc": "15,817", "object": "14,716", "item_set": "545", "talent": "467"} {
		sel := doc.Find(`.icount[data-count-kind="` + kind + `"]`)
		if got := strings.TrimSpace(sel.Text()); got != want {
			t.Errorf("count for %s = %q, want %q", kind, got, want)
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

	// Scope disclosures: one labelled entry per curated card + the talents
	// note, consolidated inside the single shared Counts & scope <details>
	// below the browse grid (no dangling per-card chips), closed by default,
	// JS-off intact (server-rendered).
	shared := doc.Find("details.data-scope.counts-scope")
	if shared.Length() != 1 {
		t.Fatalf("details.data-scope.counts-scope count = %d, want 1", shared.Length())
	}
	if _, open := shared.Attr("open"); open {
		t.Error("shared Counts & scope details must render closed")
	}
	if got := doc.Find(".intent-card details, .intent-card summary, .iscope-slot").Length(); got != 0 {
		t.Errorf("cards still carry inline scope disclosures: %d", got)
	}
	chips := shared.Find(".scope-entry[data-scope-kind]")
	if chips.Length() != 9 {
		t.Fatalf("scope entries inside shared details = %d, want 9 (8 curated kinds + talents note)", chips.Length())
	}
	if got := doc.Find(".scope-entry[data-scope-kind]").Length(); got != chips.Length() {
		t.Errorf("scope entries outside shared details = %d, want 0", got-chips.Length())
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
	wantLabel := map[string]string{
		"zone":    "Zones",
		"faction": "Reputation",
		"item":    "Items",
		"spell":   "Spells",
		"title":   "Titles",
		"mount":   "Mounts",
		"holiday": "Events",
		"dungeon": "Dungeons",
		"talent":  "Talents",
	}
	chips.Each(func(_ int, s *goquery.Selection) {
		kind, _ := s.Attr("data-scope-kind")
		if label := strings.TrimSpace(s.Find("strong.scope-label").Text()); label != wantLabel[kind] {
			t.Errorf("scope entry %s label = %q, want %q", kind, label, wantLabel[kind])
		}
		bodyText := strings.TrimSpace(s.Find("p").Text())
		if want, ok := wantRaw[kind]; ok {
			if !strings.Contains(bodyText, want) {
				t.Errorf("scope entry for %s = %q, want raw disclosure containing %q", kind, bodyText, want)
			}
		}
		if kind == "talent" && !strings.Contains(bodyText, "467 Forever talents from the pinned client Trait tables") {
			t.Errorf("talents scope entry = %q, want the 467 Trait-table provenance note", bodyText)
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
	if counts.ClosedDetails < 1 {
		t.Errorf("closed details = %d, want >= 1 (shared Counts & scope disclosure)", counts.ClosedDetails)
	}
	if counts.HiddenInClosedDetails == 0 {
		t.Error("hidden_in_closed_details = 0, want the scope disclosures hidden while collapsed")
	}
	t.Logf("curated home density counts: %+v", counts)
}

func TestCuratedFallbackWithoutCuratedQuerier(t *testing.T) {
	// Hermetic stubs that do not implement CuratedQuerier keep raw counts for
	// curated kinds and render no scope chips; the talent card still renders the
	// /talents-derived total (467) with its provenance note.
	q := mockQuerier{counts: map[string]int64{
		"quest": 6362, "item": 32104, "npc": 15817, "object": 14716,
		"zone": 1460, "talent": 432,
	}, talentCount: derivedTalentCount}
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
	// No curated-kind scope entries without a CuratedQuerier; the talents
	// provenance note still renders inside the shared Counts & scope details
	// because it needs no curated figure.
	chips := doc.Find("details.data-scope.counts-scope .scope-entry[data-scope-kind]")
	if chips.Length() != 1 {
		t.Errorf("scope entries without curated data = %d, want 1 (talents note only)", chips.Length())
	}
	if kind, _ := chips.First().Attr("data-scope-kind"); chips.Length() == 1 && kind != "talent" {
		t.Errorf("scope entry kind = %q, want talent", kind)
	}
	// The fallback path must still render the derived talent total, not the raw
	// 432 entities count.
	if got := strings.TrimSpace(doc.Find(`.icount[data-count-kind="talent"]`).Text()); got != "467" {
		t.Errorf("talent fallback count = %q, want derived 467 (not raw 432)", got)
	}
	if body := strings.TrimSpace(doc.Find(`.scope-entry[data-scope-kind="talent"] p`).Text()); !strings.Contains(body, "467 Forever talents from the pinned client Trait tables") {
		t.Errorf("talent fallback note = %q, want the 467 Trait-table provenance note", body)
	}
}

func TestApplyCardCountRules(t *testing.T) {
	// Curated kind: primary is the destination total (fresh-eyes P0-7), and
	// the scope chip discloses the curated in-game population beside it.
	ic := IntentCard{}
	applyCardCount(&ic, "zone", map[string]int64{"zone": 1460}, map[string]int64{"zone": 45})
	if ic.CountText != "1,460" || !ic.HasCount || ic.CountKind != "zone" {
		t.Fatalf("curated card = %+v", ic)
	}
	if !ic.HasScope || ic.ScopeSummary != "scope" || ic.ScopeBody != "45 world zones · 1,460 client areas · excludes capital cities and instanced battlegrounds" {
		t.Fatalf("curated scope chip = %+v", ic)
	}

	// Missing curated entry keeps the destination total with no chip.
	ic2 := IntentCard{}
	applyCardCount(&ic2, "zone", map[string]int64{"zone": 1460}, nil)
	if ic2.CountText != "1,460" || ic2.HasScope {
		t.Fatalf("fallback card = %+v", ic2)
	}

	// Talents: the card renders the count it is given — the home path injects the
	// /talents-derived 467 here — with the Trait-table provenance note. The
	// raw 432 public.entities residual must never be the rendered figure; the
	// render-level negative control is TestTalentCardUsesDerivedCountNotLegacy.
	ic3 := IntentCard{}
	applyCardCount(&ic3, "talent", map[string]int64{"talent": derivedTalentCount}, nil)
	if ic3.CountText != "467" || !ic3.HasScope || ic3.ScopeBody != "467 Forever talents from the pinned client Trait tables (not the residual Classic-Era Talent/TalentTab rows)" {
		t.Fatalf("talent card = %+v", ic3)
	}

	// Missing raw count entirely: Browse, never invented values.
	ic4 := IntentCard{CountText: "Browse"}
	applyCardCount(&ic4, "zone", nil, map[string]int64{"zone": 45})
	if ic4.CountText != "Browse" || ic4.HasCount || ic4.HasScope {
		t.Fatalf("missing-raw card = %+v", ic4)
	}
}

// TestTalentCardUsesDerivedCountNotLegacy is the negative control for the
// homepage talent source. The stub supplies the raw public.entities talent
// count (432) and the /talents-derived statement-model total (467) through the
// two seam methods; the rendered card must carry the derived figure. If the
// home path ever falls back to the raw entities count, this test fails with 432.
func TestTalentCardUsesDerivedCountNotLegacy(t *testing.T) {
	q := mockQuerier{
		counts: map[string]int64{
			"talent": 432, // residual Classic-Era public.entities rows
			"item":   32104,
		},
		talentCount: derivedTalentCount, // /talents-derived Trait* set
		meta: oracle2.BuildMeta{
			TargetBuild:    "1.60.1.71619",
			StatementCount: 870588,
		},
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
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	sel := doc.Find(`.icount[data-count-kind="talent"]`)
	if sel.Length() != 1 {
		t.Fatalf("talent card count nodes = %d, want 1", sel.Length())
	}
	if got := strings.TrimSpace(sel.Text()); got != "467" {
		t.Fatalf("talent card count = %q, want the derived 467 (legacy 432 must not render)", got)
	}
	body := strings.TrimSpace(doc.Find(`.scope-entry[data-scope-kind="talent"] p`).Text())
	if !strings.Contains(body, "467 Forever talents from the pinned client Trait tables") {
		t.Errorf("talent scope note = %q, want the 467 Trait-table provenance note", body)
	}
	if strings.Contains(body, "432") {
		t.Errorf("talent scope note = %q, must not mention the legacy 432 residual", body)
	}
}
