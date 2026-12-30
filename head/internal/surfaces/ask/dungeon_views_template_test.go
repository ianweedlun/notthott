package ask

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/askengine"
)

func dungeonViewRowHrefs(doc *goquery.Document, kind string) []string {
	var out []string
	doc.Find(`[data-dung-view="` + kind + `"] [data-dung-view-row="1"]`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Find("a").First().Attr("href")
		out = append(out, href)
	})
	return out
}

func TestDungeonBossesViewTemplateConvertedAndParity(t *testing.T) {
	total := 2
	view := &askengine.ViewPayload{
		Kind:       "dungeon_bosses",
		Alt:        "Deadmines bosses",
		TotalMatch: &total,
		Provenance: []string{"client (1.60.1.71619)"},
		Rows: []map[string]any{
			{"encounter_id": int64(2741), "name": "Rhahk'Zor", "derived": false, "npc_href": "", "note": "client DungeonEncounter name; no NPC match recorded"},
			{"encounter_id": int64(2742), "name": "Sneed", "derived": true, "npc_href": "/npcs/643", "boss_npc_id": int64(643), "note": "derived name match"},
		},
	}
	vm := AskViewModel{
		HasResult: true,
		Query:     "bosses in Deadmines",
		Main:      "Deadmines: 8 encounters (7 derived name matches, 1 with no NPC match)",
		Resp: askengine.Response{
			Status:     "answered",
			Intent:     "dungeon.bosses",
			Build:      "1.60.1.71619",
			Provenance: []string{"client (1.60.1.71619)"},
			View:       view,
		},
		ViewHTML: "<script>raw-dung-bosses-sentinel-xyz</script>",
	}
	if !convertedPresentation(vm) {
		t.Fatalf("expected convertedPresentation(vm) == true for dungeon_bosses")
	}
	if rawViewAllowed(vm) {
		t.Fatalf("expected rawViewAllowed(vm) == false for dungeon_bosses")
	}

	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	if strings.Contains(raw, "raw-dung-bosses-sentinel-xyz") {
		t.Fatalf("ViewHTML sentinel leaked into converted dungeon_bosses AskResult")
	}
	if fullDoc.Find(`[data-dung-view="dungeon_bosses"]`).Length() != 1 {
		t.Fatalf("expected exactly 1 [data-dung-view='dungeon_bosses'] root, got %d", fullDoc.Find(`[data-dung-view="dungeon_bosses"]`).Length())
	}
	rows := visDoc.Find(`[data-dung-view="dungeon_bosses"] [data-dung-view-row="1"]`)
	if rows.Length() != len(view.Rows) {
		t.Fatalf("expected %d [data-dung-view-row='1'], got %d", len(view.Rows), rows.Length())
	}
	gotHrefs := dungeonViewRowHrefs(fullDoc, "dungeon_bosses")
	wantHrefs := []string{"", "/npcs/643"}
	for i := range wantHrefs {
		if i >= len(gotHrefs) || gotHrefs[i] != wantHrefs[i] {
			t.Errorf("row %d first <a> href = %q, want %q", i, gotHrefs[i], wantHrefs[i])
		}
	}
	if fullDoc.Find(`a[href="/npcs/643"]`).Text() != "[Sneed]" {
		t.Errorf("expected plain bracket link [Sneed], got %q", fullDoc.Find(`a[href="/npcs/643"]`).Text())
	}
	if strings.Contains(fullDoc.Find(`a[href="/npcs/643"]`).First().Text(), "Sneed.Sneed") {
		t.Errorf("linked name must never render twice")
	}
	text := visDoc.Text()
	for _, want := range []string{
		"Client DungeonEncounter names in client order.",
		"no NPC match recorded (client DungeonEncounter name)",
		"derived name match (derived_name_match)",
		"Rhahk'Zor",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("bosses view text missing %q: %s", want, text)
		}
	}
	if strings.Contains(text, "Encounter source:") {
		t.Errorf("bosses view still renders Encounter source line: %s", text)
	}
	visDoc.Find("th").Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(s.Text(), "_") {
			t.Errorf("snake_case <th> outside <details>: %q", s.Text())
		}
	})
	if fullDoc.Find(`h3`).Length() < 1 {
		t.Errorf("expected an h3 section label in bosses view")
	}
	assertRowsViewHeadingHierarchy(t, fullDoc)
}

