package oracle2

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Shared read-only reader + view helpers for the additive annot:foreverfraddons
// npc.limited_stock payload (server npc_vendor maxcount / incrtime base stock
// capacity and base restock interval from the `vlim` table of the pinned
// foreverfraddons/forever-db slice).
//
// max_count is the BASE STOCK CAPACITY and restock_seconds is the BASE RESTOCK
// INTERVAL FROM SERVER CONFIG — NEVER live remaining stock, never a live
// countdown timer, never player-observed in Forever. One reader so the item
// API/page sold_by rows, the NPC API/page vendor_stock rows and the ask engine
// report the exact same entries.

const (
	// LimitedStockLayer is the layer carrying npc.limited_stock statements.
	LimitedStockLayer = "annot:foreverfraddons"
	// LimitedStockBuild is the slice target build for npc.limited_stock.
	LimitedStockBuild = "1.60.1.71542"
	// LimitedStockSource is the provenance source string for npc.limited_stock.
	LimitedStockSource = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vlim"
	// LimitedStockDerivation is the honest derivation label (server config).
	LimitedStockDerivation = "server_npc_vendor"
	// LimitedStockNote is the honest provenance note shared by every surface.
	LimitedStockNote = "Limited-stock entries from annot:foreverfraddons npc.limited_stock (server npc_vendor config): stock_max is base stock capacity and restock_seconds is the base restock interval from server config, never live remaining stock or a live countdown timer."
)

// LimitedStockConfigLabel renders the compact human label shared by the item
// Sold by rows and the NPC Sells rows ("base stock 1 · restock every 7200s
// (server config)").
func LimitedStockConfigLabel(maxCount, restockSeconds int64) string {
	return fmt.Sprintf("base stock %d · restock every %ds (server config)", maxCount, restockSeconds)
}

// HeldLimitedStockEntry is one decoded npc.limited_stock entry.
type HeldLimitedStockEntry struct {
	ItemID         int64 `json:"item_id"`
	MaxCount       int64 `json:"max_count"`
	RestockSeconds int64 `json:"restock_seconds"`
}

// HeldLimitedStock is the parsed npc.limited_stock payload for one NPC.
type HeldLimitedStock struct {
	Entries       []HeldLimitedStockEntry
	DeclaredCount int
	Derivation    string
	Attribution   string
	Source        string
	TargetBuild   string
	SliceBuild    string
	SourceCommit  string
	Layer         string
}

// ParseLimitedStockValue parses an npc.limited_stock JSON value. ok is false
// when the value cannot be decoded or carries no positive item entries.
func ParseLimitedStockValue(raw string) (*HeldLimitedStock, bool) {
	var v struct {
		Entries      []HeldLimitedStockEntry `json:"entries"`
		Count        int                     `json:"count"`
		Derivation   string                  `json:"derivation"`
		Attribution  string                  `json:"attribution"`
		Source       string                  `json:"source"`
		TargetBuild  string                  `json:"target_build"`
		SliceBuild   string                  `json:"slice_build"`
		SourceCommit string                  `json:"source_commit"`
	}
	if !decodeStatementJSON(raw, &v) {
		return nil, false
	}
	out := &HeldLimitedStock{
		DeclaredCount: v.Count,
		Derivation:    v.Derivation,
		Attribution:   v.Attribution,
		Source:        v.Source,
		TargetBuild:   v.TargetBuild,
		SliceBuild:    v.SliceBuild,
		SourceCommit:  v.SourceCommit,
	}
	seen := map[int64]bool{}
	entries := make([]HeldLimitedStockEntry, 0, len(v.Entries))
	for _, e := range v.Entries {
		if e.ItemID <= 0 || seen[e.ItemID] {
			continue
		}
		seen[e.ItemID] = true
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return out, false
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].ItemID < entries[j].ItemID })
	out.Entries = entries
	return out, true
}

