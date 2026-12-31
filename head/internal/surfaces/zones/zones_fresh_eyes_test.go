package zones

import (
	"net/http"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// Fresh-eyes P0-3 / P1: /zones index carries a computed totals subtitle and
// human-readable State option labels (no UiMap jargon) while keeping every
// <option value> and row href unchanged.
func TestZonesIndexSubtitleAndOptionValues(t *testing.T) {
	q := &stubZonesQuerier{
		meta:      oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:      []oracle2.ZoneBrowseRow{{ID: "12", Name: "Elwynn Forest", State: "ok"}},
		total:     1460,
		mainZones: 45,
		opts: &oracle2.ZoneBrowseOptions{
			States:     []string{"no_uimap", "ok", "quest_sort"},
			Continents: []int64{0, 1},
		},
	}
	rec := zoneRun(q, "/zones", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /zones status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())

	sub := doc.Find("[data-zone-browse-summary]")
	wantSub := "1,460 map areas and sub-areas including 45 main zones — use the filters below to narrow down."
	if sub.Length() != 1 || strings.TrimSpace(sub.Text()) != wantSub {
		t.Errorf("browse subtitle = %d %q, want %q", sub.Length(), strings.TrimSpace(sub.Text()), wantSub)
	}

	// <option value> attributes and order must stay exactly as the query emits.
	var vals []string
	doc.Find("form.bfilters select option").Each(func(_ int, s *goquery.Selection) {
		vals = append(vals, s.AttrOr("value", ""))
	})
	wantVals := []string{"", "no_uimap", "ok", "quest_sort", "", "0", "1"}
	if strings.Join(vals, "|") != strings.Join(wantVals, "|") {
		t.Errorf("option value sequence = %v, want %v", vals, wantVals)
	}
	// No UiMap jargon anywhere in the visible page (option labels included).
	visible := doc.Find("main").Clone()
	visible.Find("details").Remove()
	if strings.Contains(visible.Text(), "UiMap") {
		t.Errorf("visible /zones text still mentions UiMap: %q", visible.Text())
	}
	hrefs := []string{}
	doc.Find("table.results tbody tr td:first-child a[href]").Each(func(_ int, s *goquery.Selection) {
		hrefs = append(hrefs, s.AttrOr("href", ""))
	})
	if len(hrefs) != 1 || hrefs[0] != "/zones/12" {
		t.Errorf("row hrefs = %v, want [/zones/12]", hrefs)
	}
}

// Fresh-eyes P0-3 / P1 + locked S7 B: /zones/12 hides the raw Fields table and
// level provenance inside one closed Fields & provenance drawer, keeps every
// tr[data-field], and omits the empty Dungeons in this zone panel entirely
// (no empty heading card when the zone holds no dungeon links).
func TestZoneDetailFreshEyesDrawerAndCopy(t *testing.T) {
	minLv, maxLv := int64(1), int64(10)
	q := &detailStubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		det: &oracle2.ZoneDetail{
			ID:               "12",
			Name:             "Elwynn Forest",
			State:            "ok",
			UIMapName:        "Elwynn Forest",
			LevelRange:       &oracle2.ZoneLevelRange{Min: &minLv, Max: &maxLv, Tier: "anchor", Label: "warcraft_wiki_curated", Method: "anchor_wiki"},
			LevelRangeSource: "zone",
			Fields: []oracle2.FieldRow{
				{Kind: "zone", EntityID: "12", Property: "area_bit", ValueJSON: "126", Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
				{Kind: "zone", EntityID: "12", Property: "region_1", ValueJSON: "-19199.900390625", Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
				{Kind: "zone", EntityID: "12", Property: "uimap_id", ValueJSON: "1429", Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
			},
		},
	}
	rec := runZoneDetail(q, "12")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /zones/12 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	// Visible subtitle is the clean level range only.
	if got := strings.TrimSpace(doc.Find(".level-range").Text()); got != "Level 1–10" {
		t.Errorf(".level-range = %q, want Level 1–10", got)
	}
	if strings.Contains(doc.Find("p.text-sm.text-base-content\\/80").First().Text(), "anchor") {
		t.Error("subtitle still shows level provenance outside details")
	}

	// One closed details titled Fields & provenance holds every tr[data-field].
	var drawer *goquery.Selection
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Find("summary").First().Text()) == "Fields & provenance" {
			drawer = s
		}
	})
	if drawer == nil {
		t.Fatal("missing Fields & provenance details drawer")
	}
	if _, hasOpen := drawer.Attr("open"); hasOpen {
		t.Error("Fields & provenance drawer must be closed by default")
	}
	rows := doc.Find("tr[data-field]")
	if rows.Length() != 4 {
		t.Fatalf("tr[data-field] count = %d, want 4 (id + 3 fields)", rows.Length())
	}
	rows.Each(func(i int, r *goquery.Selection) {
		if r.ParentsFiltered("details").Length() == 0 {
			t.Errorf("tr[data-field] #%d is outside any <details>", i)
		}
	})

	visible := doc.Find("main").Clone()
	visible.Find("details").Remove()
	vt := visible.Text()
	for _, bad := range []string{"-19199", "Area bit", "anchor", "warcraft_wiki_curated", "UiMap"} {
		if strings.Contains(vt, bad) {
			t.Errorf("visible /zones/12 text outside <details> still contains %q: %q", bad, vt)
		}
	}
	for _, want := range []string{"-19199.900390625", "Area bit", "warcraft_wiki_curated", "Level 1–10 (anchor · warcraft_wiki_curated)"} {
		if !strings.Contains(body, want) {
			t.Errorf("raw HTML lost provenance string %q", want)
		}
	}

	// Locked S7 B: a zone with no dungeon links renders no Dungeons in this
	// zone card at all (never an empty heading panel).
	if n := doc.Find(`section[aria-label="Dungeons in this zone"]`).Length(); n != 0 {
		t.Errorf("empty zone rendered %d Dungeons in this zone card(s), want 0", n)
	}
	if strings.Contains(vt, "Dungeons in this zone") {
		t.Errorf("visible /zones/12 text outside <details> still shows an empty Dungeons heading: %q", vt)
	}
	if strings.Contains(vt, "No dungeons recorded in this zone yet.") {
		t.Error("visible /zones/12 text outside <details> still shows the old empty dungeons sentence")
	}
}
