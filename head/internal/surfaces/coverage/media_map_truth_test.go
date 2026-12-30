package coverage_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/coverage"
)

type fakeMapRow struct {
	vals []int64
	err  error
}

func (r fakeMapRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) != len(r.vals) {
		return fmt.Errorf("fakeMapRow: dest count %d != vals %d", len(dest), len(r.vals))
	}
	for i, d := range dest {
		p, ok := d.(*int64)
		if !ok {
			return fmt.Errorf("fakeMapRow: dest %d not *int64", i)
		}
		*p = r.vals[i]
	}
	return nil
}

var _ pgx.Row = fakeMapRow{}

// sqlFactsQuerier implements coverage.Querier AND pgx-style QueryRow so the
// optional local SQL interface type assertion inside coverage picks it up.
type sqlFactsQuerier struct {
	facts oracle2.CoverageFacts
	rows  map[string]fakeMapRow // key: npc, object, quest, dungeon
	calls int
}

func (f *sqlFactsQuerier) QueryCoverageFacts(context.Context) (oracle2.CoverageFacts, error) {
	return f.facts, nil
}

func (f *sqlFactsQuerier) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	f.calls++
	switch {
	case strings.Contains(sql, "coverage-map:spawn_rows"):
		if len(args) == 1 && args[0] == "npc_spawn" {
			return f.rows["npc"]
		}
		return f.rows["object"]
	case strings.Contains(sql, "coverage-map:quest_giver_finisher"):
		return f.rows["quest"]
	case strings.Contains(sql, "coverage-map:dungeon_entrance"):
		return f.rows["dungeon"]
	default:
		return fakeMapRow{err: fmt.Errorf("unexpected SQL: %s", sql)}
	}
}

// plainFactsQuerier intentionally has NO QueryRow method (no SQL interface).
type plainFactsQuerier struct{ facts oracle2.CoverageFacts }

func (p plainFactsQuerier) QueryCoverageFacts(context.Context) (oracle2.CoverageFacts, error) {
	return p.facts, nil
}

func mapTruthFacts() oracle2.CoverageFacts {
	return oracle2.CoverageFacts{
		TargetBuild:    "1.60.1.71619",
		StatementCount: 1000,
		Kinds: map[string]int64{
			"item": 32080, "spell": 33197, "quest": 6362, "npc": 15829,
			"object": 14716, "zone": 1421, "dungeon": 47, "item_set": 545,
			"faction": 253, "reputation": 253,
		},
		IconItems:       32080,
		IconSpells:      33197,
		IconItemSets:    545,
		ZoneUIMapAreas:  60,
		NPCSpawnRows:    7958,
		ObjectSpawnRows: 4933,
	}
}

func canonicalMapRows() map[string]fakeMapRow {
	return map[string]fakeMapRow{
		"npc":     {vals: []int64{7766, 6614}},
		"object":  {vals: []int64{4811, 4324}},
		"quest":   {vals: []int64{4514}},
		"dungeon": {vals: []int64{25}},
	}
}

func isolateMapTestIcons(t *testing.T) {
	t.Helper()
	t.Setenv("NOTTHOTT_ICONS_DIR", t.TempDir())
	coverage.SetIconsDir("")
	t.Cleanup(func() { coverage.SetIconsDir("") })
}

func serveCoverageHTML(t *testing.T, q coverage.Querier) (string, *sqlFactsQuerier) {
	t.Helper()
	h := platform.NewRouterWithPinger(nil, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(coverage.WithQuerier(r.Context(), q)))
		})
	}, coverage.Routes())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/coverage", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /coverage = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	sq, _ := q.(*sqlFactsQuerier)
	return rec.Body.String(), sq
}

var cellAttrRe = regexp.MustCompile(`data-cell="([^"]+)" data-status="([^"]+)" data-disposition="([^"]*)"`)

func htmlCellStates(html string) map[string][3]string {
	out := map[string][3]string{}
	for _, m := range cellAttrRe.FindAllStringSubmatch(html, -1) {
		out[m[1]] = [3]string{m[2], m[3], m[0]}
	}
	return out
}

func htmlSection(html, label string) string {
	re := regexp.MustCompile(`<section aria-label="` + regexp.QuoteMeta(label) + `"[^>]*>(.*?)</section>`)
	m := re.FindStringSubmatch(html)
	if m == nil {
		return ""
	}
	return m[1]
}

