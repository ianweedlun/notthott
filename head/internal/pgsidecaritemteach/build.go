package pgsidecaritemteach

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Rebuild atomically (one transaction) repopulates the three sidecars from
// public.statements, replicating the former bulk-map loaders exactly:
// recipe rows overwrite per item in ORDER BY entity_id, guid (last wins);
// learn edges append in that order with a per-item seq. EnsureSchema must
// have run first (Rebuild calls it on the pool before Begin).
func Rebuild(ctx context.Context, pool *pgxpool.Pool) (map[string]int64, error) {
	if pool == nil {
		return nil, fmt.Errorf("pool required")
	}
	if err := EnsureSchema(ctx, pool); err != nil {
		return nil, fmt.Errorf("ensure schema: %w", err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727271)`); err != nil {
		return nil, err
	}

	// --- recipe_teaches: last row per item wins (ascending guid order) ---
	byItem := map[int64]oracle2.HeldRecipeTeach{}
	rows, err := tx.Query(ctx, `
SELECT entity_id, value_json::text, COALESCE(layer, '')
  FROM public.statements
 WHERE kind = 'item' AND property = 'recipe_teaches'
 ORDER BY entity_id ASC, guid ASC`)
	if err != nil {
		return nil, fmt.Errorf("query recipe_teaches: %w", err)
	}
	for rows.Next() {
		var entityID, valueJSON, layer string
		if err := rows.Scan(&entityID, &valueJSON, &layer); err != nil {
			rows.Close()
			return nil, err
		}
		itemID, perr := strconv.ParseInt(strings.TrimSpace(entityID), 10, 64)
		if perr != nil || itemID <= 0 {
			continue
		}
		parsed, ok := oracle2.ParseRecipeTeachesValue(valueJSON)
		if !ok {
			continue
		}
		parsed.ItemID = itemID
		parsed.Layer = layer
		byItem[itemID] = *parsed
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	itemIDs := make([]int64, 0, len(byItem))
	for id := range byItem {
		itemIDs = append(itemIDs, id)
	}
	sort.Slice(itemIDs, func(i, j int) bool { return itemIDs[i] < itemIDs[j] })

	// --- learned_from_items edges in arrival order ---
	type edgeRow struct {
		e   oracle2.SpellLearnEdge
		seq int64
	}
	var edges []edgeRow
	seqByItem := map[int64]int64{}
	lrows, err := tx.Query(ctx, `
SELECT entity_id, value_json::text, COALESCE(layer, ''), COALESCE(source, ''), COALESCE(target_build, '')
  FROM public.statements
 WHERE kind = 'spell' AND property = 'learned_from_items'
 ORDER BY entity_id ASC, guid ASC`)
	if err != nil {
		return nil, fmt.Errorf("query learned_from_items: %w", err)
	}
	for lrows.Next() {
		var entityID, valueJSON, layer, source, build string
		if err := lrows.Scan(&entityID, &valueJSON, &layer, &source, &build); err != nil {
			lrows.Close()
			return nil, err
		}
		spellID, perr := strconv.ParseInt(strings.TrimSpace(entityID), 10, 64)
		if perr != nil || spellID <= 0 {
			continue
		}
		items, ok := oracle2.DecodeLearnedFromItems(valueJSON)
		if !ok {
			continue
		}
		for _, it := range items {
			if it.ItemID <= 0 {
				continue
			}
			seq := seqByItem[it.ItemID]
			seqByItem[it.ItemID] = seq + 1
			edges = append(edges, edgeRow{e: oracle2.SpellLearnEdge{
				SpellID: spellID, ItemID: it.ItemID, RequiredLevel: it.RequiredLevel,
				IconID: it.IconID, ItemEffectID: it.ItemEffectID, Layer: layer, Source: source, TargetBuild: build,
			}, seq: seq})
		}
	}
	if err := lrows.Err(); err != nil {
		lrows.Close()
		return nil, err
	}
	lrows.Close()

	// --- wipe + insert inside the one transaction ---
	for _, t := range Tables {
		if _, err := tx.Exec(ctx, `DELETE FROM public.`+t); err != nil {
			return nil, fmt.Errorf("delete %s: %w", t, err)
		}
	}
	itemBatch := &pgx.Batch{}
	for _, id := range itemIDs {
		rt := byItem[id]
		itemBatch.Queue(`
INSERT INTO public.pg_item_recipe_teach_item (item_id, spell_ids, declared_count, attribution, source, target_build, slice_build, client_corroboration, layer)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			rt.ItemID, rt.SpellIDs, int32(rt.DeclaredCount), rt.Attribution, rt.Source, rt.TargetBuild, rt.SliceBuild, rt.ClientCorroboration, rt.Layer)
	}
	if err := tx.SendBatch(ctx, itemBatch).Close(); err != nil {
		return nil, fmt.Errorf("insert recipe items: %w", err)
	}
	linkBatch := &pgx.Batch{}
	linkCount := int64(0)
	for _, id := range itemIDs {
		rt := byItem[id]
		for _, sid := range rt.SpellIDs {
			linkBatch.Queue(`INSERT INTO public.pg_item_recipe_teach_link (item_id, spell_id, target_build) VALUES ($1, $2, $3)`, id, sid, rt.TargetBuild)
			linkCount++
		}
	}
	if err := tx.SendBatch(ctx, linkBatch).Close(); err != nil {
		return nil, fmt.Errorf("insert recipe links: %w", err)
	}
	edgeBatch := &pgx.Batch{}
	for _, er := range edges {
		edgeBatch.Queue(`
INSERT INTO public.pg_spell_learn_edge (item_id, spell_id, required_level, icon_id, item_effect_id, layer, source, target_build, seq)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			er.e.ItemID, er.e.SpellID, er.e.RequiredLevel, er.e.IconID, er.e.ItemEffectID, er.e.Layer, er.e.Source, er.e.TargetBuild, er.seq)
	}
	if err := tx.SendBatch(ctx, edgeBatch).Close(); err != nil {
		return nil, fmt.Errorf("insert learn edges: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	for _, t := range Tables {
		_, _ = pool.Exec(ctx, `ANALYZE public.`+t)
	}
	return map[string]int64{
		"pg_item_recipe_teach_item": int64(len(itemIDs)),
		"pg_item_recipe_teach_link": linkCount,
		"pg_spell_learn_edge":       int64(len(edges)),
	}, nil
}

// StatementCounts returns the source row counts for a dry-run report.
func StatementCounts(ctx context.Context, pool *pgxpool.Pool) (recipeItems, learnSpells int64, err error) {
	if pool == nil {
		return 0, 0, fmt.Errorf("pool required")
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statements WHERE kind='item' AND property='recipe_teaches'`).Scan(&recipeItems); err != nil {
		return 0, 0, err
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.statements WHERE kind='spell' AND property='learned_from_items'`).Scan(&learnSpells); err != nil {
		return 0, 0, err
	}
	return recipeItems, learnSpells, nil
}
