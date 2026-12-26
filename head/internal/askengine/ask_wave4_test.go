package askengine

import (
	"context"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// Hermetic fake store for Ask Wave 4: embeds w2tStore (Store + excellenceQuerier)
// and overrides only the targeted query handlers. No PG, no network.

type w4tStore struct {
	*w2tStore
	npcIDsByZone  map[int64][]int64
	zoneNPCCalls  int
	npcBatchCalls int
}

func (s *w4tStore) BatchEntityProps(ctx context.Context, kind string, ids []int64, props []string) (map[int64]map[string]fieldPropRow, error) {
	if kind == "npc" {
		s.npcBatchCalls++
	}
	return s.w2tStore.BatchEntityProps(ctx, kind, ids, props)
}

func (s *w4tStore) ZoneNPCIDsByZoneID(_ context.Context, zoneID int64) ([]int64, error) {
	s.zoneNPCCalls++
	return append([]int64(nil), s.npcIDsByZone[zoneID]...), nil
}

func (s *w4tStore) QueryDungeonTopic(_ context.Context, intent, target string) (*Response, error) {
	if intent == dungeonEntranceIntent && strings.EqualFold(strings.TrimSpace(target), "Deadmines") {
		uim := int64(1436)
		rows := []map[string]any{{"name": "Deadmines", "ui_map": uim, "x_percent": "38.2", "y_percent": "77.5"}}
		return &Response{
			Status: "answered", Intent: dungeonEntranceIntent,
			Entity: &Entity{Kind: "dungeon", ID: 36, Name: "Deadmines", Href: "/dungeons/36"},
			Fields: map[string]any{"name": "Deadmines", "ui_map": uim, "x_percent": "38.2", "y_percent": "77.5"},
			View:   &ViewPayload{Kind: "dungeon_entrance", Alt: "Deadmines entrance", Rows: rows, Cap: 10},
			Layers: []LayerRef{{Layer: "client"}}, Provenance: []string{"client"},
		}, nil
	}
	return &Response{Status: "not_found", Intent: intent, Reason: "dungeon_not_found"}, nil
}

func (s *w4tStore) QueryRareNPCs(_ context.Context, zoneQ string) (*Response, error) {
	z := strings.TrimSpace(zoneQ)
	switch {
	case strings.EqualFold(z, "Westfall"):
		lst := 9
		return &Response{
			Status: "answered", Intent: "npc.rare",
			View: &ViewPayload{Kind: "rare", Zone: &ViewZone{ID: 40, Name: "Westfall"}, Listed: &lst, RareSrc: "community:foreverdb"},
		}, nil
	case strings.Contains(strings.ToLower(z), "level 99"):
		return &Response{Status: "clarify", Intent: "npc.rare", Reason: "area_level_out_of_range"}, nil
	default:
		return &Response{Status: "not_found", Intent: "npc.rare", Reason: "area_zone_not_found"}, nil
	}
}

func (s *w4tStore) QueryMapLocate(_ context.Context, query string) (*Response, error) {
	low := strings.ToLower(strings.TrimSpace(query))
	var frag string
	if strings.HasPrefix(low, "where is ") {
		frag = strings.TrimSpace(query[9:])
	} else {
		frag = strings.TrimSpace(query)
	}
	frag = strings.Trim(frag, " ?.!\"'")
	switch {
	case strings.EqualFold(frag, "Jitters"):
		uim := int64(1431)
		l := &ViewPayload{
			Kind: "map",
			Zone: &ViewZone{ID: 10, Name: "Duskwood", UIMapID: &uim},
			Focus: &ViewMapFocus{
				Entity: ViewEntityRef{Kind: "npc", ID: 288},
				Label:  "Jitters",
			},
			Layers: []ViewMapLayer{{
				ID: "jitters", Label: "Jitters", Shown: 1, Total: 1, Provenance: "world:questie", Precision: "approx",
				Points: []ViewMapPoint{{X: 32.4, Y: 47.1}},
			}},
		}
		return &Response{
			Status: "answered", Intent: "map_locate",
			Entity: &Entity{Kind: "npc", ID: 288, Name: "Jitters", Href: "/npcs/288"},
			View:   l,
		}, nil
	case strings.EqualFold(frag, "Marshal McBride"):
		// Exercises mapLocatePinFallback parity between both phrasings.
		return &Response{
			Status: "not_found", Intent: "map_locate", Reason: "map_zone_not_found",
			Entity: &Entity{Kind: "npc", ID: 197, Name: "Marshal McBride", Href: "/npcs/197"},
		}, nil
	default:
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"}, nil
	}
}

func decodeW4Prereq(t *testing.T, raw string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("decode prereq %s: %v", raw, err)
	}
	return v
}

