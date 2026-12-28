// Package travel serves /travel and /travel/nodes/{id} from held client taxi
// statements (build 1.60.1.71619, layer `client`).
//
// Held properties (measured read-only on public.v_field_provenance):
//   - taxi_node: node_name (101), continent_id (101; values 0, 1, 30, 2991),
//     x (101), y (101). Sources: client:TaxiNodes.Name_lang / ContinentID /
//     Pos_0 / Pos_1.
//   - taxi_path: from_node (328), to_node (328), cost (328, copper), points
//     (327), path_points (327). Sources: client:TaxiPath.FromTaxiNode /
//     ToTaxiNode / Cost and client:TaxiPathNode.
//
// Client TaxiPath endpoint 0 is an unassigned endpoint sentinel, not a row in
// TaxiNodes (no taxi_node entity has entity_id 0). It is never rendered as a
// link to /travel/nodes/0.
package travel

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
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

const (
	kindTaxiNode        = "taxi_node"
	kindTaxiPath        = "taxi_path"
	defaultPageSize     = 50
	notAvailableName    = "(name not available)"
	svgViewWidth        = 720.0
	svgViewHeight       = 360.0
	svgPadding          = 24.0
	svgMinSpan          = 1.0
	svgViewBoxAttribute = "0 0 720 360"
)

// Querier is the data surface this package reads. Production uses a pool-backed
// implementation; hermetic tests inject a stub through WithQuerier.
type Querier interface {
	BuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	Nodes(ctx context.Context) ([]NodeRecord, error)
	Node(ctx context.Context, id string) (*NodeRecord, error)
	Paths(ctx context.Context) ([]PathRecord, error)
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

func resolve(ctx context.Context) (Querier, error) {
	if q, ok := querier(ctx); ok {
		return q, nil
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return nil, fmt.Errorf("database pool not configured")
	}
	return poolQuerier{pool: pool}, nil
}

// Routes exports the travel surface routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/travel", Handler: handleBrowse},
		{Method: http.MethodGet, Pattern: "/travel/nodes/{id}", Handler: handleDetail},
		{Method: http.MethodGet, Pattern: "/travel/map", Handler: handleTravelMap},
	}
}

// TaxiPoint is one waypoint from a taxi_path `points` statement.
type TaxiPoint struct {
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Z         float64 `json:"z"`
	Map       int64   `json:"map"`
	NodeIndex int64   `json:"node_index"`
}

// NodeRecord is one taxi_node entity with its winning statement values.
type NodeRecord struct {
	ID           string
	Name         string
	ContinentID  int64
	HasContinent bool
	X            float64
	Y            float64
	XText        string
	YText        string
	HasXY        bool
	Fields       []oracle2.FieldRow
}

// PathRecord is one taxi_path entity with its parsed statements.
type PathRecord struct {
	ID        string
	FromNode  int64
	ToNode    int64
	Cost      int64
	CostSet   bool
	Points    []TaxiPoint
	HasPoints bool
	Fields    []oracle2.FieldRow
}

type poolQuerier struct{ pool *pgxpool.Pool }

func (q poolQuerier) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.QueryBuildMeta(ctx, q.pool)
}

const fieldRowSelect = `
SELECT kind,
       entity_id,
       property,
       value_json::text,
       rank,
       layer,
       COALESCE(source, ''),
       COALESCE(target_build, ''),
       statement_count,
       COALESCE(all_statements, '')
  FROM public.v_field_provenance`

