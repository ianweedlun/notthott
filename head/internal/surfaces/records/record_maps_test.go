package records_test

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
	"github.com/jackc/pgx/v5/pgxpool"
)

// fakeExtraQuerier implements Querier plus the optional StatementQuerier
// extension so record detail sections run fully offline from fixture rows.
type fakeExtraQuerier struct {
	fields map[string][]oracle2.FieldRow
	stmts  []oracle2.StatementRow
	names  map[oracle2.EntityRef]string

	lastResolveKinds []string
}

func keyKF(kind, id string) string { return kind + ":" + id }

func (f *fakeExtraQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 1000}, nil
}

func (f *fakeExtraQuerier) QueryBrowseOptions(context.Context, string) (oracle2.BrowseOptions, error) {
	return oracle2.BrowseOptions{}, nil
}

func (f *fakeExtraQuerier) QueryBrowseRecords(context.Context, string, oracle2.BrowseFilter) (oracle2.BrowseResult, error) {
	return oracle2.BrowseResult{}, nil
}

func (f *fakeExtraQuerier) QueryEntityExists(_ context.Context, kind, entityID string) (bool, error) {
	_, ok := f.fields[keyKF(kind, entityID)]
	return ok, nil
}

func (f *fakeExtraQuerier) QueryFieldProvenance(_ context.Context, kind, entityID string) ([]oracle2.FieldRow, error) {
	return f.fields[keyKF(kind, entityID)], nil
}

func (f *fakeExtraQuerier) QueryEntityStatements(_ context.Context, kind, entityID string) ([]oracle2.StatementRow, error) {
	var out []oracle2.StatementRow
	for _, st := range f.stmts {
		if st.Kind == kind && st.EntityID == entityID {
			out = append(out, st)
		}
	}
	return out, nil
}

func (f *fakeExtraQuerier) ResolveEntityNames(_ context.Context, refs []oracle2.EntityRef) (map[oracle2.EntityRef]string, error) {
	out := make(map[oracle2.EntityRef]string)
	for _, r := range refs {
		f.lastResolveKinds = append(f.lastResolveKinds, r.Kind)
		if n, ok := f.names[r]; ok {
			out[r] = n
		}
	}
	return out, nil
}

func (f *fakeExtraQuerier) QueryStatementsByKinds(_ context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	kset := map[string]bool{}
	for _, k := range kinds {
		kset[k] = true
	}
	eset := map[string]bool{}
	for _, id := range entityIDs {
		eset[id] = true
	}
	var out []oracle2.StatementRow
	for _, st := range f.stmts {
		if kset[st.Kind] && eset[st.EntityID] {
			out = append(out, st)
		}
	}
	return out, nil
}

func newExtraRouter(q *fakeExtraQuerier) http.Handler {
	base := platform.NewRouter(nil, records.Routes())
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base.ServeHTTP(w, r.WithContext(records.WithQuerier(r.Context(), q)))
	})
}

func getDetailHTML(t *testing.T, h http.Handler, path string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, want 200: %s", path, rec.Code, rec.Body.String()[:300])
	}
	return rec.Body.String()
}

