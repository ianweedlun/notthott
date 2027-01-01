package askengine

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// handleExpandTrainersInPlace answers the `trainers in <place>` / bare `trainers`
// listing intent. Rows come from slice 1's fixed export reader
// (oracle2.QueryTrainersInPlaceExport over the pinned export's npcs.subname),
// PG zone resolution uses the trainer/area semantics, and zone names use the
// narrow memoized QueryZoneNamesFor lookup — never a per-request zn join.
func handleExpandTrainersInPlace(ctx context.Context, store Store, placeRaw string) Response {
	const intent = intentTrainersInPlace
	place := strings.TrimSpace(cleanExTarget(placeRaw))
	pool := expandPGPool(store)
	if pool == nil {
		return Response{Status: "not_found", Intent: intent, Reason: "zone_not_found", Fields: map[string]any{"label_basis": "npc.subname"}}
	}

	zoneFilter := ""
	var zHit *expandZoneHit
	discarded := []int64(nil)
	zls := newLayerSet()
	if place != "" {
		hits, disc, z, err := resolveTrainersInPlaceZone(ctx, pool, place)
		discarded = disc
		if z != nil {
			zls = z
		}
		if err != nil {
			return Response{Status: "error", Intent: intent, Reason: "zone_query_failed", Provenance: zls.provenance(), Layers: zls.refs()}
		}
		if len(hits) == 0 {
			return Response{Status: "not_found", Intent: intent, Reason: "zone_not_found", Provenance: zls.provenance(), Layers: zls.refs()}
		}
		if len(hits) > 1 {
			cands := make([]Candidate, 0, len(hits))
			for _, zh := range hits {
				cands = append(cands, Candidate{Kind: "zone", ID: zh.ID, Name: zh.Name, Href: kindHref("zone", zh.ID)})
			}
			return Response{Status: "ambiguous", Intent: intent, Reason: "zone_ambiguous", Candidates: cands, Provenance: zls.provenance(), Layers: zls.refs()}
		}
		zv := hits[0]
		zHit = &zv
		zoneFilter = strconv.FormatInt(zv.ID, 10)
	}

	idx, err := oracle2.QueryTrainersInPlaceExportWithPool(pool, 1, expandRowCap, oracle2.TrainerInPlaceFilters{Zone: zoneFilter})
	if err != nil {
		return Response{Status: "error", Intent: intent, Reason: "label_query_failed", Provenance: zls.provenance(), Layers: zls.refs()}
	}
	pg, err := oracle2.QueryTrainersInPlacePG(ctx, pool)
	if err != nil {
		return Response{Status: "error", Intent: intent, Reason: "label_query_failed", Provenance: zls.provenance(), Layers: zls.refs()}
	}
	zoneIDs := make([]int64, 0, len(idx.Rows))
	for _, r := range idx.Rows {
		if r.ZoneID != nil {
			zoneIDs = append(zoneIDs, *r.ZoneID)
		}
	}
	zoneNames, err := oracle2.QueryZoneNamesFor(ctx, pool, zoneIDs)
	if err != nil {
		return Response{Status: "error", Intent: intent, Reason: "label_query_failed", Provenance: zls.provenance(), Layers: zls.refs()}
	}
	div := oracle2.TrainersInPlaceDivergenceFromIndex(idx, pg)
	return buildTrainersInPlaceResponse(idx, pg, zoneNames, div, zHit, discarded, zls)
}

// resolveTrainersInPlaceZone mirrors resolveTrainerZoneHits (explicit id ->
// exact name/zone_name -> containment filtered by held quests -> sole
// quest-bearing duplicate) and additionally returns the discarded duplicate
// or non-quest-bearing candidate zone IDs so the answer can disclose them.
func resolveTrainersInPlaceZone(ctx context.Context, pool *pgxpool.Pool, zoneRaw string) ([]expandZoneHit, []int64, *layerSet, error) {
	zoneQ := strings.TrimSpace(cleanExTarget(zoneRaw))
	if m := expandZoneIDTargetRe.FindStringSubmatch(zoneQ); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			hits, zls, err := pgExpandResolveZones(ctx, pool, &id, "")
			return hits, nil, zls, err
		}
	}

	// One zone-name candidate scan covers both exact and containment matches
	// (containment is a superset; exact rows carry the exact name/zone_name row
	// under the same DISTINCT ON entity_id preference as pgExpandResolveZones).
	allHits, zls, err := inPlaceZoneCandidateHits(ctx, pool, zoneQ)
	if err != nil || pool == nil || len(allHits) == 0 {
		return allHits, nil, zls, err
	}
	zoneQLower := strings.ToLower(zoneQ)
	exactHits := make([]expandZoneHit, 0, 2)
	for _, h := range allHits {
		if strings.ToLower(h.Name) == zoneQLower {
			exactHits = append(exactHits, h)
		}
	}
	exact := len(exactHits) > 0
	hits := exactHits
	if exact && len(hits) == 1 {
		return hits, nil, zls, nil
	}
	if !exact {
		hits = allHits
	}

	candIDs := make([]int64, 0, len(hits))
	for _, hit := range hits {
		candIDs = append(candIDs, hit.ID)
	}
	questCounts, err := inPlaceQuestCountsByZone(ctx, pool, candIDs)
	if err != nil {
		return nil, nil, zls, err
	}

	if exact {
		ids := make([]int64, 0, len(hits))
		for _, hit := range hits {
			ids = append(ids, hit.ID)
		}
		if chosen, discarded, ok := disambiguateExactZonesByQuests(ids, questCounts); ok {
			for i := range hits {
				if hits[i].ID == chosen {
					return hits[i : i+1], discarded, zls, nil
				}
			}
		}
		return hits, nil, zls, nil
	}

	kept := make([]expandZoneHit, 0, len(hits))
	dropped := make([]int64, 0)
	for _, hit := range hits {
		if questCounts[hit.ID] > 0 {
			kept = append(kept, hit)
		} else {
			dropped = append(dropped, hit.ID)
		}
	}
	sort.Slice(dropped, func(i, j int) bool { return dropped[i] < dropped[j] })
	return kept, dropped, zls, nil
}

