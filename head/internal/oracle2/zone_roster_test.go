package oracle2

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestParseRosterLevel(t *testing.T) {
	cases := map[string]*int64{
		`[25, 26]`: zoneRosterIntPtr(25),
		`[1, 1]`:   zoneRosterIntPtr(1),
		`17`:       zoneRosterIntPtr(17),
		`null`:     nil,
		``:         nil,
		`[]`:       nil,
	}
	for raw, want := range cases {
		got := parseRosterLevel(raw)
		if (got == nil) != (want == nil) || (got != nil && want != nil && *got != *want) {
			t.Errorf("parseRosterLevel(%q) = %v, want %v", raw, got, want)
		}
	}
}

func zoneRosterIntPtr(v int64) *int64 { return &v }

func TestZoneRosterRefPointers(t *testing.T) {
	lv, tp := int64(21), int64(3)
	n := ZoneRosterRef{ID: "9", Name: "Defias Thug", Level: &lv, Layer: "world:questie", Build: "1.60.1.69893"}
	o := ZoneRosterRef{ID: "1738", Name: "Large Red Sack", Type: &tp, Layer: "world:questie", Build: "1.60.1.69893"}
	if n.Level == nil || *n.Level != 21 || n.Type != nil {
		t.Fatalf("unexpected NPC ref pointers: %+v", n)
	}
	if o.Type == nil || *o.Type != 3 || o.Level != nil {
		t.Fatalf("unexpected object ref pointers: %+v", o)
	}
}

func TestQueryZoneRosterLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG zone roster test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	npcs, objects, err := QueryZoneRoster(ctx, pool, "44")
	if err != nil {
		t.Fatalf("QueryZoneRoster(44): %v", err)
	}
	if len(npcs) != 118 || len(objects) != 58 {
		t.Fatalf("zone 44 roster sizes = %d npcs, %d objects; want 118, 58", len(npcs), len(objects))
	}
	seenNPC := map[string]bool{}
	for _, n := range npcs {
		if seenNPC[n.ID] {
			t.Fatalf("duplicate npc id %s", n.ID)
		}
		seenNPC[n.ID] = true
		if n.Name == "" || n.Level == nil {
			t.Errorf("npc row missing name/level: %+v", n)
		}
		if n.Layer != "world:questie" || n.Build == "" {
			t.Errorf("npc provenance = layer %q build %q, want world:questie + non-empty build", n.Layer, n.Build)
		}
	}
	npcs2, _, err := QueryZoneRoster(ctx, pool, "44")
	if err != nil {
		t.Fatalf("second QueryZoneRoster(44): %v", err)
	}
	for i := range npcs {
		if i > 0 && npcs[i].ID == npcs[i-1].ID {
			t.Fatalf("adjacent duplicate npc id %s", npcs[i].ID)
		}
		if npcs[i].ID != npcs2[i].ID {
			t.Fatalf("non-deterministic order at %d: %s vs %s", i, npcs[i].ID, npcs2[i].ID)
		}
	}
	seenObj := map[string]bool{}
	for _, o := range objects {
		if seenObj[o.ID] {
			t.Fatalf("duplicate object id %s", o.ID)
		}
		seenObj[o.ID] = true
		if o.Name == "" || o.Type == nil {
			t.Errorf("object row missing name/type: %+v", o)
		}
		if o.Layer != "world:questie" {
			t.Errorf("object layer = %q, want world:questie", o.Layer)
		}
	}

	emptyNPCs, emptyObjs, err := QueryZoneRoster(ctx, pool, "999999999")
	if err != nil {
		t.Fatalf("QueryZoneRoster(nonexistent): %v", err)
	}
	if len(emptyNPCs) != 0 || len(emptyObjs) != 0 {
		t.Fatalf("nonexistent zone roster = %d npcs, %d objects, want 0, 0", len(emptyNPCs), len(emptyObjs))
	}
}
