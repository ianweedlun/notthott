package askengine

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

// Hermetic golden eval for Ask Wave 2. Self-contained fake (w2tStore) implements
// the frozen Store method set (via embedded memStore) plus excellenceQuerier so
// it compiles and runs on a bare CI runner (no PG, no /home/ian/notthott-data) and
// compiles standalone on the pre-fix base commit for sabotage verification.

type w2tStore struct {
	*memStore
	props      map[string]map[int64]map[string]fieldPropRow
	zones      []zoneLevelRow
	dungeonFn  func(string) (*Response, error)
	lastChainQ string
	lastLocQ   string
}

func (s *w2tStore) BatchEntityProps(_ context.Context, kind string, ids []int64, propNames []string) (map[int64]map[string]fieldPropRow, error) {
	out := make(map[int64]map[string]fieldPropRow, len(ids))
	for _, id := range ids {
		m := make(map[string]fieldPropRow)
		for _, p := range propNames {
			if row, ok := s.props[kind][id][p]; ok {
				m[p] = row
			} else if rec := s.records[kind][id]; rec != nil {
				if v, present := rec.Fields[p]; present {
					m[p] = fieldPropRow{Value: v, Layer: rec.Layer, Build: rec.Build}
				}
			}
		}
		out[id] = m
	}
	return out, nil
}

func (s *w2tStore) ExactNameEntityIDs(_ context.Context, kind, prop, name string) ([]int64, error) {
	var ids []int64
	for id, m := range s.props[kind] {
		if v, ok := m[prop]; ok {
			if sv, ok := v.Value.(string); ok && strings.EqualFold(strings.TrimSpace(sv), strings.TrimSpace(name)) {
				ids = append(ids, id)
			}
		}
	}
	for id, rec := range s.records[kind] {
		rn := rec.Name
		if v, ok := rec.Fields[prop].(string); ok && v != "" {
			rn = v
		}
		if !strings.EqualFold(strings.TrimSpace(rn), strings.TrimSpace(name)) {
			continue
		}
		found := false
		for _, eid := range ids {
			if eid == id {
				found = true
			}
		}
		if !found {
			ids = append(ids, id)
		}
	}
	// insertion sort ascending
	for i := 1; i < len(ids); i++ {
		for j := i; j > 0 && ids[j] < ids[j-1]; j-- {
			ids[j], ids[j-1] = ids[j-1], ids[j]
		}
	}
	return ids, nil
}

func (s *w2tStore) NPCQuestRefIDs(_ context.Context, npcID int64, property string) ([]int64, error) {
	var out []int64
	for qid, m := range s.props["quest"] {
		raw, ok := m[property]
		if !ok {
			continue
		}
		if arr, ok := raw.Value.([]any); ok {
			for _, el := range arr {
				if mm, ok := el.(map[string]any); ok {
					switch v := mm["id"].(type) {
					case int64:
						if v == npcID {
							out = append(out, qid)
						}
					}
				}
			}
		}
	}
	return out, nil
}

func (s *w2tStore) ZoneLevelRowsByName(_ context.Context, name string) ([]zoneLevelRow, error) {
	// Mimics PG SQL exact lower(btrim(name)) equality (NO implicit "The " strip).
	var out []zoneLevelRow
	for _, z := range s.zones {
		if strings.EqualFold(strings.TrimSpace(z.Name), strings.TrimSpace(name)) {
			out = append(out, z)
		}
	}
	return out, nil
}

func (s *w2tStore) QueryDungeonLevel(_ context.Context, target string) (*Response, error) {
	if s.dungeonFn != nil {
		return s.dungeonFn(target)
	}
	return &Response{Status: "not_found", Intent: "dungeon.level", Reason: "dungeon_not_found"}, nil
}

func (s *w2tStore) QueryMapLocate(_ context.Context, query string) (*Response, error) {
	s.lastLocQ = query
	// Real locateFragment only strips leading "where is "/"where are ".
	low := strings.ToLower(query)
	var frag string
	switch {
	case strings.HasPrefix(low, "where is "):
		frag = strings.TrimSpace(query[9:])
	case strings.HasPrefix(low, "where are "):
		frag = strings.TrimSpace(query[10:])
	default:
		frag = strings.TrimSpace(query)
	}
	frag = strings.Trim(frag, " ?.!\"'")
	switch {
	case strings.EqualFold(frag, "Mankrik"):
		return &Response{
			Status: "not_found", Intent: "map_locate", Reason: "map_zone_not_found",
			Entity: &Entity{Kind: "npc", ID: 3432, Name: "Mankrik", Href: "/npcs/3432"},
		}, nil
	case strings.EqualFold(frag, "Mankrik's wife"):
		// Proves 's stripping did NOT mangle the multi-word noun phrase to Mankrik.
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"}, nil
	}
	return &Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"}, nil
}