// SelectLimitedStockStatement picks the npc.limited_stock statement for one NPC
// from its entity statements (preferring the annot:foreverfraddons layer, then
// GUID order) and parses it. ok is false when no valid statement exists.
func SelectLimitedStockStatement(stmts []StatementRow) (StatementRow, *HeldLimitedStock, bool) {
	var cands []StatementRow
	for _, st := range stmts {
		if st.Kind == "npc" && st.Property == "limited_stock" {
			cands = append(cands, st)
		}
	}
	if len(cands) == 0 {
		return StatementRow{}, nil, false
	}
	sort.SliceStable(cands, func(i, j int) bool {
		li := cands[i].Layer == LimitedStockLayer
		lj := cands[j].Layer == LimitedStockLayer
		if li != lj {
			return li
		}
		return cands[i].GUID < cands[j].GUID
	})
	for _, st := range cands {
		if parsed, ok := ParseLimitedStockValue(st.ValueJSON); ok {
			parsed.Layer = st.Layer
			return st, parsed, true
		}
	}
	return StatementRow{}, nil, false
}

// HeldLimitedStockForItemEntry is one vendor NPC's limited-stock entry for an
// item (item-level aggregate used by the ask engine).
type HeldLimitedStockForItemEntry struct {
	NPCID          int64 `json:"npc_id"`
	MaxCount       int64 `json:"max_count"`
	RestockSeconds int64 `json:"restock_seconds"`
}

// HeldLimitedStockForItem is the item-level aggregate of every held
// npc.limited_stock entry naming the item, sorted by npc_id.
type HeldLimitedStockForItem struct {
	ItemID        int64
	Entries       []HeldLimitedStockForItemEntry
	DeclaredCount int
	Derivation    string
	Attribution   string
	Source        string
	TargetBuild   string
	SliceBuild    string
	SourceCommit  string
	Layer         string
}

// LimitedStockLookup maps npc_id -> item_id -> entry from npc statements.
type LimitedStockLookup map[int64]map[int64]HeldLimitedStockEntry

// LimitedStockLookupFromStatements parses every npc.limited_stock statement in
// stmts into a lookup keyed by NPC ID then item ID (first valid statement per
// NPC, preferring the annot:foreverfraddons layer).
func LimitedStockLookupFromStatements(stmts []StatementRow) LimitedStockLookup {
	out := LimitedStockLookup{}
	byNPC := map[int64][]StatementRow{}
	for _, st := range stmts {
		if st.Kind != "npc" || st.Property != "limited_stock" {
			continue
		}
		npcID, err := strconv.ParseInt(strings.TrimSpace(st.EntityID), 10, 64)
		if err != nil || npcID <= 0 {
			continue
		}
		byNPC[npcID] = append(byNPC[npcID], st)
	}
	for npcID, rows := range byNPC {
		if _, parsed, ok := SelectLimitedStockStatement(rows); ok {
			items := make(map[int64]HeldLimitedStockEntry, len(parsed.Entries))
			for _, e := range parsed.Entries {
				items[e.ItemID] = e
			}
			out[npcID] = items
		}
	}
	return out
}

// LimitedStockForItemFromStatements returns npc_id -> entry for one item from
// the given npc statements (the same npc.* statement sets the record pages and
// section readers already fetch). Empty map when no held limited-stock entry
// names the item.
func LimitedStockForItemFromStatements(itemID int64, npcStmts []StatementRow) map[int64]HeldLimitedStockEntry {
	out := map[int64]HeldLimitedStockEntry{}
	if itemID <= 0 {
		return out
	}
	lookup := LimitedStockLookupFromStatements(npcStmts)
	for npcID, items := range lookup {
		if e, ok := items[itemID]; ok {
			out[npcID] = e
		}
	}
	return out
}

