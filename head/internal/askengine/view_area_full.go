package askengine

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

type areaQuestRow struct {
	id        int64
	title     string
	level     int
	hasLevel  bool
	objText   string
	giverNPCs []int64
	layer     string
	build     string
	zone      int64
	hasZone   bool
}

// loadAreaQuests reads the five world:questie quest properties in one flat
// scan of v_field_provenance (the view computes window functions over all
// statements, so one scan beats repeated joins).
func loadAreaQuests(ctx context.Context, pool *pgxpool.Pool) ([]areaQuestRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, property, value_json::text, COALESCE(layer, ''), COALESCE(target_build, '')
  FROM public.v_field_provenance
 WHERE kind = 'quest'
   AND property IN ('title', 'zone', 'level', 'objective_text', 'givers')`)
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
			if layer == "world:questie" {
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
	out := make([]areaQuestRow, 0, len(byID))
	ids := make([]int64, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	for _, id := range ids {
		r := byID[id]
		if r.title == "" {
			continue
		}
		out = append(out, *r)
	}
	return out, nil
}

// queryAreaText answers an area quest/level query from the PG statement model.
func queryAreaText(ctx context.Context, pool *pgxpool.Pool, text string) (*Response, error) {
	if resp, handled, err := queryAreaFacts(ctx, pool, text); handled {
		return resp, err
	}
	spec, ok := parseAreaSpec(text)
	if !ok {
		if req, rok := parseAreaRequest(text); rok {
			z := &areaSpec{zoneRaw: strings.TrimSpace(req.ZoneQuery)}
			if req.ExactLvl != nil {
				n := *req.ExactLvl
				lo, hi := n-2, n+2
				z.lo, z.hi = &lo, &hi
				z.exact = &n
			} else {
				z.lo, z.hi = req.LevelMin, req.LevelMax
			}
			if z.exact != nil {
				if *z.exact < 1 || *z.exact > 60 {
					z.levelErr = "area_level_out_of_range"
				}
			} else if z.lo != nil && (*z.lo < 1 || *z.lo > 60 || z.hi != nil && (*z.hi < 1 || *z.hi > 60)) {
				z.levelErr = "area_level_out_of_range"
			}
			spec = z
			ok = true
		}
	}
	if !ok {
		return nil, nil
	}
	if spec.levelErr != "" {
		return &Response{Status: "clarify", Intent: "area", Reason: spec.levelErr}, nil
	}

	filters := &ViewAreaFilters{LevelMin: int64PtrOf(spec.lo), LevelMax: int64PtrOf(spec.hi)}
	view := &ViewPayload{
		Kind: "area", ZoneCandidates: []ViewZone{}, Filters: filters,
		ByLevelBand: []ViewAreaBand{}, Suggestions: []ViewAreaSuggestion{},
		Provenance: []string{}, Gaps: []GapEntry{}, Rows: []map[string]any{},
		Alt: "", Cap: viewCapArea,
	}
	srcFrag := spec.zoneRaw
	view.SourceFragment = &srcFrag

	finish := func(status, reason string) *Response {
		if view.TotalMatch != nil {
			view.Truncated = *view.TotalMatch > len(view.Rows)
		}
		if view.Alt == "" {
			zoneName := srcFrag
			if view.Zone != nil && view.Zone.Name != "" {
				zoneName = view.Zone.Name
			}
			if zoneName == "" {
				zoneName = "this area"
			}
			alt := "Quests in " + zoneName
			if view.TotalMatch != nil {
				alt = fmt.Sprintf("%d quests in %s", *view.TotalMatch, zoneName)
			}
			if len(alt) > 240 {
				alt = alt[:240]
			}
			view.Alt = alt
		}
		normalizeView(view)
		return &Response{Status: status, Intent: "area", Reason: reason, View: view}
	}

	poolZones := loadAreaPool(ctx, pool)
	byID := make(map[int64]areaZone, len(poolZones))
	for _, z := range poolZones {
		byID[z.ID] = z
	}
	quests, err := loadAreaQuests(ctx, pool)
	if err != nil {
		return &Response{Status: "error", Intent: "area", Reason: err.Error()}, nil
	}
	questCounts := map[int64]int{}
	bandCounts := map[int64]int{}
	for _, q := range quests {
		if !q.hasZone {
			continue
		}
		questCounts[q.zone]++
		if spec.lo != nil && spec.hi != nil {
			if q.hasLevel && q.level >= *spec.lo && q.level <= *spec.hi {
				bandCounts[q.zone]++
			}
		} else {
			bandCounts[q.zone]++
		}
	}

	zoneRow, hasZone := areaZone{}, false
	var candIDs []int64
	if spec.zoneID != nil {
		zoneRow = byID[*spec.zoneID]
		hasZone = zoneRow.ID != 0
		zid := *spec.zoneID
		view.Filters.ZoneID = &zid
		if !hasZone {
			zero := 0
			view.TotalMatch = &zero
			return finish("not_found", "area_zone_not_found"), nil
		}
	} else {
		key := areaKey(spec.zoneRaw)
		for _, z := range poolZones {
			if areaKey(z.Name) == key || areaKey(z.ZoneName) == key {
				candIDs = append(candIDs, z.ID)
			}
		}
		exactMatch := len(candIDs) > 0
		if !exactMatch {
			for _, z := range poolZones {
				if key != "" && strings.Contains(areaKey(z.Name), key) && questCounts[z.ID] > 0 {
					candIDs = append(candIDs, z.ID)
				}
			}
		}
		sort.Slice(candIDs, func(i, j int) bool { return candIDs[i] < candIDs[j] })
		if len(candIDs) == 0 {
			zero := 0
			view.TotalMatch = &zero
			return finish("not_found", "area_zone_not_found"), nil
		}
		if len(candIDs) > 1 && exactMatch {
			if chosenID, discardedIDs, ok := disambiguateExactZonesByQuests(candIDs, questCounts); ok {
				candIDs = []int64{chosenID}
				view.Note = formatDisambiguatedZoneNote(byID[chosenID], questCounts[chosenID], discardedIDs)
			}
		}
		if len(candIDs) > 1 {
			for _, cid := range candIDs {
				z := byID[cid]
				if z.ID == 0 {
					continue
				}
				cz := areaZoneToView(z)
				qc := questCounts[cid]
				cz.QuestCount = &qc
				view.ZoneCandidates = append(view.ZoneCandidates, cz)
			}
			return finish("ambiguous", "area_zone_ambiguous"), nil
		}
		zoneRow = byID[candIDs[0]]
		hasZone = true
	}
	if !hasZone {
		zero := 0
		view.TotalMatch = &zero
		return finish("not_found", "area_zone_not_found"), nil
	}

	zoneID := zoneRow.ID
	zid := zoneID
	view.Filters.ZoneID = &zid
	zv := areaZoneToView(zoneRow)
	view.Zone = &zv

	var matched []areaQuestRow
	for _, q := range quests {
		if !q.hasZone || q.zone != zoneID {
			continue
		}
		if spec.lo != nil && spec.hi != nil {
			if !q.hasLevel || q.level < *spec.lo || q.level > *spec.hi {
				continue
			}
		}
		matched = append(matched, q)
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
		key := [2]int64{start, start + 4}
		bands[key]++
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

	npcNames := map[int64]string{}
	giverIDs := make([]int64, 0, len(matched))
	for _, q := range matched {
		if len(q.giverNPCs) > 0 {
			giverIDs = append(giverIDs, q.giverNPCs[0])
		}
	}
	if names, err := pgWorldNPCNamesByIDs(ctx, pool, giverIDs); err == nil {
		for _, n := range names {
			npcNames[n.ID] = n.Name
		}
	}

	shown := matched
	if len(shown) > viewCapArea {
		shown = shown[:viewCapArea]
	}
	provSet := map[string]bool{}
	objMissing, giverMissing := 0, 0
	for _, q := range matched {
		if strings.TrimSpace(q.objText) == "" {
			objMissing++
		}
		if len(q.giverNPCs) == 0 {
			giverMissing++
		}
	}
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
			src = "world:questie"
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
	provList := make([]string, 0, len(provSet))
	for s := range provSet {
		provList = append(provList, s)
	}
	sort.Strings(provList)
	view.Provenance = provList

	gaps := []GapEntry{}
	if objMissing > 0 {
		gaps = append(gaps, GapEntry{Code: "objective_text_missing", Count: intPtr(objMissing)})
	}
	if giverMissing > 0 {
		gaps = append(gaps, GapEntry{Code: "giver_not_recorded", Count: intPtr(giverMissing)})
	}
	if total > 0 {
		gaps = append(gaps, GapEntry{Code: "side_not_recorded", Count: intPtr(total)})
	}
	view.Gaps = gaps

	if total == 0 {
		type cand struct {
			id    int64
			name  string
			count int
		}
		var ranked []cand
		for zid2, n := range bandCounts {
			z, ok := byID[zid2]
			if !ok || zid2 == zoneID || n <= 0 || z.Parent != 0 || z.Continent != zoneRow.Continent {
				continue
			}
			ranked = append(ranked, cand{id: zid2, name: z.Name, count: n})
		}
		sort.Slice(ranked, func(i, j int) bool {
			if ranked[i].count != ranked[j].count {
				return ranked[i].count > ranked[j].count
			}
			return ranked[i].id < ranked[j].id
		})
		for i := 0; i < len(ranked) && i < 2; i++ {
			view.Suggestions = append(view.Suggestions, ViewAreaSuggestion{
				ZoneID: ranked[i].id, Name: ranked[i].name, CountInBand: ranked[i].count,
			})
		}
		return finish("not_found", "area_no_matches"), nil
	}
	return finish("answered", ""), nil
}

func levelValue(level int, has bool) any {
	if !has {
		return nil
	}
	return level
}

func int64PtrOf(p *int) *int64 {
	if p == nil {
		return nil
	}
	v := int64(*p)
	return &v
}

func areaZoneToView(z areaZone) ViewZone {
	return ViewZone{
		ID:               z.ID,
		Name:             z.Name,
		ContinentID:      int64Ptr(z.Continent),
		ParentAreaID:     int64Ptr(z.Parent),
		FactionGroupMask: int64Ptr(z.FactionGroupMask),
	}
}

// disambiguateExactZonesByQuests implements D1: when an exact zone-name match
// yields multiple candidates, resolve to the sole candidate with questCounts > 0.
// If zero or multiple candidates have quests, return ok=false so the caller
// preserves the honest ambiguous response.
func disambiguateExactZonesByQuests(candIDs []int64, questCounts map[int64]int) (chosenID int64, discardedIDs []int64, ok bool) {
	if len(candIDs) <= 1 {
		return 0, nil, false
	}
	var questBearing []int64
	var zeroQuest []int64
	seen := make(map[int64]bool, len(candIDs))
	for _, cid := range candIDs {
		if seen[cid] {
			continue
		}
		seen[cid] = true
		if questCounts[cid] > 0 {
			questBearing = append(questBearing, cid)
		} else {
			zeroQuest = append(zeroQuest, cid)
		}
	}
	if len(questBearing) != 1 {
		return 0, nil, false
	}
	sort.Slice(zeroQuest, func(i, j int) bool { return zeroQuest[i] < zeroQuest[j] })
	return questBearing[0], zeroQuest, true
}

func formatDisambiguatedZoneNote(chosen areaZone, chosenQuests int, discardedIDs []int64) string {
	ids := make([]string, 0, len(discardedIDs))
	for _, id := range discardedIDs {
		ids = append(ids, strconv.FormatInt(id, 10))
	}
	noun := "zone"
	if len(ids) > 1 {
		noun = "zones"
	}
	name := chosen.Name
	if name == "" {
		name = fmt.Sprintf("zone %d", chosen.ID)
	}
	return fmt.Sprintf("Resolved exact zone name to zone %d (%s, %d quests); excluded zero-quest duplicate %s %s (0 quests)",
		chosen.ID, name, chosenQuests, noun, strings.Join(ids, ", "))
}
