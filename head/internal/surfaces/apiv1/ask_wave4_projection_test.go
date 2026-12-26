package apiv1

// Hermetic regression test for /api/v1/ask JSON `main` projection on Ask Wave 4
// intents and aliases. Drives the real apiv1 router + handleAsk over HTTP and
// asserts on DECODED JSON envelope `main` (never merely engine fields) plus
// OpenAPI AskResult schema conformance and Page<->API Headline parity. No PG.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

type wave4ProjAskStore struct {
	*fixtureAskStore
	records map[string]map[int64]*askengine.RecordData
	npcIDs  []int64
}

func (s *wave4ProjAskStore) GetRecord(_ context.Context, kind string, id int64) (*askengine.RecordData, error) {
	return s.records[kind][id], nil
}

func (s *wave4ProjAskStore) SearchRecordsByName(_ context.Context, kind, name string) ([]askengine.RecordData, error) {
	var out []askengine.RecordData
	q := strings.ToLower(strings.TrimSpace(name))
	for _, r := range s.records[kind] {
		rn := r.Name
		if v, ok := r.Fields["name"].(string); ok && v != "" {
			rn = v
		}
		if v, ok := r.Fields["title"].(string); ok && v != "" {
			rn = v
		}
		if strings.Contains(strings.ToLower(rn), q) {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (s *wave4ProjAskStore) ZoneNPCIDsByZoneID(_ context.Context, zoneID int64) ([]int64, error) {
	if zoneID != 40 {
		return nil, nil
	}
	return append([]int64(nil), s.npcIDs...), nil
}

func (s *wave4ProjAskStore) QueryDungeonTopic(_ context.Context, intent, target string) (*askengine.Response, error) {
	if intent == "dungeon.entrance" && strings.EqualFold(strings.TrimSpace(target), "Deadmines") {
		uim := int64(1436)
		return &askengine.Response{
			Status: "answered", Intent: "dungeon.entrance",
			Entity: &askengine.Entity{Kind: "dungeon", ID: 36, Name: "Deadmines", Href: "/dungeons/36"},
			Fields: map[string]any{"name": "Deadmines", "ui_map": uim, "x_percent": "38.2", "y_percent": "77.5"},
			Layers: []askengine.LayerRef{{Layer: "client", Build: "1.60.1.71619"}}, Provenance: []string{"client"},
		}, nil
	}
	return &askengine.Response{Status: "not_found", Intent: intent, Reason: "dungeon_not_found"}, nil
}

func (s *wave4ProjAskStore) QueryRareNPCs(_ context.Context, zoneQ string) (*askengine.Response, error) {
	if strings.EqualFold(strings.TrimSpace(zoneQ), "Westfall") {
		lst := 9
		return &askengine.Response{
			Status: "answered", Intent: "npc.rare",
			View:   &askengine.ViewPayload{Kind: "rare", Zone: &askengine.ViewZone{ID: 40, Name: "Westfall"}, Listed: &lst, RareSrc: "community:foreverdb"},
			Layers: []askengine.LayerRef{{Layer: "community:foreverdb"}},
		}, nil
	}
	return &askengine.Response{Status: "not_found", Intent: "npc.rare", Reason: "area_zone_not_found"}, nil
}

func (s *wave4ProjAskStore) QueryMapLocate(_ context.Context, query string) (*askengine.Response, error) {
	frag := strings.TrimSpace(query)
	low := strings.ToLower(frag)
	if strings.HasPrefix(low, "where is ") {
		frag = strings.TrimSpace(frag[9:])
	}
	frag = strings.Trim(frag, " ?.!")
	if strings.EqualFold(frag, "Jitters") {
		uim := int64(1431)
		return &askengine.Response{
			Status: "answered", Intent: "map_locate",
			Entity: &askengine.Entity{Kind: "npc", ID: 288, Name: "Jitters", Href: "/npcs/288"},
			View: &askengine.ViewPayload{
				Kind: "map", Mode: "locate", Projection: "uimap-percent",
				Alt: "Jitters: 1 pin in Duskwood (UiMap 1431).", Cap: 120, TotalMatch: intPtr(1),
				Zone:  &askengine.ViewZone{ID: 10, Name: "Duskwood", UIMapID: &uim},
				Focus: &askengine.ViewMapFocus{Entity: askengine.ViewEntityRef{Kind: "npc", ID: 288}, Label: "Jitters"},
				Layers: []askengine.ViewMapLayer{{
					ID: "pins", Kind: "pins", Label: "Jitters", Entity: askengine.ViewEntityRef{Kind: "npc", ID: 288},
					Roles: []string{"npc"}, Provenance: "world:questie", Precision: "approx",
					Points: []askengine.ViewMapPoint{{X: 18.38, Y: 56.37, Precision: "approx", Source: "world:questie"}},
					Shown:  1, Total: 1,
				}},
			},
			Layers: []askengine.LayerRef{{Layer: "world:questie", Build: "1.60.1.71619"}},
		}, nil
	}
	return &askengine.Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"}, nil
}

func (s *wave4ProjAskStore) QueryQuestChain(_ context.Context, query string) (*askengine.Response, error) {
	low := strings.ToLower(strings.TrimSpace(query))
	if strings.HasPrefix(low, "what comes after ") {
		lv := int64(20)
		zn := int64(10)
		return &askengine.Response{
			Status: "answered", Intent: "chain",
			Entity: &askengine.Entity{Kind: "quest", ID: 5, Name: "Jitters' Growling Gut", Href: "/quests/5"},
			View: &askengine.ViewPayload{
				Kind: "chain", Alt: "Quest chain Jitters' Growling Gut (#5)", Cap: 200, TotalMatch: intPtr(3),
				FocusQuest: &askengine.ViewChainQuest{ID: 5, Title: "Jitters' Growling Gut", Level: &lv, Zone: &zn},
				Nodes: []askengine.ViewChainNode{
					{ID: 5, Title: "Jitters' Growling Gut", Level: &lv, Zone: &zn, Col: 0, Row: 0},
					{ID: 93, Title: "Dusky Crab Cakes", Level: &lv, Zone: &zn, Col: 1, Row: 0},
				},
				Edges: []askengine.ViewChainEdge{{From: 5, To: 93, Relation: "next_in_chain", Style: "solid"}},
			},
			Layers: []askengine.LayerRef{{Layer: "world:questie", Build: "1.60.1.71619"}},
		}, nil
	}
	return nil, nil
}

func (s *wave4ProjAskStore) QueryDungeonLevel(_ context.Context, target string) (*askengine.Response, error) {
	if strings.EqualFold(strings.TrimSpace(target), "Duskwood") {
		return &askengine.Response{
			Status: "answered", Intent: "zone.level",
			Entity: &askengine.Entity{Kind: "zone", ID: 10, Name: "Duskwood", Href: "/zones/10"},
			Fields: map[string]any{"zone_name": "Duskwood", "min_level": int64(18), "max_level": int64(30)},
			Layers: []askengine.LayerRef{{Layer: "world:questie"}},
		}, nil
	}
	return &askengine.Response{Status: "not_found", Intent: "dungeon.level", Reason: "dungeon_not_found"}, nil
}

func (s *wave4ProjAskStore) QueryFlightRoute(_ context.Context, _, _ string) (*askengine.Response, error) {
	return &askengine.Response{
		Status: "answered", Intent: "route_flight",
		View: &askengine.ViewPayload{
			Kind: "route", Mode: "flight",
			From: &askengine.ViewRouteEndpoint{Name: "Stormwind"}, To: &askengine.ViewRouteEndpoint{Name: "Ironforge"},
		},
	}, nil
}

type wave4ProjStore struct {
	*fixtureStore
	ask *wave4ProjAskStore
}

func (s *wave4ProjStore) AskStore(_ context.Context) askengine.Store { return s.ask }

func intPtr(v int) *int { return &v }

func newWave4ProjStore(t *testing.T) *wave4ProjStore {
	t.Helper()
	d := newFixtureData()
	baseAsk := &fixtureAskStore{d: d}
	d.ask = baseAsk
	fs := &fixtureStore{d: d}
	wa := &wave4ProjAskStore{
		fixtureAskStore: baseAsk,
		records: map[string]map[int64]*askengine.RecordData{
			"quest": {
				5: {Kind: "quest", ID: 5, Name: "Jitters' Growling Gut", Fields: map[string]any{
					"title": "Jitters' Growling Gut",
					"prereq": func() any {
						var v any
						_ = json.Unmarshal([]byte(`[{"mode":"all","quest":163,"breadcrumb":true}]`), &v)
						return v
					}(),
				}},
				163: {Kind: "quest", ID: 163, Name: "Raven Hill", Fields: map[string]any{"title": "Raven Hill"}},
				135: {Kind: "quest", ID: 135, Name: "The Defias Brotherhood", Fields: map[string]any{
					"title": "The Defias Brotherhood", "level": int64(18), "zone_name": "Westfall",
					"objective_text": "Take the note.", "givers": []any{},
				}},
			},
			"zone": {
				40: {Kind: "zone", ID: 40, Name: "Westfall", Fields: map[string]any{"name": "Westfall"}},
			},
			"npc": {},
		},
	}
	for i := 1; i <= 110; i++ {
		id := int64(3000 + i)
		nm := fmt.Sprintf("Westfall Mob %d", i)
		wa.records["npc"][id] = &askengine.RecordData{
			Kind: "npc", ID: id, Name: nm,
			Fields: map[string]any{"name": nm, "level": []any{float64(12), float64(14)}},
		}
		wa.npcIDs = append(wa.npcIDs, id)
	}
	return &wave4ProjStore{fixtureStore: fs, ask: wa}
}

func wave4AskHTTP(t *testing.T, store Store, q string) map[string]any {
	t.Helper()
	h := newTestRouter(store, Config{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ask?q="+url.QueryEscape(q), nil)
	req = req.WithContext(WithStore(req.Context(), store))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%q: HTTP status = %d, want 200 (%s)", q, rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%q: decode JSON envelope: %v", q, err)
	}
	return body
}

func TestAskWave4ProjectionJSONMain(t *testing.T) {
	store := newWave4ProjStore(t)
	ctx := context.Background()
	engStore := store.AskStore(ctx)

	baseEnt := wave4AskHTTP(t, store, "Where is the entrance to Deadmines?")
	baseEntMain, _ := baseEnt["main"].(string)
	if !strings.Contains(baseEntMain, "38.2, 77.5") {
		t.Fatalf("base entrance main unexpected: %q", baseEntMain)
	}
	baseLoc := wave4AskHTTP(t, store, "Where is Jitters?")
	baseLocMain, _ := baseLoc["main"].(string)

	cases := []struct {
		q          string
		wantStatus string
		wantIntent string
		wantMain   []string
		notMain    []string
		wantBody   []string
		checkHL    bool
	}{
		{
			q: "Where do I find the entrance to Deadmines?", wantStatus: "answered", wantIntent: "dungeon.entrance",
			wantMain: []string{"Deadmines", "38.2, 77.5", "1436"}, notMain: []string{"No match", "Name "},
		},
		{
			q: "How do I get into Deadmines?", wantStatus: "answered", wantIntent: "dungeon.entrance",
			wantMain: []string{"Deadmines", "38.2, 77.5"}, notMain: []string{"item"},
		},
		{
			q: "Where are rare NPCs in Westfall?", wantStatus: "answered", wantIntent: "npc.rare",
			wantMain: []string{"9 listed rare NPCs in Westfall"}, checkHL: true,
		},
		{
			q: "Where is Jitters located?", wantStatus: "answered", wantIntent: "map_locate",
			wantMain: []string{"Jitters", "1 pin"}, checkHL: true,
		},
		{
			q: "Where does Jitters spawn?", wantStatus: "answered", wantIntent: "map_locate",
			wantMain: []string{"Jitters"}, checkHL: true,
		},
		{
			q: "Find Jitters", wantStatus: "answered", wantIntent: "map_locate",
			wantMain: []string{"Jitters"}, checkHL: true,
		},
		{
			q: "What level range is Duskwood?", wantStatus: "answered", wantIntent: "zone.level",
			wantMain: []string{"Duskwood", "18–30"}, checkHL: true,
		},
		{
			q: "What is the next quest after quest 5?", wantStatus: "answered", wantIntent: "chain",
			wantMain: []string{"Quest chain for Jitters' Growling Gut (#5)"},
		},
		{
			q: "What quest follows Jitters' Growling Gut?", wantStatus: "answered", wantIntent: "chain",
			wantMain: []string{"Jitters' Growling Gut"},
		},
		{
			q: "What do I need to do before quest 5?", wantStatus: "answered", wantIntent: "quest.prereq",
			wantMain: []string{"Raven Hill", "Jitters' Growling Gut", "breadcrumb"},
			notMain:  []string{"[{", "Answer", "Name "}, checkHL: true,
		},
		{
			q: "Is there a quest before quest 5?", wantStatus: "answered", wantIntent: "quest.prereq",
			wantMain: []string{"Raven Hill"}, notMain: []string{"[{"}, checkHL: true,
		},
		{
			q: "What mobs are in Westfall?", wantStatus: "answered", wantIntent: "zone.npcs",
			wantMain: []string{"Westfall", strconv.Itoa(len(store.ask.npcIDs)) + " NPCs", "held zone data"},
			notMain:  []string{"Answer", "Deterministic answer", "[", "?"}, checkHL: true,
		},
		{
			q: "What NPCs are in Westfall?", wantStatus: "answered", wantIntent: "zone.npcs",
			wantMain: []string{strconv.Itoa(len(store.ask.npcIDs)), "Westfall"}, checkHL: true,
		},
		{
			q: "Who can I find in Westfall?", wantStatus: "answered", wantIntent: "zone.npcs",
			wantMain: []string{"Westfall", strconv.Itoa(len(store.ask.npcIDs))}, checkHL: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.q, func(t *testing.T) {
			body := wave4AskHTTP(t, store, tc.q)
			validateSchema(t, body, "AskResult")

			if got, _ := body["status"].(string); got != tc.wantStatus {
				t.Fatalf("status = %q, want %q", got, tc.wantStatus)
			}
			if got, _ := body["intent"].(string); got != tc.wantIntent {
				t.Fatalf("intent = %q, want %q", got, tc.wantIntent)
			}
			mainStr, ok := body["main"].(string)
			if !ok || strings.TrimSpace(mainStr) == "" {
				t.Fatalf("main empty or non-string: %#v", body["main"])
			}
			bodyStr, ok := body["body"].(string)
			if !ok || strings.TrimSpace(bodyStr) == "" {
				t.Fatalf("body empty or non-string: %#v", body["body"])
			}
			for _, sub := range tc.wantMain {
				if !strings.Contains(mainStr, sub) {
					t.Errorf("JSON main %q missing %q", mainStr, sub)
				}
			}
			for _, sub := range tc.notMain {
				if strings.Contains(mainStr, sub) {
					t.Errorf("JSON main %q must not contain %q", mainStr, sub)
				}
			}
			for _, sub := range tc.wantBody {
				if !strings.Contains(bodyStr, sub) {
					t.Errorf("JSON body %q missing %q", bodyStr, sub)
				}
			}

			resp := askengine.Ask(ctx, engStore, tc.q, nil)
			wantM, wantB := askengine.Headline(resp)
			// All these intents land on apiv1 default: branch (or explicit Headline
			// branch), so Headline must equal the decoded JSON envelope main/body.
			if mainStr != wantM || bodyStr != wantB {
				t.Errorf("Headline parity mismatch:\n  env main=%q want=%q\n  env body=%q want=%q",
					mainStr, wantM, bodyStr, wantB)
			}
		})
	}

	// Explicit base-vs-alias entrance parity and locate parity on JSON `main`.
	for _, q := range []string{"Where do I find the entrance to Deadmines?", "How do I get into Deadmines?"} {
		j := wave4AskHTTP(t, store, q)
		if j["main"] != baseEntMain {
			t.Errorf("entrance alias main %q != base %q", j["main"], baseEntMain)
		}
	}
	for _, q := range []string{"Where is Jitters located?", "Where does Jitters spawn?", "Find Jitters"} {
		j := wave4AskHTTP(t, store, q)
		if j["main"] != baseLocMain {
			t.Errorf("locate alias main %q != base %q", j["main"], baseLocMain)
		}
	}

	// Negative controls on JSON envelope.
	t.Run("negative controls", func(t *testing.T) {
		r := wave4AskHTTP(t, store, "How do I get from Stormwind to Ironforge?")
		if r["intent"] != "route_flight" || r["status"] != "answered" {
			t.Fatalf("route_flight control changed: %v/%v", r["intent"], r["status"])
		}
		pr := wave4AskHTTP(t, store, "prereqs for quest 135")
		validateSchema(t, pr, "AskResult")
		if pr["intent"] != "quest.fact" {
			t.Fatalf("prereqs for quest 135 changed intent: %v", pr["intent"])
		}
	})
}
