package apiv1

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

// Additive record-API fields mirroring the SSR sections shipped on HTML record
// pages (Locations, Sources, Taught by, Loot and item sources, Quest locations).
// Every builder here is best-effort: a failing optional query omits only its own
// optional field(s) and never affects base fields or the HTTP 200 status.

const (
	sectionLocationRowCap = 10
	sectionLocationMaxOut = 50
	sectionSourceRowCap   = 30
	// Trainer rows render up to 100 so the listed rows match taught_by_total
	// (29 verified trainers for spell 116) while capping pathological lists.
	sectionTrainerRowCap = 100
	sectionLootRowCap    = 30
)

// sectionStatementQuerier is the optional cross-entity statement read extension
// on Store. Its SQL ordering matches records.pgStatementQuerier exactly so the
// first-N rows selected here are the exact rows rendered in the HTML tables.
type sectionStatementQuerier interface {
	SectionStatements(ctx context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error)
}

// sectionVendorStockQuerier is the optional exact item-membership vendor stock
// read (world:eglink stock rows for one item). Used by the sold_by union so the
// API/page vendor list matches the ask answer by construction.
type sectionVendorStockQuerier interface {
	VendorStockStatementsForItem(ctx context.Context, itemID int64) ([]oracle2.StatementRow, error)
}

func (l livePGStore) VendorStockStatementsForItem(ctx context.Context, itemID int64) ([]oracle2.StatementRow, error) {
	return oracle2.VendorStockStatementsForItem(ctx, l.pool, itemID)
}

// sectionLootQuerier is the optional cross-entity item_source read extension on
// Store for dungeon matched-boss loot (SQL mirrors dungeons.ItemSourceRows).
type sectionLootQuerier interface {
	SectionItemSourceRows(ctx context.Context, npcIDs []int64) ([]oracle2.StatementRow, error)
}

