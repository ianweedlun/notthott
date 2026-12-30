package oracle2

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Shared read-only item acquisition sources: the union of the held vendor
// layers (annot:foreverfraddons item_source.sold_by + world:eglink vendor
// stock) and the community loot-drop table (item_source.dropped_by). One
// reader so the record API, the HTML record page, and the ask engine report
// the exact same vendor and drop NPC sets.

const (
	// ForeverFraddonsAttribution is the slice-level attribution for the
	// annot:foreverfraddons layer (Wave-2 vend/start/drop fills).
	ForeverFraddonsAttribution = "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)"
	// EGLinkAttribution is the attribution for the world:eglink observed layer.
	EGLinkAttribution = "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0."
)

// HeldVendorForItemRow is one vendor NPC in the union of held vendor sources
// for an item. Name is resolved by the shared name lookup; EG observed stock
// details (stack/costs/client buy price/price-key match) are carried only when
// world:eglink actually observed the vendor stocking the item.
type HeldVendorForItemRow struct {
	NPCID          int64
	Name           string
	InSoldBy       bool
	EGObserved     bool
	Stack          *int64
	Costs          map[string]int64
	ClientBuyPrice *int64
	PriceKey5Match *bool
	EntrySources   *int64
	// StockMax and RestockSeconds are present ONLY when the vendor NPC has a
	// held annot:foreverfraddons npc.limited_stock entry for this item: base
	// stock capacity and base restock interval from server config (never live
	// remaining stock or a live countdown timer).
	StockMax       *int64
	RestockSeconds *int64
	Layer          string
	Source         string
	TargetBuild    string
}

// APIRow returns the canonical record-API sold_by row map shared by the API
// and ask surfaces: {npc_id, name, in_sold_by, eg_observed, ...} with EG
// observed details present only for eg_observed rows (never fabricated).
func (r HeldVendorForItemRow) APIRow() map[string]any {
	row := map[string]any{
		"npc_id":      r.NPCID,
		"name":        r.Name,
		"in_sold_by":  r.InSoldBy,
		"eg_observed": r.EGObserved,
	}
	if r.EGObserved {
		if r.Stack != nil {
			row["stack"] = *r.Stack
		}
		if len(r.Costs) > 0 {
			row["costs"] = r.Costs
		}
		if r.ClientBuyPrice != nil {
			row["client_buy_price"] = *r.ClientBuyPrice
		}
		if r.PriceKey5Match != nil {
			row["price_key5_match"] = *r.PriceKey5Match
		}
		if r.EntrySources != nil {
			row["entry_sources"] = *r.EntrySources
		}
	}
	if r.StockMax != nil {
		row["stock_max"] = *r.StockMax
	}
	if r.RestockSeconds != nil {
		row["restock_seconds"] = *r.RestockSeconds
	}
	return row
}

// HeldVendorsForItem is the single shared read result for an item's held
// vendor sources.
type HeldVendorsForItem struct {
	ItemID int64
	Rows   []HeldVendorForItemRow

	HasSoldBy           bool
	SoldByLayer         string
	SoldBySource        string
	SoldByBuild         string
	SoldByAttribution   string
	SoldBySliceBuild    string
	SoldBySourceCommit  string
	SoldByDeclaredCount int

	EGRows   int
	EGLayer  string
	EGSource string
	EGBuild  string

	InSoldByTotal   int
	EGObservedTotal int
}

// NPCIDs returns the sorted unique union NPC ids.
func (h HeldVendorsForItem) NPCIDs() []int64 {
	out := make([]int64, 0, len(h.Rows))
	for _, r := range h.Rows {
		out = append(out, r.NPCID)
	}
	return out
}

type heldSoldByValue struct {
	NPCIDs       []int64 `json:"npc_ids"`
	Count        int     `json:"count"`
	Attribution  string  `json:"attribution"`
	Source       string  `json:"source"`
	TargetBuild  string  `json:"target_build"`
	SliceBuild   string  `json:"slice_build"`
	SourceCommit string  `json:"source_commit"`
}

func decodeStatementJSON(raw string, out any) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if err := json.Unmarshal([]byte(trimmed), out); err == nil {
		return true
	}
	var inner string
	if err := json.Unmarshal([]byte(trimmed), &inner); err == nil {
		return json.Unmarshal([]byte(inner), out) == nil
	}
	return false
}

