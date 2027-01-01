package oracle2

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTrainerProvenancePreservesCJBERLayer(t *testing.T) {
	prov := trainerProvenance(true, true)
	ann, ok := prov["annotation"].(map[string]any)
	if !ok {
		t.Fatalf("annotation provenance missing: %#v", prov["annotation"])
	}
	if ann["layer"] != "annot:cjber" {
		t.Errorf("annotation.layer = %v, want annot:cjber", ann["layer"])
	}
}

func TestQueryTrainerServicesTextTolerantSkill(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("ORACLE2_TRAINERS_TEST_PG_DSN"))
	if dsn == "" {
		t.Skip("ORACLE2_TRAINERS_TEST_PG_DSN not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open ORACLE2_TRAINERS_TEST_PG_DSN pool: %v", err)
	}
	defer pool.Close()

	// Fresh snapshot for this fixture (latest-snapshot-wins in production
	// readers); cleanup deletes exactly its 4 service rows + snapshot row.
	token := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	sum := sha256.Sum256([]byte(token))
	var snapshotID int64
	if err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1, '', '1.60.1.71619', $2, $3, 'test', 4) RETURNING snapshot_id`, heldOracleOriginKey, "/tmp/held-trainers-prov-"+token, hex.EncodeToString(sum[:])).Scan(&snapshotID); err != nil {
		t.Fatalf("create fixture snapshot: %v", err)
	}
	defer func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer ccancel()
		ct, err := pool.Exec(cctx, `DELETE FROM public.pg_held_oracle_trainer_services WHERE snapshot_id = $1`, snapshotID)
		if err != nil {
			t.Errorf("cleanup services: %v", err)
		} else if ct.RowsAffected() != 4 {
			t.Errorf("cleanup services deleted %d rows, want 4 seeded", ct.RowsAffected())
		}
		ct, err = pool.Exec(cctx, `DELETE FROM public.source_snapshots WHERE snapshot_id = $1`, snapshotID)
		if err != nil {
			t.Errorf("cleanup snapshot: %v", err)
		} else if ct.RowsAffected() != 1 {
			t.Errorf("cleanup snapshot deleted %d rows, want 1", ct.RowsAffected())
		}
	}()

	stmts := []struct {
		npcID int64
		spell int64
		skill *string
		rank  int64
	}{
		{1430, 2539, strPtrProv("Cooking"), 10},
		{1430, 2541, strPtrProv("185"), 50},
		{1430, 2544, nil, 75},
		{11031, 3922, strPtrProv("Engineering"), 30},
	}
	for _, s := range stmts {
		if _, err := pool.Exec(ctx, `INSERT INTO public.pg_held_oracle_trainer_services (origin_key, snapshot_id, npc_id, spell_id, rank_text, level, skill, skill_rank, costs_json, entry_sources, rules_version) VALUES ($1, $2, $3, $4, NULL, 1, $5, $6, '{}', 1, 'test')`, heldOracleOriginKey, snapshotID, s.npcID, s.spell, s.skill, s.rank); err != nil {
			t.Fatalf("seed service row %+v: %v", s, err)
		}
	}

	rows, err := queryTrainerServices(ctx, pool, 1430, nil)
	if err != nil {
		t.Fatalf("queryTrainerServices(1430) failed: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}
	if got := rows[0]["skill"]; got != "Cooking" {
		t.Errorf("row[0].skill = %#v (%T), want string \"Cooking\"", got, got)
	}
	if got := rows[1]["skill"]; got != int64(185) {
		t.Errorf("row[1].skill = %#v (%T), want int64(185)", got, got)
	}
	if got := rows[2]["skill"]; got != nil {
		t.Errorf("row[2].skill = %#v (%T), want nil", got, got)
	}

	engRows, err := queryTrainerServices(ctx, pool, 11031, nil)
	if err != nil {
		t.Fatalf("queryTrainerServices(11031) failed: %v", err)
	}
	if len(engRows) != 1 || engRows[0]["skill"] != "Engineering" {
		t.Errorf("11031 skill = %#v, want \"Engineering\"", engRows)
	}
}

func strPtrProv(s string) *string { return &s }
