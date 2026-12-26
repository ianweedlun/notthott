package askengine

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

type memStore struct {
	build   string
	records map[string]map[int64]*RecordData
}

func (m *memStore) QueryAreaText(ctx context.Context, text string) (*Response, error) {
	return nil, nil
}

func (m *memStore) BuildMeta(_ context.Context) string { return m.build }

func (m *memStore) GetRecord(_ context.Context, kind string, id int64) (*RecordData, error) {
	byKind, ok := m.records[kind]
	if !ok {
		return nil, ErrLayerUnavailable
	}
	return byKind[id], nil
}

func (m *memStore) SearchRecordsByName(_ context.Context, kind, name string) ([]RecordData, error) {
	byKind, ok := m.records[kind]
	if !ok {
		return nil, ErrLayerUnavailable
	}
	q := strings.ToLower(name)
	var out []RecordData
	for _, r := range byKind {
		if strings.Contains(strings.ToLower(r.Name), q) {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (m *memStore) AllNames(_ context.Context, kind string) ([]Candidate, error) {
	byKind, ok := m.records[kind]
	if !ok {
		return nil, ErrLayerUnavailable
	}
	var out []Candidate
	for _, r := range byKind {
		out = append(out, Candidate{Kind: kind, ID: r.ID, Name: r.Name, Href: kindHref(kind, r.ID)})
	}
	return out, nil
}

func (m *memStore) RankItems(_ context.Context, _ RankRequest) (*RankResult, error) {
	return nil, ErrLayerUnavailable
}

func (m *memStore) QueryArea(_ context.Context, _ AreaRequest) (*ViewPayload, string, string, error) {
	return nil, "", "", ErrLayerUnavailable
}

func (m *memStore) QueryDungeonLevel(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (m *memStore) QueryDungeonTopic(_ context.Context, _, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (m *memStore) QueryItemSet(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (m *memStore) QueryItemSources(_ context.Context, item *RecordData) (*Response, error) {
	return &Response{
		Status:  "partial",
		Intent:  "item.sources",
		Reason:  "drop_sources_not_recorded",
		Entity:  &Entity{Kind: "item", ID: item.ID, Name: item.Name, Href: kindHref("item", item.ID)},
		Missing: []string{"drop_sources"},
	}, nil
}

func (m *memStore) QueryVendorsSoldBy(_ context.Context, _ *RecordData) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (m *memStore) QueryTrainersTaughtBy(_ context.Context, _ *RecordData) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (m *memStore) QueryReputation(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (m *memStore) QueryRareNPCs(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (m *memStore) QueryFlightRoute(_ context.Context, _, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (m *memStore) QueryQuestChain(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (m *memStore) QueryMapLocate(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (m *memStore) QueryDiff(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func sampleMemStore() *memStore {
	return &memStore{
		build: "1.60.1.71619",
		records: map[string]map[int64]*RecordData{
			"item": {
				19019: {
					Kind: "item", ID: 19019, Name: "Thunderfury, Blessed Blade of the Windseeker", Build: "1.60.1.71619",
					Fields: map[string]any{"name": "Thunderfury, Blessed Blade of the Windseeker", "item_level": int64(80), "quality_id": int64(5), "required_level": int64(60), "inventory_type": int64(21), "description": ""},
				},
				39: {
					Kind: "item", ID: 39, Name: "Recruit's Pants", Build: "1.60.1.71619",
					Fields: map[string]any{"name": "Recruit's Pants", "item_level": int64(1), "quality_id": int64(1), "required_level": int64(1), "inventory_type": int64(7), "description": ""},
				},
				17: {
					Kind: "item", ID: 17, Name: "", Build: "1.60.1.71619",
					Fields: map[string]any{},
				},
			},
			"spell": {
				56: {
					Kind: "spell", ID: 56, Name: "Stun", Build: "1.60.1.71619",
					Fields: map[string]any{"name": "Stun", "subtext": "", "description": "Stuns target for $d.", "aura_description": "Stunned."},
				},
			},
		},
	}
}

func TestAskDeterministicIntentsOffline(t *testing.T) {
	ctx := context.Background()
	st := sampleMemStore()

	// Item fact
	r := Ask(ctx, st, "What is the item level of item 19019?", nil)
	if r.Status != "answered" || r.Intent != "item.fact" || r.Fields["item_level"] != int64(80) {
		t.Fatalf("unexpected item.fact: %+v", r)
	}

	// Empty text vs missing distinction
	rEmpty := Ask(ctx, st, "What is the description of item 39?", nil)
	if rEmpty.Status != "partial" || len(rEmpty.EmptyText) != 1 || rEmpty.EmptyText[0] != "description" || len(rEmpty.Missing) != 0 {
		t.Fatalf("expected empty_text=[description], got %+v", rEmpty)
	}
	rMiss := Ask(ctx, st, "What is the description of item 17?", nil)
	if rMiss.Status != "partial" || len(rMiss.Missing) != 1 || rMiss.Missing[0] != "description" || len(rMiss.EmptyText) != 0 {
		t.Fatalf("expected missing=[description], got %+v", rMiss)
	}

	// Compare mixed types -> clarify
	rMix := Ask(ctx, st, "Compare item 39 and spell 56.", nil)
	if rMix.Status != "clarify" || rMix.Reason != "mixed_entity_types_not_supported" {
		t.Fatalf("expected mixed_entity_types_not_supported clarify, got %+v", rMix)
	}

	// Compare two items + "the other one" follow-up
	sess := &SessionState{Version: 1}
	rCmp := Ask(ctx, st, "Compare item 39 and item 19019.", sess)
	if rCmp.Status != "answered" || rCmp.Intent != "compare.items" || len(rCmp.Entities) != 2 {
		t.Fatalf("unexpected compare.items: %+v", rCmp)
	}
	rFollow := Ask(ctx, st, "What about its item level?", rCmp.Session)
	if rFollow.Status != "answered" || rFollow.SessionEvent != "followup" || rFollow.Entity.ID != 19019 {
		t.Fatalf("unexpected followup: %+v", rFollow)
	}
	rCorr := Ask(ctx, st, "Actually, what about the required level?", rFollow.Session)
	if rCorr.Status != "answered" || rCorr.SessionEvent != "correction" || rCorr.Fields["required_level"] != int64(60) {
		t.Fatalf("unexpected correction: %+v", rCorr)
	}
}

func TestOracle2StoreLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG askengine test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	store := NewOracle2Store(pool)

	r := Ask(ctx, store, "What is the item level of item 19019?", nil)
	if r.Status != "answered" || r.Intent != "item.fact" || r.Fields["item_level"] != int64(80) {
		t.Fatalf("live PG item 19019 failed: %+v", r)
	}

	rq := Ask(ctx, store, "Tell me about quest 93.", nil)
	if rq.Status != "answered" || rq.Intent != "quest.fact" || rq.Fields["title"] != "Dusky Crab Cakes" {
		t.Fatalf("live PG quest 93 failed: %+v", rq)
	}

	ra := Ask(ctx, store, "Quests in Duskwood", nil)
	if ra.Status != "answered" || ra.Intent != "area" || ra.View == nil || ra.View.Zone == nil || ra.View.Zone.ID != 10 {
		t.Fatalf("live PG area Duskwood failed: %+v", ra)
	}
}
