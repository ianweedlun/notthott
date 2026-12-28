package apiv1

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

func handleSearch(w http.ResponseWriter, r *http.Request) {
	cfg := getConfig(r.Context())
	if !cfg.Limiter.allow("search", cfg.SearchRateLimit) {
		w.Header().Set("Retry-After", "1")
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "rate_limited", "retry_after": 1})
		return
	}
	q := r.URL.Query().Get("q")
	if err := oracle2.ValidateSearchQuery(q); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_query", "query must be valid UTF-8 without NUL bytes")
		return
	}
	if strings.TrimSpace(q) == "" {
		writeError(w, http.StatusBadRequest, "query_required", "")
		return
	}
	limit := 20
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_limit"})
			return
		}
		if v < 1 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "limit_out_of_range", "min": 1, "max": 20})
			return
		}
		if v > 20 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "limit_exceeds_max", "max": 20})
			return
		}
		limit = v
	}
	store, ok := resolveStore(r.Context())
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	page, err := store.Search(r.Context(), q, limit)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
		return
	}
	results := make([]map[string]any, 0, len(page.Hits))
	for _, h := range page.Hits {
		idVal, _ := strconv.ParseInt(h.ID, 10, 64)
		path := oracle2.KindHref(h.Kind, h.ID)
		if path == "" {
			path = "/" + h.Kind + "s/" + h.ID
		}
		var quality any
		if h.QualityID != nil {
			quality = *h.QualityID
		}
		var icon any
		if h.IconID != nil {
			icon = *h.IconID
		}
		results = append(results, map[string]any{
			"kind":       h.Kind,
			"id":         idVal,
			"name":       h.Name,
			"path":       path,
			"quality_id": quality,
			"icon_id":    icon,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"query":   q,
		"limit":   limit,
		"count":   len(results),
		"total":   page.Total,
		"capped":  page.Total > int64(len(results)),
		"results": results,
	})
}

