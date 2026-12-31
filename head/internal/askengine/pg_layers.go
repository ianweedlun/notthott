package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5"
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

// ------------------------------------------------------------- name prefilter
//
// Phase 1 leanness: name/title lookups no longer bulk-load every row of a
// kind into Go slices. Instead a narrow SQL prefilter on public.statements
// (idx_stmt_name_trgm GIN over (value_json #>> '{}') for name/title rows)
// reduces candidates to a shortlist, the exact v_field_provenance winner
// per entity_id is recomputed with DISTINCT ON ... ORDER BY entity_id,
// rank DESC, guid ASC (the winner rule in
// oracle2/migrations/001_field_provenance_mat.sql), and the callers' original
// pure-Go areaKey comparison loops run unchanged on the shortlist. The
// prefilter is a superset of the Go match set: a name whose areaKey contains
// or equals areaKey(frag) contains frag's longest alphanumeric tokens in its
// raw value (areaKey only lowercases, trims edge punctuation, strips one
// leading article and collapses whitespace), so ILIKE '%token%' on the raw
// value can never drop a Go match.

type questTitleRow struct {
	ID    int64
	Title string
	Layer string
	Build string
	// WorldExport marks quests whose title statement is world:questie.
	WorldExport bool
}

type npcNameRow struct {
	ID    int64
	Name  string
	Layer string
	Build string
}

type itemNameRow struct {
	ID    int64
	Name  string
	Layer string
	Build string
}

type nameWinnerRow struct {
	ID          int64
	Name        string
	Layer       string
	Build       string
	WorldExport bool
}

// fragLikePatterns returns the ILIKE patterns (bound as SQL parameters,
// never interpolated) forming a superset prefilter for areaKey(frag)
// matches: the up-to-two longest alphanumeric tokens of length >= 3 runes,
// or — when frag has no such token (short fragments such as "Jo") — the
// longest alphanumeric token, or the whole key when it has no alphanumeric
// run at all. ok is false when the normalized fragment is empty.
func fragLikePatterns(frag string) (patterns []string, ok bool) {
	key := areaKey(frag)
	if key == "" {
		return nil, false
	}
	var runs []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			runs = append(runs, string(cur))
			cur = nil
		}
	}
	for _, r := range key {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur = append(cur, unicode.ToLower(r))
		} else {
			flush()
		}
	}
	flush()
	var long []string
	for _, run := range runs {
		if len([]rune(run)) >= 3 {
			long = append(long, run)
		}
	}
	if len(long) > 0 {
		sort.SliceStable(long, func(i, j int) bool { return len([]rune(long[i])) > len([]rune(long[j])) })
		seen := map[string]bool{}
		for _, tok := range long {
			if !seen[tok] {
				seen[tok] = true
				patterns = append(patterns, tok)
			}
			if len(patterns) == 2 {
				break
			}
		}
		return patterns, true
	}
	best := ""
	for _, run := range runs {
		if len([]rune(run)) > len([]rune(best)) {
			best = run
		}
	}
	if best == "" {
		best = key
	}
	return []string{escapeLike(best)}, true
}

func escapeLike(s string) string {
	repl := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return repl.Replace(s)
}

// queryNameWinnersMatching returns the v_field_provenance winner row per
// entity for kind/property rows whose raw name/title matches any prefilter
// pattern for frag, restricted to winner layer == layerFilter when
// layerFilter != "". Row order matches the legacy bulk queries (numeric
// entity_id ascending). When wantWorld is set the winner rows also carry
// WorldExport (a world:questie title statement exists for the entity — the
// exact definition legacy pgWorldQuestIDs used).
func queryNameWinnersMatching(ctx context.Context, pool *pgxpool.Pool, kind, property, layerFilter, frag string, wantWorld bool) ([]nameWinnerRow, error) {
	if pool == nil {
		return nil, nil
	}
	patterns, ok := fragLikePatterns(frag)
	if !ok {
		return nil, nil
	}
	preds := make([]string, len(patterns))
	args := []any{kind, property}
	for i, p := range patterns {
		args = append(args, p)
		preds[i] = fmt.Sprintf("((value_json #>> '{}') ILIKE '%%' || $%d || '%%' ESCAPE '\\')", i+3)
	}
	args = append(args, layerFilter)
	layerArg := len(args)
	worldExpr := ""
	if wantWorld {
		worldExpr = ", EXISTS (SELECT 1 FROM public.statements s2 WHERE s2.kind = $1 AND s2.property = $2 AND s2.entity_id = winner.entity_id AND s2.layer = 'world:questie') AS world_export"
	}
	q := `
WITH cand AS (
  SELECT DISTINCT entity_id
    FROM public.statements
   WHERE kind = $1 AND property = $2 AND (` + strings.Join(preds, " OR ") + `)
),
winner AS (
  SELECT DISTINCT ON (s.entity_id) s.entity_id, s.value_json #>> '{}' AS name, s.layer, COALESCE(s.target_build, '') AS build
    FROM public.statements s
    JOIN cand c ON c.entity_id = s.entity_id
   WHERE s.kind = $1 AND s.property = $2
   ORDER BY s.entity_id, s.rank DESC, s.guid ASC
)
SELECT entity_id, name, layer, build` + worldExpr + `
  FROM winner
 WHERE ($` + fmt.Sprint(layerArg) + ` = '' OR layer = $` + fmt.Sprint(layerArg) + `)
 ORDER BY (CASE WHEN entity_id ~ '^[0-9]+$' THEN entity_id::bigint ELSE 0 END) ASC`
	return scanNameWinners(ctx, pool, q, args, wantWorld)
}