func TestDungeonEntranceViewTemplateConvertedAndParity(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("NOTTHOTT_MAP_ART_DIR", dir)
	writeSidecarPNG(t, dir, "1436.png", 200, 100)

	total := 1
	view := &askengine.ViewPayload{
		Kind:       "dungeon_entrance",
		Alt:        "Deadmines entrance",
		TotalMatch: &total,
		Provenance: []string{"annot:cjber (1.60.1.71542)", "client (1.60.1.71619)"},
		Gaps:       []askengine.GapEntry{{Code: "zone_not_recorded"}},
		Rows: []map[string]any{
			{"ui_map": int64(1436), "x": 0.382, "y": 0.775, "x_percent": 38.2, "y_percent": 77.5, "zone_name": nil, "zone_status": "zone_not_recorded"},
		},
	}
	vm := AskViewModel{
		HasResult: true,
		Query:     "Where is the entrance to Deadmines?",
		Main:      "Deadmines entrance: 38.2, 77.5",
		Resp: askengine.Response{
			Status:     "answered",
			Intent:     "dungeon.entrance",
			Build:      "1.60.1.71619",
			Provenance: view.Provenance,
			View:       view,
		},
		ViewHTML: "<script>raw-dung-entrance-sentinel-xyz</script>",
	}
	if !convertedPresentation(vm) {
		t.Fatalf("expected convertedPresentation(vm) == true for dungeon_entrance")
	}
	if rawViewAllowed(vm) {
		t.Fatalf("expected rawViewAllowed(vm) == false for dungeon_entrance")
	}

	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	if strings.Contains(raw, "raw-dung-entrance-sentinel-xyz") {
		t.Fatalf("ViewHTML sentinel leaked into converted dungeon_entrance AskResult")
	}
	if fullDoc.Find(`[data-dung-view="dungeon_entrance"]`).Length() != 1 {
		t.Fatalf("expected exactly 1 [data-dung-view='dungeon_entrance'] root, got %d", fullDoc.Find(`[data-dung-view="dungeon_entrance"]`).Length())
	}
	rows := fullDoc.Find(`[data-dung-view="dungeon_entrance"] [data-dung-view-row="1"]`)
	if rows.Length() != len(view.Rows) {
		t.Fatalf("expected %d [data-dung-view-row='1'], got %d", len(view.Rows), rows.Length())
	}
	if got := dungeonViewRowHrefs(fullDoc, "dungeon_entrance"); len(got) != 1 || got[0] != "" {
		t.Errorf("entrance row hrefs = %v, want one unlinked row", got)
	}
	if fullDoc.Find(`img[src="/map-art/1436.png"]`).Length() != 1 {
		t.Errorf("expected /map-art/1436.png map image in art branch")
	}
	if fullDoc.Find(`img[src="/map-art/1436.png"]`).AttrOr("alt", "") != "Dungeon entrance map" {
		t.Errorf("expected alt 'Dungeon entrance map', got %q", fullDoc.Find(`img[src="/map-art/1436.png"]`).AttrOr("alt", ""))
	}
	if got := fullDoc.Find(`svg`).AttrOr("viewBox", ""); got != "0 0 200 100" {
		t.Errorf("expected overlay svg viewBox 0 0 200 100 from decoded art, got %q", got)
	}
	if fullDoc.Find(`svg[aria-label="Deadmines entrance"]`).Length() != 1 {
		t.Errorf("expected svg aria-label from view alt")
	}
	text := visDoc.Text()
	for _, want := range []string{"38.2", "77.5", "Coordinates:", "Zone not recorded in our data.", "Gaps: zone not recorded."} {
		if !strings.Contains(text, want) {
			t.Errorf("entrance view text missing %q: %s", want, text)
		}
	}
	for _, bad := range []string{"UiMap", "ui_map", "1.60.", "percent", "1436"} {
		if strings.Contains(text, bad) {
			t.Errorf("entrance visible text leaked technical token %q: %s", bad, text)
		}
	}
	detailsText := fullDoc.Find("details").Text()
	for _, want := range []string{"UiMap 1436", "Client sidecar map art", "1.60.1.71619"} {
		if !strings.Contains(detailsText, want) {
			t.Errorf("entrance map-data drawer missing %q: %s", want, detailsText)
		}
	}
	if strings.Contains(text, "Entrance source:") || strings.Contains(text, "tweaks-forever") {
		t.Errorf("entrance view still renders source line: %s", text)
	}
	if fullDoc.Find(`table`).Length() != 1 {
		t.Errorf("expected entrance table, got %d", fullDoc.Find(`table`).Length())
	}
	fullDoc.Find("details th").Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(s.Text(), "_") {
			t.Errorf("snake_case <th> in details: %q", s.Text())
		}
	})
	assertRowsViewHeadingHierarchy(t, fullDoc)

	// Schematic branch (no sidecar art on disk): grid lines + honest caption in drawer.
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	vmNoArt := vm
	sView := &askengine.ViewPayload{
		Kind: "dungeon_entrance",
		Alt:  "Deadmines entrance",
		Rows: []map[string]any{
			{"ui_map": int64(1436), "x": 0.382, "y": 0.775, "x_percent": 38.2, "y_percent": 77.5, "zone_name": nil},
		},
	}
	vmNoArt.Resp.View = sView
	raw2, full2, vis2 := renderAskResultForTemplateTest(t, vmNoArt)
	if strings.Contains(raw2, "/map-art/") {
		t.Errorf("schematic branch must not link map art: %s", raw2)
	}
	if !strings.Contains(raw2, "Map art unavailable for UiMap 1436 — schematic grid, not client art.") {
		t.Errorf("missing schematic caption: %s", raw2)
	}
	if strings.Contains(vis2.Text(), "UiMap") || strings.Contains(vis2.Text(), "schematic") {
		t.Errorf("schematic caption leaked outside details: %s", vis2.Text())
	}
	if full2.Find(`svg line`).Length() != 10 {
		t.Errorf("expected 10 schematic grid lines, got %d", full2.Find(`svg line`).Length())
	}
	if got := full2.Find(`svg`).AttrOr("viewBox", ""); got != "0 0 100 100" {
		t.Errorf("expected schematic svg viewBox 0 0 100 100, got %q", got)
	}
}

