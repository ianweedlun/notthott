package askengine

import (
	"context"
	"strings"
	"testing"
)

func fixtureMapLocateDeps() mapLocateDeps {
	uDusk := int64(1431)
	geoms := map[int64]*zoneGeom{
		10: {Zone: ViewZone{ID: 10, Name: "Duskwood", UIMapID: &uDusk}},
	}
	names := []npcNameRow{
		{ID: 219, Name: "Groundskeeper Lomar", Layer: "world:polestar", Build: "1.60.1.71346"},
		{ID: 305, Name: "Riding Horse (White Stallion)", Layer: "world:questie", Build: "b"},
		{ID: 359, Name: "Riding Wolf (Winter)", Layer: "world:questie", Build: "b"},
		{ID: 598, Name: "Defias Miner", Layer: "world:questie", Build: "b"},
		{ID: 9001, Name: "Mixed Yard Sentinel Wolf", Layer: "world:questie", Build: "b"},
	}
	spawns := map[int64][]spawnPoint{
		219: {{Map: 0, X: -1506, Y: -1838.5, Layer: "world:polestar"}},
		305: {
			{Map: 0, X: -9437, Y: -1411.5, Layer: "world:polestar"},
			{Map: 0, X: -775.5, Y: -607, Layer: "world:polestar"},
			{Map: 1, X: -3850, Y: -4403.5, Layer: "world:polestar"},
		},
		359: {{Map: 1, X: 2153, Y: -4657, Layer: "world:polestar"}},
		598: {{Map: 1581, X: -1, Y: -1, Layer: "world:questie"}},
		9001: {
			{Map: 10, X: 18.38, Y: 56.37, Layer: "world:questie"},
			{Map: 1, X: 2153, Y: -4657, Layer: "world:polestar"},
			{Map: 10, X: -1, Y: -1, Layer: "world:questie"},
		},
	}
	return mapLocateDeps{
		worldNPCNames: func(ctx context.Context) ([]npcNameRow, error) {
			var out []npcNameRow
			for _, n := range names {
				if n.Layer == "world:questie" {
					out = append(out, n)
				}
			}
			return out, nil
		},
		anyNPCNames: func(ctx context.Context) ([]npcNameRow, error) { return names, nil },
		npcName: func(ctx context.Context, id int64) (npcNameRow, bool, error) {
			for _, n := range names {
				if n.ID == id {
					return n, true, nil
				}
			}
			return npcNameRow{}, false, nil
		},
		spawnPoints: func(ctx context.Context, kind string, id int64) ([]spawnPoint, *layerSet, bool) {
			ls := newLayerSet()
			pts, ok := spawns[id]
			if !ok {
				return nil, ls, false
			}
			for _, p := range pts {
				ls.add(p.Layer, "1.60.1.71346", p.Layer+" source")
			}
			return append([]spawnPoint(nil), pts...), ls, true
		},
		zoneGeom:  func(ctx context.Context, zoneID int64) *zoneGeom { return geoms[zoneID] },
		areaPool:  func(ctx context.Context) []areaZone { return nil },
		taxiNodes: func(ctx context.Context) map[int64]taxiNode { return nil },
	}
}

func TestSpawnWithheldNoteSingularPluralAndSentinelGrammar(t *testing.T) {
	one := spawnWithheldNote(spawnGroupStats{WithheldYards: 1})
	if !strings.Contains(one, "1 world-yard source point withheld from map projection") {
		t.Fatalf("singular note missing exact count phrase: %q", one)
	}
	if strings.Contains(one, "1 world-yard source points withheld") {
		t.Fatalf("singular note must not mix 1 with plural points: %q", one)
	}
	many := spawnWithheldNote(spawnGroupStats{WithheldYards: 3})
	if !strings.Contains(many, "3 world-yard source points withheld from map projection") {
		t.Fatalf("plural note wrong: %q", many)
	}
	both := spawnWithheldNote(spawnGroupStats{WithheldYards: 1, WithheldSentinel: 1})
	if !strings.Contains(both, "1 world-yard source point withheld") || !strings.Contains(both, "1 sentinel (-1,-1) or out-of-range source point excluded") {
		t.Fatalf("combined note must carry both counts truthfully: %q", both)
	}
	if !strings.Contains(both, "1 sentinel (-1,-1) or out-of-range source point excluded") ||
		strings.Contains(spawnWithheldNote(spawnGroupStats{WithheldSentinel: 2}), "1 sentinel") {
		t.Fatalf("sentinel pluralization wrong: %q", both)
	}
}

