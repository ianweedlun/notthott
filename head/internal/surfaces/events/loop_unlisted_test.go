package events

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func loopingHoliday(id, name string, anchor uint32, dur0, dur1 int) EventRecord {
	rec := EventRecord{
		ID: id, Name: name, Duration: fmt.Sprintf("%d", dur0), DurationSet: true,
		Fields: []oracle2.FieldRow{
			fieldRow(id, "name", `"`+name+`"`),
			fieldRow(id, "duration", fmt.Sprintf("%d", dur0)),
			fieldRow(id, "duration_1", fmt.Sprintf("%d", dur1)),
			fieldRow(id, "looping", `1`),
			fieldRow(id, "dates", fmt.Sprintf("[%d]", anchor)),
		},
	}
	return rec
}

func callToArmsFixture() []EventRecord {
	// Anchors and durations measured from the pinned client Holidays table.
	return []EventRecord{
		loopingHoliday("1840", "Call to Arms: Darkspear Islands", 439695872, 168, 336), // 2026-04-21 08:00
		loopingHoliday("1841", "Call to Arms: Arathi Basin", 439810560, 168, 336),      // 2026-04-28 08:00
		loopingHoliday("1842", "Call to Arms: Warsong Gulch", 440482304, 168, 336),     // 2026-05-05 08:00
	}
}

// TestLoopingCallToArmsDecemberMatchesClientCalendar pins the measured client
// recurrence: span = Duration_0 (168h), step = Duration_0 + Duration_1
// (504h = 21 days). December 2026 then matches the in-game calendar screenshot:
// Dec 1 WSG start + AB ends, Dec 8 Darkspear starts + WSG ends, Dec 15 AB starts
// + Darkspear ends, Dec 22 WSG starts + AB ends, Dec 29 Darkspear starts + WSG
// ends.
func TestLoopingCallToArmsDecemberMatchesClientCalendar(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	filter := BrowseFilter{Year: 2026, Month: 12}
	recs := callToArmsFixture()
	vm := buildCalendarVM(recs, filter, now)

	starts := map[string]string{
		"2026-12-01": "1842",
		"2026-12-08": "1840",
		"2026-12-15": "1841",
		"2026-12-22": "1842",
		"2026-12-29": "1840",
	}
	conts := map[string]string{
		"2026-12-01": "1841",
		"2026-12-08": "1842",
		"2026-12-15": "1840",
		"2026-12-22": "1841",
		"2026-12-29": "1842",
	}
	for iso, id := range starts {
		cell := calendarCell(vm, iso)
		chip := chipFor(cell, id)
		if chip == nil || !chip.StartsHere {
			t.Fatalf("%s: expected start chip for %s, got %+v", iso, id, chip)
		}
	}
	for iso, id := range conts {
		cell := calendarCell(vm, iso)
		chip := chipFor(cell, id)
		if chip == nil || chip.StartsHere {
			t.Fatalf("%s: expected continuation for %s, got %+v", iso, id, chip)
		}
	}
	// Exact occurrence ranges shown as the chip meta/tooltip.
	wantRanges := map[string]string{
		"2026-12-01|1842": "Dec 1, 08:00 – Dec 8, 08:00",
		"2026-12-08|1840": "Dec 8, 08:00 – Dec 15, 08:00",
		"2026-12-15|1841": "Dec 15, 08:00 – Dec 22, 08:00",
		"2026-12-22|1842": "Dec 22, 08:00 – Dec 29, 08:00",
		"2026-12-29|1840": "Dec 29, 2026, 08:00 – Jan 5, 2027, 08:00",
	}
	for key, want := range wantRanges {
		parts := strings.Split(key, "|")
		chip := chipFor(calendarCell(vm, parts[0]), parts[1])
		if chip == nil {
			t.Fatalf("%s missing chip", key)
		}
		if chip.Meta != want {
			t.Errorf("%s meta = %q, want %q", key, chip.Meta, want)
		}
		if !strings.Contains(chip.Title, "[Call to Arms:") || !strings.Contains(chip.Title, want) {
			t.Errorf("%s title = %q, want bracket name + range %q", key, chip.Title, want)
		}
	}
	// No Call to Arms on the off-Tuesday Dec 9 / Dec 16 / Dec 23 (the pattern
	// is 2-on, 1-off per three-week rotation).
	for _, iso := range []string{"2026-12-02", "2026-12-09", "2026-12-16", "2026-12-23"} {
		if cell := calendarCell(vm, iso); cell != nil {
			for _, chip := range cell.Chips {
				if chip.StartsHere {
					t.Errorf("%s unexpectedly starts %s: %+v", iso, chip.ID, chip)
				}
			}
		}
	}
	wantMonthRanges := map[string]string{
		"1840": "Dec 8–15, Dec 29–31",
		"1841": "Dec 1, Dec 15–22",
		"1842": "Dec 1–8, Dec 22–29",
	}
	for id, want := range wantMonthRanges {
		me := monthEventFor(vm, id)
		if me == nil {
			t.Fatalf("December MonthEvents missing %s", id)
		}
		if me.RangeTxt != want {
			t.Errorf("%s RangeTxt = %q, want %q", id, me.RangeTxt, want)
		}
	}
	if me := monthEventFor(vm, "1840"); me == nil || !me.RunningNow {
		t.Errorf("1840 should be RunningNow on Dec 30 (occurrence Dec 29 – Jan 5): %+v", me)
	}
	for _, id := range []string{"1841", "1842"} {
		if me := monthEventFor(vm, id); me == nil || me.RunningNow {
			t.Errorf("%s must not be RunningNow on Dec 30: %+v", id, me)
		}
	}
}