func fieldRow(kind, id, prop, val string) oracle2.FieldRow {
	return oracle2.FieldRow{Kind: kind, EntityID: id, Property: prop, ValueJSON: val, Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.71619", StatementCount: 1}
}

func stmtRow(kind, id, prop, layer, val string) oracle2.StatementRow {
	return oracle2.StatementRow{Kind: kind, EntityID: id, Property: prop, Layer: layer, ValueJSON: val, Rank: "normal", TargetBuild: "1.60.1.71619"}
}

func writePNGSized(t *testing.T, path string, w, h int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
}

func circleAttr(t *testing.T, c *goquery.Selection, attr string) float64 {
	t.Helper()
	v, ok := c.Attr(attr)
	if !ok {
		t.Fatalf("circle missing %s attribute", attr)
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		t.Fatalf("circle %s=%q parse: %v", attr, v, err)
	}
	return f
}

func TestNPCMapPixelCoordsOnePinAndSchematicFallback(t *testing.T) {
	artDir := t.TempDir()
	writePNGSized(t, filepath.Join(artDir, "1429.png"), 1200, 800)
	t.Setenv("NOTTHOTT_MAP_ART_DIR", artDir)

	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"npc:1213": {
				fieldRow("npc", "1213", "name", `"Godric Rothgar"`),
				fieldRow("npc", "1213", "zone", "12"),
			},
		},
		stmts: []oracle2.StatementRow{
			stmtRow("zone", "12", "name", "client", `"Elwynn Forest"`),
			stmtRow("zone", "12", "uimap_id", "client", "1429"),
			stmtRow("npc_spawn", "1213", "points", "world:questie", `[{"x":33.33,"y":41.42,"map":12},{"x":60,"y":70,"map":12}]`),
			stmtRow("npc_spawn", "1213", "points", "world:polestar", `[{"x":-8901.3,"y":-121.4,"map":1}]`),
			stmtRow("vendor", "1213", "name", "world:eglink", `"Godric Rothgar"`),
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "1213"}: "Godric Rothgar",
			{Kind: "zone", ID: "12"}:  "Elwynn Forest",
		},
	}
	h := newExtraRouter(q)
	body := getDetailHTML(t, h, "/npcs/1213")
	doc := semtest.ParseHTML(t, body)

	loc := doc.Find("section[data-section='locations']")
	if loc.Length() != 1 {
		t.Fatal("NPC page missing Locations section")
	}
	if got := loc.Find("table.locations-table tbody tr").Length(); got != 2 {
		t.Errorf("locations rows = %d, want 2 (world:polestar points excluded)", got)
	}
	if got := strings.TrimSpace(loc.Find("table.locations-table tbody tr a[href='/zones/12']").First().Text()); got != "[Elwynn Forest]" {
		t.Errorf("zone link text = %q, want [Elwynn Forest]", got)
	}
	if !strings.Contains(loc.Text(), "47.69") && !strings.Contains(loc.Text(), "33.33") {
		t.Errorf("locations table missing verified coordinate: %q", loc.Text())
	}
	if strings.Contains(loc.Text(), "world:polestar") && strings.Contains(loc.Find("table").Text(), "world:polestar") {
		t.Errorf("polestar points leaked into locations table")
	}
	// NPC has vendor statements -> Vendor page cross-link.
	if got := loc.Find("a[href='/vendors/1213']").Text(); strings.TrimSpace(got) != "[Godric Rothgar]" || !strings.Contains(loc.Text(), "Vendor page") {
		t.Errorf("missing Vendor page cross-link with bracketed name, got %q", got)
	}
	// Existing zone field row linked with zone name.
	if got := strings.TrimSpace(doc.Find("tr[data-field='zone'] a[href='/zones/12']").First().Text()); got != "[Elwynn Forest]" {
		t.Errorf("zone field row link = %q, want [Elwynn Forest]", got)
	}

	fig := loc.Find("figure.record-map")
	if fig.Length() != 1 {
		t.Fatalf("expected 1 primary map figure, got %d", fig.Length())
	}
	if fig.Find("img[src='/map-art/1429.png']").Length() != 1 {
		t.Fatalf("expected <img src='/map-art/1429.png'> when art PNG exists")
	}
	svg := fig.Find("svg")
	if vb, _ := svg.Attr("viewBox"); vb != "0 0 1200 800" {
		t.Fatalf("art viewBox = %q, want 0 0 1200 800", vb)
	}
	circles := svg.Find("circle[data-pin='1']")
	if circles.Length() != 1 {
		t.Fatalf("ONE pin per entity required, got %d circles (2 spawn points + polestar row)", circles.Length())
	}
	cx := circleAttr(t, circles.First(), "cx")
	cy := circleAttr(t, circles.First(), "cy")
	if gotXPct := cx / 1200.0 * 100; math.Abs(gotXPct-33.33) > 0.01 {
		t.Errorf("pin cx/ArtW*100 = %.4f, want 33.33 (cx=%.3f)", gotXPct, cx)
	}
	if gotYPct := cy / 800.0 * 100; math.Abs(gotYPct-41.42) > 0.01 {
		t.Errorf("pin cy/ArtH*100 = %.4f, want 41.42 (cy=%.3f)", gotYPct, cy)
	}
	if !strings.Contains(fig.Text(), "1 pin for 2 verified zone points here (2 total)") || strings.Contains(fig.Text(), "world:") || strings.Contains(fig.Text(), "build 1.") {
		t.Errorf("map caption must show clean count note without layer/build provenance: %q", fig.Text())
	}

	// Schematic fallback ONLY when PNG absent.
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	doc2 := semtest.ParseHTML(t, getDetailHTML(t, h, "/npcs/1213"))
	fig2 := doc2.Find("section[data-section='locations'] figure.record-map")
	if fig2.Find("img").Length() != 0 {
		t.Error("schematic fallback must not render client art <img>")
	}
	svg2 := fig2.Find("svg")
	if vb, _ := svg2.Attr("viewBox"); vb != "0 0 100 100" {
		t.Fatalf("schematic viewBox = %q, want 0 0 100 100", vb)
	}
	c2 := svg2.Find("circle[data-pin='1']").First()
	if gotCX := circleAttr(t, c2, "cx"); math.Abs(gotCX-33.33) > 0.001 {
		t.Errorf("schematic cx = %.3f, want 33.33", gotCX)
	}
	if gotCY := circleAttr(t, c2, "cy"); math.Abs(gotCY-41.42) > 0.001 {
		t.Errorf("schematic cy = %.3f, want 41.42", gotCY)
	}

	// Alternate candidate path <dir>/zone/art/<uimap>.png also resolves.
	altDir := t.TempDir()
	writePNGSized(t, filepath.Join(altDir, "zone", "art", "1429.png"), 1002, 668)
	t.Setenv("NOTTHOTT_MAP_ART_DIR", altDir)
	doc3 := semtest.ParseHTML(t, getDetailHTML(t, h, "/npcs/1213"))
	if vb, _ := doc3.Find("section[data-section='locations'] figure.record-map svg").First().Attr("viewBox"); vb != "0 0 1002 668" {
		t.Errorf("zone/art candidate viewBox = %q, want 0 0 1002 668", vb)
	}
}

func TestPolestarOnlySpawnRendersHonestUnplottedNote(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"npc:2": {fieldRow("npc", "2", "name", `"Polestar Only"`)},
		},
		stmts: []oracle2.StatementRow{
			stmtRow("npc_spawn", "2", "points", "world:polestar", `[{"x":1480.5,"y":-4405.5,"map":1}]`),
		},
		names: map[oracle2.EntityRef]string{{Kind: "npc", ID: "2"}: "Polestar Only"},
	}
	body := getDetailHTML(t, newExtraRouter(q), "/npcs/2")
	doc := semtest.ParseHTML(t, body)
	if strings.Contains(body, "world:polestar") || strings.Contains(body, "world:questie") || strings.Contains(body, "<summary>Locations</summary>") {
		t.Errorf("polestar-only NPC page must omit empty Locations drawer and layer provenance")
	}
	if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Polestar Only" {
		t.Errorf("NPC hero h1 = %q, want [Polestar Only]", got)
	}
	if doc.Find("section[data-section='locations'] circle[data-pin]").Length() != 0 {
		t.Errorf("polestar yard coordinates must never be plotted as zone percentages")
	}
}

