package apiv1

import (
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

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
	writeRecordJSON(w, r, http.StatusOK, out)
}
