package layerindex

import (
	"context"
	"fmt"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/url"
	"strconv"
	"strings"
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
	// DetailCells carries secondary per-row values rendered only inside the
	// page's collapsed counting/provenance <details> drawer (for vendors:
	// Stock entries, Distinct items, seen counts and last seen; for trainers:
	// EG services and Tier), keeping the visible table player-clean while the
	// full values stay in the served HTML.
	DetailCells []string
	// DataTier is the row's source tier (trainers only), rendered as a
	// data-tier attribute so tier filters/tests keep a stable row hook after
	// the visible Tier column moved into the provenance drawer.
	DataTier string
}

// FilterOption is one option in a bfilters select, backed by real rows.
type FilterOption struct {
	Value string
	Label string
}

// IndexVM is the data for one layer index page.
type IndexVM struct {
	Kind       string // "vendors" | "trainers"
	Meta       render.PageMeta
	Title      string
	NameHeader string
	Headers    []string
	// CellClasses aligns with Headers: each visible <th>/<td> at index i gets
	// CellClasses[i] (numeric right alignment, nowrap dates, responsive hide).
	CellClasses []string
	// MissingLabels aligns with Headers: an empty cell at index i renders this
	// plain-English placeholder (muted italic) instead of a bare em dash.
	// Empty means no placeholder for that column.
	MissingLabels []string
	// DetailHeaders heads the per-row secondary table rendered inside the
	// collapsed counting drawer; empty means no secondary table.
	DetailHeaders []string
	Notes         [][]string
	Lead          string
	// ProvenanceLead is the full dataset-merge/provenance sentence rendered
	// verbatim inside the closed counting drawer; the visible Lead stays a
	// one-line player summary.
	ProvenanceLead  string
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

func indexMeta(ctx context.Context, store IndexStore, title string) (render.PageMeta, bool) {
	meta, err := store.BuildMeta(ctx)
	if err != nil {
		return render.PageMeta{}, false
	}
	// The page title is the surface name; DocumentTitle appends " — Notthott".
	// Passing "Notthott" here doubled the suffix ("Notthott — Notthott",
	// dwight F6).
	return render.PageMeta{Title: title, Build: meta.TargetBuild, StatementCount: meta.StatementCount}, true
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

// escapeLikeWildcards escapes ILIKE wildcard metacharacters so a literal %, _
// or backslash in the filter matches that character instead of every row. The
// SQL predicates use ESCAPE '\' so the escape character matches these prefixes.
func escapeLikeWildcards(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// writeInvalidFilter answers 400 with a static HTML page carrying the
// invalid_filter token; the detail text is always a static message and never
// echoes the raw query value.
func writeInvalidFilter(w http.ResponseWriter, detail, backHref, backLabel string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusBadRequest)
	fmt.Fprintf(w, `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Invalid filter</title></head>
<body><main><h1>Invalid filter</h1><p><b>invalid_filter</b> — %s</p>
<p><a href="%s">Back to %s</a></p></main></body></html>`, detail, backHref, backLabel)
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

// indexCellClass returns the optional per-column CSS class for the header/cell
// at index i, or "" when none is configured.
func indexCellClass(vm IndexVM, i int) string {
	base := ""
	if i >= 0 && i < len(vm.CellClasses) {
		base = vm.CellClasses[i]
	}
	// /vendors has two columns (Vendor | Items): the secondary non-link Items
	// column carries an explicit mobile-hide class on both <th> and <td> so
	// narrow viewports can collapse it while <td> stays in the DOM.
	if vm.Kind == "vendors" && i == 0 {
		if base != "" {
			return base + " col-vendor-items"
		}
		return "col-vendor-items"
	}
	return base
}

// indexTableClass returns the table class list for a layer index: the shared
// house hooks plus the S4 A unframed .res-t rhythm and a per-kind hook, with
// house .grid layered alongside (never replacing sources-table/res-t).
func indexTableClass(vm IndexVM) string {
	base := "sources-table li-table res-t grid"
	switch vm.Kind {
	case "vendors":
		return base + " vendors-idx-table"
	case "trainers":
		return base + " trainers-idx-table"
	}
	return base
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

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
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
		_ = BrowseResultsFragment(vm).Render(r.Context(), w)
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