// queryNameWinnersByIDs returns winner rows for exactly the given entity
// ids (kind/property), restricted to winner layer == layerFilter when
// layerFilter != "", in numeric entity_id order.
func queryNameWinnersByIDs(ctx context.Context, pool *pgxpool.Pool, kind, property, layerFilter string, ids []int64, wantWorld bool) ([]nameWinnerRow, error) {
	if pool == nil || len(ids) == 0 {
		return nil, nil
	}
	seen := map[int64]bool{}
	strIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			strIDs = append(strIDs, strconv.FormatInt(id, 10))
		}
	}
	worldExpr := ""
	if wantWorld {
		worldExpr = ", EXISTS (SELECT 1 FROM public.statements s2 WHERE s2.kind = $1 AND s2.property = $2 AND s2.entity_id = winner.entity_id AND s2.layer = 'world:questie') AS world_export"
	}
	q := `
WITH winner AS (
  SELECT DISTINCT ON (s.entity_id) s.entity_id, s.value_json #>> '{}' AS name, s.layer, COALESCE(s.target_build, '') AS build
    FROM public.statements s
   WHERE s.kind = $1 AND s.property = $2 AND s.entity_id = ANY($3)
   ORDER BY s.entity_id, s.rank DESC, s.guid ASC
)
SELECT entity_id, name, layer, build` + worldExpr + `
  FROM winner
 WHERE ($4 = '' OR layer = $4)
 ORDER BY (CASE WHEN entity_id ~ '^[0-9]+$' THEN entity_id::bigint ELSE 0 END) ASC`
	return scanNameWinners(ctx, pool, q, []any{kind, property, strIDs, layerFilter}, wantWorld)
}

func scanNameWinners(ctx context.Context, pool *pgxpool.Pool, q string, args []any, wantWorld bool) ([]nameWinnerRow, error) {
	rows, err := pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []nameWinnerRow
	for rows.Next() {
		var eid, name, layer, build string
		var world bool
		var scanErr error
		if wantWorld {
			scanErr = rows.Scan(&eid, &name, &layer, &build, &world)
		} else {
			scanErr = rows.Scan(&eid, &name, &layer, &build)
		}
		if scanErr != nil {
			return nil, scanErr
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		out = append(out, nameWinnerRow{ID: id, Name: name, Layer: layer, Build: build, WorldExport: world})
	}
	return out, rows.Err()
}

// pgQuestTitlesMatching returns winner quest titles matching frag's
// prefilter patterns (superset of areaKey matches; callers re-filter).
func pgQuestTitlesMatching(ctx context.Context, pool *pgxpool.Pool, frag string) ([]questTitleRow, error) {
	rows, err := queryNameWinnersMatching(ctx, pool, "quest", "title", "", frag, true)
	if err != nil {
		return nil, err
	}
	out := make([]questTitleRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, questTitleRow{ID: r.ID, Title: r.Name, Layer: r.Layer, Build: r.Build, WorldExport: r.WorldExport})
	}
	return out, nil
}

// pgQuestTitlesByIDs returns winner quest titles for exactly the given ids.
func pgQuestTitlesByIDs(ctx context.Context, pool *pgxpool.Pool, ids []int64) ([]questTitleRow, error) {
	rows, err := queryNameWinnersByIDs(ctx, pool, "quest", "title", "", ids, true)
	if err != nil {
		return nil, err
	}
	out := make([]questTitleRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, questTitleRow{ID: r.ID, Title: r.Name, Layer: r.Layer, Build: r.Build, WorldExport: r.WorldExport})
	}
	return out, nil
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

// pgNPCNamesMatching returns winner NPC names matching frag's prefilter
// patterns. allLayers=false restricts to winner layer world:questie (the
// legacy pgWorldNPCNames pool); true spans all layers (pgLocateNPCNames).
func pgNPCNamesMatching(ctx context.Context, pool *pgxpool.Pool, frag string, allLayers bool) ([]npcNameRow, error) {
	layerFilter := ""
	if !allLayers {
		layerFilter = "world:questie"
	}
	rows, err := queryNameWinnersMatching(ctx, pool, "npc", "name", layerFilter, frag, false)
	if err != nil {
		return nil, err
	}
	out := make([]npcNameRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, npcNameRow{ID: r.ID, Name: r.Name, Layer: r.Layer, Build: r.Build})
	}
	return out, nil
}

// pgWorldNPCNamesByIDs returns world:questie winner NPC names for exactly
// the given ids (ID->name map callers with a small known id set).
func pgWorldNPCNamesByIDs(ctx context.Context, pool *pgxpool.Pool, ids []int64) ([]npcNameRow, error) {
	rows, err := queryNameWinnersByIDs(ctx, pool, "npc", "name", "world:questie", ids, false)
	if err != nil {
		return nil, err
	}
	out := make([]npcNameRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, npcNameRow{ID: r.ID, Name: r.Name, Layer: r.Layer, Build: r.Build})
	}
	return out, nil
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