func TestDungeonOverviewViewTemplateConvertedAndParity(t *testing.T) {
	total := 1
	view := &askengine.ViewPayload{
		Kind:       "dungeon_overview",
		Alt:        "Deadmines overview",
		TotalMatch: &total,
		Provenance: []string{"annot:cjber (1.60.1.71542)", "client (1.60.1.71619)"},
		Gaps:       []askengine.GapEntry{{Code: "zone_not_recorded"}},
		Rows: []map[string]any{
			{
				"name": "Deadmines", "instance_type": "dungeon", "encounter_count": int64(8),
				"derived_match_count": int64(7), "no_npc_match_count": int64(1),
				"min_level": int64(17), "max_level_suggestion": int64(26), "max_players": int64(5),
				"zone_name": nil, "zone_status": "zone_not_recorded",
				"entrance_ui_map": int64(1436), "entrance_x": 0.382, "entrance_y": 0.775,
			},
		},
	}
	vm := AskViewModel{
		HasResult: true,
		Query:     "dungeon Deadmines",
		Main:      "Deadmines (dungeon): level 17–26, 8 encounters",
		Resp: askengine.Response{
			Status:     "answered",
			Intent:     "dungeon.overview",
			Build:      "1.60.1.71619",
			Provenance: view.Provenance,
			View:       view,
		},
		ViewHTML: "<script>raw-dung-overview-sentinel-xyz</script>",
	}
	if !convertedPresentation(vm) {
		t.Fatalf("expected convertedPresentation(vm) == true for dungeon_overview")
	}
	if rawViewAllowed(vm) {
		t.Fatalf("expected rawViewAllowed(vm) == false for dungeon_overview")
	}

	raw, fullDoc, visDoc := renderAskResultForTemplateTest(t, vm)
	if strings.Contains(raw, "raw-dung-overview-sentinel-xyz") {
		t.Fatalf("ViewHTML sentinel leaked into converted dungeon_overview AskResult")
	}
	if fullDoc.Find(`[data-dung-view="dungeon_overview"]`).Length() != 1 {
		t.Fatalf("expected exactly 1 [data-dung-view='dungeon_overview'] root, got %d", fullDoc.Find(`[data-dung-view="dungeon_overview"]`).Length())
	}
	rows := visDoc.Find(`[data-dung-view="dungeon_overview"] [data-dung-view-row="1"]`)
	if rows.Length() != len(view.Rows) {
		t.Fatalf("expected %d [data-dung-view-row='1'], got %d", len(view.Rows), rows.Length())
	}
	text := visDoc.Text()
	for _, want := range []string{
		"Deadmines", "dungeon", "Levels 17–26", "8 encounters",
		"7 derived boss matches, 1 without NPC match", "5 players",
		"Zone: not recorded (zone_not_recorded)", "Entrance: 38.2, 77.5",
		"Gaps: zone not recorded.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("overview view text missing %q: %s", want, text)
		}
	}
	for _, bad := range []string{"UiMap", "ui_map", "entrance_ui_map", "1.60."} {
		if strings.Contains(text, bad) {
			t.Errorf("overview visible text leaked technical token %q: %s", bad, text)
		}
	}
	if strings.Contains(text, "Provenance pins:") || strings.Contains(text, "tweaks-forever") {
		t.Errorf("overview view still renders provenance pins line: %s", text)
	}
	assertRowsViewHeadingHierarchy(t, fullDoc)
}

