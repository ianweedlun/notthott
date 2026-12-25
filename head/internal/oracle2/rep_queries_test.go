package oracle2

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestLivePGReputationQuestProjections is the live regression test for Q1
// RED-5: reputation_rewards arrays must be queryable as JSONB arrays (or the
// legacy JSON-string shape), so the faction-quest and reputation-quest
// endpoints list the 700 / 2,644 quests instead of a silent zero.
func TestLivePGReputationQuestProjections(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG reputation projection test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	all, err := QueryQuestReputationRows(ctx, pool)
	if err != nil {
		t.Fatalf("QueryQuestReputationRows: %v", err)
	}
	if len(all) != 2644 {
		t.Fatalf("QueryQuestReputationRows returned %d rows, want 2644", len(all))
	}

	fq, err := QueryFactionQuests(ctx, pool, 72)
	if err != nil {
		t.Fatalf("QueryFactionQuests(72): %v", err)
	}
	if len(fq) != 700 {
		t.Fatalf("QueryFactionQuests(72) returned %d rows, want 700", len(fq))
	}
}
