package races

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type fakeQuerier struct {
	recs      []RaceRecord
	classes   map[int]string
	spellMeta map[string]SpellMeta
}

func (f fakeQuerier) BuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 870588}, nil
}

func (f fakeQuerier) Races(context.Context) ([]RaceRecord, error) { return f.recs, nil }

func (f fakeQuerier) Race(_ context.Context, id string) (*RaceRecord, error) {
	for _, r := range f.recs {
		if r.ID == id {
			c := r
			return &c, nil
		}
	}
	return nil, nil
}

func (f fakeQuerier) ClassNames(context.Context) (map[int]string, error) { return f.classes, nil }

func (f fakeQuerier) SpellMeta(context.Context, []string) (map[string]SpellMeta, error) {
	return f.spellMeta, nil
}

func (f fakeQuerier) Statements(context.Context, string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

func fr(eid, prop, val string) oracle2.FieldRow {
	return oracle2.FieldRow{
		Kind: kindRace, EntityID: eid, Property: prop, ValueJSON: val,
		Rank: "normal", Layer: "client", Source: "client:ChrRaces." + prop,
		TargetBuild: "1.60.1.71619", StatementCount: 1,
	}
}

func sampleFixtures(t *testing.T) fakeQuerier {
	t.Helper()
	t.Setenv("NOTTHOTT_ICONS_DIR", t.TempDir()) // force honest placeholder tiles (no sidecar PNGs)
	iconDir = t.TempDir()
	humanFields := []oracle2.FieldRow{
		fr("1", "name", `"Human"`),
		fr("1", "short_name", `""`),
		fr("1", "lore_name", `"Human"`),
		fr("1", "lore_description", `"Humans are a young race.$bResilient."`),
		fr("1", "alliance", `0`),
		fr("1", "faction_id", `1`),
		fr("1", "create_screen_fdid", `131948`),
		fr("1", "classes", `[1,2,3]`),
		fr("1", "racial_spells", `[20597,20598]`),
		fr("1", "racial_abilities", `[{"name":"Human - Active - Will to Survive","description":"Instantly removes all Stun effects.","short_description":"x","icon_fdid":136129,"order":0}]`),
	}
	orcFields := []oracle2.FieldRow{
		fr("2", "name", `"Orc"`), fr("2", "short_name", `""`), fr("2", "lore_name", `"Orc"`),
		fr("2", "lore_description", `""`), fr("2", "alliance", `1`), fr("2", "classes", `[1,2]`),
	}
	npcFields := []oracle2.FieldRow{
		fr("12", "name", `"Fel Orc"`), fr("12", "short_name", `""`), fr("12", "lore_name", `""`),
		fr("12", "lore_description", `""`), fr("12", "alliance", `2`),
	}
	return fakeQuerier{
		recs: []RaceRecord{
			buildRaceRecord("1", humanFields),
			buildRaceRecord("2", orcFields),
			buildRaceRecord("12", npcFields),
		},
		classes: map[int]string{1: "Warrior", 2: "Paladin", 3: "Hunter", 7: "Shaman"},
		spellMeta: map[string]SpellMeta{
			"20597": {Name: "Ruthless", IconID: 132292},
			"20598": {Name: "The Human Spirit", IconID: 132874},
		},
	}
}

func serveTest(t *testing.T, q fakeQuerier, target string) (*httptest.ResponseRecorder, *goquery.Document) {
	t.Helper()
	r := chi.NewRouter()
	r.Get("/races", handleBrowse)
	r.Get("/races/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, target, nil).WithContext(WithQuerier(context.Background(), q))
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	doc, _ := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	return rec, doc
}

func TestBrowseGroupsCardsMatrixAndLinks(t *testing.T) {
	q := sampleFixtures(t)
	rec, doc := serveTest(t, q, "/races")
	if rec.Code != 200 {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	// 2026-12-29 playable-default ruling (R12/C1=A): the default /races view now
	// lists only the races with held character-creation class rows; the
	// non-playable Fel Orc moved under ?all=1 (covered in races_playable_test.go).
	if got := doc.Find("[data-race-card]").Length(); got != 2 {
		t.Fatalf("race cards = %d, want 2 (playable fixtures Human and Orc)", got)
	}
	groups := map[string]int{}
	doc.Find("[data-faction-group]").Each(func(_ int, s *goquery.Selection) {
		k, _ := s.Attr("data-faction-group")
		groups[k] = s.Find("[data-race-card]").Length()
	})
	// 2026-12-29 playable-default ruling (R12/C1=A): the neutral group is empty
	// in the default view (Fel Orc has no class rows) and is not rendered.
	if groups["alliance"] != 1 || groups["horde"] != 1 || groups["neutral"] != 0 {
		t.Fatalf("faction groups = %v", groups)
	}
	// Matrix: 1 race with classes (ID 1) x 4 known default-order columns present in map
	// orderedClasses always emits the 9 canonical classes in canonical order.
	if got := doc.Find(`table[data-matrix="race-class"] thead th[data-class-id]`).Length(); got != 9 {
		t.Fatalf("matrix class columns = %d, want 9", got)
	}
	if got := doc.Find("tr[data-matrix-race]").Length(); got != 2 {
		t.Fatalf("matrix rows = %d, want 2 (races 1 and 2 hold classes; 12 omitted)", got)
	}
	if got := doc.Find(`tr[data-matrix-race="1"] td[data-available="true"]`).Length(); got != 3 {
		t.Fatalf("human available matrix cells = %d, want 3", got)
	}
	// Human card link is bracketed exactly once; racial chips render titles.
	card1 := doc.Find(`[data-race-card="1"]`)
	if got := strings.TrimSpace(card1.Find("a").First().Text()); got != "[Human]" {
		t.Fatalf("card link text = %q, want [Human]", got)
	}
	if !strings.Contains(card1.Text(), "Will to Survive") {
		t.Fatalf("race card missing racial list title")
	}
	// All crests are placeholders with sidecar absent; zero <img> on cards.
	if card1.Find(`[data-icon-state="placeholder"]`).Length() == 0 || card1.Find("img").Length() != 0 {
		t.Fatalf("expected placeholder crest and no img when sidecar missing")
	}
	// Matrix cells are SVG icons, not unicode text glyphs.
	if got := doc.Find(`tr[data-matrix-race] td[data-available=true] svg`).Length(); got != 5 {
		t.Fatalf("available cells svg icons = %d, want 5", got)
	}
}

func TestBrowseFiltersAndInvalidParams(t *testing.T) {
	q := sampleFixtures(t)
	_, doc := serveTest(t, q, "/races?faction=horde")
	if got := doc.Find("[data-race-card]").Length(); got != 1 {
		t.Fatalf("horde filter cards = %d, want 1", got)
	}
	_, doc2 := serveTest(t, q, "/races?classes=none")
	// Owner ruling (2026-12-31): classes=none explicitly opts into the
	// classless rows even without ?all=1 — of the 3 fixtures only Fel Orc
	// (12) lacks class rows, so exactly that one card renders.
	if got := doc2.Find("[data-race-card]").Length(); got != 1 {
		t.Fatalf("classes=none cards = %d, want 1 (only Fel Orc lacks classes)", got)
	}
	if doc2.Find(`[data-race-card="12"]`).Length() != 1 {
		t.Fatalf("classes=none must show Fel Orc")
	}
	if doc2.Find("[data-empty-results]").Length() != 0 {
		t.Fatalf("classes=none must not render the empty state when classless races match")
	}
	_, doc3 := serveTest(t, q, "/races?q=human")
	if got := doc3.Find("[data-race-card]").Length(); got != 1 {
		t.Fatalf("q=human cards = %d, want 1", got)
	}
	for _, bad := range []string{"/races?faction=evil", "/races?classes=wat", "/races?page=0"} {
		if rec, _ := serveTest(t, q, bad); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", bad, rec.Code)
		}
	}
}

func TestDetailLabelsProvenanceJSONAndStatusCodes(t *testing.T) {
	q := sampleFixtures(t)
	rec, doc := serveTest(t, q, "/races/1")
	if rec.Code != 200 {
		t.Fatalf("detail status = %d", rec.Code)
	}
	if doc.Find("h1").First().Text() != "Human" {
		t.Fatalf("h1 = %q", doc.Find("h1").First().Text())
	}
	if got := doc.Find("#fields tbody tr").Length(); got != len(q.recs[0].Fields) {
		t.Fatalf("field rows = %d, want %d (all statements)", got, len(q.recs[0].Fields))
	}
	if got := doc.Find("footer div[data-field]").Length(); got != len(q.recs[0].Fields) {
		t.Fatalf("provenance drawers = %d, want per-field", got)
	}
	if got := doc.Find(`footer details.prov-drawer[open]`).Length(); got != 0 {
		t.Fatalf("drawers open by default = %d, want 0", got)
	}
	// Client text $b decoded to <br/>, escaped text kept clean; class list rendered.
	if got := doc.Find(`[aria-label="Lore"] br`).Length(); got != 1 {
		t.Fatalf("expected $b line break in lore, got %d br", got)
	}
	if got := doc.Find(`[data-class-list="held"] [data-class-name]`).Length(); got != 3 {
		t.Fatalf("class chips = %d, want 3", got)
	}
	// Racial spell links bracketed with house tooltip attrs.
	sp := doc.Find(`a[data-spell-id="20597"]`)
	if sp.Text() != "[Ruthless]" || sp.AttrOr("data-notthott", "") != "spell:20597" {
		t.Fatalf("spell link text=%q dn=%q", sp.Text(), sp.AttrOr("data-notthott", ""))
	}
	// Human labels in th and first td, zero underscores outside <details>.
	doc.Find("th").Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(s.Text(), "_") {
			t.Errorf("th snake_case: %q", s.Text())
		}
	})
	doc.Find("#fields tbody tr").Each(func(_ int, tr *goquery.Selection) {
		if strings.Contains(tr.Find("td").First().Text(), "_") {
			t.Errorf("first-column td snake_case: %q", tr.Find("td").First().Text())
		}
	})
	// JSON link returns matching statement values.
	jrec, _ := serveTest(t, q, "/races/1?format=json")
	if jrec.Code != 200 || !strings.Contains(jrec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("json status=%d ct=%s", jrec.Code, jrec.Header().Get("Content-Type"))
	}
	var payload raceDetailJSON
	if err := json.Unmarshal(jrec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("json decode: %v", err)
	}
	if payload.ID != "1" || payload.Name != "Human" || len(payload.Fields) != len(q.recs[0].Fields) {
		t.Fatalf("json payload mismatch: %+v", payload)
	}

	// Missing matrix/classes on NPC race renders explicit missing state (never empty array list).
	_, d12 := serveTest(t, q, "/races/12")
	if d12.Find(`[data-class-list="missing"]`).Length() != 1 || d12.Find(`[data-abilities-empty]`).Length() != 1 {
		t.Fatalf("expected honest missing class/ability states on race 12")
	}
	if r404, _ := serveTest(t, q, "/races/999999"); r404.Code != http.StatusNotFound {
		t.Fatalf("missing race status = %d, want 404", r404.Code)
	}
	if r400, _ := serveTest(t, q, "/races/abc"); r400.Code != http.StatusBadRequest {
		t.Fatalf("non-numeric race status = %d, want 400", r400.Code)
	}
}
