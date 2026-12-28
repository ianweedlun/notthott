package layerindex

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Routes exports the layer index routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/vendors", Handler: handleVendors},
		{Method: http.MethodGet, Pattern: "/trainers", Handler: handleTrainers},
		{Method: http.MethodGet, Pattern: "/trainers/in_place", Handler: handleTrainersInPlace},
		{Method: http.MethodGet, Pattern: "/trainers/{id}", Handler: handleTrainerDetail},
		{Method: http.MethodGet, Pattern: "/rares", Handler: handleRareIndex},
		{Method: http.MethodGet, Pattern: "/rares/{id}", Handler: handleRareDetail},
	}
}

// IndexRow is one rendered row in a layer index. Cells holds the already
// formatted body cells (everything after the name cell).
type IndexRow struct {
	ID    int64
	Href  string
	Name  string
	Cells []string
}

// FilterOption is one option in a bfilters select, backed by real rows.
type FilterOption struct {
	Value string
	Label string
}

// IndexVM is the data for one layer index page.
type IndexVM struct {
	Kind            string // "vendors" | "trainers"
	Meta            render.PageMeta
	Title           string
	NameHeader      string
	Headers         []string
	Notes           [][]string
	Lead            string
	Attribution     string
	Rows            []IndexRow
	Total           int64
	Page            int
	PageSize        int
	Start, End      int64
	PrevHref        string
	NextHref        string
	Query           string
	Tier            string
	HasFilters      bool
	TierOptions     []FilterOption
	Zone            string
	ZoneOptions     []FilterOption
	Unavailable     bool
	UnavailableCode string
	UnavailableMsg  string
}

// IndexStore abstracts the layer index queries and build metadata for unit
// tests. Production wires the pool/sqlite-backed implementation below.
type IndexStore interface {
	BuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	VendorsIndex(ctx context.Context, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error)
	TrainersIndex(page, pageSize int) ([]oracle2.TrainerIndexRow, int64, error)
}

type poolIndexStore struct{ pool *pgxpool.Pool }

func (s poolIndexStore) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.QueryBuildMeta(ctx, s.pool)
}

func (s poolIndexStore) VendorsIndex(ctx context.Context, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error) {
	return s.VendorsIndexFiltered(ctx, "", page, pageSize)
}

// vendorFilterStore is the optional name-filter-capable vendor store. The
// production poolIndexStore implements it with parameterized SQL ILIKE so both
// the row page and the count come from the same filtered set.
type vendorFilterStore interface {
	VendorsIndexFiltered(ctx context.Context, q string, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error)
}

// VendorsIndexFiltered mirrors oracle2.QueryVendorsIndex's column projection and
// npc_id ordering, adding an optional parameterized vendor-name ILIKE filter.
func (s poolIndexStore) VendorsIndexFiltered(ctx context.Context, q string, page, pageSize int) ([]oracle2.VendorIndexRow, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 60
	}
	q = strings.TrimSpace(q)
	const whereVendor = `
 WHERE e.kind = 'vendor'
   AND ($1 = '' OR EXISTS (
       SELECT 1 FROM public.v_field_provenance vn
        WHERE vn.kind = e.kind AND vn.entity_id = e.id
          AND vn.property = 'name'
          AND (vn.value_json #>> '{}') ILIKE '%' || $1 || '%'
   ))`
	var total int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*)::bigint FROM public.entities e`+whereVendor, q).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count vendors: %w", err)
	}
	rows, err := s.pool.Query(ctx, `