func newW4tStore(t *testing.T) *w4tStore {
	t.Helper()
	w := w2tNewStore()
	s := &w4tStore{w2tStore: w, npcIDsByZone: map[int64][]int64{}}
	w.dungeonFn = func(target string) (*Response, error) {
		if strings.EqualFold(strings.TrimSpace(target), "Uldaman") {
			return &Response{
				Status: "answered", Intent: "dungeon.level",
				Entity: &Entity{Kind: "dungeon", ID: 70, Name: "Uldaman", Href: "/dungeons/70"},
				Fields: map[string]any{"name": "Uldaman", "min_level": int64(41), "max_level_suggestion": int64(51), "max_players": int64(5)},
			}, nil
		}
		return &Response{Status: "not_found", Intent: "dungeon.level", Reason: "dungeon_not_found"}, nil
	}
	w.zones = append(w.zones, zoneLevelRow{
		ID: 10, Name: "Duskwood",
		LevelRange: map[string]any{"min": float64(18), "max": float64(30), "method": "anchor_wiki"},
	})
	w2tPutRec(s.w2tStore, "quest", 5, "Jitters' Growling Gut", map[string]any{
		"prereq": decodeW4Prereq(t, `[{"mode":"all","quest":163,"breadcrumb":true}]`),
	})
	w2tPutRec(s.w2tStore, "quest", 93, "Dusky Crab Cakes", map[string]any{
		"prereq": decodeW4Prereq(t, `[{"mode":"any","quest":5,"breadcrumb":false}]`),
	})
	w2tPutRec(s.w2tStore, "quest", 163, "Raven Hill", map[string]any{})
	w2tPutRec(s.w2tStore, "quest", 135, "The Defias Brotherhood", map[string]any{"level": int64(18)})
	w2tPutRec(s.w2tStore, "quest", 500, "Twin Task", map[string]any{
		"prereq": decodeW4Prereq(t, `[{"mode":"all","quest":5,"breadcrumb":false}]`),
	})
	w2tPutRec(s.w2tStore, "quest", 501, "Twin Task", map[string]any{
		"prereq": decodeW4Prereq(t, `[{"mode":"all","quest":93,"breadcrumb":false}]`),
	})
	w2tPutRec(s.w2tStore, "quest", 600, "Missing Ref Quest", map[string]any{
		"prereq": decodeW4Prereq(t, `[{"mode":"any","quest":77777,"breadcrumb":false}]`),
	})
	w2tPutRec(s.w2tStore, "quest", 601, "Empty Prereq Quest", map[string]any{
		"prereq": []any{},
	})
	w2tPutRec(s.w2tStore, "quest", 602, "Any Two Quest", map[string]any{
		"prereq": decodeW4Prereq(t, `[{"mode":"any","quest":5,"breadcrumb":false},{"mode":"any","quest":93,"breadcrumb":false}]`),
	})

	// Zones for zone.npcs (exact name via props and records). Zone 40 = Westfall,
	// zone 77 = Hollowfield (0 NPCs assigned to it).
	w2tPutRec(s.w2tStore, "zone", 40, "Westfall", map[string]any{"name": "Westfall"})
	w2tPutRec(s.w2tStore, "zone", 77, "Hollowfield", map[string]any{"name": "Hollowfield"})

	var ids []int64
	for i := 1; i <= 110; i++ {
		id := int64(1000 + i)
		ids = append(ids, id)
		lv := any([]any{float64(10 + i%5), float64(12 + i%5)})
		if i%10 == 0 {
			lv = []any{float64(20), float64(20)}
		}
		nm := "Held Mob " + strconv.Itoa(i)
		w2tPutRec(s.w2tStore, "npc", id, nm, map[string]any{"name": nm, "level": lv})
	}
	s.npcIDsByZone[40] = ids
	s.npcIDsByZone[77] = nil

	// Item Linen Cloth pair for item.sources ambiguity control.
	w2tPutRec(s.w2tStore, "item", 2589, "Linen Cloth", map[string]any{"item_level": int64(1)})
	w2tPutRec(s.w2tStore, "item", 2996, "Linen Cloth", map[string]any{"item_level": int64(1)})
	return s
}

