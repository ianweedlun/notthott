package zones

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestZoneNotthottAttrsHelper(t *testing.T) {
	cases := []struct {
		href string
		want string
	}{
		{"/npcs/201", "npc:201"},
		{"/quests/101", "quest:101"},
		{"/objects/301", "object:301"},
		{"/spells/55", "spell:55"},
		{"/items/77", "item:77"},
		{"/dungeons/36", ""},
		{"/vendors/1213", ""},
		{"/zones/12", ""},
		{"/factions/47", ""},
		{"/npcs/", ""},
		{"/npcs/abc", ""},
		{"/npcs/201?foo=1", ""},
		{"", ""},
	}
	for _, tc := range cases {
		attrs := zoneNotthottAttrs(tc.href)
		if tc.want == "" {
			if attrs != nil {
				t.Errorf("zoneNotthottAttrs(%q) = %#v, want nil", tc.href, attrs)
			}
			continue
		}
		got, ok := attrs["data-notthott"].(string)
		if !ok || got != tc.want {
			t.Errorf("zoneNotthottAttrs(%q) = %#v, want data-notthott=%q", tc.href, attrs, tc.want)
		}
	}
}

func TestZoneDetailRecordLinksHouseTooltips(t *testing.T) {
	q := &detailStubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		det: &oracle2.ZoneDetail{
			ID:   "12",
			Name: "Elwynn Forest",
			Dungeons: []oracle2.ZoneDungeonRef{
				{ID: 36, Name: "The Deadmines", InstanceType: "Dungeon"},
			},
			Pins: []oracle2.ZonePin{
				{Kind: "dungeon", ID: "36", Name: "The Deadmines", XPct: 38.2, YPct: 77.5},
				{Kind: "vendor", ID: "1213", Name: "Searchlight Vendor", XPct: 42.1, YPct: 65.4},
			},
			Quests: []oracle2.ZoneQuestRow{
				{ID: "101", Title: "Kobold Camp Cleanup"},
				{ID: "102", Title: "Wolves Across the Border"},
			},
		},
		npcs: []oracle2.ZoneRosterRef{
			{ID: "201", Name: "Marshal McBride"},
		},
		objects: []oracle2.ZoneRosterRef{
			{ID: "301", Name: "Wanted Poster"},
		},
	}

	rec := runZoneDetail(q, "12")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /zones/12 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	if got := doc.Find(`script[src="/embed/tooltips.js"][defer]`).Length(); got != 1 {
		t.Fatalf(`script[src="/embed/tooltips.js"][defer] count = %d, want 1`, got)
	}
	if got := doc.Find(`script[src="/static/zonemap.js"][defer]`).Length(); got != 1 {
		t.Fatalf(`script[src="/static/zonemap.js"][defer] count = %d, want 1`, got)
	}

	supportedRe := regexp.MustCompile(`^/(npcs|quests|objects|spells|items)/(\d+)$`)
	kindMap := map[string]string{
		"npcs":    "npc",
		"quests":  "quest",
		"objects": "object",
		"spells":  "spell",
		"items":   "item",
	}

	supportedCount := 0
	unsupportedCount := 0
	doc.Find("main a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		dn, hasDN := s.Attr("data-notthott")
		if m := supportedRe.FindStringSubmatch(href); m != nil {
			supportedCount++
			want := kindMap[m[1]] + ":" + m[2]
			if !hasDN || dn != want {
				t.Errorf("supported link %q has data-notthott=%q (present=%v), want %q", href, dn, hasDN, want)
			}
		} else {
			unsupportedCount++
			if hasDN {
				t.Errorf("unsupported link %q unexpectedly has data-notthott=%q", href, dn)
			}
		}
	})

	if supportedCount == 0 {
		t.Fatal("expected >0 supported record links in <main>")
	}
	if unsupportedCount == 0 {
		t.Fatal("expected >0 unsupported links (zone/dungeon/vendor) in <main>")
	}
}

func TestZoneBrowseHTMXPartialsHaveNoTooltipScript(t *testing.T) {
	q := &stubZonesQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows: []oracle2.ZoneBrowseRow{
			{ID: "12", Name: "Elwynn Forest", State: "normal"},
		},
		total: 1,
	}

	for _, target := range []string{"/zones", "/zones?page=99"} {
		rec := zoneRun(q, target, true)
		body := rec.Body.String()
		if strings.Contains(body, "/embed/tooltips.js") || strings.Contains(body, "<script") {
			t.Errorf("HTMX partial %s unexpectedly contains <script> or /embed/tooltips.js", target)
		}
	}
}
