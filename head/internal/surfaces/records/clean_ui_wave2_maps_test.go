package records

import (
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
)

type wave2MapStmtQuerier struct {
	stmts []oracle2.StatementRow
}

func (q *wave2MapStmtQuerier) QueryStatementsByKinds(_ context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	kindSet := make(map[string]bool, len(kinds))
	for _, k := range kinds {
		kindSet[k] = true
	}
	idSet := make(map[string]bool, len(entityIDs))
	for _, id := range entityIDs {
		idSet[id] = true
	}
	var out []oracle2.StatementRow
	for _, st := range q.stmts {
		if kindSet[st.Kind] && idSet[st.EntityID] {
			out = append(out, st)
		}
	}
	return out, nil
}

func wave2MapFieldRow(kind, id, prop, valJSON string) oracle2.FieldRow {
	return oracle2.FieldRow{
		Kind: kind, EntityID: id, Property: prop, ValueJSON: valJSON,
		Rank: "normal", Layer: "client", TargetBuild: "1.60.1.71619", StatementCount: 1,
	}
}

func wave2MapSpawnStmt(kind, id, layer, valJSON string) oracle2.StatementRow {
	return oracle2.StatementRow{
		Kind: kind, EntityID: id, Property: "points", ValueJSON: valJSON,
		Rank: "normal", Layer: layer, TargetBuild: "1.60.1.69893",
	}
}

func wave2BuildDetailVM(t *testing.T, kind, id string, fieldRows []oracle2.FieldRow, names map[oracle2.EntityRef]string, stmts []oracle2.StatementRow) DetailViewModel {
	t.Helper()
	vm := buildDetailViewModel(kind, id, fieldRows, nil, names)
	vm.SiteBuild = "1.60.1.71619"
	resolveNames := func(_ context.Context, refs []oracle2.EntityRef) (map[oracle2.EntityRef]string, error) {
		out := make(map[oracle2.EntityRef]string, len(refs))
		for _, r := range refs {
			if n := names[r]; n != "" {
				out[r] = n
			}
		}
		return out, nil
	}
	if err := attachDetailExtras(context.Background(), &vm, fieldRows, names, "1.60.1.71619", &wave2MapStmtQuerier{stmts: stmts}, resolveNames); err != nil {
		t.Fatalf("attachDetailExtras(%s/%s): %v", kind, id, err)
	}
	return vm
}

func wave2RenderPage(t *testing.T, vm DetailViewModel) (string, *goquery.Document) {
	t.Helper()
	var b strings.Builder
	meta := render.PageMeta{Title: heroName(vm), Build: "1.60.1.71619"}
	if err := DetailPage(meta, vm).Render(context.Background(), &b); err != nil {
		t.Fatalf("render DetailPage(%s/%s): %v", vm.Meta.Kind, vm.ID, err)
	}
	raw := b.String()
	return raw, cleanUIParseDoc(t, raw)
}

func wave2AssertPageCleanAndAnchored(t *testing.T, raw string, doc *goquery.Document) {
	t.Helper()
	assertCleanUIFullPageCommon(t, raw, doc)
	assertCleanUIAnchorsResolve(t, doc)

	for _, banned := range []string{
		"record-map-prov", "rec-loc-note", "record-inline-prov", "record-map-caption",
		"world:questie", "world:polestar", "world:", "Source layer", "Polestar-only",
		"Compared fields", "diff-raw-fields", "No verified world:",
	} {
		if n := strings.Count(raw, banned); n != 0 {
			t.Errorf("page HTML contains %q %d times, want 0", banned, n)
		}
	}
	if got := doc.Find("details.diff-raw-fields").Length(); got != 0 {
		t.Errorf("details.diff-raw-fields count = %d, want 0", got)
	}
	doc.Find("summary").Each(func(_ int, s *goquery.Selection) {
		txt := strings.ToLower(strings.TrimSpace(s.Text()))
		if strings.Contains(txt, "sources") || strings.Contains(txt, "provenance") {
			t.Errorf("page still renders provenance <summary>: %q", s.Text())
		}
	})
	doc.Find("a[href]").Each(func(_ int, a *goquery.Selection) {
		href, _ := a.Attr("href")
		if strings.HasPrefix(href, "#") && href != "#" {
			id := strings.TrimPrefix(href, "#")
			if doc.Find("[id='"+id+"']").Length() == 0 {
				t.Errorf("anchor %q does not resolve to an existing id", href)
			}
		}
	})
}

