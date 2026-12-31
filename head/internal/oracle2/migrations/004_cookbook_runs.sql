-- Wave 1 cookbook runs ledger (Vault -> Ledger recipes).
-- Idempotent, additive-only DDL: never touches public.statements,
-- public.qualifiers, public.entities, or public.field_provenance_mat,
-- so the canonical reprohash is unchanged by design.

BEGIN;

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

COMMIT;
