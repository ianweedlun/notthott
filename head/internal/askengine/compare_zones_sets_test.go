package askengine

import (
	"context"
	"strings"
	"testing"
)

func TestCompareZonesAndSets(t *testing.T) {
	st := &memStore{records: map[string]map[int64]*RecordData{
		"zone": {
			1: {Kind: "zone", ID: 1, Name: "Northwood", Fields: map[string]any{"name": "Northwood", "continent_uimap_name": "Test Continent"}},
			2: {Kind: "zone", ID: 2, Name: "Southwood", Fields: map[string]any{"name": "Southwood", "continent_uimap_name": "Test Continent"}},
			3: {Kind: "zone", ID: 3, Name: "Northwood"},
		},
		"item_set": {
			1:   {Kind: "item_set", ID: 1, Name: "First Outfit", Fields: map[string]any{"piece_count": 2, "required_skill": 0, "required_skill_rank": 0}},
			121: {Kind: "item_set", ID: 121, Name: "Second Outfit", Fields: map[string]any{"piece_count": 3, "required_skill": 0, "required_skill_rank": 0}},
		},
	}}
	ctx := context.Background()
	for _, tc := range []struct {
		query, intent, kind, mode string
		rightID                   int64
	}{
		{"compare zone 1 and 2", "compare.zones", "zone", "zones", 2},
		{"compare zones 1 and zones Southwood", "compare.zones", "zone", "zones", 2},
		{"compare sets 1 and 121", "compare.sets", "item_set", "sets", 121},
		{"compare item sets 1 and item sets 121", "compare.sets", "item_set", "sets", 121},
		{"compare set 1 and 121", "compare.sets", "item_set", "sets", 121},
	} {
		t.Run(tc.query, func(t *testing.T) {
			r := Ask(ctx, st, tc.query, nil)
			if r.Status != "answered" || r.Intent != tc.intent || r.View == nil || r.View.Kind != "compare_records" || r.View.Mode != tc.mode {
				t.Fatalf("expected answered %s with compare_records/%s, got %+v", tc.intent, tc.mode, r)
			}
			if len(r.Entities) != 2 || r.Entities[0].Kind != tc.kind || r.Entities[1].Kind != tc.kind || r.Entities[0].ID != 1 || r.Entities[1].ID != tc.rightID {
				t.Fatalf("wrong comparison entities: %+v", r.Entities)
			}
			main, _ := Headline(r)
			for _, e := range r.Entities {
				if !strings.Contains(main, e.Name) {
					t.Fatalf("headline %q omits %q", main, e.Name)
				}
			}
		})
	}
	for _, q := range []string{"compare zone 1 and spell 2", "compare zone 1 and item 2", "compare zone 1 and sets 2", "compare sets 1 and item 121"} {
		t.Run(q, func(t *testing.T) {
			r := Ask(ctx, st, q, nil)
			if r.Status != "clarify" || r.Reason != "mixed_entity_types_not_supported" || r.View != nil {
				t.Fatalf("mixed comparison must clarify, got %+v", r)
			}
		})
	}
	t.Run("unknown zone", func(t *testing.T) {
		r := Ask(ctx, st, "compare zones 1 and 42", nil)
		if r.Status != "not_found" || r.Intent != "compare.zones" || r.View != nil {
			t.Fatalf("unknown zone must not compare, got %+v", r)
		}
	})
	t.Run("ambiguous zone", func(t *testing.T) {
		r := Ask(ctx, st, "compare zones Northwood and Southwood", nil)
		if r.Status != "ambiguous" || r.Intent != "compare.zones" || len(r.Candidates) != 2 {
			t.Fatalf("ambiguous zones must retain candidates, got %+v", r)
		}
		for _, c := range r.Candidates {
			if c.Kind != "zone" || !strings.HasPrefix(c.Href, "/zones/") {
				t.Fatalf("wrong zone candidate: %+v", c)
			}
		}
	})
	t.Run("frozen bare item comparison", func(t *testing.T) {
		q := "compare 14047 and 25"
		if r, ok := compareGenericBranch(ctx, st, q); ok {
			t.Fatalf("generic comparison intercepted frozen item query: %+v", r)
		}
		if r := Ask(ctx, st, q, nil); r.Intent != "compare.items" {
			t.Fatalf("frozen item query routed to %q", r.Intent)
		}
	})
}
