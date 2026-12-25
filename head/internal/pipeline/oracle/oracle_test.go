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
	const wantHash = "de3a7a622dd493e60e0b3f18b6f91bdce5681f955a6d6da5e2c0b6355d132630"
	if rep.ReproHash.ReproHash != wantHash {
		t.Fatalf("reprohash = %s, want %s (counts: stmts=%d ents=%d quals=%d)",
			rep.ReproHash.ReproHash, wantHash, rep.Stats.Statements, rep.Stats.Entities, rep.Stats.Qualifiers)
	}
}