func int64SliceOfField(v any) []int64 {
	switch x := v.(type) {
	case []int64:
		return x
	case []any:
		out := make([]int64, 0, len(x))
		for _, el := range x {
			if n, ok := exInt64(el); ok {
				out = append(out, n)
			}
		}
		return out
	}
	return nil
}

func TestAskWave4RoutingAndAnswers(t *testing.T) {
	ctx := context.Background()

	t.Run("where do I find entrance matches base entrance parity", func(t *testing.T) {
		s := newW4tStore(t)
		base := Ask(ctx, s, "Where is the entrance to Deadmines?", nil)
		for _, q := range []string{"Where do I find the entrance to Deadmines?", "How do I get into Deadmines?"} {
			r := Ask(ctx, s, q, nil)
			if r.Intent != "dungeon.entrance" || r.Status != "answered" {
				t.Fatalf("%q: intent=%s status=%s", q, r.Intent, r.Status)
			}
			m1, b1 := Headline(r)
			m2, b2 := Headline(base)
			if m1 != m2 || b1 != b2 || !strings.Contains(m1, "38.2") {
				t.Fatalf("%q: parity mismatch main=%q base=%q", q, m1, m2)
			}
		}
	})

	cases := []struct {
		name     string
		q        string
		status   string
		intent   string
		reason   string
		entID    int64
		mainHas  []string
		mainNot  []string
		bodyHas  []string
		fieldKey string
		fieldIDs []int64
	}{
		{
			name: "unknown entrance stays dungeon.entrance not_found", q: "Where do I find the entrance to NonexistentDungeon999?",
			status: "not_found", intent: "dungeon.entrance", reason: "dungeon_not_found",
			mainNot: []string{"No match in build"},
		},
		{
			name: "route flight control", q: "How do I get from Stormwind to Ironforge?",
			status: "answered", intent: "route_flight",
		},
		{
			name: "rare npcs where westfall", q: "Where are rare NPCs in Westfall?",
			status: "answered", intent: "npc.rare", mainHas: []string{"9 listed rare NPCs in Westfall"},
		},
		{
			name: "rare npcs bare westfall", q: "Rare NPCs in Westfall",
			status: "answered", intent: "npc.rare", mainHas: []string{"9 listed rare NPCs in Westfall"},
		},
		{
			name: "rare npcs atlantis", q: "Where are rare NPCs in Atlantis?",
			status: "not_found", intent: "npc.rare",
		},
		{
			name: "rare npcs bare atlantis", q: "Rare NPCs in Atlantis",
			status: "not_found", intent: "npc.rare",
		},
		{
			name: "rare mobs westfall untouched", q: "rare mobs in Westfall",
			status: "answered", intent: "npc.rare", mainHas: []string{"9 listed rare NPCs in Westfall"},
		},
		{
			name: "rare mobs atlantis untouched", q: "rare mobs in Atlantis",
			status: "not_found", intent: "npc.rare",
		},
		{
			name: "rare mobs elwynn level 99 untouched", q: "rare mobs in Elwynn at level 99",
			status: "clarify", intent: "npc.rare", reason: "area_level_out_of_range",
		},
		{
			name: "jitters located", q: "Where is Jitters located?",
			status: "answered", intent: "map_locate", entID: 288, mainHas: []string{"Jitters", "1 pin"},
		},
		{
			name: "jitters spawn", q: "Where does Jitters spawn?",
			status: "answered", intent: "map_locate", entID: 288, mainHas: []string{"Jitters"},
		},
		{
			name: "find jitters", q: "Find Jitters",
			status: "answered", intent: "map_locate", entID: 288, mainHas: []string{"Jitters"},
		},
		{
			name: "find unknown honest map_locate not_found", q: "Find ZzythNonexistent999",
			status: "not_found", intent: "map_locate", reason: "place_not_found",
		},
		{
			name: "where does spawn unknown honest map_locate not_found", q: "Where does ZzythNonexistent999 spawn?",
			status: "not_found", intent: "map_locate",
		},
		{
			name: "linen cloth drop control", q: "Where does Linen Cloth drop?",
			status: "ambiguous", intent: "item.sources",
		},
		{
			name: "duskwood level range is", q: "What level range is Duskwood?",
			status: "answered", intent: "zone.level", mainHas: []string{"Duskwood", "18–30"},
		},
		{
			name: "uldaman level range control", q: "level range for Uldaman",
			status: "answered", intent: "dungeon.level", mainHas: []string{"Uldaman", "41–51"}, bodyHas: []string{"group size up to 5"},
		},
		{
			name: "next quest after quest 5", q: "What is the next quest after quest 5?",
			status: "answered", intent: "chain", mainHas: []string{"Quest chain for Jitters' Growling Gut (#5)"},
		},
		{
			name: "what quest follows title", q: "What quest follows Jitters' Growling Gut?",
			status: "answered", intent: "chain", mainHas: []string{"Quest chain for Jitters' Growling Gut (#5)"},
		},
		{
			name: "chain unknown honest chain not_found", q: "What quest follows ZzythNonexistent999?",
			status: "not_found", intent: "chain", reason: "quest_not_found",
		},
		{
			name: "prereq quest 5 breadcrumb", q: "What do I need to do before quest 5?",
			status: "answered", intent: "quest.prereq", entID: 5,
			mainHas:  []string{"Raven Hill", "breadcrumb", "Jitters' Growling Gut"},
			mainNot:  []string{"[{", "?"},
			fieldKey: "prereq_ids", fieldIDs: []int64{163},
		},
		{
			name: "prereq quest 93 hard prereq", q: "What do I need to do before quest 93?",
			status: "answered", intent: "quest.prereq", entID: 93,
			mainHas:  []string{"Jitters' Growling Gut", "Dusky Crab Cakes"},
			mainNot:  []string{"[{", "breadcrumb"},
			bodyHas:  []string{"mode any"},
			fieldKey: "prereq_ids", fieldIDs: []int64{5},
		},
		{
			name: "prereq by quest title", q: "What quest do I need before Jitters' Growling Gut?",
			status: "answered", intent: "quest.prereq", entID: 5,
			mainHas:  []string{"Raven Hill"},
			fieldKey: "prereq_ids", fieldIDs: []int64{163},
		},
		{
			name: "is there a quest before quest 5", q: "Is there a quest before quest 5?",
			status: "answered", intent: "quest.prereq", entID: 5, mainHas: []string{"Raven Hill"},
		},
		{
			name: "prereq target 163 title by exact title partial honest", q: "What quest do I need before Raven Hill?",
			status: "partial", intent: "quest.prereq", reason: "prereq_not_recorded", entID: 163,
			mainHas: []string{"No prerequisite winner recorded in held data", "Raven Hill"},
			mainNot: []string{"no prerequisites"},
			bodyHas: []string{"distinct from an explicitly empty prerequisite list"},
		},
		{
			name: "prereq nonexistent id not_found", q: "What do I need to do before quest 99999999?",
			status: "not_found", intent: "quest.prereq", reason: "quest_not_found",
		},
		{
			name: "prereq ambiguous differing prereq titles", q: "What do I need to do before Twin Task?",
			status: "ambiguous", intent: "quest.prereq", reason: "quest_title_ambiguous",
		},
		{
			name: "prereq missing title renders id with note", q: "Is there a quest before quest 600?",
			status: "answered", intent: "quest.prereq", entID: 600,
			mainHas:  []string{"#77777", "title missing"},
			bodyHas:  []string{"title lookup missing", "never dropped"},
			fieldKey: "prereq_ids", fieldIDs: []int64{77777},
		},
		{
			name: "prereq present empty array answered", q: "Is there a quest before quest 601?",
			status: "answered", intent: "quest.prereq", entID: 601,
			mainHas: []string{"No prerequisites recorded in held field"},
			bodyHas: []string{"present and empty"},
		},
		{
			name: "prereq multiple any mode prose", q: "Is there a quest before quest 602?",
			status: "answered", intent: "quest.prereq", entID: 602,
			mainHas: []string{"(any of)", "Jitters' Growling Gut", "Dusky Crab Cakes"},
		},
		{
			name: "zone npcs what mobs westfall", q: "What mobs are in Westfall?",
			status: "answered", intent: zoneNPCsIntent,
			mainHas: []string{"110", "Westfall", "held zone data"},
			mainNot: []string{"[", "?", "{"},
			bodyHas: []string{"Source: npc.zone from world:questie (zone 40); first 20 of 110 linked; full spawn pin map on zone page."},
		},
		{
			name: "zone npcs what npcs westfall", q: "What NPCs are in Westfall?",
			status: "answered", intent: zoneNPCsIntent,
			mainHas: []string{"110", "Westfall"},
		},
		{
			name: "zone npcs who can i find", q: "Who can I find in Westfall?",
			status: "answered", intent: zoneNPCsIntent,
			mainHas: []string{"110", "Westfall"},
		},
		{
			name: "zone npcs unknown zone not_found", q: "What NPCs are in NonexistentZone999?",
			status: "not_found", intent: zoneNPCsIntent, reason: "zone_not_found",
		},
		{
			name: "zone npcs known zone zero assignments partial", q: "What mobs are in Hollowfield?",
			status: "partial", intent: zoneNPCsIntent, reason: "zone_npc_zone_assignment_empty",
			mainHas: []string{"0 NPCs"}, bodyHas: []string{"0 NPCs carry a held npc.zone assignment", "/zones/77"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newW4tStore(t)
			r := Ask(ctx, s, tc.q, nil)
			if r.Status != tc.status || r.Intent != tc.intent {
				t.Fatalf("q=%q status=%s (want %s) intent=%s (want %s) reason=%s", tc.q, r.Status, tc.status, r.Intent, tc.intent, r.Reason)
			}
			if tc.reason != "" && r.Reason != tc.reason {
				t.Fatalf("reason=%q want %q", r.Reason, tc.reason)
			}
			if tc.entID != 0 && (r.Entity == nil || r.Entity.ID != tc.entID) {
				t.Fatalf("entity=%+v want ID %d", r.Entity, tc.entID)
			}
			main, body := Headline(r)
			for _, sub := range tc.mainHas {
				if !strings.Contains(main, sub) {
					t.Errorf("main %q missing %q", main, sub)
				}
			}
			for _, sub := range tc.mainNot {
				if strings.Contains(main, sub) {
					t.Errorf("main %q must not contain %q", main, sub)
				}
			}
			for _, sub := range tc.bodyHas {
				if !strings.Contains(body, sub) {
					t.Errorf("body %q missing %q", body, sub)
				}
			}
			if strings.Contains(main, "[{") || strings.Contains(body, "[{") {
				t.Errorf("raw JSON array leaked: main=%q body=%q", main, body)
			}
			if tc.fieldKey != "" {
				got := int64SliceOfField(r.Fields[tc.fieldKey])
				if !reflect.DeepEqual(got, tc.fieldIDs) {
					t.Errorf("Fields[%s] = %v, want %v", tc.fieldKey, got, tc.fieldIDs)
				}
			}
			if tc.intent == zoneNPCsIntent && r.Status == "answered" {
				if r.View == nil || len(r.View.Rows) != 20 {
					t.Fatalf("expected capped 20 rows in view, got %+v", r.View)
				}
				for _, row := range r.View.Rows {
					lv := exStr(row["level"])
					if strings.Contains(lv, "[") || strings.Contains(lv, ",") || lv == "" {
						t.Errorf("unclean level format %q in row %+v", lv, row)
					}
				}
			}
		})
	}

	t.Run("prereqs for quest 135 frozen quest.fact control", func(t *testing.T) {
		s := newW4tStore(t)
		r := Ask(ctx, s, "prereqs for quest 135", nil)
		if r.Intent != "quest.fact" || r.Entity == nil || r.Entity.ID != 135 {
			t.Fatalf("prereqs for quest 135 rerouted: intent=%s entity=%+v status=%s", r.Intent, r.Entity, r.Status)
		}
	})

	t.Run("zone npcs uses ONE npc batch props call and exact zone lookup", func(t *testing.T) {
		s := newW4tStore(t)
		r := Ask(ctx, s, "What NPCs are in Westfall?", nil)
		if r.Status != "answered" || r.Intent != zoneNPCsIntent {
			t.Fatalf("status=%s intent=%s", r.Status, r.Intent)
		}
		if s.zoneNPCCalls != 1 {
			t.Fatalf("ZoneNPCIDsByZoneID calls = %d, want 1", s.zoneNPCCalls)
		}
		if s.npcBatchCalls != 1 {
			t.Fatalf("npc BatchEntityProps calls = %d, want exactly 1 (no N+1)", s.npcBatchCalls)
		}
	})
}

