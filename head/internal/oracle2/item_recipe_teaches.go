package oracle2

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Recipe-book learn-source constants. Every item.recipe_teaches pair was
// already hard-gated at oracle build time on client ItemEffect TriggerType=6
// (build 1.60.1.71619); the API page, HTML page and Ask answer label the link
// the same way so page/API/Ask cannot disagree about the rule or attribution.
const (
	RecipeBookRule          = "recipe-book-client-crosschecked"
	RecipeBookCorroboration = "all spell_ids verified in client ItemEffect TriggerType=6 on 1.60.1.71619"
	RecipeBookLayer         = "annot:foreverfraddons"
	RecipeBookBuild         = "1.60.1.71542"
	RecipeBookSliceBuild    = "2026-12-29"
	RecipeBookSource        = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / recipe.i"
)

// RecipeBookLink is one held recipe-book item that teaches a spell (the
// reverse view of item.recipe_teaches). Name is resolved from the item name
// statement, falling back to "Item <id>" when the item has no held name.
type RecipeBookLink struct {
	ItemID int64  `json:"item_id"`
	Name   string `json:"name"`
	Href   string `json:"href"`
}

// APIRow returns the canonical recipe_book_items row shared by the spell API
// fields and the Ask response fields.
func (l RecipeBookLink) APIRow() map[string]any {
	return map[string]any{
		"item_id":     l.ItemID,
		"id":          l.ItemID,
		"name":        l.Name,
		"href":        l.Href,
		"rule":        RecipeBookRule,
		"attribution": ForeverFraddonsAttribution,
	}
}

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

// ParseRecipeTeachesStatements builds the item_id -> HeldRecipeTeach index from
// raw item.recipe_teaches statements (the pure equivalent of
// loadRecipeTeachesByItem so reverse-map behavior is testable without PG).
func ParseRecipeTeachesStatements(stmts []StatementRow) map[int64]HeldRecipeTeach {
	out := map[int64]HeldRecipeTeach{}
	for i := range stmts {
		st := stmts[i]
		if st.Kind != "item" || st.Property != "recipe_teaches" {
			continue
		}
		itemID, err := strconv.ParseInt(strings.TrimSpace(st.EntityID), 10, 64)
		if err != nil || itemID <= 0 {
			continue
		}
		parsed, ok := ParseRecipeTeachesValue(st.ValueJSON)
		if !ok {
			continue
		}
		parsed.ItemID = itemID
		parsed.Layer = st.Layer
		out[itemID] = *parsed
	}
	return out
}

// ParseItemNameStatements builds the item_id -> name map from raw kind='item'
// property='name' statements. The first non-empty name per item wins.
func ParseItemNameStatements(stmts []StatementRow) map[int64]string {
	out := map[int64]string{}
	for i := range stmts {
		st := stmts[i]
		if st.Kind != "item" || st.Property != "name" {
			continue
		}
		id, err := strconv.ParseInt(strings.TrimSpace(st.EntityID), 10, 64)
		if err != nil || id <= 0 || out[id] != "" {
			continue
		}
		if s, ok := DecodeJSONString(st.ValueJSON); ok && strings.TrimSpace(s) != "" {
			out[id] = strings.TrimSpace(s)
		}
	}
	return out
}

// RecipeBookLinksForSpell builds the sorted unique recipe-book links for one
// spell from the reverse index and an item-name map. A missing item name falls
// back to "Item <id>" (never a guessed or unverified name).
func RecipeBookLinksForSpell(spellID int64, byItem map[int64]HeldRecipeTeach, itemNames map[int64]string) []RecipeBookLink {
	ids := RecipeTeachItemIDsForSpell(byItem, spellID)
	out := make([]RecipeBookLink, 0, len(ids))
	for _, itemID := range ids {
		name := strings.TrimSpace(itemNames[itemID])
		if name == "" {
			name = fmt.Sprintf("Item %d", itemID)
		}
		out = append(out, RecipeBookLink{
			ItemID: itemID,
			Name:   name,
			Href:   "/items/" + strconv.FormatInt(itemID, 10),
		})
	}
	return out
}

// QueryRecipeBookItemNames resolves item names for the given item ids from the
// kind='item' property='name' statements (a narrow read; never a full scan).
func QueryRecipeBookItemNames(ctx context.Context, pool *pgxpool.Pool, itemIDs []string) (map[int64]string, error) {
	out := map[int64]string{}
	if pool == nil || len(itemIDs) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json::text
  FROM public.statements
 WHERE kind = 'item' AND property = 'name' AND entity_id = ANY($1::text[])
 ORDER BY entity_id, guid`, itemIDs)
	if err != nil {
		return out, fmt.Errorf("query recipe-book item names: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var eid, raw string
		if err := rows.Scan(&eid, &raw); err != nil {
			return out, fmt.Errorf("scan recipe-book item name: %w", err)
		}
		id, perr := strconv.ParseInt(strings.TrimSpace(eid), 10, 64)
		if perr != nil || id <= 0 || out[id] != "" {
			continue
		}
		if s, ok := DecodeJSONString(raw); ok && strings.TrimSpace(s) != "" {
			out[id] = strings.TrimSpace(s)
		}
	}
	return out, rows.Err()
}

// RecipeBooksBySpell batch-resolves the reverse recipe_teaches map for the
// given spell ids: each spell maps to its sorted unique book links with item
// names resolved from PG (never trusted text from an unrelated payload).
func RecipeBooksBySpell(ctx context.Context, pool *pgxpool.Pool, spellIDs []int64) (map[int64][]RecipeBookLink, error) {
	out := map[int64][]RecipeBookLink{}
	if pool == nil || len(spellIDs) == 0 {
		return out, nil
	}
	byItem := RecipeTeachesByItem(ctx, pool)
	idsBySpell := map[int64][]int64{}
	itemSet := map[int64]bool{}
	for _, sid := range spellIDs {
		if sid <= 0 {
			continue
		}
		ids := RecipeTeachItemIDsForSpell(byItem, sid)
		if len(ids) == 0 {
			out[sid] = []RecipeBookLink{}
			continue
		}
		idsBySpell[sid] = ids
		for _, id := range ids {
			itemSet[id] = true
		}
	}
	if len(idsBySpell) == 0 {
		return out, nil
	}
	itemIDs := make([]string, 0, len(itemSet))
	for id := range itemSet {
		itemIDs = append(itemIDs, strconv.FormatInt(id, 10))
	}
	sort.Strings(itemIDs)
	names, err := QueryRecipeBookItemNames(ctx, pool, itemIDs)
	if err != nil {
		return nil, err
	}
	for sid := range idsBySpell {
		out[sid] = RecipeBookLinksForSpell(sid, byItem, names)
	}
	return out, nil
}

// RecipeBooksForSpell returns the sorted unique recipe-book items whose
// item.recipe_teaches set contains spellID, with names resolved from PG item
// name statements. Any index read error yields an empty list (never fabricated).
func RecipeBooksForSpell(ctx context.Context, pool *pgxpool.Pool, spellID int64) ([]RecipeBookLink, error) {
	empty := []RecipeBookLink{}
	if pool == nil || spellID <= 0 {
		return empty, nil
	}
	bySpell, err := RecipeBooksBySpell(ctx, pool, []int64{spellID})
	if err != nil {
		return nil, err
	}
	if links, ok := bySpell[spellID]; ok && links != nil {
		return links, nil
	}
	return empty, nil
}
