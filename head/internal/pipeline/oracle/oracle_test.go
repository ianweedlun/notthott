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
	// Additive item.allowable_class (25,305 client ItemSparse.AllowableClass rows,
	// source client:ItemSparse.AllowableClass) adds 25,305 base statements on
	// pre-existing item entities (541,684 -> 566,989) without changing any
	// pre-existing statement; RulesVersion stays 1.5.1.
	const wantHash = "d69628cfd741964ae567780c699a2422eecc39870bfd61a416c979c0ffb0ccd7"
	if rep.ReproHash.ReproHash != wantHash {
		t.Fatalf("reprohash = %s, want %s (counts: stmts=%d ents=%d quals=%d)",
			rep.ReproHash.ReproHash, wantHash, rep.Stats.Statements, rep.Stats.Entities, rep.Stats.Qualifiers)
	}
}
