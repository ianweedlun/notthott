package askengine

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
)

func deadmineFixtureRecord() *oracle2.DungeonRecord {
	minL, maxL, maxP := int64(17), int64(26), int64(5)
	encCount := int64(8)
	return &oracle2.DungeonRecord{
		ID:                 36,
		Name:               "Deadmines",
		InstanceType:       "dungeon",
		MinLevel:           &minL,
		MaxLevelSuggestion: &maxL,
		MaxPlayers:         &maxP,
		EncounterCount:     encCount,
		Entrance:           &oracle2.DungeonEntrance{UIMap: 1436, X: 0.382, Y: 0.775},
		Encounters: []oracle2.DungeonEncounter{
			{ID: 2741, Name: "Rhahk'Zor"},
			{ID: 2742, Name: "Sneed", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 643, Name: "Sneed"}},
			{ID: 3676, Name: "Miner Johnson", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 3586, Name: "Miner Johnson"}},
			{ID: 2743, Name: "Gilnid", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 1763, Name: "Gilnid"}},
			{ID: 2744, Name: "Captain Greenskin", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 647, Name: "Captain Greenskin"}},
			{ID: 2745, Name: "Mr. Smite", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 646, Name: "Mr. Smite"}},
			{ID: 2746, Name: "Cookie", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 645, Name: "Cookie"}},
			{ID: 2747, Name: "Edwin VanCleef", Match: "derived_name_match", BossNPC: &oracle2.DungeonBossNPC{ID: 639, Name: "Edwin VanCleef"}},
		},
		Fields: []oracle2.FieldRow{
			{Property: "name", Layer: "client", Source: "client:Map.MapName_lang", TargetBuild: "1.60.1.71619"},
			{Property: "encounters", Layer: "client", Source: "client:DungeonEncounter", TargetBuild: "1.60.1.71619"},
			{Property: "min_level", Layer: "client", Source: "client:GroupFinderActivity.MinLevel", TargetBuild: "1.60.1.71619"},
			{Property: "entrance", Layer: "annot:cjber", Source: "cjber/tweaks-forever", TargetBuild: "1.60.1.71542"},
		},
	}
}

type topicStubStore struct {
	*memStore
	topicCalled []string
	mapCalls    int
	levelCalls  int
	chainCalls  int
}

func (s *topicStubStore) QueryDungeonTopic(ctx context.Context, intent, target string) (*Response, error) {
	s.topicCalled = append(s.topicCalled, intent+":"+target)
	if target != "Deadmines" {
		return &Response{Status: "not_found", Intent: intent, Reason: "dungeon_not_found"}, nil
	}
	return buildDungeonTopicResponse(intent, deadmineFixtureRecord()), nil
}

func (s *topicStubStore) QueryMapLocate(_ context.Context, _ string) (*Response, error) {
	s.mapCalls++
	return &Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"}, nil
}

func (s *topicStubStore) QueryDungeonLevel(_ context.Context, target string) (*Response, error) {
	s.levelCalls++
	return &Response{Status: "answered", Intent: "dungeon.level", Fields: map[string]any{"target": target}}, nil
}

func (s *topicStubStore) QueryQuestChain(_ context.Context, _ string) (*Response, error) {
	s.chainCalls++
	return nil, nil
}

func TestDungeonExplicitCueDispatchOrdering(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		q      string
		intent string
	}{
		{"what bosses are in Deadmines?", "dungeon.bosses"},
		{"who are the bosses in Deadmines?", "dungeon.bosses"},
		{"bosses in Deadmines", "dungeon.bosses"},
		{"where is the entrance to Deadmines?", "dungeon.entrance"},
		{"entrance to Deadmines", "dungeon.entrance"},
		{"dungeon Deadmines", "dungeon.overview"},
		{"Tell me about dungeon Deadmines", "dungeon.overview"},
	}
	for _, tc := range cases {
		st := &topicStubStore{memStore: &memStore{build: "1.60.1.71619"}}
		resp := Ask(ctx, st, tc.q, nil)
		if resp.Status != "answered" || resp.Intent != tc.intent {
			t.Fatalf("%q -> %s/%s, want answered/%s", tc.q, resp.Status, resp.Intent, tc.intent)
		}
		if st.mapCalls != 0 {
			t.Fatalf("%q called QueryMapLocate %d times; must route before step 7", tc.q, st.mapCalls)
		}
		if len(st.topicCalled) != 1 || !strings.HasPrefix(st.topicCalled[0], tc.intent+":") {
			t.Fatalf("%q topic calls = %v", tc.q, st.topicCalled)
		}
	}

	// Generic place lookup still reaches map_locate (not stolen by entrance).
	st := &topicStubStore{memStore: &memStore{build: "1.60.1.71619"}}
	resp := Ask(ctx, st, "where is Goldshire", nil)
	if resp.Intent != "map_locate" || st.mapCalls != 1 || len(st.topicCalled) != 0 {
		t.Fatalf("generic where lookup changed: intent=%s mapCalls=%d topicCalls=%v", resp.Intent, st.mapCalls, st.topicCalled)
	}

	// Level queries never hit the new topic dispatch.
	for _, q := range []string{"what level is the Deadmines?", "what level should I be for Uldaman?", "level range for Deadmines"} {
		st := &topicStubStore{memStore: &memStore{build: "1.60.1.71619"}}
		resp := Ask(ctx, st, q, nil)
		if resp.Intent != "dungeon.level" || st.levelCalls != 1 || len(st.topicCalled) != 0 {
			t.Fatalf("level query %q stolen: intent=%s levelCalls=%d topicCalls=%v", q, resp.Intent, st.levelCalls, st.topicCalled)
		}
	}
}

