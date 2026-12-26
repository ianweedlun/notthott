package apiv1

// Hermetic regression test for /api/v1/ask JSON `main` projection on Ask Wave 3
// spell-attribute and item class-mask answers. It drives the real HTTP router
// (platform router + handleAsk) against an in-memory fixtureStore, decodes the
// JSON envelope, validates AskResult against the authored OpenAPI schema, and
// asserts value-bearing JSON `main` parity with askengine.Headline (which also
// backs the /ask HTML page). No PostgreSQL or external data directory needed.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

type wave3ProjectionStore struct {
	*fixtureStore
}

func newWave3ProjectionStore() *wave3ProjectionStore {
	d := newFixtureData()
	// Remove any default spell rows so only Frostbolt 116 / 205 match by name.
	d.spells = map[int64]*fixtureRecord{}
	d.spells[116] = &fixtureRecord{
		kind: "spell", id: 116, name: "Frostbolt", sparse: true,
		fields: map[string]any{
			"name": "Frostbolt", "subtext": "Rank 1", "power_cost": "25 Mana",
			"description":  "Launches a bolt of frost for $d.",
			"cast_time_ms": int64(1500), "range_min_yards": int64(0), "range_max_yards": int64(30),
			"duration_ms": int64(5000), "cooldown_ms": int64(0), "gcd_ms": int64(1500),
		},
	}
	d.spells[205] = &fixtureRecord{
		kind: "spell", id: 205, name: "Frostbolt", sparse: true,
		fields: map[string]any{
			"name": "Frostbolt", "subtext": "Rank 2", "power_cost": "35 Mana",
			"description":  "Launches a bolt of frost for $d.",
			"cast_time_ms": int64(1800), "range_min_yards": int64(0), "range_max_yards": int64(30),
			"duration_ms": int64(6000), "cooldown_ms": int64(0), "gcd_ms": int64(1500),
		},
	}
	d.items[7508] = &fixtureRecord{
		kind: "item", id: 7508, name: "Ley Orb", sparse: true,
		fields: map[string]any{"name": "Ley Orb", "allowable_class": int64(128)}, // Mage
	}
	d.items[22011] = &fixtureRecord{
		kind: "item", id: 22011, name: "Beastmaster's Bindings", sparse: true,
		fields: map[string]any{"name": "Beastmaster's Bindings", "allowable_class": int64(-1)},
	}
	d.items[226885] = &fixtureRecord{
		kind: "item", id: 226885, name: "Beastmaster's Bindings", sparse: true,
		fields: map[string]any{"name": "Beastmaster's Bindings", "allowable_class": int64(4)}, // Hunter
	}
	d.ask = &fixtureAskStore{d: d}
	return &wave3ProjectionStore{fixtureStore: &fixtureStore{d: d}}
}

func wave3AskHTTP(t *testing.T, store Store, q string) map[string]any {
	t.Helper()
	h := newTestRouter(store, Config{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/ask?q="+url.QueryEscape(q), nil)
	req = req.WithContext(WithStore(req.Context(), store))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%q: HTTP status = %d, want 200 (body %s)", q, rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%q: decode JSON envelope: %v", q, err)
	}
	return body
}