func handleBrowseList(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		store, ok := resolveStore(r.Context())
		if !ok {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		q := r.URL.Query()
		one := func(key string) string { return strings.TrimSpace(q.Get(key)) }
		var errs []string
		page, pageSize := 1, 50
		if raw := one("page"); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 {
				errs = append(errs, "page must be a positive whole number")
			} else {
				page = v
			}
		}
		if raw := one("page_size"); raw != "" {
			v, err := strconv.Atoi(raw)
			if err != nil || v < 1 || v > 100 {
				errs = append(errs, "page_size must be a whole number between 1 and 100")
			} else {
				pageSize = v
			}
		}
		f := oracle2.BrowseFilter{Query: one("q"), Page: page, PageSize: pageSize}
		filters := map[string]any{}
		if f.Query != "" {
			filters["q"] = f.Query
		}
		parseSelect := func(key string) string {
			raw := one(key)
			if raw == "" {
				return ""
			}
			if raw == "unknown" {
				filters[key] = "unknown"
				return raw
			}
			if _, err := strconv.Atoi(raw); err != nil {
				errs = append(errs, key+" must be a whole number or 'unknown'")
				return ""
			}
			filters[key] = raw
			return raw
		}
		parseLevel := func(key string) *int {
			raw := one(key)
			if raw == "" {
				return nil
			}
			v, err := strconv.Atoi(raw)
			if err != nil || v < 0 {
				errs = append(errs, key+" must be a non-negative whole number")
				return nil
			}
			if kind == "quest" && v > 60 {
				v = 60
			}
			filters[key] = v
			return &v
		}
		switch kind {
		case "item":
			f.Quality = parseSelect("quality")
			f.Slot = parseSelect("slot")
			if raw := one("class"); raw != "" {
				v, err := strconv.Atoi(raw)
				if err != nil || v < 0 {
					errs = append(errs, "class must be a non-negative whole number")
				} else {
					f.Class = strconv.Itoa(v)
					filters["class"] = f.Class
				}
			}
		case "quest":
			f.Zone = parseSelect("zone")
			f.Side = parseSelect("side")
			if one("level_unknown") == "unknown" {
				f.LevelUnknown = true
				filters["level_unknown"] = "unknown"
			}
		}
		f.LevelMin = parseLevel("level_min")
		f.LevelMax = parseLevel("level_max")
		if len(errs) > 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_filters", "errors": errs})
			return
		}
		queryFilter := f
		if platform.PageOffsetOverflows(page, pageSize) {
			queryFilter.Page = 1
		}
		type buildInfoResult struct {
			info BuildInfo
			err  error
		}
		var biCh chan buildInfoResult
		if kind == "item" {
			// Fetch build pin concurrently with the browse query (item kind only)
			// so the pin gate adds no serial MAX(target_build) latency.
			biCh = make(chan buildInfoResult, 1)
			go func() {
				if pool := platform.PoolFromContext(r.Context()); pool != nil {
					m, berr := oracle2.QueryBuildMeta(r.Context(), pool)
					biCh <- buildInfoResult{info: BuildInfo{Version: m.TargetBuild}, err: berr}
					return
				}
				info, berr := store.BuildInfo(r.Context())
				biCh <- buildInfoResult{info: info, err: berr}
			}()
		}
		res, err := store.Browse(r.Context(), kind, queryFilter)
		if err != nil {
			writeError(w, http.StatusServiceUnavailable, "unavailable", "database unavailable")
			return
		}
		lastPage := 1
		if res.Total > 0 {
			lastPage = int((res.Total + int64(pageSize) - 1) / int64(pageSize))
		}
		if page > lastPage {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"error": "page_not_found", "page": page, "last_page": lastPage, "total": res.Total,
			})
			return
		}
		plural := "items"
		if kind == "quest" {
			plural = "quests"
		}
		results := make([]map[string]any, 0, len(res.Rows))
		for _, row := range res.Rows {
			idVal, _ := strconv.ParseInt(row.ID, 10, 64)
			hit := map[string]any{
				"id":   idVal,
				"path": fmt.Sprintf("/%s/%s", plural, row.ID),
			}
			if row.Name == "" {
				hit["name"] = nil
			} else {
				hit["name"] = row.Name
			}
			var parts []string
			if kind == "item" {
				if row.Level != nil {
					parts = append(parts, fmt.Sprintf("iLvl %d", *row.Level))
				}
				if row.Slot != nil {
					parts = append(parts, render.DecodeInventoryType(*row.Slot))
				}
				if row.Quality != nil {
					parts = append(parts, render.DecodeQuality(*row.Quality))
				}
				if row.Quality != nil {
					hit["quality_id"] = *row.Quality
				} else {
					hit["quality_id"] = nil
				}
				if row.Level != nil {
					hit["item_level"] = *row.Level
				} else {
					hit["item_level"] = nil
				}
				if row.Slot != nil {
					hit["slot_id"] = *row.Slot
				} else {
					hit["slot_id"] = nil
				}
				hit["class_id"] = nil
			} else {
				if row.Level != nil {
					parts = append(parts, fmt.Sprintf("Lvl %d", *row.Level))
				}
				if row.Side != nil {
					if lbl, ok := render.DecodeQuestSide(*row.Side); ok {
						parts = append(parts, lbl)
					}
				}
				if row.ZoneID != nil {
					parts = append(parts, fmt.Sprintf("Zone %d", *row.ZoneID))
				}
				if row.ZoneID != nil {
					hit["zone_id"] = *row.ZoneID
				} else {
					hit["zone_id"] = nil
				}
				if row.Level != nil {
					hit["level"] = *row.Level
				} else {
					hit["level"] = nil
				}
				if row.Side != nil {
					hit["side"] = *row.Side
				} else {
					hit["side"] = nil
				}
			}
			hit["detail"] = strings.Join(parts, " · ")
			results = append(results, hit)
		}
		payload := map[string]any{
			"kind":      kind,
			"filters":   filters,
			"page":      page,
			"page_size": pageSize,
			"total":     res.Total,
			"pages":     lastPage,
			"count":     len(results),
			"results":   results,
		}
		if kind == "item" {
			servedV, servedKey := "", ""
			bi := <-biCh
			if bi.err == nil {
				servedV, servedKey = bi.info.Version, bi.info.BuildKey
			}
			ids := make([]string, 0, len(res.Rows))
			for _, row := range res.Rows {
				ids = append(ids, row.ID)
			}
			dr := records.LookupItemDiffs(r.Context(), servedV, servedKey, ids)
			payload["diff_status"] = dr.Status
			if dr.Pair != nil {
				payload["diff_build_pair"] = dr.Pair
			}
			if dr.Status == records.ItemDiffStatusOK {
				for i, row := range res.Rows {
					v := dr.VerdictFor(row.ID)
					results[i]["diff_verdict"] = v.Verdict
					if v.Verdict == records.ItemVerdictChanged {
						cf := v.ChangedFields
						if cf == nil {
							cf = []string{}
						}
						results[i]["changed_fields"] = cf
					}
				}
			}
		}
		writeJSON(w, http.StatusOK, payload)
	}
}
