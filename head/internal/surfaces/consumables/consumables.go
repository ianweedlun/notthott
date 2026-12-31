package consumables

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

// classZeroCTE pins the served consumable class: the client Item.ClassID
// statement lives in kind item_detail (property class_id, source
// client:Item.ClassID); class 0 is Consumable. No duplicate class_id
// statements exist in the store, so this set equals the effective
// v_field_provenance class_id row.
const classZeroCTE = `WITH class0 AS MATERIALIZED (
  SELECT DISTINCT c.entity_id AS id
    FROM public.statements c
   WHERE c.kind = 'item_detail' AND c.property = 'class_id'
     AND (c.value_json #>> '{}') = '0'
)`

// consumableSlotCuratedWhere curates /consumables to non-equippable items
// (owner ruling C1, 2026-12-31): client ClassID=0 items that are also
// InventoryType=0. The 6 client ClassID=0 rows carrying non-zero
// InventoryType (test junk + deprecated/odd equip-slot rows) are curated
// out of this index only while staying canonical at /items/{id}.
const consumableSlotCuratedWhere = "inventory_type ~ '^-?[0-9]+$' AND inventory_type::int = 0"

// curatedInventoryTypeSlots filters distinct inventory_type facet values to
// the non-equippable slot (owner ruling C1), preserving order.
func curatedInventoryTypeSlots(vals []int) []int {
	var out []int
	for _, v := range vals {
		if v == 0 {
			out = append(out, v)
		}
	}
	return out
}

// effectiveItemProp is a correlated lookup that picks the same effective
// statement public.v_field_provenance picks for kind='item' (rank DESC, guid).
// It is only ever called with constant property names. Reading the six index
// columns this way over the 1,993 class-0 ids is index-only per item and
// measured identical to the view for every class-0 row; joining the view
// seven times made level filters take tens of seconds.
func effectiveItemProp(prop string) string {
	return fmt.Sprintf(`(SELECT s.value_json #>> '{}'
    FROM public.statements s
   WHERE s.kind = 'item' AND s.entity_id = e.id AND s.property = '%s'
   ORDER BY s.rank DESC, s.guid LIMIT 1)`, prop)
}

// BrowseFilter is the /consumables query filter. Parameter names and
// validation mirror the /items browse vocabulary (records surface):
// q, quality, slot, level_min, level_max, page, page_size.
type BrowseFilter struct {
	Query    string
	Quality  string
	Slot     string
	LevelMin *int
	LevelMax *int
	Page     int
	PageSize int
}

// SelectOption is one option in a house bfilters select control.
type SelectOption struct {
	Value string
	Label string
}

// BrowseOptions holds the distinct class-0 facet values wired to the form.
type BrowseOptions struct {
	Qualities []int
	Slots     []int
}

// BrowseRow is one class-0 item row read from the statement model.
type BrowseRow struct {
	ID            string
	Name          string
	Quality       *int
	ItemLevel     *int
	RequiredLevel *int
	IconID        int64
}

// BrowseResult is one paginated page of class-0 items plus the honest total.
type BrowseResult struct {
	Rows     []BrowseRow
	Total    int64
	Page     int
	PageSize int
}

// Querier is the statement-model surface this package reads. Production wires
// a pool-backed implementation; tests inject a stub so the HTML contract can
// be asserted without a database.
type Querier interface {
	BuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	BrowseOptions(ctx context.Context) (BrowseOptions, error)
	Browse(ctx context.Context, f BrowseFilter) (BrowseResult, error)
}

type poolQuerier struct{ pool *pgxpool.Pool }

func (q poolQuerier) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.QueryBuildMeta(ctx, q.pool)
}