// HeldVendorsFromStatements computes the sorted, deduped union of held vendor
// NPCs for itemID from item_source sold_by statements and vendor stock
// statements. Every stock match is an exact numeric item_id comparison (never
// a substring match), and per-NPC source flags record which layer contributed
// (in_sold_by / eg_observed). names, when non-nil, supplies resolved NPC names;
// missing names fall back to "NPC <id>".
func HeldVendorsFromStatements(itemID int64, itemSourceStmts, vendorStockStmts []StatementRow, names map[int64]string) HeldVendorsForItem {
	return HeldVendorsFromStatementsWithLimitedStock(itemID, itemSourceStmts, vendorStockStmts, nil, names)
}

// HeldVendorsFromStatementsWithLimitedStock is HeldVendorsFromStatements plus
// the optional npc.limited_stock annotations keyed by npc_id for this item.
// Rows not in limitedStock never carry stock_max/restock_seconds; the union
// membership and counts are unchanged.
func HeldVendorsFromStatementsWithLimitedStock(itemID int64, itemSourceStmts, vendorStockStmts []StatementRow, limitedStock map[int64]HeldLimitedStockEntry, names map[int64]string) HeldVendorsForItem {
	out := HeldVendorsForItem{ItemID: itemID}
	idStr := strconv.FormatInt(itemID, 10)

	type acc struct {
		row HeldVendorForItemRow
	}
	byNPC := map[int64]*acc{}
	get := func(npcID int64) *acc {
		if a, ok := byNPC[npcID]; ok {
			return a
		}
		a := &acc{row: HeldVendorForItemRow{NPCID: npcID}}
		byNPC[npcID] = a
		return a
	}

	// 1. item_source.sold_by (annot:foreverfraddons) — first valid statement wins.
	for i := range itemSourceStmts {
		st := itemSourceStmts[i]
		if st.Kind != "item_source" || st.Property != "sold_by" || st.EntityID != idStr {
			continue
		}
		var v heldSoldByValue
		if !decodeStatementJSON(st.ValueJSON, &v) || len(v.NPCIDs) == 0 {
			continue
		}
		out.HasSoldBy = true
		out.SoldByLayer = st.Layer
		out.SoldBySource = st.Source
		out.SoldByBuild = st.TargetBuild
		out.SoldByAttribution = v.Attribution
		out.SoldBySliceBuild = v.SliceBuild
		out.SoldBySourceCommit = v.SourceCommit
		out.SoldByDeclaredCount = v.Count
		for _, nid := range v.NPCIDs {
			if nid <= 0 {
				continue
			}
			a := get(nid)
			a.row.InSoldBy = true
		}
		break
	}

	// 2. world:eglink vendor stock rows that stock this exact item id.
	egSeen := map[int64]bool{}
	for i := range vendorStockStmts {
		st := vendorStockStmts[i]
		if st.Kind != "vendor" || st.Property != "stock" {
			continue
		}
		npcID, err := strconv.ParseInt(strings.TrimSpace(st.EntityID), 10, 64)
		if err != nil || npcID <= 0 {
			continue
		}
		var stock []VendorStockItem
		if !decodeStatementJSON(st.ValueJSON, &stock) {
			continue
		}
		var match *VendorStockItem
		for j := range stock {
			if stock[j].ItemID == itemID {
				it := stock[j]
				match = &it
				break
			}
		}
		if match == nil {
			continue
		}
		a := get(npcID)
		a.row.EGObserved = true
		a.row.Stack = match.Stack
		a.row.Costs = match.Costs
		a.row.ClientBuyPrice = match.ClientBuyPrice
		a.row.PriceKey5Match = match.PriceKey5Match
		a.row.EntrySources = match.EntrySources
		a.row.Layer = st.Layer
		a.row.Source = st.Source
		a.row.TargetBuild = st.TargetBuild
		if !egSeen[npcID] {
			egSeen[npcID] = true
			out.EGRows++
		}
		if out.EGLayer == "" {
			out.EGLayer = st.Layer
			out.EGSource = st.Source
			out.EGBuild = st.TargetBuild
		}
	}

	if len(byNPC) == 0 {
		out.Rows = []HeldVendorForItemRow{}
		return out
	}
	rows := make([]HeldVendorForItemRow, 0, len(byNPC))
	for _, a := range byNPC {
		if a.row.InSoldBy {
			out.InSoldByTotal++
		}
		if a.row.EGObserved {
			out.EGObservedTotal++
		}
		if e, ok := limitedStock[a.row.NPCID]; ok {
			mx, rs := e.MaxCount, e.RestockSeconds
			a.row.StockMax = &mx
			a.row.RestockSeconds = &rs
		}
		name := ""
		if names != nil {
			name = strings.TrimSpace(names[a.row.NPCID])
		}
		if name == "" {
			name = fmt.Sprintf("NPC %d", a.row.NPCID)
		}
		a.row.Name = name
		rows = append(rows, a.row)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].NPCID < rows[j].NPCID })
	out.Rows = rows
	return out
}