func TestObjectLocationsZoneAndQuestLinks(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"object:77": {
				fieldRow("object", "77", "name", `"Supply Crate"`),
				fieldRow("object", "77", "zone", "40"),
				fieldRow("object", "77", "quest_ids", `[944,949]`),
			},
			"object:78": {
				fieldRow("object", "78", "name", `"Empty Crate"`),
				fieldRow("object", "78", "quest_ids", `[]`),
			},
		},
		stmts: []oracle2.StatementRow{
			stmtRow("zone", "40", "name", "client", `"Westfall"`),
			stmtRow("zone", "40", "uimap_id", "client", "1436"),
			stmtRow("object_spawn", "77", "points", "world:questie", `[{"x":25.5,"y":35.25,"map":40}]`),
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "object", ID: "77"}: "Supply Crate",
			{Kind: "zone", ID: "40"}:   "Westfall",
			{Kind: "quest", ID: "944"}: "Quest Alpha",
			{Kind: "quest", ID: "949"}: "Quest Beta",
		},
	}
	h := newExtraRouter(q)
	doc := semtest.ParseHTML(t, getDetailHTML(t, h, "/objects/77"))
	if got := doc.Find("section[data-section='locations'] circle[data-pin]").Length(); got != 1 {
		t.Errorf("object map pin count = %d, want 1", got)
	}
	if got := strings.TrimSpace(doc.Find("tr[data-field='zone'] a[href='/zones/40']").Text()); got != "[Westfall]" {
		t.Errorf("object zone row link = %q, want [Westfall]", got)
	}
	if got := strings.TrimSpace(doc.Find("tr[data-field='quest_ids'] a[href='/quests/944']").Text()); got != "[Quest Alpha]" {
		t.Errorf("object quest_ids link = %q, want [Quest Alpha]", got)
	}
	doc2 := semtest.ParseHTML(t, getDetailHTML(t, h, "/objects/78"))
	if !strings.Contains(doc2.Find("tr[data-field='quest_ids']").Text(), "empty — present, no text") {
		t.Errorf("empty quest_ids must keep honest empty state")
	}
}

