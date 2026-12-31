package cookbook

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SchemaDDL is identical to migrations/004_cookbook_runs.sql. EnsureSchema
// applies it idempotently so an apply run works even before the migration
// file has been run manually.
const SchemaDDL = `
CREATE TABLE IF NOT EXISTS public.cookbook_runs (
  run_id           BIGSERIAL PRIMARY KEY,
  recipe_key       TEXT NOT NULL,
  recipe_version   TEXT NOT NULL,
  origin_key       TEXT NOT NULL,
  snapshot_id      BIGINT NOT NULL,
  assertion_count  BIGINT NOT NULL,
  assertion_digest TEXT NOT NULL,
  code_sha         TEXT NOT NULL DEFAULT '',
  applied          BOOLEAN NOT NULL DEFAULT false,
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_cookbook_runs_origin_snap
  ON public.cookbook_runs (origin_key, snapshot_id);
`

// EnsureSchema creates cookbook_runs if absent (outside any recipe tx).
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, SchemaDDL)
	return err
}