// BrowseOptions returns the distinct quality values held by class-0 items
// and the inventory_type facet curated to non-equippable (inventory_type = 0,
// owner ruling C1), so every select facet has real rows behind it.
func (q poolQuerier) BrowseOptions(ctx context.Context) (BrowseOptions, error) {
	var opts BrowseOptions
	distinctInts := func(prop string) ([]int, error) {
		rows, err := q.pool.Query(ctx, classZeroCTE+`,
vals AS (
  SELECT (SELECT s.value_json #>> '{}'
            FROM public.statements s
           WHERE s.kind = 'item' AND s.entity_id = c.id AND s.property = $1
           ORDER BY s.rank DESC, s.guid LIMIT 1) AS v
    FROM class0 c
)
SELECT DISTINCT v::int
  FROM vals
 WHERE v ~ '^-?[0-9]+$'
 ORDER BY 1`, prop)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []int
		for rows.Next() {
			var v int
			if err := rows.Scan(&v); err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, rows.Err()
	}
	var err error
	if opts.Qualities, err = distinctInts("quality"); err != nil {
		return opts, err
	}
	var slotVals []int
	if slotVals, err = distinctInts("inventory_type"); err != nil {
		return opts, err
	}
	opts.Slots = curatedInventoryTypeSlots(slotVals)
	return opts, nil
}

// escapeLikeQuery escapes ILIKE wildcard metacharacters so a literal % or _
// in the search box matches that character instead of every row.
func escapeLikeQuery(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// likeNameSQL builds the escaped, anchored parameterized name predicate used
// by Browse so the SQL escape character matches escapeLikeQuery's backslashes.
func likeNameSQL(placeholder string) string {
	return fmt.Sprintf("name ILIKE %s ESCAPE '\\'", placeholder)
}

// Browse returns one page of class-0 items ordered like /items (empty names
// first, then case-insensitive name, then numeric id). It does not copy record
// fields: rows carry only the index columns needed for the list and link into
// the records surface at /items/{id}.
func (q poolQuerier) Browse(ctx context.Context, f BrowseFilter) (BrowseResult, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize < 1 {
		f.PageSize = 50
	}
	if f.PageSize > 100 {
		f.PageSize = 100
	}

	args := []any{}
	argIdx := 1
	addArg := func(v any) string {
		args = append(args, v)
		ph := fmt.Sprintf("$%d", argIdx)
		argIdx++
		return ph
	}

	rowsCTE := classZeroCTE + `,
rows AS (
  SELECT e.id,
         COALESCE(` + effectiveItemProp("name") + `, '') AS name,
         ` + effectiveItemProp("quality") + ` AS quality,
         ` + effectiveItemProp("item_level") + ` AS item_level,
         ` + effectiveItemProp("required_level") + ` AS required_level,
         ` + effectiveItemProp("inventory_type") + ` AS inventory_type,
         ` + effectiveItemProp("icon_id") + ` AS icon_id
    FROM public.entities e
    JOIN class0 c0 ON c0.id = e.id
   WHERE e.kind = 'item'
)`
	// Owner ruling C1: curate to non-equippable (inventory_type = 0) in
	// addition to ClassID=0; see consumableSlotCuratedWhere.
	where := []string{consumableSlotCuratedWhere}

	if f.Query != "" {
		where = append(where, likeNameSQL(addArg("%"+escapeLikeQuery(f.Query)+"%")))
	}
	if f.Quality == "unknown" {
		where = append(where, "quality IS NULL")
	} else if f.Quality != "" {
		where = append(where, fmt.Sprintf("quality = %s", addArg(f.Quality)))
	}
	if f.Slot != "" {
		where = append(where, fmt.Sprintf("inventory_type = %s", addArg(f.Slot)))
	}
	if f.LevelMin != nil {
		where = append(where, fmt.Sprintf("item_level ~ '^-?[0-9]+$' AND item_level::int >= %s", addArg(*f.LevelMin)))
	}
	if f.LevelMax != nil {
		where = append(where, fmt.Sprintf("item_level ~ '^-?[0-9]+$' AND item_level::int <= %s", addArg(*f.LevelMax)))
	}
	whereSQL := strings.Join(where, " AND ")

	var total int64
	if err := q.pool.QueryRow(ctx, rowsCTE+"\nSELECT COUNT(*)::bigint FROM rows WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return BrowseResult{}, fmt.Errorf("count consumables: %w", err)
	}

	limitPH := addArg(f.PageSize)
	offsetPH := addArg((f.Page - 1) * f.PageSize)
	listSQL := rowsCTE + fmt.Sprintf(`
SELECT id, name, quality, item_level, required_level, icon_id
  FROM rows
 WHERE %s
 ORDER BY (name = '') ASC,
          lower(name) ASC,
          (CASE WHEN id ~ '^[0-9]+$' THEN id::bigint ELSE 0 END) ASC,
          id ASC
 LIMIT %s OFFSET %s`, whereSQL, limitPH, offsetPH)

	rows, err := q.pool.Query(ctx, listSQL, args...)
	if err != nil {
		return BrowseResult{}, fmt.Errorf("query consumables: %w", err)
	}
	defer rows.Close()

	parseOptInt := func(s *string) *int {
		if s == nil || *s == "" {
			return nil
		}
		v, err := strconv.Atoi(*s)
		if err != nil {
			return nil
		}
		return &v
	}

	var out []BrowseRow
	for rows.Next() {
		var id, name string
		var qStr, ilStr, rlStr, icStr *string
		if err := rows.Scan(&id, &name, &qStr, &ilStr, &rlStr, &icStr); err != nil {
			return BrowseResult{}, fmt.Errorf("scan consumable row: %w", err)
		}
		var iconID int64
		if icPtr := parseOptInt(icStr); icPtr != nil && *icPtr > 0 {
			iconID = int64(*icPtr)
		}
		out = append(out, BrowseRow{
			ID:            id,
			Name:          name,
			Quality:       parseOptInt(qStr),
			ItemLevel:     parseOptInt(ilStr),
			RequiredLevel: parseOptInt(rlStr),
			IconID:        iconID,
		})
	}
	if err := rows.Err(); err != nil {
		return BrowseResult{}, fmt.Errorf("iterate consumable rows: %w", err)
	}

	return BrowseResult{
		Rows:     out,
		Total:    total,
		Page:     f.Page,
		PageSize: f.PageSize,
	}, nil
}

type storeKey struct{}

// WithQuerier attaches a Querier to ctx (for tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, storeKey{}, q)
}

func querier(ctx context.Context) (Querier, bool) {
	if q, ok := ctx.Value(storeKey{}).(Querier); ok && q != nil {
		return q, true
	}
	return nil, false
}

// resolve returns the Querier for a request, or an error when no database is
// configured.
func resolve(ctx context.Context) (Querier, error) {
	if q, ok := querier(ctx); ok {
		return q, nil
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return nil, fmt.Errorf("database pool not configured")
	}
	return poolQuerier{pool}, nil
}

// Routes exports the consumables surface route (browse index over served
// items with item class 0). Detail records stay on /items/{id}.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/consumables", Handler: handleBrowse},
	}
}

