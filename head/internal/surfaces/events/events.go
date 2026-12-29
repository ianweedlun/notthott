// Package events serves the /events browse index and /events/{id} detail pages
// over the canonical `holiday` statement kind (client export build
// 1.60.1.71619 — the client's world-event calendar table).
//
// Statements held for `holiday`: name (18 resolved / 5 explicit empties from
// HolidayNames), duration, flags, plus the measured aux columns (region,
// looping, holiday_name_id, holiday_description_id, priority,
// calendar_filter_type, duration_1..9, dates, calendar_flags,
// texture_file_data_ids).
//
// Flags / calendar flags / region are decoded with the pinned export's own
// WoWDBDefs definitions (shipped with the export, defs_wowdbdefs_commit
// 3a7954cf): Holidays.Flags &1 IsRegionwide, &2 DontShowInCalendar,
// &4 DontDisplayEnd, &8 DontDisplayBanner, &0x10 NotAvailableClientSide;
// CalendarFlags 1 = Alliance, 2 = Horde; Region 0x001 = us, 0x002 = kr,
// 0x004 = eu, 0x008 = tw, 0x010 = cn, 0x020 = pv, 0x040 = at, 0x080 = xx,
// 0x100 = qa, 0x200 = other qa, 0x400 = bl. Calendar date values are packed
// client Holidays.Date_* start dates (year bits 31 = every year); the HTML pages
// show decoded schedule dates alongside raw values, which stay in provenance.
package events

import (
	"context"
	"encoding/json"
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

const (
	kindHoliday       = "holiday"
	notAvailableName  = "(name not available)"
	eventsDefaultSize = 50
)

// Querier is the statement-model surface this package reads.
type Querier interface {
	BuildMeta(ctx context.Context) (oracle2.BuildMeta, error)
	Events(ctx context.Context) ([]EventRecord, error)
	Event(ctx context.Context, id string) (*EventRecord, error)
	Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error)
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
	return poolQuerier{pool}, nil
}

// Routes exports the events surface routes (browse index + event detail page).
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/events", Handler: handleBrowse},
		{Method: http.MethodGet, Pattern: "/events/{id}", Handler: handleDetail},
		// /holidays is a legacy alias for the events surface: permanent redirect,
		// /events stays the single source of truth for content and API.
		{Method: http.MethodGet, Pattern: "/holidays", Handler: handleHolidaysRedirect},
	}
}

// handleHolidaysRedirect aliases the retired /holidays path to /events with a
// permanent redirect so a natural historical link does not 404.
func handleHolidaysRedirect(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/events", http.StatusMovedPermanently)
}

// EventRecord is one holiday entity with its parsed statement values and rows.
type EventRecord struct {
	ID          string
	Name        string
	Duration    string
	DurationSet bool
	Flags       int64
	FlagsSet    bool
	Fields      []oracle2.FieldRow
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
		return nil, fmt.Errorf("query v_field_provenance: %w", err)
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
			return nil, fmt.Errorf("scan v_field_provenance: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate v_field_provenance: %w", err)
	}
	return out, nil
}

