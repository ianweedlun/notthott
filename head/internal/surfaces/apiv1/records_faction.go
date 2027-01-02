package apiv1

import (
	"context"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/reputation"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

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
		writeRecordJSON(w, r, http.StatusNotFound, recordNotFoundFor("faction", id, info))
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
	if pool := platform.PoolFromContext(ctx); pool != nil {
		if items, serr := reputation.LoadStandingRequirementItems(ctx, pool, id, ""); serr == nil {
			if items == nil {
				items = []reputation.StandingRequirementItem{}
			}
			rec["standing_requirement_items"] = items
		}
	}
	writeRecordJSON(w, r, http.StatusOK, rec)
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
	var prePagedTotal *int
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
		if one("parent") != "" && parent < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "invalid_parent", "detail": "parent must be an integer >= 0 (got “" + strconv.FormatInt(parent, 10) + "”).",
			})
			return
		}
		minRep, ok := ones("min_rep_quests")
		if !ok {
			return
		}
		if one("min_rep_quests") != "" && minRep < 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "invalid_min_rep_quests", "detail": "min_rep_quests must be an integer >= 0 (got “" + strconv.FormatInt(minRep, 10) + "”).",
			})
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
		factionID, ok := ones("faction")
		if !ok {
			return
		}
		if one("faction") != "" && factionID < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "invalid_faction", "detail": "faction must be an integer >= 1 (got “" + strconv.FormatInt(factionID, 10) + "”).",
			})
			return
		}
		conflictFilter, ok := parseReputationBoolParam(one("conflict"), "conflict", w)
		if !ok {
			return
		}
		inClientFilter, ok := parseReputationBoolParam(one("in_client"), "in_client", w)
		if !ok {
			return
		}
		if one("faction") != "" || conflictFilter != nil || inClientFilter != nil {
			filtered = true
		}
		searchQ := strings.ToLower(one("q"))
		if searchQ != "" {
			filtered = true
		}
		sortKey := one("sort")
		if sortKey == "" {
			sortKey = "id"
		}
		if sortKey != "id" && sortKey != "level" && sortKey != "title" {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": "invalid_sort", "detail": "Unknown sort “" + sortKey + "” for the quests view. Use one of: id, level, title.",
			})
			return
		}

		if lpg, isLive := store.(livePGStore); isLive && lpg.pool != nil {
			var factionPtr *int64
			if one("faction") != "" {
				f := factionID
				factionPtr = &f
			}
			qctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			pageQuests, totalCount, err := oracle2.QueryQuestReputationPage(qctx, lpg.pool, oracle2.QuestReputationFilter{
				FactionID: factionPtr,
				Conflict:  conflictFilter,
				InClient:  inClientFilter,
				Query:     searchQ,
				Sort:      sortKey,
				Page:      page,
				PageSize:  pageSize,
			})
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
				return
			}
			for _, row := range pageQuests {
				rows = append(rows, row)
			}
			prePagedTotal = &totalCount
		} else {
			all, err := store.QuestReputationRows(ctx)
			if err != nil {
				writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
				return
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
				if conflictFilter != nil && row.Conflict != *conflictFilter {
					continue
				}
				if inClientFilter != nil && row.InClient != *inClientFilter {
					continue
				}
				rows = append(rows, row)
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
			}
		}
	}

	total := len(rows)
	pages := 0
	if total > 0 {
		pages = (total + pageSize - 1) / pageSize
	}
	pageRows := []any{}
	if prePagedTotal != nil {
		total = *prePagedTotal
		if total > 0 {
			pages = (total + pageSize - 1) / pageSize
		}
		pageRows = rows
		if pageRows == nil {
			pageRows = []any{}
		}
	} else if !platform.PageOffsetOverflows(page, pageSize) {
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

// parseReputationBoolParam parses OpenAPI 0/1 reputation flags (also accepting
// true/false) and writes 400 invalid_<key> on any other non-empty value.
func parseReputationBoolParam(raw, key string, w http.ResponseWriter) (*bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return nil, true
	case "1", "true":
		v := true
		return &v, true
	case "0", "false":
		v := false
		return &v, true
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "invalid_" + key, "detail": key + " must be 0 or 1 (got “" + raw + "”).",
		})
		return nil, false
	}
}