func TestDungeonViewsXSSEscapingAndNoTemplRaw(t *testing.T) {
	src, err := os.ReadFile("dungeon_views.templ")
	if err != nil {
		t.Fatalf("read dungeon_views.templ: %v", err)
	}
	if strings.Contains(string(src), "templ.Raw") {
		t.Fatalf("dungeon_views.templ must not contain templ.Raw")
	}

	bossView := &askengine.ViewPayload{
		Kind: "dungeon_bosses",
		Rows: []map[string]any{
			{"name": "<script>alert(1)</script>", "derived": true, "npc_href": "/npcs/1"},
		},
	}
	var bbuf strings.Builder
	if err := DungeonBossesView(bossView).Render(context.Background(), &bbuf); err != nil {
		t.Fatalf("render DungeonBossesView: %v", err)
	}
	bout := bbuf.String()
	if strings.Contains(bout, "<script>alert(1)</script>") {
		t.Fatalf("raw <script> tag leaked into rendered bosses HTML: %s", bout)
	}
	if !strings.Contains(bout, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Fatalf("expected escaped boss name: %s", bout)
	}
	if !strings.Contains(bout, `href="/npcs/1"`) {
		t.Fatalf("expected /npcs/1 link: %s", bout)
	}

	entranceView := &askengine.ViewPayload{
		Kind: "dungeon_entrance",
		Alt:  `"><script>alert(2)</script>`,
		Rows: []map[string]any{
			{"ui_map": int64(1436), "x": 0.5, "y": 0.5, "x_percent": 50.0, "y_percent": 50.0, "zone_name": "<script>alert(2)</script>"},
		},
	}
	var ebuf strings.Builder
	if err := DungeonEntranceView(entranceView).Render(context.Background(), &ebuf); err != nil {
		t.Fatalf("render DungeonEntranceView: %v", err)
	}
	eout := ebuf.String()
	if strings.Contains(eout, "<script>alert(2)</script>") {
		t.Fatalf("raw <script> tag leaked into rendered entrance HTML: %s", eout)
	}
	if !strings.Contains(eout, "&lt;script&gt;alert(2)&lt;/script&gt;") {
		t.Fatalf("expected escaped zone name: %s", eout)
	}

	overviewView := &askengine.ViewPayload{
		Kind: "dungeon_overview",
		Rows: []map[string]any{
			{"name": "<script>alert(3)</script>", "zone_name": "<script>alert(4)</script>"},
		},
	}
	var obuf strings.Builder
	if err := DungeonOverviewView(overviewView).Render(context.Background(), &obuf); err != nil {
		t.Fatalf("render DungeonOverviewView: %v", err)
	}
	oout := obuf.String()
	for _, rawTag := range []string{"<script>alert(3)</script>", "<script>alert(4)</script>"} {
		if strings.Contains(oout, rawTag) {
			t.Fatalf("raw <script> tag leaked into rendered overview HTML: %s", oout)
		}
	}
	if !strings.Contains(oout, "&lt;script&gt;alert(3)&lt;/script&gt;") {
		t.Fatalf("expected escaped overview name: %s", oout)
	}
	// Malformed npc_href must never become a link.
	evilView := &askengine.ViewPayload{
		Kind: "dungeon_bosses",
		Rows: []map[string]any{
			{"name": "BadHref", "derived": true, "npc_href": "javascript:alert(1)"},
		},
	}
	var vbuf strings.Builder
	if err := DungeonBossesView(evilView).Render(context.Background(), &vbuf); err != nil {
		t.Fatalf("render DungeonBossesView: %v", err)
	}
	if strings.Contains(vbuf.String(), "javascript:") {
		t.Fatalf("malformed href must never be rendered: %s", vbuf.String())
	}
}