// FilterControl represents one control in the house bfilters form.
type FilterControl struct {
	Param   string
	Label   string
	Type    string // "text" | "select" | "number"
	Value   string
	Options []SelectOption
}

// BrowseItem is a single row in the consumables index table.
type BrowseItem struct {
	ID          string
	Name        string
	Href        string
	Quality     *int
	IconID      int64
	ItemLevel   string
	ItemLevelAt string
	ReqLevel    string
	ReqLevelAt  string
}

// levelCell formats an index level cell: missing values render an em dash with
// a title attribute recording the absence (never a fake 0). When zeroIsDash is
// set a client 0 means "no requirement" and also renders an em dash with its
// own explanatory title so the raw 0 stays distinguishable from a missing row.
func levelCell(v *int, missingNote string, zeroIsDash bool) (text, note string) {
	if v == nil {
		return "—", missingNote
	}
	if zeroIsDash && *v == 0 {
		return "—", "No required level (client value 0)"
	}
	return strconv.Itoa(*v), ""
}

// BrowseViewModel holds all data needed to render a browse page or htmx
// results fragment.
type BrowseViewModel struct {
	Controls   []FilterControl
	HasFilters bool
	Items      []BrowseItem
	Total      int64
	Page       int
	PageSize   int
	Start      int
	End        int
	PrevHref   string
	NextHref   string
}

