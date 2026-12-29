package oracle2

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SpellLearnEdge is one kept spell→item teach edge read back from the
// already-served `spell.learned_from_items` statements. The rules-v1.6
// item-learn availability gate runs at oracle build time (non-obsolete
// ItemClass AND >0 held acquisition sources), so every row here is
// source-backed by construction; zero-source DB2 links only exist in
// `learned_from_items_unconfirmed` and never appear in this index.
type SpellLearnEdge struct {
	SpellID       int64
	ItemID        int64
	RequiredLevel int64
	IconID        int64
	ItemEffectID  int64
	Layer         string
	Source        string
	TargetBuild   string
}

type spellLearnByItemCacheEntry struct {
	once   sync.Once
	byItem map[int64][]SpellLearnEdge
}

// spellLearnByItemCache memoizes the reverse index once per pool (the server
// pool is fixed for the process lifetime; a deploy restarts the process).
var spellLearnByItemCache sync.Map // *pgxpool.Pool -> *spellLearnByItemCacheEntry

// SpellLearnByItem returns the reverse index item_id -> kept learned_from_items
// edges, loaded once per pool from public.statements. Any read error yields an
// empty index so optional item-teaches blocks are omitted, never fabricated.
func SpellLearnByItem(ctx context.Context, pool *pgxpool.Pool) map[int64][]SpellLearnEdge {
	if pool == nil {
		return nil
	}
	v, _ := spellLearnByItemCache.LoadOrStore(pool, &spellLearnByItemCacheEntry{})
	entry := v.(*spellLearnByItemCacheEntry)
	entry.once.Do(func() {
		loadCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		entry.byItem = loadSpellLearnByItem(loadCtx, pool)
	})
	return entry.byItem
}

func loadSpellLearnByItem(ctx context.Context, pool *pgxpool.Pool) map[int64][]SpellLearnEdge {
	out := map[int64][]SpellLearnEdge{}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json::text, COALESCE(layer, ''), COALESCE(source, ''), COALESCE(target_build, '')
  FROM public.statements
 WHERE kind = 'spell' AND property = 'learned_from_items'
 ORDER BY entity_id, guid`)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var entityID, valueJSON, layer, source, build string
		if err := rows.Scan(&entityID, &valueJSON, &layer, &source, &build); err != nil {
			return map[int64][]SpellLearnEdge{}
		}
		spellID, err := strconv.ParseInt(strings.TrimSpace(entityID), 10, 64)
		if err != nil || spellID <= 0 {
			continue
		}
		items, ok := DecodeLearnedFromItems(valueJSON)
		if !ok {
			continue
		}
		for _, it := range items {
			if it.ItemID <= 0 {
				continue
			}
			out[it.ItemID] = append(out[it.ItemID], SpellLearnEdge{
				SpellID:       spellID,
				ItemID:        it.ItemID,
				RequiredLevel: it.RequiredLevel,
				IconID:        it.IconID,
				ItemEffectID:  it.ItemEffectID,
				Layer:         layer,
				Source:        source,
				TargetBuild:   build,
			})
		}
	}
	if rows.Err() != nil {
		return map[int64][]SpellLearnEdge{}
	}
	return out
}