// TestLoopingCallToArmsJanuaryCarryover pins cross-year occurrence math in the
// January 2027 grid: Darkspear continues Jan 1–5, Arathi Basin starts Jan 5,
// Warsong Gulch starts Jan 12.
func TestLoopingCallToArmsJanuaryCarryover(t *testing.T) {
	now := time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)
	filter := BrowseFilter{Year: 2027, Month: 1}
	vm := buildCalendarVM(callToArmsFixture(), filter, now)
	if chip := chipFor(calendarCell(vm, "2027-01-01"), "1840"); chip == nil || chip.StartsHere {
		t.Errorf("Jan 1 1840 = %+v, want continuation from Dec 29", chip)
	}
	if chip := chipFor(calendarCell(vm, "2027-01-05"), "1840"); chip == nil || chip.StartsHere {
		t.Errorf("Jan 5 1840 = %+v, want final continuation day (ends 08:00)", chip)
	}
	if chip := chipFor(calendarCell(vm, "2027-01-06"), "1840"); chip != nil {
		t.Errorf("Jan 6 1840 = %+v, want no coverage after Jan 5 08:00", chip)
	}
	if chip := chipFor(calendarCell(vm, "2027-01-05"), "1841"); chip == nil || !chip.StartsHere {
		t.Errorf("Jan 5 1841 = %+v, want start", chip)
	}
	if chip := chipFor(calendarCell(vm, "2027-01-12"), "1842"); chip == nil || !chip.StartsHere {
		t.Errorf("Jan 12 1842 = %+v, want start", chip)
	}
	if me := monthEventFor(vm, "1840"); me == nil || me.RangeTxt != "Jan 1–5, Jan 19–26" {
		t.Errorf("1840 Jan range = %+v, want Jan 1–5, Jan 19–26", me)
	}
	if me := monthEventFor(vm, "1841"); me == nil || me.RangeTxt != "Jan 5–12, Jan 26–31" {
		t.Errorf("1841 Jan range = %+v, want Jan 5–12, Jan 26–31", me)
	}
	if me := monthEventFor(vm, "1842"); me == nil || me.RangeTxt != "Jan 12–19" {
		t.Errorf("1842 Jan range = %+v, want Jan 12–19", me)
	}
}

