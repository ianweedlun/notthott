package askengine

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// exFakeStore embeds *memStore for the frozen base Store method set and overrides
// only what Wave 1 needs, plus implements the optional excellenceQuerier
// secondary interface (proving pre-existing Store fakes remain source-compatible).
type exFakeStore struct {
	*memStore
	props          map[string]map[int64]map[string]fieldPropRow
	zones          map[string][]zoneLevelRow
	npcGivers      map[int64][]int64
	npcFinish      map[int64][]int64
	dungeonResp    *Response
	mapLocateResp  *Response
	batchCalls     int
	batchKindsSeen []string
	itemSourceResp *Response
}

func (s *exFakeStore) BatchEntityProps(_ context.Context, kind string, ids []int64, props []string) (map[int64]map[string]fieldPropRow, error) {
	s.batchCalls++
	s.batchKindsSeen = append(s.batchKindsSeen, kind)
	out := make(map[int64]map[string]fieldPropRow, len(ids))
	byKind := s.props[kind]
	for _, id := range ids {
		src := byKind[id]
		m := make(map[string]fieldPropRow)
		for _, p := range props {
			if row, ok := src[p]; ok {
				m[p] = row
			}
		}
		out[id] = m
	}
	return out, nil
}

func (s *exFakeStore) ExactNameEntityIDs(_ context.Context, kind, prop, name string) ([]int64, error) {
	var ids []int64
	for id, m := range s.props[kind] {
		if v, ok := m[prop]; ok {
			if st, ok := v.Value.(string); ok && strings.EqualFold(strings.TrimSpace(st), strings.TrimSpace(name)) {
				ids = append(ids, id)
			}
		}
	}
	return dedupeSortedIDs(ids), nil
}

func (s *exFakeStore) NPCQuestRefIDs(_ context.Context, npcID int64, property string) ([]int64, error) {
	if property == "givers" {
		return append([]int64(nil), s.npcGivers[npcID]...), nil
	}
	return append([]int64(nil), s.npcFinish[npcID]...), nil
}

func (s *exFakeStore) ZoneLevelRowsByName(_ context.Context, name string) ([]zoneLevelRow, error) {
	return append([]zoneLevelRow(nil), s.zones[strings.ToLower(name)]...), nil
}

func (s *exFakeStore) QueryDungeonLevel(_ context.Context, target string) (*Response, error) {
	if s.dungeonResp != nil {
		return s.dungeonResp, nil
	}
	return &Response{Status: "not_found", Intent: "dungeon.level", Reason: "dungeon_not_found"}, nil
}

func (s *exFakeStore) QueryMapLocate(_ context.Context, _ string) (*Response, error) {
	if s.mapLocateResp != nil {
		cp := *s.mapLocateResp
		return &cp, nil
	}
	return &Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"}, nil
}

func (s *exFakeStore) QueryItemSources(_ context.Context, item *RecordData) (*Response, error) {
	if s.itemSourceResp != nil {
		return s.itemSourceResp, nil
	}
	return nil, ErrLayerUnavailable
}

func newExFakeStore() *exFakeStore {
	recs := map[string]map[int64]*RecordData{
		"item": {}, "quest": {}, "npc": {}, "spell": {}, "faction": {}, "object": {},
	}
	return &exFakeStore{
		memStore: &memStore{build: "1.60.1.71619", records: recs},
		props: map[string]map[int64]map[string]fieldPropRow{
			"item": {}, "quest": {}, "npc": {}, "spell": {}, "faction": {},
		},
		zones:     map[string][]zoneLevelRow{},
		npcGivers: map[int64][]int64{},
		npcFinish: map[int64][]int64{},
	}
}

func (s *exFakeStore) putProp(kind string, id int64, prop string, val any, layer string) {
	if s.props[kind] == nil {
		s.props[kind] = map[int64]map[string]fieldPropRow{}
	}
	if s.props[kind][id] == nil {
		s.props[kind][id] = map[string]fieldPropRow{}
	}
	s.props[kind][id][prop] = fieldPropRow{Value: val, Layer: layer, Build: "1.60.1.71619"}
}

