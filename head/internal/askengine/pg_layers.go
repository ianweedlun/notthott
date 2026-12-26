package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ---------------------------------------------------------------------------
// PostgreSQL-backed ask layers.
//
// Every value the ask engine serves comes from the PG statement model
// (public.statements / public.v_field_provenance). No SQLite file is opened at
// runtime: the held exports the Python head read are rebuilt into dedicated
// statement kinds (npc_spawn, object_spawn, npc_rare, quest_relation,
// item_detail, taxi_node, taxi_path, trainer_service, item_source rollup) and
// the pinned client export is a build-time input only.
//
// Each helper returns the layer/build of the rows it read so the answer
// envelope can surface the exact provenance.

// layerSet collects distinct (layer, build, source) refs in encounter order.
type layerSet struct {
	seen map[string]bool
	list []LayerRef
}

func newLayerSet() *layerSet { return &layerSet{seen: map[string]bool{}} }

func (ls *layerSet) add(layer, build, source string) {
	if layer == "" {
		return
	}
	key := layer + "\x00" + build + "\x00" + source
	if ls.seen[key] {
		return
	}
	ls.seen[key] = true
	ls.list = append(ls.list, LayerRef{Layer: layer, Build: build, Source: source})
}

func (ls *layerSet) refs() []LayerRef { return ls.list }

func (ls *layerSet) provenance() []string {
	out := make([]string, 0, len(ls.list))
	seen := make(map[string]bool, len(ls.list))
	for _, r := range ls.list {
		var label string
		if r.Build != "" {
			label = fmt.Sprintf("%s (%s)", r.Layer, r.Build)
		} else {
			label = r.Layer
		}
		if seen[label] {
			continue
		}
		seen[label] = true
		out = append(out, label)
	}
	return out
}

func (ls *layerSet) merge(other *layerSet) {
	if other == nil {
		return
	}
	for _, r := range other.list {
		ls.add(r.Layer, r.Build, r.Source)
	}
}

// ------------------------------------------------------------------ helpers

func jsonScalarString(raw string) string {
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return strings.Trim(raw, "\"")
	}
	switch x := v.(type) {
	case string:
		return x
	case float64:
		if x == float64(int64(x)) {
			return strconv.FormatInt(int64(x), 10)
		}
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	case nil:
		return ""
	default:
		return raw
	}
}

func jsonScalarInt(raw string) (int64, bool) {
	s := jsonScalarString(raw)
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n, err == nil
}

