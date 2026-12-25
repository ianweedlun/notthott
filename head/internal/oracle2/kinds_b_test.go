package oracle2

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestIsKindB(t *testing.T) {
	for _, k := range []string{"zone", "faction", "reputation"} {
		if !IsKindB(k) {
			t.Errorf("IsKindB(%q) = false, want true", k)
		}
	}
	for _, k := range []string{"item", "spell", "dungeon", ""} {
		if IsKindB(k) {
			t.Errorf("IsKindB(%q) = true, want false", k)
		}
	}
}

func TestKindBLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG kind_b test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	// Only run if zone/faction/reputation are loaded in this DB
	counts, err := QueryEntityCounts(ctx, pool)
	if err != nil {
		t.Fatalf("QueryEntityCounts: %v", err)
	}
	if counts["zone"] == 0 || counts["faction"] == 0 || counts["reputation"] == 0 {
		t.Skipf("DB has no kind_b entities loaded yet (zone=%d faction=%d reputation=%d)",
			counts["zone"], counts["faction"], counts["reputation"])
	}

	zRec, err := QueryKindBRecord(ctx, pool, "zone", "44")
	if err != nil || zRec == nil {
		t.Fatalf("QueryKindBRecord(zone, 44): rec=%v err=%v", zRec, err)
	}
	if zRec.Name != "Redridge Mountains" {
		t.Errorf("zone 44 name = %q, want Redridge Mountains", zRec.Name)
	}

	fRec, err := QueryKindBRecord(ctx, pool, "faction", "72")
	if err != nil || fRec == nil {
		t.Fatalf("QueryKindBRecord(faction, 72): rec=%v err=%v", fRec, err)
	}
	if fRec.Name != "Stormwind" {
		t.Errorf("faction 72 name = %q, want Stormwind", fRec.Name)
	}

	rRec, err := QueryKindBRecord(ctx, pool, "reputation", "72")
	if err != nil || rRec == nil {
		t.Fatalf("QueryKindBRecord(reputation, 72): rec=%v err=%v", rRec, err)
	}

	hits, err := SearchKindB(ctx, pool, "zone", "Redridge", 10)
	if err != nil || len(hits) == 0 {
		t.Fatalf("SearchKindB(zone, Redridge): hits=%v err=%v", hits, err)
	}
}
