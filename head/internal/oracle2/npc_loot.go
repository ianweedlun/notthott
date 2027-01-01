package oracle2

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Shared read-only NPC loot-drop union for one NPC: the union of the held
// loot-drop layer (annot:foreverfraddons item_source.dropped_by recorded
// loot-drop table with per-10,000 chance) and the held designed/recorded
// item_source rows naming this NPC as a source. One reader so the record API,
// the HTML record page, and the ask engine report the exact same Loot item set
// and count. This is the NPC-side mirror of QueryDroppedByForItem /
// QueryVendorStockForNPC.

// NPCLootNote is the honest provenance note shared by the API, the HTML Loot
// section, and ask prose.
const NPCLootNote = "Union of held NPC loot-drop layers: annot:foreverfraddons item_source.dropped_by (recorded loot-drop table; chance_per_10000, 0 = rate unknown, never 0%) and held item_source designed/recorded NPC source rows (designed acquisition, not mob drop rolls). in_dropped_by / loot_recorded flag dropped_by rows; designed flags designed rows; designed-only rows carry rate 'no held drop rate'. Recorded layers, not a complete live in-game census."

// NPCLootDesignedOnlyRateText is the honest rate label for union rows that
// come only from designed/recorded item_source rows (never a fabricated drop
// chance and never "rate unknown", which is reserved for dropped_by rows with a
// held 0 chance_per_10000).
const NPCLootDesignedOnlyRateText = "no held drop rate"

// NPCLootDesignedRow is one designed/recorded item_source row naming this NPC
// as a source (world:polestar or world:eglink item_source array element).
type NPCLootDesignedRow struct {
	ItemID int64
	Origin string // "designed" | "recorded"
	Chance *float64
	Layer  string
	Build  string
	Source string
}

// NPCLootRow is one union loot item for an NPC. ChancePer10000 is set only
// when the item is in item_source.dropped_by (0 = rate unknown, rendered as
// "rate unknown", never "0%"); designed-only rows keep it nil and carry
// RateText "no held drop rate".
type NPCLootRow struct {
	ItemID         int64
	Name           string
	InDroppedBy    bool
	Designed       bool
	DesignedOrigin string
	ChancePer10000 *int64
	RateText       string
	DesignedChance *float64
	Layer          string
	Build          string
	Source         string
}

// Href returns the item record path.
func (r NPCLootRow) Href() string {
	return fmt.Sprintf("/items/%d", r.ItemID)
}

// ProvenanceLabel renders the row's lead layer/build label.
func (r NPCLootRow) ProvenanceLabel() string {
	if r.Build != "" {
		return fmt.Sprintf("%s (%s)", r.Layer, r.Build)
	}
	return r.Layer
}

// OriginKey is the row's source class label (kept in the legacy
// source_origin/origin keys for row-key compatibility).
func (r NPCLootRow) OriginKey() string {
	switch {
	case r.InDroppedBy && r.Designed:
		return "dropped_by+designed"
	case r.InDroppedBy:
		return "dropped_by"
	case r.Designed && strings.TrimSpace(r.DesignedOrigin) != "":
		return r.DesignedOrigin
	case r.Designed:
		return "designed"
	}
	return ""
}

// APIRow returns the canonical union row map shared by the record API and the
// ask engine (exact shape parity): {item_id, id, name, href, in_dropped_by,
// loot_recorded, designed, rate, source_kind, source_origin, origin, layer,
// build, provenance} plus chance_per_10000 only on dropped_by rows and
// designed chance only when a designed row holds one.
func (r NPCLootRow) APIRow() map[string]any {
	origin := r.OriginKey()
	row := map[string]any{
		"item_id":       r.ItemID,
		"id":            r.ItemID,
		"name":          r.Name,
		"href":          r.Href(),
		"in_dropped_by": r.InDroppedBy,
		"loot_recorded": r.InDroppedBy,
		"designed":      r.Designed,
		"rate":          r.RateText,
		"source_kind":   "npc",
		"source_origin": origin,
		"origin":        origin,
		"layer":         r.Layer,
		"build":         r.Build,
		"provenance":    r.ProvenanceLabel(),
	}
	if r.InDroppedBy && r.ChancePer10000 != nil {
		row["chance_per_10000"] = *r.ChancePer10000
	}
	if r.Designed && r.DesignedChance != nil {
		row["chance"] = *r.DesignedChance
		row["designed_chance"] = *r.DesignedChance
	}
	return row
}