func TestQuestLocationsCrossZoneSameZoneRolesAndRepNames(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"quest:65": {
				fieldRow("quest", "65", "title", `"The Defias Brotherhood"`),
				fieldRow("quest", "65", "description", `"Quest description"`),
				fieldRow("quest", "65", "givers", `[{"id":234,"kind":"npc"},{"id":300,"kind":"npc"},{"id":999,"kind":"npc"}]`),
				fieldRow("quest", "65", "finishers", `[{"id":266,"kind":"npc"},{"id":300,"kind":"npc"}]`),
				fieldRow("quest", "65", "reputation_rewards", `[{"faction":72,"amount":100},{"faction":47,"amount":25},{"faction":999,"amount":5}]`),
			},
		},
		stmts: []oracle2.StatementRow{
			stmtRow("zone", "40", "name", "client", `"Westfall"`),
			stmtRow("zone", "40", "uimap_id", "client", "1436"),
			stmtRow("zone", "44", "name", "client", `"Redridge Mountains"`),
			stmtRow("zone", "44", "uimap_id", "client", "1433"),
			// NPC 234 has two points in Westfall -> still at most one marker on that map.
			stmtRow("npc_spawn", "234", "points", "world:questie", `[{"x":56.33,"y":47.52,"map":40},{"x":57.00,"y":48.00,"map":40}]`),
			stmtRow("npc_spawn", "300", "points", "world:questie", `[{"x":30.5,"y":20.25,"map":40}]`),
			stmtRow("npc_spawn", "266", "points", "world:questie", `[{"x":21.39,"y":45.35,"map":44}]`),
			stmtRow("npc_spawn", "999", "points", "world:polestar", `[{"x":-1000,"y":2000,"map":0}]`),
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "234"}:    "Gryan Stoutmantle",
			{Kind: "npc", ID: "266"}:    "Wiley the Black",
			{Kind: "npc", ID: "300"}:    "Shared NPC",
			{Kind: "npc", ID: "999"}:    "Unmapped NPC",
			{Kind: "faction", ID: "72"}: "Stormwind",
			{Kind: "faction", ID: "47"}: "Ironforge",
		},
	}
	// Add conflict statement on reputation_rewards so conflict drawer must stay intact.
	cr := fieldRow("quest", "65", "reputation_rewards", `[{"faction":72,"amount":100},{"faction":47,"amount":25},{"faction":999,"amount":5}]`)
	cr.StatementCount = 2
	q.fields["quest:65"][4] = cr
	q.stmts = append(q.stmts,
		stmtRow("quest", "65", "reputation_rewards", "world:questie", `[{"faction":72,"amount":100}]`),
		stmtRow("quest", "65", "reputation_rewards", "world:polestar", `[[72,50]]`),
	)

	h := newExtraRouter(q)
	body := getDetailHTML(t, h, "/quests/65")
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find("section[data-section='quest-locations']")

	// Two involved zone UiMaps (1436 and 1433) -> two maps, never merged.
	figs := sec.Find("figure.record-map")
	if figs.Length() != 2 {
		t.Fatalf("cross-zone quest maps = %d, want 2", figs.Length())
	}
	// Schematic fallback viewBox 0 0 100 100 -> circle cx equals xPct directly.
	m1circles := figs.Eq(0).Find("circle[data-pin='1']")
	if m1circles.Length() != 2 {
		t.Fatalf("zone 1 pins = %d, want 2 (Gryan + Shared NPC; Gryan deduped)", m1circles.Length())
	}
	// Find circle for NPC 234 inside map 1 via parent <a href>.
	c234 := figs.Eq(0).Find("a[href='/npcs/234'] circle[data-pin='1']")
	if c234.Length() != 1 {
		t.Fatalf("NPC 234 should appear once on map 1")
	}
	if gotCX := circleAttr(t, c234, "cx"); math.Abs(gotCX-56.33) > 0.001 {
		t.Errorf("map1 Gryan cx = %.3f, want 56.33 (unmerged from zone 2)", gotCX)
	}
	// Shared NPC 300 is both giver and finisher on map 1 -> single combined marker.
	c300 := figs.Eq(0).Find("a[href='/npcs/300'] circle[data-pin='1']")
	if c300.Length() != 1 {
		t.Errorf("combined-role NPC must have 1 marker on shared map, got %d", c300.Length())
	}
	if !strings.Contains(figs.Eq(0).Text(), "(G, T)") {
		t.Errorf("combined role suffix (G, T) missing in caption: %q", figs.Eq(0).Text())
	}
	c266 := figs.Eq(1).Find("a[href='/npcs/266'] circle[data-pin='1']")
	if c266.Length() != 1 || math.Abs(circleAttr(t, c266, "cx")-21.39) > 0.001 {
		t.Errorf("map2 Wiley cx wrong or missing: %v (len=%d)", circleAttr(t, c266, "cx"), c266.Length())
	}
	if strings.TrimSpace(figs.Eq(0).Find("figcaption a[href='/zones/40']").Text()) != "[Westfall]" ||
		strings.TrimSpace(figs.Eq(1).Find("figcaption a[href='/zones/44']").Text()) != "[Redridge Mountains]" {
		t.Errorf("each map caption must link its own zone [Name]")
	}
	// Unplotted NPC noted honestly, never faked as a pin.
	if !strings.Contains(sec.Text(), "No verified map point for:") || strings.Contains(sec.Text(), "world:questie") || sec.Find("svg a[href='/npcs/999']").Length() != 0 {
		t.Errorf("unplotted NPC handling incorrect")
	}

	// Reputation rewards linked names from DB names + fallback for missing name.
	repCell := doc.Find("tr[data-field='reputation_rewards'] td").First()
	if got := strings.TrimSpace(repCell.Find("a[href='/factions/72']").Text()); got != "[Stormwind]" {
		t.Errorf("faction 72 link = %q, want [Stormwind]", got)
	}
	if got := strings.TrimSpace(repCell.Find("a[href='/factions/47']").Text()); got != "[Ironforge]" {
		t.Errorf("faction 47 link = %q, want [Ironforge]", got)
	}
	if got := strings.TrimSpace(repCell.Find("a[href='/factions/999']").Text()); got != "[Faction 999]" {
		t.Errorf("unnamed faction 999 link = %q, want [Faction 999]", got)
	}
	if strings.Contains(repCell.Text(), "Faction 72:") || !strings.Contains(repCell.Text(), "+100") {
		t.Errorf("rep reward cell text = %q", repCell.Text())
	}
	// Clean single-winner UI: provenance/conflict chrome is intentionally removed.
	// The raw conflicting reputation_rewards payload no longer renders anywhere
	// on the page, and no footer provenance drawer is emitted.
	if strings.Contains(body, "Conflicting statements:") || strings.Contains(doc.Find("footer div[data-field='reputation_rewards']").Text(), "[[72,50]]") {
		t.Errorf("legendary conflict drawer raw values still rendered on clean page")
	}
	if got := doc.Find("footer details.prov-drawer").Length(); got != 0 {
		t.Errorf("clean UI: footer provenance drawer count = %d, want 0", got)
	}
	// Quest description label non-regression.
	if got := strings.TrimSpace(doc.Find("tr[data-field='description'] th").Text()); got != "Description" {
		t.Errorf("quest description label regressed: %q", got)
	}
}

