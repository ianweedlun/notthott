package oracle2

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Shared read-only reverse vendor-stock union for one NPC: the union of the
// held vendor layers (annot:foreverfraddons item_source.sold_by recorded
// vendor-stock annotation + world:eglink observed vendor stock). One reader so
// the record API, the HTML record page, and the ask engine report the exact
// same Sells item set and count. This is the NPC-side mirror of
// HeldVendorsFromStatements / QueryHeldVendorsForItem (Slice 3).

// VendorStockNote is the honest provenance note shared by the API, the HTML
// Sells section, and ask prose.
const VendorStockNote = "Union of held vendor-stock layers: annot:foreverfraddons item_source.sold_by (recorded vendor-stock annotation) and world:eglink observed vendor stock; in_vend / eg_observed flag which layer contributes each row. Recorded layers, not a complete live in-game census."

// VendorStockForNPCRow is one union stock item for an NPC. EG observed stock
// details (stack/costs/client buy price/entry sources) are carried only when
// world:eglink actually observed the vendor stocking the item. CostCopper is
// nil when unknown (vend-only items never fabricate a free 0 price).
type VendorStockForNPCRow struct {
	ItemID         int64
	Name           string
	InVend         bool
	EGObserved     bool
	Stack          *int64
	Costs          map[string]int64
	ClientBuyPrice *int64
	PriceKey5Match *bool
	EntrySources   *int64
	CostCopper     *int64
	CostText       string
	// StockMax and RestockSeconds are present ONLY when the NPC has a held
	// annot:foreverfraddons npc.limited_stock entry for this item: base stock
	// capacity and base restock interval from server config (never live
	// remaining stock or a live countdown timer).
	StockMax       *int64
	RestockSeconds *int64
	Layer          string
	Build          string
	Source         string
}

// Href returns the item record path.
func (r VendorStockForNPCRow) Href() string {
	return fmt.Sprintf("/items/%d", r.ItemID)
}

// ProvenanceLabel renders the row's lead layer/build label.
func (r VendorStockForNPCRow) ProvenanceLabel() string {
	if r.Build != "" {
		return fmt.Sprintf("%s (%s)", r.Layer, r.Build)
	}
	return r.Layer
}

