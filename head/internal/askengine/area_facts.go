package askengine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Zone/dungeon fact extensions for the existing `area` intent (queue #4).
// Zone level_range and dungeon fields come from the same field provenance and
// statement rows that /api/v1/zones/{id} and /api/v1/dungeons/{id} serve; world
// counts use `world:questie` zone rows. Queries stay on indexed (property, kind)
// and PK (kind, entity_id, property) lookups, never a full quest fold.

const areaFactsCountLayer = "world:questie"

var (
	areaFactZoneIDRe      = regexp.MustCompile(`(?i)^what(?:'s|\s+is)\s+zone\s+#?(\d+)\s*[?.!]*$`)
	areaFactLevelRangeRe  = regexp.MustCompile(`(?i)^level\s+range\s+of\s+(.+?)\s*[?.!]*$`)
	areaFactZoneRestRe    = regexp.MustCompile(`(?i)^zone\s+#?(\d+)$`)
	areaFactWhatInRe      = regexp.MustCompile(`(?i)^what(?:'s|\s+is)\s+in\s+(.+?)\s*[?.!]*$`)
	areaFactDungeonRestRe = regexp.MustCompile(`(?i)^dungeon\s+#?(\d+)$`)
	areaFactWhatIsRe      = regexp.MustCompile(`(?i)^what(?:'s|\s+is)\s+(.+?)\s*[?.!]*$`)
	areaFactNonZoneWordRe = regexp.MustCompile(`(?i)\b(?:item|items|spell|spells|quest|quests|npc|npcs|boss|bosses|level|levels|name|mana|cost|costs|damage|quality|description|effects?|aura|cooldown|cast|here|on)\b`)
)

type areaFactsQuery struct {
	mode        string // zone_id | zone_name | in_zone_id | in_name | in_dungeon_id
	zoneID      int64
	dungeonID   int64
	frag        string
	levelRangeQ bool
}

func parseAreaFactsQuery(text string) (areaFactsQuery, bool) {
	t := strings.TrimSpace(text)
	if m := areaFactZoneIDRe.FindStringSubmatch(t); m != nil {
		id, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			return areaFactsQuery{}, false
		}
		return areaFactsQuery{mode: "zone_id", zoneID: id, frag: m[1]}, true
	}
	if m := areaFactLevelRangeRe.FindStringSubmatch(t); m != nil {
		rest := strings.TrimSpace(m[1])
		if zm := areaFactZoneRestRe.FindStringSubmatch(rest); zm != nil {
			id, err := strconv.ParseInt(zm[1], 10, 64)
			if err != nil {
				return areaFactsQuery{}, false
			}
			return areaFactsQuery{mode: "zone_id", zoneID: id, frag: zm[1], levelRangeQ: true}, true
		}
		return areaFactsQuery{mode: "zone_name", frag: rest, levelRangeQ: true}, true
	}
	if m := areaFactWhatInRe.FindStringSubmatch(t); m != nil {
		rest := strings.TrimSpace(m[1])
		if dm := areaFactDungeonRestRe.FindStringSubmatch(rest); dm != nil {
			id, err := strconv.ParseInt(dm[1], 10, 64)
			if err != nil {
				return areaFactsQuery{}, false
			}
			return areaFactsQuery{mode: "in_dungeon_id", dungeonID: id, frag: m[1]}, true
		}
		if zm := areaFactZoneRestRe.FindStringSubmatch(rest); zm != nil {
			id, err := strconv.ParseInt(zm[1], 10, 64)
			if err != nil {
				return areaFactsQuery{}, false
			}
			return areaFactsQuery{mode: "in_zone_id", zoneID: id, frag: zm[1]}, true
		}
		return areaFactsQuery{mode: "in_name", frag: rest}, true
	}
	if m := areaFactWhatIsRe.FindStringSubmatch(t); m != nil {
		frag := strings.TrimSpace(strings.Trim(m[1], " ?.!\""))
		if frag == "" || strings.HasPrefix(strings.ToLower(frag), "in ") || areaFactNonZoneWordRe.MatchString(frag) {
			return areaFactsQuery{}, false
		}
		return areaFactsQuery{mode: "zone_name", frag: frag}, true
	}
	return areaFactsQuery{}, false
}

func areaFactInt64Ptr(v any) *int64 {
	switch n := v.(type) {
	case int64:
		return &n
	case int:
		v := int64(n)
		return &v
	case float64:
		v := int64(n)
		return &v
	case string:
		if x, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64); err == nil {
			return &x
		}
	}
	return nil
}

func areaFactIntStr(p *int64) string {
	if p == nil {
		return "not recorded"
	}
	return strconv.FormatInt(*p, 10)
}

func areaFactLevelSpan(minP, maxP *int64) string {
	if minP != nil && maxP != nil {
		return fmt.Sprintf("%d–%d", *minP, *maxP)
	}
	if minP != nil {
		return fmt.Sprintf("from %d (max not recorded)", *minP)
	}
	if maxP != nil {
		return fmt.Sprintf("up to %d (min not recorded)", *maxP)
	}
	return "not recorded"
}

