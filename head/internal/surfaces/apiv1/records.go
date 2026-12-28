package apiv1

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

// handleRecord serves a single statement-backed record for item, spell, quest,
// npc, object, dungeon or item_set.
func handleRecord(kind, paramName string, minID int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		store, ok := resolveStore(r.Context())
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		rawID := urlParam(r, paramName)
		id, valid := parsePathID(rawID, minID)
		if !valid {
			writeError(w, http.StatusBadRequest, "invalid_id", "ID must be an integer")
			return
		}
		ctx := r.Context()
		info, err := store.BuildInfo(ctx)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		exists, err := store.EntityExists(ctx, kind, rawID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		if !exists {
			writeJSON(w, http.StatusNotFound, recordNotFoundFor(kind, id, info))
			return
		}
		rows, err := store.FieldProvenance(ctx, kind, rawID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		if len(rows) == 0 {
			writeJSON(w, http.StatusNotFound, recordNotFoundFor(kind, id, info))
			return
		}
		stmts, err := store.EntityStatements(ctx, kind, rawID)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		rec := recordPayload(kind, id, rows, info)
		rec["layers"] = observedLayersFromStatements(stmts)
		conflicts, conflictedFields := recordConflicts(rows, stmts)
		if len(conflicts) > 0 {
			rec["conflicts"] = conflicts
		}
		applyNameConflict(kind, rec, info, conflictedFields)
		if fields, ok := rec["fields"].(map[string]any); ok {
			attachSectionFields(ctx, store, kind, strconv.FormatInt(id, 10), stmts, rows, fields)
			if kind == "quest" {
				questStepsAttach(ctx, store, strconv.FormatInt(id, 10), rows, fields)
			}
			if kind == "quest" || kind == "npc" {
				w7APIAttachQuestOrNPCFields(ctx, store, kind, strconv.FormatInt(id, 10), rows, fields)
			}
		}
		writeJSON(w, http.StatusOK, rec)
	}
}

// recordPayload assembles a single record response from its field provenance
// rows. Dungeon records additionally complete provenance for normalized
// derived/null fields so no returned field is left provenance-less.
func recordPayload(kind string, id int64, rows []oracle2.FieldRow, info BuildInfo) map[string]any {
	fields, missing, gaps := normalizeRecordFields(kind, rows)
	if missing == nil {
		missing = []string{}
	}
	if gaps == nil {
		gaps = []string{}
	}
	prov := provenanceMap(rows, info)
	if kind == "dungeon" {
		completeDungeonProvenance(fields, prov, info)
	}
	rec := baseRecord(kind, id, info)
	rec["fields"] = fields
	rec["missing"] = missing
	rec["gaps"] = gaps
	rec["provenance"] = prov
	rec["layers"] = observedLayers(rows)
	if len(missing) > 0 || len(gaps) > 0 {
		rec["availability"] = "partial"
	}
	return rec
}

func handleZone(w http.ResponseWriter, r *http.Request) {
	store, ok := resolveStore(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	rawID := urlParam(r, "zoneId")
	id, err := strconv.ParseInt(strings.TrimSpace(rawID), 10, 64)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "zoneId must be an integer")
		return
	}
	ctx := r.Context()
	info, err := store.BuildInfo(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	exists, err := store.EntityExists(ctx, "zone", rawID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	if !exists {
		rec := notFoundRecord("zone", id, info)
		rec["gaps"] = []string{"zone_not_found"}
		rec["level_range"] = nil
		writeJSON(w, http.StatusNotFound, rec)
		return
	}
	rows, err := store.FieldProvenance(ctx, "zone", rawID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	stmts, err := store.EntityStatements(ctx, "zone", rawID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	fields, missing, gaps := normalizeRecordFields("zone", rows)
	if missing == nil {
		missing = []string{}
	}
	if gaps == nil {
		gaps = []string{}
	}
	var levelRange any
	for _, row := range rows {
		if row.Property != "level_range" {
			continue
		}
		decoded := decodeFieldValue(row.ValueJSON)
		if lr, ok := decoded.(map[string]any); ok {
			if _, has := lr["inputs"]; !has {
				lr["inputs"] = map[string]any{}
			}
			if _, has := lr["source_build"]; !has {
				lr["source_build"] = nil
			}
			lr["layer"] = "oracle:zone_levels"
			lr["status"] = "available"
			levelRange = lr
		} else {
			levelRange = decoded
		}
		break
	}
	if fields["name"] == nil {
		missing = append(missing, "name")
		gaps = append(gaps, "zone_name_missing")
	}
	var uimapID int64
	switch v := fields["uimap_id"].(type) {
	case int64:
		uimapID = v
	case float64:
		uimapID = int64(v)
	case int:
		uimapID = int64(v)
	case string:
		uimapID, _ = strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	}
	rareOut := []map[string]any{}
	if pool := platform.PoolFromContext(ctx); pool != nil && id > 0 {
		if rarePins, rerr := oracle2.QueryZoneRareSpawnPins(ctx, pool, id, uimapID, info.Version); rerr == nil {
			for _, p := range rarePins {
				rareOut = append(rareOut, map[string]any{
					"npc_id":         p.NPCID,
					"name":           p.Name,
					"area_id":        p.AreaID,
					"uimap_id":       p.UIMapID,
					"x_pct":          p.XPct,
					"y_pct":          p.YPct,
					"role":           "rare",
					"position_layer": "world:questie",
					"rare_layer":     "community:foreverdb",
				})
			}
		}
	}
	fields["rare_map_pins"] = rareOut
	rec := baseRecord("zone", id, info)
	rec["fields"] = fields
	rec["missing"] = missing
	rec["gaps"] = gaps
	rec["level_range"] = levelRange
	rec["provenance"] = provenanceMap(rows, info)
	rec["layers"] = observedLayersFromStatements(stmts)
	conflicts, _ := recordConflicts(rows, stmts)
	if len(conflicts) > 0 {
		rec["conflicts"] = conflicts
	}
	if len(missing) > 0 || len(gaps) > 0 {
		rec["availability"] = "partial"
	}
	writeJSON(w, http.StatusOK, rec)
}

func handleFaction(w http.ResponseWriter, r *http.Request) {
	store, ok := resolveStore(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	rawID := urlParam(r, "factionId")
	id, valid := parsePathID(rawID, 1)
	if !valid {
		writeError(w, http.StatusBadRequest, "invalid_id", "factionId must be a positive integer")
		return
	}
	ctx := r.Context()
	info, err := store.BuildInfo(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	exists, err := store.EntityExists(ctx, "faction", rawID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	if !exists {
		writeJSON(w, http.StatusNotFound, recordNotFoundFor("faction", id, info))
		return
	}
	rows, err := store.FieldProvenance(ctx, "faction", rawID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	stmts, err := store.EntityStatements(ctx, "faction", rawID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	fields, missing, gaps := normalizeRecordFields("faction", rows)
	if missing == nil {
		missing = []string{}
	}
	if gaps == nil {
		gaps = []string{}
	}
	if fields["name"] == nil {
		missing = append(missing, "name")
		gaps = append(gaps, "faction_name_missing")
	}
	rec := baseRecord("faction", id, info)
	rec["fields"] = fields
	rec["missing"] = missing
	rec["gaps"] = gaps
	rec["provenance"] = provenanceMap(rows, info)
	rec["layers"] = observedLayersFromStatements(stmts)
	conflicts, _ := recordConflicts(rows, stmts)
	if len(conflicts) > 0 {
		rec["conflicts"] = conflicts
	}
	if len(missing) > 0 || len(gaps) > 0 {
		rec["availability"] = "partial"
	}
	writeJSON(w, http.StatusOK, rec)
}

func parsePageParams(q map[string][]string, defaultSize int) (page, pageSize int, errCode, errDetail string) {
	page, pageSize = 1, defaultSize
	first := func(key string) string {
		vals := q[key]
		if len(vals) == 0 {
			return ""
		}
		return strings.TrimSpace(vals[0])
	}
	if raw := first("page"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return 0, 0, "invalid_page", "Page must be a positive whole number (got “" + raw + "”)."
		}
		page = v
	}
	if raw := first("page_size"); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 100 {
			return 0, 0, "invalid_page_size", "Page size must be between 1 and 100 (got “" + raw + "”)."
		}
		pageSize = v
	}
	return page, pageSize, "", ""
}

func handleFactionQuests(w http.ResponseWriter, r *http.Request) {
	store, ok := resolveStore(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	rawID := urlParam(r, "factionId")
	id, valid := parsePathID(rawID, 1)
	if !valid {
		writeError(w, http.StatusBadRequest, "invalid_id", "factionId must be a positive integer")
		return
	}
	ctx := r.Context()
	exists, err := store.EntityExists(ctx, "faction", rawID)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	if !exists {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "faction_not_found"})
		return
	}
	page, pageSize, code, detail := parsePageParams(r.URL.Query(), 50)
	if code != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": code, "detail": detail})
		return
	}
	all, err := store.FactionQuests(ctx, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	total := len(all)
	pages := 0
	if total > 0 {
		pages = (total + pageSize - 1) / pageSize
	}
	rows := []oracle2.FactionQuestRow{}
	if !platform.PageOffsetOverflows(page, pageSize) {
		start := (page - 1) * pageSize
		if start < total {
			end := start + pageSize
			if end > total {
				end = total
			}
			rows = all[start:end]
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"faction_id": id,
		"total":      total,
		"page":       page,
		"page_size":  pageSize,
		"pages":      pages,
		"rows":       rows,
	})
}

func handleReputation(w http.ResponseWriter, r *http.Request) {
	store, ok := resolveStore(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	ctx := r.Context()
	q := r.URL.Query()
	one := func(key string) string {
		vals := q[key]
		if len(vals) == 0 {
			return ""
		}
		return strings.TrimSpace(vals[0])
	}
	view := one("view")
	if view == "" {
		view = "factions"
	}
	if view != "factions" && view != "quests" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "invalid_view", "detail": "Unknown view “" + view + "”. Use view=factions or view=quests.",
		})
		return
	}
	page, pageSize, code, detail := parsePageParams(q, 50)
	if code != "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": code, "detail": detail})
		return
	}
	ones := func(key string) (int64, bool) {
		raw := one(key)
		if raw == "" {
			return 0, true
		}
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "invalid_" + key, "detail": key + " must be a whole number (got “" + raw + "”).",
			})
			return 0, false
		}
		return v, true
	}

	var rows []any
	filtered := false
	if view == "factions" {
		all, err := store.ReputationFactions(ctx)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		parent, ok := ones("parent")
		if !ok {
			return
		}
		minRep, ok := ones("min_rep_quests")
		if !ok {
			return
		}
		if one("parent") != "" {
			filtered = true
		}
		if one("min_rep_quests") != "" {
			filtered = true
		}
		searchQ := strings.ToLower(one("q"))
		if searchQ != "" {
			filtered = true
		}
		for _, row := range all {
			if searchQ != "" {
				name := ""
				if row.Name != nil {
					name = strings.ToLower(*row.Name)
				}
				if !strings.Contains(name, searchQ) {
					continue
				}
			}
			if one("parent") != "" && row.ParentID != parent {
				continue
			}
			if one("min_rep_quests") != "" && row.RepQuestCount < minRep {
				continue
			}
			rows = append(rows, row)
		}
		sortKey := one("sort")
		if sortKey == "" {
			sortKey = "id"
		}
		switch sortKey {
		case "id":
			sort.SliceStable(rows, func(i, j int) bool {
				return rows[i].(oracle2.ReputationFactionRow).ID < rows[j].(oracle2.ReputationFactionRow).ID
			})
		case "name":
			sort.SliceStable(rows, func(i, j int) bool {
				return strings.ToLower(derefString(rows[i].(oracle2.ReputationFactionRow).Name)) <
					strings.ToLower(derefString(rows[j].(oracle2.ReputationFactionRow).Name))
			})
		case "rep_quests":
			sort.SliceStable(rows, func(i, j int) bool {
				return rows[i].(oracle2.ReputationFactionRow).RepQuestCount > rows[j].(oracle2.ReputationFactionRow).RepQuestCount
			})
		default:
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "invalid_sort", "detail": "Unknown sort “" + sortKey + "” for the factions view. Use one of: id, name, rep_quests.",
			})
			return
		}
	} else {
		all, err := store.QuestReputationRows(ctx)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		factionID, ok := ones("faction")
		if !ok {
			return
		}
		if one("faction") != "" {
			filtered = true
		}
		searchQ := strings.ToLower(one("q"))
		if searchQ != "" {
			filtered = true
		}
		for _, row := range all {
			if one("faction") != "" {
				matched := false
				for _, rw := range row.ReputationRewards {
					if rw.FactionID == factionID {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
			}
			if searchQ != "" && !strings.Contains(strings.ToLower(derefString(row.Title)), searchQ) {
				continue
			}
			rows = append(rows, row)
		}
		sortKey := one("sort")
		if sortKey == "" {
			sortKey = "id"
		}
		switch sortKey {
		case "id":
			sort.SliceStable(rows, func(i, j int) bool {
				return rows[i].(oracle2.QuestReputationRow).ID < rows[j].(oracle2.QuestReputationRow).ID
			})
		case "level":
			sort.SliceStable(rows, func(i, j int) bool {
				li, lj := rows[i].(oracle2.QuestReputationRow).Level, rows[j].(oracle2.QuestReputationRow).Level
				if li == nil || lj == nil {
					return li != nil
				}
				return *li < *lj
			})
		case "title":
			sort.SliceStable(rows, func(i, j int) bool {
				return strings.ToLower(derefString(rows[i].(oracle2.QuestReputationRow).Title)) <
					strings.ToLower(derefString(rows[j].(oracle2.QuestReputationRow).Title))
			})
		default:
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "invalid_sort", "detail": "Unknown sort “" + sortKey + "” for the quests view. Use one of: id, level, title.",
			})
			return
		}
	}

	total := len(rows)
	pages := 0
	if total > 0 {
		pages = (total + pageSize - 1) / pageSize
	}
	pageRows := []any{}
	if !platform.PageOffsetOverflows(page, pageSize) {
		start := (page - 1) * pageSize
		if start < total {
			end := start + pageSize
			if end > total {
				end = total
			}
			pageRows = rows[start:end]
		}
	}
	payload := map[string]any{
		"view":      view,
		"total":     total,
		"page":      page,
		"page_size": pageSize,
		"pages":     pages,
		"rows":      pageRows,
	}
	if !filtered {
		payload["counts"] = map[string]int{"rows": total}
	}
	writeJSON(w, http.StatusOK, payload)
}