func TestCleanUIWave2ItemCraftedBySkillSourcesAndComparedFieldsRemoved(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	craftBy := `{"recipes":[` +
		`{"recipe_spell_id":12059,"skill_line":197,"skill_line_name":"Tailoring","learnable_skill":180,"yellow_skill":185,"grey_skill":195,"learnable_skill_source":"server_derived","skill_threshold_source":"client SkillLineAbility (1.60.1.71619)","trainer_npc_ids":[7],"reagents":[{"item_id":2324,"count":1}]},` +
		`{"recipe_spell_id":12050,"skill_line":197,"skill_line_name":"Tailoring","learnable_skill":175,"yellow_skill":175,"grey_skill":200,"learnable_skill_source":"warcraft_wiki_forever","skill_threshold_source":"client SkillLineAbility (1.60.1.71619)","trainer_npc_ids":[],"reagents":[]}` +
		`],"count":2,"skill_line_name_source":"client SkillLine 1.60.1.71619"}`
	fieldRows := []oracle2.FieldRow{
		wave2MapFieldRow("item", "10008", "name", `"White Bandit Mask"`),
		wave2MapFieldRow("item", "10008", "description", `"A finely crafted mask."`),
	}
	names := map[oracle2.EntityRef]string{
		{Kind: "item", ID: "10008"}:  "White Bandit Mask",
		{Kind: "spell", ID: "12059"}: "Pattern: White Bandit Mask",
		{Kind: "spell", ID: "12050"}: "Pattern: Black Mageweave Robe",
		{Kind: "npc", ID: "7"}:       "Tailoring Trainer",
		{Kind: "item", ID: "2324"}:   "Bleach",
	}
	stmts := []oracle2.StatementRow{{
		Kind: "item_source", EntityID: "10008", Property: "crafted_by", ValueJSON: craftBy,
		Rank: "normal", Layer: "annot:foreverfraddons", TargetBuild: "1.60.1.71542",
	}}
	vm := wave2BuildDetailVM(t, "item", "10008", fieldRows, names, stmts)
	if vm.ItemCraftedBy == nil || len(vm.ItemCraftedBy.Recipes) != 2 {
		t.Fatalf("expected 2 crafted_by recipes on VM, got %+v", vm.ItemCraftedBy)
	}
	// Force the Case-A skill-source and Compared-fields conditions that used to
	// produce record-inline-prov and Compared fields drawers on page HTML.
	vm.ItemDiffBadge = &ItemDiffBadgeVM{
		ShowBadge: true, Differs: true, Label: "Changed", DetailLabel: "Differs from Classic",
		BadgeClass: "diff-verdict-badge", FieldsSummary: "quality, item type", FullFields: "quality, subclass",
	}

	raw, doc := wave2RenderPage(t, vm)
	wave2AssertPageCleanAndAnchored(t, raw, doc)

	for _, rawProv := range []string{"server_derived", "warcraft_wiki_forever", "SkillLineAbility", "skill level source"} {
		if strings.Contains(raw, rawProv) {
			t.Errorf("item page HTML still leaks raw skill-source provenance %q", rawProv)
		}
	}

	sec := doc.Find("section#item-crafted-by")
	if sec.Length() != 1 {
		t.Fatalf("item-crafted-by section count = %d, want 1", sec.Length())
	}
	recipes := sec.Find("[data-craft-recipe='1']")
	if recipes.Length() != 2 {
		t.Fatalf("recipe blocks = %d, want 2", recipes.Length())
	}
	r0 := recipes.Eq(0)
	if r0.Closest("details").Length() != 0 {
		t.Errorf("recipe 0 game values are inside <details>, want outside in section body")
	}
	for _, want := range []string{"Required skill: 175", "yellow 175", "grey 200"} {
		if !strings.Contains(r0.Text(), want) {
			t.Errorf("recipe 0 missing game value %q: %q", want, r0.Text())
		}
	}
	if r0.Find("a[href='/spells/12050']").Length() == 0 {
		t.Errorf("recipe 0 spell link missing")
	}
	r1 := recipes.Eq(1)
	if r1.Closest("details").Length() != 0 {
		t.Errorf("recipe 1 game values are inside <details>, want outside in section body")
	}
	for _, want := range []string{"Required skill: 180", "yellow 185", "grey 195"} {
		if !strings.Contains(r1.Text(), want) {
			t.Errorf("recipe 1 missing game value %q: %q", want, r1.Text())
		}
	}
	if r1.Find("a[href='/spells/12059']").Length() == 0 || r1.Find("a[href='/npcs/7']").Length() == 0 || r1.Find("a[href='/items/2324']").Length() == 0 {
		t.Errorf("recipe 1 spell/trainer/reagent links missing")
	}
	if doc.Find("#rec-key-facts").Length() != 1 {
		t.Errorf("item base key-facts section removed")
	}
	if got := doc.Find(".item-diff-badge-row").Text(); !strings.Contains(got, "Differs from Classic") {
		t.Errorf("item diff badge label lost while removing Compared fields drawer: %q", got)
	}
}

