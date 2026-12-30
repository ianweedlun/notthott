package oracle2

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Shared read-only reader for the additive annot:foreverfraddons
// item.recipe_teaches payload (client-corroborated recipe-book teaching links).
// One parser so the record API, the HTML record page, and the ask engine report
// the exact same recipe-book spell set.

// HeldRecipeTeach is the parsed item.recipe_teaches payload for one recipe-book
// item. SpellIDs are sorted ascending with duplicates removed.
type HeldRecipeTeach struct {
	ItemID              int64   `json:"item_id,omitempty"`
	SpellIDs            []int64 `json:"spell_ids"`
	DeclaredCount       int     `json:"count"`
	Attribution         string  `json:"attribution"`
	Source              string  `json:"source"`
	TargetBuild         string  `json:"target_build"`
	SliceBuild          string  `json:"slice_build"`
	ClientCorroboration string  `json:"client_corroboration"`
	Layer               string  `json:"-"`
}

// ParseRecipeTeachesValue parses an item.recipe_teaches JSON value. ok is false
// when the value cannot be decoded or carries no valid spell ids.
func ParseRecipeTeachesValue(raw string) (*HeldRecipeTeach, bool) {
	var v struct {
		SpellIDs            []int64 `json:"spell_ids"`
		Count               int     `json:"count"`
		Attribution         string  `json:"attribution"`
		Source              string  `json:"source"`
		TargetBuild         string  `json:"target_build"`
		SliceBuild          string  `json:"slice_build"`
		ClientCorroboration string  `json:"client_corroboration"`
	}
	if !decodeStatementJSON(raw, &v) {
		return nil, false
	}
	seen := map[int64]bool{}
	ids := make([]int64, 0, len(v.SpellIDs))
	for _, id := range v.SpellIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, false
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return &HeldRecipeTeach{
		SpellIDs:            ids,
		DeclaredCount:       v.Count,
		Attribution:         v.Attribution,
		Source:              v.Source,
		TargetBuild:         v.TargetBuild,
		SliceBuild:          v.SliceBuild,
		ClientCorroboration: v.ClientCorroboration,
	}, true
}

type recipeTeachByItemCacheEntry struct {
	once   sync.Once
	byItem map[int64]HeldRecipeTeach
}

// recipeTeachByItemCache memoizes the item.recipe_teaches index once per pool
// (the server pool is fixed for the process lifetime; a deploy restarts the
// process).
var recipeTeachByItemCache sync.Map // *pgxpool.Pool -> *recipeTeachByItemCacheEntry

// RecipeTeachesByItem returns the item_id -> recipe_teaches index loaded once
// per pool from public.statements. Any read error yields an empty index so
// optional Teaches rows are omitted, never fabricated.
func RecipeTeachesByItem(ctx context.Context, pool *pgxpool.Pool) map[int64]HeldRecipeTeach {
	if pool == nil {
		return nil
	}
	v, _ := recipeTeachByItemCache.LoadOrStore(pool, &recipeTeachByItemCacheEntry{})
	entry := v.(*recipeTeachByItemCacheEntry)
	entry.once.Do(func() {
		loadCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		entry.byItem = loadRecipeTeachesByItem(loadCtx, pool)
	})
	return entry.byItem
}

func loadRecipeTeachesByItem(ctx context.Context, pool *pgxpool.Pool) map[int64]HeldRecipeTeach {
	out := map[int64]HeldRecipeTeach{}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json::text, COALESCE(layer, '')
  FROM public.statements
 WHERE kind = 'item' AND property = 'recipe_teaches'
 ORDER BY entity_id, guid`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var entityID, valueJSON, layer string
		if err := rows.Scan(&entityID, &valueJSON, &layer); err != nil {
			return map[int64]HeldRecipeTeach{}
		}
		itemID, err := strconv.ParseInt(strings.TrimSpace(entityID), 10, 64)
		if err != nil || itemID <= 0 {
			continue
		}
		parsed, ok := ParseRecipeTeachesValue(valueJSON)
		if !ok {
			continue
		}
		parsed.ItemID = itemID
		parsed.Layer = layer
		out[itemID] = *parsed
	}
	if rows.Err() != nil {
		return map[int64]HeldRecipeTeach{}
	}
	return out
}

// RecipeTeachItemIDsForSpell returns the sorted recipe-book item ids whose
// recipe_teaches set contains spellID.
func RecipeTeachItemIDsForSpell(byItem map[int64]HeldRecipeTeach, spellID int64) []int64 {
	if spellID <= 0 || len(byItem) == 0 {
		return nil
	}
	var out []int64
	for itemID, rt := range byItem {
		for _, sid := range rt.SpellIDs {
			if sid == spellID {
				out = append(out, itemID)
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}