func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func handleVendorsIndex(w http.ResponseWriter, r *http.Request) {
	store, ok := resolveStore(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	q := r.URL.Query()
	page, pageSize := 1, 50
	if raw := strings.TrimSpace(firstQuery(q, "page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_param", "detail": "page and page_size must be integers"})
			return
		}
		page = v
	}
	if raw := strings.TrimSpace(firstQuery(q, "page_size")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 100 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_param", "detail": "page >= 1 and 1 <= page_size <= 100"})
			return
		}
		pageSize = v
	}
	queryPage := page
	if platform.PageOffsetOverflows(page, pageSize) {
		queryPage = 1
	}
	rows, total, err := store.VendorsIndex(r.Context(), queryPage, pageSize)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	if queryPage != page || rows == nil {
		rows = []oracle2.VendorIndexRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"kind":        "vendor_index",
		"total":       total,
		"page":        page,
		"page_size":   pageSize,
		"counts":      map[string]int{"vendors": int(total)},
		"rows":        rows,
		"layers":      map[string]string{"world:eglink": "available"},
		"attribution": "world:eglink vendor sample (build-pinned)",
	})
}

func firstQuery(q map[string][]string, key string) string {
	if vals := q[key]; len(vals) > 0 {
		return vals[0]
	}
	return ""
}

