package layerindex

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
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
		{Method: http.MethodGet, Pattern: "/trainers/{id}", Handler: handleTrainerDetail},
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
	return oracle2.QueryVendorsIndex(ctx, s.pool, page, pageSize)
}

func (s poolIndexStore) TrainersIndex(page, pageSize int) ([]oracle2.TrainerIndexRow, int64, error) {
	return oracle2.QueryTrainersIndex(page, pageSize)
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
	v := url.Values{}
	v.Set("page", strconv.Itoa(page))
	v.Set("page_size", strconv.Itoa(pageSize))
	return "/" + kind + "?" + v.Encode()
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
	if total > 0 {
		start := int64((page-1)*pageSize) + 1
		if start > total {
			start = total
		}
		end := start + int64(len(vm.Rows))
		if end > total {
			end = total
		}
		vm.Start, vm.End = start, end
	}
	if page > 1 {
		vm.PrevHref = indexHref(kind, page-1, pageSize)
	}
	if page*pageSize < int(total) {
		vm.NextHref = indexHref(kind, page+1, pageSize)
	}
	return vm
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
	queryPage := page
	if platform.PageOffsetOverflows(page, pageSize) {
		queryPage = 1
	}
	rows, total, err := store.VendorsIndex(r.Context(), queryPage, pageSize)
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
		writeOutOfRange(w, r, meta, "vendors", "Vendors", page, lastPage, indexHref("vendors", lastPage, pageSize), total > 0)
		return
	}
	if total == 0 {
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
	appendVendorRows(&vm, rows)
	renderIndex(w, r, vm)
}

func vendorsAttribution() string {
	return "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0. Reformatted into SQLite; no values altered."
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
	total := api.Total
	lastPage := indexLastPage(total, pageSize)
	if page > lastPage {
		meta, ok := indexMeta(r.Context(), store)
		if !ok {
			writeUnavailable(w, r, "trainers", "Trainers unavailable", "trainer_layer_unavailable",
				"Trainer layer unavailable — the build metadata could not be read.")
			return
		}
		writeOutOfRange(w, r, meta, "trainers", "Trainers", page, lastPage, indexHref("trainers", lastPage, pageSize), total > 0)
		return
	}
	if total == 0 {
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
	lead := fmt.Sprintf("%s trainers across the EG Link and cjber union (build %s): %s EG-recorded, %s class trainers, %s set NPCs in %s sets, %s union (%s class/set overlap, %s EG and cjber overlap). Class and set counts are class-level, not per-NPC; the cjber tier is server-derived, low confidence.",
		render.FormatInt(total), orDash(meta.Build), render.FormatInt(g.Recorded), render.FormatInt(g.ClassTrainers),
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
	appendTrainerRows(&vm, api.Rows)
	renderIndex(w, r, vm)
}

func trainersAttribution() string {
	return "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0. Reformatted into SQLite; no values altered."
}

// renderIndex writes the index page (or the honest 503 when unavailable).
func renderIndex(w http.ResponseWriter, r *http.Request, vm IndexVM) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if vm.Unavailable {
		w.WriteHeader(http.StatusServiceUnavailable)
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