// APIRow returns the canonical union row map shared by the record API and the
// ask engine (exact shape parity): {item_id, id, name, href, in_vend,
// eg_observed, layer, build, provenance} plus EG observed details only when
// eg_observed, and cost_copper/cost_text only when a cost is actually known.
func (r VendorStockForNPCRow) APIRow() map[string]any {
	row := map[string]any{
		"item_id":     r.ItemID,
		"id":          r.ItemID,
		"name":        r.Name,
		"href":        r.Href(),
		"in_vend":     r.InVend,
		"eg_observed": r.EGObserved,
		"layer":       r.Layer,
		"build":       r.Build,
		"provenance":  r.ProvenanceLabel(),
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
	if r.CostCopper != nil {
		row["cost_copper"] = *r.CostCopper
		row["cost_text"] = r.CostText
	}
	if r.StockMax != nil {
		row["stock_max"] = *r.StockMax
	}
	if r.RestockSeconds != nil {
		row["restock_seconds"] = *r.RestockSeconds
	}
	return row
}

// VendorStockForNPC is the single shared read result for an NPC's held vendor
// stock union.
type VendorStockForNPC struct {
	NPCID int64
	Rows  []VendorStockForNPCRow

	HasVend            bool
	VendLayer          string
	VendSource         string
	VendBuild          string
	VendAttribution    string
	VendSliceBuild     string
	VendSourceCommit   string
	VendDeclaredCounts int

	HasEG    bool
	EGLayer  string
	EGSource string
	EGBuild  string

	InVendTotal         int
	EGObservedTotal     int
	MissingEntrySources int
}

// VendLayerName is the vend layer name (honest default when statement metadata
// is absent in a synthetic fixture).
func (v VendorStockForNPC) VendLayerName() string {
	if strings.TrimSpace(v.VendLayer) != "" {
		return v.VendLayer
	}
	return "annot:foreverfraddons"
}

// EGLayerName is the EG observed layer name.
func (v VendorStockForNPC) EGLayerName() string {
	if strings.TrimSpace(v.EGLayer) != "" {
		return v.EGLayer
	}
	return "world:eglink"
}

// LayerNames returns the contributing layers in deterministic order.
func (v VendorStockForNPC) LayerNames() []string {
	out := make([]string, 0, 2)
	if v.InVendTotal > 0 {
		out = append(out, v.VendLayerName())
	}
	if v.EGObservedTotal > 0 {
		out = append(out, v.EGLayerName())
	}
	return out
}

// AttributionText returns the attribution strings for the contributing layers.
func (v VendorStockForNPC) AttributionText() string {
	parts := make([]string, 0, 2)
	if v.InVendTotal > 0 {
		a := strings.TrimSpace(v.VendAttribution)
		if a == "" {
			a = ForeverFraddonsAttribution
		}
		parts = append(parts, a)
	}
	if v.EGObservedTotal > 0 {
		parts = append(parts, EGLinkAttribution)
	}
	return strings.Join(parts, " ")
}

// TargetBuild returns the lead contributing build.
func (v VendorStockForNPC) TargetBuild() string {
	if v.InVendTotal > 0 && strings.TrimSpace(v.VendBuild) != "" {
		return v.VendBuild
	}
	if strings.TrimSpace(v.EGBuild) != "" {
		return v.EGBuild
	}
	return ""
}

// SourceText returns the contributing statement sources.
func (v VendorStockForNPC) SourceText() string {
	parts := make([]string, 0, 2)
	if v.InVendTotal > 0 && strings.TrimSpace(v.VendSource) != "" {
		parts = append(parts, v.VendSource)
	}
	if v.EGObservedTotal > 0 && strings.TrimSpace(v.EGSource) != "" {
		parts = append(parts, v.EGSource)
	}
	return strings.Join(parts, "; ")
}

// FormatCopperGSC formats a copper amount the same way the ask engine's
// expand answers do (1276777 -> "127g 67s 77c", 0 -> "0c").
func FormatCopperGSC(copper int64) string {
	if copper <= 0 {
		return "0c"
	}
	g := copper / 10000
	s := (copper % 10000) / 100
	c := copper % 100
	var parts []string
	if g > 0 {
		parts = append(parts, strconv.FormatInt(g, 10)+"g")
	}
	if s > 0 {
		parts = append(parts, strconv.FormatInt(s, 10)+"s")
	}
	if c > 0 || len(parts) == 0 {
		parts = append(parts, strconv.FormatInt(c, 10)+"c")
	}
	return strings.Join(parts, " ")
}

// VendorStockForNPCFromStatements computes the sorted, deduped union of held
// vendor stock items for npcID from item_source.sold_by statements (reverse
// lookup: NPC appears in npc_ids) and that NPC's vendor.stock statements.
// Every item id is compared numerically, never by substring. itemNames, when
// non-nil, supplies resolved item names; missing names fall back to the EG
// stock row name, then "Item <id>".
func VendorStockForNPCFromStatements(npcID int64, soldByStmts, vendorStockStmts []StatementRow, itemNames map[int64]string) VendorStockForNPC {
	return VendorStockForNPCFromStatementsWithLimitedStock(npcID, soldByStmts, vendorStockStmts, nil, itemNames)
}

// VendorStockForNPCFromStatementsWithLimitedStock is
// VendorStockForNPCFromStatements plus optional npc.limited_stock annotations
// keyed by item_id for this NPC. Non-limited rows never carry
// stock_max/restock_seconds; the union item set and counts are unchanged.
func VendorStockForNPCFromStatementsWithLimitedStock(npcID int64, soldByStmts, vendorStockStmts []StatementRow, limitedStock map[int64]HeldLimitedStockEntry, itemNames map[int64]string) VendorStockForNPC {
	out := VendorStockForNPC{NPCID: npcID}
	if npcID <= 0 {
		out.Rows = []VendorStockForNPCRow{}
		return out
	}

	byItem := map[int64]*VendorStockForNPCRow{}
	get := func(itemID int64) *VendorStockForNPCRow {
		if r, ok := byItem[itemID]; ok {
			return r
		}
		r := &VendorStockForNPCRow{ItemID: itemID}
		byItem[itemID] = r
		return r
	}

	// 1. item_source.sold_by (annot:foreverfraddons): reverse membership.
	for i := range soldByStmts {
		st := soldByStmts[i]
		if st.Kind != "item_source" || st.Property != "sold_by" {
			continue
		}
		itemID, err := strconv.ParseInt(strings.TrimSpace(st.EntityID), 10, 64)
		if err != nil || itemID <= 0 {
			continue
		}
		var v heldSoldByValue
		if !decodeStatementJSON(st.ValueJSON, &v) || len(v.NPCIDs) == 0 {
			continue
		}
		contains := false
		for _, nid := range v.NPCIDs {
			if nid == npcID {
				contains = true
				break
			}
		}
		if !contains {
			continue
		}
		row := get(itemID)
		row.InVend = true
		if !out.HasVend {
			out.HasVend = true
			out.VendLayer = st.Layer
			out.VendSource = st.Source
			out.VendBuild = st.TargetBuild
			out.VendAttribution = v.Attribution
			out.VendSliceBuild = v.SliceBuild
			out.VendSourceCommit = v.SourceCommit
		}
		if v.Count > 0 {
			out.VendDeclaredCounts += v.Count
		}
	}

	// 2. world:eglink vendor stock rows for this exact NPC entity id.
	npcStr := strconv.FormatInt(npcID, 10)
	for i := range vendorStockStmts {
		st := vendorStockStmts[i]
		if st.Kind != "vendor" || st.Property != "stock" || strings.TrimSpace(st.EntityID) != npcStr {
			continue
		}
		var stock []VendorStockItem
		if !decodeStatementJSON(st.ValueJSON, &stock) {
			continue
		}
		if !out.HasEG {
			out.HasEG = true
			out.EGLayer = st.Layer
			out.EGSource = st.Source
			out.EGBuild = st.TargetBuild
		}
		for j := range stock {
			it := stock[j]
			if it.ItemID <= 0 {
				continue
			}
			row := get(it.ItemID)
			if !row.EGObserved {
				row.EGObserved = true
				row.Stack = it.Stack
				row.Costs = it.Costs
				row.ClientBuyPrice = it.ClientBuyPrice
				row.PriceKey5Match = it.PriceKey5Match
				row.EntrySources = it.EntrySources
				if strings.TrimSpace(it.Name) != "" {
					row.Name = strings.TrimSpace(it.Name)
				}
				// Existing ask-handler cost rule: costs["5"] first, then the
				// client buy price; always nil when neither is recorded (never
				// a fabricated 0).
				if it.Costs != nil {
					if c, ok := it.Costs["5"]; ok {
						cv := c
						row.CostCopper = &cv
					}
				}
				if row.CostCopper == nil && it.ClientBuyPrice != nil {
					cv := *it.ClientBuyPrice
					row.CostCopper = &cv
				}
				if row.CostCopper != nil {
					row.CostText = FormatCopperGSC(*row.CostCopper)
				}
			}
		}
	}

	if len(byItem) == 0 {
		out.Rows = []VendorStockForNPCRow{}
		return out
	}
	rows := make([]VendorStockForNPCRow, 0, len(byItem))
	for _, r := range byItem {
		if r.InVend {
			r.Layer = out.VendLayerName()
			r.Build = out.VendBuild
			r.Source = out.VendSource
		} else {
			r.Layer = out.EGLayerName()
			r.Build = out.EGBuild
			r.Source = out.EGSource
		}
		if e, ok := limitedStock[r.ItemID]; ok {
			mx, rs := e.MaxCount, e.RestockSeconds
			r.StockMax = &mx
			r.RestockSeconds = &rs
		}
		if name := strings.TrimSpace(itemNames[r.ItemID]); name != "" {
			r.Name = name
		}
		r.Name = strings.TrimSpace(r.Name)
		if r.Name == "" {
			r.Name = fmt.Sprintf("Item %d", r.ItemID)
		}
		if r.InVend {
			out.InVendTotal++
		}
		if r.EGObserved {
			out.EGObservedTotal++
			if r.EntrySources == nil {
				out.MissingEntrySources++
			}
		}
		rows = append(rows, *r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ItemID < rows[j].ItemID })
	out.Rows = rows
	return out
}

// APIRows returns the canonical row maps for the shared union (sorted by
// item_id).
func (v VendorStockForNPC) APIRows() []map[string]any {
	out := make([]map[string]any, 0, len(v.Rows))
	for _, r := range v.Rows {
		out = append(out, r.APIRow())
	}
	return out
}

func soldByStatementsForNPC(ctx context.Context, pool *pgxpool.Pool, npcID int64) ([]StatementRow, error) {
	if pool == nil {
		return nil, nil
	}
	npcStr := strconv.FormatInt(npcID, 10)
	rows, err := pool.Query(ctx, `
SELECT s.guid, s.kind, s.entity_id, s.property, s.value_json::text, s.rank, s.layer,
       COALESCE(s.source, ''), COALESCE(s.target_build, ''), COALESCE(s.retrieved_at, '')
  FROM public.statements s
 WHERE s.kind = 'item_source' AND s.property = 'sold_by'
   AND jsonb_typeof(s.value_json) = 'object'
   AND EXISTS (
        SELECT 1
          FROM jsonb_array_elements_text(COALESCE(s.value_json->'npc_ids', '[]'::jsonb)) AS e
         WHERE e = $1::text
   )
 ORDER BY (CASE WHEN s.entity_id ~ '^[0-9]+$' THEN s.entity_id::bigint ELSE 0 END) ASC, s.guid ASC`, npcStr)
	if err != nil {
		return nil, fmt.Errorf("query item_source sold_by for npc: %w", err)
	}
	defer rows.Close()
	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan item_source sold_by for npc: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func vendorStockStatementsForNPC(ctx context.Context, pool *pgxpool.Pool, npcID int64) ([]StatementRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements
 WHERE kind = 'vendor' AND property = 'stock' AND entity_id = $1
 ORDER BY rank DESC, guid ASC`, strconv.FormatInt(npcID, 10))
	if err != nil {
		return nil, fmt.Errorf("query vendor stock for npc: %w", err)
	}
	defer rows.Close()
	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan vendor stock for npc: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// heldItemNames resolves item names for the union item ids (PG item name via
// v_field_provenance; missing names stay absent and fall back to the EG row
// name or "Item <id>").
func heldItemNames(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if pool == nil || len(ids) == 0 {
		return out, nil
	}
	idStrs := make([]string, 0, len(ids))
	for _, id := range ids {
		idStrs = append(idStrs, strconv.FormatInt(id, 10))
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json::text
  FROM public.v_field_provenance
 WHERE kind = 'item' AND property = 'name' AND entity_id = ANY($1::text[])
 ORDER BY entity_id`, idStrs)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var eid, raw string
		if err := rows.Scan(&eid, &raw); err != nil {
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

// QueryVendorStockForNPC is the DB-backed entry point for the shared vendor
// stock union for one NPC.
func QueryVendorStockForNPC(ctx context.Context, pool *pgxpool.Pool, npcID int64) (*VendorStockForNPC, error) {
	if pool == nil || npcID <= 0 {
		res := VendorStockForNPCFromStatements(npcID, nil, nil, nil)
		return &res, nil
	}
	soldStmts, err := soldByStatementsForNPC(ctx, pool, npcID)
	if err != nil {
		return nil, err
	}
	vendorStmts, err := vendorStockStatementsForNPC(ctx, pool, npcID)
	if err != nil {
		return nil, err
	}
	limited, lerr := QueryLimitedStockForNPC(ctx, pool, npcID)
	if lerr != nil {
		limited = nil
	}
	res := VendorStockForNPCFromStatementsWithLimitedStock(npcID, soldStmts, vendorStmts, limited, nil)
	if len(res.Rows) > 0 {
		ids := make([]int64, 0, len(res.Rows))
		for _, r := range res.Rows {
			ids = append(ids, r.ItemID)
		}
		if names, nerr := heldItemNames(ctx, pool, ids); nerr == nil {
			res = VendorStockForNPCFromStatementsWithLimitedStock(npcID, soldStmts, vendorStmts, limited, names)
		}
	}
	return &res, nil
}
