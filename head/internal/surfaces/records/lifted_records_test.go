package records_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

func liftedServeDetail(t *testing.T, q *questChainFixtureQuerier, path string) (int, *goquery.Document, string) {
	t.Helper()
	base := platform.NewRouter(nil, records.Routes())
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base.ServeHTTP(w, r.WithContext(records.WithQuerier(r.Context(), q)))
	})
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	body := rec.Body.String()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	return rec.Code, doc, body
}

// htmlOutsideDetailsText returns visible text + markup with every <details>
// subtree removed, for raw-tag leakage checks.
func htmlOutsideDetails(t *testing.T, body string) string {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}
	doc.Find("details").Remove()
	out, err := doc.Html()
	if err != nil {
		t.Fatalf("render clone: %v", err)
	}
	return out
}

func TestLiftedItemSpellEffectsPopulated(t *testing.T) {
	prov := map[string][]oracle2.FieldRow{}
	prov["item/99901"] = []oracle2.FieldRow{
		{Kind: "item", EntityID: "99901", Property: "name", ValueJSON: `"Test Charm"`, Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "item", EntityID: "99901", Property: "quality", ValueJSON: `"3"`, Layer: "client", TargetBuild: "1.60.1.71619"},
	}
	triggerStmt := func(spellVal, layer, source string) oracle2.StatementRow {
		return oracle2.StatementRow{Kind: "item", EntityID: "99901", Property: "spell_trigger", ValueJSON: spellVal, Layer: layer, Source: source, TargetBuild: "1.60.1.71619"}
	}
	q := &questChainFixtureQuerier{
		rows:  prov,
		names: map[oracle2.EntityRef]string{},
		stmts: []oracle2.StatementRow{
			triggerStmt(`{"spell_id":12345,"trigger_type":0,"trigger_label":"Use","cooldown_ms":30000}`, "client:item-spell-trigger", "client:ItemXItemEffect+ItemEffect"),
			// duplicate (spell_id, trigger_type) with larger cooldown must dedupe away
			triggerStmt(`{"spell_id":12345,"trigger_type":0,"trigger_label":"Use","cooldown_ms":60000}`, "client:item-spell-trigger", "client:ItemXItemEffect+ItemEffect"),
			triggerStmt(`{"spell_id":23456,"trigger_type":1,"trigger_label":"Equip","cooldown_ms":0}`, "client:item-spell-trigger", "client:ItemXItemEffect+ItemEffect"),
			// string numbers must be accepted gracefully
			triggerStmt(`{"spell_id":"34567","trigger_type":"2","trigger_label":"Chance on hit","cooldown_ms":"120000"}`, "client:item-spell-trigger", "client:ItemXItemEffect+ItemEffect"),
			{Kind: "spell", EntityID: "12345", Property: "name", ValueJSON: `"Fireball Test"`},
			{Kind: "spell", EntityID: "12345", Property: "description", ValueJSON: `"|cffFF0000Burns the target|r for damage."`},
			{Kind: "spell", EntityID: "12345", Property: "icon_id", ValueJSON: `"136235"`},
			{Kind: "spell", EntityID: "23456", Property: "name", ValueJSON: `"Equip Aura"`},
			{Kind: "spell", EntityID: "34567", Property: "name", ValueJSON: `"Proc Blast"`},
		},
	}
	code, doc, body := liftedServeDetail(t, q, "/items/99901")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", code, body[:min(500, len(body))])
	}
	sec := doc.Find(`section[data-section="item-effects"]`)
	if sec.Length() != 1 {
		t.Fatalf("item-effects section count = %d, want 1", sec.Length())
	}
	text := sec.Text()
	for _, want := range []string{"Effects", "Use:", "Equip:", "Chance on hit:", "[Fireball Test]", "[Equip Aura]", "[Proc Blast]", "30s cooldown", "2m cooldown", "Burns the target for damage"} {
		if !strings.Contains(text, want) {
			t.Errorf("effects section missing %q; text=%q", want, strings.TrimSpace(text))
		}
	}
	if strings.Contains(text, "60s cooldown") {
		t.Errorf("duplicate cooldown survived dedupe: %q", text)
	}
	// Deterministic order: Use before Equip before Chance on hit.
	iu, ie, ic := strings.Index(text, "Use:"), strings.Index(text, "Equip:"), strings.Index(text, "Chance on hit:")
	if !(iu >= 0 && iu < ie && ie < ic) {
		t.Errorf("trigger order wrong: Use=%d Equip=%d Chance=%d", iu, ie, ic)
	}
	// Spell links carry data-notthott spell hooks; exactly 3 deduped links.
	links := sec.Find(`a[href^="/spells/"]`)
	if links.Length() != 3 {
		t.Fatalf("spell effect links = %d, want 3 (deduped)", links.Length())
	}
	links.Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		id := strings.TrimPrefix(href, "/spells/")
		if got := s.AttrOr("data-notthott", ""); got != "spell:"+id {
			t.Errorf("link %s data-notthott = %q, want spell:%s", href, got, id)
		}
	})
	if strings.Contains(body, "|cff") {
		// Raw color escapes may only survive inside provenance drawers; the
		// cleaned description must not leak them visibly. The raw template is
		// not part of this section's provenance (only source/layer/ids), so
		// the whole page should be free of it.
		t.Errorf("raw |cff escape leaked into page")
	}
	outside := htmlOutsideDetails(t, body)
	for _, raw := range []string{"client:item-spell-trigger", "spell_trigger", "client:ItemXItemEffect"} {
		if strings.Contains(outside, raw) {
			t.Errorf("raw %q leaked outside collapsed details", raw)
		}
		// Clean single-winner UI: raw layer tags are not rendered anywhere.
		if strings.Contains(body, raw) {
			t.Errorf("raw %q still rendered in page HTML", raw)
		}
	}
	if n := sec.Find("details.prov-drawer, details.record-section-prov").Length(); n != 0 {
		t.Errorf("item-effects section rendered provenance chrome (%d nodes)", n)
	}
}