func handleVendorRecord(w http.ResponseWriter, r *http.Request) {
	store, ok := resolveStore(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	rawID := urlParam(r, "npcId")
	id, valid := parsePathID(rawID, 1)
	if !valid {
		writeError(w, http.StatusBadRequest, "invalid_id", "npcId must be a positive integer")
		return
	}
	ctx := r.Context()
	info, err := store.BuildInfo(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	rec, err := store.VendorRecord(ctx, id)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	if rec == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "vendor_not_found"})
		return
	}
	fields := map[string]any{
		"name":           rec.Name,
		"entries_count":  rec.EntriesCount,
		"distinct_items": rec.DistinctItems,
		"visits":         rec.Visits,
		"sources":        rec.Sources,
		"last_seen":      rec.LastSeen,
		"repairs":        rec.Repairs,
	}
	stock := make([]map[string]any, 0, len(rec.Stock))
	for _, it := range rec.Stock {
		costsRaw := it.Costs
		if costsRaw == nil {
			costsRaw = map[string]int64{}
		}
		decoded := make([]map[string]any, 0, len(costsRaw))
		keys := make([]string, 0, len(costsRaw))
		for k := range costsRaw {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			decoded = append(decoded, map[string]any{
				"key":        k,
				"standing":   nil,
				"copper":     costsRaw[k],
				"provenance": "world:eglink vendor stock costs[key=" + k + "]",
			})
		}
		var name any
		if it.Name != "" {
			name = it.Name
		}
		stock = append(stock, map[string]any{
			"item_id":          it.ItemID,
			"name":             name,
			"stack":            it.Stack,
			"costs_raw":        costsRaw,
			"costs_decoded":    decoded,
			"client_buy_price": it.ClientBuyPrice,
			"price_key5_match": it.PriceKey5Match,
			"entry_sources":    it.EntrySources,
		})
	}
	positions := make([]map[string]any, 0, len(rec.Positions))
	for _, p := range rec.Positions {
		positions = append(positions, map[string]any{
			"ui_map":  p.UIMap,
			"map_x":   p.MapX,
			"map_y":   p.MapY,
			"world_x": p.WorldX,
			"world_y": p.WorldY,
			"zone_id": p.ZoneID,
		})
	}
	annotation := map[string]any{
		"availability": "unavailable",
		"reason":       "annotation_layer_not_configured",
		"layer":        nil,
		"counts": map[string]any{
			"vp_entries": 0, "vp_items": 0, "vp_unknown_price_entries": 0,
			"vlim_entries": 0, "vlim_items": 0, "store_vp_npcs": 0, "store_vp_entries": 0,
			"store_vp_items": 0, "store_vlim_npcs": 0, "store_vlim_entries": 0, "store_vlim_items": 0,
		},
		"vp":                  []any{},
		"vlim":                []any{},
		"not_imported_tables": []string{},
		"not_imported_note":   "annotation layer not configured",
	}
	out := baseRecord("vendor", id, info)
	out["fields"] = fields
	out["provenance"] = provenanceMap(rec.Fields, info)
	out["layers"] = observedLayers(rec.Fields)
	out["eg_present"] = true
	out["stock"] = stock
	out["positions"] = positions
	out["annotation"] = annotation
	out["attribution"] = "world:eglink vendor sample (build-pinned)"
	writeJSON(w, http.StatusOK, out)
}

