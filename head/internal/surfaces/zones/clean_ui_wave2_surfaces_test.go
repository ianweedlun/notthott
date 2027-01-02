package zones

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func assertW2SCleanZonesHTML(t *testing.T, label, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("%s: parse HTML: %v", label, err)
	}
	if n := doc.Find("details.prov-drawer").Length(); n != 0 {
		t.Errorf("%s: %d details.prov-drawer elements rendered", label, n)
	}
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		cls, _ := s.Attr("class")
		for _, tok := range strings.Fields(cls) {
			if tok == "prov-drawer" {
				t.Errorf("%s: details has prov-drawer class token (%q)", label, cls)
			}
		}
	})
	removedExact := map[string]bool{
		"Rare pin source": true, "Service pin source": true, "Derived entrance source": true,
		"Map pin source": true, "Map art provenance": true, "Fields & provenance": true, "Map layers & pins": true,
	}
	doc.Find("summary").Each(func(_ int, s *goquery.Selection) {
		sum := strings.TrimSpace(s.Text())
		low := strings.ToLower(sum)
		if strings.Contains(low, "provenance") || strings.Contains(low, "world:") || strings.Contains(low, "map source") ||
			strings.Contains(low, "entrance source") || strings.Contains(low, "pin source") {
			t.Errorf("%s: provenance/source summary rendered: %q", label, sum)
		}
		if removedExact[sum] {
			t.Errorf("%s: removed summary label still rendered: %q", label, sum)
		}
	})
	doc.Find("h1, h2").Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(strings.ToLower(s.Text()), "provenance") {
			t.Errorf("%s: heading mentions provenance: %q", label, s.Text())
		}
	})
	for _, mode := range []string{"full", "outside-details"} {
		c := doc.Clone()
		c.Find("script, style, noscript, template").Remove()
		if mode == "outside-details" {
			c.Find("details").Remove()
		}
		txt := c.Text()
		low := strings.ToLower(txt)
		for _, bad := range []string{"world:questie", "world:polestar", "world:eglink", "annot:cjber", "annot:foreverfraddons", "source layer"} {
			if strings.Contains(low, bad) {
				t.Errorf("%s (%s text): forbidden provenance string %q present", label, mode, bad)
			}
		}
	}
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		c := s.Clone()
		c.Find("summary").First().Remove()
		if strings.TrimSpace(c.Text()) == "" {
			t.Errorf("%s: empty <details> shell rendered (summary=%q)", label, strings.TrimSpace(s.Find("summary").First().Text()))
		}
	})
	return doc
}

func TestCleanUIWave2ZonesDetailShapes(t *testing.T) {
	// Shape 1: map art + spawn pins + fields mixed with multi-statement provenance rows.
	q := setupWestfallArtFixture(t)
	q.det.Fields = []oracle2.FieldRow{
		{Kind: "zone", EntityID: "40", Property: "uimap_id", ValueJSON: "1436", Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 2},
		{Kind: "zone", EntityID: "40", Property: "area_bit", ValueJSON: "126", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.71619", StatementCount: 2},
	}
	q.det.Statements = []oracle2.StatementRow{
		{GUID: "zone:40:area_bit:1", Kind: "zone", EntityID: "40", Property: "area_bit", ValueJSON: "126", Rank: "normal", Layer: "client", Source: "client:AreaTable", TargetBuild: "1.60.1.71619"},
		{GUID: "zone:40:area_bit:c1", Kind: "zone", EntityID: "40", Property: "area_bit", ValueJSON: "125", Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.71619"},
	}
	prov := &zoneSpawnFakeProvider{npcs: []zoneSpawnPoint{
		{EntityID: "101", Name: "Defias Thug", Map: 40, X: 25.39, Y: 89.75, Layer: "world:questie"},
	}}
	rec, body := zoneSpawnRunDetail(t, q, prov, "/zones/40")
	if rec.Code != 200 {
		t.Fatalf("shape 1 status = %d, want 200", rec.Code)
	}
	doc := assertW2SCleanZonesHTML(t, "zone-spawn-fields", body)
	if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Westfall" {
		t.Errorf("zone h1 = %q, want Westfall", got)
	}
	if doc.Find(`figure.zone-map img[src="/map-art/1436.png"]`).Length() != 1 {
		t.Error("zone map art image missing")
	}
	if doc.Find("g.zone-spawn-pins a.zone-spawn-pin").Length() != 1 {
		t.Error("spawn map pin missing after removing pin source drawers")
	}
	if rows := doc.Find("tr[data-field]"); rows.Length() != 3 {
		t.Errorf("fields rows = %d, want 3 (id + 2 fields)", rows.Length())
	}
	spawnSum := doc.Find(`[data-section="zone-spawn-pins"] summary`).First().Text()
	if !strings.Contains(spawnSum, "distinct NPC records with spawn points on this zone") || strings.Contains(spawnSum, "world:") {
		t.Errorf("clean spawn table summary = %q", spawnSum)
	}
	// Render plain detail too so zone spawn table summary renders when SpawnTableCaption is set.
	plain := runZoneDetail(q, "40")
	if plain.Code != 200 {
		t.Fatalf("plain zone detail status = %d", plain.Code)
	}
	pdoc := assertW2SCleanZonesHTML(t, "zone-fields-plain", plain.Body.String())
	if pdoc.Find("figure.zone-map svg").Length() != 1 {
		t.Error("zone map svg missing on plain render")
	}

	// Shape 2: no UiMap / empty location with NPC roster rows carrying world:questie layer metadata.
	q2 := &detailStubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		det:  &oracle2.ZoneDetail{ID: "1259", Name: "Unmapped Vale", State: "no_uimap"},
		npcs: []oracle2.ZoneRosterRef{{ID: "201", Name: "Vale Watcher", Layer: "world:questie", Build: "1.60.1.69893"}},
	}
	rec2 := runZoneDetail(q2, "1259")
	if rec2.Code != 200 {
		t.Fatalf("shape 2 status = %d, want 200", rec2.Code)
	}
	doc2 := assertW2SCleanZonesHTML(t, "zone-empty-location", rec2.Body.String())
	if got := strings.TrimSpace(doc2.Find("h1").First().Text()); got != "Unmapped Vale" {
		t.Errorf("shape 2 h1 = %q, want Unmapped Vale", got)
	}
	if doc2.Find(`ul.zn-roster a[href="/npcs/201"]`).Length() != 1 {
		t.Error("NPC roster link lost on empty-location zone")
	}
}