func TestSpellDescriptionLabelAndTrainersSection(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	// 130 trainers to verify the 100-row cap + exact Showing X of N caption.
	var trainerArr []string
	for i := 1; i <= 130; i++ {
		lvl := 0
		if i == 2 {
			lvl = 20
		}
		trainerArr = append(trainerArr, fmt.Sprintf(`{"npc_id":%d,"level":%d,"costs":{"6":1890},"rank_text":"Rank 1","skill_rank":0}`, 3000+i, lvl))
	}
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"spell:10": {
				fieldRow("spell", "10", "name", `"Fireball"`),
				fieldRow("spell", "10", "description", `"Hurls a fiery ball"`),
			},
			"spell:11": {
				fieldRow("spell", "11", "name", `"Frostbolt"`),
				fieldRow("spell", "11", "description", `"Launches ice"`),
			},
		},
		stmts: []oracle2.StatementRow{
			stmtRow("trainer_service", "10", "trainers", "world:eglink", "["+strings.Join(trainerArr, ",")+"]"),
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "3001"}: "Mage Trainer Alpha",
			{Kind: "npc", ID: "3002"}: "Mage Trainer Beta",
		},
	}
	q.fields["spell:10"][0].ValueJSON = `"Fireball"`
	q.fields["spell:10"][1].ValueJSON = `"Hurls a fiery ball"`

	h := newExtraRouter(q)
	body := getDetailHTML(t, h, "/spells/10")
	doc := semtest.ParseHTML(t, body)
	lbl := strings.TrimSpace(doc.Find("tr[data-field='description'] th").Text())
	if lbl != "Description" || lbl == "Completion text" {
		t.Fatalf("spell description row label = %q, want Description", lbl)
	}
	sec := doc.Find("section[data-section='spell-trainers']")
	if sec.Length() != 1 {
		t.Fatal("missing Taught by (trainer records) section")
	}
	if got := sec.Find("table.trainers-table tbody tr").Length(); got != 100 {
		t.Errorf("trainer rows shown = %d, want cap 100", got)
	}
	if !strings.Contains(sec.Text(), "Showing 100 of 130") {
		t.Errorf("missing Showing 100 of 130 caption: %q", sec.Text())
	}
	if got := strings.TrimSpace(sec.Find("a[href='/npcs/3001']").First().Text()); got != "[Mage Trainer Alpha]" {
		t.Errorf("trainer link text = %q, want [Mage Trainer Alpha]", got)
	}
	row1 := sec.Find("table.trainers-table tbody tr").Eq(0)
	if !strings.Contains(row1.Text(), "6: "+render.FormatMoney(1890)) {
		t.Errorf("cost cell not formatted via copper decoder + FormatMoney: %q", row1.Text())
	}
	// Row 1 has level 0 -> dash, never implying a 0 requirement.
	// Trainer table columns: Trainer, Location, Level, Cost.
	cells := row1.Find("td")
	if len(cells.Slice(0, cells.Length()).Nodes) != 4 {
		t.Errorf("trainer row cell count = %d, want 4 clean columns", cells.Length())
	}
	if strings.TrimSpace(cells.Eq(2).Text()) != "—" {
		t.Errorf("level 0 Level cell = %q, want —", strings.TrimSpace(cells.Eq(2).Text()))
	}
	if got := strings.TrimSpace(sec.Find("table.trainers-table tbody tr").Eq(1).Find("td").Eq(2).Text()); got != "20" {
		t.Errorf("level 20 Level cell = %q, want 20", got)
	}
	// Clean single-winner UI: trainer provenance drawer is intentionally removed.
	// The visible trainers section carries no raw layer tokens and the footer
	// emits no provenance drawer.
	if strings.Contains(sec.Text(), "world:eglink") || strings.Contains(sec.Text(), "annot:") {
		t.Errorf("visible trainers section leaked provenance tokens: %q", sec.Text())
	}
	if got := doc.Find("footer details.prov-drawer").Length(); got != 0 {
		t.Errorf("clean UI: footer provenance drawer count = %d, want 0", got)
	}

	// Honest empty state on spell with 0 trainer_service rows (no empty table).
	doc2 := semtest.ParseHTML(t, getDetailHTML(t, h, "/spells/11"))
	if !strings.Contains(doc2.Text(), "Not taught by trainers") {
		t.Errorf("spell 11 missing honest empty trainer note")
	}
	if strings.Contains(doc2.Text(), "No trainer_service rows") {
		t.Errorf("spell 11 still leaks trainer_service schema wording")
	}
	if doc2.Find("table.trainers-table").Length() != 0 {
		t.Errorf("empty trainers state must not render an empty Taught by table")
	}
	if strings.TrimSpace(doc2.Find("tr[data-field='description'] th").Text()) != "Description" {
		t.Errorf("spell 11 description label mismatch")
	}
}

