package oracle2

import (
	"context"
	"errors"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Targeted read-only lookups over the pg_item_recipe_teach_* /
// pg_spell_learn_edge sidecars (built PG-to-PG from public.statements by
// cmd/pgitemteach). These replace the former process-lifetime bulk maps:
// every caller pays one indexed query for exactly the item/spell it serves.
// A missing sidecar table (42P01) yields an empty result with a nil error so
// optional teaches blocks degrade honestly instead of fabricating links.

func isUndefinedTable(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "42P01"
}

// ItemTeachSidecarsAvailable reports whether all three sidecar tables exist.
// No caching: one tiny to_regclass query per call.
func ItemTeachSidecarsAvailable(ctx context.Context, pool *pgxpool.Pool) bool {
	if pool == nil {
		return false
	}
	var ok bool
	err := pool.QueryRow(ctx, `SELECT to_regclass('public.pg_item_recipe_teach_item') IS NOT NULL AND to_regclass('public.pg_item_recipe_teach_link') IS NOT NULL AND to_regclass('public.pg_spell_learn_edge') IS NOT NULL`).Scan(&ok)
	if err != nil {
		return false
	}
	return ok
}

// ItemLearnEdgesForItemPG returns kept learned_from_items edges for one item
// in builder seq order (the old map's append order).
func ItemLearnEdgesForItemPG(ctx context.Context, pool *pgxpool.Pool, itemID int64) ([]SpellLearnEdge, error) {
	out := []SpellLearnEdge{}
	if pool == nil || itemID <= 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
SELECT spell_id, item_id, required_level, icon_id, item_effect_id, layer, source, target_build
  FROM public.pg_spell_learn_edge WHERE item_id = $1 ORDER BY seq`, itemID)
	if err != nil {
		if isUndefinedTable(err) {
			return out, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e SpellLearnEdge
		if err := rows.Scan(&e.SpellID, &e.ItemID, &e.RequiredLevel, &e.IconID, &e.ItemEffectID, &e.Layer, &e.Source, &e.TargetBuild); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		if isUndefinedTable(err) {
			return []SpellLearnEdge{}, nil
		}
		return nil, err
	}
	return out, nil
}

// ItemRecipeTeachForItemPG returns the parsed recipe_teaches payload for one
// item, identical to the former bulk-map entry. (nil, nil) when absent.
func ItemRecipeTeachForItemPG(ctx context.Context, pool *pgxpool.Pool, itemID int64) (*HeldRecipeTeach, error) {
	if pool == nil || itemID <= 0 {
		return nil, nil
	}
	var (
		rt       HeldRecipeTeach
		spellIDs []int64
		declared int32
	)
	err := pool.QueryRow(ctx, `
SELECT item_id, spell_ids, declared_count, attribution, source, target_build, slice_build, client_corroboration, layer
  FROM public.pg_item_recipe_teach_item WHERE item_id = $1`, itemID).
		Scan(&rt.ItemID, &spellIDs, &declared, &rt.Attribution, &rt.Source, &rt.TargetBuild, &rt.SliceBuild, &rt.ClientCorroboration, &rt.Layer)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		if isUndefinedTable(err) {
			return nil, nil
		}
		return nil, err
	}
	rt.DeclaredCount = int(declared)
	rt.SpellIDs = append([]int64{}, spellIDs...)
	sort.Slice(rt.SpellIDs, func(i, j int) bool { return rt.SpellIDs[i] < rt.SpellIDs[j] })
	return &rt, nil
}

// RecipeBookMatch is one (item_id, target_build) reverse recipe-book hit.
type RecipeBookMatch struct {
	ItemID      int64
	TargetBuild string
}

// RecipeBookMatchesForSpellsPG returns, per input sid > 0, the sorted
// recipe-book matches. Every input sid gets a non-nil (possibly empty) slice.
func RecipeBookMatchesForSpellsPG(ctx context.Context, pool *pgxpool.Pool, spellIDs []int64) (map[int64][]RecipeBookMatch, error) {
	out := map[int64][]RecipeBookMatch{}
	valid := make([]int64, 0, len(spellIDs))
	for _, sid := range spellIDs {
		if sid <= 0 {
			continue
		}
		if _, seen := out[sid]; !seen {
			out[sid] = []RecipeBookMatch{}
			valid = append(valid, sid)
		}
	}
	if pool == nil || len(valid) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
SELECT spell_id, item_id, target_build FROM public.pg_item_recipe_teach_link
 WHERE spell_id = ANY($1::bigint[]) ORDER BY spell_id, item_id`, valid)
	if err != nil {
		if isUndefinedTable(err) {
			return out, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sid int64
		var m RecipeBookMatch
		if err := rows.Scan(&sid, &m.ItemID, &m.TargetBuild); err != nil {
			return nil, err
		}
		out[sid] = append(out[sid], m)
	}
	if err := rows.Err(); err != nil {
		if isUndefinedTable(err) {
			return out, nil
		}
		return nil, err
	}
	return out, nil
}

// RecipeBookMatchesForSpellPG is the single-spell form.
func RecipeBookMatchesForSpellPG(ctx context.Context, pool *pgxpool.Pool, spellID int64) ([]RecipeBookMatch, error) {
	m, err := RecipeBookMatchesForSpellsPG(ctx, pool, []int64{spellID})
	if err != nil {
		return nil, err
	}
	if v, ok := m[spellID]; ok {
		return v, nil
	}
	return []RecipeBookMatch{}, nil
}

// ItemTeachSpellIDsForItemPG unions recipe spell_ids with learn-edge spell
// ids for one item, sorted ascending.
func ItemTeachSpellIDsForItemPG(ctx context.Context, pool *pgxpool.Pool, itemID int64) ([]int64, error) {
	out := []int64{}
	if pool == nil || itemID <= 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
SELECT DISTINCT spell_id FROM (
  SELECT spell_id FROM public.pg_item_recipe_teach_link WHERE item_id = $1
  UNION SELECT spell_id FROM public.pg_spell_learn_edge WHERE item_id = $1
) u ORDER BY spell_id`, itemID)
	if err != nil {
		if isUndefinedTable(err) {
			return out, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var sid int64
		if err := rows.Scan(&sid); err != nil {
			return nil, err
		}
		out = append(out, sid)
	}
	if err := rows.Err(); err != nil {
		if isUndefinedTable(err) {
			return []int64{}, nil
		}
		return nil, err
	}
	return out, nil
}

// ItemTeachItemIDsForSpellPG unions recipe-book item ids with learn-edge item
// ids for one spell, sorted ascending.
func ItemTeachItemIDsForSpellPG(ctx context.Context, pool *pgxpool.Pool, spellID int64) ([]int64, error) {
	out := []int64{}
	if pool == nil || spellID <= 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
SELECT DISTINCT item_id FROM (
  SELECT item_id FROM public.pg_item_recipe_teach_link WHERE spell_id = $1
  UNION SELECT item_id FROM public.pg_spell_learn_edge WHERE spell_id = $1
) u ORDER BY item_id`, spellID)
	if err != nil {
		if isUndefinedTable(err) {
			return out, nil
		}
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var iid int64
		if err := rows.Scan(&iid); err != nil {
			return nil, err
		}
		out = append(out, iid)
	}
	if err := rows.Err(); err != nil {
		if isUndefinedTable(err) {
			return []int64{}, nil
		}
		return nil, err
	}
	return out, nil
}
