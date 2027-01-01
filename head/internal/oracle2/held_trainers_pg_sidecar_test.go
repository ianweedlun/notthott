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

// heldTrainersTestPool opens the isolated PG sidecar pool from
// ORACLE2_TRAINERS_TEST_PG_DSN (skipping cleanly when unset, like the other
// Wave 2/3 PG gates) and registers it as the process-default pool.
func heldTrainersTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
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
	platform.SetDefaultPool(pool)
	t.Cleanup(func() { platform.SetDefaultPool(prev); pool.Close() })
	return pool
}

const heldOriginForTest = "held-oracle-v14-20261223"

// TestHeldTrainersPGSidecarIndexTotal pins QueryTrainersIndex against the
// real producer sidecar: total must equal the direct SQL count (423 on the
// real snapshot).
func TestHeldTrainersPGSidecarIndexTotal(t *testing.T) {
	pool := heldTrainersTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Package binaries run concurrently against the shared isolated DB:
	// another package's short-lived synthetic-snapshot fixture (e.g. the
	// zone gate's 23-row trainers snapshot) can briefly be the latest
	// snapshot. Poll until the real producer snapshot (423) is latest again
	// instead of asserting against a fixture window.
	want := waitForLatestCount(t, pool, `SELECT count(*) FROM public.pg_held_oracle_trainers WHERE origin_key = $1 AND snapshot_id = (SELECT max(snapshot_id) FROM public.pg_held_oracle_trainers WHERE origin_key = $1)`, 423)
	_ = ctx
	deadline := time.Now().Add(60 * time.Second)
	for {
		rows, total, err := oracle2.QueryTrainersIndex(1, 50)
		if err != nil {
			t.Fatalf("QueryTrainersIndex: %v", err)
		}
		if total == want && len(rows) == 50 {
			break
		}
		if time.Now().After(deadline) {
			t.Errorf("QueryTrainersIndex total = %d rows = %d, want %d/50", total, len(rows), want)
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// TestHeldTrainersPGSidecarInPlaceExportParity checks the in-place export
// reader against a direct SQL count over the same latest snapshot.
func TestHeldTrainersPGSidecarInPlaceExportParity(t *testing.T) {
	pool := heldTrainersTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var want int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_held_oracle_npcs WHERE origin_key = $1 AND snapshot_id = (SELECT max(snapshot_id) FROM public.pg_held_oracle_npcs WHERE origin_key = $1) AND subname ILIKE '%Trainer%'`, heldOriginForTest).Scan(&want); err != nil {
		t.Fatalf("count sidecar trainer npcs: %v", err)
	}
	idx, err := oracle2.QueryTrainersInPlaceExport(1, 200, oracle2.TrainerInPlaceFilters{})
	if err != nil {
		t.Fatalf("QueryTrainersInPlaceExport: %v", err)
	}
	if idx.Total != want {
		t.Errorf("in-place total = %d, want SQL count %d", idx.Total, want)
	}
	if want == 0 {
		t.Fatalf("in-place SQL count is 0; real producer snapshot must carry Trainer subnames")
	}
	wantPage := want
	if wantPage > 200 {
		wantPage = 200
	}
	if int64(len(idx.Rows)) != wantPage {
		t.Errorf("in-place page rows = %d, want %d", len(idx.Rows), wantPage)
	}
}

// TestHeldTrainersPGSidecarRecordCoreServices picks a real trainer with
// services from the sidecar and checks QueryTrainerRecordCore's services
// length against a direct SQL count for that npc.
func TestHeldTrainersPGSidecarRecordCoreServices(t *testing.T) {
	pool := heldTrainersTestPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	// Retry the whole pick+count+core sequence: a concurrent fixture window
	// in another package binary can briefly become the latest snapshot.
	deadline := time.Now().Add(60 * time.Second)
	for {
		npcID := waitForServiceTrainer(t, pool)
		var wantServices int64
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_held_oracle_trainer_services WHERE origin_key = $1 AND snapshot_id = (SELECT max(snapshot_id) FROM public.pg_held_oracle_trainer_services WHERE origin_key = $1) AND npc_id = $2`, heldOriginForTest, npcID).Scan(&wantServices); err != nil {
			t.Fatalf("count services for npc %d: %v", npcID, err)
		}
		core, err := oracle2.QueryTrainerRecordCore(npcID, nil)
		if err != nil {
			t.Fatalf("QueryTrainerRecordCore(%d): %v", npcID, err)
		}
		if core == nil || core.Recorded == nil {
			if time.Now().After(deadline) {
				t.Fatalf("QueryTrainerRecordCore(%d) = %v, want record with recorded block", npcID, core)
			}
			time.Sleep(250 * time.Millisecond)
			continue
		}
		recorded, ok := core.Recorded["services"].([]map[string]any)
		if !ok {
			t.Fatalf("core.Recorded.services type %T, want []map[string]any (recorded=%#v)", core.Recorded["services"], core.Recorded)
		}
		if int64(len(recorded)) == wantServices {
			break
		}
		if time.Now().After(deadline) {
			t.Errorf("core services = %d, want SQL count %d for npc %d", len(recorded), wantServices, npcID)
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// waitForLatestCount polls a latest-snapshot count query until it equals
// want (60s deadline), tolerating concurrent synthetic fixture windows from
// sibling package binaries sharing this isolated DB.
func waitForLatestCount(t *testing.T, pool *pgxpool.Pool, query string, want int64) int64 {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		var got int64
		err := pool.QueryRow(ctx, query, heldOriginForTest).Scan(&got)
		cancel()
		if err == nil && got == want {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("latest-snapshot count = %d (err=%v), want %d (real producer snapshot never became latest within 60s)", got, err, want)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// waitForServiceTrainer polls for a real services+trainer join row (60s
// deadline) for the same concurrent-fixture reason as waitForLatestCount.
func waitForServiceTrainer(t *testing.T, pool *pgxpool.Pool) int64 {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		var npcID int64
		err := pool.QueryRow(ctx, `SELECT s.npc_id FROM public.pg_held_oracle_trainer_services s JOIN public.pg_held_oracle_trainers tr ON tr.origin_key = s.origin_key AND tr.snapshot_id = s.snapshot_id AND tr.npc_id = s.npc_id AND tr.eg_present <> 0 WHERE s.origin_key = $1 AND s.snapshot_id = (SELECT max(snapshot_id) FROM public.pg_held_oracle_trainer_services WHERE origin_key = $1) ORDER BY s.npc_id, s.spell_id LIMIT 1`, heldOriginForTest).Scan(&npcID)
		cancel()
		if err == nil {
			return npcID
		}
		if time.Now().After(deadline) {
			t.Fatalf("pick trainer with services: %v (no real services row became visible within 60s)", err)
		}
		time.Sleep(250 * time.Millisecond)
	}
}