func TestLiftedItemSpellEffectsEmptyRendersNothing(t *testing.T) {
	q := &questChainFixtureQuerier{
		rows: map[string][]oracle2.FieldRow{
			"item/99902": {
				{Kind: "item", EntityID: "99902", Property: "name", ValueJSON: `"Plain Rock"`, Layer: "client", TargetBuild: "1.60.1.71619"},
			},
		},
		names: map[oracle2.EntityRef]string{},
		stmts: []oracle2.StatementRow{
			{Kind: "item", EntityID: "99902", Property: "name", ValueJSON: `"Plain Rock"`},
		},
	}
	code, doc, body := liftedServeDetail(t, q, "/items/99902")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if n := doc.Find(`section[data-section="item-effects"]`).Length(); n != 0 {
		t.Errorf("item-effects section present with no spell_trigger rows (count=%d)", n)
	}
	if strings.Contains(body, "item-effects") {
		t.Errorf("empty spell_trigger fixture leaked item-effects markup")
	}
}

func TestLiftedNPCInteriorPointsPopulated(t *testing.T) {
	q := &questChainFixtureQuerier{
		rows: map[string][]oracle2.FieldRow{
			"npc/6399": {
				{Kind: "npc", EntityID: "6399", Property: "name", ValueJSON: `"Interior Boss"`, Layer: "world:questie", TargetBuild: "1.60.1.71619"},
				{Kind: "npc", EntityID: "6399", Property: "zone", ValueJSON: `"12"`, Layer: "world:questie", TargetBuild: "1.60.1.71619"},
			},
		},
		names: map[oracle2.EntityRef]string{
			{Kind: "npc", ID: "6399"}:   "Interior Boss",
			{Kind: "zone", ID: "12"}:    "Elwynn Forest",
			{Kind: "dungeon", ID: "36"}: "Deadmines",
			{Kind: "dungeon", ID: "34"}: "Stockade",
		},
		stmts: []oracle2.StatementRow{
			{Kind: "zone", EntityID: "12", Property: "name", ValueJSON: `"Elwynn Forest"`},
			{Kind: "npc_spawn", EntityID: "6399", Property: "points", ValueJSON: `[{"x":10,"y":20,"map":12}]`, Layer: "world:questie"},
			{Kind: "npc_spawn", EntityID: "6399", Property: "interior_points", ValueJSON: `[{"map_id":36,"area_id":1581,"floor_index":1,"u_pct":10,"v_pct":20,"x":1,"y":2,"z":3},{"map_id":36,"area_id":1581,"floor_index":2,"u_pct":11,"v_pct":21,"x":1,"y":2,"z":4},{"map_id":34,"area_id":2104,"floor_index":0,"u_pct":5,"v_pct":6,"x":0,"y":0,"z":0}]`, Layer: "world:cmangos", Source: "world:cmangos creature_1_12_1"},
			{Kind: "dungeon", EntityID: "36", Property: "name", ValueJSON: `"Deadmines"`},
			{Kind: "dungeon", EntityID: "34", Property: "name", ValueJSON: `"Stockade"`},
		},
	}
	code, doc, body := liftedServeDetail(t, q, "/npcs/6399")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", code, body[:min(500, len(body))])
	}
	if doc.Find("#npc-locations").Length() != 1 {
		t.Fatalf("npc-locations element missing or duplicated")
	}
	loc := doc.Find(`section[data-section="locations"]`)
	if loc.Length() != 1 {
		t.Fatalf("locations section count = %d", loc.Length())
	}
	if n := loc.Find("table.locations-table tbody tr").Length(); n != 1 {
		t.Errorf("legacy location rows = %d, want 1 preserved", n)
	}
	block := loc.Find(`[data-npc-interior="1"]`)
	if block.Length() != 1 {
		t.Fatalf("interior block count = %d, want 1", block.Length())
	}
	btext := block.Text()
	if !strings.Contains(btext, "Dungeon interiors:") || !strings.Contains(btext, "Interior map pins shown on the dungeon page.") {
		t.Errorf("interior block text missing labels: %q", strings.TrimSpace(btext))
	}
	// Sorted by map_id: Stockade (34) before Deadmines (36), distinct maps only.
	links := block.Find(`a[href^="/dungeons/"]`)
	if links.Length() != 2 {
		t.Fatalf("dungeon links = %d, want 2 distinct maps", links.Length())
	}
	wantHrefs := []string{"/dungeons/34", "/dungeons/36"}
	wantNames := []string{"[Stockade]", "[Deadmines]"}
	links.EachWithBreak(func(i int, s *goquery.Selection) bool {
		href, _ := s.Attr("href")
		if href != wantHrefs[i] {
			t.Errorf("link %d href = %q, want %q", i, href, wantHrefs[i])
		}
		if strings.TrimSpace(s.Text()) != wantNames[i] {
			t.Errorf("link %d text = %q, want %q", i, strings.TrimSpace(s.Text()), wantNames[i])
		}
		if _, has := s.Attr("data-notthott"); has {
			t.Errorf("dungeon link %s must not carry data-notthott", href)
		}
		return true
	})
	outside := htmlOutsideDetails(t, body)
	if strings.Contains(outside, "world:cmangos") {
		t.Errorf("raw world:cmangos leaked outside <details>")
	}
	if !strings.Contains(body, "world:cmangos") {
		t.Errorf("interior provenance missing raw source inside <details>")
	}
}