func handleTrainersIndex(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, pageSize := 1, 50
	if raw := strings.TrimSpace(firstQuery(q, "page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_param", "detail": "page and page_size must be integers"})
			return
		}
		page = v
	}
	if raw := strings.TrimSpace(firstQuery(q, "page_size")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 200 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_param", "detail": "page >= 1 and 1 <= page_size <= 200"})
			return
		}
		pageSize = v
	}
	zoneRaw := strings.TrimSpace(firstQuery(q, "zone"))
	var zone oracle2.TrainerZone
	hasZone := false
	if zoneRaw != "" {
		parsed, ok := oracle2.ParseTrainerZone(zoneRaw)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":  "invalid_filter",
				"detail": "zone must be a whole number or 'unknown'",
			})
			return
		}
		zone, hasZone = parsed, true
	}
	queryPage := page
	if platform.PageOffsetOverflows(page, pageSize) {
		queryPage = 1
	}
	var api *oracle2.TrainerIndexAPI
	var err error
	if hasZone {
		api, err = oracle2.QueryTrainersIndexAPIZone(queryPage, pageSize, zone)
	} else {
		api, err = oracle2.QueryTrainersIndexAPI(queryPage, pageSize)
	}
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "trainer_layer_unavailable",
			"the pinned held oracle export carries no trainer layer in this build")
		return
	}
	if queryPage != page {
		copied := *api
		copied.Page = page
		copied.Rows = []oracle2.TrainerIndexAPIRow{}
		api = &copied
	}
	writeJSON(w, http.StatusOK, api)
}