SELECT e.id,
       COALESCE(MAX(CASE WHEN v.property = 'name' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'entries_count' THEN v.value_json #>> '{}' END), '0'),
       COALESCE(MAX(CASE WHEN v.property = 'distinct_items' THEN v.value_json #>> '{}' END), '0'),
       COALESCE(MAX(CASE WHEN v.property = 'visits' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'sources' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'last_seen' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'repairs' THEN v.value_json #>> '{}' END), 'false'),
       COALESCE(MAX(CASE WHEN v.property = 'positions' THEN COALESCE(jsonb_array_length((CASE WHEN jsonb_typeof(v.value_json) = 'array' THEN v.value_json ELSE '[]'::jsonb END)), 0)::text END), '0'),
       COALESCE(MAX(v.layer), ''),
       COALESCE(MAX(v.target_build), '')
  FROM public.entities e
  LEFT JOIN public.v_field_provenance v
    ON v.kind = e.kind AND v.entity_id = e.id`+whereVendor+`
 GROUP BY e.id
 ORDER BY (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC
 LIMIT $2 OFFSET $3`, q, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("query vendors index: %w", err)
	}
	defer rows.Close()

	var out []oracle2.VendorIndexRow
	for rows.Next() {
		var idStr, name, entries, distinct, visits, sources, lastSeen, repairs, pos, layer, build string
		if err := rows.Scan(&idStr, &name, &entries, &distinct, &visits, &sources,
			&lastSeen, &repairs, &pos, &layer, &build); err != nil {
			return nil, 0, fmt.Errorf("scan vendor index: %w", err)
		}
		id, _ := strconv.ParseInt(idStr, 10, 64)
		out = append(out, oracle2.VendorIndexRow{
			NPCID:         id,
			Name:          nilIfEmpty(name),
			EntriesCount:  parseInt64Default(entries),
			DistinctItems: parseInt64Default(distinct),
			Visits:        optInt64Ptr(visits),
			Sources:       optInt64Ptr(sources),
			LastSeen:      nilIfEmpty(lastSeen),
			Repairs:       repairs == "true",
			PositionsCnt:  parseInt64Default(pos),
			Layer:         layer,
			TargetBuild:   nilIfEmpty(build),
		})
	}
	return out, total, rows.Err()
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func optInt64Ptr(s string) *int64 {
	if s == "" {
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

func parseInt64Default(s string) int64 {
	if n := optInt64Ptr(s); n != nil {
		return *n
	}
	return 0
}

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

type indexStoreKey struct{}

// WithIndexStore attaches a custom IndexStore to ctx (for unit tests).
func WithIndexStore(ctx context.Context, s IndexStore) context.Context {
	return context.WithValue(ctx, indexStoreKey{}, s)
}

func getIndexStore(ctx context.Context) (IndexStore, bool) {
	if s, ok := ctx.Value(indexStoreKey{}).(IndexStore); ok && s != nil {
		return s, true
	}
	return nil, false
}

// indexLastPage is the number of the last page for a total/page-size pair.
// An empty index still has a valid page 1 (matching the API last_page rule).
func indexLastPage(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

func indexMeta(ctx context.Context, store IndexStore) (render.PageMeta, bool) {
	meta, err := store.BuildMeta(ctx)
	if err != nil {
		return render.PageMeta{}, false
	}
	return render.PageMeta{Title: "Notthott", Build: meta.TargetBuild, StatementCount: meta.StatementCount}, true
}

func writeOutOfRange(w http.ResponseWriter, r *http.Request, meta render.PageMeta, kind, title string, page, lastPage int, validHref string, hasRecords bool) {
	meta.Title = title
	meta.FullTitle = false
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_ = OutOfRangePage(meta, kind, title, page, lastPage, validHref, hasRecords).Render(r.Context(), w)
}

func parseIndexPage(r *http.Request) (page, pageSize int) {
	// House 800-reading cap: the vendor/trainer indexes default and cap at 60
	// rows per page so the rendered index stays within the universal cap.
	page, pageSize = 1, 60
	if raw := strings.TrimSpace(r.URL.Query().Get("page")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			page = v
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("page_size")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 && v <= 60 {
			pageSize = v
		}
	}
	return page, pageSize
}

func indexHref(kind string, page, pageSize int) string {
	return indexFilterHref(kind, page, pageSize, "", "", "")
}

func indexFilterHref(kind string, page, pageSize int, q, tier, zone string) string {
	v := url.Values{}
	v.Set("page", strconv.Itoa(page))
	v.Set("page_size", strconv.Itoa(pageSize))
	if q != "" {
		v.Set("q", q)
	}
	if tier != "" {
		v.Set("tier", tier)
	}
	if zone != "" {
		v.Set("zone", zone)
	}
	return "/" + kind + "?" + v.Encode()
}

func indexPlaceholder(kind string) string {
	if kind == "trainers" {
		return "Trainer name…"
	}
	return "Vendor name…"
}

func nameOr(name string, id int64) string {
	if strings.TrimSpace(name) == "" {
		return fmt.Sprintf("Entity %d", id)
	}
	return name
}

func optInt64(v *int64) string {
	if v == nil {
		return "—"
	}
	return strconv.FormatInt(*v, 10)
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func newVM(kind, title, nameHeader string, headers []string, notes [][]string, lead, attribution string, total int64, page, pageSize int) IndexVM {
	vm := IndexVM{
		Kind:        kind,
		Title:       title,
		NameHeader:  nameHeader,
		Headers:     headers,
		Notes:       notes,
		Lead:        lead,
		Attribution: attribution,
		Total:       total,
		Page:        page,
		PageSize:    pageSize,
		Rows:        make([]IndexRow, 0, pageSize),
	}
	setIndexNav(&vm, "", "", "")
	return vm
}

// setIndexWindow computes Start/End from the rows actually rendered on this
// page, never before appendRows runs. Callers only render the counter when
// len(vm.Rows) > 0.
func setIndexWindow(vm *IndexVM) {
	if len(vm.Rows) == 0 {
		vm.Start, vm.End = 0, 0
		return
	}
	start := int64((vm.Page-1)*vm.PageSize) + 1
	end := start + int64(len(vm.Rows)) - 1
	if end > vm.Total {
		end = vm.Total
	}
	vm.Start, vm.End = start, end
}

func setIndexNav(vm *IndexVM, q, tier, zone string) {
	vm.PrevHref, vm.NextHref = "", ""
	if vm.Page > 1 {
		vm.PrevHref = indexFilterHref(vm.Kind, vm.Page-1, vm.PageSize, q, tier, zone)
	}
	if int64(vm.Page*vm.PageSize) < vm.Total {
		vm.NextHref = indexFilterHref(vm.Kind, vm.Page+1, vm.PageSize, q, tier, zone)
	}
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

func appendVendorRows(vm *IndexVM, rows []oracle2.VendorIndexRow) {
	for _, r := range rows {
		vm.Rows = append(vm.Rows, IndexRow{
			ID:   r.NPCID,
			Href: "/vendors/" + strconv.FormatInt(r.NPCID, 10),
			Name: nameOr(derefString(r.Name), r.NPCID),
			Cells: []string{
				render.FormatInt(r.EntriesCount),
				render.FormatInt(r.DistinctItems),
				optInt64(r.Visits) + " / " + optInt64(r.Sources),
				orDash(derefString(r.LastSeen)),
				"world:eglink",
			},
		})
	}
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

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// handleVendors serves /vendors: the EG Link vendor index from the statement
// model's vendor kind.
func handleVendors(w http.ResponseWriter, r *http.Request) {
	store, ok := getIndexStore(r.Context())
	if !ok {
		pool := platform.PoolFromContext(r.Context())
		if pool == nil {
			writeUnavailable(w, r, "vendors", "Vendors unavailable", "vendor_layer_unavailable",
				"Vendor stock unavailable (vendor_layer_unavailable) — the database pool is not configured.")
			return
		}
		store = poolIndexStore{pool: pool}
	}
	page, pageSize := parseIndexPage(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	queryPage := page
	if platform.PageOffsetOverflows(page, pageSize) {
		queryPage = 1
	}
	var rows []oracle2.VendorIndexRow
	var total int64
	var err error
	if fs, ok := store.(vendorFilterStore); ok {
		rows, total, err = fs.VendorsIndexFiltered(r.Context(), q, queryPage, pageSize)
	} else {
		rows, total, err = store.VendorsIndex(r.Context(), queryPage, pageSize)
		if err == nil && q != "" {
			// Fallback for IndexStore stubs without SQL name filtering.
			needle := strings.ToLower(q)
			kept := make([]oracle2.VendorIndexRow, 0, len(rows))
			for _, row := range rows {
				if strings.Contains(strings.ToLower(nameOr(derefString(row.Name), row.NPCID)), needle) {
					kept = append(kept, row)
				}
			}
			rows = kept
			total = int64(len(kept))
		}
	}
	if err != nil {
		writeUnavailable(w, r, "vendors", "Vendors unavailable", "vendor_layer_unavailable",
			"Vendor stock unavailable (vendor_layer_unavailable) — the statement model carries no vendor layer in this build.")
		return
	}
	lastPage := indexLastPage(total, pageSize)
	if page > lastPage {
		meta, ok := indexMeta(r.Context(), store)
		if !ok {
			writeUnavailable(w, r, "vendors", "Vendors unavailable", "vendor_layer_unavailable",
				"Vendor stock unavailable — the build metadata could not be read.")
			return
		}
		writeOutOfRange(w, r, meta, "vendors", "Vendors", page, lastPage, indexFilterHref("vendors", lastPage, pageSize, q, "", ""), total > 0)
		return
	}
	if total == 0 && q == "" {
		writeUnavailable(w, r, "vendors", "Vendors unavailable", "vendor_layer_unavailable",
			"Vendor stock unavailable (vendor_layer_unavailable) — the statement model carries no vendor layer in this build.")
		return
	}
	meta, ok := indexMeta(r.Context(), store)
	if !ok {
		writeUnavailable(w, r, "vendors", "Vendors unavailable", "vendor_layer_unavailable",
			"Vendor stock unavailable — the build metadata could not be read.")
		return
	}
	vm := newVM("vendors", "Vendors", "Vendor",
		[]string{"Stock entries", "Distinct items", "Visits / players", "Last seen", "world:eglink"},
		[][]string{
			{"vendor", "One row in the statement model's vendor kind (world:eglink)."},
			{"stock entries / distinct items", "Per-vendor recorded entry and distinct-item counts."},
			{"visits / players", "Per-record visit and player-source counts."},
			{"completeness", "A sparse sample, not a complete vendor census; the client export has no NPC vendor stock table in this export's census."},
		},
		fmt.Sprintf("%s vendors recorded by players through EG Link (build %s; a sparse sample, not a complete vendor census).", render.FormatInt(total), orDash(meta.Build)),
		vendorsAttribution(), total, page, pageSize)
	vm.Meta = meta
	vm.Query = q
	vm.HasFilters = q != ""
	setIndexNav(&vm, q, "", "")
	appendVendorRows(&vm, rows)
	setIndexWindow(&vm)
	renderIndex(w, r, vm)
}

func vendorsAttribution() string {
	return "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0. Reformatted into SQLite; no values altered."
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
		meta, ok := indexMeta(r.Context(), store)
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
	meta, ok := indexMeta(r.Context(), store)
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

// renderIndex writes the index page (or the honest 503 when unavailable).
// HX-Request returns only the #browse-results fragment, matching house browse.
func renderIndex(w http.ResponseWriter, r *http.Request, vm IndexVM) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if vm.Unavailable {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = LayerPage(vm).Render(r.Context(), w)
		return
	}
	if r.Header.Get("HX-Request") == "true" {
		_ = BrowseResults(vm).Render(r.Context(), w)
		return
	}
	_ = LayerPage(vm).Render(r.Context(), w)
}

// writeUnavailable renders an honest 503 for a layer the build does not carry.
func writeUnavailable(w http.ResponseWriter, r *http.Request, kind, title, code, msg string) {
	vm := IndexVM{
		Kind:            kind,
		Title:           title,
		NameHeader:      "—",
		Headers:         []string{"—"},
		Notes:           [][]string{{"layer unavailable", msg}},
		Lead:            title,
		Unavailable:     true,
		UnavailableCode: code,
		UnavailableMsg:  msg,
		Total:           0,
		Page:            1,
		PageSize:        200,
	}
	if pool := platform.PoolFromContext(r.Context()); pool != nil {
		if meta, err := oracle2.QueryBuildMeta(r.Context(), pool); err == nil {
			vm.Meta = render.PageMeta{Title: title, Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		}
	}
	renderIndex(w, r, vm)
}
