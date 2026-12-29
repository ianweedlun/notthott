package oracle2

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCleanDungeonName(t *testing.T) {
	cases := map[string]string{
		"the Deadmines?": "deadmines",
		"Uldaman":        "uldaman",
		"  Shadowfang Keep ": "shadowfang keep",
	}
	for in, want := range cases {
		if got := cleanDungeonName(in); got != want {
			t.Fatalf("cleanDungeonName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKindsCLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	// Vendor record
	v, err := QueryVendorRecord(ctx, pool, 66)
	if err != nil {
		t.Fatalf("QueryVendorRecord(66): %v", err)
	}
	if v == nil || v.Name == "" || len(v.Stock) == 0 {
		t.Fatalf("unexpected vendor 66: %+v", v)
	}

	// Sold by item 2320 (Coarse Thread): union of the held vendor layers —
	// annot:foreverfraddons item_source.sold_by (124 NPCs) plus world:eglink
	// vendor stock (6 NPCs, all inside sold_by) = 124 since Slice 3 (this
	// assertion pinned the EG-only 6 before the union existed).
	sb, err := QueryVendorsSoldBy(ctx, pool, 2320)
	if err != nil {
		t.Fatalf("QueryVendorsSoldBy(2320): %v", err)
	}
	if len(sb) != 124 {
		t.Fatalf("expected 124 union vendors selling item 2320, got %d", len(sb))
	}
	egSubset := 0
	for _, r := range sb {
		if r.EGObserved && r.InSoldBy {
			egSubset++
		}
	}
	if egSubset != 6 {
		t.Fatalf("expected 6 world:eglink-corroborated rows inside the 124 union for 2320, got %d", egSubset)
	}

	// Item 10284 (Simple Flour): sold_by 25 NPCs; EG's 2 observed vendors are
	// a subset, so the union stays 25 (never the EG-only 2).
	sb10284, err := QueryVendorsSoldBy(ctx, pool, 10284)
	if err != nil {
		t.Fatalf("QueryVendorsSoldBy(10284): %v", err)
	}
	if len(sb10284) != 25 {
		t.Fatalf("expected 25 union vendors selling item 10284, got %d", len(sb10284))
	}
	eg10284 := 0
	for _, r := range sb10284 {
		if r.EGObserved {
			eg10284++
			if !r.InSoldBy {
				t.Errorf("npc %d: EG observed but not in sold_by (expected subset)", r.NPCID)
			}
		}
	}
	if eg10284 != 2 {
		t.Fatalf("expected 2 world:eglink observed rows for 10284, got %d", eg10284)
	}

	// Dungeon record Uldaman (70)
	d, err := QueryDungeonRecord(ctx, pool, 70)
	if err != nil {
		t.Fatalf("QueryDungeonRecord(70): %v", err)
	}
	if d == nil || d.Name != "Uldaman" || d.MinLevel == nil || *d.MinLevel != 41 {
		t.Fatalf("unexpected dungeon 70: %+v", d)
	}

	// Search rows
	vh, err := QueryVendorSearchRows(ctx, pool, "Tharynn", 10)
	if err != nil || len(vh) == 0 {
		t.Fatalf("QueryVendorSearchRows: err=%v len=%d", err, len(vh))
	}
	dh, err := QueryDungeonSearchRows(ctx, pool, "Uldaman", 10)
	if err != nil || len(dh) == 0 {
		t.Fatalf("QueryDungeonSearchRows: err=%v len=%d", err, len(dh))
	}
}
