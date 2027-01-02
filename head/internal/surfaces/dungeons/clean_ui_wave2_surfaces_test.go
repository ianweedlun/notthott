package dungeons

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func assertW2SCleanDungeonsHTML(t *testing.T, label, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("%s: parse HTML: %v", label, err)
	}
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		cls, _ := s.Attr("class")
		for _, tok := range strings.Fields(cls) {
			if tok == "prov-drawer" {
				t.Errorf("%s: details has prov-drawer class token (%q)", label, cls)
			}
		}
	})
	doc.Find("summary").Each(func(_ int, s *goquery.Selection) {
		sum := strings.TrimSpace(s.Text())
		low := strings.ToLower(sum)
		if strings.Contains(low, "provenance") || strings.Contains(low, "map source") ||
			strings.Contains(low, "entrance source") || strings.Contains(low, "pin source") ||
			sum == "Data & provenance" || sum == "Loot source layers & provenance" {
			t.Errorf("%s: provenance/source summary rendered: %q", label, sum)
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

func TestCleanUIWave2DungeonsDetailShapes(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())

	// Shape 1: derived entrance + matched boss + loot rows + multi-statement provenance rows.
	rec := deadminesStubRec()
	rec.Fields = append(rec.Fields, oracle2.FieldRow{
		Kind: "dungeon", EntityID: "36", Property: "max_level_suggestion", ValueJSON: "26",
		Rank: "normal", Layer: "annot:cjber", Source: "annot:cjber", TargetBuild: "1.60.1.71542", StatementCount: 2,
	})
	q := &lootStubQuerier{
		stubQuerier: &stubQuerier{
			meta:       oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 713466},
			rec:        rec,
			uimapZones: map[int64]uimapZoneStub{1436: {id: 40, name: "Westfall"}},
		},
		sourceRows: []oracle2.StatementRow{
			{Kind: "item_source", EntityID: "2589", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance": 13, "source_id": 639, "source_kind": "npc"}]`},
		},
		metaRows: []oracle2.StatementRow{
			{Kind: "item", EntityID: "2589", Property: "name", ValueJSON: `"Defias Rapier"`},
		},
	}
	r1 := newDetailReq(t, "/dungeons/36", q)
	if r1.Code != 200 {
		t.Fatalf("shape 1 status = %d", r1.Code)
	}
	doc1 := assertW2SCleanDungeonsHTML(t, "dungeon-derived-loot", r1.Body.String())
	if got := strings.TrimSpace(doc1.Find("h1").First().Text()); got != "Deadmines" {
		t.Errorf("dungeon h1 = %q, want Deadmines", got)
	}
	if doc1.Find(`section[aria-labelledby="encounters-heading"] a[href="/npcs/639"]`).Length() == 0 {
		t.Error("boss NPC link missing from encounters")
	}
	if doc1.Find(`section[aria-labelledby="loot-sources-heading"] a[href="/items/2589"]`).Length() != 1 {
		t.Error("loot item link missing from main loot table")
	}
	if doc1.Find(`section[aria-labelledby="entrance-map-heading"] svg circle`).Length() == 0 {
		t.Error("entrance map pin circle missing after removing Map source drawer")
	}
	if doc1.Find(`tr[data-field="max_level_suggestion"]`).Length() != 1 {
		t.Error("clean dungeon field row missing")
	}

	// Shape 2: no entrance and no zone recorded (empty location case).
	rEmpty := newTestRec()
	rEmpty.ID = 999
	rEmpty.Name = "Trackless Depths"
	rEmpty.Entrance = nil
	rEmpty.ZoneID = nil
	rEmpty.ZoneName = ""
	r2 := newDetailReq(t, "/dungeons/999", &stubQuerier{meta: testMetaForW2S(), rec: rEmpty})
	if r2.Code != 200 {
		t.Fatalf("shape 2 status = %d", r2.Code)
	}
	doc2 := assertW2SCleanDungeonsHTML(t, "dungeon-no-location", r2.Body.String())
	if got := strings.TrimSpace(doc2.Find("h1").First().Text()); got != "Trackless Depths" {
		t.Errorf("shape 2 h1 = %q, want Trackless Depths", got)
	}
	if !strings.Contains(doc2.Find(`section[aria-labelledby="getting-there-heading"]`).Text(), "No entrance or zone recorded in this build.") {
		t.Error("clean missing-entrance line missing")
	}
}

func testMetaForW2S() oracle2.BuildMeta {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}
}