// HeldDroppedByNPC is one loot-drop NPC row from item_source.dropped_by.
type HeldDroppedByNPC struct {
	NPCID          int64 `json:"npc_id"`
	ChancePer10000 int64 `json:"chance_per_10000"`
}

// HeldDroppedBy is the parsed item_source.dropped_by payload. NPCs holds the
// deduped, NPC-id-sorted entries; DeclaredCount is the payload's own count
// field (cross-checked against len(NPCs)).
type HeldDroppedBy struct {
	NPCs           []HeldDroppedByNPC
	DeclaredCount  int
	DuplicateCount int
	Attribution    string
	Source         string
	TargetBuild    string
	SliceBuild     string
	SourceCommit   string
}

// ParseDroppedByValue parses an item_source.dropped_by JSON value. ok is false
// when the value cannot be decoded or carries no positive NPC entries.
func ParseDroppedByValue(raw string) (*HeldDroppedBy, bool) {
	var v struct {
		NPCs         []HeldDroppedByNPC `json:"npcs"`
		Count        int                `json:"count"`
		Attribution  string             `json:"attribution"`
		Source       string             `json:"source"`
		TargetBuild  string             `json:"target_build"`
		SliceBuild   string             `json:"slice_build"`
		SourceCommit string             `json:"source_commit"`
	}
	if !decodeStatementJSON(raw, &v) {
		return nil, false
	}
	out := &HeldDroppedBy{
		DeclaredCount: v.Count,
		Attribution:   v.Attribution,
		Source:        v.Source,
		TargetBuild:   v.TargetBuild,
		SliceBuild:    v.SliceBuild,
		SourceCommit:  v.SourceCommit,
	}
	seen := map[int64]bool{}
	entries := make([]HeldDroppedByNPC, 0, len(v.NPCs))
	for _, e := range v.NPCs {
		if e.NPCID <= 0 {
			continue
		}
		if seen[e.NPCID] {
			out.DuplicateCount++
			continue
		}
		seen[e.NPCID] = true
		entries = append(entries, e)
	}
	if len(entries) == 0 {
		return out, false
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].NPCID < entries[j].NPCID })
	out.NPCs = entries
	return out, true
}

// DropChanceText formats a per-10,000 community loot-table chance as a
// percentage with at most two decimals (1250 -> "12.5%", 10000 -> "100%").
// Zero (or negative) means the rate is unmeasured: "rate unknown", never "0%".
func DropChanceText(chancePer10000 int64) string {
	if chancePer10000 <= 0 {
		return "rate unknown"
	}
	whole := chancePer10000 / 100
	frac := chancePer10000 % 100
	switch {
	case frac == 0:
		return fmt.Sprintf("%d%%", whole)
	case frac%10 == 0:
		return fmt.Sprintf("%d.%d%%", whole, frac/10)
	default:
		return fmt.Sprintf("%d.%02d%%", whole, frac)
	}
}

// VendorStockStatementsForItem returns the world:eglink vendor stock
// statements whose stock array contains itemID (exact numeric item_id match).
func VendorStockStatementsForItem(ctx context.Context, pool *pgxpool.Pool, itemID int64) ([]StatementRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT s.guid, s.kind, s.entity_id, s.property, s.value_json::text, s.rank, s.layer,
       COALESCE(s.source, ''), COALESCE(s.target_build, ''), COALESCE(s.retrieved_at, '')
  FROM public.statements s
 WHERE s.kind = 'vendor' AND s.property = 'stock'
   AND EXISTS (
        SELECT 1
          FROM jsonb_array_elements(`+jsonbArrayExpr("s.value_json")+`) AS e
         WHERE CASE WHEN e->>'item_id' ~ '^[0-9]+$' THEN (e->>'item_id')::bigint END = $1::bigint
   )
 ORDER BY (CASE WHEN s.entity_id ~ '^[0-9]+$' THEN s.entity_id::bigint ELSE 0 END) ASC, s.guid ASC`, itemID)
	if err != nil {
		return nil, fmt.Errorf("query vendor stock for item: %w", err)
	}
	defer rows.Close()
	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan vendor stock for item: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func soldByStatementsForItem(ctx context.Context, pool *pgxpool.Pool, itemID int64) ([]StatementRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements
 WHERE kind = 'item_source' AND entity_id = $1 AND property = 'sold_by'
 ORDER BY rank DESC, guid ASC`, strconv.FormatInt(itemID, 10))
	if err != nil {
		return nil, fmt.Errorf("query item_source sold_by: %w", err)
	}
	defer rows.Close()
	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan item_source sold_by: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// heldVendorNames resolves NPC names for the union vendor ids (npc.name
