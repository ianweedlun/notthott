package pgsidecarbuilddiff

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// DDL creates the six pg_build_diff_* sidecar tables. Idempotent.
const DDL = `
CREATE TABLE IF NOT EXISTS public.pg_build_diff_meta (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  snapshot_a_id BIGINT NOT NULL,
  build_a TEXT NOT NULL,
  build_b TEXT NOT NULL,
  file_name_a TEXT NOT NULL,
  file_name_b TEXT NOT NULL,
  sha256_a TEXT NOT NULL,
  sha256_b TEXT NOT NULL,
  build_key_a TEXT NOT NULL DEFAULT '',
  build_key_b TEXT NOT NULL DEFAULT '',
  total_client_tables INT NOT NULL,
  tables_changed INT NOT NULL,
  tables_unchanged INT NOT NULL,
  compute_ms BIGINT NOT NULL,
  PRIMARY KEY (origin_key)
);
CREATE TABLE IF NOT EXISTS public.pg_build_diff_tables (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  rows_a BIGINT NOT NULL,
  rows_b BIGINT NOT NULL,
  net_delta BIGINT NOT NULL,
  added INT NOT NULL,
  removed INT NOT NULL,
  modified INT NOT NULL,
  label_col TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (origin_key, name)
);
CREATE INDEX IF NOT EXISTS idx_pg_build_diff_tables_changed ON public.pg_build_diff_tables (origin_key, name) WHERE (added + removed + modified) > 0;
CREATE TABLE IF NOT EXISTS public.pg_build_diff_skipped (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  reason TEXT NOT NULL,
  PRIMARY KEY (origin_key, name)
);
CREATE TABLE IF NOT EXISTS public.pg_build_diff_added (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  table_name TEXT NOT NULL,
  id BIGINT NOT NULL,
  label TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (origin_key, table_name, id)
);
CREATE TABLE IF NOT EXISTS public.pg_build_diff_removed (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  table_name TEXT NOT NULL,
  id BIGINT NOT NULL,
  label TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (origin_key, table_name, id)
);
CREATE TABLE IF NOT EXISTS public.pg_build_diff_modified (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  table_name TEXT NOT NULL,
  row_id BIGINT NOT NULL,
  label TEXT NOT NULL DEFAULT '',
  changes_json JSONB NOT NULL,
  spell_id BIGINT NOT NULL DEFAULT 0,
  effect BIGINT NOT NULL DEFAULT 0,
  effect_aura BIGINT NOT NULL DEFAULT 0,
  spell_name TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (origin_key, table_name, row_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_build_diff_modified_table ON public.pg_build_diff_modified (origin_key, table_name, row_id);
`

// EnsureSchema applies DDL idempotently (outside any transaction).
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, DDL)
	return err
}

// TableNames returns the six sidecar table names in deterministic order.
func TableNames() []string {
	return []string{
		"pg_build_diff_meta",
		"pg_build_diff_tables",
		"pg_build_diff_skipped",
		"pg_build_diff_added",
		"pg_build_diff_removed",
		"pg_build_diff_modified",
	}
}