func TestMapLocatePolestarOnlyConsistentAcrossPhrasingsAndIDs(t *testing.T) {
	ctx := context.Background()
	deps := fixtureMapLocateDeps()
	cases := []struct {
		query   string
		wantSub string
		wantNot string
	}{
		{"where is Riding Wolf (Winter)", "1 world-yard source point withheld from map projection", "1 world-yard source points withheld"},
		{"where is Groundskeeper Lomar", "1 world-yard source point withheld from map projection", "place_not_found"},
		{"where is npc 219", "1 world-yard source point withheld from map projection", "npc_not_found"},
		{"where is Riding Horse (White Stallion)", "3 world-yard source points withheld from map projection", ""},
	}
	for _, tc := range cases {
		r, err := queryMapLocateWithDeps(ctx, nil, tc.query, deps)
		if err != nil {
			t.Fatalf("%q err: %v", tc.query, err)
		}
		if r.Status != "not_found" || r.Intent != "map_locate" || r.Reason != "map_zone_not_found" {
			t.Fatalf("%q: got status=%s intent=%s reason=%s want not_found/map_locate/map_zone_not_found", tc.query, r.Status, r.Intent, r.Reason)
		}
		if r.View != nil {
			t.Fatalf("%q: zero plottable points must have nil view: %+v", tc.query, r.View)
		}
		main, body := Headline(*r)
		if !strings.Contains(body, tc.wantSub) {
			t.Fatalf("%q body missing %q (main=%q): %q", tc.query, tc.wantSub, main, body)
		}
		if tc.wantNot != "" && strings.Contains(body, tc.wantNot) {
			t.Fatalf("%q body unexpectedly contains %q: %q", tc.query, tc.wantNot, body)
		}
		prov := strings.Join(r.Provenance, " ")
		if !strings.Contains(prov, "world:polestar") {
			t.Fatalf("%q provenance/trace source layers must name world:polestar, got %q", tc.query, prov)
		}
		if strings.Contains(prov, "world:questie") {
			t.Fatalf("%q Polestar-only points must never be labelled world:questie: %q", tc.query, prov)
		}
		if len(r.Layers) == 0 || r.Layers[0].Layer != "world:polestar" {
			t.Fatalf("%q Layers refs must carry world:polestar: %+v", tc.query, r.Layers)
		}
	}
}