func (q poolQuerier) Events(ctx context.Context) ([]EventRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'holiday' ORDER BY entity_id, property`)
	if err != nil {
		return nil, err
	}
	byID := make(map[string][]oracle2.FieldRow)
	for _, r := range rows {
		byID[r.EntityID] = append(byID[r.EntityID], r)
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.SliceStable(ids, func(i, j int) bool { return numericIDLess(ids[i], ids[j]) })
	out := make([]EventRecord, 0, len(ids))
	for _, id := range ids {
		out = append(out, buildEventRecord(id, byID[id]))
	}
	return out, nil
}

func (q poolQuerier) Event(ctx context.Context, id string) (*EventRecord, error) {
	rows, err := q.queryFieldRows(ctx, `WHERE kind = 'holiday' AND entity_id = $1 ORDER BY property`, id)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	rec := buildEventRecord(id, rows)
	return &rec, nil
}

func (q poolQuerier) Statements(ctx context.Context, id string) ([]oracle2.StatementRow, error) {
	return oracle2.QueryEntityStatements(ctx, q.pool, kindHoliday, id)
}

func jsonString(raw string) string {
	var s string
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return ""
	}
	return s
}

func jsonInt(raw string) (int64, bool) {
	var v int64
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return 0, false
	}
	return v, true
}

func buildEventRecord(id string, rows []oracle2.FieldRow) EventRecord {
	rec := EventRecord{ID: id, Fields: rows}
	for _, r := range rows {
		switch r.Property {
		case "name":
			rec.Name = jsonString(r.ValueJSON)
		case "duration":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.Duration = strconv.FormatInt(v, 10)
				rec.DurationSet = true
			}
		case "flags":
			if v, ok := jsonInt(r.ValueJSON); ok {
				rec.Flags = v
				rec.FlagsSet = true
			}
		}
	}
	return rec
}

func numericIDLess(a, b string) bool {
	ai, aerr := strconv.ParseInt(a, 10, 64)
	bi, berr := strconv.ParseInt(b, 10, 64)
	if aerr == nil && berr == nil {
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

// decodeHolidayFlags decodes Holidays.Flags from the pinned export's WoWDBDefs
// definition. Unknown bits stay unlabelled and are never guessed.
func decodeHolidayFlags(v int64) string {
	if v == 0 {
		return "No flags"
	}
	bits := []struct {
		mask  int64
		label string
	}{
		{1, "Is regionwide"},
		{2, "Don't show in calendar"},
		{4, "Don't display end"},
		{8, "Don't display banner"},
		{16, "Not available client-side"},
	}
	var parts []string
	known := int64(0)
	for _, b := range bits {
		if v&b.mask != 0 {
			parts = append(parts, b.label)
			known |= b.mask
		}
	}
	if rest := v &^ known; rest != 0 {
		parts = append(parts, fmt.Sprintf("Unknown flag bits %d", rest))
	}
	return strings.Join(parts, " · ")
}

// decodeCalendarFlags decodes Holidays.CalendarFlags (1 = Alliance, 2 = Horde).
func decodeCalendarFlags(v int64) string {
	if v == 0 {
		return "No calendar flags"
	}
	var parts []string
	known := int64(0)
	if v&1 != 0 {
		parts = append(parts, "Alliance")
		known |= 1
	}
	if v&2 != 0 {
		parts = append(parts, "Horde")
		known |= 2
	}
	if rest := v &^ known; rest != 0 {
		parts = append(parts, fmt.Sprintf("Unknown bits %d", rest))
	}
	return strings.Join(parts, " · ")
}

// decodeRegion decodes the Cfg_Region group-mask bits documented in the
// pinned export's WoWDBDefs Holidays definition.
func decodeRegion(v int64) string {
	if v == 0 {
		return "No region bits set"
	}
	bits := []struct {
		mask  int64
		label string
	}{
		{0x001, "US"},
		{0x002, "KR"},
		{0x004, "EU"},
		{0x008, "TW"},
		{0x010, "CN"},
		{0x020, "PV"},
		{0x040, "AT"},
		{0x080, "XX"},
		{0x100, "QA"},
		{0x200, "Other QA"},
		{0x400, "BL"},
	}
	var parts []string
	known := int64(0)
	for _, b := range bits {
		if v&b.mask != 0 {
			parts = append(parts, b.label)
			known |= b.mask
		}
	}
	if rest := v &^ known; rest != 0 {
		parts = append(parts, fmt.Sprintf("Unknown region bits %d", rest))
	}
	return strings.Join(parts, " · ")
}

func jsonIntArrayLen(raw string) (int, bool) {
	var arr []int64
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return 0, false
	}
	return len(arr), true
}

// BrowseFilter is the /events query filter (q and page only).
type BrowseFilter struct {
	Query string
	Page  int
}

// BrowseViewModel is the /events index view model.
type BrowseViewModel struct {
	Query      string
	HasFilters bool
	Items      []EventVM
	Total      int64
	TotalAll   int
	NameEmpty  int
	Page       int
	PageSize   int
	Start      int
	End        int
	PrevHref   string
	NextHref   string
}

// EventVM is one world-event row on the browse index.
type EventVM struct {
	ID              string
	Href            string
	Name            string
	DisplayName     string
	Duration        string
	DurationTxt     string
	FlagsTxt        string
	ScheduleSummary string
	ScheduleMore    int
}

// FieldVM is one human-labelled statement row with its provenance drawer.
type FieldVM struct {
	Property  string
	Label     string
	ValueText string
	Status    string
	ProvRow   oracle2.FieldRow
	Stmts     []oracle2.StatementRow
}

// DetailViewModel is the /events/{id} view model.
type DetailViewModel struct {
	ID             string
	Name           string
	DisplayName    string
	DurationTxt    string
	FlagsTxt       string
	ScheduleLines  []string
	Fields         []FieldVM
	TargetBuild    string
	StatementCount int64
}

func parseBrowseFilter(r *http.Request) (BrowseFilter, error) {
	q := r.URL.Query()
	f := BrowseFilter{Page: 1}
	f.Query = strings.TrimSpace(q.Get("q"))
	if raw := strings.TrimSpace(q.Get("page")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 {
			return f, fmt.Errorf("invalid page %q", raw)
		}
		f.Page = v
	}
	return f, nil
}

func browseHref(f BrowseFilter, page int) string {
	v := url.Values{}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	qs := v.Encode()
	if qs == "" {
		return "/events"
	}
	return "/events?" + qs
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

func durationText(rec EventRecord) string {
	if rec.DurationSet {
		return rec.Duration
	}
	return ""
}

func buildBrowseVM(recs []EventRecord, f BrowseFilter) BrowseViewModel {
	filtered := make([]EventVM, 0, len(recs))
	queryLower := strings.ToLower(f.Query)
	nameEmpty := 0
	for _, rec := range recs {
		if rec.Name == "" {
			nameEmpty++
		}
		if queryLower != "" && !strings.Contains(strings.ToLower(displayName(rec.Name)), queryLower) {
			continue
		}
		flagsTxt := "No flags"
		if rec.FlagsSet {
			flagsTxt = decodeHolidayFlags(rec.Flags)
		}
		dur := durationText(rec)
		durTxt := "Duration not recorded"
		if dur != "" {
			durTxt = "Duration " + dur
		}
		schedSummary, schedMore := holidayScheduleSummary(eventDates(rec))
		filtered = append(filtered, EventVM{
			ID:              rec.ID,
			Href:            "/events/" + rec.ID,
			Name:            rec.Name,
			DisplayName:     displayName(rec.Name),
			Duration:        dur,
			DurationTxt:     durTxt,
			FlagsTxt:        flagsTxt,
			ScheduleSummary: schedSummary,
			ScheduleMore:    schedMore,
		})
	}
	vm := BrowseViewModel{
		Query:      f.Query,
		HasFilters: f.Query != "",
		Total:      int64(len(filtered)),
		TotalAll:   len(recs),
		NameEmpty:  nameEmpty,
		Page:       f.Page,
		PageSize:   eventsDefaultSize,
	}
	lastPage := lastPageFor(vm.Total, vm.PageSize)
	if f.Page > lastPage {
		return vm
	}
	startIdx := (f.Page - 1) * vm.PageSize
	endIdx := startIdx + vm.PageSize
	if endIdx > len(filtered) {
		endIdx = len(filtered)
	}
	if startIdx > len(filtered) {
		startIdx = len(filtered)
	}
	vm.Items = filtered[startIdx:endIdx]
	if len(vm.Items) > 0 {
		vm.Start = startIdx + 1
		vm.End = endIdx
	}
	if f.Page > 1 {
		vm.PrevHref = browseHref(f, f.Page-1)
	}
	if f.Page < lastPage {
		vm.NextHref = browseHref(f, f.Page+1)
	}
	return vm
}

func handleBrowse(w http.ResponseWriter, r *http.Request) {
	filter, err := parseBrowseFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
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
	recs, err := q.Events(r.Context())
	if err != nil {
		http.Error(w, "database error", http.StatusInternalServerError)
		return
	}
	vm := buildBrowseVM(recs, filter)
	lastPage := lastPageFor(vm.Total, vm.PageSize)
	if filter.Page > lastPage {
		pageMeta := render.PageMeta{Title: "World events", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		_ = OutOfRangePage(pageMeta, filter.Page, lastPage, browseHref(filter, lastPage), vm.TotalAll > 0, vm.HasFilters).Render(r.Context(), w)
		return
	}
	pageMeta := render.PageMeta{Title: "World events", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := BrowsePage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func handleDetail(w http.ResponseWriter, r *http.Request) {
	rawID := strings.TrimSpace(platform.URLParam(r, "id"))
	idVal, err := strconv.ParseInt(rawID, 10, 64)
	if rawID == "" || err != nil {
		http.Error(w, "Invalid event ID.", http.StatusBadRequest)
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
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	rec, err := q.Event(r.Context(), id)
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if rec == nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusNotFound)
		pageMeta := render.PageMeta{Title: "World event not available", Build: meta.TargetBuild, StatementCount: meta.StatementCount}
		_ = NotFoundPage(pageMeta, id).Render(r.Context(), w)
		return
	}
	stmts, err := q.Statements(r.Context(), id)
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	vm := buildDetailVM(rec, meta, stmts)
	title := vm.DisplayName
	if rec.Name == "" {
		title = "World event #" + vm.ID
	}
	pageMeta := render.PageMeta{Title: title, Build: meta.TargetBuild, StatementCount: meta.StatementCount}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := DetailPage(pageMeta, vm).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func buildDetailVM(rec *EventRecord, meta oracle2.BuildMeta, stmts []oracle2.StatementRow) DetailViewModel {
	vm := DetailViewModel{
		ID:             rec.ID,
		Name:           rec.Name,
		DisplayName:    displayName(rec.Name),
		ScheduleLines:  holidayScheduleDetailLines(eventDates(*rec)),
		TargetBuild:    meta.TargetBuild,
		StatementCount: meta.StatementCount,
	}
	if rec.DurationSet {
		vm.DurationTxt = "Duration " + rec.Duration
	}
	if rec.FlagsSet {
		vm.FlagsTxt = decodeHolidayFlags(rec.Flags)
	}
	stmtsByProp := make(map[string][]oracle2.StatementRow)
	for _, st := range stmts {
		stmtsByProp[st.Property] = append(stmtsByProp[st.Property], st)
	}
	for _, r := range rec.Fields {
		f := FieldVM{
			Property: r.Property,
			Label:    eventFieldLabel(r.Property),
			ProvRow:  r,
			Stmts:    stmtsByProp[r.Property],
		}
		switch {
		case r.Property == "name":
			if rec.Name == "" {
				f.ValueText = "empty — no HolidayNames row for this holiday name ID"
				f.Status = "empty"
			} else {
				f.ValueText = rec.Name
				f.Status = "present"
			}
		case r.Property == "duration":
			f.ValueText = rec.Duration
			f.Status = "present"
		case r.Property == "flags":
			if v, ok := jsonInt(r.ValueJSON); ok {
				f.ValueText = decodeHolidayFlags(v)
			} else {
				f.ValueText = "Flags — raw value in provenance"
			}
			f.Status = "present"
		case r.Property == "region":
			if v, ok := jsonInt(r.ValueJSON); ok {
				f.ValueText = decodeRegion(v)
			} else {
				f.ValueText = "Region — raw value in provenance"
			}
			f.Status = "present"
		case r.Property == "looping":
			if v, ok := jsonInt(r.ValueJSON); ok && v != 0 {
				f.ValueText = "Looping"
			} else {
				f.ValueText = "Not looping"
			}
			f.Status = "present"
		case r.Property == "calendar_flags":
			if n, ok := jsonIntArrayLen(r.ValueJSON); ok && n > 0 {
				var arr []int64
				_ = json.Unmarshal([]byte(r.ValueJSON), &arr)
				var decoded []string
				for _, v := range arr {
					decoded = append(decoded, decodeCalendarFlags(v))
				}
				f.ValueText = strings.Join(decoded, " · ")
			} else {
				f.ValueText = "No calendar flags"
			}
			f.Status = "present"
		case r.Property == "dates":
			if n, ok := jsonIntArrayLen(r.ValueJSON); ok {
				if n == 1 {
					f.ValueText = "1 recorded calendar value — raw in provenance"
				} else {
					f.ValueText = fmt.Sprintf("%d recorded calendar values — raw in provenance", n)
				}
			} else {
				f.ValueText = "Calendar dates — raw value in provenance"
			}
			f.Status = "present"
		case r.Property == "texture_file_data_ids":
			if n, ok := jsonIntArrayLen(r.ValueJSON); ok {
				if n == 1 {
					f.ValueText = "1 texture file ID — raw in provenance"
				} else {
					f.ValueText = fmt.Sprintf("%d texture file IDs — raw in provenance", n)
				}
			} else {
				f.ValueText = "Texture file IDs — raw value in provenance"
			}
			f.Status = "present"
		case r.Property == "calendar_filter_type":
			f.ValueText = "Enum code — raw value in provenance"
			f.Status = "present"
		default:
			f.ValueText, f.Status = plainFieldValue(r)
		}
		vm.Fields = append(vm.Fields, f)
	}
	return vm
}

func plainFieldValue(r oracle2.FieldRow) (string, string) {
	if r.ValueJSON == "" || r.ValueJSON == "null" {
		return "missing", "missing"
	}
	s, ok := oracle2.DecodeJSONString(r.ValueJSON)
	if !ok {
		return r.ValueJSON, "present"
	}
	if s == "" {
		return "empty", "empty"
	}
	return s, "present"
}

func eventFieldLabel(prop string) string {
	switch prop {
	case "name":
		return "Name"
	case "duration":
		return "Duration"
	case "flags":
		return "Flags"
	case "region":
		return "Region"
	case "looping":
		return "Looping"
	case "holiday_name_id":
		return "Holiday name ID"
	case "holiday_description_id":
		return "Holiday description ID"
	case "priority":
		return "Priority"
	case "calendar_filter_type":
		return "Calendar filter"
	case "dates":
		return "Calendar dates"
	case "calendar_flags":
		return "Calendar flags"
	case "texture_file_data_ids":
		return "Texture file IDs"
	}
	if strings.HasPrefix(prop, "duration_") {
		if n, err := strconv.Atoi(strings.TrimPrefix(prop, "duration_")); err == nil && n >= 1 && n <= 9 {
			return fmt.Sprintf("Duration %d", n)
		}
	}
	return humanizeProperty(prop)
}

func humanizeProperty(prop string) string {
	s := strings.TrimSpace(strings.ReplaceAll(prop, "_", " "))
	if s == "" {
		return "Property"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