func areaFactLevelRangeMap(valueJSON, layer string) map[string]any {
	trimmed := strings.TrimSpace(valueJSON)
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var lr map[string]any
	if err := json.Unmarshal([]byte(trimmed), &lr); err != nil || lr == nil {
		return nil
	}
	if _, has := lr["inputs"]; !has {
		lr["inputs"] = map[string]any{}
	}
	if _, has := lr["source_build"]; !has {
		lr["source_build"] = nil
	}
	if layer != "" {
		lr["layer"] = layer
	}
	lr["status"] = "available"
	return lr
}

func areaFactLabel(layer, build string) string {
	if layer == "" {
		return ""
	}
	if build != "" {
		return layer + " (" + build + ")"
	}
	return layer
}

func appendUniqueStr(list []string, s string) []string {
	if s == "" {
		return list
	}
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

func appendLayerOnce(layers []LayerRef, prov []string, layer, build, source string) ([]LayerRef, []string) {
	if layer == "" {
		return layers, prov
	}
	for _, l := range layers {
		if l.Layer == layer && l.Build == build {
			return layers, prov
		}
	}
	layers = append(layers, LayerRef{Layer: layer, Build: build, Source: source})
	prov = appendUniqueStr(prov, areaFactLabel(layer, build))
	return layers, prov
}

func appendUniqueLayers(dst, add []LayerRef) []LayerRef {
	for _, l := range add {
		found := false
		for _, x := range dst {
			if x.Layer == l.Layer && x.Build == l.Build {
				found = true
				break
			}
		}
		if !found {
			dst = append(dst, l)
		}
	}
	return dst
}

func appendProvLabels(dst []string, labels []string) []string {
	for _, l := range labels {
		dst = appendUniqueStr(dst, l)
	}
	return dst
}

func layerRefsFromAreaLabels(labels []string) []LayerRef {
	var out []LayerRef
	for _, s := range labels {
		layer, build := s, ""
		if i := strings.LastIndex(s, " ("); i > 0 && strings.HasSuffix(s, ")") {
			layer = s[:i]
			build = s[i+2 : len(s)-1]
		}
		out = append(out, LayerRef{Layer: layer, Build: build})
	}
	return out
}

// areaFactsPreDispatchRe anchors explicit zone-ID fact and zone level-range
// phrasings at step 6c (after explicit dungeon topics step 6b, before map_locate
// and dungeonLevelPatterns step 9). Verified against 0 non-area CSV queries.
var areaFactsPreDispatchRe = regexp.MustCompile(`(?i)^(?:what(?:'s|\s+is)\s+zone\s+#?\d+|level\s+range\s+of\s+)`)

var areaFactsAnchoredIDRe = regexp.MustCompile(`(?i)^(?:what(?:'s|\s+is)\s+zone\s+#?\d+|level\s+range\s+of\s+zone\s+#?\d+)\s*[?.!]*$`)

func matchesAreaFactsPreDispatch(text string) bool {
	return areaFactsPreDispatchRe.MatchString(strings.TrimSpace(text))
}

// Per-pool single-flight memo for immutable build-pinned reference aggregates.
// Keyed by the server pool (each server pins one DB build). Only successful
// results are cached: a failed query stores nothing so the next request retries.
type zoneCountTriple struct {
	q, n, o int
	build   string
}

type lootCountPair struct {
	total, items int
	layers       []LayerRef
	prov         []string
}

type areaFactsPoolMemo struct {
	mu         sync.Mutex
	poolZones  []areaZone
	zoneCounts map[int64]zoneCountTriple
	lootCounts map[int64]lootCountPair
}

var areaFactsMemoRegistry sync.Map // map[*pgxpool.Pool]*areaFactsPoolMemo

func areaFactsMemo(pool *pgxpool.Pool) *areaFactsPoolMemo {
	if v, ok := areaFactsMemoRegistry.Load(pool); ok {
		return v.(*areaFactsPoolMemo)
	}
	v, _ := areaFactsMemoRegistry.LoadOrStore(pool, &areaFactsPoolMemo{
		zoneCounts: map[int64]zoneCountTriple{},
		lootCounts: map[int64]lootCountPair{},
	})
	return v.(*areaFactsPoolMemo)
}

func memoAreaPool(ctx context.Context, pool *pgxpool.Pool, m *areaFactsPoolMemo) []areaZone {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.poolZones != nil {
		return m.poolZones
	}
	zones := loadAreaPool(ctx, pool)
	if len(zones) > 0 {
		m.poolZones = zones
	}
	return zones
}

func memoZoneCounts(ctx context.Context, pool *pgxpool.Pool, zoneID int64) (zoneCountTriple, error) {
	m := areaFactsMemo(pool)
	m.mu.Lock()
	defer m.mu.Unlock()
	if zc, ok := m.zoneCounts[zoneID]; ok {
		return zc, nil
	}
	var zc zoneCountTriple
	err := pool.QueryRow(ctx, `
SELECT
  count(*) FILTER (WHERE kind = 'quest')::int,
  count(*) FILTER (WHERE kind = 'npc')::int,
  count(*) FILTER (WHERE kind = 'object')::int,
  COALESCE(MAX(target_build) FILTER (WHERE kind = 'npc'), '')
  FROM public.v_field_provenance
 WHERE kind IN ('quest', 'npc', 'object') AND property = 'zone'
   AND layer = $2 AND (value_json #>> '{}') = $1`, strconv.FormatInt(zoneID, 10), areaFactsCountLayer).
		Scan(&zc.q, &zc.n, &zc.o, &zc.build)
	if err != nil {
		return zoneCountTriple{}, err
	}
	m.zoneCounts[zoneID] = zc
	return zc, nil
}

// queryAreaFacts returns handled=false to leave non-zone / unhandled phrasings
// on their exact pre-existing routing path.
func queryAreaFacts(ctx context.Context, pool *pgxpool.Pool, text string) (*Response, bool, error) {
	q, ok := parseAreaFactsQuery(text)
	if !ok || pool == nil {
		return nil, false, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	poolZones := memoAreaPool(ctx, pool, areaFactsMemo(pool))
	byID := make(map[int64]areaZone, len(poolZones))
	for _, z := range poolZones {
		byID[z.ID] = z
	}

	var questCounts map[int64]int
	ensureQuestCounts := func() (map[int64]int, error) {
		if questCounts != nil {
			return questCounts, nil
		}
		qc, err := pgAreaQuestCounts(ctx, pool)
		if err != nil {
			return nil, err
		}
		questCounts = qc
		return qc, nil
	}

	notFoundResp := func(reason, frag string, zoneID *int64) *Response {
		zero := 0
		view := &ViewPayload{
			Kind: "area", TotalMatch: &zero, Cap: viewCapArea, Alt: "No area match",
			Zone: nil, ZoneCandidates: []ViewZone{}, Filters: &ViewAreaFilters{ZoneID: zoneID},
			ByLevelBand: []ViewAreaBand{}, Suggestions: []ViewAreaSuggestion{},
			Rows: []map[string]any{}, Gaps: []GapEntry{}, Provenance: []string{},
			SourceFragment: &frag,
		}
		normalizeView(view)
		return &Response{Status: "not_found", Intent: "area", Reason: reason, View: view}
	}

	ambiguousResp := func(candIDs []int64) (*Response, error) {
		qc, err := ensureQuestCounts()
		if err != nil {
			return nil, err
		}
		view := &ViewPayload{
			Kind: "area", Cap: viewCapArea, ZoneCandidates: []ViewZone{},
			Filters: &ViewAreaFilters{}, ByLevelBand: []ViewAreaBand{},
			Suggestions: []ViewAreaSuggestion{}, Rows: []map[string]any{},
			Gaps: []GapEntry{}, Provenance: []string{}, Alt: "Ambiguous zone",
		}
		for _, cid := range candIDs {
			if z, ok := byID[cid]; ok && z.ID != 0 {
				cz := areaZoneToView(z)
				cnt := qc[cid]
				cz.QuestCount = &cnt
				view.ZoneCandidates = append(view.ZoneCandidates, cz)
			}
		}
		normalizeView(view)
		return &Response{Status: "ambiguous", Intent: "area", Reason: "area_zone_ambiguous", View: view}, nil
	}

	// Explicit dungeon ID in "what's in dungeon <id>": never guess or fabricate.
	var forcedDungeon *oracle2.DungeonRecord
	if q.mode == "in_dungeon_id" {
		rec, err := oracle2.QueryDungeonRecord(ctx, pool, q.dungeonID)
		if err != nil {
			return nil, true, err
		}
		if rec == nil {
			return notFoundResp("dungeon_not_found", q.frag, nil), true, nil
		}
		forcedDungeon = rec
		q.mode = "in_name"
		q.frag = rec.Name
	}

	var zoneRow areaZone
	hasZone := false
	zoneNote := ""

	switch q.mode {
	case "zone_id", "in_zone_id":
		zid := q.zoneID
		zr, found := byID[zid]
		if !found {
			return notFoundResp("area_zone_not_found", q.frag, &zid), true, nil
		}
		zoneRow, hasZone = zr, true
	case "zone_name":
		key := areaKey(q.frag)
		var candIDs []int64
		for _, z := range poolZones {
			if areaKey(z.Name) == key || areaKey(z.ZoneName) == key {
				candIDs = append(candIDs, z.ID)
			}
		}
		sort.Slice(candIDs, func(i, j int) bool { return candIDs[i] < candIDs[j] })
		if len(candIDs) == 0 {
			if !q.levelRangeQ {
				ds, layers, prov, derr := loadUniqueDungeonStats(ctx, pool, q.frag)
				if derr != nil {
					return nil, true, derr
				}
				if ds != nil {
					return buildDungeonOnlyAreaResponse(ds, layers, prov), true, nil
				}
			}
			return nil, false, nil
		}
		if len(candIDs) > 1 {
			qc, err := ensureQuestCounts()
			if err != nil {
				return nil, true, err
			}
			if chosenID, discardedIDs, ok := disambiguateExactZonesByQuests(candIDs, qc); ok {
				zoneNote = formatDisambiguatedZoneNote(byID[chosenID], qc[chosenID], discardedIDs)
				candIDs = []int64{chosenID}
			}
		}
		if len(candIDs) > 1 {
			resp, err := ambiguousResp(candIDs)
			return resp, true, err
		}
		zoneRow, hasZone = byID[candIDs[0]], true
	case "in_name":
		key := areaKey(q.frag)
		var candIDs []int64
		for _, z := range poolZones {
			if areaKey(z.Name) == key || areaKey(z.ZoneName) == key {
				candIDs = append(candIDs, z.ID)
			}
		}
		exactMatch := len(candIDs) > 0
		if !exactMatch {
			qc, err := ensureQuestCounts()
			if err != nil {
				return nil, true, err
			}
			for _, z := range poolZones {
				if key != "" && strings.Contains(areaKey(z.Name), key) && qc[z.ID] > 0 {
					candIDs = append(candIDs, z.ID)
				}
			}
		}
		sort.Slice(candIDs, func(i, j int) bool { return candIDs[i] < candIDs[j] })
		if len(candIDs) == 0 {
			ds, layers, prov, derr := loadUniqueDungeonStats(ctx, pool, q.frag)
			if derr != nil {
				return nil, true, derr
			}
			if ds != nil {
				return buildDungeonOnlyAreaResponse(ds, layers, prov), true, nil
			}
			return notFoundResp("area_zone_not_found", q.frag, nil), true, nil
		}
		if len(candIDs) > 1 && exactMatch {
			qc, err := ensureQuestCounts()
			if err != nil {
				return nil, true, err
			}
			if chosenID, discardedIDs, ok := disambiguateExactZonesByQuests(candIDs, qc); ok {
				zoneNote = formatDisambiguatedZoneNote(byID[chosenID], qc[chosenID], discardedIDs)
				candIDs = []int64{chosenID}
			}
		}
		if len(candIDs) > 1 {
			resp, err := ambiguousResp(candIDs)
			return resp, true, err
		}
		zoneRow, hasZone = byID[candIDs[0]], true
	}

	filters := &ViewAreaFilters{}
	view := &ViewPayload{
		Kind: "area", ZoneCandidates: []ViewZone{}, Filters: filters,
		ByLevelBand: []ViewAreaBand{}, Suggestions: []ViewAreaSuggestion{},
		Provenance: []string{}, Gaps: []GapEntry{}, Rows: []map[string]any{},
		Cap: viewCapArea, Note: zoneNote,
	}
	srcFrag := q.frag
	view.SourceFragment = &srcFrag

	var layers []LayerRef
	provList := []string{}

	if hasZone {
		zid := zoneRow.ID
		filters.ZoneID = &zid
		zv := areaZoneToView(zoneRow)
		view.Zone = &zv

		zf, zLayers, zProv, err := loadAreaZoneFacts(ctx, pool, zoneRow)
		if err != nil {
			return nil, true, err
		}
		view.ZoneFacts = zf
		layers = appendUniqueLayers(layers, zLayers)
		provList = appendProvLabels(provList, zProv)

		zoneQuests, err := loadAreaQuestsForZone(ctx, pool, zid)
		if err != nil {
			return nil, true, err
		}
		if err := populateAreaFactsQuests(ctx, pool, view, zoneQuests); err != nil {
			return nil, true, err
		}
	}

	if forcedDungeon != nil {
		ds, dLayers, dProv, err := buildDungeonStats(ctx, pool, forcedDungeon)
		if err != nil {
			return nil, true, err
		}
		view.DungeonStats = ds
		layers = appendUniqueLayers(layers, dLayers)
		provList = appendProvLabels(provList, dProv)
	} else if !q.levelRangeQ && q.mode != "zone_id" && q.mode != "in_zone_id" {
		ds, dLayers, dProv, err := loadUniqueDungeonStats(ctx, pool, q.frag)
		if err != nil {
			return nil, true, err
		}
		if ds != nil {
			view.DungeonStats = ds
			layers = appendUniqueLayers(layers, dLayers)
			provList = appendProvLabels(provList, dProv)
		}
	}

	if view.Alt == "" {
		zoneName := q.frag
		if view.Zone != nil && view.Zone.Name != "" {
			zoneName = view.Zone.Name
		}
		view.Alt = "Zone facts and quests for " + zoneName
		if view.DungeonStats != nil && view.Zone == nil {
			view.Alt = "Dungeon stats for " + view.DungeonStats.Name
		}
	}
	normalizeView(view)

	layers = appendUniqueLayers(layers, layerRefsFromAreaLabels(view.Provenance))
	provList = appendProvLabels(provList, view.Provenance)
	return &Response{
		Status: "answered", Intent: "area", View: view,
		Layers: layers, Provenance: provList, Build: areaFactBuildFromLayers(layers),
	}, true, nil
}

func areaFactBuildFromLayers(layers []LayerRef) string {
	for _, l := range layers {
		if (l.Layer == "client" || l.Layer == "oracle:zone_levels") && l.Build != "" {
			return l.Build
		}
	}
	for _, l := range layers {
		if l.Build != "" {
			return l.Build
		}
	}
	return ""
}

func buildDungeonOnlyAreaResponse(ds *ViewAreaDungeonStats, dLayers []LayerRef, dProv []string) *Response {
	zero := 0
	view := &ViewPayload{
		Kind: "area", TotalMatch: &zero, Cap: viewCapArea,
		Zone: nil, ZoneCandidates: []ViewZone{}, Filters: &ViewAreaFilters{},
		ByLevelBand: []ViewAreaBand{}, Suggestions: []ViewAreaSuggestion{},
		Rows: []map[string]any{}, Provenance: append([]string(nil), dProv...),
		Alt: ds.Name + " dungeon stats", DungeonStats: ds,
		Gaps: []GapEntry{},
	}
	normalizeView(view)
	return &Response{
		Status: "answered", Intent: "area", View: view,
		Layers: append([]LayerRef(nil), dLayers...), Provenance: append([]string(nil), dProv...),
		Build: areaFactBuildFromLayers(dLayers),
	}
}

// pgAreaQuestCounts returns world:questie quest counts per zone id in one
// grouped read used only for duplicate-zone disambiguation.
func pgAreaQuestCounts(ctx context.Context, pool *pgxpool.Pool) (map[int64]int, error) {
	out := map[int64]int{}
	rows, err := pool.Query(ctx, `
SELECT (value_json #>> '{}') AS zid, count(*)::bigint
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = 'zone' AND layer = $1
 GROUP BY 1`, areaFactsCountLayer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var zid string
		var n int64
		if err := rows.Scan(&zid, &n); err != nil {
			return nil, err
		}
		if id, err := strconv.ParseInt(strings.TrimSpace(zid), 10, 64); err == nil {
			out[id] = int(n)
		}
	}
	return out, rows.Err()
}

// loadAreaQuestsForZone fetches only quests whose winning `zone` row equals
// zoneID, then applies loadAreaQuests' exact fold rules (world:questie title).
func loadAreaQuestsForZone(ctx context.Context, pool *pgxpool.Pool, zoneID int64) ([]areaQuestRow, error) {
	zoneStr := strconv.FormatInt(zoneID, 10)
	idRows, err := pool.Query(ctx, `
SELECT entity_id
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = 'zone' AND (value_json #>> '{}') = $1`, zoneStr)
	if err != nil {
		return nil, err
	}
	var ids []string
	for idRows.Next() {
		var eid string
		if err := idRows.Scan(&eid); err != nil {
			idRows.Close()
			return nil, err
		}
		ids = append(ids, eid)
	}
	if err := idRows.Err(); err != nil {
		idRows.Close()
		return nil, err
	}
	idRows.Close()
	if len(ids) == 0 {
		return nil, nil
	}

	rows, err := pool.Query(ctx, `
SELECT entity_id, property, value_json::text, COALESCE(layer, ''), COALESCE(target_build, '')
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND entity_id = ANY($1)
   AND property IN ('title', 'zone', 'level', 'objective_text', 'givers')`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[int64]*areaQuestRow{}
	for rows.Next() {
		var eid, prop, val, layer, build string
		if err := rows.Scan(&eid, &prop, &val, &layer, &build); err != nil {
			continue
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		r := byID[id]
		if r == nil {
			r = &areaQuestRow{id: id}
			byID[id] = r
		}
		switch prop {
		case "title":
			if layer == areaFactsCountLayer {
				r.title = jsonScalarString(val)
				r.layer = layer
				r.build = build
			}
		case "zone":
			if n, ok := jsonScalarInt(val); ok {
				r.zone = n
				r.hasZone = true
			}
		case "level":
			if lv, err := strconv.Atoi(strings.TrimSpace(jsonScalarString(val))); err == nil {
				r.level = lv
				r.hasLevel = true
			} else if f, err := strconv.ParseFloat(strings.TrimSpace(jsonScalarString(val)), 64); err == nil {
				r.level = int(f)
				r.hasLevel = true
			}
		case "objective_text":
			r.objText = jsonScalarString(val)
		case "givers":
			for _, ref := range parseLocateRefs(val) {
				if ref.Kind == "npc" && ref.ID != 0 {
					r.giverNPCs = append(r.giverNPCs, ref.ID)
				}
			}
			sort.Slice(r.giverNPCs, func(i, j int) bool { return r.giverNPCs[i] < r.giverNPCs[j] })
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []areaQuestRow
	for _, r := range byID {
		if r.title == "" || !r.hasZone || r.zone != zoneID {
			continue
		}
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].level != out[j].level {
			return out[i].level < out[j].level
		}
		return out[i].id < out[j].id
	})
	return out, nil
}

func loadAreaNPCNamesForIDs(ctx context.Context, pool *pgxpool.Pool, npcIDs []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(npcIDs) == 0 {
		return out, nil
	}
	idStrs := make([]string, 0, len(npcIDs))
	seen := map[int64]bool{}
	for _, id := range npcIDs {
		if id > 0 && !seen[id] {
			seen[id] = true
			idStrs = append(idStrs, strconv.FormatInt(id, 10))
		}
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}'
  FROM public.v_field_provenance
 WHERE kind = 'npc' AND property = 'name' AND layer = $1
   AND entity_id = ANY($2)`, areaFactsCountLayer, idStrs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var eid, name string
		if err := rows.Scan(&eid, &name); err != nil {
			return nil, err
		}
		if id, err := strconv.ParseInt(eid, 10, 64); err == nil {
			out[id] = name
		}
	}
	return out, rows.Err()
}

// populateAreaFactsQuests fills Rows, ByLevelBand, TotalMatch, Truncated, Gaps
// and Provenance in the exact shape/order of queryAreaText for a zone's quests.
func populateAreaFactsQuests(ctx context.Context, pool *pgxpool.Pool, view *ViewPayload, quests []areaQuestRow) error {
	matched := make([]areaQuestRow, 0, len(quests))
	for _, q := range quests {
		if q.hasZone && view.Filters != nil && view.Filters.ZoneID != nil && q.zone == *view.Filters.ZoneID {
			matched = append(matched, q)
		}
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].level != matched[j].level {
			return matched[i].level < matched[j].level
		}
		return matched[i].id < matched[j].id
	})
	total := len(matched)
	view.TotalMatch = &total

	bands := map[[2]int64]int{}
	for _, q := range matched {
		if !q.hasLevel {
			continue
		}
		start := ((int64(q.level)-1)/5)*5 + 1
		bands[[2]int64{start, start + 4}]++
	}
	var bkeys [][2]int64
	for k := range bands {
		bkeys = append(bkeys, k)
	}
	sort.Slice(bkeys, func(i, j int) bool {
		if bkeys[i][0] != bkeys[j][0] {
			return bkeys[i][0] < bkeys[j][0]
		}
		return bkeys[i][1] < bkeys[j][1]
	})
	for _, k := range bkeys {
		view.ByLevelBand = append(view.ByLevelBand, ViewAreaBand{Min: k[0], Max: k[1], Count: bands[k]})
	}

	shown := matched
	if len(shown) > viewCapArea {
		shown = shown[:viewCapArea]
	}
	var giverIDs []int64
	for _, q := range shown {
		giverIDs = append(giverIDs, q.giverNPCs...)
	}
	npcNames, err := loadAreaNPCNamesForIDs(ctx, pool, giverIDs)
	if err != nil {
		npcNames = map[int64]string{}
	}
	objMissing, giverMissing := 0, 0
	for _, q := range matched {
		if strings.TrimSpace(q.objText) == "" {
			objMissing++
		}
		if len(q.giverNPCs) == 0 {
			giverMissing++
		}
	}
	provSet := map[string]bool{}
	for _, q := range shown {
		var giver any
		ids := make([]int64, 0, len(q.giverNPCs))
		ids = append(ids, q.giverNPCs...)
		if len(ids) > 0 {
			gm := map[string]any{"id": ids[0], "name": nil}
			if n, ok := npcNames[ids[0]]; ok {
				gm["name"] = n
			}
			giver = gm
		}
		var obj any
		if strings.TrimSpace(q.objText) != "" {
			obj = q.objText
		}
		src := q.layer
		if src == "" {
			src = areaFactsCountLayer
		}
		var build any
		if q.build != "" {
			build = q.build
		}
		prov := map[string]any{"source": src, "target_build": build}
		if q.build != "" {
			provSet[fmt.Sprintf("%s (%s)", src, q.build)] = true
		} else {
			provSet[src] = true
		}
		view.Rows = append(view.Rows, map[string]any{
			"id": q.id, "title": q.title,
			"level": levelValue(q.level, q.hasLevel),
			"side":  nil, "giver": giver, "giver_ids": ids,
			"objective_text": obj, "has_objective_text": strings.TrimSpace(q.objText) != "",
			"provenance": prov,
		})
	}
	view.Truncated = total > len(view.Rows)
	for s := range provSet {
		view.Provenance = append(view.Provenance, s)
	}
	sort.Strings(view.Provenance)
	if objMissing > 0 {
		view.Gaps = append(view.Gaps, GapEntry{Code: "objective_text_missing", Count: intPtr(objMissing)})
	}
	if giverMissing > 0 {
		view.Gaps = append(view.Gaps, GapEntry{Code: "giver_not_recorded", Count: intPtr(giverMissing)})
	}
	if total > 0 {
		view.Gaps = append(view.Gaps, GapEntry{Code: "side_not_recorded", Count: intPtr(total)})
	}
	return nil
}

func loadAreaZoneFacts(ctx context.Context, pool *pgxpool.Pool, zone areaZone) (*ViewAreaZoneFacts, []LayerRef, []string, error) {
	rows, err := queryFieldRows(ctx, pool, "zone", strconv.FormatInt(zone.ID, 10), "name", "level_range")
	if err != nil {
		return nil, nil, nil, err
	}
	zf := &ViewAreaZoneFacts{
		ZoneID: zone.ID, Name: zone.Name,
		QuestCountLayer: areaFactsCountLayer, NPCCountLayer: areaFactsCountLayer, ObjectCountLayer: areaFactsCountLayer,
		Provenance: []string{},
	}
	var layers []LayerRef
	prov := []string{}
	for _, f := range rows {
		switch f.Property {
		case "name":
			if s := jsonScalarString(f.ValueJSON); s != "" {
				zf.Name = s
			}
			layers, prov = appendLayerOnce(layers, prov, f.Layer, f.Build, f.Source)
		case "level_range":
			lr := areaFactLevelRangeMap(f.ValueJSON, "oracle:zone_levels")
			if lr != nil {
				zf.LevelRange = lr
				zf.LevelMin = areaFactInt64Ptr(lr["min"])
				zf.LevelMax = areaFactInt64Ptr(lr["max"])
				if s, ok := lr["label"].(string); ok {
					zf.LevelLabel = s
				}
				if s, ok := lr["layer"].(string); ok {
					zf.LevelLayer = s
				}
			}
			layers, prov = appendLayerOnce(layers, prov, "oracle:zone_levels", f.Build, f.Source)
		}
	}

	zc, err := memoZoneCounts(ctx, pool, zone.ID)
	if err != nil {
		return nil, nil, nil, err
	}
	zf.QuestCount, zf.NPCCount, zf.ObjectCount = zc.q, zc.n, zc.o
	layers, prov = appendLayerOnce(layers, prov, areaFactsCountLayer, zc.build, "")

	zf.Provenance = append([]string(nil), prov...)
	return zf, layers, prov, nil
}

type areaLootRawEntry struct {
	SourceKind string          `json:"source_kind"`
	SourceID   json.RawMessage `json:"source_id"`
}

func areaLootSourceIDInt(raw json.RawMessage) (int64, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return 0, false
	}
	var n int64
	if err := json.Unmarshal(trimmed, &n); err == nil {
		return n, true
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		v, perr := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return v, perr == nil
	}
	return 0, false
}

func parseAreaLootEntries(valueJSON string) []areaLootRawEntry {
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
	out := make([]areaLootRawEntry, 0, len(raws))
	for _, r := range raws {
		var e areaLootRawEntry
		if err := json.Unmarshal(r, &e); err == nil {
			out = append(out, e)
		}
	}
	return out
}

// loadDungeonLootCounts mirrors SectionItemSourceRows + sectionLootFromStatements:
// lootSourcesTotal is the matched (item, boss-entry) source row count (before
// the 30-row display cap); lootItemCount is distinct item IDs, never conflated.
func loadDungeonLootCounts(ctx context.Context, pool *pgxpool.Pool, rec *oracle2.DungeonRecord) (int, int, []LayerRef, []string, error) {
	m := areaFactsMemo(pool)
	m.mu.Lock()
	defer m.mu.Unlock()
	if lp, ok := m.lootCounts[rec.ID]; ok {
		return lp.total, lp.items, append([]LayerRef(nil), lp.layers...), append([]string(nil), lp.prov...), nil
	}
	total, items, layers, prov, err := queryDungeonLootCounts(ctx, pool, rec)
	if err != nil {
		return 0, 0, nil, nil, err
	}
	m.lootCounts[rec.ID] = lootCountPair{total: total, items: items, layers: append([]LayerRef(nil), layers...), prov: append([]string(nil), prov...)}
	return total, items, layers, prov, nil
}

func queryDungeonLootCounts(ctx context.Context, pool *pgxpool.Pool, rec *oracle2.DungeonRecord) (int, int, []LayerRef, []string, error) {
	seenBoss := map[int64]bool{}
	for _, f := range rec.Fields {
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
		}
		for _, e := range encs {
			if e.BossNPC != nil && e.BossNPC.ID > 0 {
				seenBoss[e.BossNPC.ID] = true
			}
		}
	}
	layers := []LayerRef{}
	prov := []string{}
	if len(seenBoss) == 0 {
		return 0, 0, layers, prov, nil
	}
	bossIDsList := make([]string, 0, len(seenBoss))
	for id := range seenBoss {
		bossIDsList = append(bossIDsList, strconv.FormatInt(id, 10))
	}
	sort.Strings(bossIDsList)

	rows, err := pool.Query(ctx, `
SELECT s.entity_id, s.value_json::text, s.layer, COALESCE(s.target_build, '')
  FROM public.statements s
 WHERE s.kind = 'item_source'
   AND s.property IN ('designed', 'recorded', 'chance')
   AND (
        (jsonb_typeof(s.value_json) = 'array' AND EXISTS (
            SELECT 1 FROM jsonb_array_elements(s.value_json) e
            WHERE e->>'source_kind' = 'npc' AND e->>'source_id' = ANY($1::text[])
        ))
        OR
        (jsonb_typeof(s.value_json) = 'object' AND s.value_json->>'source_kind' = 'npc'
         AND s.value_json->>'source_id' = ANY($1::text[]))
   )`, bossIDsList)
	if err != nil {
		return 0, 0, nil, nil, err
	}
	defer rows.Close()
	total := 0
	itemSet := map[int64]bool{}
	for rows.Next() {
		var eid, val, layer, build string
		if err := rows.Scan(&eid, &val, &layer, &build); err != nil {
			return 0, 0, nil, nil, err
		}
		itemID, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		for _, e := range parseAreaLootEntries(val) {
			if e.SourceKind != "npc" {
				continue
			}
			sid, ok := areaLootSourceIDInt(e.SourceID)
			if !ok || !seenBoss[sid] {
				continue
			}
			total++
			itemSet[itemID] = true
			layers, prov = appendLayerOnce(layers, prov, layer, build, "")
		}
	}
	if err := rows.Err(); err != nil {
		return 0, 0, nil, nil, err
	}
	return total, len(itemSet), layers, prov, nil
}

func buildDungeonStats(ctx context.Context, pool *pgxpool.Pool, rec *oracle2.DungeonRecord) (*ViewAreaDungeonStats, []LayerRef, []string, error) {
	lootTotal, lootItemCount, lootLayers, lootProv, err := loadDungeonLootCounts(ctx, pool, rec)
	if err != nil {
		return nil, nil, nil, err
	}
	ds := &ViewAreaDungeonStats{
		DungeonID:          rec.ID,
		Name:               rec.Name,
		InstanceType:       rec.InstanceType,
		EncounterCount:     rec.EncounterCount,
		MinLevel:           rec.MinLevel,
		MaxLevelSuggestion: rec.MaxLevelSuggestion,
		MaxPlayers:         rec.MaxPlayers,
		LootSourcesTotal:   lootTotal,
		LootItemCount:      lootItemCount,
		Gaps:               []string{},
		Provenance:         []string{},
	}
	if rec.Entrance != nil {
		ds.Entrance = &ViewAreaDungeonEntrance{UIMap: rec.Entrance.UIMap, X: rec.Entrance.X, Y: rec.Entrance.Y}
	}
	if zoneNotRecorded(rec) {
		ds.Gaps = append(ds.Gaps, "zone_not_recorded")
	}
	layers, prov := layerRefsForProps(rec, "name", "encounter_count", "min_level", "max_level_suggestion", "max_players", "entrance")
	layers = appendUniqueLayers(layers, lootLayers)
	prov = appendProvLabels(prov, lootProv)
	ds.Provenance = prov
	return ds, layers, prov, nil
}

func loadUniqueDungeonStats(ctx context.Context, pool *pgxpool.Pool, frag string) (*ViewAreaDungeonStats, []LayerRef, []string, error) {
	matches, err := oracle2.QueryDungeonsMatching(ctx, pool, frag)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(matches) != 1 {
		return nil, nil, nil, nil
	}
	rec, err := oracle2.QueryDungeonRecord(ctx, pool, matches[0].ID)
	if err != nil {
		return nil, nil, nil, err
	}
	if rec == nil {
		return nil, nil, nil, nil
	}
	return buildDungeonStats(ctx, pool, rec)
}

func areaFactsHeadline(resp Response) (string, string) {
	v := resp.View
	if v == nil {
		return "Area facts", resp.Reason
	}
	zf := v.ZoneFacts
	ds := v.DungeonStats
	var main, body string
	if ds != nil {
		entTxt := "entrance not recorded"
		if ds.Entrance != nil {
			entTxt = fmt.Sprintf("entrance (%s, %s; ui_map %d)", fmtCoord(ds.Entrance.X), fmtCoord(ds.Entrance.Y), ds.Entrance.UIMap)
		}
		maxP := areaFactIntStr(ds.MaxPlayers)
		playersLabel := maxP + " players"
		main = fmt.Sprintf("%s: %d encounters, levels %s, %s, %s, %d loot sources",
			ds.Name, ds.EncounterCount, areaFactLevelSpan(ds.MinLevel, ds.MaxLevelSuggestion),
			playersLabel, entTxt, ds.LootSourcesTotal)
		body = fmt.Sprintf("Dungeon %s (id %d; /dungeons/%d labels): encounter_count %d, min_level %s, max_level_suggestion %s, max_players %s, entrance %s, loot_sources_total %d (%d distinct items).",
			ds.Name, ds.DungeonID, ds.DungeonID, ds.EncounterCount,
			areaFactIntStr(ds.MinLevel), areaFactIntStr(ds.MaxLevelSuggestion), maxP, entTxt, ds.LootSourcesTotal, ds.LootItemCount)
		if len(ds.Gaps) > 0 {
			body += " Dungeon gaps: " + strings.Join(ds.Gaps, ", ") + "."
		}
		if len(ds.Provenance) > 0 {
			body += " Layers: " + strings.Join(ds.Provenance, ", ") + "."
		}
	}

	if zf != nil {
		lvlSpan := areaFactLevelSpan(zf.LevelMin, zf.LevelMax)
		lvlLabel := zf.LevelLabel
		if lvlLabel == "" {
			lvlLabel = "not recorded"
		}
		zMain := fmt.Sprintf("%s (zone %d): levels %s (%s), %d quests, %d NPCs, %d objects",
			zf.Name, zf.ZoneID, lvlSpan, lvlLabel, zf.QuestCount, zf.NPCCount, zf.ObjectCount)
		if main == "" {
			main = zMain
		} else {
			main += fmt.Sprintf(" · %s", zMain)
		}
		zPart := fmt.Sprintf("Zone %s (id %d): level range %s (label %s, layer %s); counts from %s: %d quests, %d NPCs, %d objects.",
			zf.Name, zf.ZoneID, lvlSpan, lvlLabel, zf.LevelLayer, areaFactsCountLayer, zf.QuestCount, zf.NPCCount, zf.ObjectCount)
		if body == "" {
			body = zPart
		} else {
			body += " " + zPart
		}
	}

	if body == "" {
		body = "Zone or dungeon facts from held layers."
	}
	total := 0
	if v.TotalMatch != nil {
		total = *v.TotalMatch
	}
	body += fmt.Sprintf(" Quests in area: %d.", total)
	if len(v.Rows) > 0 {
		titles := make([]string, 0, 5)
		for i, r := range v.Rows {
			if i >= 5 {
				break
			}
			if t, ok := r["title"].(string); ok && t != "" {
				titles = append(titles, t)
			}
		}
		if len(titles) > 0 {
			body += " First: " + strings.Join(titles, "; ") + "."
		}
	}
	if v.Truncated {
		body += fmt.Sprintf(" Showing first %d of %d.", len(v.Rows), total)
	}
	if v.Note != "" {
		body += " " + v.Note + "."
	}
	body += gapNote(v)
	return main, body
}