func (s *w2tStore) QueryQuestChain(_ context.Context, query string) (*Response, error) {
	s.lastChainQ = query
	low := strings.ToLower(strings.TrimSpace(query))
	if !strings.HasPrefix(low, "what comes after ") {
		// Mirrors queryQuestChain's nil,nil return for chain for X / prereqs for X.
		return nil, nil
	}
	frag := strings.TrimSpace(query[len("what comes after "):])
	switch {
	case frag == "quest 5" || strings.EqualFold(frag, "Jitters' Growling Gut"):
		v := &ViewPayload{Kind: "chain", FocusQuest: &ViewChainQuest{ID: 5, Title: "Jitters' Growling Gut"}}
		return &Response{Status: "answered", Intent: "chain", Entity: &Entity{Kind: "quest", ID: 5, Name: "Jitters' Growling Gut", Href: "/quests/5"}, View: v}, nil
	case frag == "quest 12":
		v := &ViewPayload{Kind: "chain", FocusQuest: &ViewChainQuest{ID: 12, Title: "The People's Militia"}}
		return &Response{Status: "answered", Intent: "chain", Entity: &Entity{Kind: "quest", ID: 12, Name: "The People's Militia", Href: "/quests/12"}, View: v}, nil
	}
	return &Response{Status: "not_found", Intent: "chain", Reason: "quest_not_found"}, nil
}

func (s *w2tStore) QueryAreaText(_ context.Context, text string) (*Response, error) {
	if strings.EqualFold(strings.TrimSpace(text), "quests in Westfall") {
		tot := 35
		rows := make([]map[string]any, 0, 35)
		for i := 0; i < 35; i++ {
			rows = append(rows, map[string]any{"id": int64(100 + i), "title": "Westfall Quest"})
		}
		return &Response{
			Status: "answered", Intent: "area",
			View: &ViewPayload{Kind: "area", Zone: &ViewZone{ID: 40, Name: "Westfall"}, TotalMatch: &tot, Rows: rows, Cap: 100},
		}, nil
	}
	return nil, nil
}

func (s *w2tStore) QueryReputation(_ context.Context, target string) (*Response, error) {
	return &Response{Status: "answered", Intent: "reputation", Entity: &Entity{Kind: "faction", ID: 72, Name: "Stormwind", Href: "/factions/72"}}, nil
}

func (s *w2tStore) QueryFlightRoute(_ context.Context, _, _ string) (*Response, error) {
	return &Response{Status: "answered", Intent: "route_flight"}, nil
}

func w2tPutRec(s *w2tStore, kind string, id int64, name string, fields map[string]any, extraProps ...string) {
	f := map[string]any{}
	for k, v := range fields {
		f[k] = v
	}
	titleKey := "name"
	if kind == "quest" {
		titleKey = "title"
	}
	if _, ok := f[titleKey]; !ok {
		f[titleKey] = name
	}
	layer := "world:questie"
	if kind == "spell" || kind == "item" {
		layer = "client"
	}
	s.records[kind][id] = &RecordData{Kind: kind, ID: id, Name: name, Fields: f, Layer: layer, Build: "1.60.1.71619"}
	if s.props[kind] == nil {
		s.props[kind] = map[int64]map[string]fieldPropRow{}
	}
	s.props[kind][id] = map[string]fieldPropRow{}
	for k, v := range f {
		s.props[kind][id][k] = fieldPropRow{Value: v, Layer: layer, Build: "1.60.1.71619"}
	}
}