func (q poolQuerier) queryFieldRows(ctx context.Context, where string, args ...any) ([]oracle2.FieldRow, error) {
	rows, err := q.pool.Query(ctx, fieldRowSelect+" "+where, args...)
	if err != nil {
		return nil, fmt.Errorf("query field rows: %w", err)
	}
	defer rows.Close()
	var out []oracle2.FieldRow
	for rows.Next() {
		var r oracle2.FieldRow
		if err := rows.Scan(
			&r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild,
			&r.StatementCount, &r.AllStatements,
		); err != nil {
			return nil, fmt.Errorf("scan field row: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate field rows: %w", err)
	}
	return out, nil
}

func groupByEntity(rows []oracle2.FieldRow) map[string][]oracle2.FieldRow {
	byID := make(map[string][]oracle2.FieldRow)
	for _, r := range rows {
		byID[r.EntityID] = append(byID[r.EntityID], r)
	}
	return byID
}

func (q poolQuerier) Nodes(ctx context.Context) ([]NodeRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'taxi_node' ORDER BY entity_id, property`)
	if err != nil {
		return nil, err
	}
	byID := groupByEntity(rows)
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.SliceStable(ids, func(i, j int) bool { return numericIDLess(ids[i], ids[j]) })
	out := make([]NodeRecord, 0, len(ids))
	for _, id := range ids {
		out = append(out, buildNodeRecord(id, byID[id]))
	}
	return out, nil
}

func (q poolQuerier) Node(ctx context.Context, id string) (*NodeRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'taxi_node' AND entity_id = $1 ORDER BY property`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	rec := buildNodeRecord(id, rows)
	return &rec, nil
}

func (q poolQuerier) Paths(ctx context.Context) ([]PathRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'taxi_path' ORDER BY entity_id, property`)
	if err != nil {
		return nil, err
	}
	byID := groupByEntity(rows)
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.SliceStable(ids, func(i, j int) bool { return numericIDLess(ids[i], ids[j]) })
	out := make([]PathRecord, 0, len(ids))
	for _, id := range ids {
		out = append(out, buildPathRecord(id, byID[id]))
	}
	return out, nil
}

func jsonString(raw string) (string, bool) {
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return "", false
	}
	return s, true
}

func jsonInt(raw string) (int64, bool) {
	var v int64
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return 0, false
	}
	return v, true
}

func buildNodeRecord(id string, rows []oracle2.FieldRow) NodeRecord {
	rec := NodeRecord{ID: id, Fields: rows}
	for _, r := range rows {
		switch r.Property {
		case "node_name":
			if s, ok := jsonString(r.ValueJSON); ok {
				rec.Name = s
			}
		case "continent_id":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.ContinentID = v
				rec.HasContinent = true
			}
		case "x":
			if v, ok := jsonFloat(rawNumber(r.ValueJSON)); ok {
				rec.X = v
				rec.XText = rawNumber(r.ValueJSON)
				rec.HasXY = true
			}
		case "y":
			if v, ok := jsonFloat(rawNumber(r.ValueJSON)); ok {
				rec.Y = v
				rec.YText = rawNumber(r.ValueJSON)
			}
		}
	}
	if rec.XText == "" && rec.HasXY {
		rec.XText = strconv.FormatFloat(rec.X, 'f', -1, 64)
	}
	if rec.YText == "" && rec.HasXY {
		rec.YText = strconv.FormatFloat(rec.Y, 'f', -1, 64)
	}
	return rec
}

func rawNumber(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "null" {
		return ""
	}
	return s
}

func jsonFloat(raw string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func buildPathRecord(id string, rows []oracle2.FieldRow) PathRecord {
	rec := PathRecord{ID: id, Fields: rows}
	for _, r := range rows {
		switch r.Property {
		case "from_node":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.FromNode = v
			}
		case "to_node":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.ToNode = v
			}
		case "cost":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.Cost = v
				rec.CostSet = true
			}
		case "points":
			if strings.TrimSpace(r.ValueJSON) == "null" || strings.TrimSpace(r.ValueJSON) == "" {
				continue
			}
			var pts []TaxiPoint
			if err := json.Unmarshal([]byte(r.ValueJSON), &pts); err == nil && pts != nil {
				rec.Points = pts
				rec.HasPoints = true
			}
		}
	}
	return rec
}

func numericIDLess(a, b string) bool {
	ai, aerr := strconv.ParseInt(a, 10, 64)
	bi, berr := strconv.ParseInt(b, 10, 64)
	if aerr == nil && berr == nil && ai != bi {
		return ai < bi
	}
	return a < b
}

func displayName(name string) string {
	if name == "" {
		return notAvailableName
	}
	return name
}

// continentDisplayName resolves verified map names for the held continent_id
// values (see docs/evidence/TRAVEL-SURFACE-2026-12-27.md for the SQL citations)
// and falls back to an honest "Continent ID <n>" label otherwise.
func continentDisplayName(id int64) string {
	switch id {
	case 0:
		return "Eastern Kingdoms"
	case 1:
		return "Kalimdor"
	case 30:
		return "Alterac Valley"
	case 2991:
		return "Zephras Isle"
	default:
		return fmt.Sprintf("Continent ID %d", id)
	}
}

func continentOptionLabel(id int64) string {
	switch id {
	case 0, 1, 30, 2991:
		return fmt.Sprintf("%s (%d)", continentDisplayName(id), id)
	default:
		return fmt.Sprintf("Continent ID %d", id)
	}
}

func continentCellLabel(id int64) string {
	return continentDisplayName(id)
}

// formatCost renders an exact copper fare. Zero is rendered plainly as
// "0 copper" (no free-ride claim). Non-zero fares also carry the exact raw
// copper integer so nothing is rounded away.
func formatCost(copper int64) string {
	if copper == 0 {
		return "0 copper"
	}
	if copper < 100 {
		return fmt.Sprintf("%d copper", copper)
	}
	g := copper / 10000
	rem := copper % 10000
	s := rem / 100
	c := rem % 100
	var parts []string
	if g > 0 {
		parts = append(parts, fmt.Sprintf("%d gold", g))
	}
	if s > 0 {
		parts = append(parts, fmt.Sprintf("%d silver", s))
	}
	if c > 0 {
		parts = append(parts, fmt.Sprintf("%d copper", c))
	}
	return fmt.Sprintf("%s (%d copper)", strings.Join(parts, " "), copper)
}

// BrowseFilter holds the /travel query parameters.
type BrowseFilter struct {
	Query     string
	Continent string
	Page      int
}

type SelectOption struct {
	Value string
	Label string
}

type PageLinkVM struct {
	Page    int
	Href    string
	Current bool
}

type NodeRowVM struct {
	ID            string
	Href          string
	Name          string
	DisplayName   string
	ContinentID   int64
	ContinentText string
	Outgoing      int
	Incoming      int
	CostMin       int64
	CostMax       int64
	HasCostRange  bool
	CostRangeText string
}

type BrowseViewModel struct {
	Query           string
	Continent       string
	HasFilters      bool
	Items           []NodeRowVM
	Total           int64
	TotalAll        int
	TotalPaths      int
	Page            int
	PageSize        int
	LastPage        int
	Start           int
	End             int
	PrevHref        string
	NextHref        string
	LastHref        string
	PageLinks       []PageLinkVM
	ContinentOpts   []SelectOption
	TargetBuild     string
	MeasuredSummary IndexFlightSummaryVM
}

type FieldVM struct {
	Property  string
	Label     string
	ValueText string
	Status    string
	ProvRow   oracle2.FieldRow
}

type RouteVM struct {
	PathID        string
	TargetID      string
	TargetName    string
	HasTarget     bool
	Href          string
	LinkText      string
	CostText      string
	CostCopper    string
	HasCost       bool
	Waypoints     int
	WaypointsText string
	ProvRow       oracle2.FieldRow
	HasProv       bool
}

type SVGPolylineVM struct {
	PathID     string
	TargetID   string
	PointsAttr string
}

type DetailViewModel struct {
	ID              string
	Name            string
	DisplayName     string
	ContinentID     int64
	HasContinent    bool
	ContinentText   string
	XText           string
	YText           string
	HasXY           bool
	OutgoingCount   int
	IncomingCount   int
	Fields          []FieldVM
	Outgoing        []RouteVM
	Incoming        []RouteVM
	SVGPolylines    []SVGPolylineVM
	SVGViewBox      string
	HasSVG          bool
	TargetBuild     string
	StatementCount  int64
	MeasuredFlights MeasuredFlightsVM
}

func parseBrowseFilter(r *http.Request) (BrowseFilter, error) {
	q := r.URL.Query()
	f := BrowseFilter{
		Query:     strings.TrimSpace(q.Get("q")),
		Continent: strings.TrimSpace(q.Get("continent")),
		Page:      1,
	}
	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return f, fmt.Errorf("invalid page %q", raw)
		}
		f.Page = v
	}
	if f.Continent != "" {
		if _, err := strconv.Atoi(f.Continent); err != nil {
			return f, fmt.Errorf("invalid continent %q", f.Continent)
		}
	}
	return f, nil
}

func browseHref(f BrowseFilter, page int) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Continent != "" {
		v.Set("continent", f.Continent)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	qs := v.Encode()
	if qs == "" {
		return "/travel"
	}
	return "/travel?" + qs
}

func lastPageFor(total int64, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	if total <= 0 {
		return 1
	}
	return int((total + int64(pageSize) - 1) / int64(pageSize))
}

func buildBrowseVM(nodes []NodeRecord, paths []PathRecord, f BrowseFilter) BrowseViewModel {
	contCounts := make(map[int64]int)
	outByFrom := make(map[int64][]PathRecord)
	inByTo := make(map[int64][]PathRecord)
	for _, p := range paths {
		outByFrom[p.FromNode] = append(outByFrom[p.FromNode], p)
		inByTo[p.ToNode] = append(inByTo[p.ToNode], p)
	}
	for _, n := range nodes {
		if n.HasContinent {
			contCounts[n.ContinentID]++
		}
	}
	contIDs := make([]int64, 0, len(contCounts))
	for cid := range contCounts {
		contIDs = append(contIDs, cid)
	}
	sort.Slice(contIDs, func(i, j int) bool { return contIDs[i] < contIDs[j] })
	opts := []SelectOption{{Value: "", Label: "All continents"}}
	for _, cid := range contIDs {
		opts = append(opts, SelectOption{
			Value: strconv.FormatInt(cid, 10),
			Label: continentOptionLabel(cid),
		})
	}

	qLower := strings.ToLower(f.Query)
	filtered := make([]NodeRowVM, 0, len(nodes))
	for _, n := range nodes {
		if qLower != "" && !strings.Contains(strings.ToLower(n.Name), qLower) {
			continue
		}
		if f.Continent != "" && strconv.FormatInt(n.ContinentID, 10) != f.Continent {
			continue
		}
		idNum, _ := strconv.ParseInt(n.ID, 10, 64)
		outgoing := outByFrom[idNum]
		incoming := inByTo[idNum]
		row := NodeRowVM{
			ID:            n.ID,
			Href:          "/travel/nodes/" + n.ID,
			Name:          n.Name,
			DisplayName:   displayName(n.Name),
			ContinentID:   n.ContinentID,
			ContinentText: continentCellLabel(n.ContinentID),
			Outgoing:      len(outgoing),
			Incoming:      len(incoming),
		}
		if len(outgoing) > 0 {
			mn, mx := outgoing[0].Cost, outgoing[0].Cost
			for _, p := range outgoing[1:] {
				if p.Cost < mn {
					mn = p.Cost
				}
				if p.Cost > mx {
					mx = p.Cost
				}
			}
			row.CostMin, row.CostMax, row.HasCostRange = mn, mx, true
			if mn == mx {
				row.CostRangeText = fmt.Sprintf("%d copper", mn)
			} else {
				row.CostRangeText = fmt.Sprintf("%d–%d", mn, mx)
			}
		} else {
			row.CostRangeText = "—"
		}
		filtered = append(filtered, row)
	}

	vm := BrowseViewModel{
		Query:         f.Query,
		Continent:     f.Continent,
		HasFilters:    f.Query != "" || f.Continent != "",
		Total:         int64(len(filtered)),
		TotalAll:      len(nodes),
		TotalPaths:    len(paths),
		Page:          f.Page,
		PageSize:      defaultPageSize,
		LastPage:      lastPageFor(int64(len(filtered)), defaultPageSize),
		ContinentOpts: opts,
	}
	if f.Page > vm.LastPage {
		return vm
	}
	startIdx := (f.Page - 1) * vm.PageSize
	endIdx := startIdx + vm.PageSize
	if startIdx > len(filtered) {
		startIdx = len(filtered)
	}
	if endIdx > len(filtered) {
		endIdx = len(filtered)
	}
	vm.Items = filtered[startIdx:endIdx]
	if len(vm.Items) > 0 {
		vm.Start = startIdx + 1
		vm.End = endIdx
	}
	if f.Page > 1 {
		vm.PrevHref = browseHref(f, f.Page-1)
	}
	if f.Page < vm.LastPage {
		vm.NextHref = browseHref(f, f.Page+1)
	}
	if vm.LastPage > 1 {
		vm.LastHref = browseHref(f, vm.LastPage)
		for p := 1; p <= vm.LastPage; p++ {
			vm.PageLinks = append(vm.PageLinks, PageLinkVM{Page: p, Href: browseHref(f, p), Current: p == f.Page})
		}
	}
	return vm
}

func handleBrowse(w http.ResponseWriter, r *http.Request) {
	filter, err := parseBrowseFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	requestedPage := filter.Page
	queryFilter := filter
	if platform.PageOffsetOverflows(requestedPage, defaultPageSize) {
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
	nodes, err := q.Nodes(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	paths, err := q.Paths(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	vm := buildBrowseVM(nodes, paths, queryFilter)
	vm.Page = requestedPage
	lastPage := lastPageFor(vm.Total, vm.PageSize)
	if requestedPage > lastPage {
		pageMeta := render.PageMeta{Title: "Flight points", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = OutOfRangePage(pageMeta, requestedPage, lastPage, browseHref(filter, lastPage), vm.Total > 0, vm.HasFilters).Render(r.Context(), w)
		return
	}
	pageMeta := render.PageMeta{Title: "Flight points", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	vm.TargetBuild = meta.TargetBuild
	if !vm.HasFilters {
		vm.MeasuredSummary = loadIndexFlightSummaryVM(r.Context())
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := BrowsePage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func handleDetail(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(platform.URLParam(r, "id"))
	idVal, err := strconv.ParseInt(rawID, 10, 64)
	if rawID == "" || err != nil {
		http.Error(w, "Invalid flight point ID.", http.StatusBadRequest)
		return
	}
	id := strconv.FormatInt(idVal, 10)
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
	rec, err := q.Node(r.Context(), id)
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	if rec == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		pageMeta := render.PageMeta{Title: "Flight point not available", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		_ = NotFoundPage(pageMeta, id).Render(r.Context(), w)
		return
	}
	nodes, err := q.Nodes(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	paths, err := q.Paths(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	vm := buildDetailVM(*rec, nodes, paths, meta)
	vm.MeasuredFlights = loadMeasuredFlightsVM(r.Context(), idVal, nodes)
	title := vm.DisplayName
	if vm.Name == "" {
		title = "Flight point #" + vm.ID
	}
	pageMeta := render.PageMeta{Title: title, Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DetailPage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func fieldLabel(prop string) string {
	switch prop {
	case "node_name":
		return "Name"
	case "continent_id":
		return "Continent ID"
	case "x":
		return "X coordinate"
	case "y":
		return "Y coordinate"
	default:
		return humanizeProperty(prop)
	}
}

func humanizeProperty(prop string) string {
	s := strings.TrimSpace(strings.ReplaceAll(prop, "_", " "))
	if s == "" {
		return "Property"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func buildDetailVM(rec NodeRecord, allNodes []NodeRecord, paths []PathRecord, meta oracle2.BuildMeta) DetailViewModel {
	nodesByID := make(map[string]NodeRecord, len(allNodes))
	for _, n := range allNodes {
		nodesByID[n.ID] = n
	}
	vm := DetailViewModel{
		ID:             rec.ID,
		Name:           rec.Name,
		DisplayName:    displayName(rec.Name),
		ContinentID:    rec.ContinentID,
		HasContinent:   rec.HasContinent,
		XText:          rec.XText,
		YText:          rec.YText,
		HasXY:          rec.HasXY,
		TargetBuild:    meta.TargetBuild,
		StatementCount: meta.StatementCount,
	}
	if rec.HasContinent {
		vm.ContinentText = fmt.Sprintf("%s (continent_id %d)", continentDisplayName(rec.ContinentID), rec.ContinentID)
	} else {
		vm.ContinentText = "continent_id not recorded"
	}

	selfInt, _ := strconv.ParseInt(rec.ID, 10, 64)
	makeRoute := func(p PathRecord, targetID int64) RouteVM {
		rvm := RouteVM{
			PathID:     p.ID,
			TargetID:   strconv.FormatInt(targetID, 10),
			CostText:   "not recorded",
			CostCopper: strconv.FormatInt(p.Cost, 10),
			HasCost:    p.CostSet,
		}
		if p.CostSet {
			rvm.CostText = formatCost(p.Cost)
		}
		if p.HasPoints {
			rvm.Waypoints = len(p.Points)
			rvm.WaypointsText = strconv.Itoa(len(p.Points))
		} else {
			rvm.WaypointsText = "not recorded"
		}
		for _, f := range p.Fields {
			if f.Property == "cost" {
				rvm.ProvRow = f
				rvm.HasProv = true
			}
		}
		if dest, ok := nodesByID[rvm.TargetID]; ok {
			rvm.HasTarget = true
			rvm.TargetName = dest.Name
			rvm.Href = "/travel/nodes/" + dest.ID
			if dest.Name != "" {
				rvm.LinkText = render.BracketName(dest.Name)
			} else {
				rvm.LinkText = render.BracketName("Flight point " + dest.ID)
			}
		}
		return rvm
	}

	for _, p := range paths {
		if p.FromNode == selfInt {
			vm.Outgoing = append(vm.Outgoing, makeRoute(p, p.ToNode))
		}
		if p.ToNode == selfInt {
			vm.Incoming = append(vm.Incoming, makeRoute(p, p.FromNode))
		}
	}
	vm.OutgoingCount = len(vm.Outgoing)
	vm.IncomingCount = len(vm.Incoming)
	// Deterministic route order: destination/source numeric ID, then path ID.
	sort.SliceStable(vm.Outgoing, func(i, j int) bool {
		a, _ := strconv.ParseInt(vm.Outgoing[i].TargetID, 10, 64)
		b, _ := strconv.ParseInt(vm.Outgoing[j].TargetID, 10, 64)
		if a != b {
			return a < b
		}
		return numericIDLess(vm.Outgoing[i].PathID, vm.Outgoing[j].PathID)
	})
	sort.SliceStable(vm.Incoming, func(i, j int) bool {
		a, _ := strconv.ParseInt(vm.Incoming[i].TargetID, 10, 64)
		b, _ := strconv.ParseInt(vm.Incoming[j].TargetID, 10, 64)
		if a != b {
			return a < b
		}
		return numericIDLess(vm.Incoming[i].PathID, vm.Incoming[j].PathID)
	})

	vm.SVGViewBox = svgViewBoxAttribute
	vm.SVGPolylines = projectOutgoingPolylines(vm.Outgoing, paths)
	vm.HasSVG = len(vm.SVGPolylines) > 0

	for _, r := range rec.Fields {
		val, status := plainFieldValue(r)
		switch r.Property {
		case "node_name":
			val = rec.Name
			if val == "" {
				val, status = "empty — no client node name", "empty"
			} else {
				status = "present"
			}
		case "continent_id":
			if r.ValueJSON != "" {
				val = strconv.FormatInt(rec.ContinentID, 10)
				status = "present"
			}
		case "x":
			val = rec.XText
			status = "present"
		case "y":
			val = rec.YText
			status = "present"
		}
		vm.Fields = append(vm.Fields, FieldVM{
			Property:  r.Property,
			Label:     fieldLabel(r.Property),
			ValueText: val,
			Status:    status,
			ProvRow:   r,
		})
	}
	return vm
}

func plainFieldValue(r oracle2.FieldRow) (string, string) {
	if r.ValueJSON == "" || r.ValueJSON == "null" {
		return "missing", "missing"
	}
	if s, ok := jsonString(r.ValueJSON); ok {
		if s == "" {
			return "empty", "empty"
		}
		return s, "present"
	}
	return r.ValueJSON, "present"
}

// projectOutgoingPolylines linearly projects held waypoint (x, y) coordinates
// into a fixed viewBox with padding and uniform scale (north = +y is flipped
// upward on screen). Degenerate spans below svgMinSpan (including identical
// points) fall back to svgMinSpan so division by zero never occurs.
func projectOutgoingPolylines(outgoing []RouteVM, paths []PathRecord) []SVGPolylineVM {
	byID := make(map[string]PathRecord, len(paths))
	for _, p := range paths {
		byID[p.ID] = p
	}
	type item struct {
		rvm RouteVM
		pts []TaxiPoint
	}
	var items []item
	minX, maxX, minY, maxY := math.MaxFloat64, -math.MaxFloat64, math.MaxFloat64, -math.MaxFloat64
	for _, rvm := range outgoing {
		p, ok := byID[rvm.PathID]
		if !ok || !p.HasPoints || len(p.Points) == 0 {
			continue
		}
		var valid []TaxiPoint
		for _, pt := range p.Points {
			if math.IsNaN(pt.X) || math.IsNaN(pt.Y) || math.IsInf(pt.X, 0) || math.IsInf(pt.Y, 0) {
				continue
			}
			valid = append(valid, pt)
			if pt.X < minX {
				minX = pt.X
			}
			if pt.X > maxX {
				maxX = pt.X
			}
			if pt.Y < minY {
				minY = pt.Y
			}
			if pt.Y > maxY {
				maxY = pt.Y
			}
		}
		if len(valid) == 0 {
			continue
		}
		items = append(items, item{rvm: rvm, pts: valid})
	}
	if len(items) == 0 {
		return nil
	}
	spanX := maxX - minX
	spanY := maxY - minY
	if spanX < svgMinSpan {
		spanX = svgMinSpan
	}
	if spanY < svgMinSpan {
		spanY = svgMinSpan
	}
	innerW := svgViewWidth - 2*svgPadding
	innerH := svgViewHeight - 2*svgPadding
	scale := math.Min(innerW/spanX, innerH/spanY)
	drawW := (maxX - minX) * scale
	drawH := (maxY - minY) * scale
	offX := svgPadding + (innerW-drawW)/2
	offY := svgPadding + (innerH-drawH)/2

	out := make([]SVGPolylineVM, 0, len(items))
	for _, it := range items {
		coords := make([]string, 0, len(it.pts))
		for _, pt := range it.pts {
			sx := offX + (pt.X-minX)*scale
			sy := offY + (maxY-pt.Y)*scale
			coords = append(coords, fmt.Sprintf("%.1f,%.1f", sx, sy))
		}
		out = append(out, SVGPolylineVM{
			PathID:     it.rvm.PathID,
			TargetID:   it.rvm.TargetID,
			PointsAttr: strings.Join(coords, " "),
		})
	}
	return out
}