func TestBuildDungeonTopicHonestyAndProvenance(t *testing.T) {
	bosses := buildDungeonTopicResponse(dungeonBossesIntent, deadmineFixtureRecord())
	if bosses.Status != "answered" || bosses.Fields["encounter_count"] != int64(8) ||
		bosses.Fields["derived_match_count"] != int64(7) || bosses.Fields["no_npc_match_count"] != int64(1) {
		t.Fatalf("unexpected bosses counts: %+v", bosses.Fields)
	}
	var names []string
	for i, r := range bosses.View.Rows {
		names = append(names, r["name"].(string))
		if i == 0 {
			if r["boss_npc_id"] != nil || r["npc_href"] != "" {
				t.Fatalf("Rhahk'Zor must not carry an NPC link: %v", r)
			}
			if note, _ := r["note"].(string); !strings.Contains(note, "no NPC match") {
				t.Fatalf("Rhahk'Zor missing no-NPC-match note: %v", r)
			}
		} else if r["match"] != "derived_name_match" || r["npc_href"] == "" {
			t.Fatalf("row %d expected derived_name_match with npc_href: %v", i, r)
		}
	}
	wantNames := []string{"Rhahk'Zor", "Sneed", "Miner Johnson", "Gilnid", "Captain Greenskin", "Mr. Smite", "Cookie", "Edwin VanCleef"}
	if !reflect.DeepEqual(names, wantNames) {
		t.Fatalf("client order mismatch: %v", names)
	}

	ent := buildDungeonTopicResponse(dungeonEntranceIntent, deadmineFixtureRecord())
	if ent.Fields["ui_map"] != int64(1436) || ent.Fields["x"] != float64(0.382) || ent.Fields["y"] != float64(0.775) ||
		ent.Fields["x_percent"] != float64(38.2) || ent.Fields["y_percent"] != float64(77.5) {
		t.Fatalf("unexpected entrance fields: %v", ent.Fields)
	}
	if ent.Fields["zone_name"] != nil || ent.Fields["zone_status"] != "zone_not_recorded" {
		t.Fatalf("zone gap not explicit: %v", ent.Fields)
	}
	if len(ent.View.Gaps) != 1 || ent.View.Gaps[0].Code != "zone_not_recorded" {
		t.Fatalf("view gaps: %+v", ent.View.Gaps)
	}
	raw, _ := json.Marshal(ent)
	if strings.Contains(string(raw), "Westfall") {
		t.Fatalf("zone must never be invented as Westfall: %s", raw)
	}
	var hasCjber, hasClient bool
	for _, l := range ent.Layers {
		if l.Layer == "annot:cjber" && l.Build == "1.60.1.71542" && l.Source == "cjber/tweaks-forever" {
			hasCjber = true
		}
		if l.Layer == "client" && l.Build == "1.60.1.71619" {
			hasClient = true
		}
	}
	if !hasCjber || !hasClient {
		t.Fatalf("mixed provenance pins missing: %+v", ent.Layers)
	}
}

func TestDungeonTopicLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG dungeon topic test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()
	store := NewOracle2Store(pool)

	for _, tc := range []struct{ q, intent string }{
		{"what bosses are in Deadmines?", "dungeon.bosses"},
		{"who are the bosses in Deadmines?", "dungeon.bosses"},
		{"where is the entrance to Deadmines?", "dungeon.entrance"},
		{"dungeon Deadmines", "dungeon.overview"},
	} {
		resp := Ask(ctx, store, tc.q, nil)
		if resp.Status != "answered" || resp.Intent != tc.intent || resp.Entity == nil || resp.Entity.ID != 36 {
			t.Fatalf("%q -> %s/%s entity=%+v", tc.q, resp.Status, resp.Intent, resp.Entity)
		}
	}

	lvl := Ask(ctx, store, "what level is the Deadmines?", nil)
	if lvl.Intent != "dungeon.level" || lvl.Status != "answered" {
		t.Fatalf("level control changed: %+v", lvl)
	}
	m, _ := Headline(lvl)
	if m != "Deadmines: level 17–26" {
		t.Fatalf("level headline changed: %q", m)
	}
	item := Ask(ctx, store, "Tell me about Deadmines", nil)
	if item.Intent != "item.fact" || item.Status != "answered" || item.Entity == nil || item.Entity.ID != 1927 {
		t.Fatalf("bare-name control changed: %+v", item)
	}
	for _, q := range []string{"chain for quest 135", "prereqs for quest 135"} {
		r := Ask(ctx, store, q, nil)
		if r.Intent != "quest.fact" || r.Entity == nil || r.Entity.ID != 135 {
			t.Fatalf("chain fall-through changed for %q: %s/%s entity=%+v", q, r.Status, r.Intent, r.Entity)
		}
	}
}
