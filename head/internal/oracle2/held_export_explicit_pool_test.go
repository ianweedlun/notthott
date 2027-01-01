package oracle2_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestHeldExportExplicitPoolWithoutDefaultPool proves
// QueryTrainersInPlaceExportWithPool works from an explicit pool while
// platform.DefaultPool() is nil (the non-HTTP askengine/CLI path).
func TestHeldExportExplicitPoolWithoutDefaultPool(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("ORACLE2_TRAINERS_TEST_PG_DSN"))
	if dsn == "" {
		t.Skip("ORACLE2_TRAINERS_TEST_PG_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open ORACLE2_TRAINERS_TEST_PG_DSN pool: %v", err)
	}
	prev := platform.DefaultPool()
	platform.SetDefaultPool(nil)
	t.Cleanup(func() { platform.SetDefaultPool(prev); pool.Close() })
	if got := platform.DefaultPool(); got != nil {
		t.Fatalf("DefaultPool() = %v, want nil", got)
	}

	var want int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_held_oracle_npcs WHERE origin_key = $1 AND snapshot_id = (SELECT max(snapshot_id) FROM public.pg_held_oracle_npcs WHERE origin_key = $1) AND subname LIKE '%Trainer%'`, heldOriginForTest).Scan(&want); err != nil {
		t.Fatalf("count sidecar trainer npcs: %v", err)
	}
	if want == 0 {
		t.Fatalf("SQL count is 0; real producer snapshot must carry Trainer subnames")
	}

	idx, err := oracle2.QueryTrainersInPlaceExportWithPool(pool, 1, 200, oracle2.TrainerInPlaceFilters{})
	if err != nil {
		t.Fatalf("QueryTrainersInPlaceExportWithPool: %v", err)
	}
	if idx.Total <= 0 {
		t.Errorf("total = %d, want > 0", idx.Total)
	}
	if idx.Total != want {
		t.Errorf("total = %d, want SQL count %d", idx.Total, want)
	}
	if got := platform.DefaultPool(); got != nil {
		t.Fatalf("DefaultPool() after call = %v, want nil", got)
	}

	idx1519, err := oracle2.QueryTrainersInPlaceExportWithPool(pool, 1, 200, oracle2.TrainerInPlaceFilters{Zone: "1519"})
	if err != nil {
		t.Fatalf("QueryTrainersInPlaceExportWithPool zone 1519: %v", err)
	}
	if idx1519.Total != 32 {
		t.Errorf("zone 1519 total = %d, want 32", idx1519.Total)
	}

	idx40, err := oracle2.QueryTrainersInPlaceExportWithPool(pool, 1, 200, oracle2.TrainerInPlaceFilters{Zone: "40"})
	if err != nil {
		t.Fatalf("QueryTrainersInPlaceExportWithPool zone 40: %v", err)
	}
	if idx40.Total != 0 {
		t.Errorf("zone 40 total = %d, want 0", idx40.Total)
	}
}