// spellNameResolver is the optional client-DB capability the trainer record
// needs to resolve spell names. livePGStore implements it; fixture stores that
// do not simply yield null names while keeping the same shape.
type spellNameResolver interface {
	SpellNames(ctx context.Context, ids []int64) (map[int64]string, error)
}

// SpellNames resolves spell ids to names through the statement model's
// v_field_provenance view (the client DB's SpellName table).
func (l livePGStore) SpellNames(ctx context.Context, ids []int64) (map[int64]string, error) {
	return oracle2.QuerySpellNames(ctx, l.pool, ids)
}

func handleTrainerRecord(w http.ResponseWriter, r *http.Request) {
	rawID := urlParam(r, "npcId")
	id, valid := parsePathID(rawID, 1)
	if !valid {
		// The authored contract and the Python surface both answer 400 for a
		// non-numeric / zero trainer id.
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_id"})
		return
	}
	store, ok := resolveStore(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	ctx := r.Context()
	info, err := store.BuildInfo(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	var resolve oracle2.SpellNameResolver
	if resolver, ok := store.(spellNameResolver); ok {
		resolve = func(ids []int64) (map[int64]string, error) {
			return resolver.SpellNames(ctx, ids)
		}
	}
	core, err := oracle2.QueryTrainerRecordCore(id, resolve)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "trainer_layer_unavailable",
			"held trainer layer (oracle:trainers) could not be read for this record")
		return
	}
	if core == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not_found"})
		return
	}
	// The exact Python api payload shape: 16 keys, build/hotfix/exported_at as
	// schema objects (RecordBase), trainer data from the held oracle.
	payload := map[string]any{
		"kind":          "trainer",
		"id":            id,
		"availability":  core.Availability,
		"build":         buildBlock(info),
		"hotfix":        hotfixBlock(info),
		"exported_at":   exportedAtValue(info),
		"fields":        core.Fields,
		"missing":       core.Missing,
		"gaps":          core.Gaps,
		"provenance":    core.Provenance,
		"recorded":      core.Recorded,
		"class_trainer": core.ClassTrainer,
		"trainer_sets":  core.TrainerSets,
		"annotations":   core.Annotations,
		"layers":        core.Layers,
		"attribution":   core.Attribution,
	}
	writeJSON(w, http.StatusOK, payload)
}

