package pgsidecar

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Wave2DDL creates the five Wave 2 sidecar tables and the run audit table.
// It is idempotent and touches no canonical tables.
const Wave2DDL = `
CREATE TABLE IF NOT EXISTS public.pg_spell_class_options (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  row_id BIGINT NOT NULL,
  spell_id BIGINT NOT NULL,
  spell_class_set BIGINT NOT NULL,
  mask_0 BIGINT NOT NULL,
  mask_1 BIGINT NOT NULL,
  mask_2 BIGINT NOT NULL,
  mask_3 BIGINT NOT NULL,
  PRIMARY KEY (snapshot_id, row_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_spell_class_options_set ON public.pg_spell_class_options (origin_key, spell_class_set, spell_id);
CREATE INDEX IF NOT EXISTS idx_pg_spell_class_options_spell ON public.pg_spell_class_options (origin_key, spell_id, row_id);
CREATE TABLE IF NOT EXISTS public.pg_spell_level (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  row_id BIGINT NOT NULL,
  spell_id BIGINT NOT NULL,
  spell_level BIGINT NOT NULL,
  base_level BIGINT NOT NULL,
  max_level BIGINT NOT NULL,
  difficulty_id BIGINT NOT NULL,
  PRIMARY KEY (snapshot_id, row_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_spell_level_spell ON public.pg_spell_level (origin_key, spell_id, difficulty_id, row_id);
CREATE TABLE IF NOT EXISTS public.pg_item_sparse_faction (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  item_id BIGINT NOT NULL,
  min_faction_id BIGINT NOT NULL,
  min_reputation BIGINT NOT NULL,
  PRIMARY KEY (snapshot_id, item_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_item_sparse_faction_min ON public.pg_item_sparse_faction (origin_key, min_faction_id, item_id);
CREATE TABLE IF NOT EXISTS public.pg_spell_rank_base (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  spell_id BIGINT NOT NULL,
  name TEXT NOT NULL,
  subtext TEXT NOT NULL,
  spell_level BIGINT NOT NULL,
  PRIMARY KEY (snapshot_id, spell_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_spell_rank_base_spell ON public.pg_spell_rank_base (origin_key, spell_id);
CREATE TABLE IF NOT EXISTS public.pg_spell_rank_effect (
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT NOT NULL REFERENCES public.source_snapshots(snapshot_id) ON DELETE CASCADE,
  source_pk BIGINT NOT NULL,
  spell_id BIGINT NOT NULL,
  effect BIGINT NOT NULL,
  effect_index BIGINT NOT NULL,
  base_val DOUBLE PRECISION,
  second_val DOUBLE PRECISION,
  die_sides BIGINT,
  coef DOUBLE PRECISION,
  PRIMARY KEY (snapshot_id, source_pk)
);
CREATE INDEX IF NOT EXISTS idx_pg_spell_rank_effect_spell ON public.pg_spell_rank_effect (origin_key, spell_id, effect_index, source_pk);
CREATE TABLE IF NOT EXISTS public.pg_wave2_runs (
  run_id BIGSERIAL PRIMARY KEY,
  recipe_key TEXT NOT NULL,
  origin_key TEXT NOT NULL,
  snapshot_id BIGINT,
  row_count BIGINT NOT NULL DEFAULT 0,
  content_digest TEXT NOT NULL DEFAULT '',
  applied BOOLEAN NOT NULL DEFAULT false,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_pg_wave2_runs_origin_snap ON public.pg_wave2_runs (origin_key, snapshot_id);
`

// EnsureWave2Schema applies Wave2DDL idempotently (outside any recipe tx).
func EnsureWave2Schema(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, Wave2DDL)
	return err
}

const clientDB2LicenseFallback = "Blizzard client data (extracted DB2 rows; game names and text remain Blizzard Entertainment's and are not covered by upstream data licenses)"

const wave2Attribution = "In-house extracted client DB2 rows for sidecar dictionaries, pinned to target client build."

// RegistryOrigins are the five Wave 2 origin keys and display names.
var RegistryOrigins = []struct {
	OriginKey string
	Name      string
}{
	{"client-db2-spell-class-options", "Client DB2 SpellClassOptions sidecar"},
	{"client-db2-spell-levels", "Client DB2 SpellLevels sidecar"},
	{"client-db2-item-sparse-faction", "Client DB2 ItemSparse faction sidecar"},
	{"client-db2-spell-rank-forever", "Client DB2 spell rank (forever) sidecar"},
	{"client-db2-spell-rank-classic", "Client DB2 spell rank (classic) sidecar"},
}

// EnsureWave2Registry registers the Wave 2 origins. It copies license and
// trust basis from client-db2-item-pet-food when present, otherwise uses
// the literal fallback values matching the existing client-dict ingest.
func EnsureWave2Registry(ctx context.Context, pool *pgxpool.Pool) error {
	for _, o := range RegistryOrigins {
		tag, err := pool.Exec(ctx, `
			INSERT INTO public.source_registry
				(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
			SELECT $1, 'client-db2', $2, license_spdx, $3, repo_url, trust_tier, notes
			  FROM public.source_registry
			 WHERE origin_key = 'client-db2-item-pet-food'
			ON CONFLICT (origin_key) DO NOTHING`, o.OriginKey, o.Name, wave2Attribution)
		if err != nil {
			return fmt.Errorf("register origin %s: %w", o.OriginKey, err)
		}
		if tag.RowsAffected() > 0 {
			continue
		}
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM public.source_registry WHERE origin_key = $1)`, o.OriginKey).Scan(&exists); err != nil {
			return err
		}
		if exists {
			continue
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO public.source_registry
				(origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
			VALUES ($1, 'client-db2', $2, $3, $4, '', 'client_verified', '')
			ON CONFLICT (origin_key) DO NOTHING`,
			o.OriginKey, o.Name, clientDB2LicenseFallback, wave2Attribution); err != nil {
			return fmt.Errorf("register origin fallback %s: %w", o.OriginKey, err)
		}
	}
	return nil
}

// TableNames returns the five sidecar table names in spec order.
func TableNames() []string {
	out := make([]string, 0, len(Specs))
	for _, s := range Specs {
		out = append(out, s.Name)
	}
	return out
}