// NPCLootForNPC is the single shared read result for an NPC's held loot union.
type NPCLootForNPC struct {
	NPCID int64
	Rows  []NPCLootRow

	HasDroppedBy          bool
	DroppedByLayer        string
	DroppedBySource       string
	DroppedByBuild        string
	DroppedByAttribution  string
	DroppedBySliceBuild   string
	DroppedBySourceCommit string

	HasDesigned    bool
	DesignedLayer  string
	DesignedSource string
	DesignedBuild  string

	DroppedByTotal    int
	DesignedTotal     int
	DesignedOnlyTotal int
	BothTotal         int

	// ExtraLayers holds read-side Ledger layers merged into Rows on top of the
	// canonical layers (empty for the canonical-only union).
	ExtraLayers  []string
	LedgerMerged bool
}

// DroppedByLayerName is the dropped_by layer name (honest default when
// statement metadata is absent in a synthetic fixture).
func (l NPCLootForNPC) DroppedByLayerName() string {
	if strings.TrimSpace(l.DroppedByLayer) != "" {
		return l.DroppedByLayer
	}
	return "annot:foreverfraddons"
}

// DesignedLayerName is the designed-row layer name.
func (l NPCLootForNPC) DesignedLayerName() string {
	if strings.TrimSpace(l.DesignedLayer) != "" {
		return l.DesignedLayer
	}
	return "world:polestar"
}

// LayerNames returns the contributing layers in deterministic order.
func (l NPCLootForNPC) LayerNames() []string {
	out := make([]string, 0, 2+len(l.ExtraLayers))
	add := func(name string) {
		if strings.TrimSpace(name) == "" {
			return
		}
		for _, prev := range out {
			if prev == name {
				return
			}
		}
		out = append(out, name)
	}
	if l.DroppedByTotal > 0 && (l.DroppedByLayer != "" || !l.LedgerMerged) {
		add(l.DroppedByLayerName())
	}
	if l.DesignedTotal > 0 {
		add(l.DesignedLayerName())
	}
	for _, name := range l.ExtraLayers {
		add(name)
	}
	return out
}

// AttributionText returns the attribution strings for the contributing layers.
func (l NPCLootForNPC) AttributionText() string {
	parts := make([]string, 0, 1+len(l.ExtraLayers))
	if l.DroppedByTotal > 0 {
		a := strings.TrimSpace(l.DroppedByAttribution)
		if a == "" {
			a = ForeverFraddonsAttribution
		}
		parts = append(parts, a)
	}
	for _, layer := range l.ExtraLayers {
		a := strings.TrimSpace(LedgerLayerAttribution(layer))
		if a == "" {
			continue
		}
		dup := false
		for _, prev := range parts {
			if prev == a {
				dup = true
				break
			}
		}
		if !dup {
			parts = append(parts, a)
		}
	}
	return strings.Join(parts, " ")
}

// NoteText returns the honest provenance note for the union, noting read-side
// Ledger drop_rate merges when present.
func (l NPCLootForNPC) NoteText() string {
	if l.LedgerMerged {
		return NPCLootNote + " Also merged at read time: Ledger statement_assertions drop_rate rows from community:foreverdb (ForeverDB) and annot:whatitdrops (WhatItDrops), including NULL/unknown-rate drops rendered as rate unknown; canonical measured rates win when present and rates are never rendered as 0%."
	}
	return NPCLootNote
}

