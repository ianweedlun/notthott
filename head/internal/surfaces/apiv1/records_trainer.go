package apiv1

import (
	"context"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"net/http"
	"strconv"
	"strings"
)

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
	writeRecordJSON(w, r, http.StatusOK, payload)
}