// pgClientItemNamesMatching returns client-winner item names matching
// frag's prefilter patterns (candidate pool for chain item collisions).
func pgClientItemNamesMatching(ctx context.Context, pool *pgxpool.Pool, frag string) ([]itemNameRow, error) {
	rows, err := queryNameWinnersMatching(ctx, pool, "item", "name", "client", frag, false)
	if err != nil {
		return nil, err
	}
	out := make([]itemNameRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, itemNameRow{ID: r.ID, Name: r.Name, Layer: r.Layer, Build: r.Build})
	}
	return out, nil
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
// the cookbook emits from world:polestar item_source + world:eglink loot, plus
// the annot:foreverfraddons community loot-drop table (item_source.dropped_by).
func pgItemSourceCounts(ctx context.Context, pool *pgxpool.Pool, itemID int64) (*heldDropCounts, *layerSet, error) {
	rows, err := queryFieldRows(ctx, pool, "item_source", strconv.FormatInt(itemID, 10),
		"designed", "recorded", "recorded_base_sources", "dropped_by", "crafted_by")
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
		case "dropped_by":
			parsed, ok := oracle2.ParseDroppedByValue(r.ValueJSON)
			if !ok || len(parsed.NPCs) == 0 {
				continue
			}
			out.DroppedByDeclaredCount = parsed.DeclaredCount
			out.DroppedByAttribution = parsed.Attribution
			out.DroppedBySource = r.Source
			out.DroppedByBuild = r.Build
			out.DroppedBySliceBuild = parsed.SliceBuild
			out.DroppedBySourceCommit = parsed.SourceCommit
			for _, e := range parsed.NPCs {
				out.DroppedBy = append(out.DroppedBy, heldDropNPC{
					NPCID:          e.NPCID,
					ChancePer10000: e.ChancePer10000,
				})
			}
			ls.add(r.Layer, r.Build, r.Source)
		case "crafted_by":
			parsed, ok := oracle2.ParseCraftedByValue(r.ValueJSON)
			if !ok || len(parsed.Recipes) == 0 {
				continue
			}
			out.CraftedBy = parsed
			out.CraftedByLayer = r.Layer
			out.CraftedBySource = r.Source
			out.CraftedByBuild = r.Build
			ls.add(r.Layer, r.Build, r.Source)
		}
	}
	switch {
	case len(out.Designed) == 0 && len(out.Recorded) == 0 && len(out.DroppedBy) == 0:
		out.Availability = "empty"
	case out.hasIncompleteDesigned():
		out.Availability = "partial"
	default:
		out.Availability = "available"
	}
	return out, ls, nil
}

// pgNPCNamesByIDs resolves NPC entity names (kind npc, property name).
func pgNPCNamesByIDs(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	idStrs := make([]string, 0, len(ids))
	for _, id := range ids {
		idStrs = append(idStrs, strconv.FormatInt(id, 10))
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json::text
  FROM public.v_field_provenance
 WHERE kind = 'npc' AND property = 'name' AND entity_id = ANY($1::text[])`, idStrs)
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
		if s := jsonScalarString(raw); strings.TrimSpace(s) != "" {
			out[id] = strings.TrimSpace(s)
		}
	}
	return out, rows.Err()
}

// ---------------------------------------------------------------- trainers

// trainerServiceEntries is the shared source for forward, reverse, and coverage queries.
const trainerServiceEntries = `
  FROM public.v_field_provenance ts
 CROSS JOIN LATERAL jsonb_array_elements(ts.value_json::jsonb) AS j(el)
 WHERE ts.kind = 'trainer_service' AND ts.property = 'trainers'
   AND j.el->>'npc_id' IS NOT NULL`

func pgTrainerServiceRows(ctx context.Context, pool *pgxpool.Pool, byNPC bool, id int64) ([]expandTrainerRow, *layerSet, error) {
	filter := ` AND ts.entity_id = $1`
	if byNPC {
		filter = ` AND j.el->>'npc_id' = $1`
	}
	rows, err := pool.Query(ctx, `SELECT ts.entity_id::bigint, j.el::text,
 ts.layer, COALESCE(ts.target_build, ''), COALESCE(ts.source, '')`+trainerServiceEntries+filter+`
 ORDER BY ts.entity_id::bigint, (j.el->>'npc_id')::bigint`, strconv.FormatInt(id, 10))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	ls := newLayerSet()
	var out []expandTrainerRow
	for rows.Next() {
		var sid int64
		var raw, layer, build, source string
		if err := rows.Scan(&sid, &raw, &layer, &build, &source); err != nil {
			return nil, nil, err
		}
		r := parseExpandTrainerElement([]byte(raw), sid, 0)
		r.SpellID = sid
		r.Layer, r.Build, r.Source = layer, build, source
		out = append(out, r)
		ls.add(layer, build, source)
	}
	return out, ls, rows.Err()
}

// pgTrainerServiceRowsAll reads explicit trainer_service rows for one spell from
// EVERY statement layer in public.statements (not the materialized single-winner
// view), so a spell carrying rows on more than one layer keeps them all. Rows
// are ordered by rank/guid then npc_id; callers dedupe (npc_id, spell_id).
func pgTrainerServiceRowsAll(ctx context.Context, pool *pgxpool.Pool, spellID int64) ([]expandTrainerRow, *layerSet, error) {
	rows, err := pool.Query(ctx, `
SELECT j.el::text, s.layer, COALESCE(s.target_build, ''), COALESCE(s.source, '')
  FROM public.statements s
 CROSS JOIN LATERAL jsonb_array_elements(s.value_json::jsonb) AS j(el)
 WHERE s.kind = 'trainer_service' AND s.property = 'trainers' AND s.entity_id = $1
   AND j.el->>'npc_id' IS NOT NULL
 ORDER BY s.rank DESC, s.guid ASC, (j.el->>'npc_id')::bigint`, strconv.FormatInt(spellID, 10))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	ls := newLayerSet()
	var out []expandTrainerRow
	for rows.Next() {
		var raw, layer, build, source string
		if err := rows.Scan(&raw, &layer, &build, &source); err != nil {
			return nil, nil, err
		}
		r := parseExpandTrainerElement([]byte(raw), spellID, 0)
		r.SpellID = spellID
		r.Layer, r.Build, r.Source = layer, build, source
		out = append(out, r)
		ls.add(layer, build, source)
	}
	return out, ls, rows.Err()
}

// pgTrainerSynthesisForSpell reads the structured trainer-synthesis metadata
// statement (trainer_service property "synthesis") for a spell: rule, counts,
// reference url/retrieved_at, excluded NPCs and conflict_summary.
func pgTrainerSynthesisForSpell(ctx context.Context, pool *pgxpool.Pool, spellID int64) (map[string]any, *layerSet, error) {
	ls := newLayerSet()
	var raw, layer, build, source string
	err := pool.QueryRow(ctx, `
SELECT value_json::text, layer, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.statements
 WHERE kind = 'trainer_service' AND property = 'synthesis' AND entity_id = $1
 ORDER BY rank DESC, guid ASC
 LIMIT 1`, strconv.FormatInt(spellID, 10)).Scan(&raw, &layer, &build, &source)
	if err != nil {
		return nil, ls, nil
	}
	var out map[string]any
	if json.Unmarshal([]byte(raw), &out) != nil {
		return nil, ls, nil
	}
	ls.add(layer, build, source)
	return out, ls, nil
}

// pgItemNamesByIDs resolves item entity names (kind item, property name).
func pgItemNamesByIDs(ctx context.Context, pool *pgxpool.Pool, ids []string) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json::text
  FROM public.v_field_provenance
 WHERE kind = 'item' AND property = 'name' AND entity_id = ANY($1::text[])`, ids)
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
		if s := jsonScalarString(raw); strings.TrimSpace(s) != "" {
			out[id] = strings.TrimSpace(s)
		}
	}
	return out, rows.Err()
}

