package oracle2

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestFlightDurationsMigrationSQLIsSidecarOnly(t *testing.T) {
	var codeLines []string
	for _, line := range strings.Split(FlightDurationsMigrationSQL, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "--") {
			continue
		}
		codeLines = append(codeLines, line)
	}
	up := strings.ToUpper(strings.Join(codeLines, "\n"))
	for _, forbidden := range []string{
		"INSERT INTO PUBLIC.STATEMENTS", "UPDATE PUBLIC.STATEMENTS", "UPDATE STATEMENTS",
		"DELETE FROM", "TRUNCATE", "DROP TABLE", "ALTER TABLE", "FIELD_PROVENANCE_MAT",
	} {
		if strings.Contains(up, forbidden) {
			t.Errorf("migration SQL must not contain %q", forbidden)
		}
	}
	for _, want := range []string{"CREATE TABLE IF NOT EXISTS PUBLIC.FLIGHT_DURATIONS", "PRIMARY KEY (FROM_NODE, TO_NODE)", "CHECK (SECONDS > 0)", "FLIGHT_DURATION_SOURCES"} {
		if !strings.Contains(up, want) {
			t.Errorf("migration SQL missing %q", want)
		}
	}
}

// TestFlightDurationsLivePG runs isolated DDL + query checks against a fresh
// scratch database created on the NOTTHOTT_DSN server (skipped without DSN).
func TestFlightDurationsLivePG(t *testing.T) {
	adminDSN := os.Getenv("NOTTHOTT_DSN")
	if adminDSN == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG flight_durations test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	adminCfg, err := pgxpool.ParseConfig(adminDSN)
	if err != nil {
		t.Fatalf("parse admin DSN: %v", err)
	}
	dbName := fmt.Sprintf("flight_q_test_%d", time.Now().UnixNano())
	adminCfg.ConnConfig.Database = "postgres"
	adminPool, err := pgxpool.NewWithConfig(ctx, adminCfg)
	if err != nil {
		t.Fatalf("connect maintenance db: %v", err)
	}
	if _, err := adminPool.Exec(ctx, `CREATE DATABASE "`+dbName+`"`); err != nil {
		adminPool.Close()
		t.Fatalf("create fixture db: %v", err)
	}
	defer func() {
		_, _ = adminPool.Exec(context.Background(), `DROP DATABASE IF EXISTS "`+dbName+`" WITH (FORCE)`)
		adminPool.Close()
	}()

	// Unmigrated database (no flight_durations table): honest Available=false, nil error.
	poolCfg, err := pgxpool.ParseConfig(adminDSN)
	if err != nil {
		t.Fatal(err)
	}
	poolCfg.ConnConfig.Database = dbName
	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	res, err := QueryFlightDurations(ctx, pool, FlightDurationsQuery{From: intPtr(10)})
	if err != nil || res.Available {
		t.Fatalf("pre-migration QueryFlightDurations available=%v err=%v, want available=false err=nil", res.Available, err)
	}

	// Apply migration twice (idempotent DDL inside one tx each).
	for i := 0; i < 2; i++ {
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, FlightDurationsMigrationSQL); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("apply migration run %d: %v", i+1, err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// Table exists but no metadata row yet -> available:false (not loaded), no error.
	res, err = QueryFlightDurations(ctx, pool, FlightDurationsQuery{})
	if err != nil || res.Available {
		t.Fatalf("unloaded table available=%v err=%v, want false/nil", res.Available, err)
	}

	if _, err := pool.Exec(ctx, `
INSERT INTO public.flight_duration_sources (layer, source_url, source_commit, license, input_sha256, pair_count, target_build_note, loaded_at)
VALUES ('world:inflight', 'u', 'c', 'MIT', 'sha', 2, 'note', now())`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `
INSERT INTO public.flight_durations (from_node, to_node, from_name, to_name, seconds, estimated, layer, source_commit, source_sha256)
VALUES (10, 13, 'Sepulcher', 'Undercity', 74, false, 'world:inflight', 'c', 'sha'),
       (11, 13, 'UC2', 'UC', 50, false, 'world:inflight', 'c', 'sha')`); err != nil {
		t.Fatal(err)
	}

	res, err = QueryFlightDurations(ctx, pool, FlightDurationsQuery{From: intPtr(10), To: intPtr(13), Limit: 50})
	if err != nil || !res.Available || res.Total != 1 || len(res.Legs) != 1 || res.Legs[0].Seconds != 74 {
		t.Fatalf("exact query = %+v err=%v", res, err)
	}
	// to-only filter
	res, err = QueryFlightDurations(ctx, pool, FlightDurationsQuery{To: intPtr(13), Limit: 50})
	if err != nil || res.Total != 2 || len(res.Legs) != 2 {
		t.Fatalf("to filter = total %d legs %d err=%v", res.Total, len(res.Legs), err)
	}
	// Limit bound respected
	res, err = QueryFlightDurations(ctx, pool, FlightDurationsQuery{Limit: 1})
	if err != nil || res.Total != 2 || len(res.Legs) != 1 {
		t.Fatalf("limit=1 = total %d legs %d err=%v", res.Total, len(res.Legs), err)
	}
}

func intPtr(v int) *int { return &v }
