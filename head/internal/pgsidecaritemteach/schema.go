// Package pgsidecaritemteach builds the derived pg_item_recipe_teach_* and
// pg_spell_learn_edge sidecars PG-to-PG from public.statements. Pure
// pg_* sidecars: canonical statements/qualifiers/entities are never written,
// so the reprohash is untouched.
package pgsidecaritemteach

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

const ddl = `
CREATE TABLE IF NOT EXISTS public.pg_item_recipe_teach_item (
  item_id BIGINT PRIMARY KEY,
  spell_ids BIGINT[] NOT NULL,
  declared_count INTEGER NOT NULL,
  attribution TEXT NOT NULL,
  source TEXT NOT NULL,
  target_build TEXT NOT NULL,
  slice_build TEXT NOT NULL,
  client_corroboration TEXT NOT NULL,
  layer TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS public.pg_item_recipe_teach_link (
  item_id BIGINT NOT NULL,
  spell_id BIGINT NOT NULL,
  target_build TEXT NOT NULL,
  PRIMARY KEY (item_id, spell_id)
);
CREATE INDEX IF NOT EXISTS idx_pg_item_recipe_teach_link_spell ON public.pg_item_recipe_teach_link (spell_id, item_id) INCLUDE (target_build);
CREATE TABLE IF NOT EXISTS public.pg_spell_learn_edge (
  item_id BIGINT NOT NULL,
  spell_id BIGINT NOT NULL,
  required_level BIGINT NOT NULL,
  icon_id BIGINT NOT NULL,
  item_effect_id BIGINT NOT NULL,
  layer TEXT NOT NULL,
  source TEXT NOT NULL,
  target_build TEXT NOT NULL,
  seq BIGINT NOT NULL,
  PRIMARY KEY (item_id, seq)
);
CREATE INDEX IF NOT EXISTS idx_pg_spell_learn_edge_item ON public.pg_spell_learn_edge (item_id, seq) INCLUDE (spell_id, required_level, icon_id, item_effect_id, layer, source, target_build);
CREATE INDEX IF NOT EXISTS idx_pg_spell_learn_edge_spell ON public.pg_spell_learn_edge (spell_id, item_id);
`

// Tables lists the sidecar tables in rebuild order.
var Tables = []string{"pg_item_recipe_teach_item", "pg_item_recipe_teach_link", "pg_spell_learn_edge"}

// EnsureSchema creates the sidecar tables/indexes idempotently.
func EnsureSchema(ctx context.Context, pool *pgxpool.Pool) error {
	if pool == nil {
		return nil
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727271)`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, ddl); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Counts returns row counts of the three sidecar tables (0 for absent tables).
func Counts(ctx context.Context, pool *pgxpool.Pool) (map[string]int64, error) {
	out := map[string]int64{}
	for _, t := range Tables {
		out[t] = 0
	}
	if pool == nil {
		return out, nil
	}
	for _, t := range Tables {
		var n int64
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass('public.' || $1) IS NOT NULL`, t).Scan(&exists); err != nil {
			return out, err
		}
		if !exists {
			continue
		}
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.`+t).Scan(&n); err != nil {
			return out, err
		}
		out[t] = n
	}
	return out, nil
}

// SidecarsExist reports whether all three tables exist.
func SidecarsExist(ctx context.Context, pool *pgxpool.Pool) bool {
	if pool == nil {
		return false
	}
	var ok bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.pg_item_recipe_teach_item') IS NOT NULL AND to_regclass('public.pg_item_recipe_teach_link') IS NOT NULL AND to_regclass('public.pg_spell_learn_edge') IS NOT NULL`).Scan(&ok); err != nil {
		return false
	}
	return ok
}