// parseBrowseFilter mirrors the records /items filter vocabulary and its
// 400-on-invalid behavior (same parameter names, same messages).
func parseBrowseFilter(r *http.Request) (BrowseFilter, error) {
	q := r.URL.Query()
	var f BrowseFilter
	if rawQ := q.Get("q"); strings.ContainsRune(rawQ, 0) || !utf8.ValidString(rawQ) {
		return f, fmt.Errorf("invalid search query text")
	}
	f.Query = strings.TrimSpace(q.Get("q"))
	f.Page = 1
	f.PageSize = 50

	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return f, fmt.Errorf("invalid page %q", raw)
		}
		f.Page = v
	}
	if raw := strings.TrimSpace(q.Get("page_size")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 100 {
			return f, fmt.Errorf("invalid page_size %q", raw)
		}
		f.PageSize = v
	}

	parseSelect := func(param string) (string, error) {
		raw := strings.TrimSpace(q.Get(param))
		if raw == "" || raw == "unknown" {
			return raw, nil
		}
		if _, err := strconv.Atoi(raw); err != nil {
			return "", fmt.Errorf("invalid %s %q", param, raw)
		}
		return raw, nil
	}

	var err error
	if f.Quality, err = parseSelect("quality"); err != nil {
		return f, err
	}
	if f.Slot, err = parseSelect("slot"); err != nil {
		return f, err
	}

	parseLevel := func(param string) (*int, error) {
		raw := strings.TrimSpace(q.Get(param))
		if raw == "" {
			return nil, nil
		}
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			return nil, fmt.Errorf("invalid %s %q", param, raw)
		}
		return &v, nil
	}
	if f.LevelMin, err = parseLevel("level_min"); err != nil {
		return f, err
	}
	if f.LevelMax, err = parseLevel("level_max"); err != nil {
		return f, err
	}
	return f, nil
}

func buildControls(opts BrowseOptions, f BrowseFilter) ([]FilterControl, bool) {
	controls := []FilterControl{
		{Param: "q", Label: "Name", Type: "text", Value: f.Query},
	}
	if len(opts.Qualities) > 0 {
		sel := make([]SelectOption, 0, len(opts.Qualities))
		for _, qid := range opts.Qualities {
			sel = append(sel, SelectOption{
				Value: strconv.Itoa(qid),
				Label: render.DecodeQuality(qid),
			})
		}
		controls = append(controls, FilterControl{
			Param: "quality", Label: "Quality", Type: "select", Value: f.Quality, Options: sel,
		})
	}
	if len(opts.Slots) > 0 {
		sel := make([]SelectOption, 0, len(opts.Slots))
		for _, sid := range opts.Slots {
			sel = append(sel, SelectOption{
				Value: strconv.Itoa(sid),
				Label: render.DecodeInventoryType(sid),
			})
		}
		controls = append(controls, FilterControl{
			Param: "slot", Label: "Slot", Type: "select", Value: f.Slot, Options: sel,
		})
	}
	minVal, maxVal := "", ""
	if f.LevelMin != nil {
		minVal = strconv.Itoa(*f.LevelMin)
	}
	if f.LevelMax != nil {
		maxVal = strconv.Itoa(*f.LevelMax)
	}
	controls = append(controls,
		FilterControl{Param: "level_min", Label: "Min iLvl", Type: "number", Value: minVal},
		FilterControl{Param: "level_max", Label: "Max iLvl", Type: "number", Value: maxVal},
	)

	hasFilters := false
	for _, c := range controls {
		if c.Value != "" {
			hasFilters = true
			break
		}
	}
	return controls, hasFilters
}

// hasControlParam reports whether the form carries a control with the given
// query param name (used to decide whether the "More filters" disclosure has
// secondary facets to hold).
func hasControlParam(controls []FilterControl, param string) bool {
	for _, c := range controls {
		if c.Param == param {
			return true
		}
	}
	return false
}