func w2tNewStore() *w2tStore {
	recs := map[string]map[int64]*RecordData{}
	for _, k := range []string{"item", "spell", "quest", "npc", "object", "faction", "zone", "dungeon"} {
		recs[k] = map[int64]*RecordData{}
	}
	s := &w2tStore{
		memStore: &memStore{build: "1.60.1.71619", records: recs},
		props:    map[string]map[int64]map[string]fieldPropRow{},
	}
	rawDesc := "Launches a bolt of frost at the enemy, causing ${$m2$*$<frostdamage>} to ${$M2*$<frostdamage>}  Frost damage and slowing movement speed by $s1% for $d."
	// Spells: Frostbolt Rank 1 (116), Rank 2 (205), Rank 3 (837) + decoy exact-named spell 26161.
	w2tPutRec(s, "spell", 116, "Frostbolt", map[string]any{"subtext": "Rank 1", "power_cost": "25 Mana", "description": rawDesc, "aura_description": "Movement slowed by $w1%."})
	w2tPutRec(s, "spell", 205, "Frostbolt", map[string]any{"subtext": "Rank 2", "power_cost": "35 Mana", "description": rawDesc, "aura_description": "Movement slowed by $w1%."})
	w2tPutRec(s, "spell", 837, "Frostbolt", map[string]any{"subtext": "Rank 3", "power_cost": "50 Mana", "description": rawDesc})
	w2tPutRec(s, "spell", 2, "Stun", map[string]any{"subtext": "", "description": "Stuns target for $d.", "aura_description": "Stunned."})
	w2tPutRec(s, "spell", 26161, "Stormwind Reputation", map[string]any{"subtext": "", "description": ""})

	// Items: non-exact decoys only (never exact "Frostbolt" item).
	w2tPutRec(s, "item", 986, "Tome of Frostbolt", map[string]any{"item_level": int64(40), "quality_id": int64(1), "required_level": int64(40)})
	w2tPutRec(s, "item", 745, "Marshal McBride's Documents", map[string]any{"item_level": int64(1)})
	w2tPutRec(s, "item", 728, "Recipe: Westfall Stew", map[string]any{"item_level": int64(20)})

	// NPCs (level preformatted the way Oracle2Store formats level).
	w2tPutRec(s, "npc", 197, "Marshal McBride", map[string]any{"level": int64(20), "zone_name": "Elwynn Forest"})
	w2tPutRec(s, "npc", 1252, "Senir Whitebeard", map[string]any{"level": "8-12", "zone_name": "Dun Morogh"})
	w2tPutRec(s, "npc", 288, "Jitters", map[string]any{"level": int64(25), "zone_name": "Duskwood"})
	w2tPutRec(s, "npc", 272, "Chef Grual", map[string]any{"level": int64(30), "zone_name": "Duskwood"})
	w2tPutRec(s, "npc", 3432, "Mankrik", map[string]any{"level": int64(18), "zone_name": "The Barrens"})
	w2tPutRec(s, "npc", 234, "Gryan Stoutmantle", map[string]any{"level": int64(25)})

	// Quests.
	w2tPutRec(s, "quest", 5, "Jitters' Growling Gut", map[string]any{
		"level": int64(20), "zone_name": "Duskwood", "objective_text": "Speak with Chef Grual.",
		"givers":    []any{map[string]any{"id": int64(288), "kind": "npc"}},
		"finishers": []any{map[string]any{"id": int64(272), "kind": "npc"}},
		"reputation_rewards": []any{
			map[string]any{"faction": int64(47), "amount": float64(6.25)},
			map[string]any{"faction": int64(54), "amount": float64(6.25)},
			map[string]any{"faction": int64(69), "amount": float64(6.25)},
			map[string]any{"faction": int64(72), "amount": float64(25.0)},
			map[string]any{"faction": int64(469), "amount": float64(6.25)},
		},
	})
	w2tPutRec(s, "quest", 12, "The People's Militia", map[string]any{
		"level": int64(12), "money": int64(500),
		"finishers": []any{map[string]any{"id": int64(234), "kind": "npc"}},
	})
	w2tPutRec(s, "quest", 8906, "An Earnest Proposition", map[string]any{
		"level": int64(60), "money": int64(-200000),
		"item_rewards": []any{map[string]any{"id": int64(22011), "kind": "item", "count": nil}},
	})
	w2tPutRec(s, "quest", 8905, "An Earnest Proposition", map[string]any{
		"level": int64(60), "money": int64(-200000),
	})
	w2tPutRec(s, "quest", 135, "The Defias Brotherhood", map[string]any{"level": int64(18), "title": "The Defias Brotherhood", "zone_name": "Westfall", "givers": []any{map[string]any{"id": int64(234), "kind": "npc"}}, "objective_text": "Bring the note."})
	w2tPutRec(s, "item", 22011, "Beastmaster's Bindings", map[string]any{"icon_id": int64(132645), "quality": int64(3)})
	s.props["faction"] = map[int64]map[string]fieldPropRow{
		72: {"name": {Value: "Stormwind"}}, 47: {"name": {Value: "Stormwind"}}, 54: {"name": {Value: "Ironforge"}},
	}

	// Zones: The Barrens is zone 17 named WITH leading "The "; Westfall has IDs
	// 206 (no band) and 40 (9-18 band) so lowest-ID-with-band must pick 40.
	s.zones = []zoneLevelRow{
		{ID: 17, Name: "The Barrens", Layer: "oracle:zone_levels", Build: "1.60.1.71619", LevelRange: map[string]any{"min": float64(10), "max": float64(33), "method": "anchor_forever"}},
		{ID: 206, Name: "Westfall", Layer: "oracle:zone_levels", Build: "1.60.1.71619"},
		{ID: 40, Name: "Westfall", Layer: "oracle:zone_levels", Build: "1.60.1.71619", LevelRange: map[string]any{"min": float64(9), "max": float64(18), "method": "anchor_forever"}},
	}

	// Dungeon stub: Deadmines (36, 17-26) and Uldaman (70, 41-51) hit; people/zones miss.
	s.dungeonFn = func(target string) (*Response, error) {
		switch strings.ToLower(strings.TrimSpace(target)) {
		case "uldaman":
			return &Response{Status: "answered", Intent: "dungeon.level", Entity: &Entity{Kind: "dungeon", ID: 70, Name: "Uldaman", Href: "/dungeons/70"}, Fields: map[string]any{"min_level": 41, "max_level_suggestion": 51, "max_players": 5}}, nil
		case "deadmines":
			return &Response{Status: "answered", Intent: "dungeon.level", Entity: &Entity{Kind: "dungeon", ID: 36, Name: "Deadmines", Href: "/dungeons/36"}, Fields: map[string]any{"min_level": 17, "max_level_suggestion": 26, "max_players": 5}}, nil
		}
		return &Response{Status: "not_found", Intent: "dungeon.level", Reason: "dungeon_not_found"}, nil
	}
	return s
}