func TestAskWave4LocateParityMarshalMcBride(t *testing.T) {
	s := newW4tStore(t)
	a := Ask(context.Background(), s, "Where is Marshal McBride?", nil)
	b := Ask(context.Background(), s, "Where is Marshal McBride located?", nil)
	if a.Status != b.Status || a.Intent != b.Intent || a.Reason != b.Reason {
		t.Fatalf("outcome mismatch: %+v vs %+v", a, b)
	}
	ma, ba := Headline(a)
	mb, bb := Headline(b)
	if ma != mb || ba != bb {
		t.Fatalf("headline mismatch: %q/%q vs %q/%q", ma, ba, mb, bb)
	}
	if a.Status != "partial" || a.Reason != "map_pin_not_held" {
		t.Fatalf("expected mapLocatePinFallback partial parity, got %s/%s", a.Status, a.Reason)
	}
}

func TestAskWave4ChainParity(t *testing.T) {
	s := newW4tStore(t)
	base := Ask(context.Background(), s, "Next quest after Jitters' Growling Gut?", nil)
	alt := Ask(context.Background(), s, "What quest follows Jitters' Growling Gut?", nil)
	m1, b1 := Headline(base)
	m2, b2 := Headline(alt)
	if base.Intent != "chain" || alt.Intent != "chain" || m1 != m2 || b1 != b2 {
		t.Fatalf("chain parity mismatch: %q/%q vs %q/%q", m1, b1, m2, b2)
	}
}