// queryStatementLayers returns the layer/build/source of statements matching
// kind + entity + property list (preferred rows via v_field_provenance).
func queryFieldRows(ctx context.Context, pool *pgxpool.Pool, kind, entityID string, props ...string) ([]oracleField, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT property, value_json::text, layer, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.v_field_provenance
 WHERE kind = $1 AND entity_id = $2 AND property = ANY($3)
 ORDER BY property`, kind, entityID, props)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []oracleField
	for rows.Next() {
		var f oracleField
		if err := rows.Scan(&f.Property, &f.ValueJSON, &f.Layer, &f.Build, &f.Source); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

type oracleField struct {
	Property  string
	ValueJSON string
	Layer     string
	Build     string
	Source    string
}

// ------------------------------------------------------------- world export

// pgWorldQuestIDs returns the quest ids present in the pinned Questie world
// export (the statement-model equivalent of the held world-questie quests
// table: quests whose winning title statement comes from world:questie).
func pgWorldQuestIDs(ctx context.Context, pool *pgxpool.Pool) (map[int64]bool, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT DISTINCT entity_id
  FROM public.statements
 WHERE kind = 'quest' AND property = 'title' AND layer = 'world:questie'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]bool{}
	for rows.Next() {
		var eid string
		if err := rows.Scan(&eid); err != nil {
			return nil, err
		}
		if id, err := strconv.ParseInt(eid, 10, 64); err == nil {
			out[id] = true
		}
	}
	return out, rows.Err()
}

type questTitleRow struct {
	ID    int64
	Title string
	Layer string
	Build string
	// WorldExport marks quests whose title statement is world:questie.
	WorldExport bool
}

// pgQuestTitles returns every quest's preferred title (used for title lookups
// and chain node labels) with layer/build and world-export membership.
func pgQuestTitles(ctx context.Context, pool *pgxpool.Pool) ([]questTitleRow, error) {
	if pool == nil {
		return nil, nil
	}
	world, err := pgWorldQuestIDs(ctx, pool)
	if err != nil {
		return nil, err
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}', layer, COALESCE(target_build, '')
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = 'title'
 ORDER BY (CASE WHEN entity_id ~ '^[0-9]+$' THEN entity_id::bigint ELSE 0 END) ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []questTitleRow
	for rows.Next() {
		var eid, title, layer, build string
		if err := rows.Scan(&eid, &title, &layer, &build); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		out = append(out, questTitleRow{ID: id, Title: title, Layer: layer, Build: build, WorldExport: world[id]})
	}
	return out, rows.Err()
}

// pgQuestTitle returns one quest's preferred title (any layer).
func pgQuestTitle(ctx context.Context, pool *pgxpool.Pool, id int64) (questTitleRow, bool, error) {
	rows, err := queryFieldRows(ctx, pool, "quest", strconv.FormatInt(id, 10), "title")
	if err != nil || len(rows) == 0 {
		return questTitleRow{}, false, err
	}
	r := rows[0]
	return questTitleRow{ID: id, Title: jsonScalarString(r.ValueJSON), Layer: r.Layer, Build: r.Build}, true, nil
}

type npcNameRow struct {
	ID    int64
	Name  string
	Layer string
	Build string
}

// pgWorldNPCNames returns NPC names for the pinned Questie world export
// (npc.name rows whose layer is world:questie).
func pgWorldNPCNames(ctx context.Context, pool *pgxpool.Pool) ([]npcNameRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}', layer, COALESCE(target_build, '')
  FROM public.v_field_provenance
 WHERE kind = 'npc' AND property = 'name' AND layer = 'world:questie'
 ORDER BY (CASE WHEN entity_id ~ '^[0-9]+$' THEN entity_id::bigint ELSE 0 END) ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []npcNameRow
	for rows.Next() {
		var eid, name, layer, build string
		if err := rows.Scan(&eid, &name, &layer, &build); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		out = append(out, npcNameRow{ID: id, Name: name, Layer: layer, Build: build})
	}
	return out, rows.Err()
}

// pgWorldNPCName returns one NPC's name if it belongs to the world export.
func pgWorldNPCName(ctx context.Context, pool *pgxpool.Pool, id int64) (npcNameRow, bool, error) {
	rows, err := queryFieldRows(ctx, pool, "npc", strconv.FormatInt(id, 10), "name")
	if err != nil || len(rows) == 0 {
		return npcNameRow{}, false, err
	}
	r := rows[0]
	if r.Layer != "world:questie" {
		return npcNameRow{}, false, nil
	}
	return npcNameRow{ID: id, Name: jsonScalarString(r.ValueJSON), Layer: r.Layer, Build: r.Build}, true, nil
}

// pgLocateNPCNames returns NPC names across ALL provenance layers for map_locate
// (a Polestar-only NPC such as Groundskeeper Lomar still has a known name and
// spawn rows and must not fall through to place_not_found).
func pgLocateNPCNames(ctx context.Context, pool *pgxpool.Pool) ([]npcNameRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}', layer, COALESCE(target_build, '')
  FROM public.v_field_provenance
 WHERE kind = 'npc' AND property = 'name'
 ORDER BY (CASE WHEN entity_id ~ '^[0-9]+$' THEN entity_id::bigint ELSE 0 END) ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []npcNameRow
	for rows.Next() {
		var eid, name, layer, build string
		if err := rows.Scan(&eid, &name, &layer, &build); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		out = append(out, npcNameRow{ID: id, Name: name, Layer: layer, Build: build})
	}
	return out, rows.Err()
}

// pgLocateNPCName returns an NPC's name by id across ALL layers (map_locate).
func pgLocateNPCName(ctx context.Context, pool *pgxpool.Pool, id int64) (npcNameRow, bool, error) {
	rows, err := queryFieldRows(ctx, pool, "npc", strconv.FormatInt(id, 10), "name")
	if err != nil || len(rows) == 0 {
		return npcNameRow{}, false, err
	}
	r := rows[0]
	return npcNameRow{ID: id, Name: jsonScalarString(r.ValueJSON), Layer: r.Layer, Build: r.Build}, true, nil
}

// pgNPCNameAny returns the preferred name for any NPC entity.
func pgNPCNameAny(ctx context.Context, pool *pgxpool.Pool, id int64) (string, *layerSet, error) {
	rows, err := queryFieldRows(ctx, pool, "npc", strconv.FormatInt(id, 10), "name")
	if err != nil || len(rows) == 0 {
		return "", nil, err
	}
	ls := newLayerSet()
	ls.add(rows[0].Layer, rows[0].Build, rows[0].Source)
	return jsonScalarString(rows[0].ValueJSON), ls, nil
}

type itemNameRow struct {
	ID    int64
	Name  string
	Layer string
	Build string
}

// pgClientItemNames returns item names from the client layer (ItemSparse
// Display_lang), the candidate pool for chain item collisions.
func pgClientItemNames(ctx context.Context, pool *pgxpool.Pool) ([]itemNameRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}', layer, COALESCE(target_build, '')
  FROM public.v_field_provenance
 WHERE kind = 'item' AND property = 'name' AND layer = 'client'
 ORDER BY (CASE WHEN entity_id ~ '^[0-9]+$' THEN entity_id::bigint ELSE 0 END) ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []itemNameRow
	for rows.Next() {
		var eid, name, layer, build string
		if err := rows.Scan(&eid, &name, &layer, &build); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		out = append(out, itemNameRow{ID: id, Name: name, Layer: layer, Build: build})
	}
	return out, rows.Err()
}

// --------------------------------------------------------------- zone model

// pgAreaPool reconstructs the client AreaTable display pool from the zone
// statements (name = AreaName_lang, zone_name = ZoneName, area_bit > 0,
// prototype-overlay flag 128 excluded), matching the held AreaTable query.
func pgAreaPool(ctx context.Context, pool *pgxpool.Pool) ([]areaZone, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, property, value_json::text
  FROM public.v_field_provenance
 WHERE kind = 'zone'
   AND property IN ('name', 'zone_name', 'parent_area_id', 'area_bit', 'flags_1', 'continent_id', 'faction_group_mask')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type z struct {
		areaZone
		hasName bool
		areaBit int64
		flags   int64
	}
	byID := map[int64]*z{}
	for rows.Next() {
		var eid, prop, val string
		if err := rows.Scan(&eid, &prop, &val); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		e := byID[id]
		if e == nil {
			e = &z{areaZone: areaZone{ID: id}}
			byID[id] = e
		}
		switch prop {
		case "name":
			e.Name = jsonScalarString(val)
			e.hasName = e.Name != ""
		case "zone_name":
			e.ZoneName = jsonScalarString(val)
		case "parent_area_id":
			if n, ok := jsonScalarInt(val); ok {
				e.Parent = n
			}
		case "area_bit":
			if n, ok := jsonScalarInt(val); ok {
				e.areaBit = n
			}
		case "flags_1":
			if n, ok := jsonScalarInt(val); ok {
				e.flags = n
			}
		case "continent_id":
			if n, ok := jsonScalarInt(val); ok {
				e.Continent = n
			}
		case "faction_group_mask":
			if n, ok := jsonScalarInt(val); ok {
				e.FactionGroupMask = n
			}
		}
	}
	ids := make([]int64, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var out []areaZone
	for _, id := range ids {
		e := byID[id]
		if !e.hasName || e.areaBit <= 0 || e.flags&128 != 0 {
			continue
		}
		out = append(out, e.areaZone)
	}
	return out, nil
}

// pgZoneName returns the display name for a zone id (AreaName_lang, falling
// back to AreaTable.ZoneName).
func pgZoneName(ctx context.Context, pool *pgxpool.Pool, id int64) (string, *layerSet, bool, error) {
	rows, err := queryFieldRows(ctx, pool, "zone", strconv.FormatInt(id, 10), "name", "zone_name")
	if err != nil || len(rows) == 0 {
		return "", nil, false, err
	}
	ls := newLayerSet()
	name, zoneName := "", ""
	for _, r := range rows {
		ls.add(r.Layer, r.Build, r.Source)
		switch r.Property {
		case "name":
			name = jsonScalarString(r.ValueJSON)
		case "zone_name":
			zoneName = jsonScalarString(r.ValueJSON)
		}
	}
	if name != "" {
		return name, ls, true, nil
	}
	if zoneName != "" {
		return zoneName, ls, true, nil
	}
	return "", ls, true, nil
}

// pgZoneExists reports whether an AreaTable area id exists in the model.
func pgZoneExists(ctx context.Context, pool *pgxpool.Pool, id int64) bool {
	if pool == nil {
		return false
	}
	var one int
	err := pool.QueryRow(ctx, `
SELECT 1 FROM public.statements
 WHERE kind = 'zone' AND entity_id = $1 AND property = 'area_bit' LIMIT 1`,
		strconv.FormatInt(id, 10)).Scan(&one)
	return err == nil
}

// ------------------------------------------------------------ quest relations

// pgQuestRelations returns all oriented quest edges from kind quest_relation.
func pgQuestRelations(ctx context.Context, pool *pgxpool.Pool) ([]worldEdge, *layerSet, bool, error) {
	if pool == nil {
		return nil, nil, false, nil
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json::text, layer, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.v_field_provenance
 WHERE kind = 'quest_relation' AND property = 'relations'`)
	if err != nil {
		return nil, nil, false, err
	}
	defer rows.Close()
	ls := newLayerSet()
	var out []worldEdge
	for rows.Next() {
		var eid, raw, layer, build, source string
		if err := rows.Scan(&eid, &raw, &layer, &build, &source); err != nil {
			return nil, nil, false, err
		}
		qid, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		ls.add(layer, build, source)
		var rels []questRelationOut
		if err := json.Unmarshal([]byte(raw), &rels); err != nil {
			return nil, nil, false, err
		}
		for _, r := range rels {
			out = append(out, worldEdge{From: qid, To: r.RelatedQuestID, Relation: r.RelationType})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, false, err
	}
	if len(out) == 0 {
		return nil, ls, false, nil
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		if out[i].Relation != out[j].Relation {
			return out[i].Relation < out[j].Relation
		}
		return out[i].To < out[j].To
	})
	return out, ls, true, nil
}

