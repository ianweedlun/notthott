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

	// Sold by item 2320 (Coarse Thread) -> 6 vendors
	sb, err := QueryVendorsSoldBy(ctx, pool, 2320)
	if err != nil {
		t.Fatalf("QueryVendorsSoldBy(2320): %v", err)
	}
	if len(sb) != 6 {
		t.Fatalf("expected 6 vendors selling item 2320, got %d", len(sb))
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
