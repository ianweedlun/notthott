package reputation

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// curatedStubQuerier implements both the base Querier and the curated
// extension so the default (curated) and Show-all views can be exercised
// without a database pool.
type curatedStubQuerier struct {
	meta oracle2.BuildMeta

	rawTotal     int64
	rawFactions  []oracle2.FactionRow
	viewTotal    int64
	viewFactions []oracle2.FactionRow

	rawCalls     int
	curatedCalls int
	lastQuery    oracle2.ReputationOverviewFilter
}

func (s *curatedStubQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return s.meta, nil
}

func (s *curatedStubQuerier) QueryReputationOverview(_ context.Context, f oracle2.ReputationOverviewFilter) (oracle2.ReputationOverview, error) {
	s.rawCalls++
	s.lastQuery = f
	out := oracle2.ReputationOverview{
		TotalFactions:  s.rawTotal,
		TotalRepQuests: 700,
		Page:           f.Page,
		PageSize:       f.PageSize,
	}
	if rows := pageRows(s.rawFactions, f); len(rows) > 0 {
		out.Factions = rows
	}
	return out, nil
}

func (s *curatedStubQuerier) QueryCuratedReputationOverview(_ context.Context, f oracle2.ReputationOverviewFilter) (oracle2.ReputationOverview, int64, error) {
	s.curatedCalls++
	s.lastQuery = f
	out := oracle2.ReputationOverview{
		TotalFactions:  s.rawTotal,
		TotalRepQuests: 700,
		Page:           f.Page,
		PageSize:       f.PageSize,
	}
	if rows := pageRows(s.viewFactions, f); len(rows) > 0 {
		out.Factions = rows
	}
	return out, s.viewTotal, nil
}

func pageRows(rows []oracle2.FactionRow, f oracle2.ReputationOverviewFilter) []oracle2.FactionRow {
	start := (f.Page - 1) * f.PageSize
	if start < 0 || start >= len(rows) {
		return nil
	}
	end := start + f.PageSize
	if end > len(rows) {
		end = len(rows)
	}
	return rows[start:end]
}

func (s *curatedStubQuerier) QueryFactionDetail(context.Context, string) (*oracle2.FactionDetail, error) {
	return nil, nil
}

func newCuratedStub() *curatedStubQuerier {
	view := make([]oracle2.FactionRow, 0, 70)
	for i := 0; i < 70; i++ {
		view = append(view, oracle2.FactionRow{ID: int64(1000 + i), Name: "Playable Faction", RepQuestCount: 1})
	}
	view[0] = oracle2.FactionRow{ID: 72, Name: "Stormwind", RepQuestCount: 700}
	raw := []oracle2.FactionRow{
		{ID: 148, Name: "Ambient"},
		{ID: 72, Name: "Stormwind", RepQuestCount: 700},
	}
	for i := 2; i < 253; i++ {
		raw = append(raw, oracle2.FactionRow{ID: int64(2000 + i), Name: "Raw Faction"})
	}
	return &curatedStubQuerier{
		meta:         oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001},
		rawTotal:     253,
		rawFactions:  raw,
		viewTotal:    70,
		viewFactions: view,
	}
}