// TargetBuild returns the lead contributing build.
func (l NPCLootForNPC) TargetBuild() string {
	if l.DroppedByTotal > 0 && strings.TrimSpace(l.DroppedByBuild) != "" {
		return l.DroppedByBuild
	}
	if strings.TrimSpace(l.DesignedBuild) != "" {
		return l.DesignedBuild
	}
	return ""
}

// SourceText returns the contributing statement sources.
func (l NPCLootForNPC) SourceText() string {
	parts := make([]string, 0, 2)
	if l.DroppedByTotal > 0 && strings.TrimSpace(l.DroppedBySource) != "" {
		parts = append(parts, l.DroppedBySource)
	}
	if l.DesignedTotal > 0 && strings.TrimSpace(l.DesignedSource) != "" {
		parts = append(parts, l.DesignedSource)
	}
	return strings.Join(parts, "; ")
}

// NPCLootForNPCFromStatements computes the sorted, deduped union of held loot
// items for npcID from item_source.dropped_by statements (reverse lookup: NPC
// appears in the npcs array) and that NPC's designed/recorded item_source
// rows. Every item id is compared numerically, never by substring. The union
// is keyed by item_id: one row per item, with in_dropped_by and designed both
// true when both layers name the item (drop chance carried from dropped_by).
func NPCLootForNPCFromStatements(npcID int64, droppedByStmts []StatementRow, designedRows []NPCLootDesignedRow, itemNames map[int64]string) NPCLootForNPC {
	out := NPCLootForNPC{NPCID: npcID}
	if npcID <= 0 {
		out.Rows = []NPCLootRow{}
		return out
	}

	byItem := map[int64]*NPCLootRow{}
	get := func(itemID int64) *NPCLootRow {
		if r, ok := byItem[itemID]; ok {
			return r
		}
		r := &NPCLootRow{ItemID: itemID}
		byItem[itemID] = r
		return r
	}

	// 1. item_source.dropped_by (annot:foreverfraddons): reverse membership.
	for i := range droppedByStmts {
		st := droppedByStmts[i]
		if st.Kind != "item_source" || st.Property != "dropped_by" {
			continue
		}
		itemID, err := strconv.ParseInt(strings.TrimSpace(st.EntityID), 10, 64)
		if err != nil || itemID <= 0 {
			continue
		}
		parsed, ok := ParseDroppedByValue(st.ValueJSON)
		if !ok || len(parsed.NPCs) == 0 {
			continue
		}
		var chance int64
		found := false
		for _, e := range parsed.NPCs {
			if e.NPCID == npcID {
				chance = e.ChancePer10000
				found = true
				break
			}
		}
		if !found {
			continue
		}
		row := get(itemID)
		row.InDroppedBy = true
		if row.ChancePer10000 == nil {
			cv := chance
			row.ChancePer10000 = &cv
		}
		if !out.HasDroppedBy {
			out.HasDroppedBy = true
			out.DroppedByLayer = st.Layer
			out.DroppedBySource = st.Source
			if strings.TrimSpace(out.DroppedBySource) == "" {
				out.DroppedBySource = parsed.Source
			}
			out.DroppedByBuild = st.TargetBuild
			if strings.TrimSpace(out.DroppedByBuild) == "" {
				out.DroppedByBuild = parsed.TargetBuild
			}
			out.DroppedByAttribution = parsed.Attribution
			out.DroppedBySliceBuild = parsed.SliceBuild
			out.DroppedBySourceCommit = parsed.SourceCommit
		}
	}

	// 2. Designed/recorded item_source rows naming this NPC.
	seenDesigned := map[string]bool{}
	for i := range designedRows {
		dr := designedRows[i]
		if dr.ItemID <= 0 {
			continue
		}
		origin := strings.TrimSpace(dr.Origin)
		if origin == "" {
			origin = "designed"
		}
		key := fmt.Sprintf("%d\x00%s", dr.ItemID, origin)
		if seenDesigned[key] {
			continue
		}
		seenDesigned[key] = true
		row := get(dr.ItemID)
		row.Designed = true
		if row.DesignedOrigin == "" || origin == "designed" {
			row.DesignedOrigin = origin
		}
		if dr.Chance != nil && (row.DesignedChance == nil || origin == "designed") {
			cv := *dr.Chance
			row.DesignedChance = &cv
		}
		if !out.HasDesigned || (out.DesignedLayer == "world:eglink" && dr.Layer == "world:polestar") {
			out.HasDesigned = true
			if strings.TrimSpace(dr.Layer) != "" {
				out.DesignedLayer = dr.Layer
			}
			if strings.TrimSpace(dr.Build) != "" {
				out.DesignedBuild = dr.Build
			}
			if strings.TrimSpace(dr.Source) != "" {
				out.DesignedSource = dr.Source
			}
		}
	}

	if len(byItem) == 0 {
		out.Rows = []NPCLootRow{}
		return out
	}
	rows := make([]NPCLootRow, 0, len(byItem))
	for _, r := range byItem {
		if r.InDroppedBy {
			if r.ChancePer10000 == nil {
				cv := int64(0)
				r.ChancePer10000 = &cv
			}
			r.RateText = DropChanceText(*r.ChancePer10000)
			r.Layer = out.DroppedByLayerName()
			r.Build = out.DroppedByBuild
			r.Source = out.DroppedBySource
		} else {
			r.ChancePer10000 = nil
			r.RateText = NPCLootDesignedOnlyRateText
			r.Layer = out.DesignedLayerName()
			r.Build = out.DesignedBuild
			r.Source = out.DesignedSource
		}
		if name := strings.TrimSpace(itemNames[r.ItemID]); name != "" {
			r.Name = name
		}
		r.Name = strings.TrimSpace(r.Name)
		if r.Name == "" {
			r.Name = fmt.Sprintf("Item %d", r.ItemID)
		}
		if r.InDroppedBy {
			out.DroppedByTotal++
		}
		if r.Designed {
			out.DesignedTotal++
		}
		if r.InDroppedBy && r.Designed {
			out.BothTotal++
		}
		if r.Designed && !r.InDroppedBy {
			out.DesignedOnlyTotal++
		}
		rows = append(rows, *r)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ItemID < rows[j].ItemID })
	out.Rows = rows
	return out
}