// inPlaceZoneCandidateHits returns DISTINCT ON (entity_id) zone rows whose name
// or zone_name contains the literal (LIKE-escaped) query, preferring 'name' over
// 'zone_name' and ordered by zone id — the union of pgExpandResolveZones exact
// matches and trainerContainmentHits containment matches in one round trip.
func inPlaceZoneCandidateHits(ctx context.Context, pool *pgxpool.Pool, zoneName string) ([]expandZoneHit, *layerSet, error) {
	ls := newLayerSet()
	zoneName = strings.TrimSpace(zoneName)
	if pool == nil || zoneName == "" {
		return nil, ls, nil
	}
	fragment := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(zoneName)
	rows, err := pool.Query(ctx, `
SELECT DISTINCT ON (entity_id) entity_id, value_json #>> '{}', layer, COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.v_field_provenance
 WHERE kind = 'zone' AND property IN ('name', 'zone_name')
   AND lower(value_json #>> '{}') LIKE '%' || lower($1) || '%' ESCAPE '\'
 ORDER BY entity_id, CASE WHEN property = 'name' THEN 0 ELSE 1 END`, fragment)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := make([]expandZoneHit, 0, 4)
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

// buildTrainersInPlaceResponse is the pure response projection from one
// filtered export page (unfiltered Counts/exportIDs) plus the PG snapshot.
// Reusing oracle2.BuildTrainersInPlaceAPIResponse rows keeps Ask rows on the
// exact slice-1 API row fields and PG divergence notes.
func buildTrainersInPlaceResponse(idx oracle2.TrainerInPlaceIndex, pg oracle2.TrainerInPlacePG, zoneNames map[int64]string, div oracle2.TrainerInPlaceDivergence, z *expandZoneHit, discarded []int64, zls *layerSet) Response {
	const intent = intentTrainersInPlace
	prov, _ := oracle2.TrainersInPlaceProvenance(div)
	ls := newLayerSet()
	ls.add("world:polestar", prov.PGBuild, "export "+prov.Export)
	if zls != nil {
		ls.merge(zls)
	}
	provLabels := ls.provenance()
	viewProv := append([]string{prov.Export + " (" + prov.ExportLayer + ", build " + prov.PGBuild + ")"}, provLabels...)

	discSorted := append([]int64(nil), discarded...)
	sort.Slice(discSorted, func(i, j int) bool { return discSorted[i] < discSorted[j] })
	discParts := make([]string, 0, len(discSorted))
	for _, id := range discSorted {
		discParts = append(discParts, strconv.FormatInt(id, 10))
	}

	fields := map[string]any{
		"total_matching": idx.Total,
		"label_basis":    "npc.subname",
		"export":         prov.Export,
		"pg_build":       prov.PGBuild,
		"div_count":      div.Count,
		"z148_pg_id":     div.Zone148PGOnlyID,
	}
	if z != nil {
		fields["zone"] = z.Name
		fields["zone_id"] = z.ID
	}
	if len(discParts) > 0 {
		fields["discarded_ids"] = strings.Join(discParts, ", ")
	}

	if idx.Total == 0 {
		// Measured empty set (zone exists in PG, 0 held labels) != unknown zone.
		// Build is pinned explicitly so Ask never re-scans statements via BuildMeta.
		return Response{
			Status: "not_found", Intent: intent, Reason: "zone_has_no_recorded_trainer_labels", Build: prov.PGBuild,
			Fields: fields, Provenance: provLabels, Layers: ls.refs(),
		}
	}

	apiResp := oracle2.BuildTrainersInPlaceAPIResponse(idx, pg, zoneNames, div)
	rows := make([]map[string]any, 0, len(apiResp.Rows))
	entities := make([]Entity, 0, len(apiResp.Rows))
	for _, r := range apiResp.Rows {
		name := ptrStrVal(r.Name)
		label := ptrStrVal(r.Label)
		zoneCell := r.ZoneName
		if zoneCell == "" {
			if r.ZoneID != nil {
				if *r.ZoneID == 0 {
					zoneCell = "Zone 0 (unpositioned)"
				} else {
					zoneCell = fmt.Sprintf("Zone #%d", *r.ZoneID)
				}
			} else {
				zoneCell = "NULL zone (unmapped)"
			}
		}
		var zoneIDAny any
		if r.ZoneID != nil {
			zoneIDAny = *r.ZoneID
		}
		row := map[string]any{
			"id": r.NPCID, "npc_id": r.NPCID, "name": name,
			"label": label, "subname": label,
			"zone_id": zoneIDAny, "zone_state": r.ZoneState,
			"zone_name": r.ZoneName, "zone": zoneCell,
			"href": kindHref("npc", r.NPCID), "label_basis": "npc.subname",
			"layer": "world:polestar", "build": prov.PGBuild,
			"provenance": layerLabel("world:polestar", prov.PGBuild),
			"source":     r.Source,
		}
		if r.PGNote != "" {
			row["pg_note"] = r.PGNote
		}
		rows = append(rows, row)
		entities = append(entities, Entity{Kind: "npc", ID: r.NPCID, Name: name, Href: kindHref("npc", r.NPCID)})
	}

	total := int(idx.Total)
	alt := fmt.Sprintf(
		"Held npc.subname Trainer labels from export %s (%s, build %s); held label set, not a complete trainer list. Export vs PG winning view differ on %d ids (PG-only %d at zone 148).",
		prov.Export, prov.ExportLayer, prov.PGBuild, div.Count, div.Zone148PGOnlyID)
	view := &ViewPayload{
		Kind: viewKindTrainersInPlace, Mode: "trainers_in_place",
		Alt: clampExpandAlt(alt), TotalMatch: intPtr(total), Cap: expandRowCap, Truncated: total > expandRowCap,
		Provenance: viewProv, Gaps: []GapEntry{}, Rows: rows,
	}
	if z != nil {
		view.Zone = &ViewZone{ID: z.ID, Name: z.Name}
	}
	return Response{
		Status: "answered", Intent: intent, Build: prov.PGBuild,
		Entities: entities,
		Fields:   fields,
		View:     view, Provenance: provLabels, Layers: ls.refs(),
	}
}

// trainersInPlacePreDispatch claims ONLY intentTrainersInPlace grammar matches
// so it can safely run ahead of Wave 2's store-probing pre-dispatch without
// stealing any other expansion or Wave 2 phrasing.
func trainersInPlacePreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}
	rule, m, ok := matchExpandRule(text)
	if !ok || rule.intent != intentTrainersInPlace {
		return nil, false
	}
	place := ""
	if len(m) > 1 {
		place = m[1]
	}
	resp := handleExpandTrainersInPlace(ctx, store, place)
	resp.Query = strings.TrimSpace(text)
	return &resp, true
}

func ptrStrVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// inPlaceQuestCountsByZone computes the held-quest zone counts used by the
// trainer zone disambiguation over a narrow `property='zone'` scan filtered to
// the candidate zone IDs (text = ANY avoids generic-plan cast scans of
// v_field_provenance). It returns the same per-zone counts as loadAreaQuests
// (every quest with a winning numeric zone row also has a non-empty title row —
// verified on the pinned build: 5,855 == 5,855) without a Go result cache.
func inPlaceQuestCountsByZone(ctx context.Context, pool *pgxpool.Pool, candIDs []int64) (map[int64]int, error) {
	out := make(map[int64]int, len(candIDs))
	if len(candIDs) == 0 {
		return out, nil
	}
	for _, id := range candIDs {
		out[id] = 0
	}
	if pool == nil {
		return out, nil
	}
	strIDs := make([]string, 0, len(candIDs))
	for _, id := range candIDs {
		strIDs = append(strIDs, strconv.FormatInt(id, 10))
	}
	rows, err := pool.Query(ctx, `
SELECT (value_json #>> '{}') AS zid, count(DISTINCT entity_id)::int
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = 'zone'
   AND (value_json #>> '{}') = ANY($1::text[])
 GROUP BY 1`, strIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var zidStr string
		var n int
		if err := rows.Scan(&zidStr, &n); err != nil {
			return nil, err
		}
		zid, perr := strconv.ParseInt(strings.TrimSpace(zidStr), 10, 64)
		if perr != nil {
			continue
		}
		if _, ok := out[zid]; ok {
			out[zid] = n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}