func unlistedFixture() []EventRecord {
	empty := func(id, duration string, flags int64, raw uint32) EventRecord {
		rec := EventRecord{
			ID: id, Name: "", Duration: duration, DurationSet: true, Flags: flags, FlagsSet: true,
			Fields: []oracle2.FieldRow{
				fieldRow(id, "name", `""`),
				fieldRow(id, "duration", duration),
				fieldRow(id, "flags", fmt.Sprintf("%d", flags)),
				fieldRow(id, "dates", fmt.Sprintf("[%d]", raw)),
			},
		}
		return rec
	}
	named := EventRecord{
		ID: "141", Name: "Feast of Winter Veil", Duration: "432", DurationSet: true, Flags: 1, FlagsSet: true,
		Fields: []oracle2.FieldRow{
			fieldRow("141", "name", `"Feast of Winter Veil"`),
			fieldRow("141", "duration", `432`),
			fieldRow("141", "flags", `1`),
			fieldRow("141", "dates", `[531872128]`),
		},
	}
	return []EventRecord{
		empty("1", "0", 0, 527546368),      // Aug 7 every year, zero duration
		named,
		empty("161", "15", 0, 536869376),   // sentinel
		empty("281", "8", 0, 536870208),    // sentinel
		empty("1879", "1464", 3, 530823552), // Nov 15 06:00 every year, 61 days
		empty("1896", "720", 3, 446707712),  // Nov 1 2026 00:00, 30 days
	}
}

// TestUnlistedInternalHolidayRecordsDrawer pins the plain-English drawer for
// the five no-title client Holiday rows and guarantees zero "Unnamed"/"held"/
// raw-integer leakage outside <details>.
func TestUnlistedInternalHolidayRecordsDrawer(t *testing.T) {
	recs := unlistedFixture()
	filter := BrowseFilter{Year: 2026, Month: 12}
	bvm := buildBrowseVM(recs, filter)
	bvm.Calendar = buildCalendarVM(recs, filter, time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))
	html := renderBrowseVM(t, bvm)
	doc := semtest.ParseHTML(t, html)

	unlisted := doc.Find("details.cal-unlisted")
	if unlisted.Length() != 1 || unlisted.AttrOr("open", "") != "" {
		t.Fatalf("unlisted drawer missing or open by default")
	}
	if txt := strings.TrimSpace(unlisted.Find("summary").Text()); !strings.HasPrefix(txt, "Unlisted internal calendar records (5)") {
		t.Errorf("unlisted summary = %q", txt)
	}
	wantSpans := map[string]string{
		"1":    "Aug 7 each year (no duration, no client title)",
		"161":  "No calendar date in client data",
		"281":  "No calendar date in client data",
		"1879": "Nov 15 – Jan 15 each year (61 days, no client title)",
		"1896": "Nov 1 – Dec 1, 2026 (30 days, no client title)",
	}
	for id, want := range wantSpans {
		row := unlisted.Find("li.unlisted-row[data-event-id='" + id + "']")
		if row.Length() != 1 {
			t.Fatalf("unlisted row %s missing", id)
		}
		if got := strings.TrimSpace(row.Find(".unlisted-span").Text()); got != want {
			t.Errorf("unlisted %s span = %q, want %q", id, got, want)
		}
		if row.Find("a[href='/events/" + id + "']").Length() != 1 {
			t.Errorf("unlisted %s link missing", id)
		}
		// Raw client values live only inside the nested closed <details>.
		raw := row.Find("details.unlisted-raw")
		if raw.Length() != 1 || raw.AttrOr("open", "") != "" {
			t.Errorf("unlisted %s raw drawer missing or open", id)
		}
	}
	// Named event still renders normally.
	if row := doc.Find("#events-in-month li.month-event-row[data-event-id='141']"); row.Length() != 1 {
		t.Error("named event 141 month row missing")
	}
	for _, id := range []string{"1", "161", "281", "1879", "1896"} {
		if n := doc.Find("#event-calendar td.cal-day .cal-event[data-cal-event='" + id + "']").Length(); n != 0 {
			t.Errorf("unlisted record %s placed on grid (%d cells)", id, n)
		}
	}
	visible := visibleTextOutsideDetails(t, html)
	low := strings.ToLower(visible)
	for _, banned := range []string{"unnamed", "held", "flags:", "uimap", "0x1f", "name not available", "m=16", "530823552", "536869376", "536870208", "446707712"} {
		if strings.Contains(low, strings.ToLower(banned)) {
			t.Errorf("visible text outside <details> contains %q", banned)
		}
	}
}