func (s *exFakeStore) putQuest(id int64, title string, fields map[string]any) {
	m := map[string]any{"title": title}
	for k, v := range fields {
		m[k] = v
	}
	s.records["quest"][id] = &RecordData{Kind: "quest", ID: id, Name: title, Fields: m, Layer: "world:questie", Build: "1.60.1.71619"}
	s.putProp("quest", id, "title", title, "world:questie")
	for k, v := range fields {
		s.putProp("quest", id, k, v, "world:questie")
	}
}

func TestW1ConversationalWrapperNormalization(t *testing.T) {
	cases := map[string]string{
		`"Tell me about Jitters' Growling Gut?"`: "Jitters' Growling Gut",
		`Show me Jitters' Growling Gut`:          "Jitters' Growling Gut",
		`Details on "Frostbolt"`:                 "Frostbolt",
		`Info on An Earnest Proposition?`:        "An Earnest Proposition",
	}
	for in, want := range cases {
		if got := nameFragment(in); got != want {
			t.Errorf("nameFragment(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestW1CrossKindExactQuestTitleFallback(t *testing.T) {
	s := newExFakeStore()
	s.putQuest(5, "Jitters' Growling Gut", map[string]any{
		"level": int64(20), "zone_name": "Duskwood", "objective_text": "Speak with Chef Grual.",
	})
	// Trap fuzzy/item search with nothing named Jitters in items.
	r := Ask(context.Background(), s, "Tell me about Jitters' Growling Gut", nil)
	if r.Status == "not_found" || r.Entity == nil || r.Entity.Kind != "quest" || r.Entity.ID != 5 || r.Entity.Href != "/quests/5" {
		t.Fatalf("expected quest 5 cross-kind answer, got status=%s intent=%s entity=%+v", r.Status, r.Intent, r.Entity)
	}
	m, _ := Headline(r)
	if !strings.Contains(m, "Jitters' Growling Gut") {
		t.Errorf("headline missing quest title: %q", m)
	}
	// Near-miss title must NOT match (honest not_found preserved).
	r2 := Ask(context.Background(), s, "Tell me about Jitters' Growling Gutt", nil)
	if r2.Status != "not_found" {
		t.Errorf("near-miss title should stay not_found, got %s intent=%s", r2.Status, r2.Intent)
	}
}

func TestW1QuestRewardsIntentGroupsCountsMoneyAndRep(t *testing.T) {
	s := newExFakeStore()
	s.putQuest(77, "Test Rewards Quest", map[string]any{
		"level": int64(40),
		"item_rewards": []any{
			map[string]any{"id": int64(101), "kind": "item", "count": nil},
			map[string]any{"id": int64(102), "kind": "choice", "count": float64(3)},
		},
		"money":              int64(6600),
		"reputation_rewards": []any{map[string]any{"faction": int64(72), "amount": float64(25)}},
	})
	s.props["item"][101] = map[string]fieldPropRow{"name": {Value: "Fixed Blade"}, "icon_id": {Value: int64(135846)}, "quality": {Value: int64(3)}}
	s.props["item"][102] = map[string]fieldPropRow{"name": {Value: "Choice Ring"}, "icon_id": {Value: int64(0)}, "quality": {Value: int64(2)}}
	s.props["faction"][72] = map[string]fieldPropRow{"name": {Value: "Stormwind"}}

	r := Ask(context.Background(), s, "What are the rewards for Test Rewards Quest?", nil)
	if r.Status != "answered" || r.Intent != "quest.rewards" {
		t.Fatalf("status=%s intent=%s, want answered/quest.rewards", r.Status, r.Intent)
	}
	m, b := Headline(r)
	if !strings.Contains(m, "Test Rewards Quest") || strings.Contains(b, "Discover") {
		t.Errorf("unexpected headline: %q / %q", m, b)
	}
	if r.View == nil || len(r.View.Rows) != 4 {
		t.Fatalf("expected 4 reward rows, got %+v", r.View)
	}
	var itemRows int
	for _, row := range r.View.Rows {
		if row["row_type"] == "item" {
			itemRows++
			if row["item_id"] == int64(101) && row["count"] != nil {
				t.Errorf("count:null item must preserve nil count, got %v", row["count"])
			}
			if row["item_id"] == int64(102) {
				if cnt, ok := exInt64(row["count"]); !ok || cnt != 3 {
					t.Errorf("choice count 3 not preserved: %T %v", row["count"], row["count"])
				}
			}
		}
	}
	if itemRows != 2 {
		t.Errorf("expected 2 item rows, got %d", itemRows)
	}
	if r.View.Kind != "dungeon_level" || r.View.Mode != "quest_rewards" {
		t.Errorf("view kind/mode mismatch: %s/%s", r.View.Kind, r.View.Mode)
	}
}

func TestW1QuestMoneyTurnInCostExactMatchW7A(t *testing.T) {
	s := newExFakeStore()
	s.putQuest(8905, "An Earnest Proposition", map[string]any{"money": int64(-200000), "level": int64(60)})
	s.putQuest(8906, "An Earnest Proposition", map[string]any{"money": int64(-200000), "level": int64(60)})
	s.putQuest(8907, "An Earnest Proposition", map[string]any{"money": int64(-200000), "level": int64(60)})

	r := Ask(context.Background(), s, "How much gold does An Earnest Proposition cost?", nil)
	if r.Status != "answered" || r.Intent != "quest.money" {
		t.Fatalf("status=%s intent=%s reason=%s, want answered/quest.money", r.Status, r.Intent, r.Reason)
	}
	m, b := Headline(r)
	if m != "Turn-in cost: 20 gold (200,000 copper)" {
		t.Fatalf("main = %q, want exact W7-A turn-in cost string", m)
	}
	if !strings.Contains(b, "An Earnest Proposition") {
		t.Errorf("body missing quest title: %q", b)
	}
	found8906 := false
	for _, row := range r.View.Rows {
		if row["href"] == "/quests/8906" {
			found8906 = true
		}
	}
	if !found8906 {
		t.Errorf("expected /quests/8906 href in view rows: %+v", r.View.Rows)
	}

	// Positive money quest asked as a cost must never be called a turn-in cost.
	s.putQuest(10, "The Scrimshank Redemption", map[string]any{"money": int64(6600)})
	r2 := Ask(context.Background(), s, "What does quest 10 cost?", nil)
	m2, _ := Headline(r2)
	if strings.Contains(m2, "Turn-in cost:") || !strings.Contains(m2, "No turn-in cost recorded") {
		t.Errorf("positive money mislabeled as cost: %q", m2)
	}

	// Money format port edge cases.
	if got := exQuestMoneyText(175); got != "Money reward: 1 silver, 75 copper" {
		t.Errorf("copper format = %q", got)
	}
	if got := exQuestMoneyText(0); got != "" {
		t.Errorf("zero money text = %q, want empty", got)
	}
}

func TestW1ZoneLevelFallbackPreservesDungeonSuccess(t *testing.T) {
	s := newExFakeStore()
	s.zones["westfall"] = []zoneLevelRow{{
		ID: 40, Name: "Westfall", Layer: "oracle:zone_levels", Build: "1.60.1.71619",
		LevelRange: map[string]any{"min": float64(9), "max": float64(18), "method": "anchor_forever"},
	}}
	r := Ask(context.Background(), s, "What level is Westfall?", nil)
	if r.Status != "answered" || r.Intent != "zone.level" || r.Reason != "" {
		t.Fatalf("got %s/%s/%s, want answered/zone.level/empty reason", r.Status, r.Intent, r.Reason)
	}
	m, b := Headline(r)
	if m != "Westfall: levels 9–18" || !strings.Contains(b, "Forever zone anchor") || !strings.Contains(b, "9-18") {
		t.Errorf("unexpected zone headline: %q / %q", m, b)
	}

	// Known zone with no level_range -> honest partial zone_level_not_recorded, never "No such dungeon".
	s.zones["instance zone"] = []zoneLevelRow{{ID: 16362, Name: "Instance Zone"}}
	r2 := Ask(context.Background(), s, "What level is Instance Zone?", nil)
	if r2.Status != "partial" || r2.Reason != "zone_level_not_recorded" {
		t.Fatalf("expected partial/zone_level_not_recorded, got %s/%s", r2.Status, r2.Reason)
	}
	m2, _ := Headline(r2)
	if strings.Contains(m2, "No such dungeon") {
		t.Errorf("known zone got dungeon miss text: %q", m2)
	}

	// Dungeon hit preserved untouched.
	s.dungeonResp = &Response{Status: "answered", Intent: "dungeon.level", Entity: &Entity{Kind: "dungeon", ID: 36, Name: "Deadmines"}, Fields: map[string]any{"min_level": 17, "max_level_suggestion": 26}}
	r3 := Ask(context.Background(), s, "What level is Deadmines?", nil)
	if r3.Intent != "dungeon.level" || r3.Status != "answered" {
		t.Errorf("dungeon success was overwritten: %+v", r3)
	}
}

func TestW1NPCQuestsGivenMatchesW7ASourceAndHandlesZero(t *testing.T) {
	s := newExFakeStore()
	s.records["npc"][197] = &RecordData{Kind: "npc", ID: 197, Name: "Marshal McBride", Fields: map[string]any{"name": "Marshal McBride"}}
	s.putProp("npc", 197, "name", "Marshal McBride", "world:questie")
	s.npcGivers[197] = []int64{223, 173, 221, 222} // unsorted on purpose; engine dedupes+sorts
	s.npcFinish[197] = []int64{173, 221, 222}
	for i, id := range []int64{173, 221, 222, 223} {
		s.props["quest"][id] = map[string]fieldPropRow{
			"title": {Value: fmt.Sprintf("Quest Title %d", id)},
			"level": {Value: int64(2 + i)},
		}
	}
	r := Ask(context.Background(), s, "What quests does Marshal McBride give?", nil)
	if r.Status != "answered" || r.Intent != "npc.quests_given" || r.Entity == nil || r.Entity.ID != 197 {
		t.Fatalf("unexpected response: %+v", r)
	}
	m, _ := Headline(r)
	if m != "Marshal McBride gives 4 quests" {
		t.Errorf("main = %q", m)
	}
	var firstQID int64
	if len(r.View.Rows) > 0 {
		firstQID, _ = r.View.Rows[0]["quest_id"].(int64)
	}
	if firstQID != 173 {
		t.Errorf("given quest rows should be sorted ascending by ID, first=%d", firstQID)
	}

	// NPC exists with zero given quests -> NOT quest_not_found.
	s.records["npc"][999] = &RecordData{Kind: "npc", ID: 999, Name: "No Quest NPC", Fields: map[string]any{"name": "No Quest NPC"}}
	s.putProp("npc", 999, "name", "No Quest NPC", "world:questie")
	r0 := Ask(context.Background(), s, "Quests given by No Quest NPC", nil)
	if r0.Reason == "quest_not_found" || r0.Status == "not_found" {
		t.Fatalf("zero-quest NPC returned miss: %+v", r0)
	}
	m0, _ := Headline(r0)
	if !strings.Contains(m0, "No quests given recorded for No Quest NPC") {
		t.Errorf("zero-quest main = %q", m0)
	}

	// Unknown NPC -> npc_not_found, not quest_not_found.
	rBad := Ask(context.Background(), s, "What quests does Zznonexistent give?", nil)
	if rBad.Reason == "quest_not_found" || rBad.Reason == "item_not_found" {
		t.Errorf("wrong miss reason for unknown NPC: %q", rBad.Reason)
	}
}

func TestW1FrostboltRankAwareSingleBatchQuery(t *testing.T) {
	s := newExFakeStore()
	// Build >1 exact-name variants plus variant so widened branch runs.
	for i, spec := range []struct {
		id     int64
		name   string
		sub    string
		cost   string
		iconID int64
	}{
		{10179, "Frostbolt", "Rank 8", "195 Mana", 135846},
		{116, "Frostbolt", "Rank 1", "25 Mana", 135846},
		{205, "Frostbolt", "Rank 2", "35 Mana", 135846},
		{9999, "Improved Frostbolt", "", "0 Mana", 135846},
		{200, "Frostbolt DEPRECATED", "Rank 1", "10 Mana", 0},
	} {
		_ = i
		s.records["spell"][spec.id] = &RecordData{Kind: "spell", ID: spec.id, Name: spec.name, Fields: map[string]any{"name": spec.name, "subtext": spec.sub, "power_cost": spec.cost}}
		s.putProp("spell", spec.id, "subtext", spec.sub, "client")
		s.putProp("spell", spec.id, "power_cost", spec.cost, "client")
		s.putProp("spell", spec.id, "icon_id", spec.iconID, "client")
	}
	s.batchCalls = 0
	r := Ask(context.Background(), s, "What is the mana cost of Frostbolt?", nil)
	if r.Status != "ambiguous" || r.Intent != "spell.fact" {
		t.Fatalf("status=%s intent=%s, want ambiguous/spell.fact", r.Status, r.Intent)
	}
	if len(r.Candidates) == 0 || r.Candidates[0].ID != 116 {
		t.Fatalf("first candidate must be Rank 1 spell 116, got %+v", r.Candidates)
	}
	c0 := r.Candidates[0]
	if c0.Subtext != "Rank 1" || c0.PowerCost != "25 Mana" || c0.IconID == nil || *c0.IconID != 135846 {
		t.Errorf("candidate[0] enrichment wrong: %+v", c0)
	}
	if !isDeprecatedName(r.Candidates[len(r.Candidates)-1].Name) {
		t.Errorf("DEPRECATED candidate must sort last: %+v", r.Candidates[len(r.Candidates)-1])
	}
	if s.batchCalls != 1 {
		t.Errorf("expected exactly ONE batch metadata query for candidates, got %d", s.batchCalls)
	}
	m, b := Headline(r)
	if !strings.Contains(m, "possible matches") || !strings.Contains(m, "Rank 1") || !strings.Contains(m, "25 Mana") {
		t.Errorf("headline main missing informative rank-1 info: %q", m)
	}
	if b == "" || b == "Ambiguous name; see candidates." {
		t.Errorf("body not informative: %q", b)
	}
}

func TestW1SpellOverview21992NoDollarMainAndLocatePinFallback(t *testing.T) {
	s := newExFakeStore()
	s.records["spell"][21992] = &RecordData{
		Kind: "spell", ID: 21992, Name: "Thunderfury",
		Fields: map[string]any{"name": "Thunderfury", "description": "Blasts your enemy with lightning, dealing $s2 Nature damage"},
	}
	r := Ask(context.Background(), s, "What is spell 21992?", nil)
	m, _ := Headline(r)
	if r.Status != "answered" || strings.Contains(m, "$") {
		t.Fatalf("expected clean non-$ main for spell 21992, got status=%s main=%q", r.Status, m)
	}
	// What does spell X do? stays spell.fact (frozen CSV / contract path).
	rDo := Ask(context.Background(), s, "What does spell 21992 do?", nil)
	if rDo.Intent != "spell.fact" {
		t.Errorf("what-does query intent changed: %s", rDo.Intent)
	}

	// Locate pin miss on existing NPC -> partial with NPC link.
	s.mapLocateResp = &Response{
		Status: "not_found", Intent: "map_locate", Reason: "map_zone_not_found",
		Entity: &Entity{Kind: "npc", ID: 1252, Name: "Senir Whitebeard", Href: "/npcs/1252"},
		Fields: map[string]any{"withheld_note": "1 world-yard source point withheld"},
	}
	rMap := Ask(context.Background(), s, "Where is Senir Whitebeard?", nil)
	if rMap.Status != "partial" || rMap.Reason != "map_pin_not_held" || rMap.Entity == nil || rMap.Entity.Href != "/npcs/1252" {
		t.Fatalf("locate pin fallback wrong: %+v", rMap)
	}
	mMap, bMap := Headline(rMap)
	if !strings.Contains(mMap, "Senir Whitebeard") || !strings.Contains(bMap, "no projected map pin") {
		t.Errorf("locate partial headline: %q / %q", mMap, bMap)
	}
}
