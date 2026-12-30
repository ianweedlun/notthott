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
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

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
// permanent redirect so a natural historical link does not 404. Any query
// string (including the calendar year/month params) is carried to /events so
// /holidays?year=2026&month=1 lands on the same calendar month.
func handleHolidaysRedirect(w http.ResponseWriter, r *http.Request) {
	target := "/events"
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, target, http.StatusMovedPermanently)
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

// Unnamed client holiday rows carry no HolidayNames string. Outside <details>
// they render as a plain player label instead of the raw database placeholder.
const (
	unnamedHolidayLabel = "Unnamed holiday (no name in game data)"
	unnamedHolidayShort = "Unnamed holiday"
)

// eventVisibleName is the plain player-facing label used in the month agenda
// and calendar legend. Named events keep the house [Name] bracket style.
func eventVisibleName(name string) string {
	if name == "" {
		return unnamedHolidayLabel
	}
	return render.BracketName(name)
}

// eventCellName is the compact calendar-cell label (short enough to fit a day
// cell without ellipsis, still never the raw placeholder).
func eventCellName(name string) string {
	if name == "" {
		return unnamedHolidayShort
	}
	return render.BracketName(name)
}

// calTint is one soft house-palette event colour shared by the calendar start
// chip, continuation bands and legend swatch. Max 4 tints, cycled per month.
type calTint struct {
	Accent string // solid swatch / chip left border
	Soft   string // gentle chip background tint
	Band   string // continuation band fill
}

var calTints = []calTint{
	{Accent: "#5eb98a", Soft: "rgba(94,185,138,0.12)", Band: "rgba(94,185,138,0.5)"},  // mint
	{Accent: "#8fb3e8", Soft: "rgba(143,179,232,0.12)", Band: "rgba(143,179,232,0.5)"}, // soft blue
	{Accent: "#c9a86a", Soft: "rgba(201,168,106,0.12)", Band: "rgba(201,168,106,0.5)"}, // gold
	{Accent: "#e06c75", Soft: "rgba(224,108,117,0.12)", Band: "rgba(224,108,117,0.5)"}, // rose
}

func calTintAt(i int) calTint {
	if i < 0 {
		i = -i
	}
	return calTints[i%len(calTints)]
}

func calSwatchStyle(i int) string {
	return "display:inline-block;width:12px;height:12px;border-radius:3px;flex:none;background:" + calTintAt(i).Accent
}

func calChipStyle(i int) string {
	t := calTintAt(i)
	return "display:block;max-width:100%;white-space:normal;overflow-wrap:anywhere;word-break:break-word;font-size:12px;line-height:1.25;padding:1px 5px;border-radius:3px;border:1px solid " + t.Accent + ";background:" + t.Soft
}