func TestLiftedNPCInteriorAbsentKeepsLegacyEmptyState(t *testing.T) {
	q := &questChainFixtureQuerier{
		rows: map[string][]oracle2.FieldRow{
			"npc/6400": {
				{Kind: "npc", EntityID: "6400", Property: "name", ValueJSON: `"Surface NPC"`, Layer: "world:questie", TargetBuild: "1.60.1.71619"},
			},
		},
		names: map[oracle2.EntityRef]string{{Kind: "npc", ID: "6400"}: "Surface NPC"},
		stmts: []oracle2.StatementRow{
			{Kind: "npc", EntityID: "6400", Property: "name", ValueJSON: `"Surface NPC"`},
		},
	}
	code, doc, body := liftedServeDetail(t, q, "/npcs/6400")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if doc.Find("section[data-section=\"locations\"]").Length() != 0 || doc.Find("#npc-locations").Length() != 0 {
		t.Errorf("empty locations section must not render without verified points, vendor link or interior_points")
	}
	if strings.Contains(body, "No verified") || strings.Contains(body, "world:questie") || strings.Contains(body, "<summary>Locations</summary>") {
		t.Errorf("empty locations provenance note/drawer still rendered")
	}
	if !strings.Contains(body, "Surface NPC") {
		t.Errorf("NPC hero/name missing when empty Locations section omitted")
	}
	if strings.Contains(body, "Dungeon interiors:") || strings.Contains(body, "data-npc-interior") {
		t.Errorf("interior markup rendered without interior_points rows")
	}
}

