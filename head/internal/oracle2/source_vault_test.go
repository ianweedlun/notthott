package oracle2

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Hermetic gate: the embedded migration must carry the exact canonical
// table/view contract UI readers code against (003_source_vault.sql).
func TestSourceVaultMigrationSQLContract(t *testing.T) {
	for _, want := range []string{
		"CREATE TABLE IF NOT EXISTS public.source_registry",
		"CREATE TABLE IF NOT EXISTS public.source_snapshots",
		"CREATE TABLE IF NOT EXISTS public.source_records",
		"CREATE TABLE IF NOT EXISTS public.statement_assertions",
		"CREATE TABLE IF NOT EXISTS public.assertion_references",
		"CREATE TABLE IF NOT EXISTS public.assertion_qualifiers",
		"CREATE TABLE IF NOT EXISTS public.dungeon_floor_maps",
		"CREATE TABLE IF NOT EXISTS public.source_domain_stats",
		"CREATE TABLE IF NOT EXISTS public.camping_objects",
		"CREATE TABLE IF NOT EXISTS public.crafting_station_links",
		"CREATE OR REPLACE VIEW public.v_source_corroboration",
		"CREATE OR REPLACE VIEW public.v_fact_conflicts",
		"CREATE OR REPLACE VIEW public.v_fact_conflict_details",
		"CREATE OR REPLACE VIEW public.v_domain_coverage",
		"origin_family",
		"ON DELETE CASCADE",
	} {
		if !strings.Contains(SourceVaultMigrationSQL, want) {
			t.Errorf("SourceVaultMigrationSQL missing %q", want)
		}
	}
	// Additive-only: the migration must never drop or alter canonical tables.
	for _, banned := range []string{
		"DROP TABLE public.statements",
		"DROP TABLE IF EXISTS public.statements",
		"TRUNCATE public.statements",
		"ALTER TABLE public.statements",
		"TRUNCATE public.entities",
	} {
		if strings.Contains(SourceVaultMigrationSQL, banned) {
			t.Errorf("SourceVaultMigrationSQL must not contain %q", banned)
		}
	}
}

// Live gate (skipped without NOTTHOTT_DSN): applying the schema twice is
// idempotent, and ReplaceLiftedReferencesAndRefresh only touches lifted: rows.
func TestSourceVaultLiveApplyAndReferences(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG source_vault test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pool: %v", err)
	}
	defer pool.Close()
	if err := ApplySourceVaultSchema(ctx, pool); err != nil {
		t.Fatalf("apply #1: %v", err)
	}
	if err := ApplySourceVaultSchema(ctx, pool); err != nil {
		t.Fatalf("apply #2 (idempotency): %v", err)
	}
	// Seed one non-lifted and one lifted reference row directly (test DB only).
	if _, err := pool.Exec(ctx, `INSERT INTO public.references_ (guid, ref_url, ref_note)
		VALUES ('legacy:keep', 'https://example.invalid/keep', 'keep')
		ON CONFLICT (guid) DO NOTHING`); err != nil {
		t.Fatalf("seed legacy ref: %v", err)
	}
	refs := []ReferenceInput{
		{GUID: "lifted:item:1:spell_trigger:2:0", RefURL: "https://example.invalid/src", RefNote: "test"},
		{GUID: "lifted:item:1:spell_trigger:2:0", RefURL: "https://example.invalid/dup", RefNote: "dup dropped"},
	}
	if err := ReplaceLiftedReferencesAndRefresh(ctx, pool, refs); err != nil {
		t.Fatalf("replace lifted refs: %v", err)
	}
	if err := ReplaceLiftedReferencesAndRefresh(ctx, pool, refs); err != nil {
		t.Fatalf("replace lifted refs #2: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.references_ WHERE guid LIKE 'lifted:%'`).Scan(&n); err != nil {
		t.Fatalf("count lifted refs: %v", err)
	}
	if n != 1 {
		t.Errorf("lifted refs = %d, want 1 (deduped)", n)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.references_ WHERE guid='legacy:keep'`).Scan(&n); err != nil {
		t.Fatalf("count legacy refs: %v", err)
	}
	if n != 1 {
		t.Errorf("legacy refs = %d, want 1 (untouched)", n)
	}
	if err := ReplaceLiftedReferencesAndRefresh(ctx, pool, []ReferenceInput{{GUID: "bogus:1"}}); err == nil {
		t.Errorf("non-lifted guid accepted, want error")
	}
	// Cleanup test rows so live DBs stay pristine.
	_, _ = pool.Exec(ctx, `DELETE FROM public.references_ WHERE guid LIKE 'lifted:%' OR guid='legacy:keep'`)
}