func TestReputationCuratedDefaultAndShowAllToggle(t *testing.T) {
	q := newCuratedStub()

	// Default view: curated rows, raw total in "of N results", Show-all note.
	rec := repRun(q, "/reputation", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /reputation status = %d, want 200", rec.Code)
	}
	if q.curatedCalls != 1 || q.rawCalls != 0 {
		t.Fatalf("default view calls curated=%d raw=%d, want curated only", q.curatedCalls, q.rawCalls)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	mainText := normalizeWS(doc.Find("main").Text())
	if !strings.Contains(mainText, "Showing 1–50 of 253 results") {
		t.Errorf("default Showing line = %q, want raw total 253 preserved", mainText)
	}
	if !strings.Contains(mainText, "Playable factions by default (system/internal groups hidden) · Show all 253 factions") {
		t.Errorf("default view missing curated note, main = %q", mainText)
	}
	link := doc.Find(`p[data-rep-view-note="curated"] a[href="/reputation?all=1"]`)
	if link.Length() != 1 || strings.TrimSpace(link.Text()) != "Show all 253 factions" {
		t.Errorf("Show all link = %d node(s) text %q, want 1 node 'Show all 253 factions'", link.Length(), strings.TrimSpace(link.Text()))
	}
	if doc.Find(`input[type="hidden"][name="all"]`).Length() != 0 {
		t.Error("default view form unexpectedly carries all=1 hidden input")
	}
	if doc.Find(`p[data-rep-view-note="all"]`).Length() != 0 {
		t.Error("default view unexpectedly carries the Show-all note")
	}
	if strings.Contains(mainText, "Ambient") {
		t.Error("default view leaked raw internal row Ambient from the stub raw list")
	}
	// Curated pagination: next link stays in default view (no all=1).
	next := doc.Find(`a[rel="next"]`)
	if next.Length() != 1 {
		t.Fatalf("default view next link count = %d, want 1", next.Length())
	}
	if href, _ := next.Attr("href"); href != "/reputation?page=2" {
		t.Errorf("default view next href = %q, want /reputation?page=2", href)
	}
	// The R6 header/subtitle survives.
	if got := normalizeWS(doc.Find("table thead th").Eq(2).Text()); got != "Conflicting rows" {
		t.Errorf("Conflicting rows header = %q", got)
	}
	if doc.Find(`p[data-rep-conflicts-note="1"]`).Length() != 1 {
		t.Error("R6 Conflicts subtitle missing under curated default")
	}

	// ?all=1: raw list, raw note + hidden all input + pager preserving all=1.
	q = newCuratedStub()
	allRec := repRun(q, "/reputation?all=1", false)
	if allRec.Code != http.StatusOK {
		t.Fatalf("GET /reputation?all=1 status = %d, want 200", allRec.Code)
	}
	if q.rawCalls != 1 || q.curatedCalls != 0 {
		t.Fatalf("?all=1 calls raw=%d curated=%d, want raw only", q.rawCalls, q.curatedCalls)
	}
	allDoc := semtest.ParseHTML(t, allRec.Body.String())
	allText := normalizeWS(allDoc.Find("main").Text())
	if !strings.Contains(allText, "Showing all factions including internal system groups") {
		t.Errorf("?all=1 missing Show-all note in %q", allText)
	}
	if !strings.Contains(allText, "Showing 1–50 of 253 results") {
		t.Errorf("?all=1 Showing line = %q, want raw total 253", allText)
	}
	if !strings.Contains(allText, "[Ambient]") {
		t.Errorf("?all=1 did not render the raw Ambient row: %q", allText)
	}
	if allDoc.Find(`p[data-rep-view-note="curated"]`).Length() != 0 {
		t.Error("?all=1 unexpectedly carries the curated note")
	}
	if allDoc.Find(`input[type="hidden"][name="all"][value="1"]`).Length() != 1 {
		t.Error("?all=1 form missing hidden all=1 input to preserve the view across filtering")
	}
	if link := allDoc.Find(`p[data-rep-view-note="all"] a[href="/reputation"]`); link.Length() != 1 {
		t.Errorf("?all=1 back link to /reputation = %d, want 1", link.Length())
	}
	if href, _ := allDoc.Find(`a[rel="next"]`).Attr("href"); href != "/reputation?all=1&page=2" {
		t.Errorf("?all=1 next href = %q, want /reputation?all=1&page=2", href)
	}
}

func TestReputationCuratedDefaultPaginationAndOutOfRange(t *testing.T) {
	q := newCuratedStub()

	// Page 2 of the curated view: 20 curated rows (51–70), raw total still 253.
	rec := repRun(q, "/reputation?page=2", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /reputation?page=2 status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	mainText := normalizeWS(doc.Find("main").Text())
	if !strings.Contains(mainText, "Showing 51–70 of 253 results") {
		t.Errorf("curated page 2 Showing line = %q, want 51–70 of 253", mainText)
	}
	if doc.Find(`a[rel="next"]`).Length() != 0 {
		t.Error("curated page 2 unexpectedly advertises a next page (70 < 100)")
	}
	if href, _ := doc.Find(`a[rel="prev"]`).Attr("href"); href != "/reputation?page=1" {
		t.Errorf("curated page 2 prev href = %q, want /reputation?page=1", href)
	}

	// Page 3 is beyond the curated last page 2 -> honest 404, next link page 2.
	oor := repRun(q, "/reputation?page=3", false)
	if oor.Code != http.StatusNotFound {
		t.Fatalf("GET /reputation?page=3 status = %d, want 404", oor.Code)
	}
	if !strings.Contains(oor.Body.String(), "requested page 3 is beyond the last page 2") {
		t.Errorf("curated OOR missing page/last-page wording")
	}
	oorDoc := semtest.ParseHTML(t, oor.Body.String())
	if href, _ := oorDoc.Find("a.link-primary").First().Attr("href"); href != "/reputation?page=2" {
		t.Errorf("curated OOR link = %q, want /reputation?page=2", href)
	}

	// ?all=1 has 6 raw pages; page 7 is out of range and links back with all=1.
	allOOR := repRun(q, "/reputation?all=1&page=7", false)
	if allOOR.Code != http.StatusNotFound {
		t.Fatalf("GET /reputation?all=1&page=7 status = %d, want 404", allOOR.Code)
	}
	if !strings.Contains(allOOR.Body.String(), "requested page 7 is beyond the last page 6") {
		t.Errorf("?all=1 OOR missing raw last-page wording")
	}
	allOORDoc := semtest.ParseHTML(t, allOOR.Body.String())
	if href, _ := allOORDoc.Find("a.link-primary").First().Attr("href"); href != "/reputation?all=1&page=6" {
		t.Errorf("?all=1 OOR link = %q, want /reputation?all=1&page=6", href)
	}
	allOK := repRun(q, "/reputation?all=1&page=6", false)
	if allOK.Code != http.StatusOK {
		t.Errorf("GET /reputation?all=1&page=6 status = %d, want 200", allOK.Code)
	}
}

func TestReputationCuratedPredicateIsDataGrounded(t *testing.T) {
	// The predicate must be a general rule, not an ID allowlist, and must
	// carry the data-grounded tiers + documented system-group name patterns.
	for _, needle := range []string{
		"it.value_json",
		"ds.value_json",
		"rq.value_json",
		"ri.value_json",
		"'present'",
		"Beast - ",
		"Alliance Forces",
		"Horde Forces",
		"Ambient",
		"test|placeholder",
	} {
		if !strings.Contains(curatedFactionPredicateSQL, needle) {
			t.Errorf("curated predicate missing %q", needle)
		}
	}
	if strings.Contains(curatedFactionPredicateSQL, "e.id IN") || strings.Contains(curatedFactionPredicateSQL, "e.id =") {
		t.Error("curated predicate must not hardcode an entity ID allowlist")
	}
}