// pgSpellNamesByIDs resolves spell entity names (kind spell, property name).
func pgSpellNamesByIDs(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	idStrs := make([]string, 0, len(ids))
	for _, id := range ids {
		idStrs = append(idStrs, strconv.FormatInt(id, 10))
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json::text
  FROM public.v_field_provenance
 WHERE kind = 'spell' AND property = 'name' AND entity_id = ANY($1::text[])`, idStrs)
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
		if s := jsonScalarString(raw); strings.TrimSpace(s) != "" {
			out[id] = strings.TrimSpace(s)
		}
	}
	return out, rows.Err()
}

// pgSpellLearnedFromItems reads a spell's tier-0 client item-taught learn
// sources (`learned_from_items`, from ItemXItemEffect → ItemEffect TriggerType=6
// on pinned build 1.60.1.71619), resolving item names.
func pgSpellLearnedFromItems(ctx context.Context, pool *pgxpool.Pool, spellID int64) ([]map[string]any, *layerSet, error) {
	ls := newLayerSet()
	rows, err := pool.Query(ctx, `
SELECT value_json::text, layer, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.statements
 WHERE kind = 'spell' AND entity_id = $1 AND property = 'learned_from_items'
 ORDER BY rank DESC, guid ASC`, strconv.FormatInt(spellID, 10))
	if err != nil {
		return nil, ls, err
	}
	defer rows.Close()
	type rawItem struct {
		ItemID        int64 `json:"item_id"`
		RequiredLevel int64 `json:"required_level"`
		IconID        int64 `json:"icon_id"`
	}
	var items []rawItem
	var layer, build, source string
	for rows.Next() {
		var raw, ly, bd, src string
		if err := rows.Scan(&raw, &ly, &bd, &src); err != nil {
			return nil, ls, err
		}
		var arr []rawItem
		if json.Unmarshal([]byte(raw), &arr) != nil {
			continue
		}
		for _, it := range arr {
			if it.ItemID <= 0 {
				continue
			}
			items = append(items, it)
		}
		if len(arr) > 0 {
			layer, build, source = ly, bd, src
			ls.add(ly, bd, src)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, ls, err
	}
	if len(items) == 0 {
		return []map[string]any{}, ls, nil
	}
	seen := map[int64]bool{}
	var idStrs []string
	for _, it := range items {
		if !seen[it.ItemID] {
			seen[it.ItemID] = true
			idStrs = append(idStrs, strconv.FormatInt(it.ItemID, 10))
		}
	}
	names, _ := pgItemNamesByIDs(ctx, pool, idStrs)
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		row := map[string]any{
			"item_id":        it.ItemID,
			"href":           fmt.Sprintf("/items/%d", it.ItemID),
			"required_level": it.RequiredLevel,
			"source_layer":   layer,
			"source_build":   build,
		}
		if nm := names[it.ItemID]; nm != "" {
			row["name"] = nm
			row["item_name"] = nm
		}
		if it.IconID > 0 {
			row["icon_id"] = it.IconID
		}
		if source != "" || build != "" {
			prov := strings.TrimSpace(source)
			if build != "" {
				prov += " (build " + build + ")"
			}
			row["provenance"] = prov
		}
		out = append(out, row)
	}
	return out, ls, nil
}

type trainerLocation struct {
	ZoneID    int64
	ZoneName  string
	X, Y      float64
	HasCoords bool
}

// pgTrainerLocation resolves an NPC's held location: world:questie verified
// zone-percent spawn point (coords) and the zone name (falling back to the npc
// 'zone' area id). Unheld fields stay zero — never invented.
func pgTrainerLocation(ctx context.Context, pool *pgxpool.Pool, npcID int64) (trainerLocation, *layerSet, error) {
	ls := newLayerSet()
	var loc trainerLocation
	eid := strconv.FormatInt(npcID, 10)
	var raw, build string
	err := pool.QueryRow(ctx, `
SELECT value_json::text, COALESCE(target_build, '')
  FROM public.statements
 WHERE kind = 'npc_spawn' AND entity_id = $1 AND property = 'points' AND layer = 'world:questie'
 ORDER BY rank DESC, guid ASC LIMIT 1`, eid).Scan(&raw, &build)
	if err == nil {
		var pts []struct {
			X   float64 `json:"x"`
			Y   float64 `json:"y"`
			Map int64   `json:"map"`
		}
		if json.Unmarshal([]byte(raw), &pts) == nil {
			found := false
			for _, p := range pts {
				if p.Map <= 0 || p.X < 0 || p.X > 100 || p.Y < 0 || p.Y > 100 {
					continue
				}
				if !found || p.Map < loc.ZoneID || (p.Map == loc.ZoneID && (p.X < loc.X || (p.X == loc.X && p.Y < loc.Y))) {
					loc.ZoneID = p.Map
					loc.X, loc.Y = p.X, p.Y
					found = true
				}
			}
			if found {
				loc.HasCoords = true
				ls.add("world:questie", build, "")
			}
		}
	}
	if loc.ZoneID == 0 {
		var zraw, zlayer, zbuild, zsource string
		zerr := pool.QueryRow(ctx, `
SELECT value_json::text, layer, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.v_field_provenance
 WHERE kind = 'npc' AND entity_id = $1 AND property = 'zone'`, eid).Scan(&zraw, &zlayer, &zbuild, &zsource)
		if zerr == nil {
			if z, ok := jsonScalarInt(zraw); ok && z > 0 {
				loc.ZoneID = z
				ls.add(zlayer, zbuild, zsource)
			}
		}
	}
	if loc.ZoneID > 0 {
		var nraw, nlayer, nbuild, nsource string
		nerr := pool.QueryRow(ctx, `
SELECT value_json::text, layer, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.v_field_provenance
 WHERE kind = 'zone' AND entity_id = $1 AND property = 'name'`, strconv.FormatInt(loc.ZoneID, 10)).Scan(&nraw, &nlayer, &nbuild, &nsource)
		if nerr == nil {
			if s := jsonScalarString(nraw); strings.TrimSpace(s) != "" {
				loc.ZoneName = strings.TrimSpace(s)
				ls.add(nlayer, nbuild, nsource)
			}
		}
	}
	return loc, ls, nil
}

func trainerNPCIDs(rows []expandTrainerRow) []int64 {
	var ids []int64
	seen := map[int64]bool{}
	for _, row := range rows {
		if row.NPCID > 0 && !seen[row.NPCID] {
			seen[row.NPCID] = true
			ids = append(ids, row.NPCID)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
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

// ----------------------------------------------------- ask expand (SQL only)

// expandPool exposes the read-only PG pool to the deterministic expansion
// handlers via an unexported interface assertion on Store.
func (s *Oracle2Store) expandPool() *pgxpool.Pool { return s.pool }

type expandZoneHit struct {
	ID   int64
	Name string
}

// pgExpandResolveZones resolves a zone by exact ID or exact (case-insensitive)
// name/zone_name from v_field_provenance, never by substring or first-ID guess.
func pgExpandResolveZones(ctx context.Context, pool *pgxpool.Pool, zoneID *int64, zoneName string) ([]expandZoneHit, *layerSet, error) {
	ls := newLayerSet()
	if pool == nil {
		return nil, ls, nil
	}
	var rows pgx.Rows
	var err error
	if zoneID != nil {
		rows, err = pool.Query(ctx, `
SELECT property, value_json, layer, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.v_field_provenance
 WHERE kind = 'zone' AND entity_id = $1 AND property IN ('name', 'zone_name')
 ORDER BY CASE WHEN property = 'name' THEN 0 ELSE 1 END, property`, strconv.FormatInt(*zoneID, 10))
	} else {
		if strings.TrimSpace(zoneName) == "" {
			return nil, ls, nil
		}
		rows, err = pool.Query(ctx, `
SELECT DISTINCT ON (entity_id) entity_id, value_json #>> '{}', layer, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.v_field_provenance
 WHERE kind = 'zone' AND property IN ('name', 'zone_name') AND lower(value_json #>> '{}') = lower($1)
 ORDER BY entity_id, CASE WHEN property = 'name' THEN 0 ELSE 1 END`, strings.TrimSpace(zoneName))
	}
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []expandZoneHit
	if zoneID != nil {
		name := ""
		id := *zoneID
		found := false
		for rows.Next() {
			var prop, val, layer, build, source string
			if err := rows.Scan(&prop, &val, &layer, &build, &source); err != nil {
				return nil, nil, err
			}
			if !found {
				name = jsonScalarString(val)
			}
			found = true
			ls.add(layer, build, source)
		}
		if err := rows.Err(); err != nil {
			return nil, nil, err
		}
		if found {
			out = append(out, expandZoneHit{ID: id, Name: name})
		}
		return out, ls, nil
	}
	for rows.Next() {
		var eid, name, layer, build, source string
		if err := rows.Scan(&eid, &name, &layer, &build, &source); err != nil {
			return nil, nil, err
		}
		id, perr := strconv.ParseInt(eid, 10, 64)
		if perr != nil {
			continue
		}
		out = append(out, expandZoneHit{ID: id, Name: name})
		ls.add(layer, build, source)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, ls, nil
}

type expandLabelRow struct {
	NPCID       int64
	Name        string
	Subname     string
	ZoneID      int64
	Layer       string
	Build       string
	Source      string
	NameLayer   string
	NameBuild   string
	ZoneLayer   string
	ZoneBuild   string
	ZoneNameStr string
}

// pgExpandProfessionLabels reads exact '<Skill> Trainer' npc.subname labels whose
// npc.zone equals zoneID. This is label evidence only, never trainer_service.
func pgExpandProfessionLabels(ctx context.Context, pool *pgxpool.Pool, skill string, zoneID int64) ([]expandLabelRow, *layerSet, error) {
	ls := newLayerSet()
	rows, err := pool.Query(ctx, `
SELECT sub.entity_id, n.value_json #>> '{}', sub.value_json #>> '{}', z.value_json #>> '{}',
       sub.layer, COALESCE(sub.target_build, ''), COALESCE(sub.source, ''),
       COALESCE(n.layer, ''), COALESCE(n.target_build, ''),
       COALESCE(z.layer, ''), COALESCE(z.target_build, '')
  FROM public.v_field_provenance sub
  JOIN public.v_field_provenance z
    ON z.kind = 'npc' AND z.entity_id = sub.entity_id AND z.property = 'zone'
  LEFT JOIN public.v_field_provenance n
    ON n.kind = 'npc' AND n.entity_id = sub.entity_id AND n.property = 'name'
 WHERE sub.kind = 'npc' AND sub.property = 'subname'
   AND lower(sub.value_json #>> '{}') = lower($1 || ' Trainer')
   AND z.value_json #>> '{}' = $2
 ORDER BY sub.entity_id::bigint`, strings.TrimSpace(skill), strconv.FormatInt(zoneID, 10))
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []expandLabelRow
	for rows.Next() {
		var eid, zval string
		var r expandLabelRow
		if err := rows.Scan(&eid, &r.Name, &r.Subname, &zval,
			&r.Layer, &r.Build, &r.Source, &r.NameLayer, &r.NameBuild, &r.ZoneLayer, &r.ZoneBuild); err != nil {
			return nil, nil, err
		}
		id, perr := strconv.ParseInt(eid, 10, 64)
		if perr != nil {
			continue
		}
		zid, _ := strconv.ParseInt(zval, 10, 64)
		r.NPCID, r.ZoneID = id, zid
		if r.Name == "" {
			r.Name = fmt.Sprintf("NPC %d", id)
		}
		out = append(out, r)
		ls.add(r.Layer, r.Build, r.Source)
		if r.NameLayer != "" {
			ls.add(r.NameLayer, r.NameBuild, "")
		}
		if r.ZoneLayer != "" {
			ls.add(r.ZoneLayer, r.ZoneBuild, "")
		}
	}
	return out, ls, rows.Err()
}

// pgExpandProfessionLabelStats counts held trainer labels and distinct label text.
func pgExpandProfessionLabelStats(ctx context.Context, pool *pgxpool.Pool) (int, int, error) {
	var npcs, kinds int
	err := pool.QueryRow(ctx, `
SELECT count(DISTINCT entity_id), count(DISTINCT value_json #>> '{}')
  FROM public.v_field_provenance
 WHERE kind = 'npc' AND property = 'subname' AND value_json #>> '{}' LIKE '% Trainer'`).Scan(&npcs, &kinds)
	return npcs, kinds, err
}

type trainerEntrySource struct {
	Layer       string
	Build       string
	Provenance  string
	URL         string
	Attribution string
}

type expandTrainerRow struct {
	SpellID      int64
	NPCID        int64
	RankText     string
	HasRank      bool
	Level        *int64
	Costs        map[string]int64
	CostCopper   *int64
	CostKey      string
	EntrySources *int64
	Layer        string
	Build        string
	Source       string
	SpellName    string
	SpellSubtext string
	// Entry-level synthesis provenance (rules v1.6 trainer_service relation).
	Derivation  string
	EGPObserved bool
	SourceLayer string
	SourceBuild string
	Attribution string
	ClassName   string
	Sources     []trainerEntrySource
}

func parseExpandTrainerElement(raw []byte, spellFallback, npcFallback int64) expandTrainerRow {
	var e struct {
		SpellID      *int64         `json:"spell_id"`
		NPCID        *int64         `json:"npc_id"`
		RankText     *string        `json:"rank_text"`
		Level        *int64         `json:"level"`
		Costs        map[string]any `json:"costs"`
		CostCopper   *int64         `json:"cost_copper"`
		EntrySources *int64         `json:"entry_sources"`
		Derivation   string         `json:"derivation"`
		EGPObserved  bool           `json:"eg_observed"`
		SourceLayer  string         `json:"source_layer"`
		SourceBuild  string         `json:"source_build"`
		Attribution  string         `json:"attribution"`
		ClassName    string         `json:"class_name"`
		Sources      []struct {
			Layer       string `json:"layer"`
			Build       string `json:"build"`
			Provenance  string `json:"provenance"`
			URL         string `json:"url"`
			Attribution string `json:"attribution"`
		} `json:"sources"`
	}
	r := expandTrainerRow{SpellID: spellFallback, NPCID: npcFallback}
	if json.Unmarshal(raw, &e) == nil {
		if e.SpellID != nil {
			r.SpellID = *e.SpellID
		}
		if e.NPCID != nil {
			r.NPCID = *e.NPCID
		}
		if e.RankText != nil && strings.TrimSpace(*e.RankText) != "" {
			r.RankText, r.HasRank = strings.TrimSpace(*e.RankText), true
		}
		r.Level = e.Level
		r.EntrySources = e.EntrySources
		r.Derivation = e.Derivation
		r.EGPObserved = e.EGPObserved
		r.SourceLayer = e.SourceLayer
		r.SourceBuild = e.SourceBuild
		r.Attribution = e.Attribution
		r.ClassName = e.ClassName
		for _, s := range e.Sources {
			r.Sources = append(r.Sources, trainerEntrySource{
				Layer: s.Layer, Build: s.Build, Provenance: s.Provenance, URL: s.URL, Attribution: s.Attribution,
			})
		}
		if len(e.Costs) > 0 {
			conv := make(map[string]int64, len(e.Costs))
			for k, v := range e.Costs {
				if n, ok := jsonScalarInt64Val(v); ok {
					conv[k] = n
				}
			}
			if len(conv) > 0 {
				r.Costs = conv
				keys := make([]string, 0, len(conv))
				for k := range conv {
					keys = append(keys, k)
				}
				sort.Strings(keys)
				chosen := keys[0]
				if _, ok := conv["5"]; ok {
					chosen = "5"
				}
				v := conv[chosen]
				r.CostKey = chosen
				r.CostCopper = &v
			}
		}
		if r.CostCopper == nil && e.CostCopper != nil {
			cp := *e.CostCopper
			r.CostCopper = &cp
		}
	}
	return r
}

func jsonScalarInt64Val(v any) (int64, bool) {
	switch x := v.(type) {
	case float64:
		return int64(x), true
	case int64:
		return x, true
	case int:
		return int64(x), true
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	}
	return 0, false
}

// pgExpandTrainerByNPC inverts trainer_service (entity_id = spell_id, property
// 'trainers') for one trainer NPC id.
func pgExpandTrainerByNPC(ctx context.Context, pool *pgxpool.Pool, npcID int64) ([]expandTrainerRow, *layerSet, error) {
	rows, ls, err := pgTrainerServiceRows(ctx, pool, true, npcID)
	if err != nil {
		return nil, nil, err
	}
	out := rows[:0]
	seen := map[int64]bool{}
	for _, row := range rows {
		if !seen[row.SpellID] {
			seen[row.SpellID] = true
			out = append(out, row)
		}
	}
	ls.merge(pgFillExpandSpellNames(ctx, pool, out))
	return out, ls, nil
}

// pgExpandTrainerBySpell reads per-trainer cost/rank entries for a spell.
func pgExpandTrainerBySpell(ctx context.Context, pool *pgxpool.Pool, spellID int64) ([]expandTrainerRow, *layerSet, error) {
	rows, ls, err := pgTrainerServiceRows(ctx, pool, false, spellID)
	if err != nil {
		return nil, nil, err
	}
	ls.merge(pgFillExpandSpellNames(ctx, pool, rows))
	return rows, ls, nil
}

func pgFillExpandSpellNames(ctx context.Context, pool *pgxpool.Pool, rows []expandTrainerRow) *layerSet {
	ls := newLayerSet()
	if len(rows) == 0 || pool == nil {
		return ls
	}
	idSet := map[string]bool{}
	var strs []string
	for _, r := range rows {
		s := strconv.FormatInt(r.SpellID, 10)
		if !idSet[s] {
			idSet[s] = true
			strs = append(strs, s)
		}
	}
	sort.Strings(strs)
	qrows, err := pool.Query(ctx, `
SELECT entity_id, property, value_json #>> '{}', layer, COALESCE(target_build, '')
  FROM public.v_field_provenance
 WHERE kind = 'spell' AND property IN ('name', 'subtext') AND entity_id = ANY($1::text[])`, strs)
	if err != nil {
		return ls
	}
	defer qrows.Close()
	names := map[string]map[string]string{}
	for qrows.Next() {
		var eid, prop, val, layer, build string
		if qrows.Scan(&eid, &prop, &val, &layer, &build) == nil {
			if names[eid] == nil {
				names[eid] = map[string]string{}
			}
			if _, ok := names[eid][prop]; !ok {
				names[eid][prop] = val
			}
			ls.add(layer, build, "")
		}
	}
	for i := range rows {
		key := strconv.FormatInt(rows[i].SpellID, 10)
		rows[i].SpellName = names[key]["name"]
		rows[i].SpellSubtext = names[key]["subtext"]
		if rows[i].SpellName == "" {
			rows[i].SpellName = fmt.Sprintf("Spell %d", rows[i].SpellID)
		}
	}
	return ls
}

// pgExpandTrainerLayerStats returns held trainer_service spell count, trainer
// count and the layer/build of the trainer_service rows.
func pgExpandTrainerLayerStats(ctx context.Context, pool *pgxpool.Pool) (int, int, string, string, error) {
	var spells, trainers int
	var layer, build string
	err := pool.QueryRow(ctx, `WITH services AS (
SELECT ts.entity_id, j.el->>'npc_id' AS npc_id, ts.layer, ts.target_build`+trainerServiceEntries+`
)
SELECT count(DISTINCT entity_id), count(DISTINCT npc_id),
       COALESCE((SELECT layer FROM services ORDER BY entity_id, layer, target_build LIMIT 1), ''),
       COALESCE((SELECT target_build FROM services ORDER BY entity_id, layer, target_build LIMIT 1), '')
  FROM services`).Scan(&spells, &trainers, &layer, &build)
	return spells, trainers, layer, build, err
}

type expandDropRow struct {
	ItemID int64
	Name   string
	Origin string
	Chance *float64
	Layer  string
	Build  string
	Source string
}

// pgExpandDropsByNPC inverts item_source designed/recorded arrays for entries
// with source_kind='npc' and source_id=npcID. Returns deduped (item_id, origin)
// pairs sorted by item id, plus total distinct NPC sources held in item_source.
func pgExpandDropsByNPC(ctx context.Context, pool *pgxpool.Pool, npcID int64) ([]expandDropRow, int, *layerSet, error) {
	ls := newLayerSet()
	rows, err := pool.Query(ctx, `
SELECT item.entity_id, item.property, e.el->>'chance', item.layer, COALESCE(item.target_build, ''), COALESCE(item.source, '')
  FROM public.v_field_provenance item, jsonb_array_elements(item.value_json::jsonb) AS e(el)
 WHERE item.kind = 'item_source' AND item.property IN ('designed', 'recorded')
   AND e.el->>'source_kind' = 'npc' AND e.el->>'source_id' = $1
 ORDER BY item.entity_id::bigint, item.property`, strconv.FormatInt(npcID, 10))
	if err != nil {
		return nil, 0, nil, err
	}
	defer rows.Close()
	var out []expandDropRow
	seen := map[string]bool{}
	var itemIDs []string
	idSet := map[string]bool{}
	for rows.Next() {
		var eid, prop, chanceStr, layer, build, source string
		if err := rows.Scan(&eid, &prop, &chanceStr, &layer, &build, &source); err != nil {
			return nil, 0, nil, err
		}
		key := eid + "\x00" + prop
		if seen[key] {
			continue
		}
		seen[key] = true
		id, perr := strconv.ParseInt(eid, 10, 64)
		if perr != nil {
			continue
		}
		var chance *float64
		if prop == "designed" && chanceStr != "" {
			if f, ferr := strconv.ParseFloat(chanceStr, 64); ferr == nil {
				chance = &f
			}
		}
		out = append(out, expandDropRow{ItemID: id, Origin: prop, Chance: chance, Layer: layer, Build: build, Source: source})
		ls.add(layer, build, source)
		if !idSet[eid] {
			idSet[eid] = true
			itemIDs = append(itemIDs, eid)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, nil, err
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ItemID != out[j].ItemID {
			return out[i].ItemID < out[j].ItemID
		}
		return out[i].Origin < out[j].Origin
	})

	if len(itemIDs) > 0 {
		nrows, nerr := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}', layer, COALESCE(target_build, '')
  FROM public.v_field_provenance
 WHERE kind = 'item' AND property = 'name' AND entity_id = ANY($1::text[])`, itemIDs)
		if nerr == nil {
			names := map[string]string{}
			for nrows.Next() {
				var eid, val, layer, build string
				if nrows.Scan(&eid, &val, &layer, &build) == nil {
					if _, ok := names[eid]; !ok {
						names[eid] = val
					}
					ls.add(layer, build, "")
				}
			}
			nrows.Close()
			for i := range out {
				out[i].Name = names[strconv.FormatInt(out[i].ItemID, 10)]
				if out[i].Name == "" {
					out[i].Name = fmt.Sprintf("Item %d", out[i].ItemID)
				}
			}
		}
	}
	for i := range out {
		if out[i].Name == "" {
			out[i].Name = fmt.Sprintf("Item %d", out[i].ItemID)
		}
	}

	var npcSources int
	err = pool.QueryRow(ctx, `
SELECT count(DISTINCT e.el->>'source_id')
  FROM public.v_field_provenance, jsonb_array_elements(value_json::jsonb) AS e(el)
 WHERE kind = 'item_source' AND property IN ('designed', 'recorded')
   AND e.el->>'source_kind' = 'npc'`).Scan(&npcSources)
	if err != nil {
		return nil, 0, nil, err
	}
	return out, npcSources, ls, nil
}

// pgExpandExactNameIDs returns sorted entity ids with an exact (case-insensitive)
// name match for item/npc/spell kinds. Never returns substring-only matches.
func pgExpandExactNameIDs(ctx context.Context, pool *pgxpool.Pool, kind, name string) ([]int64, error) {
	rows, err := pool.Query(ctx, `
SELECT DISTINCT entity_id FROM public.v_field_provenance
 WHERE kind = $1 AND property = 'name' AND lower(value_json #>> '{}') = lower($2)`, kind, strings.TrimSpace(name))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var eid string
		if err := rows.Scan(&eid); err != nil {
			return nil, err
		}
		if id, perr := strconv.ParseInt(eid, 10, 64); perr == nil {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, rows.Err()
}

func layerLabel(layer, build string) string {
	if build == "" {
		return layer
	}
	return fmt.Sprintf("%s (%s)", layer, build)
}

// ------------------------------------------------------------------ expand2
// Additive read-only helpers for ask expansion phase 2 (compare.quests/npcs/sets,
// holiday.schedule). Exact name/ID matching only; never a first-row pick.

// expand2ExactNameIDs resolves exact names on the record's name property
// (quest uses `title`; npc/item_set use `name`) returning sorted distinct IDs.
func expand2ExactNameIDs(ctx context.Context, pool *pgxpool.Pool, kind, name string) ([]int64, error) {
	prop := "name"
	if kind == "quest" {
		prop = "title"
	}
	rows, err := pool.Query(ctx, `
SELECT DISTINCT entity_id FROM public.v_field_provenance
 WHERE kind = $1 AND property = $2 AND lower(value_json #>> '{}') = lower($3)`, kind, prop, strings.TrimSpace(name))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var eid string
		if err := rows.Scan(&eid); err != nil {
			return nil, err
		}
		if id, perr := strconv.ParseInt(eid, 10, 64); perr == nil {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, rows.Err()
}

// pgExpand2HolidayIDs returns sorted holiday entity IDs matching an exact ID or
// exact case-insensitive name on kind='holiday'. Holiday names are not unique
// (two Darkmoon Faire records are held); all exact matches are returned.
func pgExpand2HolidayIDs(ctx context.Context, pool *pgxpool.Pool, target string) ([]int64, error) {
	t := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(target), "#"))
	if t == "" {
		return nil, nil
	}
	isNum := true
	for _, r := range t {
		if r < '0' || r > '9' {
			isNum = false
			break
		}
	}
	var query, arg string
	if isNum {
		query = `SELECT DISTINCT entity_id FROM public.v_field_provenance WHERE kind = 'holiday' AND entity_id = $1`
		arg = t
	} else {
		query = `SELECT DISTINCT entity_id FROM public.v_field_provenance WHERE kind = 'holiday' AND property = 'name' AND lower(value_json #>> '{}') = lower($1)`
		arg = strings.TrimSpace(target)
	}
	rows, err := pool.Query(ctx, query, arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var eid string
		if err := rows.Scan(&eid); err != nil {
			return nil, err
		}
		if id, perr := strconv.ParseInt(eid, 10, 64); perr == nil {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, rows.Err()
}