func handleCoverage(w http.ResponseWriter, r *http.Request) {
	store, ok := resolveStore(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	ctx := r.Context()
	info, err := store.BuildInfo(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	cov, err := store.Coverage(ctx)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"build":          buildBlock(info),
		"statements":     cov.Statements,
		"qualifiers":     cov.Qualifiers,
		"entities":       cov.Entities,
		"entity_counts":  cov.EntityCounts,
		"layers":         cov.Layers,
		"conflict_count": cov.Conflicts,
	})
}

var _ = fmt.Sprintf

// trainersInPlaceAPIStore is the in-place listing capability the API handler
// resolves from ctx. Production wires the pinned export + PG statement model;
// tests inject a hermetic stub so the gate needs no live database.
type trainersInPlaceAPIStore interface {
	TrainersInPlaceExport(page, pageSize int, f oracle2.TrainerInPlaceFilters) (oracle2.TrainerInPlaceIndex, error)
	TrainersInPlaceFacets() (map[string]int64, map[int64]int64, error)
	TrainersInPlacePG(ctx context.Context) (oracle2.TrainerInPlacePG, error)
	ZoneNamesFor(ctx context.Context, ids []int64) (map[int64]string, error)
}

type apiInPlaceStoreKey struct{}

// WithTrainersInPlaceStore attaches a hermetic in-place store to ctx (tests).
func WithTrainersInPlaceStore(ctx context.Context, s trainersInPlaceAPIStore) context.Context {
	return context.WithValue(ctx, apiInPlaceStoreKey{}, s)
}

func getTrainersInPlaceAPIStore(ctx context.Context) (trainersInPlaceAPIStore, bool) {
	if s, ok := ctx.Value(apiInPlaceStoreKey{}).(trainersInPlaceAPIStore); ok && s != nil {
		return s, true
	}
	return nil, false
}