type questRelationOut struct {
	RelatedQuestID int64  `json:"related_quest_id"`
	RelationType   string `json:"relation_type"`
}

// ------------------------------------------------------------------- spawns

// pgNPCSpawns returns an NPC's spawn points (kind npc_spawn).
func pgNPCSpawns(ctx context.Context, pool *pgxpool.Pool, id int64) ([]spawnPoint, *layerSet, bool, error) {
	rows, err := queryFieldRows(ctx, pool, "npc_spawn", strconv.FormatInt(id, 10), "points")
	if err != nil || len(rows) == 0 {
		return nil, nil, false, err
	}
	var pts []spawnPoint
	if err := json.Unmarshal([]byte(rows[0].ValueJSON), &pts); err != nil {
		return nil, nil, false, err
	}
	ls := newLayerSet()
	ls.add(rows[0].Layer, rows[0].Build, rows[0].Source)
	return pts, ls, true, nil
}

// pgRareNPCsInZone returns listed rare NPC ids whose questie zone is zoneID.
func pgRareNPCsInZone(ctx context.Context, pool *pgxpool.Pool, zoneID int64) ([]int64, *layerSet, error) {
	if pool == nil {
		return nil, nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT r.entity_id, r.layer, COALESCE(r.target_build, ''), COALESCE(r.source, ''),
       z.layer, COALESCE(z.target_build, ''), COALESCE(z.source, '')
  FROM public.v_field_provenance r
  JOIN public.v_field_provenance z
    ON z.kind = 'npc' AND z.entity_id = r.entity_id AND z.property = 'zone'
 WHERE r.kind = 'npc_rare' AND r.property = 'status'
   AND (r.value_json #>> '{}') <> 'not_listed'
   AND (z.value_json #>> '{}') = $1`, strconv.FormatInt(zoneID, 10))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	ls := newLayerSet()
	var ids []int64
	for rows.Next() {
		var eid, rl, rb, rs, zl, zb, zs string
		if err := rows.Scan(&eid, &rl, &rb, &rs, &zl, &zb, &zs); err != nil {
			return nil, nil, err
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		ids = append(ids, id)
		ls.add(rl, rb, rs)
		ls.add(zl, zb, zs)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, ls, rows.Err()
}

// -------------------------------------------------------------------- taxi

// pgTaxiGraph rebuilds the client taxi graph (nodes and paths) from kind
// taxi_node / taxi_path statements.
func pgTaxiGraph(ctx context.Context, pool *pgxpool.Pool) (map[int64]taxiNode, []taxiPath, *layerSet, bool, error) {
	if pool == nil {
		return nil, nil, nil, false, nil
	}
	ls := newLayerSet()
	rows, err := pool.Query(ctx, `
SELECT entity_id, property, value_json::text, layer, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.v_field_provenance
 WHERE kind = 'taxi_node' AND property IN ('node_name', 'x', 'y', 'continent_id')`)
	if err != nil {
		return nil, nil, nil, false, err
	}
	nodes := map[int64]taxiNode{}
	for rows.Next() {
		var eid, prop, val, layer, build, source string
		if err := rows.Scan(&eid, &prop, &val, &layer, &build, &source); err != nil {
			rows.Close()
			return nil, nil, nil, false, err
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		n := nodes[id]
		n.ID = id
		switch prop {
		case "node_name":
			n.Name = jsonScalarString(val)
		case "x":
			if n.X, err = strconv.ParseFloat(jsonScalarString(val), 64); err != nil {
				n.X = 0
			}
		case "y":
			if n.Y, err = strconv.ParseFloat(jsonScalarString(val), 64); err != nil {
				n.Y = 0
			}
		case "continent_id":
			if n.Continent, err = strconv.ParseInt(jsonScalarString(val), 10, 64); err != nil {
				n.Continent = 0
			}
		}
		nodes[id] = n
		ls.add(layer, build, source)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, nil, false, err
	}
	rows.Close()

	prows, err := pool.Query(ctx, `
SELECT entity_id, property, value_json::text, layer, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.v_field_provenance
 WHERE kind = 'taxi_path' AND property IN ('from_node', 'to_node', 'cost', 'path_points', 'points')`)
	if err != nil {
		return nil, nil, nil, false, err
	}
	byPath := map[int64]*taxiPath{}
	var order []int64
	for prows.Next() {
		var eid, prop, val, layer, build, source string
		if err := prows.Scan(&eid, &prop, &val, &layer, &build, &source); err != nil {
			prows.Close()
			return nil, nil, nil, false, err
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		p := byPath[id]
		if p == nil {
			p = &taxiPath{ID: id}
			byPath[id] = p
			order = append(order, id)
		}
		switch prop {
		case "from_node":
			if n, ok := jsonScalarInt(val); ok {
				p.From = n
			}
		case "to_node":
			if n, ok := jsonScalarInt(val); ok {
				p.To = n
			}
		case "cost":
			if n, ok := jsonScalarInt(val); ok {
				p.Cost = n
			}
		case "path_points":
			if n, ok := jsonScalarInt(val); ok && n > 0 {
				p.HasPoints = true
			}
		case "points":
			var pts []taxiPathPoint
			if err := json.Unmarshal([]byte(val), &pts); err == nil {
				p.Points = pts
				if len(pts) > 0 {
					p.HasPoints = true
				}
			}
		}
		ls.add(layer, build, source)
	}
	if err := prows.Err(); err != nil {
		prows.Close()
		return nil, nil, nil, false, err
	}
	prows.Close()
	if len(nodes) == 0 {
		return nil, nil, ls, false, nil
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	paths := make([]taxiPath, 0, len(order))
	for _, id := range order {
		paths = append(paths, *byPath[id])
	}
	return nodes, paths, ls, true, nil
}

// -------------------------------------------------------------- reputation

// pgReputationCounts reads the faction's rep_quest_count / conflict_quest_count
// statement-model values (the same source /api/v1/factions/{id} serves).
func pgReputationCounts(ctx context.Context, pool *pgxpool.Pool, faction int64) (reputationCounts, *layerSet, error) {
	rows, err := queryFieldRows(ctx, pool, "faction", strconv.FormatInt(faction, 10), "rep_quest_count", "conflict_quest_count")
	if err != nil {
		return reputationCounts{}, nil, err
	}
	ls := newLayerSet()
	var counts reputationCounts
	for _, r := range rows {
		n, ok := jsonScalarInt(r.ValueJSON)
		if !ok {
			continue
		}
		switch r.Property {
		case "rep_quest_count":
			counts.QuestCount = int(n)
		case "conflict_quest_count":
			counts.ConflictCount = int(n)
		}
		ls.add(r.Layer, r.Build, r.Source)
	}
	return counts, ls, nil
}

// ------------------------------------------------------------ item sources

// pgItemSourceCounts reads the item's designed/recorded rollup statements that
// the cookbook emits from world:polestar item_source + world:eglink loot.
func pgItemSourceCounts(ctx context.Context, pool *pgxpool.Pool, itemID int64) (*heldDropCounts, *layerSet, error) {
	rows, err := queryFieldRows(ctx, pool, "item_source", strconv.FormatInt(itemID, 10),
		"designed", "recorded", "recorded_base_sources")
	if err != nil {
		return nil, nil, err
	}
	out := &heldDropCounts{Availability: "empty"}
	ls := newLayerSet()
	for _, r := range rows {
		switch r.Property {
		case "designed":
			var arr []struct {
				SourceKind string   `json:"source_kind"`
				SourceID   int64    `json:"source_id"`
				Chance     *float64 `json:"chance"`
			}
			if err := json.Unmarshal([]byte(r.ValueJSON), &arr); err == nil {
				for _, e := range arr {
					ds := dropSource{SourceKind: e.SourceKind, SourceID: e.SourceID, Layer: "world:polestar"}
					if e.Chance != nil {
						v := *e.Chance
						ds.Chance = &v
						out.DesignedWithChance++
					}
					out.Designed = append(out.Designed, ds)
				}
				if len(arr) > 0 {
					ls.add(r.Layer, r.Build, r.Source)
				}
			}
		case "recorded":
			var arr []struct {
				SourceKind string   `json:"source_kind"`
				SourceID   int64    `json:"source_id"`
				Chance     *float64 `json:"chance"`
				Windows    *int64   `json:"windows"`
				Context    *string  `json:"context"`
			}
			if err := json.Unmarshal([]byte(r.ValueJSON), &arr); err == nil {
				for _, e := range arr {
					ds := dropSource{SourceKind: e.SourceKind, SourceID: e.SourceID, Layer: "world:eglink", Chance: e.Chance, Windows: e.Windows}
					if e.Context != nil {
						ds.Context = *e.Context
					}
					out.Recorded = append(out.Recorded, ds)
				}
				if len(arr) > 0 {
					ls.add(r.Layer, r.Build, r.Source)
				}
			}
		case "recorded_base_sources":
			if n, ok := jsonScalarInt(r.ValueJSON); ok {
				out.RecordedBaseSources = int(n)
				ls.add(r.Layer, r.Build, r.Source)
			}
		}
	}
	switch {
	case len(out.Designed) == 0 && len(out.Recorded) == 0:
		out.Availability = "empty"
	case out.hasIncompleteDesigned():
		out.Availability = "partial"
	default:
		out.Availability = "available"
	}
	return out, ls, nil
}

// ---------------------------------------------------------------- trainers

// pgTrainersForSpell reads the spell's trainer service payload (kind
// trainer_service, emitted from the pinned EG Link trainers.json).
func pgTrainersForSpell(ctx context.Context, pool *pgxpool.Pool, spellID int64) (*trainerServiceRow, *layerSet, error) {
	rows, err := queryFieldRows(ctx, pool, "trainer_service", strconv.FormatInt(spellID, 10), "trainers")
	if err != nil {
		return nil, nil, err
	}
	out := &trainerServiceRow{}
	ls := newLayerSet()
	if len(rows) == 0 {
		return out, ls, nil
	}
	var arr []struct {
		NPCID    int64   `json:"npc_id"`
		RankText *string `json:"rank_text"`
	}
	if err := json.Unmarshal([]byte(rows[0].ValueJSON), &arr); err != nil {
		return nil, nil, err
	}
	seen := map[int64]bool{}
	for _, e := range arr {
		if !seen[e.NPCID] {
			seen[e.NPCID] = true
			out.NPCIDs = append(out.NPCIDs, e.NPCID)
		}
		if e.RankText != nil {
			out.Ranks = append(out.Ranks, *e.RankText)
		}
	}
	sort.Slice(out.NPCIDs, func(i, j int) bool { return out.NPCIDs[i] < out.NPCIDs[j] })
	out.NPCCount = len(out.NPCIDs)
	ls.add(rows[0].Layer, rows[0].Build, rows[0].Source)
	return out, ls, nil
}

// -------------------------------------------------------------- item detail

// pgItemDetailValues returns an item's ask-support client fields (description,
// class_id, subclass_id) from kind item_detail with their layer provenance.
func pgItemDetailValues(ctx context.Context, pool *pgxpool.Pool, itemID int64, props ...string) (map[string]any, *layerSet, error) {
	rows, err := queryFieldRows(ctx, pool, "item_detail", strconv.FormatInt(itemID, 10), props...)
	if err != nil {
		return nil, nil, err
	}
	out := map[string]any{}
	ls := newLayerSet()
	for _, r := range rows {
		out[r.Property] = decodeJSONAny(r.ValueJSON)
		ls.add(r.Layer, r.Build, r.Source)
	}
	return out, ls, nil
}

// worldQuestExists reports whether quest id belongs to the pinned Questie
// world export (a world:questie title statement exists).
func worldQuestExists(ctx context.Context, pool *pgxpool.Pool, id int64) bool {
	if pool == nil {
		return false
	}
	var one int
	err := pool.QueryRow(ctx, `
SELECT 1 FROM public.statements
 WHERE kind = 'quest' AND entity_id = $1 AND property = 'title' AND layer = 'world:questie'
 LIMIT 1`, strconv.FormatInt(id, 10)).Scan(&one)
	return err == nil
}

// taxiNodeAttributedZone returns the taxi node's attributed zone id (the held
// UiMapAssignment/AreaTable join) when the model carries one.
func taxiNodeAttributedZone(ctx context.Context, pool *pgxpool.Pool, name string) (int64, *layerSet, bool, error) {
	if pool == nil {
		return 0, nil, false, nil
	}
	rows, err := pool.Query(ctx, `
SELECT a.entity_id, a.value_json::text, a.layer, COALESCE(a.target_build, ''), COALESCE(a.source, '')
  FROM public.v_field_provenance a
  JOIN public.v_field_provenance n
    ON n.kind = 'taxi_node' AND n.entity_id = a.entity_id AND n.property = 'node_name'
 WHERE a.kind = 'taxi_node' AND a.property = 'attributed_zone_id'
   AND (n.value_json #>> '{}') = $1`, name)
	if err != nil {
		return 0, nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var eid, val, layer, build, source string
		if err := rows.Scan(&eid, &val, &layer, &build, &source); err != nil {
			return 0, nil, false, err
		}
		if zid, ok := jsonScalarInt(val); ok {
			ls := newLayerSet()
			ls.add(layer, build, source)
			return zid, ls, true, nil
		}
	}
	return 0, nil, false, rows.Err()
}

// worldEdge is one oriented quest relation row.
type worldEdge struct {
	From     int64
	To       int64
	Relation string
}

// spawnPoint is one NPC/object spawn tuple plus its true DB statement layer.
// Layer is read from public.statements.layer (never trusted from tuple JSON).
type spawnPoint struct {
	Map   int64   `json:"map"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Z     float64 `json:"z"`
	Layer string  `json:"-"`
}

// taxiNode is one client flight node.
type taxiNode struct {
	ID        int64
	Name      string
	X, Y      float64
	Continent int64
}

// taxiPathPoint is one client TaxiPathNode coordinate row.
type taxiPathPoint struct {
	Map       int64   `json:"map"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Z         float64 `json:"z"`
	NodeIndex int64   `json:"node_index"`
}

// taxiPath is one client flight path edge.
type taxiPath struct {
	ID        int64
	From, To  int64
	Cost      int64
	HasPoints bool
	Points    []taxiPathPoint
}
