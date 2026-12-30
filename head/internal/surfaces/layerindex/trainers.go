package layerindex

import (
	"fmt"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

func (s poolIndexStore) TrainersIndex(page, pageSize int) ([]oracle2.TrainerIndexRow, int64, error) {
	return oracle2.QueryTrainersIndex(page, pageSize)
}

// TrainerZoneMembership is the optional zone-filter capability of an IndexStore:
// the held trainer layer's npc_id -> area membership (positions resolved through
// oracle_zone_levels). Production poolIndexStore implements it; a stub without
// it answers an explicit zone filter with an honest 503 rather than ignoring the
// parameter.
type trainerZoneMembershipStore interface {
	TrainerZoneMembership() (map[int64]map[int64]struct{}, error)
}

func (s poolIndexStore) TrainerZoneMembership() (map[int64]map[int64]struct{}, error) {
	return oracle2.QueryTrainerZoneMembership()
}

// TrainersUnion serves the union trainer index from the same query as
// /api/v1/trainers so page rows, order, and group counts match the API.
func (s poolIndexStore) TrainersUnion(page, pageSize int) (*oracle2.TrainerIndexAPI, error) {
	return oracle2.QueryTrainersIndexAPI(page, pageSize)
}

// trainerUnionStore is the optional union-capable trainer store. Production
// poolIndexStore implements it; legacy IndexStore-only stubs still satisfy
// IndexStore and fall back through TrainersIndex.
type trainerUnionStore interface {
	TrainersUnion(page, pageSize int) (*oracle2.TrainerIndexAPI, error)
}

// trainerZoneOptions lists every area with at least one mapped trainer position
// (from the membership map), plus the current zone when it has no rows so the
// select always reflects the active filter. Options are sorted by area id and
// labeled like the record page's "Zone #<id>" rendering.
func trainerZoneOptions(membership map[int64]map[int64]struct{}, current oracle2.TrainerZone) []FilterOption {
	areas := map[int64]struct{}{}
	for _, set := range membership {
		for areaID := range set {
			areas[areaID] = struct{}{}
		}
	}
	keys := make([]int64, 0, len(areas))
	for areaID := range areas {
		keys = append(keys, areaID)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	opts := make([]FilterOption, 0, len(keys)+1)
	for _, areaID := range keys {
		opts = append(opts, FilterOption{
			Value: strconv.FormatInt(areaID, 10),
			Label: fmt.Sprintf("Zone #%d", areaID),
		})
	}
	if current.IsArea() {
		value := strconv.FormatInt(current.AreaID, 10)
		found := false
		for _, opt := range opts {
			if opt.Value == value {
				found = true
				break
			}
		}
		if !found {
			opts = append(opts, FilterOption{Value: value, Label: fmt.Sprintf("Zone #%d", current.AreaID)})
		}
	}
	return opts
}

// zoneString renders the active zone filter for hrefs; the zero value renders
// as "" so unfiltered pagination links keep their exact existing query shape.
func zoneString(zone oracle2.TrainerZone, hasZone bool) string {
	if !hasZone {
		return ""
	}
	return zone.String()
}

// writeInvalidZone answers 400 invalid_filter for a non-integer, non-"unknown"
// zone value on the HTML browse, so the filter fails loudly instead of silently
// ignoring the parameter. The message is static and never echoes the raw input.
func writeInvalidZone(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	fmt.Fprint(w, `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Invalid filter</title></head>
<body><main><h1>Invalid filter</h1><p><b>invalid_filter</b> — zone must be a whole number or "unknown".</p>
<p><a href="/trainers">Back to trainers</a></p></main></body></html>`)
}

func appendTrainerRows(vm *IndexVM, rows []oracle2.TrainerIndexAPIRow) {
	for _, r := range rows {
		vm.Rows = append(vm.Rows, IndexRow{
			ID:   r.NPCID,
			Href: "/trainers/" + strconv.FormatInt(r.NPCID, 10),
			Name: nameOr(derefString(r.Name), r.NPCID),
			Cells: []string{
				orDash(derefString(r.CjberClass)),
				render.FormatInt(int64(len(r.CjberSetIDs))),
				optInt64(r.ServicesCount),
				orDash(derefString(r.LastSeen)),
				trainerTierLabel(r),
			},
		})
	}
}

// trainerTierLabel derives the badge from the API row's EG flag and per-row
// layers — never from the hard-coded TrainerIndexRow.Layer column.
func trainerTierLabel(r oracle2.TrainerIndexAPIRow) string {
	hasCJBER := r.CjberClass != nil || len(r.CjberSetIDs) > 0
	for _, l := range r.Layers {
		if l == "annot:cjber" {
			hasCJBER = true
		}
	}
	if r.EGRecorded {
		if hasCJBER {
			return "EG+cjber"
		}
		return "EG"
	}
	if hasCJBER {
		return "cjber"
	}
	return "—"
}

// legacyTrainersAPI adapts IndexStore-only stubs that implement only the older
// TrainersIndex method; production uses poolIndexStore.TrainersUnion above.
func legacyTrainersAPI(store IndexStore, page, pageSize int) (*oracle2.TrainerIndexAPI, error) {
	rows, total, err := store.TrainersIndex(page, pageSize)
	if err != nil {
		return nil, err
	}
	out := &oracle2.TrainerIndexAPI{
		Kind: "trainer_index", Total: total, Page: page, PageSize: pageSize,
		Rows: make([]oracle2.TrainerIndexAPIRow, 0, len(rows)),
	}
	for _, r := range rows {
		name := r.Name
		row := oracle2.TrainerIndexAPIRow{
			NPCID: r.NPCID, Name: &name, EGRecorded: true,
			ServicesCount: &r.ServicesCount, LastSeen: nil,
			Layers: []string{"world:eglink"},
		}
		if r.LastSeen != "" {
			ls := r.LastSeen
			row.LastSeen = &ls
		}
		out.Rows = append(out.Rows, row)
	}
	out.Groups.Recorded = total
	out.Groups.Union = total
	return out, nil
}

// fetchTrainerPage reads one page through the union store (or legacy fallback).
func fetchTrainerPage(store IndexStore, page, pageSize int) (*oracle2.TrainerIndexAPI, error) {
	if us, ok := store.(trainerUnionStore); ok {
		return us.TrainersUnion(page, pageSize)
	}
	return legacyTrainersAPI(store, page, pageSize)
}

// loadAllTrainerRows loads every trainer row in deterministic npc_id order
// (pages of 200) so tier facet options and Go-side q/tier filters read the full
// result set rather than only page 1.
func loadAllTrainerRows(store IndexStore) ([]oracle2.TrainerIndexAPIRow, error) {
	const chunk = 200
	var all []oracle2.TrainerIndexAPIRow
	for p := 1; p <= 200; p++ {
		api, err := fetchTrainerPage(store, p, chunk)
		if err != nil {
			return nil, err
		}
		if api == nil {
			return nil, fmt.Errorf("nil trainer page")
		}
		all = append(all, api.Rows...)
		if len(api.Rows) < chunk || int64(len(all)) >= api.Total {
			break
		}
	}
	return all, nil
}

func trainerTierOptions(all []oracle2.TrainerIndexAPIRow) []FilterOption {
	counts := map[string]int{}
	for _, r := range all {
		counts[trainerTierLabel(r)]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	opts := make([]FilterOption, 0, len(keys))
	for _, k := range keys {
		opts = append(opts, FilterOption{
			Value: k,
			Label: fmt.Sprintf("%s (%s)", k, render.FormatInt(int64(counts[k]))),
		})
	}
	return opts
}

// handleTrainers serves /trainers: the EG Link trainer index from the pinned
// held oracle export.
func handleTrainers(w http.ResponseWriter, r *http.Request) {
	store, ok := getIndexStore(r.Context())
	if !ok {
		pool := platform.PoolFromContext(r.Context())
		if pool == nil {
			writeUnavailable(w, r, "trainers", "Trainers unavailable", "trainer_layer_unavailable",
				"Trainer layer unavailable — the database pool is not configured.")
			return
		}
		store = poolIndexStore{pool: pool}
	}
	page, pageSize := parseIndexPage(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	tier := strings.TrimSpace(r.URL.Query().Get("tier"))
	zoneRaw := strings.TrimSpace(r.URL.Query().Get("zone"))
	var zone oracle2.TrainerZone
	hasZone := false
	if zoneRaw != "" {
		parsed, ok := oracle2.ParseTrainerZone(zoneRaw)
		if !ok {
			writeInvalidZone(w)
			return
		}
		zone, hasZone = parsed, true
	}
	hasFilters := q != "" || tier != "" || hasZone
	queryPage := page
	if platform.PageOffsetOverflows(page, pageSize) {
		queryPage = 1
	}
	var api *oracle2.TrainerIndexAPI
	var err error
	if us, ok := store.(trainerUnionStore); ok {
		api, err = us.TrainersUnion(queryPage, pageSize)
	} else {
		api, err = legacyTrainersAPI(store, queryPage, pageSize)
	}
	if err != nil || api == nil {
		writeUnavailable(w, r, "trainers", "Trainers unavailable", "trainer_layer_unavailable",
			"Trainer layer unavailable (trainer_layer_unavailable) — the pinned held oracle export carries no trainer layer in this build.")
		return
	}
	allRows, err := loadAllTrainerRows(store)
	if err != nil {
		writeUnavailable(w, r, "trainers", "Trainers unavailable", "trainer_layer_unavailable",
			"Trainer layer unavailable (trainer_layer_unavailable) — the pinned held oracle export carries no trainer layer in this build.")
		return
	}
	tierOpts := trainerTierOptions(allRows)

	var membership map[int64]map[int64]struct{}
	ms, hasMembership := store.(trainerZoneMembershipStore)
	if hasMembership {
		membership, err = ms.TrainerZoneMembership()
		if err != nil {
			writeUnavailable(w, r, "trainers", "Trainers unavailable", "trainer_zone_unavailable",
				"Trainer zone mapping unavailable (trainer_zone_unavailable) — the pinned held oracle export could not be read.")
			return
		}
	} else if hasZone {
		writeUnavailable(w, r, "trainers", "Trainers unavailable", "trainer_zone_filter_unavailable",
			"Trainer zone filtering is unavailable in this build's store.")
		return
	}

	total := api.Total
	pageRows := api.Rows
	filteredRows := allRows
	if hasFilters {
		needle := strings.ToLower(q)
		filtered := make([]oracle2.TrainerIndexAPIRow, 0, len(allRows))
		for _, row := range allRows {
			if q != "" && !strings.Contains(strings.ToLower(nameOr(derefString(row.Name), row.NPCID)), needle) {
				continue
			}
			if tier != "" && trainerTierLabel(row) != tier {
				continue
			}
			if hasZone && !oracle2.TrainerInZone(row.NPCID, zone, membership) {
				continue
			}
			filtered = append(filtered, row)
		}
		filteredRows = filtered
		total = int64(len(filtered))
		start := (queryPage - 1) * pageSize
		if start > len(filtered) {
			start = len(filtered)
		}
		end := start + pageSize
		if end > len(filtered) {
			end = len(filtered)
		}
		pageRows = filtered[start:end]
	}

	lastPage := indexLastPage(total, pageSize)
	if page > lastPage {
		meta, ok := indexMeta(r.Context(), store, "Trainers")
		if !ok {
			writeUnavailable(w, r, "trainers", "Trainers unavailable", "trainer_layer_unavailable",
				"Trainer layer unavailable — the build metadata could not be read.")
			return
		}
		writeOutOfRange(w, r, meta, "trainers", "Trainers", page, lastPage, indexFilterHref("trainers", lastPage, pageSize, q, tier, zoneString(zone, hasZone)), total > 0)
		return
	}
	if total == 0 && !hasFilters {
		writeUnavailable(w, r, "trainers", "Trainers unavailable", "trainer_layer_unavailable",
			"Trainer layer unavailable (trainer_layer_unavailable) — the pinned held oracle export carries no trainer layer in this build.")
		return
	}
	meta, ok := indexMeta(r.Context(), store, "Trainers")
	if !ok {
		writeUnavailable(w, r, "trainers", "Trainers unavailable", "trainer_layer_unavailable",
			"Trainer layer unavailable — the build metadata could not be read.")
		return
	}
	g := api.Groups
	leadTotal := api.Total
	if hasZone {
		g = oracle2.ComputeTrainerGroups(filteredRows, api.Groups.TrainerSets.Sets)
		leadTotal = int64(len(filteredRows))
	} else if hasFilters {
		leadTotal = int64(len(allRows))
		if g.Union > 0 {
			leadTotal = g.Union
		}
	}
	lead := fmt.Sprintf("%s trainers across the EG Link and cjber union (build %s): %s EG-recorded, %s class trainers, %s set NPCs in %s sets, %s union (%s class/set overlap, %s EG and cjber overlap). Class and set counts are class-level, not per-NPC; the cjber tier is server-derived, low confidence.",
		render.FormatInt(leadTotal), orDash(meta.Build), render.FormatInt(g.Recorded), render.FormatInt(g.ClassTrainers),
		render.FormatInt(g.TrainerSets.NPCs), render.FormatInt(g.TrainerSets.Sets), render.FormatInt(g.Union),
		render.FormatInt(g.Overlap), render.FormatInt(g.EgCjberOverlap))
	attr := strings.TrimSpace(api.Attribution["world:eglink"] + " " + api.Attribution["annot:cjber"])
	if attr == "" {
		attr = trainersAttribution()
	}
	vm := newVM("trainers", "Trainers", "Trainer",
		[]string{"Class", "Sets", "EG services", "Last seen", "Tier"},
		[][]string{
			{"union", "Distinct NPCs in the union of the EG Link recorded tier (world:eglink) and the cjber annotation tier (annot:cjber) from the pinned held oracle export."},
			{"EG services", "Observed EG Link service count; em dash where the NPC is not EG-recorded."},
			{"Class / Sets", "cjber class and trainer-set membership count from set IDs (server-derived, low confidence; class-level, not per-NPC spell lists)."},
			{"Tier", "EG = recorded in world:eglink; cjber = annot:cjber tier only; EG+cjber = present in both layers."},
		},
		lead, attr, total, page, pageSize)
	// Narrow viewports keep Trainer, Class and Tier; the secondary columns stay
	// in the DOM for tests and desktop users without squeezing the name column.
	vm.CellClasses = []string{"li-nowrap", "li-num hidden md:table-cell", "li-num hidden md:table-cell", "li-date hidden md:table-cell", "li-nowrap"}
	vm.Meta = meta
	vm.Query = q
	vm.Tier = tier
	vm.HasFilters = hasFilters
	vm.TierOptions = tierOpts
	vm.Zone = zoneString(zone, hasZone)
	if hasMembership {
		vm.ZoneOptions = trainerZoneOptions(membership, zone)
	}
	setIndexNav(&vm, q, tier, vm.Zone)
	appendTrainerRows(&vm, pageRows)
	setIndexWindow(&vm)
	renderIndex(w, r, vm)
}

func trainersAttribution() string {
	return "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0. Reformatted into SQLite; no values altered."
}
