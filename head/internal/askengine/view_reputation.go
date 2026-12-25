package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// buildReputationView builds the typed reputation overview (OpenAPI
// AskReputationView): faction metadata, served reward rows, and a per-faction
// conflict drawer over the rebuilt conflict rows.
func buildReputationView(ctx context.Context, pool *pgxpool.Pool, factionID int64, fallbackName string, counts reputationCounts, layers *layerSet) *ViewPayload {
	meta := map[string]string{}
	ls := newLayerSet()
	if rows, err := queryFieldRows(ctx, pool, "faction", strconv.FormatInt(factionID, 10),
		"name", "description", "description_state", "reputation_index", "parent_id", "parent_name",
		"template_rows", "item_link_rows", "item_links"); err == nil {
		for _, r := range rows {
			ls.add(r.Layer, r.Build, r.Source)
			meta[r.Property] = r.ValueJSON
		}
	}
	if layers != nil {
		ls.merge(layers)
	}
	fName := jsonScalarString(meta["name"])
	if fName == "" {
		fName = fallbackName
	}
	descState := jsonScalarString(meta["description_state"])
	if descState == "" {
		descState = "missing"
	}
	var desc *string
	if raw, ok := meta["description"]; ok {
		s := jsonScalarString(raw)
		if descState == "present" && s != "" {
			desc = &s
		}
	}
	var repIndex *int64
	if n, ok := jsonScalarInt(meta["reputation_index"]); ok {
		repIndex = int64Ptr(n)
	}
	var parentID int64
	if n, ok := jsonScalarInt(meta["parent_id"]); ok {
		parentID = n
	}
	var parentName *string
	if raw, ok := meta["parent_name"]; ok {
		if s := jsonScalarString(raw); s != "" {
			parentName = &s
		}
	}
	templateRows, _ := jsonScalarInt(meta["template_rows"])
	itemLinkRows, _ := jsonScalarInt(meta["item_link_rows"])
	itemLinks := []map[string]any{}
	if raw, ok := meta["item_links"]; ok {
		itemLinks = parseItemLinks(raw)
	}
	faction := &ViewRepFaction{
		ID: factionID, Name: fName, Description: desc, DescriptionState: descState,
		ReputationIndex: repIndex, ParentID: parentID, ParentName: parentName,
		TemplateRows: int(templateRows), ItemLinkRows: int(itemLinkRows), ItemLinks: itemLinks,
	}

	// Conflicts for this faction: losing row carries conflict_with_layer = chosen layer.
	conflicts := make([]map[string]any, 0)
	conflictedQuests := map[int64]bool{}
	if pool != nil {
		rows, err := pool.Query(ctx, `
SELECT c.entity_id, c.value_json::text, c.layer, COALESCE(c.target_build, ''),
       q.value_json #>> '{}', w.layer, COALESCE(w.target_build, ''), w.value_json::text
  FROM public.statements c
  JOIN public.qualifiers q ON q.guid = c.guid AND q.qualifier = 'conflict_with_layer'
  JOIN public.statements w ON w.kind = 'quest' AND w.property = 'reputation_rewards'
       AND w.entity_id = c.entity_id AND w.layer = (q.value_json #>> '{}')
 WHERE c.kind = 'quest' AND c.property = 'reputation_rewards'
 ORDER BY (CASE WHEN c.entity_id ~ '^[0-9]+$' THEN c.entity_id::bigint ELSE 0 END) ASC`)
		if err == nil {
			for rows.Next() {
				var eid, cVal, cLayer, cBuild, chosenLayer, wLayer, wBuild, wVal string
				if err := rows.Scan(&eid, &cVal, &cLayer, &cBuild, &chosenLayer, &wLayer, &wBuild, &wVal); err != nil {
					continue
				}
				qid, err := strconv.ParseInt(eid, 10, 64)
				if err != nil {
					continue
				}
				cAmt := reputationArrayAmount(cVal, factionID)
				wAmt := reputationArrayAmount(wVal, factionID)
				// Accurate per-faction conflict rule: require the served/chosen
				// layer to reward this faction (wAmt != nil) and the other layer
				// to either omit it (cAmt == nil) or disagree on the amount
				// (*wAmt != *cAmt). Equal-amount pairs (e.g. questie 25 vs
				// polestar 25) are agreed for this faction even when the quest
				// carries a ledger conflict marker.
				if wAmt == nil || (cAmt != nil && *wAmt == *cAmt) {
					continue
				}
				conflictedQuests[qid] = true
				var cA, wA any
				if wAmt != nil {
					wA = *wAmt
				}
				if cAmt != nil {
					cA = *cAmt
				}
				var wB, cB any
				if wBuild != "" {
					wB = wBuild
				}
				if cBuild != "" {
					cB = cBuild
				}
				conflicts = append(conflicts, map[string]any{
					"quest_id": qid, "quest_title": nil,
					"chosen_layer": chosenLayer, "chosen_build": wB, "chosen_amount": wA,
					"other_layer": cLayer, "other_build": cB, "other_amount": cA,
				})
			}
			rows.Close()
		}
	}

	// Served reward rows for this faction.
	type rewardRow struct {
		id    int64
		row   map[string]any
		title string
	}
	var rewards []rewardRow
	if pool != nil {
		rows, err := pool.Query(ctx, `
SELECT q.entity_id,
       COALESCE(t.value_json #>> '{}', ''),
       COALESCE(l.value_json #>> '{}', ''),
       COALESCE(z.value_json #>> '{}', ''),
       q.value_json::text,
       COALESCE(q.layer, 'world:questie')
  FROM public.v_field_provenance q
  LEFT JOIN public.v_field_provenance t
    ON t.kind='quest' AND t.entity_id=q.entity_id AND t.property='title'
  LEFT JOIN public.v_field_provenance l
    ON l.kind='quest' AND l.entity_id=q.entity_id AND l.property='level'
  LEFT JOIN public.v_field_provenance z
    ON z.kind='quest' AND z.entity_id=q.entity_id AND z.property='zone'
 WHERE q.kind='quest' AND q.property='reputation_rewards'
 ORDER BY (CASE WHEN q.entity_id ~ '^[0-9]+$' THEN q.entity_id::bigint ELSE 0 END) ASC`)
		if err == nil {
			for rows.Next() {
				var eid, title, lvlStr, zoneStr, raw, layer string
				if err := rows.Scan(&eid, &title, &lvlStr, &zoneStr, &raw, &layer); err != nil {
					continue
				}
				qid, err := strconv.ParseInt(eid, 10, 64)
				if err != nil {
					continue
				}
				amt := reputationArrayAmount(raw, factionID)
				if amt == nil {
					continue
				}
				var qtitle any
				if title != "" {
					qtitle = title
				}
				var lvl any
				if n, ok := jsonScalarInt(lvlStr); ok {
					lvl = n
				}
				var zid any
				if n, ok := jsonScalarInt(zoneStr); ok {
					zid = n
				}
				isConf := conflictedQuests[qid]
				row := map[string]any{
					"quest_id": qid, "quest_title": qtitle, "level": lvl, "zone_id": zid,
					"amount": *amt, "layer": layer, "agreed": !isConf, "conflict": isConf,
				}
				rewards = append(rewards, rewardRow{id: qid, row: row, title: title})
			}
			rows.Close()
		}
	}
	titles := map[int64]string{}
	for _, rr := range rewards {
		if rr.title != "" {
			titles[rr.id] = rr.title
		}
	}
	for _, c := range conflicts {
		if qid, ok := c["quest_id"].(int64); ok {
			if t, ok := titles[qid]; ok {
				c["quest_title"] = t
			}
		}
	}

	total := len(rewards)
	if total == 0 && counts.QuestCount > 0 {
		total = counts.QuestCount
	}
	shownRewards := rewards
	if len(shownRewards) > viewCapRep {
		shownRewards = shownRewards[:viewCapRep]
	}
	rowsOut := make([]map[string]any, 0, len(shownRewards))
	for _, rr := range shownRewards {
		rowsOut = append(rowsOut, rr.row)
	}
	conflictsTotal := len(conflicts)
	if pool == nil && counts.AmountDisagreementCount > 0 {
		conflictsTotal = counts.AmountDisagreementCount
	}
	shownConflicts := conflicts
	if len(shownConflicts) > viewRepConflictCap {
		shownConflicts = shownConflicts[:viewRepConflictCap]
	}
	conflictsTruncated := conflictsTotal > len(shownConflicts)

	avail := "available"
	if conflictsTotal > 0 || counts.ConflictCount > 0 {
		avail = "partial"
	} else if total == 0 {
		avail = "empty"
	}
	gaps := []GapEntry{}
	if conflictsTotal > 0 {
		gaps = append(gaps, GapEntry{Code: "rep_reward_conflicts", Count: intPtr(conflictsTotal)})
	}
	provLabels := []string{"client:Faction (1.60.1.71619)", "oracle:quests.reputation_rewards (world:questie)"}
	if conflictsTotal > 0 || counts.ConflictCount > 0 {
		provLabels = append(provLabels, "oracle:oracle_conflicts (world:polestar vs world:questie)")
	}
	factionLabel := fName
	if factionLabel == "" {
		factionLabel = fmt.Sprintf("Faction #%d", factionID)
	}
	alt := fmt.Sprintf("%s: %d rep quests", factionLabel, total)
	if conflictsTotal > 0 || counts.ConflictCount > 0 {
		markers := counts.ConflictCount
		if markers < conflictsTotal {
			markers = conflictsTotal
		}
		alt = fmt.Sprintf("%s: %d rep quests, %d per-faction amount disagreements (%d ledger conflict markers).", factionLabel, total, conflictsTotal, markers)
	}
	if len(alt) > 240 {
		alt = alt[:240]
	}
	view := &ViewPayload{
		Kind: "reputation", Alt: alt, TotalMatch: intPtr(total), Cap: viewCapRep,
		Truncated: total > len(rowsOut), Provenance: provLabels, Gaps: gaps,
		Rows: rowsOut, Availability: avail, ServedLayer: "world:questie",
		Faction: faction, CapConflict: viewRepConflictCap, Conflicts: shownConflicts,
		ConflictsTotal: intPtr(conflictsTotal), ConflictsTruncated: conflictsTruncated,
	}
	normalizeView(view)
	view.Zone = nil
	view.ZoneCandidates = []ViewZone{}
	view.Filters = nil
	view.ByLevelBand = []ViewAreaBand{}
	view.Suggestions = []ViewAreaSuggestion{}
	return view
}

func parseItemLinks(raw string) []map[string]any {
	out := []map[string]any{}
	var arr []struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal([]byte(raw), &arr); err == nil {
		for _, e := range arr {
			var name any
			if e.Name != "" {
				name = e.Name
			}
			out = append(out, map[string]any{"id": e.ID, "name": name})
		}
	}
	return out
}