// TestSentinelEvent301PlainNoteAndRawInsideDetails pins the Stranglethorn
// tournament copy on the browse unscheduled list and detail page: no sentinel
// integers outside <details>, raw value preserved inside.
func TestSentinelEvent301PlainNoteAndRawInsideDetails(t *testing.T) {
	hidden := EventRecord{
		ID: "301", Name: "Stranglethorn Fishing Extravaganza", Duration: "2", DurationSet: true, Flags: 3, FlagsSet: true,
		Fields: []oracle2.FieldRow{
			fieldRow("301", "name", `"Stranglethorn Fishing Extravaganza"`),
			fieldRow("301", "duration", `2`),
			fieldRow("301", "flags", `3`),
			fieldRow("301", "dates", `[536855424]`),
		},
	}
	q := &stubQuerier{meta: testMeta(), events: []EventRecord{hidden}}
	rec := doBrowse(t, "/events?month=2026-12", q)
	if rec.Code != 200 {
		t.Fatalf("browse status = %d", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	note := strings.TrimSpace(doc.Find("details.cal-unscheduled li.unscheduled-row[data-event-id='301'] .unscheduled-note").Text())
	if note != stranglethornSentinelNote {
		t.Errorf("301 unscheduled note = %q, want %q", note, stranglethornSentinelNote)
	}
	vis := visibleTextOutsideDetails(t, rec.Body.String())
	if strings.Contains(vis, "536855424") || strings.Contains(strings.ToLower(vis), "sentinel") {
		t.Errorf("browse visible text leaks sentinel detail: %q", vis)
	}

	drec := doDetail(t, "/events/301", q)
	if drec.Code != 200 {
		t.Fatalf("detail status = %d", drec.Code)
	}
	ddoc := semtest.ParseHTML(t, drec.Body.String())
	if got := strings.TrimSpace(ddoc.Find(".sentinel-note").Text()); got != stranglethornSentinelNote {
		t.Errorf("301 detail note = %q, want %q", got, stranglethornSentinelNote)
	}
	dvis := visibleTextOutsideDetails(t, drec.Body.String())
	if strings.Contains(dvis, "536855424") || strings.Contains(strings.ToLower(dvis), "sentinel") {
		t.Errorf("detail visible text leaks sentinel detail: %q", dvis)
	}
	if ddoc.Find("details.prov-drawer").Length() != 0 || ddoc.Find("#client-schedule-dates details .schedule-date-line").Length() != 0 {
		t.Error("301 detail must not render prov-drawer or raw schedule dump lines")
	}
	if strings.Contains(drec.Body.String(), "536855424") {
		t.Error("301 detail must not dump raw client schedule value")
	}
}

func TestEventLoopParamsStepRule(t *testing.T) {
	rec := loopingHoliday("1840", "Call to Arms: Darkspear Islands", 439695872, 168, 336)
	span, step, ok := eventLoopParams(rec)
	if !ok || span != 168 || step != 504 {
		t.Fatalf("eventLoopParams = (%d,%d,%v), want (168,504,true)", span, step, ok)
	}
	// Without the Looping flag the row stays literal (legacy 283-285 shape).
	noLoop := EventRecord{ID: "283", Name: "Call to Arms: Alterac Valley", Duration: "100", DurationSet: true}
	noLoop.Fields = []oracle2.FieldRow{
		fieldRow("283", "duration", `100`),
		fieldRow("283", "looping", `0`),
	}
	if _, _, ok := eventLoopParams(noLoop); ok {
		t.Error("non-looping row must not expand")
	}
}