func calBandStyle(i int) string {
	return "display:block;height:5px;border-radius:3px;background:" + calTintAt(i).Band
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

// BrowseFilter is the /events query filter (q, page, and calendar month).
type BrowseFilter struct {
	Query string
	Page  int
	Year  int
	Month int
}

// BrowseViewModel is the /events index view model.
type BrowseViewModel struct {
	Query            string
	HasFilters       bool
	Items            []EventVM
	Total            int64
	TotalAll         int
	NameEmpty        int
	Page             int
	PageSize         int
	Start            int
	End              int
	PrevHref         string
	NextHref         string
	Calendar         CalendarMonthVM
	Unlisted         []UnlistedHolidayVM
	UnscheduledCount int
	Unscheduled      []EventVM
}

// UnlistedHolidayVM is one client Holiday row with no title string (empty
// name / HolidayNameID=0). Rendered only inside one closed <details> drawer so
// it never adds a fake unnamed band to the visible calendar.
type UnlistedHolidayVM struct {
	ID       string
	Href     string
	Span     string
	RawLines []string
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
	ScheduleLead    string
	ScheduleExtra   int
	Note            string
}

// CalendarChip is one event marker on a calendar day cell.
type CalendarChip struct {
	ID          string
	Href        string
	DisplayName string
	// VisibleName is the player-facing label rendered in the cell (never the
	// raw placeholder); Label is the continuation-band aria/title text.
	VisibleName string
	// Title is the hover tooltip / aria label: the plain bracket name, or the
	// bracket name plus the exact occurrence range for expanded looping events.
	Title      string
	Unnamed    bool
	ColorIndex  int
	Meta        string
	StartsHere  bool
	// RunningNow is true only on today's cell when the event's held dates
	// actually cover today (never inferred from anything else).
	RunningNow bool
	Label      string
}

// CalendarDay is one day cell of the month grid. Day == 0 marks a blank
// leading/trailing cell outside the month.
type CalendarDay struct {
	Day     int
	DateISO string
	IsToday bool
	Chips   []CalendarChip
}

// Class returns the cell's class list (today gets a distinct class for tests).
func (d CalendarDay) Class() string {
	if d.IsToday {
		return "cal-day cal-today"
	}
	return "cal-day"
}

// TdStyle is the inline cell style. Inline (not compiled utility classes)
// keeps the today highlight visually distinct and the 7 fixed columns inside
// 390px.
func (d CalendarDay) TdStyle() string {
	style := "vertical-align:top;padding:3px;overflow:hidden"
	if d.IsToday {
		style += ";border:1px solid #5eb98a;background:rgba(94,185,138,0.08)"
	}
	return style
}

// CalendarWeek is one row of seven day cells (Monday-first, ISO convention).
type CalendarWeek struct {
	Days []CalendarDay
}

// MonthEventVM is one row of the linear "Events in <month>" summary (and one
// entry of the calendar colour legend).
type MonthEventVM struct {
	ID          string
	Href        string
	DisplayName string
	// Label is the player-facing name ("[Name]" or the unnamed-holiday label).
	Label      string
	Unnamed    bool
	ColorIndex int
	RangeTxt   string
	RunningNow bool
}

// CalendarMonthVM is the month calendar grid rendered above the /events list.
type CalendarMonthVM struct {
	Title          string
	Year           int
	Month          int
	Weekdays       []string
	Weeks          []CalendarWeek
	PrevHref       string
	NextHref       string
	TodayHref      string
	IsCurrentMonth bool
	TodayISO       string
	HasChips       bool
	MonthEvents    []MonthEventVM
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
	SentinelNote   string
	Fields         []FieldVM
	TargetBuild    string
	StatementCount int64
}

func parseBrowseFilter(r *http.Request) (BrowseFilter, error) {
	q := r.URL.Query()
	now := time.Now().UTC()
	f := BrowseFilter{Page: 1}
	f.Year, f.Month = parseCalendarParams(q, now)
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

// parseCalendarParams resolves the viewed calendar month from the `year` and
// `month` query parameters. `month` accepts an integer 1-12 (with an optional
// `year`, e.g. /events?year=2026&month=1) or the legacy YYYY-MM form. Missing
// or invalid values fall back to the current server UTC month — a bad calendar
// param is never an error and never panics.
func parseCalendarParams(q url.Values, now time.Time) (int, int) {
	curY, curM := now.Year(), int(now.Month())
	rawMonth := strings.TrimSpace(q.Get("month"))
	rawYear := strings.TrimSpace(q.Get("year"))
	if rawMonth == "" {
		// A bare year keeps the current month; invalid years are ignored.
		if y, err := strconv.Atoi(rawYear); err == nil && y >= 1900 && y <= 2999 {
			return y, curM
		}
		return curY, curM
	}
	if strings.Contains(rawMonth, "-") {
		if y, m, err := parseMonthParam(rawMonth); err == nil {
			return y, m
		}
		return curY, curM
	}
	m, err := strconv.Atoi(rawMonth)
	if err != nil || m < 1 || m > 12 {
		return curY, curM
	}
	if rawYear == "" {
		return curY, m
	}
	y, err := strconv.Atoi(rawYear)
	if err != nil || y < 1900 || y > 2999 {
		return curY, curM
	}
	return y, m
}

// parseMonthParam parses a legacy YYYY-MM calendar month query parameter.
func parseMonthParam(raw string) (int, int, error) {
	parts := strings.Split(raw, "-")
	if len(parts) != 2 || len(parts[0]) != 4 || len(parts[1]) != 2 {
		return 0, 0, fmt.Errorf("invalid month %q (want YYYY-MM)", raw)
	}
	year, err1 := strconv.Atoi(parts[0])
	month, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || year < 1900 || year > 2999 || month < 1 || month > 12 {
		return 0, 0, fmt.Errorf("invalid month %q (want YYYY-MM)", raw)
	}
	return year, month, nil
}

func addMonth(year, month, delta int) (int, int) {
	total := year*12 + (month - 1) + delta
	return total / 12, total%12 + 1
}

// calHref is the calendar navigation link on /events: ?year=YYYY&month=M.
// The filter query is preserved; the calendar params live only in links (the
// filter <form> keeps its original action and input names untouched).
func calHref(f BrowseFilter, year, month int) string {
	href := fmt.Sprintf("/events?year=%d&month=%d", year, month)
	if f.Query != "" {
		href += "&q=" + url.QueryEscape(f.Query)
	}
	return href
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

func scheduleLead(summary string, more int) (string, int) {
	parts := strings.Split(summary, "; ")
	extra := len(parts) - 1 + more
	if extra < 0 {
		extra = 0
	}
	return parts[0], extra
}

func buildBrowseVM(recs []EventRecord, f BrowseFilter) BrowseViewModel {
	filtered := make([]EventVM, 0, len(recs))
	filteredRecs := make([]EventRecord, 0, len(recs))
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
		lead, extra := scheduleLead(schedSummary, schedMore)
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
			ScheduleLead:    lead,
			ScheduleExtra:   extra,
		})
		filteredRecs = append(filteredRecs, rec)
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
	if vm.Page < 1 {
		vm.Page = 1
	}
	lastPage := lastPageFor(vm.Total, vm.PageSize)
	if vm.Page > lastPage {
		return vm
	}
	startIdx := (vm.Page - 1) * vm.PageSize
	endIdx := startIdx + vm.PageSize
	if endIdx > len(filtered) {
		endIdx = len(filtered)
	}
	if startIdx > len(filtered) {
		startIdx = len(filtered)
	}
	vm.Items = filtered[startIdx:endIdx]
	pageRecs := filteredRecs[startIdx:endIdx]
	if len(vm.Items) > 0 {
		vm.Start = startIdx + 1
		vm.End = endIdx
	}
	vm.Calendar = buildCalendarVM(pageRecs, f, time.Now().UTC())
	for _, rec := range pageRecs {
		if rec.Name != "" {
			continue
		}
		span, rawLines := unlistedHolidaySpan(rec)
		vm.Unlisted = append(vm.Unlisted, UnlistedHolidayVM{
			ID:       rec.ID,
			Href:     "/events/" + rec.ID,
			Span:     span,
			RawLines: rawLines,
		})
	}
	for i, rec := range pageRecs {
		if rec.Name == "" {
			continue
		}
		if !eventHasHeldDates(rec) {
			vm.UnscheduledCount++
			item := vm.Items[i]
			if eventSentinelOnly(rec) {
				item.Note = sentinelEventNote(rec)
			}
			vm.Unscheduled = append(vm.Unscheduled, item)
		}
	}
	if vm.Page > 1 {
		vm.PrevHref = browseHref(f, vm.Page-1)
	}
	if vm.Page < lastPage {
		vm.NextHref = browseHref(f, vm.Page+1)
	}
	return vm
}

// eventHasHeldDates reports whether the record carries at least one decodable
// client Holidays schedule date (never invents a date for sentinel/empty slots).
func eventHasHeldDates(rec EventRecord) bool {
	dates, present := eventDates(rec)
	if !present {
		return false
	}
	for _, r := range dates {
		if r == 0 || r > math.MaxUint32 {
			continue
		}
		if _, ok := DecodeHolidayDate(uint32(r)); ok {
			return true
		}
	}
	return false
}

func eventDurationHours(rec EventRecord) int {
	if !rec.DurationSet {
		return 0
	}
	v, err := strconv.ParseInt(strings.TrimSpace(rec.Duration), 10, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return int(v)
}

// durationSpanLabel renders a held Holidays.Duration (hours) as exact days when
// divisible by 24, otherwise exact hours. Never rounds or guesses.
func durationSpanLabel(hours int) string {
	if hours <= 0 {
		return ""
	}
	if hours%24 == 0 {
		days := hours / 24
		if days == 1 {
			return "1 day"
		}
		return fmt.Sprintf("%d days", days)
	}
	if hours == 1 {
		return "1 hour"
	}
	return fmt.Sprintf("%d hours", hours)
}

func chipMeta(st time.Time, durHours int) string {
	var parts []string
	if st.Hour() != 0 || st.Minute() != 0 {
		parts = append(parts, fmt.Sprintf("%02d:%02d", st.Hour(), st.Minute()))
	}
	if lbl := durationSpanLabel(durHours); lbl != "" {
		parts = append(parts, lbl)
	}
	return strings.Join(parts, " · ")
}

type calendarDayAcc struct {
	started    bool
	meta       string
	looping    bool
	rangeLabel string
	covered    bool
}

type calendarSpan struct {
	start, end time.Time
	durHours   int64
	looping    bool
}

// eventSpansForMonth returns the concrete occurrences of one record that
// intersect the viewed month. Literal client dates are used as-is; looping
// Holidays rows (measured: Looping=1 ⇒ Duration_1>0, IDs 1840–1842) expand from
// each concrete Date_* anchor by step = Duration_0 + Duration_1 hours with a
// Duration_0-hour span. No date or interval is ever invented: a row that is
// not flagged looping or lacks both durations stays literal.
func eventSpansForMonth(rec EventRecord, year, month int, monthStart, monthEnd time.Time) []calendarSpan {
	dates, present := eventDates(rec)
	if !present {
		return nil
	}
	durHours := eventDurationHours(rec)
	var spans []calendarSpan
	seen := map[int64]bool{}
	add := func(sp calendarSpan) {
		if sp.start.Before(monthEnd) && sp.end.After(monthStart) {
			if !seen[sp.start.Unix()] {
				seen[sp.start.Unix()] = true
				spans = append(spans, sp)
			}
		}
	}
	if spanHours, stepHours, looping := eventLoopParams(rec); looping {
		spanDur := time.Duration(spanHours) * time.Hour
		stepDur := time.Duration(stepHours) * time.Hour
		for _, r := range dates {
			if r == 0 || r > math.MaxUint32 {
				continue
			}
			d, ok := DecodeHolidayDate(uint32(r))
			if !ok || d.Recurring || d.Year == 0 {
				continue
			}
			anchor := time.Date(d.Year, time.Month(d.Month), d.Day, d.Hour, d.Minute, 0, 0, time.UTC)
			lo := monthStart.Add(-spanDur)
			kStart := floorDivInt64(int64(lo.Sub(anchor)), int64(stepDur))
			for k, guard := kStart, 0; guard < 1000; k, guard = k+1, guard+1 {
				st := anchor.Add(time.Duration(k) * stepDur)
				if !st.Before(monthEnd) {
					break
				}
				add(calendarSpan{start: st, end: st.Add(spanDur), durHours: spanHours, looping: true})
			}
		}
		sort.Slice(spans, func(i, j int) bool { return spans[i].start.Before(spans[j].start) })
		return spans
	}
	for _, r := range dates {
		if r == 0 || r > math.MaxUint32 {
			continue
		}
		d, ok := DecodeHolidayDate(uint32(r))
		if !ok {
			continue
		}
		candidateYears := []int{d.Year}
		if d.Recurring {
			candidateYears = []int{year - 1, year}
		}
		for _, cy := range candidateYears {
			st := time.Date(cy, time.Month(d.Month), d.Day, d.Hour, d.Minute, 0, 0, time.UTC)
			if st.Month() != time.Month(d.Month) || st.Day() != d.Day {
				continue // e.g. Feb 29 in a non-leap year
			}
			if durHours <= 0 {
				if !st.Before(monthStart) && st.Before(monthEnd) {
					add(calendarSpan{start: st, end: st.Add(time.Hour), durHours: 0})
				}
				continue
			}
			add(calendarSpan{start: st, end: st.Add(time.Duration(durHours) * time.Hour), durHours: int64(durHours)})
		}
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start.Before(spans[j].start) })
	return spans
}

func floorDivInt64(a, b int64) int64 {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// buildCalendarVM lays out one month of day cells (Sunday-first, matching the
// client calendar convention) and marks, for each named filtered event, the
// days its client start date (Holidays.Date_*, decoded by DecodeHolidayDate)
// plus held duration (Holidays.Duration, hours) covers. Looping named events
// (Call to Arms weeklies) expand their recurrence across the month. Rows with
// no client title string are kept out of the visible grid (they live in one
// closed "Unlisted internal calendar records" drawer). A chip links the event
// on its start day; continuation days carry a linked text-free bar. No
// schedule date is ever fabricated.
//
// `now` is injected so "today" highlighting and the Running-now marker are
// deterministic in tests and always derive from the server UTC date.
func buildCalendarVM(recs []EventRecord, f BrowseFilter, now time.Time) CalendarMonthVM {
	now = now.UTC()
	year, month := f.Year, f.Month
	if year < 1900 || year > 2999 {
		year, month = now.Year(), int(now.Month())
	}
	if month < 1 || month > 12 {
		month = int(now.Month())
	}
	monthStart := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, 0)
	daysInMonth := monthStart.AddDate(0, 1, -1).Day()
	isCurrentMonth := year == now.Year() && month == int(now.Month())
	todayDay := 0
	if isCurrentMonth {
		todayDay = now.Day()
	}
	prevY, prevM := addMonth(year, month, -1)
	nextY, nextM := addMonth(year, month, 1)
	vm := CalendarMonthVM{
		Title:          fmt.Sprintf("%s %d", time.Month(month).String(), year),
		Year:           year,
		Month:          month,
		Weekdays:       []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"},
		PrevHref:       calHref(f, prevY, prevM),
		NextHref:       calHref(f, nextY, nextM),
		TodayHref:      calHref(f, now.Year(), int(now.Month())),
		IsCurrentMonth: isCurrentMonth,
		TodayISO:       now.Format("2006-01-02"),
	}

	accByDay := make([]map[string]*calendarDayAcc, daysInMonth+1)
	acc := func(day int, id string) *calendarDayAcc {
		if accByDay[day] == nil {
			accByDay[day] = map[string]*calendarDayAcc{}
		}
		a := accByDay[day][id]
		if a == nil {
			a = &calendarDayAcc{}
			accByDay[day][id] = a
		}
		return a
	}

	type monthRange struct {
		minDay, maxDay int
		runningNow     bool
	}
	rangesByID := map[string][]*monthRange{}

	for _, rec := range recs {
		if rec.Name == "" {
			continue // no-title rows are listed only in the unlisted-records drawer
		}
		spans := eventSpansForMonth(rec, year, month, monthStart, monthEnd)
		for _, sp := range spans {
			rg := &monthRange{minDay: daysInMonth + 1, maxDay: 0}
			coveredAny := false
			for day := 1; day <= daysInMonth; day++ {
				dayStart := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
				dayEnd := dayStart.AddDate(0, 0, 1)
				startsHere := !sp.start.Before(dayStart) && sp.start.Before(dayEnd)
				covers := startsHere
				if sp.durHours > 0 {
					covers = sp.start.Before(dayEnd) && sp.end.After(dayStart)
				}
				if !covers && !startsHere {
					continue
				}
				coveredAny = true
				a := acc(day, rec.ID)
				a.covered = true
				if startsHere {
					a.started = true
					if sp.looping {
						a.looping = true
						a.rangeLabel = occurrenceRangeLabel(sp.start, sp.end)
					} else {
						a.meta = chipMeta(sp.start, int(sp.durHours))
					}
				}
				if day < rg.minDay {
					rg.minDay = day
				}
				if day > rg.maxDay {
					rg.maxDay = day
				}
				if day == todayDay {
					rg.runningNow = true
				}
			}
			if coveredAny {
				rangesByID[rec.ID] = append(rangesByID[rec.ID], rg)
			}
		}
	}

	// Deterministic soft colour per named event present in the viewed month, in
	// recs order (max 4 tints, cycled). The same index drives the start chip,
	// the continuation bands and the legend swatch.
	colorByID := map[string]int{}
	nextColor := 0
	for _, rec := range recs {
		if rec.Name == "" {
			continue
		}
		for day := 1; day <= daysInMonth; day++ {
			if accByDay[day][rec.ID] != nil {
				colorByID[rec.ID] = nextColor
				nextColor++
				break
			}
		}
	}

	days := make([]CalendarDay, daysInMonth)
	for day := 1; day <= daysInMonth; day++ {
		cd := CalendarDay{
			Day:     day,
			DateISO: fmt.Sprintf("%04d-%02d-%02d", year, month, day),
			IsToday: day == todayDay,
		}
		for _, rec := range recs {
			if rec.Name == "" {
				continue
			}
			a := accByDay[day][rec.ID]
			if a == nil {
				continue
			}
			runningNow := day == todayDay
			visible := eventCellName(rec.Name)
			chip := CalendarChip{
				ID:          rec.ID,
				Href:        "/events/" + rec.ID,
				DisplayName: displayName(rec.Name),
				VisibleName: visible,
				Title:       visible,
				ColorIndex:  colorByID[rec.ID],
				StartsHere:  a.started,
				RunningNow:  runningNow,
			}
			vm.HasChips = true
			if a.started {
				if a.looping {
					chip.Meta = a.rangeLabel
					chip.Title = visible + " — " + a.rangeLabel
				} else {
					chip.Meta = a.meta
				}
			} else {
				chip.Label = visible + " continues"
			}
			cd.Chips = append(cd.Chips, chip)
		}
		days[day-1] = cd
	}

	abbr := time.Month(month).String()[:3]
	for _, rec := range recs {
		if rec.Name == "" {
			continue
		}
		rgs := rangesByID[rec.ID]
		if len(rgs) == 0 {
			continue
		}
		var parts []string
		runningNow := false
		for _, rg := range rgs {
			part := fmt.Sprintf("%s %d", abbr, rg.minDay)
			if rg.maxDay != rg.minDay {
				part = fmt.Sprintf("%s %d–%d", abbr, rg.minDay, rg.maxDay)
			}
			parts = append(parts, part)
			runningNow = runningNow || rg.runningNow
		}
		vm.MonthEvents = append(vm.MonthEvents, MonthEventVM{
			ID:          rec.ID,
			Href:        "/events/" + rec.ID,
			DisplayName: displayName(rec.Name),
			Label:       eventVisibleName(rec.Name),
			Unnamed:     false,
			ColorIndex:  colorByID[rec.ID],
			RangeTxt:    strings.Join(parts, ", "),
			RunningNow:  runningNow,
		})
	}

	leading := int(monthStart.Weekday())
	cells := make([]CalendarDay, 0, leading+daysInMonth+7)
	for i := 0; i < leading; i++ {
		cells = append(cells, CalendarDay{})
	}
	cells = append(cells, days...)
	for len(cells)%7 != 0 {
		cells = append(cells, CalendarDay{})
	}
	for i := 0; i < len(cells); i += 7 {
		vm.Weeks = append(vm.Weeks, CalendarWeek{Days: cells[i : i+7]})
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
	if eventSentinelOnly(*rec) {
		if rec.Name == "" {
			vm.SentinelNote = unnamedNoDateNote
		} else {
			vm.SentinelNote = sentinelEventNote(*rec)
		}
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