func TestCleanUIWave2ZeroPointNPCAndObjectOmitLocationsDrawerAndNav(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())
	// NPC 89 has level [51,60] and zero verified zone-% spawn points (only a
	// world:polestar yard row present in statements).
	fieldRows := []oracle2.FieldRow{
		wave2MapFieldRow("npc", "89", "name", `"Infernal"`),
		wave2MapFieldRow("npc", "89", "level", `[51, 60]`),
	}
	names := map[oracle2.EntityRef]string{{Kind: "npc", ID: "89"}: "Infernal"}
	stmts := []oracle2.StatementRow{
		wave2MapSpawnStmt("npc_spawn", "89", "world:polestar", `[{"x":1480.5,"y":-4405.5,"map":1}]`),
	}
	npcVM := wave2BuildDetailVM(t, "npc", "89", fieldRows, names, stmts)
	if npcVM.Locations == nil || npcVM.Locations.TotalPoints != 0 {
		t.Fatalf("expected Locations VM with 0 verified points, got %+v", npcVM.Locations)
	}
	raw, doc := wave2RenderPage(t, npcVM)
	wave2AssertPageCleanAndAnchored(t, raw, doc)

	if got := doc.Find("section[data-section='locations']").Length(); got != 0 {
		t.Errorf("0-point NPC rendered Locations <section> (%d)", got)
	}
	if got := doc.Find("#npc-locations").Length(); got != 0 {
		t.Errorf("0-point NPC rendered #npc-locations (%d)", got)
	}
	if got := doc.Find("a[href='#npc-locations']").Length(); got != 0 {
		t.Errorf("0-point NPC rendered nav link to #npc-locations (%d)", got)
	}
	doc.Find("details").Each(func(_ int, d *goquery.Selection) {
		if strings.EqualFold(strings.TrimSpace(d.Find("summary").First().Text()), "Locations") {
			t.Errorf("0-point NPC rendered <details><summary>Locations</summary> shell")
		}
	})
	if got := strings.TrimSpace(doc.Find("h1").First().Text()); got != "Infernal" {
		t.Errorf("NPC hero <h1> = %q, want Infernal", got)
	}
	if got := doc.Find(".rec-npc-meta").First().Text(); !strings.Contains(got, "Level 51-60") {
		t.Errorf("NPC hero level missing 51-60 range: %q", got)
	}
	chip := doc.Find("[data-version-chip]").First().Text()
	if !strings.Contains(chip, "Build 1.60.1.71619") || strings.Contains(strings.ToLower(chip), "layer") || strings.Contains(chip, "world:") {
		t.Errorf("NPC version/build chip not clean: %q", chip)
	}

	// Object with 0 verified spawn points likewise omits its empty Locations card.
	objRows := []oracle2.FieldRow{wave2MapFieldRow("object", "524050", "name", `"Empty Crate"`)}
	objVM := wave2BuildDetailVM(t, "object", "524050", objRows, map[oracle2.EntityRef]string{{Kind: "object", ID: "524050"}: "Empty Crate"}, nil)
	oRaw, oDoc := wave2RenderPage(t, objVM)
	wave2AssertPageCleanAndAnchored(t, oRaw, oDoc)
	if oDoc.Find("section[data-section='locations']").Length() != 0 || strings.Contains(oRaw, "No verified") {
		t.Errorf("0-point object still renders empty Locations section/note")
	}
	if strings.TrimSpace(oDoc.Find("h1").First().Text()) != "Empty Crate" {
		t.Errorf("0-point object hero <h1> missing")
	}

	// Quest with givers but 0 mapped points omits #quest-locations and its nav anchor.
	qRows := []oracle2.FieldRow{
		wave2MapFieldRow("quest", "100362", "title", `"Unmapped Errand"`),
		wave2MapFieldRow("quest", "100362", "givers", `[{"id":55501,"kind":"npc"}]`),
	}
	qNames := map[oracle2.EntityRef]string{{Kind: "npc", ID: "55501"}: "Marcy Baker"}
	qVM := wave2BuildDetailVM(t, "quest", "100362", qRows, qNames, nil)
	if qVM.QuestLocations == nil || len(qVM.QuestLocations.Maps) != 0 {
		t.Fatalf("expected QuestLocations VM with 0 maps, got %+v", qVM.QuestLocations)
	}
	qRaw, qDoc := wave2RenderPage(t, qVM)
	wave2AssertPageCleanAndAnchored(t, qRaw, qDoc)
	if qDoc.Find("section#quest-locations").Length() != 0 || qDoc.Find("a[href='#quest-locations']").Length() != 0 {
		t.Errorf("0-mapped-point quest rendered #quest-locations section or nav link")
	}
	if strings.TrimSpace(qDoc.Find("h1").First().Text()) != "Unmapped Errand" {
		t.Errorf("quest hero <h1> missing")
	}
}