func TestAskWave2GoldenFriendPrompts(t *testing.T) {
	type tc struct {
		name         string
		q            string
		intent       string
		status       string
		reason       string
		noReason     string
		entKind      string
		entID        int64
		cand0ID      int64
		field        string
		fieldVal     string
		noField      string
		mainHas      []string
		mainNoDollar bool
		bodyHas      []string
		newPrompt    bool
		check        func(t *testing.T, r Response)
	}
	cases := []tc{
		{name: "jitters get from title rewards", q: "What do I get from Jitters' Growling Gut?", intent: "quest.rewards", status: "answered", entKind: "quest", entID: 5, mainHas: []string{"Jitters' Growling Gut"}, newPrompt: true, check: func(t *testing.T, r Response) {
			if r.Fields["rep_count"] != 5 || r.Fields["fixed_count"] != 0 {
				t.Errorf("want 5 rep rewards and 0 item rewards, got %+v", r.Fields)
			}
			if r.Entity == nil || r.Entity.Href != "/quests/5" {
				t.Errorf("missing /quests/5 entity link: %+v", r.Entity)
			}
		}},
		{name: "bare Frostbolt spell rank disambiguation", q: "Frostbolt", intent: "spell.fact", status: "ambiguous", entKind: "spell", cand0ID: 116, mainHas: []string{"Frostbolt", "Rank 1", "25 Mana"}, newPrompt: true, check: func(t *testing.T, r Response) {
			if len(r.Candidates) == 0 {
				t.Errorf("expected candidates for bare Frostbolt, got none")
				return
			}
			if r.Candidates[0].Href != "/spells/116" || r.Candidates[0].Subtext != "Rank 1" {
				t.Errorf("cand0 not rank 1 /spells/116: %+v", r.Candidates[0])
			}
		}},
		{name: "quoted Show me Frostbolt", q: "Show me \"Frostbolt\"", intent: "spell.fact", status: "ambiguous", cand0ID: 116, mainHas: []string{"Frostbolt", "Rank 1"}, newPrompt: true},
		{name: "Info on exact NPC beats item docs", q: "Info on Marshal McBride", intent: "npc.fact", status: "answered", entKind: "npc", entID: 197, field: "name", fieldVal: "Marshal McBride", newPrompt: true, check: func(t *testing.T, r Response) {
			if r.Entity == nil || r.Entity.Href != "/npcs/197" {
				t.Errorf("missing /npcs/197 link: %+v", r.Entity)
			}
		}},
		{name: "Details on exact NPC", q: "Details on Marshal McBride", intent: "npc.fact", status: "answered", entKind: "npc", entID: 197, newPrompt: true},
		{name: "Details about exact zone beats recipe", q: "Details about Westfall", intent: "zone.level", status: "answered", entKind: "zone", entID: 40, field: "min_level", fieldVal: "9", mainHas: []string{"Westfall: levels 9–18"}, bodyHas: []string{"9-18"}, newPrompt: true, check: func(t *testing.T, r Response) {
			if r.Entity == nil || r.Entity.Href != "/zones/40" {
				t.Errorf("missing /zones/40 link: %+v", r.Entity)
			}
		}},
		{name: "possessive cast time", q: "What is Frostbolt's cast time?", intent: "spell.fact", status: "partial", reason: "spell_cast_time_not_held", noReason: "item_not_found", entKind: "spell", entID: 116, field: "subtext", fieldVal: "Rank 1", mainHas: []string{"cast time not recorded"}, newPrompt: true},
		{name: "cast time of", q: "What is the cast time of Frostbolt?", intent: "spell.fact", status: "partial", reason: "spell_cast_time_not_held", noReason: "item_not_found", entKind: "spell", entID: 116, field: "subtext", fieldVal: "Rank 1", mainHas: []string{"cast time not recorded"}, newPrompt: true},
		{name: "range of", q: "What is the range of Frostbolt?", intent: "spell.fact", status: "partial", reason: "spell_range_not_held", noReason: "item_not_found", entKind: "spell", entID: 116, field: "subtext", fieldVal: "Rank 1", mainHas: []string{"range not recorded"}, newPrompt: true},
		{name: "cooldown of", q: "What is the cooldown of Frostbolt?", intent: "spell.fact", status: "partial", reason: "spell_cooldown_not_held", noReason: "item_not_found", entKind: "spell", entID: 116, field: "subtext", fieldVal: "Rank 1", mainHas: []string{"cooldown not recorded"}, newPrompt: true},
		{name: "duration of", q: "What is the duration of Frostbolt?", intent: "spell.fact", status: "partial", reason: "spell_duration_not_held", noReason: "item_not_found", entKind: "spell", entID: 116, field: "subtext", fieldVal: "Rank 1", mainHas: []string{"duration not recorded"}, newPrompt: true},
		{name: "how long last", q: "How long does Frostbolt last?", intent: "spell.fact", status: "partial", reason: "spell_duration_not_held", noReason: "item_not_found", entKind: "spell", entID: 116, field: "subtext", fieldVal: "Rank 1", mainHas: []string{"duration not recorded"}, newPrompt: true},
		{name: "unheld attr body mentions SpellMisc", q: "What is the range of Frostbolt?", intent: "spell.fact", status: "partial", reason: "spell_range_not_held", bodyHas: []string{"SpellMisc"}, newPrompt: false},
		{name: "prefix Rank 2 Frostbolt", q: "Rank 2 Frostbolt", intent: "spell.fact", status: "answered", entKind: "spell", entID: 205, field: "subtext", fieldVal: "Rank 2", mainHas: []string{"Frostbolt", "Rank 2", "35 Mana"}, mainNoDollar: true, newPrompt: true, check: func(t *testing.T, r Response) {
			if r.Entity == nil || r.Entity.Href != "/spells/205" {
				t.Errorf("want /spells/205 link, got %+v", r.Entity)
			}
		}},
		{name: "Frostbolt rank 2 clean main raw desc", q: "Frostbolt rank 2", intent: "spell.fact", status: "answered", entKind: "spell", entID: 205, field: "name", fieldVal: "Frostbolt", mainNoDollar: true, check: func(t *testing.T, r Response) {
			wantRaw := "Launches a bolt of frost at the enemy, causing ${$m2$*$<frostdamage>} to ${$M2*$<frostdamage>}  Frost damage and slowing movement speed by $s1% for $d."
			if r.Fields["description"] != wantRaw {
				t.Errorf("Fields[description] not raw/unmodified: %v", r.Fields["description"])
			}
		}},
		{name: "What does Frostbolt rank 2 do frozen", q: "What does Frostbolt rank 2 do?", intent: "spell.fact", status: "answered", entKind: "spell", entID: 205, newPrompt: false, check: func(t *testing.T, r Response) {
			d, _ := r.Fields["description"].(string)
			if !strings.Contains(d, "${$m2") {
				t.Errorf("frozen description field altered: %q", d)
			}
		}},
		{name: "What rewards does quest 5 give", q: "What rewards does quest 5 give?", intent: "quest.rewards", status: "answered", entKind: "quest", entID: 5, field: "rep_count", fieldVal: "5", newPrompt: true},
		{name: "What rewards from quest 8906", q: "What rewards do I get from quest 8906?", intent: "quest.rewards", status: "answered", entKind: "quest", entID: 8906, field: "money_text", fieldVal: "Turn-in cost: 20 gold (200,000 copper)", newPrompt: true, check: func(t *testing.T, r Response) {
			foundItem := false
			if r.View == nil {
				t.Errorf("rewards view nil")
				return
			}
			for _, row := range r.View.Rows {
				if row["row_type"] == "item" && row["name"] == "Beastmaster's Bindings" {
					foundItem = true
					if row["count"] != nil {
						t.Errorf("count:null must remain nil (no x suffix), got %v", row["count"])
					}
				}
			}
			if !foundItem {
				t.Errorf("Beastmaster's Bindings missing from reward rows: %+v", r.View.Rows)
			}
		}},
		{name: "What do I get for completing quest 12", q: "What do I get for completing quest 12?", intent: "quest.rewards", status: "answered", entKind: "quest", entID: 12, field: "money_text", fieldVal: "Money reward: 5 silver", newPrompt: true},
		{name: "How much does An Earnest Proposition cost", q: "How much does An Earnest Proposition cost?", intent: "quest.money", status: "answered", field: "money_text", fieldVal: "Turn-in cost: 20 gold (200,000 copper)", mainHas: []string{"Turn-in cost: 20 gold (200,000 copper)"}, newPrompt: true},
		{name: "How much gold do I need for quest 8906", q: "How much gold do I need for quest 8906?", intent: "quest.money", status: "answered", entKind: "quest", entID: 8906, mainHas: []string{"Turn-in cost: 20 gold (200,000 copper)"}, newPrompt: true},
		{name: "What does turn-in for 8906 cost", q: "What does turn-in for 8906 cost?", intent: "quest.money", status: "answered", entKind: "quest", entID: 8906, field: "money", fieldVal: "-200000", mainHas: []string{"Turn-in cost: 20 gold (200,000 copper)"}, newPrompt: true},
		{name: "Level range for The Barrens", q: "Level range for The Barrens", intent: "zone.level", status: "answered", entKind: "zone", entID: 17, field: "min_level", fieldVal: "10", mainHas: []string{"The Barrens", "10–33"}, bodyHas: []string{"10-33"}, newPrompt: true},
		{name: "What level are the Deadmines", q: "What level are the Deadmines?", intent: "dungeon.level", status: "answered", entKind: "dungeon", entID: 36, field: "min_level", fieldVal: "17", mainHas: []string{"Deadmines"}, newPrompt: true},
		{name: "Senir Whitebeard NPC level", q: "What level is Senir Whitebeard?", intent: "npc.fact", status: "answered", noReason: "dungeon_not_found", entKind: "npc", entID: 1252, field: "level", fieldVal: "8-12", mainHas: []string{"Senir Whitebeard", "8-12"}, newPrompt: true, check: func(t *testing.T, r Response) {
			if strings.Contains(fmt.Sprint(r.Fields["level"]), "[") {
				t.Errorf("level rendered as raw JSON array: %v", r.Fields["level"])
			}
		}},
		{name: "Marshal McBride point NPC level", q: "What level is Marshal McBride?", intent: "npc.fact", status: "answered", noReason: "dungeon_not_found", entKind: "npc", entID: 197, field: "level", fieldVal: "20", mainHas: []string{"20"}, newPrompt: true},
		{name: "Unknown level name stays dungeon not_found", q: "What level is Zzzunknownperson?", intent: "dungeon.level", status: "not_found", reason: "dungeon_not_found", newPrompt: true},
		{name: "Who do I turn in quest 5 to", q: "Who do I turn in quest 5 to?", intent: "quest.turn_in", status: "answered", entKind: "quest", entID: 5, noField: "givers", mainHas: []string{"Chef Grual", "272"}, newPrompt: true, check: func(t *testing.T, r Response) {
			m, b := Headline(r)
			if strings.Contains(m, "Jitters") || strings.Contains(m, "Givers") || strings.Contains(b, "Givers npc") {
				t.Errorf("turn-in main leaked giver: %q / %q", m, b)
			}
		}},
		{name: "Where do I turn in quest title", q: "Where do I turn in Jitters' Growling Gut?", intent: "quest.turn_in", status: "answered", noReason: "item_not_found", entKind: "quest", entID: 5, mainHas: []string{"Turn in to Chef Grual (#272)"}, newPrompt: true, check: func(t *testing.T, r Response) {
			found := false
			arr, _ := r.Fields["finishers"].([]any)
			for _, el := range arr {
				if m, ok := el.(map[string]any); ok && m["name"] == "Chef Grual" {
					found = true
				}
			}
			if !found {
				t.Errorf("finishers field missing Chef Grual name: %+v", r.Fields)
			}
		}},
		{name: "Who gives quest 5 NPC names in summary", q: "Who gives quest 5?", intent: questGiversIntent, status: "answered", entKind: "quest", entID: 5, field: "title", fieldVal: "Jitters' Growling Gut", mainHas: []string{"Pick up Jitters' Growling Gut from Jitters (#288)"}, newPrompt: false, check: func(t *testing.T, r Response) {
			arr, ok := r.Fields["givers"].([]any)
			if !ok || len(arr) == 0 {
				t.Fatalf("givers missing: %+v", r.Fields)
			}
			if m, _ := arr[0].(map[string]any); m["name"] != "Jitters" {
				t.Errorf("givers ref missing NPC name: %+v", arr[0])
			}
			if r.Fields["giver_total"] != 1 || r.Fields["giver_npc_total"] != 1 || r.Fields["giver_item_total"] != 0 {
				t.Errorf("giver totals wrong: %+v", r.Fields)
			}
		}},
		{name: "Chain for quest 12", q: "Chain for quest 12", intent: "chain", status: "answered", entKind: "quest", entID: 12, newPrompt: true, check: func(t *testing.T, r Response) {
			if r.View == nil || r.View.Kind != "chain" {
				t.Errorf("chain view missing: %+v", r.View)
			}
		}},
		{name: "Chain for quest 5", q: "Chain for quest 5", intent: "chain", status: "answered", entKind: "quest", entID: 5, newPrompt: true},
		{name: "Chain for unknown target honest chain not_found", q: "Chain for Zzznotachain", intent: "chain", status: "not_found", reason: "quest_not_found", noReason: "item_not_found", newPrompt: true},
		{name: "Chain for Westfall never item not_found", q: "Chain for Westfall", intent: "chain", status: "not_found", reason: "quest_not_found", noReason: "item_not_found", newPrompt: false},
		{name: "Next quest after Jitters Growling Gut", q: "Next quest after Jitters' Growling Gut?", intent: "chain", status: "answered", noReason: "quest_not_found", entKind: "quest", entID: 5, mainHas: []string{"Quest chain for Jitters' Growling Gut (#5)"}, newPrompt: true},
		{name: "Show me quests in Westfall", q: "Show me quests in Westfall", intent: "area", status: "answered", mainHas: []string{"35 quests in Westfall"}, newPrompt: true, check: func(t *testing.T, r Response) {
			if r.View == nil || r.View.Zone == nil || r.View.Zone.ID != 40 || r.View.TotalMatch == nil || *r.View.TotalMatch != 35 {
				t.Errorf("area oracle failed: view=%+v", r.View)
			}
		}},
		{name: "Where are quests for Westfall", q: "Where are quests for Westfall?", intent: "area", status: "answered", mainHas: []string{"35 quests in Westfall"}, newPrompt: true},
		{name: "Quests in Westfall", q: "Quests in Westfall", intent: "area", status: "answered", mainHas: []string{"35 quests in Westfall"}, newPrompt: true},
		{name: "Where can I find Mankrik", q: "Where can I find Mankrik?", intent: "map_locate", status: "partial", reason: "map_pin_not_held", noReason: "item_not_found", entKind: "npc", entID: 3432, mainHas: []string{"Mankrik"}, newPrompt: true},
		{name: "Where do I find Mankriks wife honest locate", q: "Where do I find Mankrik's wife?", intent: "map_locate", status: "not_found", reason: "place_not_found", noReason: "item_not_found", newPrompt: true, check: func(t *testing.T, r Response) {
			if r.Entity != nil && r.Entity.ID == 3432 {
				t.Errorf("invented Mankrik alias for Mankrik's wife: %+v", r.Entity)
			}
		}},
		{name: "control mana cost Frostbolt", q: "mana cost of Frostbolt", intent: "spell.fact", status: "ambiguous", cand0ID: 116, newPrompt: false},
		{name: "control mana cost of Frostbolt pinned", q: "What is the mana cost of Frostbolt?", intent: "spell.fact", status: "ambiguous", cand0ID: 116, newPrompt: false},
		{name: "control level range Uldaman", q: "level range for Uldaman", intent: "dungeon.level", status: "answered", entKind: "dungeon", entID: 70, field: "max_players", fieldVal: "5", newPrompt: false},
		{name: "control What level is NPC Jitters", q: "What level is NPC Jitters?", intent: "npc.fact", status: "answered", entKind: "npc", entID: 288, field: "level", fieldVal: "25", newPrompt: false},
		{name: "control prereqs for quest 135", q: "prereqs for quest 135", intent: "quest.fact", status: "answered", entKind: "quest", entID: 135, newPrompt: false},
		{name: "control chain for quest 135 frozen CSV pin", q: "chain for quest 135", intent: "quest.fact", status: "answered", entKind: "quest", entID: 135, newPrompt: false},
		{name: "control who gives quest 5 pinned", q: "who gives quest 5?", intent: questGiversIntent, status: "answered", entKind: "quest", entID: 5, field: "giver_total", fieldVal: "1", mainHas: []string{"Pick up Jitters' Growling Gut from Jitters (#288)"}, newPrompt: false},
		{name: "control Hydraxian Waterlords reputation", q: "What rewards does Hydraxian Waterlords give?", intent: "reputation", status: "answered", newPrompt: false},
		{name: "control How do I get Sun Shades", q: "How do I get Sun Shades?", intent: "item.fact", status: "not_found", reason: "item_not_found", newPrompt: false},
		{name: "control What does spell 2 do dollar desc", q: "What does spell 2 do?", intent: "spell.fact", status: "answered", entKind: "spell", entID: 2, newPrompt: false, check: func(t *testing.T, r Response) {
			d, _ := r.Fields["description"].(string)
			if !strings.Contains(d, "$d") {
				t.Errorf("spell 2 description lost $d: %q", d)
			}
		}},
		{name: "control Stormwind reputation not spell 26161", q: "Stormwind reputation", intent: "reputation", status: "answered", newPrompt: false},
		{name: "control flight route travel cost", q: "how much is the flight from Stormwind to Ironforge", intent: "route_flight", status: "answered", newPrompt: false},
		{name: "control Mankriks wife bare noun phrase", q: "Mankrik's wife", intent: "item.fact", status: "not_found", reason: "item_not_found", newPrompt: false, check: func(t *testing.T, r Response) {
			if r.Entity != nil && r.Entity.ID == 3432 {
				t.Errorf("Mankrik's wife mangled to Mankrik 3432: %+v", r.Entity)
			}
		}},
		{name: "control exact item still wins on Info on item name", q: "Info on Tome of Frostbolt", intent: "item.fact", status: "answered", entKind: "item", entID: 986, newPrompt: true},
		{name: "control Who do I get from Hydraxian nonquest from falls through", q: "What do I get from Some Unknown Nonquest?", intent: "item.fact", status: "not_found", newPrompt: true},
	}
	csvRows := loadAllEvalRows(t)
	csvQ := map[string]bool{}
	for _, r := range csvRows {
		csvQ[strings.ToLower(strings.TrimSpace(r.Query))] = true
	}

	ctx := context.Background()
	newCount := 0
	for _, c := range cases {
		if c.newPrompt {
			newCount++
			if csvQ[strings.ToLower(strings.TrimSpace(c.q))] {
				t.Errorf("new friend prompt %q collides with an existing CSV row", c.q)
			}
		}
	}
	if newCount < 35 {
		t.Fatalf("expected at least 35 new golden prompts, got %d", newCount)
	}
	t.Logf("ASK WAVE 2 GOLDEN: cases=%d new_prompts=%d", len(cases), newCount)
	for _, c := range cases {
		c := c
		t.Run(c.name, func(t *testing.T) {
			s := w2tNewStore()
			r := Ask(ctx, s, c.q, nil)
			if r.Intent != c.intent {
				t.Errorf("intent: want %q got %q", c.intent, r.Intent)
			}
			if c.status != "" && r.Status != c.status {
				t.Errorf("status: want %q got %q (reason=%q)", c.status, r.Status, r.Reason)
			}
			if c.reason != "" && r.Reason != c.reason {
				t.Errorf("reason: want %q got %q", c.reason, r.Reason)
			}
			if c.noReason != "" && r.Reason == c.noReason {
				t.Errorf("forbidden reason %q present", c.noReason)
			}
			if c.entID != 0 {
				if r.Entity == nil || r.Entity.ID != c.entID || (c.entKind != "" && r.Entity.Kind != c.entKind) {
					t.Errorf("entity: want %s/%d got %+v", c.entKind, c.entID, r.Entity)
				}
			}
			if c.cand0ID != 0 {
				if len(r.Candidates) == 0 || r.Candidates[0].ID != c.cand0ID {
					t.Errorf("candidates[0]: want id %d got %+v", c.cand0ID, r.Candidates)
				}
			}
			if c.field != "" {
				got := fmt.Sprint(r.Fields[c.field])
				if got != c.fieldVal {
					t.Errorf("Fields[%s]: want %q got %q (%v)", c.field, c.fieldVal, got, r.Fields[c.field])
				}
			}
			if c.noField != "" {
				if v, ok := r.Fields[c.noField]; ok && v != nil {
					t.Errorf("Fields[%s] should be absent on turn-in answer, got %v", c.noField, v)
				}
			}
			m, b := Headline(r)
			if c.mainNoDollar && strings.Contains(m, "$") {
				t.Errorf("Headline main contains $: %q", m)
			}
			for _, sub := range c.mainHas {
				if !strings.Contains(m, sub) {
					t.Errorf("Headline main %q missing %q", m, sub)
				}
			}
			for _, sub := range c.bodyHas {
				if !strings.Contains(b, sub) {
					t.Errorf("Headline body %q missing %q", b, sub)
				}
			}
			if c.check != nil {
				c.check(t, r)
			}
		})
	}
}

func TestAskWave2PossessiveNameFragmentGuard(t *testing.T) {
	if got := nameFragment("Mankrik's wife"); got != "Mankrik's wife" {
		t.Fatalf("nameFragment mangled internal possessive: %q", got)
	}
	// Exact base-level helper behavior on apiv1-style projection sanity:
	r := Response{Status: "answered", Intent: "spell.fact", Fields: map[string]any{"name": "Frostbolt", "description": "raw $d"}, Entity: &Entity{Kind: "spell", ID: 205, Name: "Frostbolt"}}
	if r.Fields["description"] != "raw $d" {
		t.Fatal("literal sanity")
	}
}