func TestVendorH1StockTableAndPositionsMatchInput(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	stockJSON := `[
		{"item_id":2129,"name":"Stock Name A","stack":1,"costs":{"5":77},"client_buy_price":77},
		{"item_id":2379,"name":"Stock Name B","stack":2,"costs":{"5":75},"client_buy_price":75},
		{"item_id":2380,"name":"Stock Name C","stack":1,"costs":{"5":37},"client_buy_price":37,"limit":4}
	]`
	posJSON := `[{"map_x":0.4774,"map_y":0.4155,"ui_map":1429,"zone_id":12}]`
	stockFR := fieldRow("vendor", "1213", "stock", stockJSON)
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"vendor:1213": {
				fieldRow("vendor", "1213", "name", `"Godric Rothgar"`),
				stockFR,
				fieldRow("vendor", "1213", "positions", posJSON),
			},
		},
		stmts: []oracle2.StatementRow{
			stmtRow("zone", "12", "name", "client", `"Elwynn Forest"`),
			stmtRow("zone", "12", "uimap_id", "client", "1429"),
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "1213"}:  "Godric Rothgar",
			{Kind: "item", ID: "2129"}: "DB Shield Name",
			{Kind: "item", ID: "2379"}: "DB Vest Name",
			{Kind: "item", ID: "2380"}: "DB Belt Name",
			{Kind: "zone", ID: "12"}:   "Elwynn Forest",
		},
	}
	doc := semtest.ParseHTML(t, getDetailHTML(t, newExtraRouter(q), "/vendors/1213"))
	if got := doc.Find("title").Text(); got != "Godric Rothgar — Vendor — Notthott" {
		t.Errorf("vendor <title> = %q, want Godric Rothgar — Vendor — Notthott", got)
	}
	if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Godric Rothgar" {
		t.Errorf("vendor <h1> = %q, want Godric Rothgar", got)
	}
	if !strings.Contains(doc.Text(), "VENDOR #1213") {
		t.Errorf("VENDOR #1213 badge/subtitle not retained")
	}
	rows := doc.Find("section[data-section='vendor-stock'] table.stock-table tbody tr")
	if rows.Length() != 3 {
		t.Fatalf("stock table rows = %d, want 3 (match API stock len)", rows.Length())
	}
	wantItems := []string{"DB Shield Name", "DB Vest Name", "DB Belt Name"}
	wantPrices := []int64{77, 75, 37}
	for i := 0; i < 3; i++ {
		r := rows.Eq(i)
		if got := strings.TrimSpace(r.Find("td a").First().Text()); got != "["+wantItems[i]+"]" {
			t.Errorf("row %d item link = %q, want [%s] (from item name statements)", i, got, wantItems[i])
		}
		if wantTxt := render.FormatMoney(wantPrices[i]); !strings.Contains(r.Text(), wantTxt) {
			t.Errorf("row %d price cell = %q, missing formatted %s", i, r.Text(), wantTxt)
		}
	}
	// Raw JSON not the presentation in field cells. Clean single-winner UI: the
	// provenance drawer raw JSON payload no longer renders, and no footer drawer
	// is emitted, while the visible stock table above keeps the real values.
	stockCellVisible := doc.Find("tr[data-field='stock'] td").First().Find("div").First().Text()
	if strings.Contains(stockCellVisible, `"item_id"`) {
		t.Errorf("stock field row still shows raw JSON text: %q", stockCellVisible)
	}
	if strings.Contains(doc.Find("footer div[data-field='stock']").Text(), `"item_id":2129`) {
		t.Errorf("clean UI: provenance drawer raw JSON for stock still rendered")
	}
	if got := doc.Find("footer details.prov-drawer").Length(); got != 0 {
		t.Errorf("clean UI: footer provenance drawer count = %d, want 0", got)
	}
	// Positions rendered as plain zone text + plain coords; the summary above
	// STOCK carries the zone link so the page href multiset stays exact while
	// the map caption link inside the locations section stays intact.
	posSec := doc.Find("section[data-section='vendor-positions']")
	if got := strings.TrimSpace(posSec.Find("li span").First().Text()); got != "[Elwynn Forest]" {
		t.Errorf("positions zone label = %q, want [Elwynn Forest]", got)
	}
	if got := strings.TrimSpace(posSec.Find("figure a[href='/zones/12']").Text()); got != "[Elwynn Forest]" {
		t.Errorf("map caption zone link = %q, want [Elwynn Forest]", got)
	}
	if !strings.Contains(posSec.Text(), "47.7, 41.5") || strings.Contains(posSec.Text(), "%") {
		t.Errorf("positions must render plain zone coords without %%, got %q", posSec.Text())
	}
	if summary := doc.Find("[data-vendor-summary]"); summary.Length() != 1 || !strings.Contains(summary.Text(), "47.7, 41.5") || !strings.Contains(summary.Text(), "[Elwynn Forest]") {
		t.Errorf("vendor summary missing plain zone/coords: %q", summary.Text())
	}
	if got := strings.TrimSpace(posSec.Find("a[href='/npcs/1213']").First().Text()); got != "[Godric Rothgar]" {
		t.Errorf("NPC page link = %q, want [Godric Rothgar]", got)
	}
}