func TestDungeonViewsIntentConversionAndExistingFallbacks(t *testing.T) {
	for _, intent := range []string{"dungeon.bosses", "dungeon.entrance", "dungeon.overview"} {
		vm := AskViewModel{
			HasResult: true,
			Resp:      askengine.Response{Status: "answered", Intent: intent},
			ViewHTML:  "<div>legacy</div>",
		}
		if !convertedPresentation(vm) {
			t.Errorf("expected convertedPresentation == true for intent %s even without view", intent)
		}
		if rawViewAllowed(vm) {
			t.Errorf("expected rawViewAllowed == false for intent %s", intent)
		}
	}

	// dungeon_level with Mode "" keeps its EXISTING converted rule (unchanged)
	// and renders no dungeon view root.
	levelVM := AskViewModel{
		HasResult: true,
		Main:      "Uldaman level range",
		Resp: askengine.Response{
			Status: "answered",
			Intent: "dungeon.level",
			View:   &askengine.ViewPayload{Kind: "dungeon_level", Mode: ""},
		},
		ViewHTML: "<div>legacy-dungeon-level</div>",
	}
	if !convertedPresentation(levelVM) {
		t.Errorf("expected existing dungeon_level Mode \"\" converted rule to remain true")
	}
	if rawViewAllowed(levelVM) {
		t.Errorf("expected rawViewAllowed == false for dungeon_level Mode \"\"")
	}
	raw, fullDoc, _ := renderAskResultForTemplateTest(t, levelVM)
	if strings.Contains(raw, `data-dung-view=`) {
		t.Errorf("dungeon_level Mode \"\" must not render a dungeon view component: %s", raw)
	}
	if fullDoc.Find(`[data-dung-view]`).Length() != 0 {
		t.Errorf("expected 0 data-dung-view roots for dungeon_level Mode \"\"")
	}

	// Non-converted kind (route) still falls back to rawViewAllowed.
	routeVM := AskViewModel{
		HasResult: true,
		Resp: askengine.Response{
			Status: "answered",
			Intent: "route",
			View:   &askengine.ViewPayload{Kind: "route"},
		},
		ViewHTML: "<div>legacy-route</div>",
	}
	if convertedPresentation(routeVM) {
		t.Fatalf("expected convertedPresentation == false for unconverted route view")
	}
	if !rawViewAllowed(routeVM) {
		t.Fatalf("expected rawViewAllowed == true for unconverted route view")
	}
}