func TestAskWave4ParsePrereqShapes(t *testing.T) {
	// json.Unmarshal output.
	var dec any
	if err := json.Unmarshal([]byte(`[{"mode":"any","quest":5,"breadcrumb":false},{"mode":"all","quest":163,"breadcrumb":true}]`), &dec); err != nil {
		t.Fatal(err)
	}
	got := parseWave4PrereqEntries(dec)
	want := []wave4PrereqEntry{{QuestID: 5, Mode: "any", Breadcrumb: false}, {QuestID: 163, Mode: "all", Breadcrumb: true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("decoded entries = %+v, want %+v", got, want)
	}
	// []map[string]any and string-encoded JSON shapes.
	got2 := parseWave4PrereqEntries([]map[string]any{{"quest": int64(7), "mode": "all", "breadcrumb": true}})
	if len(got2) != 1 || got2[0].QuestID != 7 || !got2[0].Breadcrumb {
		t.Fatalf("[]map entries = %+v", got2)
	}
	got3 := parseWave4PrereqEntries(`[{"quest":9,"breadcrumb":false}]`)
	if len(got3) != 1 || got3[0].QuestID != 9 {
		t.Fatalf("string JSON entries = %+v", got3)
	}
	if parseWave4PrereqEntries(nil) != nil || len(parseWave4PrereqEntries([]any{"bad", map[string]any{"quest": -1}})) != 0 {
		t.Fatal("expected nil/empty for invalid entries")
	}
}

func TestAskWave4ZeroCSVMatcherCollisions(t *testing.T) {
	rows := loadAllEvalRows(t)
	for i, pat := range wave4MatcherPatterns {
		for _, row := range rows {
			if pat.MatchString(strings.TrimSpace(row.Query)) {
				t.Errorf("wave4 pattern #%d (%s) collides with CSV query %q (intent %s) in %s",
					i, pat.String(), row.Query, row.Intent, row.File)
			}
		}
	}
}
