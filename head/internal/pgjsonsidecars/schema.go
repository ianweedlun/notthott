package pgjsonsidecars

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Origin keys (full strings, never abbreviated).
const (
	OriginCoverageGaps        = "config-coverage-gaps"
	OriginNPCIcons            = "derived-npc-icons-eglink"
	OriginItemsetClassicDiff  = "diff-itemsets-classic-vs-live"
	ParserVersion             = "pgjsonsidecars-v1"
	ClientBuildForever        = "1.60.1.71619"
	LicenseCurated            = "AGPL-3.0-or-later"
	LicenseDerivedClient      = "Blizzard client data (extracted DB2 rows; game names and text remain Blizzard Entertainment's and are not covered by upstream data licenses)"
	RecordKindCoverageGap     = "coverage_gap"
	RecordKindNPCIconEntry    = "npc_icon_entry"
	RecordKindNPCIconMeta     = "npc_icon_meta"
	RecordKindItemsetDiffSet  = "itemset_classic_diff_set"
	RecordKindItemsetDiffMeta = "itemset_classic_diff_meta"
)

// RegistryEntry is one source_registry row to insert (ON CONFLICT DO NOTHING).
type RegistryEntry struct {
	OriginKey       string
	OriginFamily    string
	Name            string
	LicenseSPDX     string
	AttributionText string
	RepoURL         string
	TrustTier       string
	Notes           string
}

// EnsureRegistry inserts registry rows if absent.
func EnsureRegistry(ctx context.Context, pool *pgxpool.Pool, entries []RegistryEntry) error {
	for _, e := range entries {
		if _, err := pool.Exec(ctx, `
			INSERT INTO public.source_registry
				(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (origin_key) DO NOTHING`,
			e.OriginKey, e.OriginFamily, e.Name, e.LicenseSPDX, e.AttributionText, e.RepoURL, e.TrustTier, e.Notes); err != nil {
			return fmt.Errorf("register origin %s: %w", e.OriginKey, err)
		}
	}
	return nil
}

// DDL creates the five Wave 3A JSON sidecar tables and the run audit table.
// It is idempotent and touches no canonical tables. snapshot_id is BIGINT
// REFERENCES source_snapshots(snapshot_id), matching the Vault schema.
const DDL = `
CREATE TABLE IF NOT EXISTS public.pg_coverage_gaps (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  gap_id TEXT NOT NULL,
  title TEXT,
  layer TEXT,
  scope TEXT,
  status TEXT,
  evidence TEXT,
  impact TEXT,
  sort_idx BIGINT NOT NULL,
  extra_json JSONB NOT NULL DEFAULT '{}'::jsonb,
  PRIMARY KEY (origin_key, gap_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_coverage_gaps_sort ON public.pg_coverage_gaps (origin_key, sort_idx);
CREATE TABLE IF NOT EXISTS public.pg_npc_icon_entries (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  npc_id BIGINT NOT NULL,
  tier TEXT NOT NULL,
  fdid BIGINT NOT NULL,
  sha256 TEXT NOT NULL,
  PRIMARY KEY (origin_key, npc_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_npc_icon_entries_tier ON public.pg_npc_icon_entries (origin_key, tier, npc_id);
CREATE TABLE IF NOT EXISTS public.pg_npc_icon_meta (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  meta_key TEXT NOT NULL,
  meta_value_json JSONB NOT NULL,
  meta_text TEXT,
  PRIMARY KEY (origin_key, meta_key)
);
CREATE TABLE IF NOT EXISTS public.pg_itemset_classic_diff (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  id BIGINT NOT NULL,
  status TEXT NOT NULL,
  name_changed BOOLEAN NOT NULL,
  members_changed BOOLEAN NOT NULL,
  bonus_ids_changed BOOLEAN NOT NULL,
  row_json JSONB NOT NULL,
  PRIMARY KEY (origin_key, id)
);
CREATE INDEX IF NOT EXISTS idx_pg_itemset_classic_diff_status ON public.pg_itemset_classic_diff (origin_key, status, id);
CREATE TABLE IF NOT EXISTS public.pg_itemset_classic_diff_meta (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  meta_key TEXT NOT NULL,
  meta_value_json JSONB NOT NULL,
  meta_text TEXT,
  PRIMARY KEY (origin_key, meta_key)
);
CREATE TABLE IF NOT EXISTS public.pg_jsonsidecar_runs (
  id BIGSERIAL PRIMARY KEY,
  origin_key TEXT NOT NULL,
  table_name TEXT NOT NULL,
  row_count BIGINT NOT NULL,
  content_digest TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_pg_jsonsidecar_runs_origin_table ON public.pg_jsonsidecar_runs (origin_key, table_name, id);
`

// EnsureSchema applies DDL idempotently (outside any transaction).
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, DDL)
	return err
}

// TableNames returns the five sidecar table names in deterministic order.
func TableNames() []string {
	return []string{
		"pg_coverage_gaps",
		"pg_npc_icon_entries",
		"pg_npc_icon_meta",
		"pg_itemset_classic_diff",
		"pg_itemset_classic_diff_meta",
	}
}
