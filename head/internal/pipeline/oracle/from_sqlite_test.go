package oracle

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

func TestLoadFromSQLiteFixture(t *testing.T) {
	dsn := os.Getenv("PIPELINE_ORACLE_IMPORT_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("PIPELINE_ORACLE_IMPORT_TEST_PG_DSN unset")
	}
	if !strings.Contains(dsn, "127.0.0.1") && !strings.Contains(dsn, "localhost") && !strings.Contains(dsn, "::1") {
		t.Fatalf("refusing non-local PIPELINE_ORACLE_IMPORT_TEST_PG_DSN")
	}

	sqlitePath := filepath.Join(t.TempDir(), "fixture.sqlite")
	sq, err := sql.Open("sqlite", sqlitePath)
	if err != nil {
		t.Fatalf("open fixture sqlite: %v", err)
	}
	stmts := []string{
		`CREATE TABLE oracle_meta (key TEXT, value TEXT)`,
		`INSERT INTO oracle_meta (key, value) VALUES ('rare_target_build', '1.60.1.71619'), ('build', '0.0.0')`,
		`CREATE TABLE oracle_conflicts (kind TEXT, entity_id INTEGER, field TEXT, chosen_layer TEXT, other_layer TEXT, other_value TEXT)`,
		`INSERT INTO oracle_conflicts (kind, entity_id, field, chosen_layer, other_layer, other_value) VALUES ('item', 1, 'name', 'client', 'rare', 'Alt Sword'), ('item', 1, 'name', 'client', 'rare', 'Other Sword')`,
		`CREATE TABLE items (id INTEGER, name TEXT, name_src TEXT, icon_id INTEGER, icon_src TEXT)`,
		`INSERT INTO items (id, name, name_src, icon_id, icon_src) VALUES (1, 'Sword', 'client', 100, 'icon'), (2, NULL, NULL, NULL, NULL), (3, 'Shield', '', NULL, NULL)`,
		`CREATE TABLE npcs (id INTEGER, name TEXT, name_src TEXT, icon_id INTEGER, icon_src TEXT)`,
		`INSERT INTO npcs (id, name, name_src, icon_id, icon_src) VALUES (1, 'Guard', 'client', 200, 'icon'), (2, 'Merchant', 'client', NULL, NULL)`,
		`CREATE TABLE objects (id INTEGER, name TEXT, name_src TEXT, icon_id INTEGER, icon_src TEXT)`,
		`INSERT INTO objects (id, name, name_src, icon_id, icon_src) VALUES (1, 'Chest', 'client', NULL, NULL), (2, NULL, 'client', 300, 'icon')`,
		`CREATE TABLE quests (id INTEGER, name TEXT, name_src TEXT, icon_id INTEGER, icon_src TEXT)`,
		`INSERT INTO quests (id, name, name_src, icon_id, icon_src) VALUES (1, 'Quest One', 'client', NULL, NULL), (2, 'Quest Two', NULL, NULL, NULL)`,
	}
	for _, s := range stmts {
		if _, err := sq.Exec(s); err != nil {
			sq.Close()
			t.Fatalf("fixture stmt %q: %v", s, err)
		}
	}
	if err := sq.Close(); err != nil {
		t.Fatalf("close fixture sqlite: %v", err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	stats, err := LoadFromSQLite(ctx, pool, sqlitePath)
	if err != nil {
		t.Fatalf("LoadFromSQLite: %v", err)
	}
	if stats.TargetBuild != "1.60.1.71619" {
		t.Fatalf("TargetBuild = %q, want 1.60.1.71619", stats.TargetBuild)
	}
	if stats.Statements <= 0 {
		t.Fatalf("Statements = %d, want > 0", stats.Statements)
	}

	var provCount int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.field_provenance_mat`).Scan(&provCount); err != nil {
		t.Fatalf("count field_provenance_mat: %v", err)
	}
	if provCount <= 0 {
		t.Fatalf("field_provenance_mat count = %d, want > 0", provCount)
	}

	var qualCount int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.qualifiers WHERE qualifier = 'conflict_with_layer'`).Scan(&qualCount); err != nil {
		t.Fatalf("count qualifiers: %v", err)
	}
	if qualCount != 2 {
		t.Fatalf("conflict_with_layer qualifiers = %d, want 2", qualCount)
	}

	var c2 int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statements WHERE guid = 'item:1:name:c2'`).Scan(&c2); err != nil {
		t.Fatalf("count c2 statement: %v", err)
	}
	if c2 != 1 {
		t.Fatalf("item:1:name:c2 count = %d, want 1", c2)
	}
}