func TestMapLocateSentinelOnlyAndNonexistentAndMixedHermetic(t *testing.T) {
	ctx := context.Background()
	deps := fixtureMapLocateDeps()

	// (b) ONLY (-1,-1) sentinel -> map_zone_not_found + clear sentinel note.
	rs, err := queryMapLocateWithDeps(ctx, nil, "where is Defias Miner", deps)
	if err != nil {
		t.Fatal(err)
	}
	if rs.Status != "not_found" || rs.Reason != "map_zone_not_found" || rs.Intent != "map_locate" {
		t.Fatalf("sentinel-only response wrong: %+v", rs)
	}
	_, sbody := Headline(*rs)
	if !strings.Contains(sbody, "sentinel (-1,-1) or out-of-range source point") {
		t.Fatalf("sentinel-only body missing clear sentinel note: %q", sbody)
	}
	if rs.View != nil {
		t.Fatalf("sentinel-only must draw 0 points (nil view): %+v", rs.View)
	}

	// (c) genuinely nonexistent name -> place_not_found without fake withheld note.
	rn, err := queryMapLocateWithDeps(ctx, nil, "where is Zxqwerty Nonexistent", deps)
	if err != nil {
		t.Fatal(err)
	}
	if rn.Status != "not_found" || rn.Intent != "map_locate" || rn.Reason != "place_not_found" {
		t.Fatalf("nonexistent name must stay place_not_found: %+v", rn)
	}
	_, nbody := Headline(*rn)
	if strings.Contains(nbody, "withheld") || strings.Contains(nbody, "sentinel") {
		t.Fatalf("nonexistent name must not carry fake withheld note: %q", nbody)
	}
	if strings.Contains(strings.Join(rn.Provenance, " "), "world:polestar") {
		t.Fatalf("nonexistent name must not cite world:polestar: %v", rn.Provenance)
	}

	// (d) mixed entity -> valid points plot AND body notes both withheld counts.
	rm, err := queryMapLocateWithDeps(ctx, nil, "where is Mixed Yard Sentinel Wolf", deps)
	if err != nil {
		t.Fatal(err)
	}
	if rm.Status != "answered" || rm.View == nil || len(rm.View.Layers) != 1 {
		t.Fatalf("mixed entity must still answer with plotted layer: %+v", rm)
	}
	lay := rm.View.Layers[0]
	if lay.Total != 1 || lay.Shown != 1 || len(lay.Points) != 1 || lay.Points[0].X != 18.38 {
		t.Fatalf("mixed entity plotted counts wrong: %+v", lay)
	}
	_, mbody := Headline(*rm)
	if !strings.Contains(mbody, "1 world-yard source point withheld from map projection") ||
		!strings.Contains(mbody, "1 sentinel (-1,-1) or out-of-range source point excluded") {
		t.Fatalf("mixed entity body missing withheld counts: %q", mbody)
	}
}

func TestCappedLocateHeadlineStatesShownAndTotalHermetic(t *testing.T) {
	uimap := int64(1414)
	mk := func(shown, total int) Response {
		pts := make([]ViewMapPoint, shown)
		rows := make([]map[string]any, shown)
		return Response{
			Status: "answered", Intent: "map_locate",
			View: &ViewPayload{
				Kind: "map", Mode: "locate",
				Zone:  &ViewZone{ID: 4, Name: "Eastern Plaguelands", UIMapID: &uimap},
				Focus: &ViewMapFocus{Entity: ViewEntityRef{Kind: "npc", ID: 16356}, Label: "Scourge Invasion Minion"},
				Layers: []ViewMapLayer{{
					ID: "pins", Label: "Scourge Invasion Minion", Shown: shown, Total: total,
					Provenance: "world:questie", Precision: "approx", Points: pts,
				}},
				Rows: rows,
			},
		}
	}
	capped := mk(120, 168)
	main, _ := Headline(capped)
	if !strings.Contains(main, "120 of 168") || !strings.Contains(main, "120") || !strings.Contains(main, "168") {
		t.Fatalf("capped main must state both shown and total (120 of 168): %q", main)
	}
	uncapped := mk(3, 3)
	umain, _ := Headline(uncapped)
	if umain != "Scourge Invasion Minion — 3 pin(s) in Eastern Plaguelands" {
		t.Fatalf("non-capped main format must state pins in zone without UiMap jargon: %q", umain)
	}
	_, ubody := Headline(uncapped)
	if strings.Contains(umain, "UiMap") || strings.Contains(umain, "%") || strings.Contains(ubody, "UiMap") || strings.Contains(ubody, "percent") {
		t.Fatalf("locate headline leaked UiMap/percent jargon: main=%q body=%q", umain, ubody)
	}
}

type phrasingRouteStore struct {
	*memStore
	called      string
	lastTarget  string
	lastAreaTxt string
}

func (s *phrasingRouteStore) QueryDungeonTopic(_ context.Context, intent, target string) (*Response, error) {
	s.called = "dungeon_topic"
	s.lastTarget = target
	return &Response{Status: "answered", Intent: intent, Reason: "dungeon_topic_ok", Fields: map[string]any{"entrance_ui_map": int64(1436)}}, nil
}

func (s *phrasingRouteStore) QueryMapLocate(_ context.Context, query string) (*Response, error) {
	s.called = "map_locate"
	return &Response{Status: "ambiguous", Intent: "map_locate", Reason: "locate_ambiguous"}, nil
}

