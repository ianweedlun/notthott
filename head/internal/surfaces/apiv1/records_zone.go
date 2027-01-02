package apiv1

import (
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"net/http"
	"strconv"
	"strings"
)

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
		writeRecordJSON(w, r, http.StatusNotFound, rec)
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
	writeRecordJSON(w, r, http.StatusOK, rec)
}