func TestItemSourcesArraysObjectNullChanceCapAndKindLookup(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	// Build a 35-entry designed array for a second item to test the 30-row cap.
	big := make([]string, 0, 35)
	for i := 1; i <= 35; i++ {
		big = append(big, fmt.Sprintf(`{"chance":1.5,"source_id":%d,"source_kind":"npc"}`, 5000+i))
	}
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"item:2589": {fieldRow("item", "2589", "name", `"Linen Cloth"`)},
			"item:3000": {fieldRow("item", "3000", "name", `"Capped Item"`)},
			"item:3001": {fieldRow("item", "3001", "name", `"No Source Item"`)},
		},
		stmts: []oracle2.StatementRow{
			stmtRow("item_source", "2589", "designed", "world:polestar", `[{"chance":11.9,"source_id":3,"source_kind":"npc"},{"chance":null,"source_id":2847,"source_kind":"object"}]`),
			stmtRow("item_source", "2589", "recorded", "world:eglink", `[{"chance":45.45,"source_id":40,"source_kind":"npc"}]`),
			stmtRow("item_source", "2589", "chance", "world:eglink", `{"chance":25.0,"windows":8,"source_id":1529,"source_kind":"npc"}`),
			stmtRow("item_source", "2589", "chance", "world:polestar", `{"chance":null,"windows":2,"source_id":9999,"source_kind":"object"}`),
			stmtRow("item_source", "2589", "recorded_base_sources", "world:eglink", `2`),
			stmtRow("item_source", "3000", "designed", "world:polestar", "["+strings.Join(big, ",")+"]"),
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "3"}:       "Defias Thug",
			{Kind: "npc", ID: "2847"}:    "WRONG NPC NAME FOR OBJECT",
			{Kind: "object", ID: "2847"}: "Copper Vein",
			{Kind: "npc", ID: "40"}:      "Other NPC",
			{Kind: "npc", ID: "1529"}:    "Third NPC",
		},
	}
	h := newExtraRouter(q)
	body := getDetailHTML(t, h, "/items/2589")
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find("section[data-section='item-sources']")
	rows := sec.Find("table.sources-table tbody tr")
	if rows.Length() != 5 {
		t.Fatalf("item source rows = %d, want 5 (recorded_base_sources excluded)", rows.Length())
	}
	if got := strings.TrimSpace(sec.Find("a[href='/npcs/3']").Text()); got != "[Defias Thug]" {
		t.Errorf("NPC source link = %q, want [Defias Thug]", got)
	}
	if got := strings.TrimSpace(sec.Find("a[href='/objects/2847']").Text()); got != "[Copper Vein]" {
		t.Errorf("object source link = %q, want [Copper Vein] (kind='object' lookup)", got)
	}
	// Null chance rows render the plain 'unknown' label, never 0% or the raw
	// schema placeholder; numeric renders %.
	var nullRows, pctRows int
	rows.Each(func(_ int, s *goquery.Selection) {
		ch := strings.TrimSpace(s.Find("td.chance").Text())
		if ch == "unknown" {
			nullRows++
		} else if strings.HasSuffix(ch, "%") {
			pctRows++
		}
	})
	if nullRows != 2 || pctRows != 3 {
		t.Errorf("chance formatting: nullRows=%d (want 2) pctRows=%d (want 3)", nullRows, pctRows)
	}
	if strings.Contains(sec.Text(), "0%") {
		t.Errorf("null chance rendered as 0%% — forbidden")
	}
	tableText := sec.Find("table.sources-table").Text()
	if !strings.Contains(tableText, "Recorded drop table") {
		t.Errorf("visible Basis column missing clean 'Recorded drop table' label: %q", tableText)
	}
	if strings.Contains(tableText, "designed") || strings.Contains(tableText, "world:") || strings.Contains(tableText, "annot:") {
		t.Errorf("visible sources table leaks raw basis/layer tokens: %q", tableText)
	}
	if strings.Contains(sec.Find("thead").Text(), "Source layer") {
		t.Errorf("visible sources table still has a Source layer column")
	}
	// Clean single-winner UI: raw basis/layer provenance chrome is intentionally
	// removed from the page (no footer drawer, no inline section drawer). The
	// clean Basis column above stays asserted, and raw schema/layer tokens must
	// never leak into the visible section text.
	if got := doc.Find("footer details.prov-drawer").Length(); got != 0 {
		t.Errorf("clean UI: footer provenance drawer count = %d, want 0", got)
	}
	if got := sec.Find("details.record-section-prov").Length(); got != 0 {
		t.Errorf("clean UI: inline section provenance drawer count = %d, want 0", got)
	}
	if secText := sec.Text(); strings.Contains(secText, "world:polestar") || strings.Contains(secText, "world:eglink") || strings.Contains(secText, "annot:") {
		t.Errorf("visible sources section leaked raw layer tokens: %q", secText)
	}

	// Cap 30 with exact Showing X of N.
	secCap := semtest.ParseHTML(t, getDetailHTML(t, h, "/items/3000")).Find("section[data-section='item-sources']")
	if got := secCap.Find("tbody tr").Length(); got != 30 || !strings.Contains(secCap.Text(), "Showing 30 of 35") {
		t.Errorf("cap check: rows=%d captionHas=%v", got, strings.Contains(secCap.Text(), "Showing 30 of 35"))
	}
	// Absent item_source -> clean page renders no sources section/table and no
	// fabricated source rows; the empty ItemSourcesVM model renders no table.
	docEmpty := semtest.ParseHTML(t, getDetailHTML(t, h, "/items/3001"))
	if got := docEmpty.Find("section[data-section='item-sources']").Length(); got != 0 {
		t.Errorf("absent item_source rendered %d sources sections, want 0", got)
	}
	if got := docEmpty.Find("table.sources-table").Length(); got != 0 {
		t.Errorf("absent item_source rendered %d sources tables, want 0", got)
	}
	if got := docEmpty.Find("table.sources-table tbody tr").Length(); got != 0 {
		t.Errorf("absent item_source rendered %d source rows, want 0", got)
	}
	if !strings.Contains(docEmpty.Text(), "No Source Item") {
		t.Errorf("absent item_source page lost the item name")
	}
	var emptyModel strings.Builder
	if err := records.ItemSourcesSection(records.ItemSourcesVM{}).Render(context.Background(), &emptyModel); err != nil {
		t.Fatalf("render empty ItemSourcesSection: %v", err)
	}
	if emptyHTML := emptyModel.String(); strings.Contains(emptyHTML, "<table") || strings.Contains(emptyHTML, "<section") || strings.Contains(emptyHTML, "0%") {
		t.Errorf("empty ItemSourcesVM fabricated source chrome: %q", emptyHTML)
	}
}

func TestMethodMMapLabelWordsZeroOnFixtureMaps(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	q := &fakeExtraQuerier{
		fields: map[string][]oracle2.FieldRow{
			"npc:5": {
				fieldRow("npc", "5", "name", `"Mapped NPC"`),
				fieldRow("npc", "5", "zone", "12"),
			},
		},
		stmts: []oracle2.StatementRow{
			stmtRow("zone", "12", "name", "client", `"Elwynn Forest"`),
			stmtRow("zone", "12", "uimap_id", "client", "1429"),
			stmtRow("npc_spawn", "5", "points", "world:questie", `[{"x":10,"y":20,"map":12}]`),
		},
		names: map[oracle2.EntityRef]string{{Kind: "npc", ID: "5"}: "Mapped NPC", {Kind: "zone", ID: "12"}: "Elwynn Forest"},
	}
	counts := semtest.MeasureHTML(getDetailHTML(t, newExtraRouter(q), "/npcs/5"))
	if counts.MapLabelWords != 0 {
		t.Errorf("Method M map_label_words = %d, want 0 (SVG text forbidden)", counts.MapLabelWords)
	}
}

