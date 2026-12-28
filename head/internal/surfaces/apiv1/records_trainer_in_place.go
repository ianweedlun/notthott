package apiv1

import (
	"context"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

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