func (s *phrasingRouteStore) QueryFlightRoute(_ context.Context, fromQ, toQ string) (*Response, error) {
	s.called = "route_flight"
	return &Response{Status: "answered", Intent: "route_flight", Reason: "route_ok"}, nil
}

func (s *phrasingRouteStore) QueryAreaText(_ context.Context, text string) (*Response, error) {
	s.called = "area_text"
	s.lastAreaTxt = text
	return &Response{Status: "answered", Intent: "area", Reason: "area_ok"}, nil
}

func TestDungeonEntranceParaphraseRoutingHermetic(t *testing.T) {
	ctx := context.Background()
	phrases := []string{
		"where is the entrance to Deadmines?",
		"what is the entrance to Deadmines",
		"what is the entrance to Deadmines?",
		"what is the entrance to Deadmines.",
		"how do I find the entrance to Deadmines",
		"where is entrance to Deadmines",
	}
	for _, p := range phrases {
		st := &phrasingRouteStore{memStore: &memStore{build: "b"}}
		r := Ask(ctx, st, p, nil)
		if st.called != "dungeon_topic" || r.Intent != "dungeon.entrance" || r.Status != "answered" {
			t.Fatalf("%q routed to called=%s intent=%s status=%s, want dungeon.entrance", p, st.called, r.Intent, r.Status)
		}
		if st.lastTarget != "Deadmines" {
			t.Fatalf("%q captured target %q, want Deadmines (punctuation normalized)", p, st.lastTarget)
		}
	}

	// Paraphrase and baseline give identical Headline main/body and structured fields.
	baseStore := &phrasingRouteStore{memStore: &memStore{build: "b"}}
	rBase := Ask(ctx, baseStore, "where is the entrance to Deadmines?", nil)
	bm, bb := Headline(rBase)
	for _, p := range []string{"what is the entrance to Deadmines", "what is the entrance to Deadmines?"} {
		s2 := &phrasingRouteStore{memStore: &memStore{build: "b"}}
		r2 := Ask(ctx, s2, p, nil)
		m2, b2 := Headline(r2)
		if r2.Intent != rBase.Intent || r2.Status != rBase.Status || m2 != bm || b2 != bb {
			t.Fatalf("%q result (%s/%s %q) differs from baseline %q", p, r2.Status, r2.Intent, m2, bm)
		}
	}

	// Non-stealing controls.
	for _, q := range []string{"where is Stormwind", "where is Westfall"} {
		st := &phrasingRouteStore{memStore: &memStore{build: "b"}}
		r := Ask(ctx, st, q, nil)
		if st.called != "map_locate" || r.Intent != "map_locate" {
			t.Fatalf("%q must stay map_locate, got called=%s intent=%s", q, st.called, r.Intent)
		}
	}
	st := &phrasingRouteStore{memStore: &memStore{build: "b"}}
	if r := Ask(ctx, st, "how do I get from Stormwind to Ironforge", nil); st.called != "route_flight" || r.Intent != "route_flight" {
		t.Fatalf("route_flight stolen: called=%s intent=%s", st.called, r.Intent)
	}
}

func TestWhereAreTheQuestsInZoneUsesExistingAreaIntentHermetic(t *testing.T) {
	ctx := context.Background()
	st := &phrasingRouteStore{memStore: &memStore{build: "b"}}
	r := Ask(ctx, st, "where are the quests in Westfall", nil)
	if st.called != "area_text" || r.Intent != "area" || r.Status != "answered" || st.lastAreaTxt != "quests in Westfall" {
		t.Fatalf("where-are-the-quests phrasing not routed to area: called=%s txt=%q intent=%s", st.called, st.lastAreaTxt, r.Intent)
	}
	st2 := &phrasingRouteStore{memStore: &memStore{build: "b"}}
	r2 := Ask(ctx, st2, "where is Westfall", nil)
	if st2.called != "map_locate" || r2.Intent != "map_locate" {
		t.Fatalf("where is Westfall must stay map_locate, got %s/%s", st2.called, r2.Intent)
	}
}