func TestQuestLocationsMapCapThreeZones(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	fields := []oracle2.FieldRow{
		fieldRow("quest", "70", "title", `"Four Zone Quest"`),
		fieldRow("quest", "70", "givers", `[{"id":1,"kind":"npc"}]`),
		fieldRow("quest", "70", "finishers", `[{"id":2,"kind":"npc"},{"id":3,"kind":"npc"},{"id":4,"kind":"npc"}]`),
	}
	stmts := []oracle2.StatementRow{}
	names := map[oracle2.EntityRef]string{}
	for i := 1; i <= 4; i++ {
		area := 100 + i
		stmts = append(stmts,
			stmtRow("zone", strconv.Itoa(area), "name", "client", fmt.Sprintf(`"Zone %d"`, area)),
			stmtRow("zone", strconv.Itoa(area), "uimap_id", "client", strconv.Itoa(1400+i)),
			stmtRow("npc_spawn", strconv.Itoa(i), "points", "world:questie", fmt.Sprintf(`[{"x":10,"y":20,"map":%d}]`, area)),
		)
		names[oracle2.EntityRef{Kind: "npc", ID: strconv.Itoa(i)}] = fmt.Sprintf("NPC %d", i)
	}
	q := &fakeExtraQuerier{fields: map[string][]oracle2.FieldRow{"quest:70": fields}, stmts: stmts, names: names}
	sec := semtest.ParseHTML(t, getDetailHTML(t, newExtraRouter(q), "/quests/70")).Find("section[data-section='quest-locations']")
	if got := sec.Find("figure.record-map").Length(); got != 3 {
		t.Errorf("quest zone maps rendered = %d, want cap 3", got)
	}
	if !strings.Contains(sec.Text(), "Showing 3 of 4 zone maps") {
		t.Errorf("missing Showing 3 of 4 zone maps caption: %q", sec.Text())
	}
}

// TestLivePGS4RecordMapsFields runs only when NOTTHOTT_TEST_DSN is set (host
// verification; GitHub CI without PG skips it cleanly).
func TestLivePGS4RecordMapsFields(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_TEST_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_TEST_DSN not set; skipping live S4 record checks")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()
	// Match the zones surface's production map-art dir when not explicitly overridden.
	if os.Getenv("NOTTHOTT_MAP_ART_DIR") == "" {
		t.Setenv("NOTTHOTT_MAP_ART_DIR", "/home/ian/notthott-maps/zone/art")
	}
	h := platform.NewRouter(pool, records.Routes())

	npcBody := getDetailHTML(t, h, "/npcs/1213")
	npcDoc := semtest.ParseHTML(t, npcBody)
	if npcDoc.Find("section[data-section='locations'] figure.record-map img[src='/map-art/1429.png']").Length() != 1 {
		t.Errorf("live /npcs/1213 missing map-art 1429 img")
	}
	if npcDoc.Find("section[data-section='locations'] circle[data-pin]").Length() != 1 {
		t.Errorf("live /npcs/1213 expected exactly 1 pin on primary map")
	}

	q65 := getDetailHTML(t, h, "/quests/65")
	q65Doc := semtest.ParseHTML(t, q65)
	repA := q65Doc.Find("tr[data-field='reputation_rewards'] a[href='/factions/72']")
	if strings.TrimSpace(repA.Text()) != "[Stormwind]" {
		t.Errorf("live /quests/65 faction 72 link = %q, want [Stormwind]", repA.Text())
	}
	if q65Doc.Find("section[data-section='quest-locations'] a[href='/npcs/234']").Length() == 0 {
		t.Errorf("live /quests/65 quest locations missing Gryan pin/link")
	}
	// Gryan (234) verified spawn is in Westfall area 40 -> UiMap 1436.
	if q65Doc.Find("section[data-section='quest-locations'] figure.record-map img[src='/map-art/1436.png']").Length() == 0 {
		t.Log("live /quests/65 Westfall map art img absent (sidecar missing on host?)")
	}
	if strings.TrimSpace(q65Doc.Find("tr[data-field='finishers'] a[href='/npcs/266']").Text()) != "[Wiley the Black]" {
		t.Errorf("live /quests/65 finisher 266 link label must resolve from DB npc name: %q", q65Doc.Find("tr[data-field='finishers'] a[href='/npcs/266']").Text())
	}

	v1213 := getDetailHTML(t, h, "/vendors/1213")
	v1213Doc := semtest.ParseHTML(t, v1213)
	if strings.TrimSpace(v1213Doc.Find("h1").First().Text()) != "Godric Rothgar" {
		t.Errorf("live /vendors/1213 H1 = %q", strings.TrimSpace(v1213Doc.Find("h1").First().Text()))
	}
	if v1213Doc.Find("table.stock-table tbody tr").Length() != 8 {
		t.Errorf("live /vendors/1213 stock rows = %d, want 8 (API parity)", v1213Doc.Find("table.stock-table tbody tr").Length())
	}

	s13375 := getDetailHTML(t, h, "/spells/13375")
	if got := strings.TrimSpace(semtest.ParseHTML(t, s13375).Find("tr[data-field='description'] th").Text()); got != "Description" {
		t.Errorf("live /spells/13375 description label = %q, want Description", got)
	}
	s10 := getDetailHTML(t, h, "/spells/10")
	if semtest.ParseHTML(t, s10).Find("section[data-section='spell-trainers'] a[href='/npcs/3047']").Length() == 0 {
		t.Errorf("live /spells/10 trainer records missing /npcs/3047")
	}
	i2589 := getDetailHTML(t, h, "/items/2589")
	if !strings.Contains(i2589, "Showing 30 of") {
		t.Errorf("live /items/2589 missing capped Sources table")
	}

	// Budget file routes including /vendors/66 remain within max_reading and 0 map labels.
	budgetRoutes := []struct {
		path string
		max  int
	}{
		{"/quests/5", 487},
		{"/npcs/2671", 295},
		{"/items/19019", 440},
		{"/items/733", 397},
		{"/vendors/66", 665},
	}
	for _, br := range budgetRoutes {
		counts := semtest.MeasureHTML(getDetailHTML(t, h, br.path))
		if err := semtest.CheckBudget(counts, br.max, 0); err != nil {
			t.Errorf("density budget %s: %v (counts=%+v)", br.path, err, counts)
		} else {
			t.Logf("density %s OK: reading=%d (max %d) map_label_words=%d", br.path, counts.Reading, br.max, counts.MapLabelWords)
		}
	}
}