// APIRows returns the canonical row maps for the shared union (sorted by
// item_id).
func (l NPCLootForNPC) APIRows() []map[string]any {
	out := make([]map[string]any, 0, len(l.Rows))
	for _, r := range l.Rows {
		out = append(out, r.APIRow())
	}
	return out
}

func npcLootDroppedByStatements(ctx context.Context, pool *pgxpool.Pool, npcID int64) ([]StatementRow, error) {
	if pool == nil {
		return nil, nil
	}
	npcStr := strconv.FormatInt(npcID, 10)
	rows, err := pool.Query(ctx, `
SELECT s.guid, s.kind, s.entity_id, s.property, s.value_json::text, s.rank, s.layer,
       COALESCE(s.source, ''), COALESCE(s.target_build, ''), COALESCE(s.retrieved_at, '')
  FROM public.statements s
 WHERE s.kind = 'item_source' AND s.property = 'dropped_by'
   AND s.entity_id ~ '^[0-9]+$'
   AND jsonb_typeof(s.value_json->'npcs') = 'array'
   AND EXISTS (
        SELECT 1
          FROM jsonb_array_elements(s.value_json->'npcs') AS e
         WHERE CASE WHEN e->>'npc_id' ~ '^[0-9]+$' THEN (e->>'npc_id')::bigint END = $1::bigint
   )
   AND EXISTS (SELECT 1 FROM public.entities ie WHERE ie.kind = 'item' AND ie.id = s.entity_id)
   AND EXISTS (SELECT 1 FROM public.entities ne WHERE ne.kind = 'npc' AND ne.id = $2)
 ORDER BY (CASE WHEN s.entity_id ~ '^[0-9]+$' THEN s.entity_id::bigint ELSE 0 END) ASC, s.guid ASC`, npcID, npcStr)
	if err != nil {
		return nil, fmt.Errorf("query item_source dropped_by for npc: %w", err)
	}
	defer rows.Close()
	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan item_source dropped_by for npc: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func npcLootDesignedRows(ctx context.Context, pool *pgxpool.Pool, npcID int64) ([]NPCLootDesignedRow, error) {
	if pool == nil {
		return nil, nil
	}
	npcStr := strconv.FormatInt(npcID, 10)
	rows, err := pool.Query(ctx, `
SELECT vp.entity_id, vp.property, COALESCE(v.el->>'chance', ''), vp.layer,
       COALESCE(vp.target_build, ''), COALESCE(vp.source, '')
  FROM public.v_field_provenance vp, jsonb_array_elements(vp.value_json::jsonb) AS v(el)
 WHERE vp.kind = 'item_source' AND vp.property IN ('designed', 'recorded')
   AND v.el->>'source_kind' = 'npc' AND v.el->>'source_id' = $1
   AND vp.entity_id ~ '^[0-9]+$'
   AND EXISTS (SELECT 1 FROM public.entities ie WHERE ie.kind = 'item' AND ie.id = vp.entity_id)
   AND EXISTS (SELECT 1 FROM public.entities ne WHERE ne.kind = 'npc' AND ne.id = $1)
 ORDER BY (CASE WHEN vp.entity_id ~ '^[0-9]+$' THEN vp.entity_id::bigint ELSE 0 END) ASC, vp.property ASC`, npcStr)
	if err != nil {
		return nil, fmt.Errorf("query item_source designed rows for npc: %w", err)
	}
	defer rows.Close()
	var out []NPCLootDesignedRow
	for rows.Next() {
		var eid, prop, chanceStr, layer, build, source string
		if err := rows.Scan(&eid, &prop, &chanceStr, &layer, &build, &source); err != nil {
			return nil, fmt.Errorf("scan item_source designed rows for npc: %w", err)
		}
		id, perr := strconv.ParseInt(eid, 10, 64)
		if perr != nil || id <= 0 {
			continue
		}
		var chance *float64
		if prop == "designed" && strings.TrimSpace(chanceStr) != "" {
			if f, ferr := strconv.ParseFloat(chanceStr, 64); ferr == nil {
				chance = &f
			}
		}
		out = append(out, NPCLootDesignedRow{
			ItemID: id, Origin: prop, Chance: chance, Layer: layer, Build: build, Source: source,
		})
	}
	return out, rows.Err()
}

// QueryNPCLootForNPC is the DB-backed entry point for the shared NPC loot
// union for one NPC.
func QueryNPCLootForNPC(ctx context.Context, pool *pgxpool.Pool, npcID int64) (*NPCLootForNPC, error) {
	if pool == nil || npcID <= 0 {
		res := NPCLootForNPCFromStatements(npcID, nil, nil, nil)
		return &res, nil
	}
	dropStmts, err := npcLootDroppedByStatements(ctx, pool, npcID)
	if err != nil {
		return nil, err
	}
	desRows, err := npcLootDesignedRows(ctx, pool, npcID)
	if err != nil {
		return nil, err
	}
	res := NPCLootForNPCFromStatements(npcID, dropStmts, desRows, nil)
	if len(res.Rows) > 0 {
		ids := make([]int64, 0, len(res.Rows))
		for _, r := range res.Rows {
			ids = append(ids, r.ItemID)
		}
		if names, nerr := heldItemNames(ctx, pool, ids); nerr == nil {
			res = NPCLootForNPCFromStatements(npcID, dropStmts, desRows, names)
		}
	}
	return &res, nil
}
