package records

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"golang.org/x/net/html"
)

func w3RenderDetailDoc(t *testing.T, vm DetailViewModel) (string, *goquery.Document) {
	t.Helper()
	var buf bytes.Buffer
	if err := DetailPage(render.PageMeta{Title: vm.Name, Build: "1.60.1.71619"}, vm).Render(t.Context(), &buf); err != nil {
		t.Fatalf("render DetailPage(%s/%s): %v", vm.Meta.Kind, vm.ID, err)
	}
	raw := buf.String()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse DetailPage(%s/%s) HTML: %v", vm.Meta.Kind, vm.ID, err)
	}
	return raw, doc
}

func w3DocOrderIndexes(doc *goquery.Document) map[*html.Node]int {
	out := map[*html.Node]int{}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			out[n] = len(out)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	for _, root := range doc.Nodes {
		walk(root)
	}
	return out
}

func TestSpellbookNightW3DetailArchetypes(t *testing.T) {
	itemFields := []oracle2.FieldRow{
		{Kind: "item", Property: "name", ValueJSON: `"Thunderfury, Blessed Blade of the Windseeker"`},
		{Kind: "item", Property: "quality", ValueJSON: `5`},
		{Kind: "item", Property: "item_level", ValueJSON: `80`},
		{Kind: "item", Property: "required_level", ValueJSON: `60`},
		{Kind: "item", Property: "inventory_type", ValueJSON: `21`},
		{Kind: "item", Property: "description", ValueJSON: `"Blessed by the winds."`},
	}
	itemVM := buildDetailViewModel("item", "19019", itemFields, nil, nil)
	itemVM.TargetBuild = "1.60.1.71619"
	itemVM.SiteBuild = "1.60.1.71619"
	itemVM.TypeLine = "One-Hand Sword"
	itemVM.ItemSources = &ItemSourcesVM{
		Total:        1,
		Rows:         []ItemSourceRowVM{{SourceHref: "/npcs/14347", SourceName: "Highlord Demitrian", Basis: "dropped_by", ChanceText: "5%"}},
		QuestRewards: []LinkedEntity{{Href: "/quests/7787", Name: "Rise, Thunderfury!"}},
	}
	itemVM.ItemSources.GapNote = itemDataGapNote(itemVM)

	spellFields := []oracle2.FieldRow{
		{Kind: "spell", Property: "name", ValueJSON: `"Frostbolt"`},
		{Kind: "spell", Property: "description", ValueJSON: `"Launches a bolt of frost at the enemy."`},
		{Kind: "spell", Property: "power_cost", ValueJSON: `25`},
		{Kind: "spell", Property: "cast_time_ms", ValueJSON: `1500`},
	}
	spellVM := buildDetailViewModel("spell", "116", spellFields, nil, nil)
	spellVM.TargetBuild = "1.60.1.71619"
	spellVM.SiteBuild = "1.60.1.71619"
	spellVM.Trainers = &SpellTrainersVM{
		Total: 2,
		Rows: []SpellTrainerRowVM{
			{TrainerLink: LinkedEntity{Href: "/npcs/3047", Name: "Kael"}, LevelText: "4", CostText: "1s", ZoneName: "Elwynn Forest"},
			{TrainerLink: LinkedEntity{Href: "/npcs/3048", Name: "Lumak"}, LevelText: "4", CostText: "1s", ZoneName: "Orgrimmar"},
		},
	}

	questFields := []oracle2.FieldRow{
		{Kind: "quest", Property: "title", ValueJSON: `"Rise, Thunderfury!"`},
		{Kind: "quest", Property: "level", ValueJSON: `60`},
		{Kind: "quest", Property: "min_level", ValueJSON: `60`},
		{Kind: "quest", Property: "objective_text", ValueJSON: `"Present the blade to Highlord Demitrian."`},
	}
	questVM := buildDetailViewModel("quest", "7787", questFields, nil, nil)
	questVM.TargetBuild = "1.60.1.71619"
	questVM.SiteBuild = "1.60.1.71619"

	npcFields := []oracle2.FieldRow{
		{Kind: "npc", Property: "name", ValueJSON: `"Highlord Demitrian"`},
		{Kind: "npc", Property: "subname", ValueJSON: `"The Windseeker"`},
		{Kind: "npc", Property: "level", ValueJSON: `60`},
	}
	npcVM := buildDetailViewModel("npc", "14347", npcFields, nil, nil)
	npcVM.TargetBuild = "1.60.1.71619"
	npcVM.SiteBuild = "1.60.1.71619"
	npcVM.Locations = &LocationsSectionVM{
		Kind:        "npc",
		TotalPoints: 1,
		Rows:        []LocationRowVM{{ZoneHref: "/zones/1377", ZoneName: "Silithus", XPct: "21.71", YPct: "8.57"}},
	}

	objectFields := []oracle2.FieldRow{
		{Kind: "object", Property: "name", ValueJSON: `"Defias Strongbox"`},
		{Kind: "object", Property: "type", ValueJSON: `"Chest"`},
	}
	objectVM := buildDetailViewModel("object", "31", objectFields, nil, nil)
	objectVM.TargetBuild = "1.60.1.71619"
	objectVM.SiteBuild = "1.60.1.71619"

	cases := []struct {
		name     string
		vm       DetailViewModel
		wantH1   string
		wantAPI  string
		wantTbl  string
		wantData string
	}{
		{"item", itemVM, "Thunderfury, Blessed Blade of the Windseeker", "/api/v1/items/19019", "table.sources-table", "description"},
		{"spell", spellVM, "Frostbolt", "/api/v1/spells/116", "table.trainers-table", "power_cost"},
		{"quest", questVM, "Rise, Thunderfury!", "/api/v1/quests/7787", "", "level"},
		{"npc", npcVM, "Highlord Demitrian", "/api/v1/npcs/14347", "table.locations-table", "level"},
		{"object", objectVM, "Defias Strongbox", "/api/v1/objects/31", "", "type"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, doc := w3RenderDetailDoc(t, tc.vm)

			// Night override block appended AFTER legacy rules, scoped under .sp.
			styleText := ""
			doc.Find("style").EachWithBreak(func(_ int, s *goquery.Selection) bool {
				if strings.Contains(s.Text(), ".wrap-detail .rec-tooltip {") {
					styleText = s.Text()
					return false
				}
				return true
			})
			legacyIdx := strings.Index(styleText, ".wrap-detail .rec-tooltip {")
			nightIdx := strings.Index(styleText, "/* Spellbook Pages (Night) detail overrides")
			if legacyIdx < 0 || nightIdx < 0 || nightIdx < legacyIdx {
				t.Fatalf("Night override block missing or not appended after legacy rules (legacy=%d night=%d)", legacyIdx, nightIdx)
			}
			for _, needle := range []string{".sp .wrap-detail.sp-detail", "--ink #ead9b8", "--page #201a14", "--gold-2 #e3c794", "font-family: var(--serif)"} {
				if !strings.Contains(styleText[nightIdx:], needle) {
					t.Errorf("Night override block missing %q", needle)
				}
			}

			// Exactly one h1 with exact hero text, .krow dateline AFTER h1, no rec-npc-sub before h1.
			h1s := doc.Find("h1")
			if h1s.Length() != 1 {
				t.Fatalf("h1 count = %d, want 1", h1s.Length())
			}
			if got := strings.TrimSpace(h1s.First().Text()); got != tc.wantH1 {
				t.Errorf("h1 text = %q, want %q", got, tc.wantH1)
			}
			order := w3DocOrderIndexes(doc)
			h1Pos, ok := order[h1s.First().Nodes[0]]
			if !ok {
				t.Fatal("h1 node not found in document order map")
			}
			krows := doc.Find(".krow")
			if krows.Length() != 1 {
				t.Fatalf(".krow dateline count = %d, want 1", krows.Length())
			}
			krowSel := krows.First()
			if krowSel.ParentsFiltered("details").Length() != 0 {
				t.Error(".krow dateline rendered inside <details>")
			}
			if kpos, ok := order[krowSel.Nodes[0]]; !ok || kpos <= h1Pos {
				t.Errorf(".krow position %d not after h1 position %d", kpos, h1Pos)
			}
			doc.Find(".rec-npc-sub").Each(func(_ int, s *goquery.Selection) {
				if len(s.Nodes) == 0 {
					return
				}
				if pos, ok := order[s.Nodes[0]]; !ok || pos < h1Pos {
					t.Errorf(".rec-npc-sub rendered before <h1> (pos=%d h1=%d)", pos, h1Pos)
				}
			})
			if got := doc.Find("main .breadcrumbs").Length(); got != 0 {
				t.Errorf("main .breadcrumbs count = %d, want 0 (dateline replaces breadcrumb cocktail)", got)
			}

			// Unique ids across <body> and every fragment link resolves to that unique id.
			idCounts := map[string]int{}
			doc.Find("body [id]").Each(func(_ int, s *goquery.Selection) {
				if id, ok := s.Attr("id"); ok && id != "" {
					idCounts[id]++
				}
			})
			for id, n := range idCounts {
				if n != 1 {
					t.Errorf("duplicate id=%q count = %d, want 1", id, n)
				}
			}
			doc.Find("a[href^='#']").Each(func(_ int, a *goquery.Selection) {
				href := a.AttrOr("href", "")
				if len(href) <= 1 {
					t.Errorf("empty fragment href %q on detail page", href)
					return
				}
				id := strings.TrimPrefix(href, "#")
				if idCounts[id] != 1 {
					t.Errorf("fragment link %q resolves to %d DOM elements, want 1", href, idCounts[id])
				}
			})
			if doc.Find("a[href='#item-source-map']").Length() != 0 || doc.Find("section[data-section='item-source-map'], #item-source-map").Length() != 0 {
				t.Error("forbidden item-source-map section or anchor reintroduced")
			}

			// Each section[data-section] value at most once; single How to obtain and zero generic Sources h2.
			secCounts := map[string]int{}
			doc.Find("section[data-section]").Each(func(_ int, s *goquery.Selection) {
				secCounts[s.AttrOr("data-section", "")]++
			})
			for ds, n := range secCounts {
				if n != 1 {
					t.Errorf("section[data-section=%q] count = %d, want <= 1", ds, n)
				}
			}
			howH2, genericSourcesH2 := 0, 0
			doc.Find("h2").Each(func(_ int, h *goquery.Selection) {
				switch strings.TrimSpace(h.Text()) {
				case "How to obtain":
					howH2++
				case "Sources":
					genericSourcesH2++
				}
			})
			if howH2 > 1 || genericSourcesH2 != 0 {
				t.Errorf("How to obtain h2=%d (>1) or Sources h2=%d (!=0)", howH2, genericSourcesH2)
			}

			// Zero provenance drawers / footer chrome.
			if n := doc.Find("details.prov-drawer, footer details.prov-drawer, [data-page-prov-footer]").Length(); n != 0 {
				t.Errorf("provenance drawer/footer chrome count = %d, want 0", n)
			}

			// tr[data-field] rows inside <tbody>, all visible+hidden VM fields preserved once.
			fieldRows := doc.Find("tr[data-field]")
			if fieldRows.Length() == 0 {
				t.Fatal("no tr[data-field] rows rendered")
			}
			fieldRows.Each(func(_ int, tr *goquery.Selection) {
				if tr.ParentsFiltered("tbody").Length() == 0 {
					t.Errorf("tr[data-field=%q] not inside <tbody>", tr.AttrOr("data-field", ""))
				}
			})
			wantFieldRows := len(visibleDetailFields(tc.vm.Meta.Kind, tc.vm.Fields)) + len(hiddenDetailFields(tc.vm.Meta.Kind, tc.vm.Fields))
			if fieldRows.Length() != wantFieldRows {
				t.Errorf("tr[data-field] count = %d, want %d (all visible + hidden fields rendered once)", fieldRows.Length(), wantFieldRows)
			}
			if tc.wantTbl != "" && doc.Find(tc.wantTbl).Length() == 0 {
				t.Errorf("expected %s table missing", tc.wantTbl)
			}
			if n := doc.Find(`tr[data-field="` + tc.wantData + `"]`).Length(); n != 1 {
				t.Errorf("tr[data-field=%q] count = %d, want 1", tc.wantData, n)
			}

			// Raw data JSON link, tooltips script once, no visible build version outside <details>.
			if doc.Find(`a[href="`+tc.wantAPI+`"]`).FilterFunction(func(_ int, a *goquery.Selection) bool {
				return strings.TrimSpace(a.Text()) == "Raw data (JSON)"
			}).Length() != 1 {
				t.Errorf("missing Raw data (JSON) link to %s", tc.wantAPI)
			}
			scripts := doc.Find(`script[src="/embed/tooltips.js"]`)
			if scripts.Length() != 1 || !scripts.First().Is(`[defer]`) {
				t.Errorf("tooltips.js defer scripts = %d, want 1", scripts.Length())
			}
			mainClone := doc.Find("main").First().Clone()
			mainClone.Find("details, script, style").Remove()
			visMain := mainClone.Text()
			if strings.Contains(visMain, "1.60") {
				t.Errorf("visible <main> outside <details> contains build version 1.60: %q", visMain)
			}
			if strings.Contains(raw, "https://fonts.googleapis.com") || strings.Contains(raw, "fonts.googleapis.com") {
				t.Error("Google Fonts URL present on detail page")
			}
		})
	}
}