func (l livePGStore) SectionStatements(ctx context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	out := make([]oracle2.StatementRow, 0)
	if l.pool == nil || len(kinds) == 0 || len(entityIDs) == 0 {
		return out, nil
	}
	rows, err := l.pool.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements
 WHERE kind = ANY($1) AND entity_id = ANY($2)
 ORDER BY kind, entity_id, property, rank DESC, guid ASC`, kinds, entityIDs)
	if err != nil {
		return nil, fmt.Errorf("query section statements: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r oracle2.StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan section statement: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (l livePGStore) SectionItemSourceRows(ctx context.Context, npcIDs []int64) ([]oracle2.StatementRow, error) {
	return oracle2.QueryDungeonItemSourceRows(ctx, l.pool, npcIDs)
}

// sectionDungeonLootMergedQuerier is the optional extension on Store for the
// shared Ledger-merged dungeon loot read path (also used by HTML dungeons via
// oracle2.CollectMergedDungeonLootCandidates / BuildSortedDungeonLootItems).
type sectionDungeonLootMergedQuerier interface {
	SectionLedgerDropRatesForNPCs(ctx context.Context, npcIDs []int64) ([]oracle2.LedgerDropRate, error)
	SectionDungeonItemMetaRows(ctx context.Context, itemIDs []string) ([]oracle2.StatementRow, error)
}

func (l livePGStore) SectionLedgerDropRatesForNPCs(ctx context.Context, npcIDs []int64) ([]oracle2.LedgerDropRate, error) {
	return oracle2.QueryLedgerDropRatesForNPCs(ctx, l.pool, npcIDs)
}

func (l livePGStore) SectionDungeonItemMetaRows(ctx context.Context, itemIDs []string) ([]oracle2.StatementRow, error) {
	return oracle2.QueryDungeonItemMetaRows(ctx, l.pool, itemIDs)
}

// attachSectionFields adds only new keys to fields; it never mutates or removes
// any existing key. Optional subquery errors cause that section to be omitted.
func attachSectionFields(ctx context.Context, store Store, kind, id string, ownStmts []oracle2.StatementRow, rows []oracle2.FieldRow, fields map[string]any) {
	if fields == nil || store == nil {
		return
	}
	sq, _ := store.(sectionStatementQuerier)
	switch kind {
	case "npc", "object":
		attachSectionLocations(ctx, sq, kind, id, ownStmts, fields)
		if kind == "npc" {
			attachNpcRareFields(ctx, sq, store, id, ownStmts, rows, fields)
			attachSectionNpcServices(id, ownStmts, fields)
			attachSectionNpcProfessionRanks(ctx, store, id, fields)
			attachSectionNpcVendorStock(ctx, store, id, fields)
			attachSectionNpcLoot(ctx, store, id, fields)
			attachSectionNpcTaughtSpells(ctx, store, id, fields)
		}
		if kind == "object" {
			attachSectionObjectStarterQuests(ctx, store, id, fields)
		}
	case "item":
		attachSectionItemSources(ctx, sq, id, ownStmts, fields)
		attachSectionItemTeaches(ctx, sq, store, id, fields)
	case "spell":
		attachSectionTaughtBy(ctx, sq, id, ownStmts, fields)
		attachSectionLearnedFrom(ctx, sq, id, ownStmts, fields)
		attachSectionSpellRecipeBooks(ctx, store, id, fields)
	case "dungeon":
		attachSectionLootSources(ctx, store, id, rows, fields)
	case "quest":
		attachSectionQuestNPCFill(rows, fields)
		attachSectionQuestMapPins(ctx, sq, rows, fields)
		attachSectionQuestStarterItems(ctx, sq, id, ownStmts, fields)
		attachSectionQuestObjectGivers(ctx, sq, id, ownStmts, fields)
	}
}

type sectionSpawnPoint struct {
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
	Map int64   `json:"map"`
}

func sectionDecodeArray[T any](raw string) ([]T, bool) {
	if raw == "" || raw == "null" {
		return nil, false
	}
	var direct []T
	if err := json.Unmarshal([]byte(raw), &direct); err == nil {
		return direct, true
	}
	var inner string
	if err := json.Unmarshal([]byte(raw), &inner); err == nil {
		if err := json.Unmarshal([]byte(inner), &direct); err == nil {
			return direct, true
		}
	}
	return nil, false
}

func sectionValidZonePct(x, y float64) bool {
	return !math.IsNaN(x) && !math.IsNaN(y) && !math.IsInf(x, 0) && !math.IsInf(y, 0) &&
		x >= 0 && x <= 100 && y >= 0 && y <= 100
}

// sectionVerifiedPoints mirrors records.verifiedSpawnPoints: only
// world:questie property='points' zone percentages in [0,100] with map > 0.
func sectionVerifiedPoints(stmts []oracle2.StatementRow, entityID string) []sectionSpawnPoint {
	var pts []sectionSpawnPoint
	for _, st := range stmts {
		if st.EntityID != entityID || st.Property != "points" || st.Layer != "world:questie" {
			continue
		}
		arr, ok := sectionDecodeArray[sectionSpawnPoint](st.ValueJSON)
		if !ok {
			continue
		}
		for _, p := range arr {
			if !sectionValidZonePct(p.X, p.Y) || p.Map <= 0 {
				continue
			}
			pts = append(pts, p)
		}
	}
	return pts
}

func sectionInt64FromJSON(raw string) (int64, bool) {
	trimmed := strings.TrimSpace(raw)
	s, ok := oracle2.DecodeJSONString(trimmed)
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return v, err == nil
}

// sectionZoneUIMaps resolves zone AreaTable ID -> uimap_id best-effort. A zone
// lookup failure yields an empty map (uimap_id 0 = unknown) rather than an error.
func sectionZoneUIMaps(ctx context.Context, sq sectionStatementQuerier, areaIDs []int64) map[int64]int64 {
	out := make(map[int64]int64, len(areaIDs))
	if sq == nil || len(areaIDs) == 0 {
		return out
	}
	ids := make([]string, 0, len(areaIDs))
	for _, a := range areaIDs {
		ids = append(ids, strconv.FormatInt(a, 10))
	}
	stmts, err := sq.SectionStatements(ctx, []string{"zone"}, ids)
	if err != nil {
		return out
	}
	for _, st := range stmts {
		if st.Kind != "zone" || st.Property != "uimap_id" {
			continue
		}
		id, err := strconv.ParseInt(st.EntityID, 10, 64)
		if err != nil || out[id] != 0 {
			continue
		}
		if v, ok := sectionInt64FromJSON(st.ValueJSON); ok && v > 0 {
			out[id] = v
		}
	}
	return out
}

func attachSectionLocations(ctx context.Context, sq sectionStatementQuerier, kind, id string, ownStmts []oracle2.StatementRow, fields map[string]any) {
	var stmts []oracle2.StatementRow
	if sq != nil {
		got, err := sq.SectionStatements(ctx, []string{kind + "_spawn"}, []string{id})
		if err != nil {
			return // best-effort: omit locations on optional query error
		}
		stmts = got
	} else {
		stmts = ownStmts
	}
	pts := sectionVerifiedPoints(stmts, id)
	total := len(pts)

	byArea := make(map[int64][]sectionSpawnPoint)
	for _, p := range pts {
		byArea[p.Map] = append(byArea[p.Map], p)
	}
	areaIDs := make([]int64, 0, len(byArea))
	for a := range byArea {
		areaIDs = append(areaIDs, a)
	}
	// Same primary-zone-first order as records.buildNPCOrObjectLocations:
	// most verified points first, tie-break by area ID ascending.
	sort.Slice(areaIDs, func(i, j int) bool {
		if len(byArea[areaIDs[i]]) != len(byArea[areaIDs[j]]) {
			return len(byArea[areaIDs[i]]) > len(byArea[areaIDs[j]])
		}
		return areaIDs[i] < areaIDs[j]
	})
	uimaps := sectionZoneUIMaps(ctx, sq, areaIDs)

	// First emit the exact rows (and order) rendered in the HTML Locations table
	// so every visible row is guaranteed to be contained in `locations`.
	locs := make([]map[string]any, 0, sectionLocationMaxOut)
	type locKey struct {
		zoneID int64
		x, y   float64
	}
	seen := make(map[locKey]bool)
	for _, a := range areaIDs {
		for _, p := range byArea[a] {
			if len(locs) >= sectionLocationRowCap {
				break
			}
			locs = append(locs, map[string]any{
				"zone_id":  a,
				"uimap_id": uimaps[a],
				"x_pct":    p.X,
				"y_pct":    p.Y,
				"layer":    "world:questie",
			})
			seen[locKey{a, p.X, p.Y}] = true
		}
	}

	// Fill up to sectionLocationMaxOut with a deterministic (zone_id, x_pct,
	// y_pct) sample of the remaining verified points so machine consumers get a
	// compact, bounded list while locations_total reports the true SQL total.
	rest := make([]sectionSpawnPoint, 0, len(pts))
	for _, p := range pts {
		if !seen[locKey{p.Map, p.X, p.Y}] {
			rest = append(rest, p)
		}
	}
	sort.SliceStable(rest, func(i, j int) bool {
		if rest[i].Map != rest[j].Map {
			return rest[i].Map < rest[j].Map
		}
		if rest[i].X != rest[j].X {
			return rest[i].X < rest[j].X
		}
		return rest[i].Y < rest[j].Y
	})
	for _, p := range rest {
		if len(locs) >= sectionLocationMaxOut {
			break
		}
		locs = append(locs, map[string]any{
			"zone_id":  p.Map,
			"uimap_id": uimaps[p.Map],
			"x_pct":    p.X,
			"y_pct":    p.Y,
			"layer":    "world:questie",
		})
	}
	fields["locations"] = locs
	fields["locations_total"] = total
}

type sectionItemSourceRaw struct {
	SourceID   int64    `json:"source_id"`
	SourceKind string   `json:"source_kind"`
	Chance     *float64 `json:"chance"`
	Windows    *int64   `json:"windows"`
}

func sectionDecodeSingleItemSource(raw string) (sectionItemSourceRaw, bool) {
	var out sectionItemSourceRaw
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return out, false
	}
	if err := json.Unmarshal([]byte(trimmed), &out); err == nil {
		return out, true
	}
	var inner string
	if err := json.Unmarshal([]byte(trimmed), &inner); err == nil {
		if err := json.Unmarshal([]byte(inner), &out); err == nil {
			return out, true
		}
	}
	return sectionItemSourceRaw{}, false
}

func attachSectionItemSources(ctx context.Context, sq sectionStatementQuerier, id string, ownStmts []oracle2.StatementRow, fields map[string]any) {
	stmts := ownStmts
	if sq != nil {
		got, err := sq.SectionStatements(ctx, []string{"item_source"}, []string{id})
		if err != nil {
			return // omit sources on optional query error
		}
		stmts = got
	}
	sources, total := sectionSourcesFromStatements(stmts, id)
	fields["sources"] = sources
	fields["sources_total"] = total
	attachSectionItemSoldBy(ctx, sq, id, stmts, fields)
	attachSectionItemDroppedBy(ctx, sq, id, stmts, fields)
	attachSectionItemCraftedBy(ctx, sq, id, stmts, fields)
}

// attachSectionItemSoldBy exposes the union of the held vendor sources for an
// item — annot:foreverfraddons item_source.sold_by NPCs plus world:eglink
// vendor stock rows that stock the item (oracle2.HeldVendorsFromStatements) —
// as fields.sold_by [{npc_id, name, in_sold_by, eg_observed, ...}] plus
// sold_by_total. Existing sources/sources_total (designed/recorded/chance) are
// never touched. Optional: omitted when no held vendor row exists.
func attachSectionItemSoldBy(ctx context.Context, sq sectionStatementQuerier, id string, stmts []oracle2.StatementRow, fields map[string]any) {
	itemID, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return
	}
	var vendorStmts []oracle2.StatementRow
	if vq, ok := sq.(sectionVendorStockQuerier); ok && sq != nil {
		got, verr := vq.VendorStockStatementsForItem(ctx, itemID)
		if verr != nil {
			return // omit sold_by on optional vendor-stock query error
		}
		vendorStmts = got
	}
	pre := oracle2.HeldVendorsFromStatements(itemID, stmts, vendorStmts, nil)
	if len(pre.Rows) == 0 {
		return
	}
	names := map[int64]string{}
	limited := map[int64]oracle2.HeldLimitedStockEntry{}
	if sq != nil {
		idStrs := make([]string, 0, len(pre.Rows))
		for _, r := range pre.Rows {
			idStrs = append(idStrs, strconv.FormatInt(r.NPCID, 10))
		}
		nstmts, nerr := sq.SectionStatements(ctx, []string{"npc"}, idStrs)
		if nerr != nil {
			return // omit sold_by on optional query error
		}
		for _, st := range nstmts {
			if st.Kind == "npc" && st.Property == "name" {
				if nid, perr := strconv.ParseInt(st.EntityID, 10, 64); perr == nil && names[nid] == "" {
					if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok && strings.TrimSpace(s) != "" {
						names[nid] = strings.TrimSpace(s)
					}
				}
			}
		}
		// Optional per-row base stock / restock annotations from held
		// npc.limited_stock statements (zero extra queries: same npc rows).
		limited = oracle2.LimitedStockForItemFromStatements(itemID, nstmts)
	}
	hv := oracle2.HeldVendorsFromStatementsWithLimitedStock(itemID, stmts, vendorStmts, limited, names)
	rows := make([]map[string]any, 0, len(hv.Rows))
	for _, r := range hv.Rows {
		rows = append(rows, r.APIRow())
	}
	fields["sold_by"] = rows
	fields["sold_by_total"] = len(rows)
	fields["sold_by_in_sold_by_total"] = hv.InSoldByTotal
	fields["sold_by_eg_observed_total"] = hv.EGObservedTotal
	if hv.HasSoldBy {
		fields["sold_by_layer"] = hv.SoldByLayer
		fields["sold_by_build"] = hv.SoldByBuild
		fields["sold_by_source"] = hv.SoldBySource
		attr := hv.SoldByAttribution
		if attr == "" {
			attr = oracle2.ForeverFraddonsAttribution
		}
		fields["sold_by_attribution"] = attr
		if hv.SoldBySliceBuild != "" {
			fields["sold_by_slice_build"] = hv.SoldBySliceBuild
		}
		if hv.SoldBySourceCommit != "" {
			fields["sold_by_source_commit"] = hv.SoldBySourceCommit
		}
	} else {
		fields["sold_by_layer"] = "world:eglink"
		fields["sold_by_build"] = hv.EGBuild
		fields["sold_by_source"] = hv.EGSource
		fields["sold_by_attribution"] = oracle2.EGLinkAttribution
	}
}

type sectionDroppedByEntry struct {
	NPCID          int64 `json:"npc_id"`
	ChancePer10000 int64 `json:"chance_per_10000"`
}

type sectionDroppedByRaw struct {
	NPCs         []sectionDroppedByEntry `json:"npcs"`
	Count        int                     `json:"count"`
	Attribution  string                  `json:"attribution"`
	Source       string                  `json:"source"`
	TargetBuild  string                  `json:"target_build"`
	SliceBuild   string                  `json:"slice_build"`
	SourceCommit string                  `json:"source_commit"`
}

// attachSectionItemDroppedBy exposes the additive annot:foreverfraddons
// item_source.dropped_by loot-drop NPC list as fields.dropped_by
// [{npc_id, name, chance_per_10000}] plus dropped_by_total. Existing
// sources/sources_total and sold_by are never touched. chance_per_10000 is the
// raw per-10,000 integer (0 = rate unknown). Optional: omitted when the item
// has no dropped_by statement.
func attachSectionItemDroppedBy(ctx context.Context, sq sectionStatementQuerier, id string, stmts []oracle2.StatementRow, fields map[string]any) {
	var drop *sectionDroppedByRaw
	var layer, source, build string
	for i := range stmts {
		st := stmts[i]
		if st.Kind != "item_source" || st.EntityID != id || st.Property != "dropped_by" {
			continue
		}
		var v sectionDroppedByRaw
		if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil {
			continue
		}
		if len(v.NPCs) == 0 {
			continue
		}
		drop = &v
		layer, source, build = st.Layer, st.Source, st.TargetBuild
		break
	}
	if drop == nil {
		return
	}
	entries := make([]sectionDroppedByEntry, 0, len(drop.NPCs))
	seen := map[int64]bool{}
	ids := make([]int64, 0, len(drop.NPCs))
	for _, e := range drop.NPCs {
		if e.NPCID <= 0 || seen[e.NPCID] {
			continue
		}
		seen[e.NPCID] = true
		ids = append(ids, e.NPCID)
		entries = append(entries, e)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].NPCID < entries[j].NPCID })
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	names := map[int64]string{}
	if sq != nil && len(ids) > 0 {
		idStrs := make([]string, 0, len(ids))
		for _, nid := range ids {
			idStrs = append(idStrs, strconv.FormatInt(nid, 10))
		}
		nstmts, err := sq.SectionStatements(ctx, []string{"npc"}, idStrs)
		if err != nil {
			return // omit dropped_by on optional query error
		}
		for _, st := range nstmts {
			if st.Kind == "npc" && st.Property == "name" {
				if nid, perr := strconv.ParseInt(st.EntityID, 10, 64); perr == nil && names[nid] == "" {
					if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok && strings.TrimSpace(s) != "" {
						names[nid] = strings.TrimSpace(s)
					}
				}
			}
		}
	}
	rows := make([]map[string]any, 0, len(entries))
	for _, e := range entries {
		name := names[e.NPCID]
		if name == "" {
			name = fmt.Sprintf("NPC %d", e.NPCID)
		}
		rows = append(rows, map[string]any{
			"npc_id":           e.NPCID,
			"name":             name,
			"chance_per_10000": e.ChancePer10000,
		})
	}
	fields["dropped_by"] = rows
	fields["dropped_by_total"] = len(rows)
	fields["dropped_by_layer"] = layer
	fields["dropped_by_build"] = build
	fields["dropped_by_source"] = source
	fields["dropped_by_attribution"] = drop.Attribution
	if drop.SliceBuild != "" {
		fields["dropped_by_slice_build"] = drop.SliceBuild
	}
	if drop.SourceCommit != "" {
		fields["dropped_by_source_commit"] = drop.SourceCommit
	}
}

type sectionStarterItemLink struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
}

// attachSectionQuestStarterItems exposes annot:foreverfraddons
// quest.starter_items as fields.starter_items [{item_id, name}] plus
// starter_items_total. Item starters are labeled distinctly from NPC quest
// givers (fields.givers/giver_npcs are never modified).
func attachSectionQuestStarterItems(ctx context.Context, sq sectionStatementQuerier, id string, ownStmts []oracle2.StatementRow, fields map[string]any) {
	var links []sectionStarterItemLink
	var layer, source, build string
	for _, st := range ownStmts {
		if st.Kind != "quest" || st.EntityID != id || st.Property != "starter_items" {
			continue
		}
		arr, ok := sectionDecodeArray[sectionStarterItemLink](st.ValueJSON)
		if !ok || len(arr) == 0 {
			continue
		}
		links = arr
		layer, source, build = st.Layer, st.Source, st.TargetBuild
		break
	}
	if len(links) == 0 {
		return
	}
	ids := make([]int64, 0, len(links))
	seen := map[int64]bool{}
	for _, l := range links {
		if l.ID <= 0 || seen[l.ID] {
			continue
		}
		seen[l.ID] = true
		ids = append(ids, l.ID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	names := map[int64]string{}
	if sq != nil && len(ids) > 0 {
		idStrs := make([]string, 0, len(ids))
		for _, iid := range ids {
			idStrs = append(idStrs, strconv.FormatInt(iid, 10))
		}
		istmts, err := sq.SectionStatements(ctx, []string{"item"}, idStrs)
		if err != nil {
			return // omit starter_items enrichment on optional query error
		}
		for _, st := range istmts {
			if st.Kind == "item" && st.Property == "name" {
				if iid, perr := strconv.ParseInt(st.EntityID, 10, 64); perr == nil && names[iid] == "" {
					if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok && strings.TrimSpace(s) != "" {
						names[iid] = strings.TrimSpace(s)
					}
				}
			}
		}
	}
	rows := make([]map[string]any, 0, len(ids))
	for _, iid := range ids {
		name := names[iid]
		if name == "" {
			name = fmt.Sprintf("Item %d", iid)
		}
		rows = append(rows, map[string]any{"item_id": iid, "name": name})
	}
	fields["starter_items"] = rows
	fields["starter_items_total"] = len(rows)
	fields["starter_items_layer"] = layer
	fields["starter_items_build"] = build
	fields["starter_items_source"] = source
	fields["starter_items_attribution"] = records.ForeverFraddonsAttribution
}

// sectionEntityNames resolves kind entity display names (property "name")
// best-effort through SectionStatements. Missing names stay absent.
func sectionEntityNames(ctx context.Context, sq sectionStatementQuerier, kind string, ids []int64) map[int64]string {
	out := map[int64]string{}
	if sq == nil || len(ids) == 0 {
		return out
	}
	idStrs := make([]string, 0, len(ids))
	for _, id := range ids {
		idStrs = append(idStrs, strconv.FormatInt(id, 10))
	}
	stmts, err := sq.SectionStatements(ctx, []string{kind}, idStrs)
	if err != nil {
		return out
	}
	for _, st := range stmts {
		if st.Kind != kind || st.Property != "name" {
			continue
		}
		id, perr := strconv.ParseInt(st.EntityID, 10, 64)
		if perr != nil || out[id] != "" {
			continue
		}
		if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok && strings.TrimSpace(s) != "" {
			out[id] = strings.TrimSpace(s)
		}
	}
	return out
}

// attachSectionItemCraftedBy exposes the additive annot:foreverfraddons
// item_source.crafted_by recipe list as fields.crafted_by (list of recipe
// objects with resolved spell/NPC/item names and links, exact reagent counts)
// plus fields.crafted_by_total (recipe entries for the item). Existing
// sources/sold_by/dropped_by are never touched. Optional: omitted when the item
// has no crafted_by statement.
func attachSectionItemCraftedBy(ctx context.Context, sq sectionStatementQuerier, id string, stmts []oracle2.StatementRow, fields map[string]any) {
	var parsed *oracle2.HeldCraftedBy
	var layer, source, build string
	for i := range stmts {
		st := stmts[i]
		if st.Kind != "item_source" || st.EntityID != id || st.Property != "crafted_by" {
			continue
		}
		p, ok := oracle2.ParseCraftedByValue(st.ValueJSON)
		if !ok || len(p.Recipes) == 0 {
			continue
		}
		parsed = p
		layer, source, build = st.Layer, st.Source, st.TargetBuild
		break
	}
	if parsed == nil {
		return
	}
	spellIDs := make([]int64, 0, len(parsed.Recipes))
	npcSet := map[int64]bool{}
	itemSet := map[int64]bool{}
	for _, r := range parsed.Recipes {
		if r.RecipeSpellID > 0 {
			spellIDs = append(spellIDs, r.RecipeSpellID)
		}
		for _, nid := range r.TrainerNPCIDs {
			npcSet[nid] = true
		}
		for _, iid := range r.RecipeItemIDs {
			itemSet[iid] = true
		}
		for _, rg := range r.Reagents {
			itemSet[rg.ItemID] = true
		}
	}
	npcIDs := make([]int64, 0, len(npcSet))
	for nid := range npcSet {
		npcIDs = append(npcIDs, nid)
	}
	sort.Slice(npcIDs, func(i, j int) bool { return npcIDs[i] < npcIDs[j] })
	itemIDs := make([]int64, 0, len(itemSet))
	for iid := range itemSet {
		itemIDs = append(itemIDs, iid)
	}
	sort.Slice(itemIDs, func(i, j int) bool { return itemIDs[i] < itemIDs[j] })
	spellNames := sectionEntityNames(ctx, sq, "spell", spellIDs)
	npcNames := sectionEntityNames(ctx, sq, "npc", npcIDs)
	itemNames := sectionEntityNames(ctx, sq, "item", itemIDs)

	fallback := func(names map[int64]string, id int64, label string) string {
		if nm := names[id]; nm != "" {
			return nm
		}
		return fmt.Sprintf("%s %d", label, id)
	}
	rows := make([]map[string]any, 0, len(parsed.Recipes))
	for _, r := range parsed.Recipes {
		trainers := make([]map[string]any, 0, len(r.TrainerNPCIDs))
		for _, nid := range r.TrainerNPCIDs {
			trainers = append(trainers, map[string]any{
				"npc_id": nid,
				"name":   fallback(npcNames, nid, "NPC"),
				"href":   "/npcs/" + strconv.FormatInt(nid, 10),
			})
		}
		recipeItems := make([]map[string]any, 0, len(r.RecipeItemIDs))
		for _, iid := range r.RecipeItemIDs {
			recipeItems = append(recipeItems, map[string]any{
				"item_id": iid,
				"name":    fallback(itemNames, iid, "Item"),
				"href":    "/items/" + strconv.FormatInt(iid, 10),
			})
		}
		reagents := make([]map[string]any, 0, len(r.Reagents))
		for _, rg := range r.Reagents {
			reagents = append(reagents, map[string]any{
				"item_id": rg.ItemID,
				"name":    fallback(itemNames, rg.ItemID, "Item"),
				"count":   rg.Count,
			})
		}
		rows = append(rows, map[string]any{
			"recipe_spell_id":        r.RecipeSpellID,
			"recipe_spell_name":      fallback(spellNames, r.RecipeSpellID, "Spell"),
			"recipe_spell_href":      "/spells/" + strconv.FormatInt(r.RecipeSpellID, 10),
			"skill_line":             r.SkillLine,
			"skill_line_name":        r.SkillLineName,
			"learnable_skill":        r.LearnableSkill,
			"yellow_skill":           r.YellowSkill,
			"grey_skill":             r.GreySkill,
			"skill_threshold_source": r.SkillThresholdSource,
			"learnable_skill_source": r.LearnableSkillSource,
			"trainer_npcs":           trainers,
			"recipe_items":           recipeItems,
			"reagents":               reagents,
		})
	}
	attr := parsed.Attribution
	if attr == "" {
		attr = oracle2.ForeverFraddonsAttribution
	}
	fields["crafted_by"] = rows
	fields["crafted_by_total"] = len(rows)
	fields["crafted_by_layer"] = layer
	fields["crafted_by_build"] = build
	fields["crafted_by_source"] = source
	fields["crafted_by_attribution"] = attr
	if parsed.SkillLineNameSource != "" {
		fields["crafted_by_skill_line_name_source"] = parsed.SkillLineNameSource
	}
	if parsed.SliceBuild != "" {
		fields["crafted_by_slice_build"] = parsed.SliceBuild
	}
	if parsed.SourceCommit != "" {
		fields["crafted_by_source_commit"] = parsed.SourceCommit
	}
}

func sectionSourcesFromStatements(stmts []oracle2.StatementRow, id string) ([]map[string]any, int) {
	byProp := make(map[string][]oracle2.StatementRow)
	for _, st := range stmts {
		if st.Kind == "item_source" && st.EntityID == id {
			switch st.Property {
			case "designed", "recorded", "chance":
				byProp[st.Property] = append(byProp[st.Property], st)
			}
		}
	}
	type rawEntry struct {
		r     sectionItemSourceRaw
		basis string
		layer string
	}
	var entries []rawEntry
	add := func(r sectionItemSourceRaw, basis, layer string) {
		if r.SourceID <= 0 {
			return
		}
		entries = append(entries, rawEntry{r: r, basis: basis, layer: layer})
	}
	// Same basis order and per-statement iteration as records.buildItemSources.
	for _, prop := range []string{"designed", "recorded", "chance"} {
		for _, st := range byProp[prop] {
			if prop == "designed" || prop == "recorded" {
				if arr, ok := sectionDecodeArray[sectionItemSourceRaw](st.ValueJSON); ok {
					for _, r := range arr {
						add(r, prop, st.Layer)
					}
				}
				continue
			}
			if obj, ok := sectionDecodeSingleItemSource(st.ValueJSON); ok {
				add(obj, "chance", st.Layer)
			} else if arr, ok := sectionDecodeArray[sectionItemSourceRaw](st.ValueJSON); ok {
				for _, r := range arr {
					add(r, "chance", st.Layer)
				}
			}
		}
	}
	total := len(entries)
	limit := total
	if limit > sectionSourceRowCap {
		limit = sectionSourceRowCap
	}
	sources := make([]map[string]any, 0, limit)
	for i := 0; i < limit; i++ {
		e := entries[i]
		// Store as *float64 so a nil chance serializes as JSON null, never 0.
		var chance any
		if e.r.Chance != nil {
			chance = *e.r.Chance
		}
		row := map[string]any{
			"source_kind": e.r.SourceKind,
			"source_id":   e.r.SourceID,
			"basis":       e.basis,
			"chance":      chance,
			"layer":       e.layer,
		}
		if e.r.Windows != nil {
			row["windows"] = *e.r.Windows
		}
		sources = append(sources, row)
	}
	return sources, total
}

func sectionAnyToInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case json.Number:
		v, err := n.Int64()
		return v, err == nil
	case string:
		v, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return v, err == nil
	}
	return 0, false
}

func sectionCostCopper(v any) (int64, bool) {
	return sectionAnyToInt64(v)
}

// sectionTrainerCostText mirrors records.formatTrainerCostMap exactly (uses
// render.FormatMoney on the numeric cost keys sorted numerically then by key).
func sectionTrainerCostText(costs map[string]any) string {
	if len(costs) == 0 {
		return "—"
	}
	keys := make([]string, 0, len(costs))
	for k := range costs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ai, aok := strconv.ParseInt(strings.TrimSpace(keys[i]), 10, 64)
		bi, bok := strconv.ParseInt(strings.TrimSpace(keys[j]), 10, 64)
		an, bn := aok == nil, bok == nil
		if an && bn {
			return ai < bi
		}
		if an != bn {
			return an
		}
		return keys[i] < keys[j]
	})
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		copper, ok := sectionCostCopper(costs[k])
		if !ok {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s: %s", k, render.FormatMoney(copper)))
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, " · ")
}

type sectionTrainerSource struct {
	Layer       string `json:"layer"`
	Build       string `json:"build"`
	Provenance  string `json:"provenance"`
	URL         string `json:"url"`
	Attribution string `json:"attribution"`
}

type sectionTrainerRaw struct {
	NPCID       int64                  `json:"npc_id"`
	Level       any                    `json:"level"`
	RankText    string                 `json:"rank_text"`
	Costs       map[string]any         `json:"costs"`
	CostCopper  any                    `json:"cost_copper"`
	Derivation  string                 `json:"derivation"`
	EGPObserved bool                   `json:"eg_observed"`
	SourceLayer string                 `json:"source_layer"`
	SourceBuild string                 `json:"source_build"`
	Attribution string                 `json:"attribution"`
	ClassName   string                 `json:"class_name"`
	Sources     []sectionTrainerSource `json:"sources"`
}

func sectionTaughtByFromStatements(stmts []oracle2.StatementRow, id string, names map[int64]string) ([]map[string]any, int) {
	type parsedRow struct {
		raw    sectionTrainerRaw
		layer  string
		build  string
		source string
	}
	var all []parsedRow
	seenNPC := map[int64]bool{}
	for _, st := range stmts {
		if st.Kind != "trainer_service" || st.Property != "trainers" || st.EntityID != id {
			continue
		}
		arr, ok := sectionDecodeArray[sectionTrainerRaw](st.ValueJSON)
		if !ok {
			continue
		}
		for _, t := range arr {
			if t.NPCID <= 0 {
				continue
			}
			if seenNPC[t.NPCID] {
				// Dedupe (npc_id, spell_id): one row per NPC across layers;
				// first-seen layer keeps the row provenance.
				continue
			}
			seenNPC[t.NPCID] = true
			all = append(all, parsedRow{raw: t, layer: st.Layer, build: st.TargetBuild, source: st.Source})
		}
	}
	total := len(all)
	limit := total
	if limit > sectionTrainerRowCap {
		limit = sectionTrainerRowCap
	}
	out := make([]map[string]any, 0, limit)
	for i := 0; i < limit; i++ {
		t := all[i].raw
		lvlTxt := "—"
		var lvl any
		if lv, ok := sectionAnyToInt64(t.Level); ok {
			lvl = lv
			if lv != 0 {
				lvlTxt = strconv.FormatInt(lv, 10)
			}
		}
		rankTxt := t.RankText
		if strings.TrimSpace(rankTxt) == "" {
			rankTxt = "—"
		}
		costs := t.Costs
		if costs == nil {
			costs = map[string]any{}
		}
		costText := sectionTrainerCostText(t.Costs)
		if len(costs) == 0 {
			if copper, ok := sectionCostCopper(t.CostCopper); ok {
				costText = render.FormatMoney(copper)
			}
		}
		srcLayer := all[i].layer
		if strings.TrimSpace(t.SourceLayer) != "" {
			srcLayer = t.SourceLayer
		}
		srcBuild := all[i].build
		if strings.TrimSpace(t.SourceBuild) != "" {
			srcBuild = t.SourceBuild
		}
		row := map[string]any{
			"npc_id":       t.NPCID,
			"npc_href":     "/npcs/" + strconv.FormatInt(t.NPCID, 10),
			"level":        lvl,
			"level_text":   lvlTxt,
			"rank_text":    rankTxt,
			"costs":        costs,
			"cost_text":    costText,
			"source_layer": srcLayer,
			"source_build": srcBuild,
			"source":       all[i].source,
		}
		if strings.TrimSpace(t.Derivation) != "" {
			row["derivation"] = t.Derivation
		}
		if t.EGPObserved {
			row["eg_observed"] = true
		}
		if strings.TrimSpace(t.Attribution) != "" {
			row["attribution"] = t.Attribution
		}
		if strings.TrimSpace(t.ClassName) != "" {
			row["class_name"] = t.ClassName
		}
		if len(t.Sources) > 0 {
			sources := make([]map[string]any, 0, len(t.Sources))
			for _, s := range t.Sources {
				sm := map[string]any{"layer": s.Layer}
				if s.Build != "" {
					sm["build"] = s.Build
				}
				if s.Provenance != "" {
					sm["provenance"] = s.Provenance
				}
				if s.URL != "" {
					sm["url"] = s.URL
				}
				if s.Attribution != "" {
					sm["attribution"] = s.Attribution
				}
				sources = append(sources, sm)
			}
			row["sources"] = sources
		}
		if nm := names[t.NPCID]; nm != "" {
			row["npc_name"] = nm
		}
		out = append(out, row)
	}
	return out, total
}

type sectionLootRawEntry struct {
	Chance     *float64        `json:"chance"`
	SourceID   json.RawMessage `json:"source_id"`
	SourceKind string          `json:"source_kind"`
}

func (e sectionLootRawEntry) sourceIDInt() (int64, bool) {
	raw := bytes.TrimSpace(e.SourceID)
	if len(raw) == 0 {
		return 0, false
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		v, perr := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return v, perr == nil
	}
	return 0, false
}

func sectionParseItemSourceValue(valueJSON string) []sectionLootRawEntry {
	trimmed := strings.TrimSpace(valueJSON)
	if trimmed == "" {
		return nil
	}
	var raws []json.RawMessage
	switch trimmed[0] {
	case '[':
		if err := json.Unmarshal([]byte(trimmed), &raws); err != nil {
			return nil
		}
	case '{':
		raws = []json.RawMessage{json.RawMessage(trimmed)}
	default:
		return nil
	}
	out := make([]sectionLootRawEntry, 0, len(raws))
	for _, r := range raws {
		var e sectionLootRawEntry
		if err := json.Unmarshal(r, &e); err == nil {
			out = append(out, e)
		}
	}
	return out
}

func sectionLootFromStatements(stmts []oracle2.StatementRow, bossIDs map[int64]bool) ([]map[string]any, int) {
	type collectedLoot struct {
		itemID   string
		itemInt  int64
		npcID    int64
		chance   *float64
		property string
		layer    string
	}
	var all []collectedLoot
	for _, st := range stmts {
		if st.Kind != "item_source" || st.EntityID == "" {
			continue
		}
		itemInt, err := strconv.ParseInt(st.EntityID, 10, 64)
		if err != nil {
			continue
		}
		for _, e := range sectionParseItemSourceValue(st.ValueJSON) {
			if e.SourceKind != "npc" {
				continue
			}
			sid, ok := e.sourceIDInt()
			if !ok || !bossIDs[sid] {
				continue
			}
			all = append(all, collectedLoot{
				itemID:   st.EntityID,
				itemInt:  itemInt,
				npcID:    sid,
				chance:   e.Chance,
				property: st.Property,
				layer:    st.Layer,
			})
		}
	}
	// Exact sort order of dungeons.collectMatchedLoot.
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.itemInt != b.itemInt {
			return a.itemInt < b.itemInt
		}
		if a.property != b.property {
			return a.property < b.property
		}
		if a.npcID != b.npcID {
			return a.npcID < b.npcID
		}
		return a.layer < b.layer
	})
	total := len(all)
	limit := total
	if limit > sectionLootRowCap {
		limit = sectionLootRowCap
	}
	rows := make([]map[string]any, 0, limit)
	for i := 0; i < limit; i++ {
		c := all[i]
		var chance any
		chanceTxt := "not recorded"
		if c.chance != nil {
			chance = *c.chance
			chanceTxt = strconv.FormatFloat(*c.chance, 'f', -1, 64) + "%"
		}
		rows = append(rows, map[string]any{
			"item_id":       c.itemInt,
			"source_npc_id": c.npcID,
			"basis":         c.property,
			"chance":        chance,
			"layer":         c.layer,
			"chance_text":   chanceTxt,
		})
	}
	return rows, total
}

func sectionQuestNPCIDs(rows []oracle2.FieldRow, prop string) []int64 {
	var out []int64
	seen := map[int64]bool{}
	for _, r := range rows {
		if r.Property != prop {
			continue
		}
		arr, ok := sectionDecodeArray[struct {
			ID   int64  `json:"id"`
			Kind string `json:"kind"`
		}](r.ValueJSON)
		if !ok {
			continue
		}
		for _, el := range arr {
			if el.Kind == "npc" && el.ID > 0 && !seen[el.ID] {
				seen[el.ID] = true
				out = append(out, el.ID)
			}
		}
	}
	return out
}

func attachSectionQuestMapPins(ctx context.Context, sq sectionStatementQuerier, rows []oracle2.FieldRow, fields map[string]any) {
	givers := append(append([]int64{}, sectionQuestNPCIDs(rows, "givers")...), sectionQuestFillNPCIDs(rows, oracle2.QuestGiverFillProperty)...)
	givers = uniquePositiveIDs(givers)
	finishers := append(append([]int64{}, sectionQuestNPCIDs(rows, "finishers")...), sectionQuestFillNPCIDs(rows, oracle2.QuestFinisherFillProperty)...)
	finishers = uniquePositiveIDs(finishers)
	var objectiveIDs []int64
	{
		seenObj := map[int64]bool{}
		for _, r := range rows {
			if r.Property != "typed_objectives" {
				continue
			}
			arr, ok := sectionDecodeArray[struct {
				Kind   string `json:"kind"`
				Target *int64 `json:"target"`
			}](r.ValueJSON)
			if !ok {
				continue
			}
			for _, el := range arr {
				if el.Kind == "kill" && el.Target != nil && *el.Target > 0 && !seenObj[*el.Target] {
					seenObj[*el.Target] = true
					objectiveIDs = append(objectiveIDs, *el.Target)
				}
			}
		}
	}
	pinsOut := make([]map[string]any, 0)
	if len(givers) == 0 && len(finishers) == 0 && len(objectiveIDs) == 0 {
		fields["map_pins"] = pinsOut
		return
	}
	if sq == nil {
		return // cross-NPC npc_spawn lookup needs SectionStatements
	}
	idSet := map[string]bool{}
	var ids []string
	for _, nid := range append(append(append([]int64{}, givers...), finishers...), objectiveIDs...) {
		s := strconv.FormatInt(nid, 10)
		if !idSet[s] {
			idSet[s] = true
			ids = append(ids, s)
		}
	}
	stmts, err := sq.SectionStatements(ctx, []string{"npc_spawn"}, ids)
	if err != nil {
		return // omit map_pins on optional query error
	}

	// Mirror records.buildQuestLocations: one pin per NPC per zone using that
	// NPC's first verified point in the zone, givers first, then finishers,
	// then kill-objective target NPCs (giver/finisher role takes precedence).
	ptsByNPCArea := make(map[string]map[int64][]sectionSpawnPoint)
	areaSet := map[int64]bool{}
	for _, s := range ids {
		pts := sectionVerifiedPoints(stmts, s)
		m := make(map[int64][]sectionSpawnPoint)
		for _, p := range pts {
			m[p.Map] = append(m[p.Map], p)
			areaSet[p.Map] = true
		}
		ptsByNPCArea[s] = m
	}
	var areaIDs []int64
	for a := range areaSet {
		areaIDs = append(areaIDs, a)
	}
	sort.Slice(areaIDs, func(i, j int) bool { return areaIDs[i] < areaIDs[j] })
	uimaps := sectionZoneUIMaps(ctx, sq, areaIDs)

	giverSet := map[int64]bool{}
	for _, g := range givers {
		giverSet[g] = true
	}
	finishSet := map[int64]bool{}
	for _, f := range finishers {
		finishSet[f] = true
	}
	type pinEntry struct {
		npcID int64
		p     sectionSpawnPoint
	}
	for _, a := range areaIDs {
		byNPC := make(map[int64]pinEntry)
		var order []int64
		addRole := func(list []int64) {
			for _, nid := range list {
				pts := ptsByNPCArea[strconv.FormatInt(nid, 10)][a]
				if len(pts) == 0 {
					continue
				}
				if _, exists := byNPC[nid]; !exists {
					byNPC[nid] = pinEntry{npcID: nid, p: pts[0]}
					order = append(order, nid)
				}
			}
		}
		addRole(givers)
		addRole(finishers)
		addRole(objectiveIDs)
		for _, nid := range order {
			role := "objective"
			if finishSet[nid] {
				role = "finisher"
			}
			if giverSet[nid] {
				role = "giver"
			}
			e := byNPC[nid]
			pinsOut = append(pinsOut, map[string]any{
				"npc_id":   e.npcID,
				"role":     role,
				"uimap_id": uimaps[a],
				"x_pct":    e.p.X,
				"y_pct":    e.p.Y,
				"layer":    "world:questie",
			})
		}
	}
	fields["map_pins"] = pinsOut
}

func attachSectionTaughtBy(ctx context.Context, sq sectionStatementQuerier, id string, ownStmts []oracle2.StatementRow, fields map[string]any) {
	stmts := ownStmts
	if sq != nil {
		got, err := sq.SectionStatements(ctx, []string{"trainer_service"}, []string{id})
		if err != nil {
			return // omit taught_by on optional query error
		}
		stmts = got
	}
	// Resolve NPC names best-effort from npc name statements.
	names := map[int64]string{}
	if sq != nil {
		var pre []sectionTrainerRaw
		for _, st := range stmts {
			if st.Kind != "trainer_service" || st.Property != "trainers" || st.EntityID != id {
				continue
			}
			if arr, ok := sectionDecodeArray[sectionTrainerRaw](st.ValueJSON); ok {
				pre = append(pre, arr...)
			}
		}
		idSet := map[string]bool{}
		var npcIDs []string
		for _, t := range pre {
			s := strconv.FormatInt(t.NPCID, 10)
			if t.NPCID > 0 && !idSet[s] {
				idSet[s] = true
				npcIDs = append(npcIDs, s)
			}
		}
		if len(npcIDs) > 0 {
			if nstmts, err := sq.SectionStatements(ctx, []string{"npc"}, npcIDs); err == nil {
				for _, st := range nstmts {
					if st.Kind == "npc" && st.Property == "name" {
						if nid, perr := strconv.ParseInt(st.EntityID, 10, 64); perr == nil && names[nid] == "" {
							if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok && strings.TrimSpace(s) != "" {
								names[nid] = strings.TrimSpace(s)
							}
						}
					}
				}
			}
		}
	}
	taught, total := sectionTaughtByFromStatements(stmts, id, names)
	attachSectionTrainerLocations(ctx, sq, taught)
	fields["taught_by"] = taught
	fields["taught_by_total"] = total
	// Structured synthesis metadata (rule, counts, excluded-conflict summary).
	for _, st := range stmts {
		if st.Kind != "trainer_service" || st.Property != "synthesis" || st.EntityID != id {
			continue
		}
		var synth map[string]any
		if json.Unmarshal([]byte(st.ValueJSON), &synth) == nil && len(synth) > 0 {
			fields["taught_by_synthesis"] = synth
			break
		}
	}
}

// attachSectionTrainerLocations enriches taught_by rows with held location data
// only: world:questie verified zone-percent spawn point (coords) and zone name
// from the zone entity (falling back to the npc 'zone' area id). Rows without
// held data explicitly carry location_status="not_held" and no invented keys.
func attachSectionTrainerLocations(ctx context.Context, sq sectionStatementQuerier, rows []map[string]any) {
	if len(rows) == 0 {
		return
	}
	rowNPC := map[int64]map[string]any{}
	var npcIDs []string
	seen := map[int64]bool{}
	for _, r := range rows {
		var nid int64
		switch v := r["npc_id"].(type) {
		case int64:
			nid = v
		case int:
			nid = int64(v)
		case float64:
			nid = int64(v)
		}
		if nid <= 0 {
			continue
		}
		rowNPC[nid] = r
		if !seen[nid] {
			seen[nid] = true
			npcIDs = append(npcIDs, strconv.FormatInt(nid, 10))
		}
	}
	for _, r := range rows {
		r["location_status"] = "not_held"
	}
	if sq == nil || len(npcIDs) == 0 {
		return
	}
	type loc struct {
		zoneID int64
		x, y   float64
		hasPt  bool
	}
	locs := map[int64]*loc{}
	get := func(nid int64) *loc {
		l := locs[nid]
		if l == nil {
			l = &loc{}
			locs[nid] = l
		}
		return l
	}
	if spawnStmts, err := sq.SectionStatements(ctx, []string{"npc_spawn"}, npcIDs); err == nil {
		for nid := range rowNPC {
			pts := sectionVerifiedPoints(spawnStmts, strconv.FormatInt(nid, 10))
			if len(pts) == 0 {
				continue
			}
			chosen := pts[0]
			for _, p := range pts[1:] {
				if p.Map < chosen.Map || (p.Map == chosen.Map && (p.X < chosen.X || (p.X == chosen.X && p.Y < chosen.Y))) {
					chosen = p
				}
			}
			l := get(nid)
			l.x, l.y, l.hasPt = chosen.X, chosen.Y, true
			l.zoneID = chosen.Map
		}
	}
	if npcStmts, err := sq.SectionStatements(ctx, []string{"npc"}, npcIDs); err == nil {
		for _, st := range npcStmts {
			if st.Kind != "npc" || st.Property != "zone" {
				continue
			}
			nid, perr := strconv.ParseInt(st.EntityID, 10, 64)
			if perr != nil || nid <= 0 {
				continue
			}
			if _, ok := rowNPC[nid]; !ok {
				continue
			}
			if l := locs[nid]; l != nil && l.zoneID > 0 {
				continue
			}
			if z, ok := sectionInt64FromJSON(st.ValueJSON); ok && z > 0 {
				get(nid).zoneID = z
			}
		}
	}
	zoneSet := map[int64]bool{}
	var zoneIDs []string
	for _, l := range locs {
		if l.zoneID > 0 && !zoneSet[l.zoneID] {
			zoneSet[l.zoneID] = true
			zoneIDs = append(zoneIDs, strconv.FormatInt(l.zoneID, 10))
		}
	}
	zoneNames := map[int64]string{}
	if len(zoneIDs) > 0 {
		if zstmts, err := sq.SectionStatements(ctx, []string{"zone"}, zoneIDs); err == nil {
			for _, st := range zstmts {
				if st.Kind != "zone" || st.Property != "name" {
					continue
				}
				zid, perr := strconv.ParseInt(st.EntityID, 10, 64)
				if perr != nil || zoneNames[zid] != "" {
					continue
				}
				if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok && strings.TrimSpace(s) != "" {
					zoneNames[zid] = strings.TrimSpace(s)
				}
			}
		}
	}
	for nid, r := range rowNPC {
		l := locs[nid]
		if l == nil {
			continue
		}
		held := false
		if nm := zoneNames[l.zoneID]; nm != "" {
			r["zone_id"] = l.zoneID
			r["zone_name"] = nm
			r["zone_href"] = "/zones/" + strconv.FormatInt(l.zoneID, 10)
			held = true
		}
		if l.hasPt {
			r["x_pct"] = l.x
			r["y_pct"] = l.y
			r["coords_text"] = fmt.Sprintf("%.1f%%, %.1f%%", l.x, l.y)
			held = true
		}
		if held {
			r["location_status"] = "held"
		}
	}
}

// sectionItemLearnQuerier is the optional live-store extension exposing the
// kept learned_from_items reverse index (item_id -> edges; rules-v1.6 gate
// already applied at oracle build time).
type sectionItemLearnQuerier interface {
	SectionItemLearnEdges(ctx context.Context) map[int64][]oracle2.SpellLearnEdge
}

type sectionItemLearnForItemQuerier interface {
	SectionItemLearnEdgesForItem(ctx context.Context, itemID int64) ([]oracle2.SpellLearnEdge, error)
}

func (l livePGStore) SectionItemLearnEdgesForItem(ctx context.Context, itemID int64) ([]oracle2.SpellLearnEdge, error) {
	edges, err := oracle2.ItemLearnEdgesForItemPG(ctx, l.pool, itemID)
	if err != nil {
		return []oracle2.SpellLearnEdge{}, nil
	}
	return edges, nil
}

// sectionItemRecipeTeachQuerier is the optional live-store extension exposing
// the additive annot:foreverfraddons item.recipe_teaches index.
type sectionItemRecipeTeachQuerier interface {
	SectionItemRecipeTeaches(ctx context.Context) map[int64]oracle2.HeldRecipeTeach
}

type sectionItemRecipeTeachForItemQuerier interface {
	SectionItemRecipeTeachForItem(ctx context.Context, itemID int64) (*oracle2.HeldRecipeTeach, error)
}

func (l livePGStore) SectionItemRecipeTeachForItem(ctx context.Context, itemID int64) (*oracle2.HeldRecipeTeach, error) {
	rt, err := oracle2.ItemRecipeTeachForItemPG(ctx, l.pool, itemID)
	if err != nil {
		return nil, nil
	}
	return rt, nil
}

// sectionSpellRecipeBooksQuerier is the optional live-store extension exposing
// the reverse item.recipe_teaches index for one spell (held recipe-book items
// that teach the spell).
type sectionSpellRecipeBooksQuerier interface {
	SectionSpellRecipeBooks(ctx context.Context, spellID int64) ([]oracle2.RecipeBookLink, error)
}

func (l livePGStore) SectionSpellRecipeBooks(ctx context.Context, spellID int64) ([]oracle2.RecipeBookLink, error) {
	return oracle2.RecipeBooksForSpell(ctx, l.pool, spellID)
}

// attachSectionItemTeaches adds the additive item Teaches block (page + API
// parity with records.ItemTeachesResult) for items that hold at least one
// merged teach edge: kept learned_from_items edges OR client-corroborated
// annot:foreverfraddons recipe-book teaching links. Zero-source DB2 links (item
// 3090) hold neither, so no field is added.
func attachSectionItemTeaches(ctx context.Context, sq sectionStatementQuerier, store Store, id string, fields map[string]any) {
	emit := func(res *records.ItemTeachesResult) {
		if res == nil || res.Total == 0 {
			return
		}
		fields["teaches_spells"] = res.Spells
		fields["teaches_spells_total"] = res.Total
		fields["teaches_spells_meta"] = map[string]any{
			"rule":   res.Rule,
			"layer":  res.Layer,
			"build":  res.Build,
			"source": res.Source,
			"note":   res.Note,
		}
	}
	if inj := records.ItemTeachesForContext(ctx, id); inj != nil {
		emit(inj)
		return
	}
	iid, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || iid <= 0 {
		return
	}
	var edges []oracle2.SpellLearnEdge
	if iq, ok := store.(sectionItemLearnForItemQuerier); ok {
		if e, err := iq.SectionItemLearnEdgesForItem(ctx, iid); err == nil {
			edges = e
		}
	} else if eq, ok := store.(sectionItemLearnQuerier); ok {
		edges = eq.SectionItemLearnEdges(ctx)[iid]
	}
	var recipe *oracle2.HeldRecipeTeach
	if ir, ok := store.(sectionItemRecipeTeachForItemQuerier); ok {
		if r, err := ir.SectionItemRecipeTeachForItem(ctx, iid); err == nil {
			recipe = r
		}
	} else if rq, ok := store.(sectionItemRecipeTeachQuerier); ok {
		if rt, okRT := rq.SectionItemRecipeTeaches(ctx)[iid]; okRT {
			r := rt
			recipe = &r
		}
	}
	if len(edges) == 0 && (recipe == nil || len(recipe.SpellIDs) == 0) {
		return
	}
	ids := make([]string, 0, len(edges)+4)
	seen := map[int64]bool{}
	for _, e := range edges {
		if e.SpellID > 0 && !seen[e.SpellID] {
			seen[e.SpellID] = true
			ids = append(ids, strconv.FormatInt(e.SpellID, 10))
		}
	}
	if recipe != nil {
		for _, sid := range recipe.SpellIDs {
			if sid > 0 && !seen[sid] {
				seen[sid] = true
				ids = append(ids, strconv.FormatInt(sid, 10))
			}
		}
	}
	var spellStmts []oracle2.StatementRow
	if sq != nil && len(ids) > 0 {
		spellStmts, _ = sq.SectionStatements(ctx, []string{"spell"}, ids)
	}
	emit(records.BuildItemTeachesMerged(edges, recipe, spellStmts))
}

// attachSectionLearnedFrom exposes tier-0 client item-taught learn sources
// (`learned_from_items`, from ItemXItemEffect → ItemEffect TriggerType=6) as
// structured fields with item id, linked name/href, required level, icon and
// provenance (layer + build).
func attachSectionLearnedFrom(ctx context.Context, sq sectionStatementQuerier, id string, ownStmts []oracle2.StatementRow, fields map[string]any) {
	var items []oracle2.LearnedFromItem
	var layer, build, source string
	for _, st := range ownStmts {
		if st.Kind != "spell" || st.EntityID != id || st.Property != "learned_from_items" {
			continue
		}
		arr, ok := oracle2.DecodeLearnedFromItems(st.ValueJSON)
		if !ok {
			continue
		}
		items = append(items, arr...)
		layer, build, source = st.Layer, st.TargetBuild, st.Source
	}
	names := map[int64]string{}
	if sq != nil && len(items) > 0 {
		idSet := map[string]bool{}
		var itemIDs []string
		for _, it := range items {
			s := strconv.FormatInt(it.ItemID, 10)
			if it.ItemID > 0 && !idSet[s] {
				idSet[s] = true
				itemIDs = append(itemIDs, s)
			}
		}
		if len(itemIDs) > 0 {
			if istmts, err := sq.SectionStatements(ctx, []string{"item"}, itemIDs); err == nil {
				for _, st := range istmts {
					if st.Kind != "item" || st.Property != "name" {
						continue
					}
					iid, perr := strconv.ParseInt(st.EntityID, 10, 64)
					if perr != nil || names[iid] != "" {
						continue
					}
					if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok && strings.TrimSpace(s) != "" {
						names[iid] = strings.TrimSpace(s)
					}
				}
			}
		}
	}
	rows := make([]map[string]any, 0, len(items))
	for _, it := range items {
		if it.ItemID <= 0 {
			continue
		}
		iid := strconv.FormatInt(it.ItemID, 10)
		prov := strings.TrimSpace(source)
		if build != "" {
			prov += " (build " + build + ")"
		}
		row := map[string]any{
			"item_id":        it.ItemID,
			"href":           "/items/" + iid,
			"required_level": it.RequiredLevel,
			"source_layer":   layer,
			"source_build":   build,
			"source":         source,
			"provenance":     prov,
		}
		if nm := names[it.ItemID]; nm != "" {
			row["item_name"] = nm
		}
		if it.IconID > 0 {
			row["icon_id"] = it.IconID
		}
		rows = append(rows, row)
	}
	fields["learned_from_items"] = rows
	fields["learned_from_items_total"] = len(rows)
	// Non-primary provenance note for DB2 item-effect edges excluded by the
	// rules-v1.6 availability gate (never linked in the primary learn block).
	// The landed ground-truth gate (api-spell-116-no-tome-learn-source) forbids
	// any learn-source field in the API payload from naming an excluded item
	// (e.g. source-less item 3090), so the API note carries the rule, label and
	// excluded count only; the full per-item detail stays in the statement and
	// the page provenance drawer.
	for _, st := range ownStmts {
		if st.Kind != "spell" || st.EntityID != id || st.Property != "learned_from_items_unconfirmed" {
			continue
		}
		var note map[string]any
		if json.Unmarshal([]byte(st.ValueJSON), &note) == nil && len(note) > 0 {
			if items, ok := note["items"].([]any); ok {
				note["excluded_count"] = len(items)
				delete(note, "items")
			}
			fields["learned_from_items_unconfirmed"] = note
			break
		}
	}
}

// attachSectionSpellRecipeBooks adds the additive recipe_book_items fields on spell
// records (API/HTML parity with records.buildSpellTrainers): every held
// recipe-book item whose client-corroborated annot:foreverfraddons
// item.recipe_teaches set contains this spell. Emitted on every spell as []
// and 0 when none (mirroring learned_from_items); learned_from_items,
// learned_from_items_total, taught_by and taught_by_total are never modified.
func attachSectionSpellRecipeBooks(ctx context.Context, store Store, id string, fields map[string]any) {
	rows := []map[string]any{}
	if q, ok := store.(sectionSpellRecipeBooksQuerier); ok {
		if sid, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64); err == nil && sid > 0 {
			if links, lerr := q.SectionSpellRecipeBooks(ctx, sid); lerr == nil {
				sorted := append([]oracle2.RecipeBookLink(nil), links...)
				sort.Slice(sorted, func(i, j int) bool { return sorted[i].ItemID < sorted[j].ItemID })
				seen := map[int64]bool{}
				for _, l := range sorted {
					if l.ItemID <= 0 || seen[l.ItemID] {
						continue
					}
					seen[l.ItemID] = true
					rows = append(rows, l.APIRow())
				}
			}
		}
	}
	fields["recipe_book_items"] = rows
	fields["recipe_book_items_total"] = len(rows)
}

func attachSectionLootSources(ctx context.Context, store Store, id string, rows []oracle2.FieldRow, fields map[string]any) {
	lq, ok := store.(sectionLootQuerier)
	if !ok {
		return // fixture stores without loot extension omit loot_sources cleanly
	}
	_ = id
	// Extract matched boss NPC IDs from the encounters field provenance row.
	var bossIDsList []int64
	seenBoss := map[int64]bool{}
	for _, f := range rows {
		if f.Property != "encounters" {
			continue
		}
		var encs []struct {
			BossNPC *struct {
				ID int64 `json:"id"`
			} `json:"boss_npc"`
		}
		raw := strings.TrimSpace(f.ValueJSON)
		if raw != "" && raw != "null" {
			_ = json.Unmarshal([]byte(raw), &encs)
			if len(encs) == 0 {
				if v := decodeFieldValue(raw); v != nil {
					if b, err := json.Marshal(v); err == nil {
						_ = json.Unmarshal(b, &encs)
					}
				}
			}
		}
		for _, e := range encs {
			if e.BossNPC != nil && e.BossNPC.ID > 0 && !seenBoss[e.BossNPC.ID] {
				seenBoss[e.BossNPC.ID] = true
				bossIDsList = append(bossIDsList, e.BossNPC.ID)
			}
		}
	}
	if len(bossIDsList) == 0 {
		fields["loot_sources"] = []map[string]any{}
		fields["loot_sources_total"] = 0
		return
	}
	sort.Slice(bossIDsList, func(i, j int) bool { return bossIDsList[i] < bossIDsList[j] })
	stmts, err := lq.SectionItemSourceRows(ctx, bossIDsList)
	if err != nil {
		return // omit loot_sources on optional query error
	}
	if mq, ok := store.(sectionDungeonLootMergedQuerier); ok {
		// Same shared oracle2 merged builder, quality/chance/item_id sort, and
		// 30-row cap as dungeons.loadDungeonLoot so loot_sources matches the HTML
		// rows and loot_sources_total equals the HTML "of N" uncapped total.
		drops, lerr := mq.SectionLedgerDropRatesForNPCs(ctx, bossIDsList)
		if lerr != nil {
			drops = nil // fail-open to canonical rows via the shared builder
		}
		cands := oracle2.CollectMergedDungeonLootCandidates(stmts, drops, bossIDsList)
		var meta []oracle2.StatementRow
		if len(cands) > 0 {
			if m, merr := mq.SectionDungeonItemMetaRows(ctx, oracle2.DungeonLootCandidateItemIDs(cands)); merr == nil {
				meta = m
			}
		}
		items, total := oracle2.BuildSortedDungeonLootItems(cands, meta, sectionLootRowCap)
		loot := make([]map[string]any, 0, len(items))
		for _, it := range items {
			var chance any
			if it.Chance != nil {
				chance = *it.Chance
			}
			loot = append(loot, map[string]any{
				"item_id":       it.ItemInt,
				"source_npc_id": it.BossNPCID,
				"basis":         it.Property,
				"chance":        chance,
				"layer":         it.Layer,
				"chance_text":   it.ChanceText,
			})
		}
		fields["loot_sources"] = loot
		fields["loot_sources_total"] = total
		return
	}
	loot, total := sectionLootFromStatements(stmts, seenBoss)
	fields["loot_sources"] = loot
	fields["loot_sources_total"] = total
}