func liftedQuestFixture(mainID string, relations string, titles map[string]string) *questChainFixtureQuerier {
	stmts := []oracle2.StatementRow{
		{Kind: "quest_relation", EntityID: mainID, Property: "relations", ValueJSON: relations, Layer: "world:questie"},
	}
	for id, title := range titles {
		stmts = append(stmts, oracle2.StatementRow{Kind: "quest", EntityID: id, Property: "title", ValueJSON: `"` + title + `"`, Layer: "world:questie"})
	}
	return &questChainFixtureQuerier{
		rows: map[string][]oracle2.FieldRow{
			"quest/" + mainID: {
				{Kind: "quest", EntityID: mainID, Property: "title", ValueJSON: `"Main Quest"`, Layer: "world:questie", TargetBuild: "1.60.1.71619"},
			},
		},
		names: map[oracle2.EntityRef]string{},
		stmts: stmts,
	}
}

func TestLiftedOneOfPrereqGroupingSameName(t *testing.T) {
	q := liftedQuestFixture("1521",
		`[{"relation_type":"pre_quest_single","related_quest_id":1517},{"relation_type":"pre_quest_single","related_quest_id":1520},{"relation_type":"pre_quest_single","related_quest_id":92467},{"relation_type":"pre_quest_single","related_quest_id":94374},{"relation_type":"next_in_chain","related_quest_id":1522}]`,
		map[string]string{"1517": "Call of Earth", "1520": "Call of Earth", "92467": "Call of Earth", "94374": "Call of Earth", "1522": "Following Quest"})
	code, doc, body := liftedServeDetail(t, q, "/quests/1521")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", code, body[:min(500, len(body))])
	}
	if n := strings.Count(body, "Complete one of these alternate prerequisites:"); n != 1 {
		t.Fatalf("one-of label count = %d, want exactly 1", n)
	}
	chain := doc.Find(`section[data-section="quest-chain"]`)
	if chain.Length() != 1 {
		t.Fatalf("quest-chain section count = %d", chain.Length())
	}
	for _, id := range []string{"1517", "1520", "92467", "94374"} {
		if chain.Find(`a[href="/quests/`+id+`"]`).Length() == 0 {
			t.Errorf("variant link /quests/%s missing from chain section", id)
		}
	}
	if chain.Find(`a[href="/quests/1522"]`).Length() == 0 {
		t.Errorf("next_in_chain link missing")
	}
	// Grouped variants live under the one-of container, not as loose rows.
	oneof := chain.Find(`[data-chain-oneof="Call of Earth"]`)
	if oneof.Length() != 1 {
		t.Fatalf("one-of group container count = %d, want 1", oneof.Length())
	}
	if n := oneof.Find(`a[href^="/quests/"]`).Length(); n != 4 {
		t.Errorf("one-of group links = %d, want 4", n)
	}
	if !strings.Contains(oneof.Text(), "Complete one of these alternate prerequisites:") {
		t.Errorf("one-of group missing label")
	}
}

func TestLiftedOneOfPrereqUniqueNamesKeepLegacyLayout(t *testing.T) {
	q := liftedQuestFixture("2000",
		`[{"relation_type":"pre_quest_single","related_quest_id":3001},{"relation_type":"pre_quest_single","related_quest_id":3002}]`,
		map[string]string{"3001": "Alpha Quest", "3002": "Beta Quest"})
	code, doc, body := liftedServeDetail(t, q, "/quests/2000")
	if code != http.StatusOK {
		t.Fatalf("status = %d, want 200", code)
	}
	if strings.Contains(body, "Complete one of these alternate prerequisites:") {
		t.Errorf("unique-name prereqs must keep legacy layout (no one-of label)")
	}
	if !strings.Contains(body, "Previous / prerequisite quests") {
		t.Errorf("legacy previous-group label missing")
	}
	chain := doc.Find(`section[data-section="quest-chain"]`)
	if chain.Find(`a[href="/quests/3001"]`).Length() == 0 || chain.Find(`a[href="/quests/3002"]`).Length() == 0 {
		t.Errorf("unique prereq links missing from legacy group")
	}
}
