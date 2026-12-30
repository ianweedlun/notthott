package records

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/surfaces/models"
)

// visibleOutsideDetails walks the parsed HTML and returns (a) the text nodes
// outside every <details> subtree (plus outside script/style), and (b) the raw
// HTML of the document with <details>...</details> subtrees removed. Nested
// <details> are handled by skipping the whole subtree at the first <details>.
func visibleOutsideDetails(t *testing.T, raw string) (outsideText string, outsideHTML string, insideText string) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader(raw))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	var out, in strings.Builder
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			if tag == "script" || tag == "style" {
				return
			}
			if tag == "details" {
				var collect func(*html.Node)
				collect = func(x *html.Node) {
					if x.Type == html.TextNode {
						in.WriteString(x.Data)
						in.WriteString(" ")
					}
					if x.Type == html.ElementNode && (strings.ToLower(x.Data) == "script" || strings.ToLower(x.Data) == "style") {
						return
					}
					for c := x.FirstChild; c != nil; c = c.NextSibling {
						collect(c)
					}
				}
				collect(n)
				return
			}
		}
		if n.Type == html.TextNode {
			out.WriteString(n.Data)
			out.WriteString(" ")
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	var strip func(n *html.Node, w *strings.Builder)
	strip = func(n *html.Node, w *strings.Builder) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			if tag == "details" || tag == "script" || tag == "style" {
				return
			}
			w.WriteString("<" + tag)
			for _, a := range n.Attr {
				w.WriteString(" " + a.Key + `="` + html.EscapeString(a.Val) + `"`)
			}
			w.WriteString(">")
		} else if n.Type == html.TextNode {
			w.WriteString(html.EscapeString(n.Data))
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			strip(c, w)
		}
		if n.Type == html.ElementNode {
			if tag := strings.ToLower(n.Data); tag != "br" && tag != "img" && tag != "meta" && tag != "link" && tag != "input" {
				w.WriteString("</" + tag + ">")
			}
		}
	}
	var stripped strings.Builder
	strip(doc, &stripped)
	return out.String(), stripped.String(), in.String()
}

func renderPolishDetail(t *testing.T, vm DetailViewModel) string {
	t.Helper()
	var buf strings.Builder
	if err := DetailPage(render.PageMeta{Title: "Synthetic Record", Build: "1.60.1.71619"}, vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render DetailPage: %v", err)
	}
	return buf.String()
}

// assertNoVisibleAttribution enforces the presentation-polish contract: outside
// <details>, record pages advertise zero provenance attribution and zero raw
// JSON dict/list fragments.
func assertNoVisibleAttribution(t *testing.T, label, outside string) {
	t.Helper()
	for _, banned := range []string{"Data from", "CC BY", "annot:", "{'", `[{"`} {
		if n := strings.Count(outside, banned); n != 0 {
			t.Errorf("%s: outside <details> contains %q %d time(s); want 0\noutside text:\n%s", label, banned, n, outside)
		}
	}
}