// preferred, vendor.name fallback — the same name sources the section readers
// use).
func heldVendorNames(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	idStrs := make([]string, 0, len(ids))
	for _, id := range ids {
		idStrs = append(idStrs, strconv.FormatInt(id, 10))
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, kind, value_json::text
  FROM public.v_field_provenance
 WHERE property = 'name' AND kind IN ('npc', 'vendor') AND entity_id = ANY($1::text[])
 ORDER BY (CASE WHEN kind = 'npc' THEN 0 ELSE 1 END), entity_id`, idStrs)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var eid, kind, raw string
		if err := rows.Scan(&eid, &kind, &raw); err != nil {
			return out, err
		}
		id, perr := strconv.ParseInt(eid, 10, 64)
		if perr != nil || out[id] != "" {
			continue
		}
		if s, ok := DecodeJSONString(raw); ok && strings.TrimSpace(s) != "" {
			out[id] = strings.TrimSpace(s)
		}
	}
	return out, rows.Err()
}

// heldVendorLayersPresent reports whether either held vendor layer exists at
// all (so an empty answer can distinguish "no vendors for this item" from "the
// vendor layers are absent").
func heldVendorLayersPresent(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	var present bool
	err := pool.QueryRow(ctx, `
SELECT EXISTS(SELECT 1 FROM public.entities WHERE kind = 'vendor')
    OR EXISTS(SELECT 1 FROM public.v_field_provenance WHERE kind = 'vendor' AND property = 'stock')
    OR EXISTS(SELECT 1 FROM public.v_field_provenance WHERE kind = 'item_source' AND property = 'sold_by')`).Scan(&present)
	if err != nil {
		return false, err
	}
	return present, nil
}

// QueryHeldVendorsForItem is the DB-backed entry point for the shared held
// vendor union. Returns "vendor layer empty" when neither held vendor layer is
// populated at all (callers map that to layer-unavailable), otherwise the
// sorted union rows with resolved NPC names.
func QueryHeldVendorsForItem(ctx context.Context, pool *pgxpool.Pool, itemID int64) (*HeldVendorsForItem, error) {
	if pool == nil {
		return &HeldVendorsForItem{ItemID: itemID, Rows: []HeldVendorForItemRow{}}, nil
	}
	soldStmts, err := soldByStatementsForItem(ctx, pool, itemID)
	if err != nil {
		return nil, err
	}
	vendorStmts, err := VendorStockStatementsForItem(ctx, pool, itemID)
	if err != nil {
		return nil, err
	}
	res := HeldVendorsFromStatements(itemID, soldStmts, vendorStmts, nil)
	if len(res.Rows) == 0 && !res.HasSoldBy {
		present, perr := heldVendorLayersPresent(ctx, pool)
		if perr == nil && !present {
			return nil, fmt.Errorf("vendor layer empty")
		}
	}
	if len(res.Rows) > 0 {
		limited := map[int64]HeldLimitedStockEntry{}
		if ls, lerr := QueryLimitedStockForItem(ctx, pool, itemID); lerr == nil && ls != nil {
			for _, e := range ls.Entries {
				limited[e.NPCID] = HeldLimitedStockEntry{ItemID: itemID, MaxCount: e.MaxCount, RestockSeconds: e.RestockSeconds}
			}
		}
		var names map[int64]string
		if nn, nerr := heldVendorNames(ctx, pool, res.NPCIDs()); nerr == nil {
			names = nn
		}
		res = HeldVendorsFromStatementsWithLimitedStock(itemID, soldStmts, vendorStmts, limited, names)
	}
	return &res, nil
}