func TestAskWave3ProjectionJSONMain(t *testing.T) {
	store := newWave3ProjectionStore()
	ctx := context.Background()
	engStore := store.AskStore(ctx)

	cases := []struct {
		name       string
		q          string
		wantIntent string
		wantMain   []string
		mainNot    []string
		wantBody   []string
	}{
		{
			name: "frostbolt cast time possessive", q: "What is Frostbolt's cast time?",
			wantIntent: "spell.attr",
			wantMain:   []string{"Frostbolt", "Cast time: 1.5 sec", "1500 ms"},
			mainNot:    []string{"Frostbolt — Rank 1"},
			wantBody:   []string{"cast_time_ms", "116", "Source:"},
		},
		{
			name: "frostbolt cast time of", q: "What is the cast time of Frostbolt?",
			wantIntent: "spell.attr",
			wantMain:   []string{"Cast time: 1.5 sec (1500 ms)"},
			wantBody:   []string{"1500 ms", "116"},
		},
		{
			name: "frostbolt range", q: "What is the range of Frostbolt?",
			wantIntent: "spell.attr",
			wantMain:   []string{"Range", "30"},
			wantBody:   []string{"range_max_yards=30"},
		},
		{
			name: "frostbolt cooldown none", q: "What is the cooldown of Frostbolt?",
			wantIntent: "spell.attr",
			wantMain:   []string{"Cooldown", "none"},
			wantBody:   []string{"cooldown_ms = 0"},
		},
		{
			name: "frostbolt duration", q: "How long does Frostbolt last?",
			wantIntent: "spell.attr",
			wantMain:   []string{"Duration: 5 sec"},
			wantBody:   []string{"duration_ms"},
		},
		{
			name: "ley orb classes positive mask 128", q: "Which classes can use Ley Orb?",
			wantIntent: "item.class_mask",
			wantMain:   []string{"Ley Orb", "Mage"},
			mainNot:    []string{"Name Ley Orb"},
			wantBody:   []string{"AllowableClass", "armor/skill proficiency"},
		},
		{
			name: "item 22011 classes unrestricted mask -1", q: "Which classes can use item 22011?",
			wantIntent: "item.class_mask",
			wantMain:   []string{"No explicit class restriction", "client mask"},
			wantBody:   []string{"AllowableClass = -1"},
		},
		{
			name: "item 22011 can mage allowed", q: "Can a mage use item 22011?",
			wantIntent: "item.class_mask",
			wantMain:   []string{"Allowed by client class mask", "no class restriction recorded"},
			wantBody:   []string{"AllowableClass = -1"},
		},
		{
			name: "item 226885 classes hunter mask 4", q: "Which classes can use item 226885?",
			wantIntent: "item.class_mask",
			wantMain:   []string{"Hunter"},
			mainNot:    []string{"Mage"},
			wantBody:   []string{"Mask 4", "Hunter"},
		},
		{
			name: "item 226885 can mage blocked negative", q: "Can a mage use item 226885?",
			wantIntent: "item.class_mask",
			wantMain:   []string{"Not allowed by client class mask: Mage"},
			mainNot:    []string{"Name Beastmaster"},
			wantBody:   []string{"Hunter"},
		},
		{
			name: "ley orb can hunter blocked negative", q: "Can a hunter use Ley Orb?",
			wantIntent: "item.class_mask",
			wantMain:   []string{"Not allowed by client class mask: Hunter"},
			wantBody:   []string{"Mage"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := wave3AskHTTP(t, store, tc.q)
			validateSchema(t, body, "AskResult")

			status, ok := body["status"].(string)
			if !ok || status != "answered" {
				t.Fatalf("%q: status = %#v, want answered", tc.q, body["status"])
			}
			intent, ok := body["intent"].(string)
			if !ok || intent == "" || intent != tc.wantIntent {
				t.Fatalf("%q: intent = %#v, want %q", tc.q, body["intent"], tc.wantIntent)
			}
			mainStr, ok := body["main"].(string)
			if !ok || strings.TrimSpace(mainStr) == "" {
				t.Fatalf("%q: main empty or non-string: %#v", tc.q, body["main"])
			}
			bodyStr, ok := body["body"].(string)
			if !ok || strings.TrimSpace(bodyStr) == "" {
				t.Fatalf("%q: body empty or non-string: %#v", tc.q, body["body"])
			}
			for _, sub := range tc.wantMain {
				if !strings.Contains(mainStr, sub) {
					t.Errorf("main %q missing %q", mainStr, sub)
				}
			}
			for _, sub := range tc.mainNot {
				if strings.Contains(mainStr, sub) {
					t.Errorf("main %q must not contain %q", mainStr, sub)
				}
			}
			for _, sub := range tc.wantBody {
				if !strings.Contains(bodyStr, sub) {
					t.Errorf("body %q missing %q", bodyStr, sub)
				}
			}
			if prov, ok := body["provenance"].([]any); !ok || len(prov) == 0 {
				t.Errorf("provenance empty: %#v", body["provenance"])
			}
			if layers, ok := body["layers"].([]any); !ok || len(layers) == 0 {
				t.Errorf("layers empty: %#v", body["layers"])
			}
			if trace, ok := body["trace"].([]any); !ok || len(trace) == 0 {
				t.Errorf("trace empty: %#v", body["trace"])
			}

			// Page<->API parity by construction: the API default branch and the
			// HTML surface both call askengine.Headline on this response.
			resp := askengine.Ask(ctx, engStore, tc.q, nil)
			wantMain, wantBody := askengine.Headline(resp)
			if mainStr != wantMain || bodyStr != wantBody {
				t.Errorf("page<->API Headline parity mismatch:\n  JSON main=%q want=%q\n  JSON body=%q want=%q",
					mainStr, wantMain, bodyStr, wantBody)
			}
			t.Logf("q=%q intent=%s main=%q body=%q", tc.q, intent, mainStr, bodyStr)
		})
	}

	t.Run("bare Beastmaster's Bindings conflict stays ambiguous with candidates", func(t *testing.T) {
		body := wave3AskHTTP(t, store, "Can a mage use Beastmaster's Bindings?")
		validateSchema(t, body, "AskResult")
		requireString(t, body, "status", "ambiguous")
		cands, ok := body["candidates"].([]any)
		if !ok || len(cands) < 2 {
			t.Fatalf("expected >=2 linked candidates, got %#v", body["candidates"])
		}
	})

	t.Run("nonexistent explicit item ID is honest not_found", func(t *testing.T) {
		body := wave3AskHTTP(t, store, "Can a mage use item 99999999?")
		validateSchema(t, body, "AskResult")
		requireString(t, body, "status", "not_found")
	})
}