func limitedStockStatementsForNPC(ctx context.Context, pool *pgxpool.Pool, npcID int64) ([]StatementRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements
 WHERE kind = 'npc' AND property = 'limited_stock' AND entity_id = $1
 ORDER BY (CASE WHEN layer = 'annot:foreverfraddons' THEN 0 ELSE 1 END), guid ASC`, strconv.FormatInt(npcID, 10))
	if err != nil {
		return nil, fmt.Errorf("query npc limited_stock for npc: %w", err)
	}
	defer rows.Close()
	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan npc limited_stock for npc: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// QueryLimitedStockForNPC returns the held limited-stock entries for one NPC
// keyed by item_id (empty map when none are held).
func QueryLimitedStockForNPC(ctx context.Context, pool *pgxpool.Pool, npcID int64) (map[int64]HeldLimitedStockEntry, error) {
	out := map[int64]HeldLimitedStockEntry{}
	if pool == nil || npcID <= 0 {
		return out, nil
	}
	stmts, err := limitedStockStatementsForNPC(ctx, pool, npcID)
	if err != nil {
		return nil, err
	}
	if _, parsed, ok := SelectLimitedStockStatement(stmts); ok {
		for _, e := range parsed.Entries {
			out[e.ItemID] = e
		}
	}
	return out, nil
}

// QueryLimitedStockForItem returns the held npc.limited_stock entries naming
// itemID across all held NPCs (sorted by npc_id).
func QueryLimitedStockForItem(ctx context.Context, pool *pgxpool.Pool, itemID int64) (*HeldLimitedStockForItem, error) {
	res := &HeldLimitedStockForItem{
		ItemID:      itemID,
		Entries:     []HeldLimitedStockForItemEntry{},
		Layer:       LimitedStockLayer,
		Derivation:  LimitedStockDerivation,
		Attribution: ForeverFraddonsAttribution,
		Source:      LimitedStockSource,
		TargetBuild: LimitedStockBuild,
	}
	if pool == nil || itemID <= 0 {
		return res, nil
	}
	rows, err := pool.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements s
 WHERE s.kind = 'npc' AND s.property = 'limited_stock'
   AND jsonb_typeof(s.value_json->'entries') = 'array'
   AND EXISTS (
        SELECT 1 FROM jsonb_array_elements(s.value_json->'entries') AS e
         WHERE CASE WHEN e->>'item_id' ~ '^[0-9]+$' THEN (e->>'item_id')::bigint END = $1::bigint
   )
 ORDER BY (CASE WHEN s.entity_id ~ '^[0-9]+$' THEN s.entity_id::bigint ELSE 0 END) ASC, s.guid ASC`, itemID)
	if err != nil {
		return nil, fmt.Errorf("query npc limited_stock for item: %w", err)
	}
	defer rows.Close()
	metaSet := false
	for rows.Next() {
		var st StatementRow
		if err := rows.Scan(&st.GUID, &st.Kind, &st.EntityID, &st.Property, &st.ValueJSON,
			&st.Rank, &st.Layer, &st.Source, &st.TargetBuild, &st.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan npc limited_stock for item: %w", err)
		}
		npcID, perr := strconv.ParseInt(strings.TrimSpace(st.EntityID), 10, 64)
		if perr != nil || npcID <= 0 {
			continue
		}
		parsed, ok := ParseLimitedStockValue(st.ValueJSON)
		if !ok {
			continue
		}
		var match *HeldLimitedStockEntry
		for i := range parsed.Entries {
			if parsed.Entries[i].ItemID == itemID {
				e := parsed.Entries[i]
				match = &e
				break
			}
		}
		if match == nil {
			continue
		}
		if !metaSet {
			metaSet = true
			res.DeclaredCount = parsed.DeclaredCount
			if parsed.Derivation != "" {
				res.Derivation = parsed.Derivation
			}
			if parsed.Attribution != "" {
				res.Attribution = parsed.Attribution
			}
			if parsed.Source != "" {
				res.Source = parsed.Source
			}
			if parsed.TargetBuild != "" {
				res.TargetBuild = parsed.TargetBuild
			}
			res.SliceBuild = parsed.SliceBuild
			res.SourceCommit = parsed.SourceCommit
			if st.Layer != "" {
				res.Layer = st.Layer
			}
		}
		res.Entries = append(res.Entries, HeldLimitedStockForItemEntry{
			NPCID:          npcID,
			MaxCount:       match.MaxCount,
			RestockSeconds: match.RestockSeconds,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(res.Entries, func(i, j int) bool { return res.Entries[i].NPCID < res.Entries[j].NPCID })
	return res, nil
}