// inPlaceZoneIDs returns the explicit facet ids (every non-zero zone with a
// held label plus the NULL/0 buckets and Westfall #40) for the PG zone-name
// lookup. NULL and 0 stay distinct buckets.
func inPlaceZoneIDs(zoneCounts map[int64]int64) []int64 {
	ids := make([]int64, 0, len(zoneCounts)+2)
	for z := range zoneCounts {
		ids = append(ids, z)
	}
	ids = append(ids, 0, 40)
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// handleTrainersInPlaceIndex serves GET /api/v1/trainers/in_place: the held
// trainer-subname export listing with PG zone resolution, the export/PG count
// splits and the 14-id divergence, on the same rows/total/paging as the HTML
// page for the same filters.
func handleTrainersInPlaceIndex(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, pageSize := 1, 50
	if raw := strings.TrimSpace(firstQuery(q, "page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_param", "detail": "page and page_size must be integers"})
			return
		}
		page = v
	}
	if raw := strings.TrimSpace(firstQuery(q, "page_size")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 200 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_param", "detail": "page >= 1 and 1 <= page_size <= 200"})
			return
		}
		pageSize = v
	}
	name := strings.TrimSpace(firstQuery(q, "name"))
	zoneRaw := strings.TrimSpace(firstQuery(q, "zone"))
	label := strings.TrimSpace(firstQuery(q, "label"))
	if _, err := oracle2.ParseTrainerInPlaceZone(zoneRaw); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":  "invalid_filter",
			"detail": "zone must be a whole number, \"unknown\", or empty",
		})
		return
	}
	queryPage := page
	if platform.PageOffsetOverflows(page, pageSize) {
		queryPage = 1
	}
	filters := oracle2.TrainerInPlaceFilters{Name: name, Zone: zoneRaw, Label: label}
	if s, ok := getTrainersInPlaceAPIStore(r.Context()); ok {
		idx, err := s.TrainersInPlaceExport(queryPage, pageSize, filters)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "trainer_layer_unavailable", "the pinned held oracle export could not be read")
			return
		}
		pg, err := s.TrainersInPlacePG(r.Context())
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "trainer_pg_unavailable", "the PG statement model could not be read for zone resolution")
			return
		}
		var zoneCounts map[int64]int64
		if _, zoneCounts, err = s.TrainersInPlaceFacets(); err != nil {
			writeError(w, http.StatusServiceUnavailable, "trainer_facets_unavailable", "the held export facet lists could not be read")
			return
		}
		names, err := s.ZoneNamesFor(r.Context(), inPlaceZoneIDs(zoneCounts))
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "trainer_zone_names_unavailable", "PG zone names could not be read")
			return
		}
		divergence := oracle2.TrainersInPlaceDivergenceFromIndex(idx, pg)
		if queryPage != page {
			idx.Page = page
			idx.Rows = nil
		}
		writeJSON(w, http.StatusOK, oracle2.BuildTrainersInPlaceAPIResponse(idx, pg, names, divergence))
		return
	}
	pool := platform.PoolFromContext(r.Context())
	if pool == nil {
		writeError(w, http.StatusServiceUnavailable, "trainer_layer_unavailable", "the database pool is not configured")
		return
	}
	idx, err := oracle2.QueryTrainersInPlaceExport(queryPage, pageSize, filters)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "trainer_layer_unavailable", "the pinned held oracle export could not be read")
		return
	}
	pg, err := oracle2.QueryTrainersInPlacePG(r.Context(), pool)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "trainer_pg_unavailable", "the PG statement model could not be read for zone resolution")
		return
	}
	var zoneCounts map[int64]int64
	if _, zoneCounts, err = oracle2.QueryTrainersInPlaceFacets(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "trainer_facets_unavailable", "the held export facet lists could not be read")
		return
	}
	names, err := oracle2.QueryZoneNamesFor(r.Context(), pool, inPlaceZoneIDs(zoneCounts))
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "trainer_zone_names_unavailable", "PG zone names could not be read")
		return
	}
	divergence := oracle2.TrainersInPlaceDivergenceFromIndex(idx, pg)
	if queryPage != page {
		idx.Page = page
		idx.Rows = nil
	}
	writeJSON(w, http.StatusOK, oracle2.BuildTrainersInPlaceAPIResponse(idx, pg, names, divergence))
}