func TestCleanUIWave2MappedNPCQuestSpellKeepPinsWithoutLayerChrome(t *testing.T) {
	t.Setenv("NOTTHOTT_MAP_ART_DIR", t.TempDir())

	zoneStmts := []oracle2.StatementRow{
		{Kind: "zone", EntityID: "12", Property: "name", ValueJSON: `"Elwynn Forest"`, Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "zone", EntityID: "12", Property: "uimap_id", ValueJSON: `1429`, Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "zone", EntityID: "40", Property: "name", ValueJSON: `"Westfall"`, Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "zone", EntityID: "40", Property: "uimap_id", ValueJSON: `1436`, Layer: "client", TargetBuild: "1.60.1.71619"},
	}

	t.Run("npc with verified points", func(t *testing.T) {
		fieldRows := []oracle2.FieldRow{wave2MapFieldRow("npc", "328", "name", `"Marshal Dughan"`)}
		names := map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "328"}: "Marshal Dughan",
			{Kind: "zone", ID: "12"}: "Elwynn Forest",
		}
		stmts := append([]oracle2.StatementRow{}, zoneStmts...)
		stmts = append(stmts,
			wave2MapSpawnStmt("npc_spawn", "328", "world:questie", `[{"x":33.33,"y":41.42,"map":12},{"x":34.0,"y":42.0,"map":12}]`),
			wave2MapSpawnStmt("npc_spawn", "328", "world:polestar", `[{"x":-8901.3,"y":-121.4,"map":1}]`),
		)
		vm := wave2BuildDetailVM(t, "npc", "328", fieldRows, names, stmts)
		raw, doc := wave2RenderPage(t, vm)
		wave2AssertPageCleanAndAnchored(t, raw, doc)

		sec := doc.Find("section#npc-locations")
		if sec.Length() != 1 {
			t.Fatalf("NPC locations section count = %d, want 1", sec.Length())
		}
		if got := sec.Find("table.locations-table tbody tr").Length(); got != 2 {
			t.Errorf("locations rows = %d, want 2", got)
		}
		if got := strings.TrimSpace(sec.Find("table.locations-table a[href='/zones/12']").First().Text()); got != "[Elwynn Forest]" {
			t.Errorf("zone link = %q, want [Elwynn Forest]", got)
		}
		if sec.Find("figure.record-map").Length() != 1 || sec.Find("circle[data-pin='1']").Length() != 1 {
			t.Errorf("NPC map figure or pin missing")
		}
		if !strings.Contains(sec.Find("figcaption").Text(), "1 pin for 2 verified zone points here (2 total)") {
			t.Errorf("NPC map clean count caption missing: %q", sec.Find("figcaption").Text())
		}
		if strings.Contains(raw, "world:polestar") || strings.Contains(raw, "Source layer") {
			t.Errorf("NPC page leaked layer strings")
		}
	})

	t.Run("quest with mapped and unmapped NPCs", func(t *testing.T) {
		fieldRows := []oracle2.FieldRow{
			wave2MapFieldRow("quest", "349", "title", `"The Peoples Militia"`),
			wave2MapFieldRow("quest", "349", "givers", `[{"id":234,"kind":"npc"}]`),
			wave2MapFieldRow("quest", "349", "finishers", `[{"id":266,"kind":"npc"},{"id":999,"kind":"npc"}]`),
		}
		names := map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "234"}: "Gryan Stoutmantle",
			{Kind: "npc", ID: "266"}: "Wiley the Black",
			{Kind: "npc", ID: "999"}: "Marcy Baker",
			{Kind: "zone", ID: "40"}: "Westfall",
		}
		stmts := append([]oracle2.StatementRow{}, zoneStmts...)
		stmts = append(stmts,
			wave2MapSpawnStmt("npc_spawn", "234", "world:questie", `[{"x":56.33,"y":47.52,"map":40}]`),
			wave2MapSpawnStmt("npc_spawn", "266", "world:questie", `[{"x":21.39,"y":45.35,"map":40}]`),
			wave2MapSpawnStmt("npc_spawn", "999", "world:polestar", `[{"x":-1000,"y":2000,"map":40}]`),
		)
		vm := wave2BuildDetailVM(t, "quest", "349", fieldRows, names, stmts)
		vm.ItemDiffBadge = &ItemDiffBadgeVM{
			ShowBadge: true, Differs: true, Label: "Changed", DetailLabel: "Differs from Classic",
			BadgeClass: "diff-verdict-badge", FieldsSummary: "level", FullFields: "level",
		}
		raw, doc := wave2RenderPage(t, vm)
		wave2AssertPageCleanAndAnchored(t, raw, doc)

		sec := doc.Find("section#quest-locations")
		if sec.Length() != 1 {
			t.Fatalf("quest-locations section count = %d, want 1", sec.Length())
		}
		if doc.Find("a[href='#quest-locations']").Length() == 0 {
			t.Errorf("quest-locations nav anchor missing when section renders")
		}
		if got := sec.Find("circle[data-pin='1']").Length(); got != 2 {
			t.Errorf("quest map pins = %d, want 2", got)
		}
		if sec.Find("svg a[href='/npcs/234']").Length() == 0 || sec.Find("svg a[href='/npcs/266']").Length() == 0 {
			t.Errorf("quest map pin /npcs/ links missing")
		}
		if sec.Find("a[href='/npcs/234']").Length() == 0 {
			t.Errorf("quest map caption /npcs/234 pin link missing")
		}
		if !strings.Contains(sec.Text(), "No verified map point for:") {
			t.Errorf("clean unplotted label 'No verified map point for:' missing: %q", sec.Text())
		}
		if sec.Find("a[href='/npcs/999']").Length() == 0 || sec.Find("svg a[href='/npcs/999']").Length() != 0 {
			t.Errorf("unmapped NPC 999 should be linked in text and never plotted as a pin")
		}
		if strings.Contains(raw, "Compared fields") || strings.Contains(raw, "world:") {
			t.Errorf("quest page leaked provenance chrome")
		}
	})

	t.Run("spell with partially mapped trainers", func(t *testing.T) {
		fieldRows := []oracle2.FieldRow{
			wave2MapFieldRow("spell", "10011", "name", `"Ice Lance"`),
			wave2MapFieldRow("spell", "10011", "description", `"Fires an icy lance."`),
		}
		names := map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "3047"}: "Archmage Shymm",
			{Kind: "npc", ID: "3048"}: "Lumak",
			{Kind: "zone", ID: "12"}:  "Elwynn Forest",
		}
		stmts := append([]oracle2.StatementRow{}, zoneStmts...)
		stmts = append(stmts,
			oracle2.StatementRow{
				Kind: "trainer_service", EntityID: "10011", Property: "trainers",
				ValueJSON: `[{"npc_id":3047,"level":10,"costs":{"1":500},"rank_text":"Apprentice"},{"npc_id":3048,"level":0,"costs":{},"rank_text":"Journeyman"}]`,
				Layer:     "world:eglink", TargetBuild: "1.60.1.71542",
			},
			wave2MapSpawnStmt("npc_spawn", "3047", "world:questie", `[{"x":22.76,"y":14.53,"map":12}]`),
			wave2MapSpawnStmt("npc_spawn", "3048", "world:polestar", `[{"x":-5000,"y":100,"map":12}]`),
		)
		vm := wave2BuildDetailVM(t, "spell", "10011", fieldRows, names, stmts)
		vm.ItemDiffBadge = &ItemDiffBadgeVM{
			ShowBadge: true, Differs: true, Label: "Changed", DetailLabel: "Differs from Classic",
			BadgeClass: "diff-verdict-badge", FieldsSummary: "power cost", FullFields: "power_cost",
		}
		raw, doc := wave2RenderPage(t, vm)
		wave2AssertPageCleanAndAnchored(t, raw, doc)

		tsec := doc.Find("section#spell-trainer-map")
		if tsec.Length() != 1 {
			t.Fatalf("spell-trainer-map section count = %d, want 1", tsec.Length())
		}
		if doc.Find("a[href='#spell-trainer-map']").Length() == 0 {
			t.Errorf("spell-trainer-map nav anchor missing when section renders")
		}
		if got := tsec.Find("circle[data-pin='1']").Length(); got != 1 {
			t.Errorf("trainer map pins = %d, want 1 (only positioned trainer 3047)", got)
		}
		if tsec.Find("a[href='/npcs/3047']").Length() == 0 {
			t.Errorf("trainer pin link /npcs/3047 missing")
		}
		if !strings.Contains(tsec.Text(), "1 of 2 trainers mapped on these maps") {
			t.Errorf("clean trainer map count caption missing: %q", tsec.Text())
		}
		if strings.Contains(tsec.Text(), "world:") || strings.Contains(strings.ToLower(tsec.Text()), "polestar") || strings.Contains(strings.ToLower(tsec.Text()), "questie") {
			t.Errorf("trainer map text leaked layer names: %q", tsec.Text())
		}
		// Trainers game-data table stays rendered with zone link and coords.
		trTable := doc.Find("section#spell-trainers table.trainers-table")
		if trTable.Length() == 0 || trTable.Find("a[href='/npcs/3047']").Length() == 0 {
			t.Errorf("Taught by trainer table rows/links missing")
		}
	})

	// Empty/0-positioned map builders also return clean captions without world: keys.
	emptyNames := map[oracle2.EntityRef]string{}
	zeroTr, err := buildSpellTrainerMap(context.Background(), "999999", emptyNames, nil, &wave2MapStmtQuerier{}, "1.60.1.71619")
	if err != nil || strings.Contains(zeroTr.Caption, "world:") {
		t.Errorf("empty trainer map caption leaked world: %q (err=%v)", zeroTr.Caption, err)
	}
	zeroSrc, err := buildItemSourceMap(context.Background(), "999999", emptyNames, nil, &wave2MapStmtQuerier{}, "1.60.1.71619")
	if err != nil || strings.Contains(zeroSrc.Caption, "world:") {
		t.Errorf("empty item source map caption leaked world: %q (err=%v)", zeroSrc.Caption, err)
	}
}
