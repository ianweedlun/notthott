package dungeons

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// Fresh-eyes P0-4: /dungeons fills the Zone column from verified held map data
// (plain text, no new row anchors), disambiguates duplicate names, and renders
// an unnamed instance cleanly — while option values and row hrefs stay intact.
func TestBrowseFreshEyesZoneFillUnnamedAndDisambig(t *testing.T) {
	z1337 := int64(1337)
	z3428 := int64(3428)
	q := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows: []oracle2.DungeonBrowseRow{
			{ID: "36", Name: "Deadmines", InstanceType: "dungeon", EncounterCount: int64Ptr(8)},
			{ID: "70", Name: "Uldaman", InstanceType: "dungeon", EncounterCount: int64Ptr(4), ZoneID: &z1337, ZoneName: "Uldaman"},
			{ID: "531", Name: "Ahn'Qiraj Temple", InstanceType: "raid", EncounterCount: int64Ptr(9), ZoneID: &z3428, ZoneName: "Ahn'Qiraj"},
			{ID: "533", Name: "Naxxramas", InstanceType: "raid", EncounterCount: int64Ptr(15)},
			{ID: "2921", Name: "Naxxramas", InstanceType: "dungeon", EncounterCount: int64Ptr(1)},
			{ID: "3002", Name: "", InstanceType: "", EncounterCount: int64Ptr(2)},
			{ID: "9999", Name: "No Zone Dungeon", InstanceType: "dungeon", EncounterCount: int64Ptr(1)},
		},
		total: 7,
		types: []string{"dungeon", "raid"},
		resolvedZones: map[string]ZoneRef{
			"36":   {ID: 40, Name: "Westfall"},
			"70":   {ID: 3, Name: "Badlands"},
			"533":  {ID: 139, Name: "Eastern Plaguelands"},
			"2921": {ID: 139, Name: "Eastern Plaguelands"},
		},
	}
	req := httptest.NewRequest(http.MethodGet, "/dungeons", nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("browse status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())

	// Option values remain exactly as before.
	var opts []string
	doc.Find("form.bfilters select option").Each(func(_ int, s *goquery.Selection) {
		opts = append(opts, s.AttrOr("value", ""))
	})
	if strings.Join(opts, "|") != "|dungeon|raid" {
		t.Errorf("option values = %v, want [\"\" dungeon raid]", opts)
	}

	rows := doc.Find("table.results tbody tr")
	if rows.Length() != 7 {
		t.Fatalf("browse rows = %d, want 7", rows.Length())
	}
	wantZone := []string{"Westfall", "Badlands", "[Ahn'Qiraj]", "Eastern Plaguelands", "Eastern Plaguelands", "–", "–"}
	for i, want := range wantZone {
		cell := rows.Eq(i).Find("td").Eq(3)
		if got := strings.TrimSpace(cell.Text()); got != want {
			t.Errorf("row %d zone cell = %q, want %q", i, got, want)
		}
	}
	// Newly resolved rows are plain text: only the pre-existing 531 zone link remains.
	if got := rows.Eq(0).Find("td").Eq(3).Find("a").Length(); got != 0 {
		t.Errorf("newly resolved row rendered %d zone anchors, want 0", got)
	}
	if got := rows.Eq(1).Find("td").Eq(3).Find("a").Length(); got != 0 {
		t.Errorf("resolved equal-name row rendered %d zone anchors, want 0", got)
	}
	zl := rows.Eq(2).Find(`td a[href="/zones/3428"]`)
	if zl.Length() != 1 || strings.TrimSpace(zl.Text()) != "[Ahn'Qiraj]" {
		t.Errorf("existing zone link altered: count %d text %q", zl.Length(), zl.Text())
	}

	// Duplicate Naxxramas rows carry muted type suffixes; both links unchanged.
	if txt := rows.Eq(3).Find("td").First().Text(); !strings.Contains(txt, "[Naxxramas]") || !strings.Contains(txt, "(Raid)") {
		t.Errorf("Naxxramas #533 cell = %q, want [Naxxramas] + (Raid)", txt)
	}
	if txt := rows.Eq(4).Find("td").First().Text(); !strings.Contains(txt, "[Naxxramas]") || !strings.Contains(txt, "(Dungeon)") {
		t.Errorf("Naxxramas #2921 cell = %q, want [Naxxramas] + (Dungeon)", txt)
	}

	// Unnamed row renders "Unnamed instance" with href unchanged.
	unnamed := rows.Eq(5).Find(`td a[href="/dungeons/3002"]`)
	if unnamed.Length() != 1 || strings.TrimSpace(unnamed.Text()) != "[Unnamed instance]" {
		t.Errorf("unnamed row link = count %d text %q", unnamed.Length(), unnamed.Text())
	}
	visible := doc.Find("main").Clone()
	visible.Find("details").Remove()
	if strings.Contains(visible.Text(), "name not available") {
		t.Error("visible /dungeons text still shows name-not-available fallback")
	}

	// Dungeon row href sequence is unchanged.
	var hrefs []string
	doc.Find("table.results tbody tr td:first-child a[href^=\"/dungeons/\"]").Each(func(_ int, s *goquery.Selection) {
		hrefs = append(hrefs, s.AttrOr("href", ""))
	})
	wantHrefs := []string{"/dungeons/36", "/dungeons/70", "/dungeons/531", "/dungeons/533", "/dungeons/2921", "/dungeons/3002", "/dungeons/9999"}
	if strings.Join(hrefs, "|") != strings.Join(wantHrefs, "|") {
		t.Errorf("dungeon href sequence = %v, want %v", hrefs, wantHrefs)
	}
}

// Fresh-eyes P0-3/P0-4: /dungeons/36 keeps its Fields table and UiMap/gap
// tokens inside closed drawers, replaces the jargon column header, and uses a
// player-facing group-finder line with the numeric activity ID on an attribute.
func TestDungeonDetailFreshEyesDrawers(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	rec := deadminesStubRec()
	rec.GroupFinderActivities = []oracle2.DungeonActivity{
		{ID: 799, DifficultyName: "Normal", MinLevel: int64Ptr(17), MaxLevelSuggestion: int64Ptr(26), MaxPlayers: int64Ptr(5)},
	}
	q := &lootStubQuerier{
		stubQuerier: &stubQuerier{
			meta:       oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 713466},
			rec:        rec,
			uimapZones: map[int64]uimapZoneStub{1436: {id: 40, name: "Westfall"}},
		},
		sourceRows: []oracle2.StatementRow{
			{Kind: "item_source", EntityID: "2589", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance": 50, "source_id": 639, "source_kind": "npc"}]`},
		},
		metaRows: []oracle2.StatementRow{
			{Kind: "item", EntityID: "2589", Property: "name", ValueJSON: `"Linen Cloth"`},
		},
	}
	body := newDetailReq(t, "/dungeons/36", q).Body.String()
	doc := semtest.ParseHTML(t, body)

	// Data & provenance drawer exists, is closed, and holds every tr[data-field].
	var drawer *goquery.Selection
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Find("summary").First().Text()) == "Data & provenance" {
			drawer = s
		}
	})
	if drawer == nil {
		t.Fatal("missing Data & provenance details drawer")
	}
	if _, hasOpen := drawer.Attr("open"); hasOpen {
		t.Error("Data & provenance drawer must be closed by default")
	}
	rows := doc.Find("tr[data-field]")
	if rows.Length() != len(rec.Fields) {
		t.Fatalf("tr[data-field] count = %d, want %d", rows.Length(), len(rec.Fields))
	}
	rows.Each(func(i int, r *goquery.Selection) {
		if r.ParentsFiltered("details").Length() == 0 {
			t.Errorf("tr[data-field] #%d is outside any <details>", i)
		}
	})
	doc.Find("div[data-field]").Each(func(i int, d *goquery.Selection) {
		if d.ParentsFiltered("details").Length() == 0 {
			t.Errorf("footer provenance div[data-field] #%d is outside any <details>", i)
		}
	})

	// Visible text outside details is clean.
	visible := doc.Find("main").Clone()
	visible.Find("details").Remove()
	vt := strings.Join(strings.Fields(visible.Text()), " ")
	for _, bad := range []string{"UiMap", "gaps:", "held", "present", "annot:", "world:", "activity 799", "min level", "Basis / layer", "designed"} {
		if strings.Contains(vt, bad) {
			t.Errorf("visible /dungeons/36 text outside <details> contains %q: %s", bad, vt)
		}
	}
	for _, want := range []string{"Group finder", "Entrance: [Westfall] (38.2, 77.5)", "Normal · levels 17–26 · 5 players", "Game data drop table"} {
		if !strings.Contains(vt, want) {
			t.Errorf("visible /dungeons/36 text missing %q: %s", want, vt)
		}
	}
	// Locked S7 B (owner-locked 2026-12-30): the group finder sub-block is an
	// <h3>Group finder</h3> sub-heading inside the Encounters card — the old
	// trailing-colon "Group finder:" h2 must never come back.
	if strings.Contains(vt, "Group finder:") {
		t.Errorf("visible /dungeons/36 text still renders the trailing-colon 'Group finder:' heading: %s", vt)
	}
	if got := strings.Join(strings.Fields(doc.Find(`section[aria-labelledby="encounters-heading"] h3`).First().Text()), " "); got != "Group finder" {
		t.Errorf("group finder sub-heading = %q, want %q", got, "Group finder")
	}

	// Raw HTML keeps machine values inside drawers/attributes.
	for _, want := range []string{"gaps: zone_not_recorded", "on UiMap 1436", `data-activity-id="799"`} {
		if !strings.Contains(body, want) {
			t.Errorf("raw HTML lost %q", want)
		}
	}
	if strings.Contains(body, "Basis / layer") {
		t.Error("raw HTML still contains the old Basis / layer header")
	}
	lootSec := doc.Find(`section[aria-labelledby="loot-sources-heading"]`)
	if got := strings.TrimSpace(lootSec.Find("table thead th").Last().Text()); got != "Source" {
		t.Errorf("loot last column header = %q, want Source", got)
	}
	if strings.Contains(strings.TrimSpace(lootSec.Find("tbody").Text()), "designed") {
		t.Error("loot table cell still renders raw designed basis word")
	}
}