func TestMediaMapTruthSQLPathAndLegend(t *testing.T) {
	isolateMapTestIcons(t)
	facts := mapTruthFacts()
	// Simulate production's broken oracle2 facts (property='spawns' returns 0)
	// so only the coverage package's own SQL path can produce ok.
	facts.NPCSpawnRows = 0
	facts.ObjectSpawnRows = 0
	q := &sqlFactsQuerier{facts: facts, rows: canonicalMapRows()}

	body, _ := serveCoverageHTML(t, q)
	if q.calls != 4 {
		t.Errorf("expected 4 map SQL queries on SQL-capable querier, got %d", q.calls)
	}
	states := htmlCellStates(body)
	for _, kind := range []string{"npc", "object", "quest", "dungeon"} {
		got, ok := states[kind+".media_map"]
		if !ok || got[0] != "ok" || got[1] != "" {
			t.Errorf("%s.media_map = %v, want status=ok disposition empty", kind, got)
		}
	}
	for _, kind := range []string{"item", "spell"} {
		got := states[kind+".media_map"]
		if got[0] != "ok" || got[1] != "" {
			t.Errorf("%s.media_map must be ok with empty disposition, got %v", kind, got)
		}
		c := coverage.BuildReport(facts).Matrix[kind]["media_map"]
		if c.Status != "ok" || c.Disposition == "held_pending_slice" || !strings.Contains(c.Evidence, "world:questie") || strings.Contains(c.Reason+c.Evidence, "planned slice") {
			t.Errorf("BuildReport %s.media_map = %+v, want ok non-held evidence citing world:questie", kind, c)
		}
	}

	missingSec := htmlSection(body, "Missing")
	heldSec := htmlSection(body, "Planned")
	if heldSec == "" {
		t.Fatal("Planned coverage section missing from page")
	}
	for _, kind := range []string{"npc", "object", "quest"} {
		if strings.Contains(missingSec, kind+".media_map") {
			t.Errorf("%s.media_map must NOT appear in Missing detail rows", kind)
		}
	}
	for _, kind := range []string{"quest", "dungeon", "item", "spell"} {
		if strings.Contains(heldSec, kind+".media_map") {
			t.Errorf("%s.media_map must NOT appear in Held detail rows", kind)
		}
	}
	for _, bad := range []string{"planned slice D1-5", "planned slice D1-6", "planned slice D1-7", "planned slice D1-3", "map facet is zone/npc/object-only"} {
		if strings.Contains(body, bad) {
			t.Errorf("rendered /coverage still contains stale text %q", bad)
		}
	}

	defsSec := htmlSection(body, "Surface definitions")
	for _, want := range []string{"world:questie", "giver/finisher", "Entrance maps on exterior zone art", "interior dungeon floor maps", "item source maps", "spell trainer maps", "item_set/faction/reputation"} {
		if !strings.Contains(defsSec, want) {
			t.Errorf("Media: map legend definition missing %q", want)
		}
	}
	if strings.Contains(defsSec, "Live for zone/npc/object;") {
		t.Errorf("Media: map legend still claims old zone/npc/object-only live scope: %s", defsSec)
	}
}

func TestMediaMapSQLZeroOrErrorIsHonestMissing(t *testing.T) {
	isolateMapTestIcons(t)
	facts := mapTruthFacts() // facts.NPCSpawnRows=7958 / ObjectSpawnRows=4933 non-zero!

	// Active SQL returns zero qualifying rows -> honest missing, overriding facts.
	qZero := &sqlFactsQuerier{
		facts: facts,
		rows: map[string]fakeMapRow{
			"npc":     {vals: []int64{7766, 0}},
			"object":  {vals: []int64{4811, 0}},
			"quest":   {vals: []int64{0}},
			"dungeon": {vals: []int64{0}},
		},
	}
	body, _ := serveCoverageHTML(t, qZero)
	states := htmlCellStates(body)
	missingSec := htmlSection(body, "Missing")
	for _, kind := range []string{"npc", "object", "quest", "dungeon"} {
		got := states[kind+".media_map"]
		if got[0] != "missing" || got[1] != "data_absent" {
			t.Errorf("%s.media_map with active SQL n=0 must be missing (overriding non-zero facts), got %v", kind, got)
		}
		if !strings.Contains(missingSec, kind+".media_map") {
			t.Errorf("%s.media_map with SQL n=0 missing must appear in Missing detail table", kind)
		}
	}

	// Active SQL errors -> honest missing, never fake ok from facts.
	pgErr := errors.New("simulated pg connection failure")
	qErr := &sqlFactsQuerier{
		facts: facts,
		rows: map[string]fakeMapRow{
			"npc":     {err: pgErr},
			"object":  {err: pgErr},
			"quest":   {err: pgErr},
			"dungeon": {err: pgErr},
		},
	}
	bodyErr, _ := serveCoverageHTML(t, qErr)
	statesErr := htmlCellStates(bodyErr)
	missingErrSec := htmlSection(bodyErr, "Missing")
	for _, kind := range []string{"npc", "object", "quest", "dungeon"} {
		if got := statesErr[kind+".media_map"]; got[0] != "missing" {
			t.Errorf("%s.media_map with SQL error must be missing, got %v", kind, got)
		}
		if !strings.Contains(missingErrSec, pgErr.Error()) {
			t.Errorf("Missing detail table must cite SQL error %q for %s: %s", pgErr, kind, missingErrSec)
		}
	}
}

func TestMediaMapFallbackWithoutSQLInterface(t *testing.T) {
	isolateMapTestIcons(t)
	facts := mapTruthFacts()
	q := plainFactsQuerier{facts: facts}
	body, _ := serveCoverageHTML(t, q)
	states := htmlCellStates(body)
	for _, kind := range []string{"npc", "object", "quest", "dungeon"} {
		if got := states[kind+".media_map"]; got[0] != "ok" {
			t.Errorf("%s.media_map fallback without SQL interface = %v, want ok", kind, got)
		}
	}
	for _, kind := range []string{"item", "spell"} {
		got := states[kind+".media_map"]
		if got[0] != "ok" || got[1] != "" {
			t.Errorf("%s.media_map fallback must be ok, got %v", kind, got)
		}
	}

	// Direct BuildReport (no SQL querier) also matches on pure facts.
	rep := coverage.BuildReport(facts)
	for _, kind := range []string{"npc", "object", "quest", "dungeon"} {
		c := rep.Matrix[kind]["media_map"]
		if c.Status != "ok" || strings.Contains(c.Reason+c.Evidence, "planned slice D1-5") || strings.Contains(c.Reason+c.Evidence, "planned slice D1-6") {
			t.Errorf("BuildReport %s.media_map = %+v, want ok without planned slice D1-5/D1-6", kind, c)
		}
	}
	for _, kind := range []string{"item_set", "faction", "reputation"} {
		if strings.Contains(rep.Matrix[kind]["media_map"].Evidence, "zone/npc/object-only") {
			t.Errorf("%s.media_map still has stale scope evidence: %+v", kind, rep.Matrix[kind]["media_map"])
		}
	}
}
