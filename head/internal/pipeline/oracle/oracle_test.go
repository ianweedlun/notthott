package oracle

import (
	"context"
	"os"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

func TestBuildToPGCanonicalReprohash(t *testing.T) {
	dsn := os.Getenv("S5_VERIFY_DSN")
	if dsn == "" {
		t.Skip("S5_VERIFY_DSN not set")
	}
	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("OpenPool: %v", err)
	}
	defer pool.Close()

	rep, err := BuildToPG(ctx, pool, Options{
		QuestieDir: "/home/ian/notthott-data/questiedb-clean-5a68449a377a",
	})
	if err != nil {
		t.Fatalf("BuildToPG: %v", err)
	}
	t.Logf("stats=%+v reprohash=%+v", rep.Stats, rep.ReproHash)
	// Partial-cookbook hash: the oracle package alone registers zone, faction,
	// reputation, vendor and dungeon; spell and item_set register from their own
	// packages (imported by cmd/notthott), so this build excludes them. The full
	// cookbook hash is recorded in head/README.md.
	const wantHash = "a3866204fa991b1973b15976980c1529e4166b2167225e75b51cf1e5c7fc481e"
	if rep.ReproHash.ReproHash != wantHash {
		t.Fatalf("reprohash = %s, want %s (counts: stmts=%d ents=%d quals=%d)",
			rep.ReproHash.ReproHash, wantHash, rep.Stats.Statements, rep.Stats.Entities, rep.Stats.Qualifiers)
	}
}