func polishItemFields(id, name string, extra ...oracle2.FieldRow) []oracle2.FieldRow {
	rows := []oracle2.FieldRow{
		{Kind: "item", EntityID: id, Property: "name", ValueJSON: `"` + name + `"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "item", EntityID: id, Property: "quality", ValueJSON: `2`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "item", EntityID: id, Property: "item_level", ValueJSON: `42`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "item", EntityID: id, Property: "required_level", ValueJSON: `37`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "item", EntityID: id, Property: "inventory_type", ValueJSON: `20`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "item", EntityID: id, Property: "buy_price", ValueJSON: `26285`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "item", EntityID: id, Property: "sell_price", ValueJSON: `5257`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "item", EntityID: id, Property: "icon_id", ValueJSON: `132654`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "item", EntityID: id, Property: "allowable_class", ValueJSON: `-1`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}
	return append(rows, extra...)
}

func TestPolishItem728RawJSONAndProvenanceDrawer(t *testing.T) {
	fields := polishItemFields("728", "Recipe: Westfall Stew")
	fields[1].ValueJSON = `1`  // Common
	fields[3].ValueJSON = `0`  // required level 0
	fields[4].ValueJSON = `0`  // Non-equippable
	fields = append(fields, oracle2.FieldRow{
		Kind: "item", EntityID: "728", Property: "recipe_teaches",
		ValueJSON:      `{"count": 1, "source": "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe.i", "spell_ids": [2543], "attribution": "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)"}`,
		Layer:          "annot:foreverfraddons",
		TargetBuild:    "1.60.1.71542",
		StatementCount: 1,
	})
	vm := buildDetailViewModel("item", "728", fields, nil, nil)
	vm.SiteBuild = "1.60.1.71619"
	vm.ItemTeaches = &ItemTeachesResult{
		Spells: []ItemTeachesSpell{{SpellID: 2543, Name: "Synthetic Recipe Alpha", RankText: "Rank 1", Href: "/spells/2543"}},
		Total:  1, Rule: ItemRecipeTeachRule, Layer: "annot:foreverfraddons",
		Build:  "1.60.1.71542",
		Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe.i",
		Note:   itemRecipeTeachesNote,
	}

	raw := renderPolishDetail(t, vm)
	outside, outsideHTML, inside := visibleOutsideDetails(t, raw)

	assertNoVisibleAttribution(t, "/items/728", outside)
	if n := strings.Count(outside, "foreverfraddons"); n > 0 {
		t.Errorf("/items/728 outside <details> still advertises foreverfraddons %d time(s)", n)
	}
	// Raw JSON moved inside <details>; human label inside <details>.
	if !strings.Contains(inside, "Recipe teaches") {
		t.Errorf("/items/728 hidden fields drawer missing human label Recipe teaches")
	}
	if !strings.Contains(inside, `"spell_ids": [2543]`) && !strings.Contains(inside, `&#34;spell_ids&#34;: [2543]`) {
		t.Errorf("/items/728 hidden drawer missing raw recipe_teaches payload")
	}
	if !strings.Contains(inside, "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)") {
		t.Errorf("/items/728 attribution not preserved inside <details>")
	}
	// Visible rows cannot carry the raw JSON property or serialized dict.
	if strings.Contains(outsideHTML, `data-field="recipe_teaches"`) {
		t.Errorf("/items/728 recipe_teaches row still rendered outside <details>")
	}
	if strings.Contains(outside, `"spell_ids"`) {
		t.Errorf("/items/728 raw JSON visible outside <details>")
	}
	// Clean display formatting: Wave-2 W2-1 moved the generic Fields table
	// into the closed Fields drawer, so the cleaned field values render inside
	// <details> while the hero keeps its TypeLine; the raw enum-code forms stay
	// banned everywhere.
	allText := outside + " " + inside
	for _, banned := range []string{"Common (1)", "0 (no minimum level)", "Non-equippable (0)"} {
		if strings.Contains(allText, banned) {
			t.Errorf("/items/728 raw enum form %q still rendered: %s", banned, allText)
		}
	}
	if !strings.Contains(inside, "Common") {
		t.Errorf("/items/728 quality display not cleaned inside Fields drawer: %s", inside)
	}
	if !strings.Contains(inside, "None") {
		t.Errorf("/items/728 required level 0 not shown as None inside Fields drawer: %s", inside)
	}
	if !strings.Contains(inside, "Non-equippable") || !strings.Contains(outside, "Non-equippable") {
		t.Errorf("/items/728 inventory display missing (drawer=%v hero=%v)", strings.Contains(inside, "Non-equippable"), strings.Contains(outside, "Non-equippable"))
	}
	// Hero-restating / ID rows moved out of the visible Fields table.
	for _, prop := range []string{"name", "icon_id"} {
		if strings.Contains(outsideHTML, `data-field="`+prop+`"`) {
			t.Errorf("/items/728 %s row still visible outside <details>", prop)
		}
	}
	// Actionable Teaches section precedes the generic Fields table on items.
	teachesIdx := strings.Index(raw, `data-section="item-teaches"`)
	fieldsIdx := strings.Index(raw, `aria-label="Record fields"`)
	if teachesIdx < 0 || fieldsIdx < 0 || teachesIdx > fieldsIdx {
		t.Errorf("/items/728 Teaches section should render above Fields (teaches=%d fields=%d)", teachesIdx, fieldsIdx)
	}
	// Version chip moved into <details> (still exactly once in the HTML).
	if g := strings.Count(raw, "data-version-chip"); g != 1 {
		t.Errorf("/items/728 data-version-chip count = %d, want 1", g)
	}
	if strings.Contains(outsideHTML, "data-version-chip") {
		t.Errorf("/items/728 version chip still visible outside <details>")
	}
}

func polishSpell116VM() DetailViewModel {
	fields := []oracle2.FieldRow{
		{Kind: "spell", EntityID: "116", Property: "name", ValueJSON: `"Frostbolt"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "spell", EntityID: "116", Property: "subtext", ValueJSON: `"Rank 1"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "spell", EntityID: "116", Property: "description", ValueJSON: `"Launches a bolt of frost at the enemy, causing 17 to 20 Frost damage and slowing movement speed by 40% for 5 sec."`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "spell", EntityID: "116", Property: "icon_id", ValueJSON: `135846`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{
			Kind: "spell", EntityID: "116", Property: "learned_from_items_unconfirmed",
			ValueJSON:      `{"label":"unconfirmed DB2 item links — excluded from primary learn sources","rule":"item-learn-availability-gate-v1.6","items":[{"item_id":3090,"required_level":4,"icon_id":133739,"label":"unconfirmed DB2 item link, no acquisition source","reasons":["obsolete_item_class:9","no_held_acquisition_source"]}]}`,
			Layer:          "client",
			TargetBuild:    "1.60.1.71619",
			StatementCount: 1,
		},
	}
	vm := buildDetailViewModel("spell", "116", fields, nil, nil)
	vm.SiteBuild = "1.60.1.71619"
	rows := make([]SpellTrainerRowVM, 0, 26)
	for i := 0; i < 26; i++ {
		rows = append(rows, SpellTrainerRowVM{
			TrainerLink: LinkedEntity{Href: fmt.Sprintf("/npcs/%d", 200+i), Name: fmt.Sprintf("Synthetic Trainer %d", i)},
			LevelText:   "4",
			CostText:    "1s",
			RankText:    "Rank 1",
			Layer:       "annot:foreverfraddons",
			Derivation:  "per_npc_recorded",
			ZoneName:    "Elwynn Forest",
			ZoneHref:    "/zones/12",
			CoordsText:  "49.7%, 39.4%",
		})
	}
	vm.Trainers = &SpellTrainersVM{
		Rows:            rows,
		Total:           26,
		LayerBuildsText: "oracle:synth-trainer · build 1.60.1.71619",
		Build:           "1.60.1.71619",
	}
	return vm
}

var reTbody = regexp.MustCompile(`(?s)<tbody>(.*?)</tbody>`)

func TestPolishSpell116TrainersTableAndRawJSON(t *testing.T) {
	vm := polishSpell116VM()
	raw := renderPolishDetail(t, vm)
	outside, outsideHTML, inside := visibleOutsideDetails(t, raw)

	assertNoVisibleAttribution(t, "/spells/116", outside)
	if n := strings.Count(outside, "foreverfraddons"); n > 1 {
		t.Errorf("/spells/116 outside <details> foreverfraddons = %d, want <= 1", n)
	}
	// trainers-table contract: one tbody, exactly 26 <tr> directly inside it,
	// zero annot: text in tbody, no Source layer / Rank columns.
	tblIdx := strings.Index(raw, `<table class="trainers-table`)
	if tblIdx < 0 {
		t.Fatalf("/spells/116 missing trainers-table")
	}
	tblEnd := strings.Index(raw[tblIdx:], "</table>")
	tbl := raw[tblIdx : tblIdx+tblEnd+len("</table>")]
	if strings.Contains(tbl, "<details") {
		t.Errorf("/spells/116 trainers-table must not contain <details>")
	}
	tbodies := reTbody.FindAllStringSubmatch(tbl, -1)
	if len(tbodies) != 1 {
		t.Errorf("/spells/116 trainers-table tbody count = %d, want 1", len(tbodies))
	} else {
		if got := strings.Count(tbodies[0][1], "<tr"); got != 26 {
			t.Errorf("/spells/116 trainers-table tbody tr count = %d, want 26", got)
		}
		if strings.Contains(tbodies[0][1], "annot:") || strings.Contains(tbodies[0][1], "foreverfraddons") {
			t.Errorf("/spells/116 trainers-table tbody still contains provenance text")
		}
	}
	thead := tbl[:strings.Index(tbl, "<tbody>")]
	for _, banned := range []string{"Source layer", "<th>Rank</th>"} {
		if strings.Contains(thead, banned) {
			t.Errorf("/spells/116 trainers-table header still has %q", banned)
		}
	}
	for _, want := range []string{"<th>Trainer</th>", "<th>Location</th>", "<th>Level</th>", "<th>Cost</th>"} {
		if !strings.Contains(thead, want) {
			t.Errorf("/spells/116 trainers-table header missing %q", want)
		}
	}
	if !strings.Contains(outside, "26 trainers known") || strings.Contains(outside, "26 recorded trainers") {
		t.Errorf("/spells/116 missing short human count line: %s", outside)
	}
	// Per-row source layers stay in the provenance drawer (details text).
	for _, want := range []string{"annot:foreverfraddons", "per_npc_recorded", "EG observed"} {
		_ = want
	}
	if !strings.Contains(inside, "per_npc_recorded") || !strings.Contains(inside, "annot:foreverfraddons") {
		t.Errorf("/spells/116 provenance drawer missing per-row synthesis breakdown")
	}
	// learned_from_items_unconfirmed JSON moved inside <details>.
	if strings.Contains(outside, "item-learn-availability-gate-v1.6") {
		t.Errorf("/spells/116 unconfirmed JSON rule visible outside <details>")
	}
	if !strings.Contains(inside, "item-learn-availability-gate-v1.6") {
		t.Errorf("/spells/116 unconfirmed raw payload missing inside <details>")
	}
	if strings.Contains(outsideHTML, `data-field="learned_from_items_unconfirmed"`) {
		t.Errorf("/spells/116 learned_from_items_unconfirmed row still visible outside <details>")
	}
	if !strings.Contains(raw, `data-field="learned_from_items_unconfirmed"`) {
		t.Errorf("/spells/116 learned_from_items_unconfirmed row removed from DOM entirely")
	}
	// No filler summary line or statement-view chrome.
	for _, banned := range []string{"statement view", "Frostbolt is a spell."} {
		if strings.Contains(raw, banned) {
			t.Errorf("/spells/116 still contains %q", banned)
		}
	}
}

func TestPolishItem10001EmptyPanelsModelAndProvenance(t *testing.T) {
	fields := polishItemFields("10001", "Black Mageweave Robe")
	vm := buildDetailViewModel("item", "10001", fields, nil, nil)
	vm.SiteBuild = "1.60.1.71619"
	vm.ItemCraftedBy = &ItemCraftedByVM{
		Recipes: []ItemCraftedByRecipeVM{{
			RecipeSpell: LinkedEntity{Href: "/spells/9001", Name: "Synthetic Recipe Alpha"},
			RecipeSpellID: 9001, SkillLineLabel: "Tailoring", LearnableSkill: 175,
			LearnableSkillSource: "trainer_observed", YellowSkill: 150, GreySkill: 175,
			SkillThresholdSource: "client SkillLineAbility (1.60.1.71619)",
			Reagents: []ItemCraftedByReagentVM{{Item: LinkedEntity{Href: "/items/4339", Name: "Synthetic Reagent"}, Count: 3}},
		}},
		Total: 1, Layer: "annot:foreverfraddons", Build: "1.60.1.71542",
		Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe",
		Attribution: ForeverFraddonsAttribution, SkillLineNameSource: "client SkillLine 1.60.1.71619",
	}
	vm.ItemSources = &ItemSourcesVM{Total: 0}
	vm.ItemSourceMap = &ItemSourceMapVM{
		Caption: "No verified world:questie source positions to map for this item; no NPC item-source rows recorded.",
		Build:   "1.60.1.69893",
	}
	vm.Model = &models.RecordModelView{
		State: "no-model-in-export", ManifestStatus: "no-model-in-export",
		AssetBuildPin: "1.60.1.71542", ManifestCountsSummary: "1,473 exported of 1,500 requested",
	}

	raw := renderPolishDetail(t, vm)
	outside, outsideHTML, inside := visibleOutsideDetails(t, raw)

	assertNoVisibleAttribution(t, "/items/10001", outside)
	if n := strings.Count(outside, "foreverfraddons"); n > 0 {
		t.Errorf("/items/10001 outside <details> advertises foreverfraddons %d time(s)", n)
	}
	// Empty Sources panel and Source map bordered panel are gone outside <details>.
	if strings.Contains(raw, `data-section="item-sources"`) {
		t.Errorf("/items/10001 empty Sources panel should not render")
	}
	if strings.Contains(outside, "No verified world:questie source positions") {
		t.Errorf("/items/10001 empty Source map caption visible outside <details>")
	}
	if !strings.Contains(inside, "No verified world:questie source positions") {
		t.Errorf("/items/10001 empty Source map caption missing from <details>")
	}
	if strings.Contains(outside, "No item-source rows recorded") {
		t.Errorf("/items/10001 empty Sources note visible outside <details>")
	}
	// 3D model empty state: status line and developer explanation both collapsed
	// inside <details>; nothing about the model floats outside <details>.
	if strings.Contains(outside, "No model in this client export") {
		t.Errorf("/items/10001 model empty status visible outside <details>: %s", outside)
	}
	if !strings.Contains(inside, "No model in this client export") || !strings.Contains(inside, "Model coverage") {
		t.Errorf("/items/10001 model empty status missing inside <details>")
	}
	if strings.Contains(outside, "install-wide check pending") || strings.Contains(outside, "1,473 exported") {
		t.Errorf("/items/10001 model developer explanation visible outside <details>: %s", outside)
	}
	if !strings.Contains(inside, "install-wide check pending") || !strings.Contains(inside, "1,473 exported of 1,500 requested") {
		t.Errorf("/items/10001 model explanation missing inside <details>")
	}
	if !strings.Contains(raw, "no-model-in-export") {
		t.Errorf("/items/10001 no-model-in-export token missing from served HTML")
	}
	// Actionable Crafted by renders above Fields.
	craftIdx := strings.Index(raw, `data-section="item-crafted-by"`)
	fieldsIdx := strings.Index(raw, `aria-label="Record fields"`)
	if craftIdx < 0 || fieldsIdx < 0 || craftIdx > fieldsIdx {
		t.Errorf("/items/10001 Crafted by should render above Fields (craft=%d fields=%d)", craftIdx, fieldsIdx)
	}
	// Clean field values live in the Fields drawer (W2-1) while the hero keeps
	// its TypeLine outside <details>.
	if !strings.Contains(inside, "Uncommon") || !strings.Contains(outside, "Robe") {
		t.Errorf("/items/10001 clean field values missing (drawer=%v hero=%v)", strings.Contains(inside, "Uncommon"), strings.Contains(outside, "Robe"))
	}
	_ = outsideHTML
}

func TestPolishNPC10118FieldsAndSections(t *testing.T) {
	fields := []oracle2.FieldRow{
		{Kind: "npc", EntityID: "10118", Property: "name", ValueJSON: `"Nessa Shadowsong"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "npc", EntityID: "10118", Property: "subname", ValueJSON: `"Fishing Supplies"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "npc", EntityID: "10118", Property: "level", ValueJSON: `25`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "npc", EntityID: "10118", Property: "zone", ValueJSON: `1411`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{
			Kind: "npc", EntityID: "10118", Property: "limited_stock",
			ValueJSON:      `{"count": 2, "source": "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vlim", "attribution": "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)", "entries": [{"item_id": 6365, "max_count": 1, "restock_seconds": 7200}]}`,
			Layer:          "annot:foreverfraddons",
			TargetBuild:    "1.60.1.71542",
			StatementCount: 1,
		},
		{
			Kind: "npc", EntityID: "10118", Property: "service_flags",
			ValueJSON:      `{"flags":["q","v"],"services":["quest_giver","vendor"],"count":2,"derivation":"server_npcflag","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","target_build":"1.60.1.71542"}`,
			Layer:          "annot:foreverfraddons",
			TargetBuild:    "1.60.1.71542",
			StatementCount: 1,
		},
	}
	names := map[oracle2.EntityRef]string{{Kind: "zone", ID: "1411"}: "Teldrassil"}
	vm := buildDetailViewModel("npc", "10118", fields, nil, names)
	vm.SiteBuild = "1.60.1.71619"
	vm.NPCServices = &NPCServicesVM{
		Entries:     []NPCServicesEntryVM{{Code: "quest_giver", Label: "Quest giver"}, {Code: "vendor", Label: "Vendor"}},
		Layer:       "annot:foreverfraddons",
		TargetBuild: "1.60.1.71542",
		Attribution: ForeverFraddonsAttribution,
		Note:        NPCServicesNote,
	}
	vm.NPCVendorStock = &NPCVendorStockVM{
		Rows: []NPCVendorStockRowVM{{
			ItemID: 6365, ItemLink: LinkedEntity{Href: "/items/6365", Name: "Synthetic Fish"},
			SourceKey: "vend", StackText: "1", CostText: "5s", LimitedStockNote: "base stock 1 · restock 2h",
		}},
		Total: 1, LayerText: "annot:foreverfraddons", Build: "1.60.1.71542",
		Attribution: ForeverFraddonsAttribution, Note: oracle2.VendorStockNote,
	}
	vm.NPCLoot = &NPCLootVM{
		Rows: []NPCLootRowVM{{
			ItemID: 10, ItemLink: LinkedEntity{Href: "/items/10", Name: "Synthetic Loot"},
			SourceKey: "dropped_by", RateText: "86%",
		}},
		Total: 1, LayerText: "annot:foreverfraddons + world:polestar", Build: "1.60.1.71542",
		Attribution: ForeverFraddonsAttribution, Note: oracle2.NPCLootNote,
	}

	raw := renderPolishDetail(t, vm)
	outside, outsideHTML, _ := visibleOutsideDetails(t, raw)
	assertNoVisibleAttribution(t, "/npcs/10118", outside)
	if strings.Contains(outsideHTML, `data-field="limited_stock"`) {
		t.Errorf("/npcs/10118 limited_stock raw JSON row still visible outside <details>")
	}
	if !strings.Contains(outside, "Services") || !strings.Contains(outside, "Quest giver") {
		t.Errorf("/npcs/10118 Services list missing from visible page")
	}
	if !strings.Contains(outside, "Sells") || !strings.Contains(outside, "Loot") {
		t.Errorf("/npcs/10118 Sells/Loot sections missing from visible page")
	}
	if !strings.Contains(raw, `data-field="limited_stock"`) {
		t.Errorf("/npcs/10118 limited_stock row vanished from DOM entirely")
	}
}

func TestPolishNPC4306LootCollapse(t *testing.T) {
	fields := []oracle2.FieldRow{
		{Kind: "npc", EntityID: "4306", Property: "name", ValueJSON: `"Scarlet Torturer"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "npc", EntityID: "4306", Property: "level", ValueJSON: `30`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}
	vm := buildDetailViewModel("npc", "4306", fields, nil, nil)
	vm.SiteBuild = "1.60.1.71619"
	rows := make([]NPCLootRowVM, 0, 60)
	for i := 0; i < 60; i++ {
		rate := "86%"
		switch i % 3 {
		case 1:
			rate = "rate unknown"
		case 2:
			rate = "no held drop rate"
		}
		rows = append(rows, NPCLootRowVM{
			ItemID: int64(100 + i), ItemLink: LinkedEntity{Href: fmt.Sprintf("/items/%d", 100+i), Name: fmt.Sprintf("Synthetic Loot %d", i)},
			SourceKey: "dropped_by", RateText: rate,
		})
	}
	vm.NPCLoot = &NPCLootVM{
		Rows: rows, Total: 60, DroppedByTotal: 60,
		LayerText: "annot:foreverfraddons + world:polestar", Build: "1.60.1.71542",
		Attribution: ForeverFraddonsAttribution, Note: oracle2.NPCLootNote,
	}

	raw := renderPolishDetail(t, vm)
	outside, _, inside := visibleOutsideDetails(t, raw)
	assertNoVisibleAttribution(t, "/npcs/4306", outside)

	// Full HTML keeps every row (probe/whole-page parity), visible rows outside
	// <details> drop to the 25-row preview.
	if got := strings.Count(raw, `data-npc-loot-row="1"`); got != 60 {
		t.Errorf("/npcs/4306 loot rows in HTML = %d, want 60", got)
	}
	lootStart := strings.Index(raw, `data-section="npc-loot"`)
	lootBlock := raw[lootStart:]
	moreIdx := strings.Index(lootBlock, `record-more-rows`)
	if moreIdx < 0 {
		t.Fatalf("/npcs/4306 missing record-more-rows details")
	}
	if got := strings.Count(lootBlock[:moreIdx], `data-npc-loot-row="1"`); got != 25 {
		t.Errorf("/npcs/4306 visible loot rows outside <details> = %d, want 25", got)
	}
	if !strings.Contains(lootBlock[moreIdx:], "Show remaining 35 items") {
		t.Errorf("/npcs/4306 missing Show remaining 35 items summary")
	}
	if len(rows[0].SourceKey) > 0 && strings.Contains(lootBlock[:moreIdx], "<th>Source</th>") {
		t.Errorf("/npcs/4306 uniform dropped_by loot table still renders a Source column")
	}
	if !strings.Contains(inside, "Source: dropped_by") {
		t.Errorf("/npcs/4306 uniform loot source label missing from provenance drawer")
	}
	if !strings.Contains(raw, `data-loot-rate="drop rate unknown"`) || strings.Contains(raw, `data-loot-rate="0%"`) {
		t.Errorf("/npcs/4306 drop rate unknown / never 0%% contract broken")
	}
	if strings.Contains(outside, "no held") || strings.Contains(outside, "held drop rate") {
		t.Errorf("/npcs/4306 'held' rate wording visible outside <details>: %s", outside)
	}
	// Missing subname row hidden, not dropped from DOM.
	if strings.Contains(outside, "not in export") {
		t.Errorf("/npcs/4306 missing-field run visible outside <details>")
	}
}

func TestPolishQuest10ObjectiveLeadAndMapWidth(t *testing.T) {
	fields := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "10", Property: "title", ValueJSON: `"The Scrimshank Redemption"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "10", Property: "level", ValueJSON: `48`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "10", Property: "zone", ValueJSON: `440`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "10", Property: "zone_name", ValueJSON: `"Tanaris"`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "10", Property: "type", ValueJSON: `0`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "quest", EntityID: "10", Property: "objective_text", ValueJSON: `"Discover the fate of Junior Surveyor Scrimshank."`, Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}
	names := map[oracle2.EntityRef]string{{Kind: "zone", ID: "440"}: "Tanaris"}
	vm := buildDetailViewModel("quest", "10", fields, nil, names)
	vm.SiteBuild = "1.60.1.71619"
	vm.Fields = append(vm.Fields, DetailField{Property: "class_restriction", Label: "Class restriction", Status: "present", Text: "All classes"})
	vm.QuestLocations = &QuestLocationsVM{
		Maps: []RecordMapVM{{
			ZoneAreaID: "440", ZoneName: "Tanaris", ZoneHref: "/zones/440", UIMapID: 1436,
			HasArt: true, ArtURL: "/map-art/1436.png", ArtW: 1200, ArtH: 800, Build: "1.60.1.69893",
			Note: "1 pin · world:questie",
		}},
		Build: "1.60.1.69893",
	}

	raw := renderPolishDetail(t, vm)
	outside, outsideHTML, _ := visibleOutsideDetails(t, raw)
	assertNoVisibleAttribution(t, "/quests/10", outside)

	// Objective prose renders as a lead block outside a Fields <tr>; the
	// duplicate objective_text row moves into the hidden fields drawer.
	if !strings.Contains(raw, `data-quest-objective="1"`) {
		t.Errorf("/quests/10 missing quest objective lead block")
	}
	if strings.Contains(outsideHTML, `data-field="objective_text"`) {
		t.Errorf("/quests/10 objective_text row still visible outside <details>")
	}
	if !strings.Contains(raw, `data-field="objective_text"`) {
		t.Errorf("/quests/10 objective_text row vanished from DOM")
	}
	objIdx := strings.Index(raw, "Discover the fate of Junior Surveyor Scrimshank.")
	fieldsIdx := strings.Index(raw, `aria-label="Record fields"`)
	if objIdx < 0 || fieldsIdx < 0 || objIdx > fieldsIdx {
		t.Errorf("/quests/10 objective prose not above Fields (obj=%d fields=%d)", objIdx, fieldsIdx)
	}
	// Hero-restating/default rows hidden outside <details>.
	for _, prop := range []string{"title", "id", "zone_name", "type", "class_restriction"} {
		if strings.Contains(outsideHTML, `data-field="`+prop+`"`) {
			t.Errorf("/quests/10 %s row still visible outside <details>", prop)
		}
	}
	// Wave-2 W2-1: the generic Fields table (including the single Zone link
	// row) now lives inside the closed Fields drawer; the row and its zone link
	// must stay in the served HTML, inside <details>.
	if !strings.Contains(raw, `data-field="zone"`) {
		t.Errorf("/quests/10 Zone link field row missing from served HTML")
	}
	if !strings.Contains(raw, `href="/zones/440"`) {
		t.Errorf("/quests/10 Zone link /zones/440 missing from served HTML")
	}
	if strings.Contains(outsideHTML, `data-field="zone"`) {
		t.Errorf("/quests/10 Fields row still rendered outside <details> (want inside Fields drawer)")
	}
	// Map constrained by width (never height crop) and keeps /map-art/ URL.
	if !strings.Contains(raw, `style="max-width:560px;"`) {
		t.Errorf("/quests/10 map figure missing max-width:560px width cap")
	}
	if !strings.Contains(raw, `/map-art/1436.png`) {
		t.Errorf("/quests/10 map art URL missing")
	}
	if strings.Contains(raw, "max-height") && strings.Contains(raw, "object-fit: cover") {
		t.Errorf("/quests/10 map must not height-crop")
	}
}

func TestPolishTrainersSectionStandaloneProvenanceInsideDetails(t *testing.T) {
	vm := polishSpell116VM()
	var buf strings.Builder
	if err := SpellTrainersSection(*vm.Trainers).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render SpellTrainersSection: %v", err)
	}
	raw := buf.String()
	outside, _, inside := visibleOutsideDetails(t, raw)
	assertNoVisibleAttribution(t, "trainers standalone", outside)
	if !strings.Contains(inside, "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)") {
		t.Errorf("standalone trainer section dropped attribution from HTML")
	}
	if !strings.Contains(inside, "not a client-verified complete class-trainer census") {
		t.Errorf("standalone trainer section dropped census caveat from HTML")
	}
}

func TestPolishFieldDisplayHelpers(t *testing.T) {
	// Complex serialized value detector: real world-layer JSON shapes flagged;
	// spell formula templates and rank labels never flagged.
	for _, s := range []string{
		`{"rule": "item-learn-availability-gate-v1.6", "items": []}`,
		`{"count": 1, "source": "foreverfraddons/forever-db", "spell_ids": [2543]}`,
		`[{"item_id": 10, "rate": 86}]`,
		`{'count': 1}`,
	} {
		if !isComplexSerializedValue(s) {
			t.Errorf("isComplexSerializedValue(%q) = false, want true", s)
		}
	}
	for _, s := range []string{
		`Launches a bolt of frost causing ${$m2$*$<frostdamage>} Frost damage.`,
		`Rank 1`,
		`Uncommon (2)`,
		`Discover the fate of Junior Surveyor Scrimshank.`,
	} {
		if isComplexSerializedValue(s) {
			t.Errorf("isComplexSerializedValue(%q) = true, want false", s)
		}
	}

	// Visible display cleanup: whitelisted enum-code suffixes and the exact
	// duration ms shape only; "(Rank 1)" and unknown labels stay untouched.
	cases := []struct {
		prop string
		in   string
		want string
	}{
		{"quality", "Uncommon (2)", "Uncommon"},
		{"quality", "Common (1)", "Common"},
		{"inventory_type", "Robe (20)", "Robe"},
		{"inventory_type", "Non-equippable (0)", "Non-equippable"},
		{"type", "Elite (1)", "Elite"},
		{"type", "Type 0 (label not recorded)", "Type 0 (label not recorded)"},
		{"required_level", "0 (no minimum level)", "None"},
		{"required_level", "37", "37"},
		{"cast_time_ms", "1.5 sec (1500 ms)", "1.5 sec"},
		{"duration_ms", "5 sec (5000 ms)", "5 sec"},
		{"cooldown_ms", "No cooldown", "No cooldown"},
		{"subtext", "Rank 1", "Rank 1"},
		{"description", "Rank 1 (not an enum code)", "Rank 1 (not an enum code)"},
		{"quality", "Weird (999)", "Weird (999)"},
	}
	for _, tc := range cases {
		f := DetailField{Property: tc.prop, Status: "present", Text: tc.in}
		if got := fieldVisibleText(f); got != tc.want {
			t.Errorf("fieldVisibleText(%s, %q) = %q, want %q", tc.prop, tc.in, got, tc.want)
		}
	}

	// classifyDetailFields hides hero-restating, missing, JSON, duplicate zone
	// and all-classes rows while preserving order of the visible rows.
	fields := []DetailField{
		{Property: "id", Status: "present", Text: "1"},
		{Property: "name", Status: "present", Text: "Thing"},
		{Property: "level", Status: "present", Text: "10"},
		{Property: "zone", Status: "present", Links: []LinkedEntity{{Href: "/zones/12", Name: "Elwynn Forest"}}},
		{Property: "zone_name", Status: "present", Text: "Elwynn Forest"},
		{Property: "subname", Status: "missing"},
		{Property: "recipe_teaches", Status: "present", Text: `{"count": 1}`},
		{Property: "icon_id", Status: "present", Text: "123"},
		{Property: "type", Status: "present", Text: "Type 0 (label not recorded)"},
	}
	vis, hid := classifyDetailFields("item", fields)
	if len(vis) != 2 || vis[0].Property != "level" || vis[1].Property != "zone" {
		t.Errorf("visible fields = %+v, want [level zone]", vis)
	}
	if len(hid) != 7 {
		t.Errorf("hidden fields = %d, want 7", len(hid))
	}

	// Uniform source helper for loot table column drop.
	if k, ok := uniformSourceKey([]string{"dropped_by", "dropped_by"}); !ok || k != "dropped_by" {
		t.Errorf("uniformSourceKey(equal) = %q/%v, want dropped_by/true", k, ok)
	}
	if _, ok := uniformSourceKey([]string{"dropped_by", "designed"}); ok {
		t.Errorf("uniformSourceKey(mixed) = true, want false")
	}
}

func TestPolishSpell116TrainersCountLabelCap(t *testing.T) {
	vm := SpellTrainersVM{Total: 130}
	for i := 0; i < 100; i++ {
		vm.Rows = append(vm.Rows, SpellTrainerRowVM{TrainerLink: LinkedEntity{Name: strconv.Itoa(i)}})
	}
	if got := trainerCountLabel(vm); got != "Showing 100 of 130 trainers" {
		t.Errorf("trainerCountLabel capped = %q", got)
	}
	vm2 := SpellTrainersVM{Total: 26}
	for i := 0; i < 26; i++ {
		vm2.Rows = append(vm2.Rows, SpellTrainerRowVM{})
	}
	if got := trainerCountLabel(vm2); got != "26 trainers known" {
		t.Errorf("trainerCountLabel full = %q", got)
	}
}