// consumablesLastPage is the number of the last page for a total/page-size
// pair. An empty index still has a valid page 1.
func consumablesLastPage(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

func browseHref(f BrowseFilter, page int) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Quality != "" {
		v.Set("quality", f.Quality)
	}
	if f.Slot != "" {
		v.Set("slot", f.Slot)
	}
	if f.LevelMin != nil {
		v.Set("level_min", strconv.Itoa(*f.LevelMin))
	}
	if f.LevelMax != nil {
		v.Set("level_max", strconv.Itoa(*f.LevelMax))
	}
	v.Set("page", strconv.Itoa(page))
	if f.PageSize != 50 {
		v.Set("page_size", strconv.Itoa(f.PageSize))
	}
	return "/consumables?" + v.Encode()
}

func handleBrowse(w http.ResponseWriter, r *http.Request) {
	filter, err := parseBrowseFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	requestedPage := filter.Page
	queryFilter := filter
	if platform.PageOffsetOverflows(requestedPage, filter.PageSize) {
		queryFilter.Page = 1
	}

	q, err := resolve(r.Context())
	if err != nil {
		http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
		return
	}
	meta, err := q.BuildMeta(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	opts, err := q.BrowseOptions(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	res, err := q.Browse(r.Context(), queryFilter)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}

	// Out-of-range pages must not fall through to the ordinary zero-results
	// empty state: that would claim the export holds no consumables. Match
	// /items (records) with an honest 404 out-of-range state.
	lastPage := consumablesLastPage(res.Total, res.PageSize)
	if requestedPage > lastPage {
		hasFilters := filter.Query != "" || filter.Quality != "" || filter.Slot != "" ||
			filter.LevelMin != nil || filter.LevelMax != nil
		validHref := browseHref(filter, lastPage)
		pageMeta := render.PageMeta{Title: "Consumables", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		if r.Header.Get("HX-Request") == "true" {
			_ = OutOfRangeResults(requestedPage, lastPage, validHref, res.Total > 0, hasFilters).Render(r.Context(), w)
			return
		}
		_ = OutOfRangePage(pageMeta, requestedPage, lastPage, validHref, res.Total > 0, hasFilters).Render(r.Context(), w)
		return
	}

	controls, hasFilters := buildControls(opts, filter)
	items := make([]BrowseItem, 0, len(res.Rows))
	for _, row := range res.Rows {
		ilText, ilAt := levelCell(row.ItemLevel, "Item level not recorded", false)
		reqText, reqAt := levelCell(row.RequiredLevel, "Required level not recorded", true)
		items = append(items, BrowseItem{
			ID:          row.ID,
			Name:        row.Name,
			Href:        "/items/" + url.PathEscape(row.ID),
			Quality:     row.Quality,
			IconID:      row.IconID,
			ItemLevel:   ilText,
			ItemLevelAt: ilAt,
			ReqLevel:    reqText,
			ReqLevelAt:  reqAt,
		})
	}

	start, end := 0, 0
	if len(items) > 0 {
		start = (res.Page-1)*res.PageSize + 1
		end = start + len(items) - 1
	}
	var prevHref, nextHref string
	if res.Page > 1 {
		prevHref = browseHref(filter, res.Page-1)
	}
	if int64(res.Page*res.PageSize) < res.Total {
		nextHref = browseHref(filter, res.Page+1)
	}

	vm := BrowseViewModel{
		Controls:   controls,
		HasFilters: hasFilters,
		Items:      items,
		Total:      res.Total,
		Page:       res.Page,
		PageSize:   res.PageSize,
		Start:      start,
		End:        end,
		PrevHref:   prevHref,
		NextHref:   nextHref,
	}

	pageMeta := render.PageMeta{Title: "Consumables", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Header.Get("HX-Request") == "true" {
		if err := BrowseResultsFragment(vm).Render(r.Context(), w); err != nil {
			http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
		}
		return
	}
	if err := BrowsePage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}
