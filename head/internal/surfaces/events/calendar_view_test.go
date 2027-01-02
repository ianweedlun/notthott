package events

import (
	"bytes"
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// packHolidayDate encodes a concrete client Holidays.Date_* packed value
// (year0 = year-2000, month0 = month-1, day0 = day-1, 5-bit hour, 6-bit minute).
func packHolidayDate(year, month, day, hour, minute int) uint32 {
	return uint32((year-2000)&0x1F)<<24 |
		uint32((month-1)&0x0F)<<20 |
		uint32((day-1)&0x3F)<<14 |
		uint32(hour&0x1F)<<6 |
		uint32(minute&0x3F)
}

// syntheticEvent builds a minimal EventRecord fixture with an optional packed
// dates array. Pass no raws to model an event with no held schedule dates.
func syntheticEvent(id, name string, durationHours int, raws ...uint32) EventRecord {
	rec := EventRecord{ID: id, Name: name, Duration: strconv.Itoa(durationHours), DurationSet: true}
	if name != "" {
		rec.Fields = append(rec.Fields, fieldRow(id, "name", `"`+name+`"`))
	}
	rec.Fields = append(rec.Fields, fieldRow(id, "duration", strconv.Itoa(durationHours)))
	if raws != nil {
		parts := make([]string, len(raws))
		for i, r := range raws {
			parts[i] = strconv.FormatUint(uint64(r), 10)
		}
		rec.Fields = append(rec.Fields, fieldRow(id, "dates", "["+strings.Join(parts, ",")+"]"))
	}
	return rec
}

func calendarCell(vm CalendarMonthVM, iso string) *CalendarDay {
	for wi := range vm.Weeks {
		for di := range vm.Weeks[wi].Days {
			if vm.Weeks[wi].Days[di].DateISO == iso {
				return &vm.Weeks[wi].Days[di]
			}
		}
	}
	return nil
}

func chipFor(day *CalendarDay, id string) *CalendarChip {
	if day == nil {
		return nil
	}
	for i := range day.Chips {
		if day.Chips[i].ID == id {
			return &day.Chips[i]
		}
	}
	return nil
}

func monthEventFor(vm CalendarMonthVM, id string) *MonthEventVM {
	for i := range vm.MonthEvents {
		if vm.MonthEvents[i].ID == id {
			return &vm.MonthEvents[i]
		}
	}
	return nil
}

func renderBrowseVM(t *testing.T, vm BrowseViewModel) string {
	t.Helper()
	var buf bytes.Buffer
	meta := render.PageMeta{Title: "World events", Build: "1.60.1.71619", StatementCount: 1}
	if err := BrowsePage(meta, vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render BrowsePage: %v", err)
	}
	return buf.String()
}

// TestCalendarMonthGeometrySundayFirstAndNavArithmetic pins the Sunday-first
// grid (Sun..Sat headers), the day-1 column offset, month lengths (incl. leap
// February), and Dec->Jan / Jan->Dec navigation arithmetic.
func TestCalendarMonthGeometrySundayFirstAndNavArithmetic(t *testing.T) {
	fixedNow := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		y, m   int
		days   int
		offset int // Sunday-first column index of day 1 = (Mon-first weekday + 1) % 7
	}{
		{2026, 1, 31, 4},  // Jan 1 2026 is Thursday
		{2026, 2, 28, 0},  // Feb 1 2026 is Sunday (non-leap)
		{2028, 2, 29, 2},  // Feb 1 2028 is Tuesday (leap year)
		{2026, 7, 31, 3},  // Jul 1 2026 is Wednesday
		{2026, 12, 31, 2}, // Dec 1 2026 is Tuesday
	}
	for _, tc := range cases {
		vm := buildCalendarVM(nil, BrowseFilter{Year: tc.y, Month: tc.m}, fixedNow)
		wantTitle := fmt.Sprintf("%s %d", time.Month(tc.m).String(), tc.y)
		if vm.Title != wantTitle {
			t.Errorf("%d-%02d title = %q, want %q", tc.y, tc.m, vm.Title, wantTitle)
		}
		if got := strings.Join(vm.Weekdays, ","); got != "Sun,Mon,Tue,Wed,Thu,Fri,Sat" {
			t.Errorf("%d-%02d weekdays = %q, want Sun..Sat", tc.y, tc.m, got)
		}
		seen := map[int]int{}
		firstNonBlank := -1
		flat := 0
		for wi, week := range vm.Weeks {
			if len(week.Days) != 7 {
				t.Errorf("%d-%02d week %d cell count = %d, want 7", tc.y, tc.m, wi, len(week.Days))
			}
			for _, d := range week.Days {
				if d.Day != 0 {
					if firstNonBlank == -1 {
						firstNonBlank = flat
					}
					seen[d.Day]++
					wantISO := fmt.Sprintf("%04d-%02d-%02d", tc.y, tc.m, d.Day)
					if d.DateISO != wantISO {
						t.Errorf("%d-%02d day %d ISO = %q, want %q", tc.y, tc.m, d.Day, d.DateISO, wantISO)
					}
				}
				flat++
			}
		}
		if firstNonBlank != tc.offset {
			t.Errorf("%d-%02d day-1 column = %d, want %d", tc.y, tc.m, firstNonBlank, tc.offset)
		}
		if len(seen) != tc.days {
			t.Errorf("%d-%02d distinct day numbers = %d, want %d", tc.y, tc.m, len(seen), tc.days)
		}
		for d := 1; d <= tc.days; d++ {
			if seen[d] != 1 {
				t.Errorf("%d-%02d day %d appears %d times, want 1", tc.y, tc.m, d, seen[d])
			}
		}
		if _, extra := seen[tc.days+1]; extra {
			t.Errorf("%d-%02d grid contains a day past month end", tc.y, tc.m)
		}
	}

	// Month arithmetic: December Next wraps to January next year; January Prev
	// wraps to December the prior year.
	if y, m := addMonth(2026, 12, 1); y != 2027 || m != 1 {
		t.Errorf("addMonth(2026,12,+1) = %d-%d, want 2027-1", y, m)
	}
	if y, m := addMonth(2026, 1, -1); y != 2025 || m != 12 {
		t.Errorf("addMonth(2026,1,-1) = %d-%d, want 2025-12", y, m)
	}
	if y, m := addMonth(2026, 12, -1); y != 2026 || m != 11 {
		t.Errorf("addMonth(2026,12,-1) = %d-%d, want 2026-11", y, m)
	}
	vmJan := buildCalendarVM(nil, BrowseFilter{Year: 2026, Month: 1}, fixedNow)
	if vmJan.PrevHref != "/events?year=2025&month=12" {
		t.Errorf("Jan 2026 prev href = %q, want /events?year=2025&month=12", vmJan.PrevHref)
	}
	if vmJan.NextHref != "/events?year=2026&month=2" {
		t.Errorf("Jan 2026 next href = %q, want /events?year=2026&month=2", vmJan.NextHref)
	}
	if vmJan.TodayHref != "/events?year=2026&month=12" {
		t.Errorf("Jan 2026 Today href = %q, want /events?year=2026&month=12", vmJan.TodayHref)
	}
	vmDec := buildCalendarVM(nil, BrowseFilter{Year: 2026, Month: 12}, fixedNow)
	if vmDec.NextHref != "/events?year=2027&month=1" {
		t.Errorf("Dec 2026 next href = %q, want /events?year=2027&month=1", vmDec.NextHref)
	}
	if vmDec.PrevHref != "/events?year=2026&month=11" {
		t.Errorf("Dec 2026 prev href = %q, want /events?year=2026&month=11", vmDec.PrevHref)
	}

	// Today cell appears only in the current month and only once.
	todayCount := 0
	for _, week := range vmDec.Weeks {
		for _, d := range week.Days {
			if d.IsToday {
				todayCount++
				if d.Day != 30 {
					t.Errorf("today cell day = %d, want 30", d.Day)
				}
			}
		}
	}
	if todayCount != 1 {
		t.Errorf("Dec 2026 today cell count = %d, want 1", todayCount)
	}
	for _, week := range vmJan.Weeks {
		for _, d := range week.Days {
			if d.IsToday {
				t.Errorf("Jan 2026 non-current month marked today on day %d", d.Day)
			}
		}
	}
}

// TestCalendarInvalidParamsFallBackToCurrentMonth pins graceful fallback: bad
// `year`/`month` values never error or panic, they render the current UTC month.
func TestCalendarInvalidParamsFallBackToCurrentMonth(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		q    url.Values
		y, m int
	}{
		{"year_and_month_ints", url.Values{"year": {"2026"}, "month": {"1"}}, 2026, 1},
		{"legacy_yyyy_mm", url.Values{"month": {"2026-07"}}, 2026, 7},
		{"legacy_wins_over_year", url.Values{"year": {"2026"}, "month": {"2026-07"}}, 2026, 7},
		{"month_int_current_year", url.Values{"month": {"5"}}, 2026, 5},
		{"year_and_month_y2027", url.Values{"year": {"2027"}, "month": {"2"}}, 2027, 2},
		{"month_zero", url.Values{"year": {"2026"}, "month": {"0"}}, 2026, 12},
		{"month_13", url.Values{"month": {"13"}}, 2026, 12},
		{"month_abc", url.Values{"month": {"abc"}}, 2026, 12},
		{"legacy_month_13", url.Values{"month": {"2026-13"}}, 2026, 12},
		{"year_abc", url.Values{"year": {"abc"}, "month": {"5"}}, 2026, 12},
		{"year_out_of_range", url.Values{"year": {"9999"}, "month": {"5"}}, 2026, 12},
		{"empty", url.Values{}, 2026, 12},
		{"year_alone", url.Values{"year": {"2020"}}, 2020, 12},
	}
	for _, tc := range cases {
		y, m := parseCalendarParams(tc.q, now)
		if y != tc.y || m != tc.m {
			t.Errorf("%s: parseCalendarParams = %d-%d, want %d-%d", tc.name, y, m, tc.y, tc.m)
		}
	}

	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	// Both query styles render the requested month.
	for _, target := range []string{"/events?year=2026&month=7", "/events?month=2026-07"} {
		rec := doBrowse(t, target, q)
		if rec.Code != 200 {
			t.Errorf("%s status = %d, want 200", target, rec.Code)
			continue
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		if title := strings.TrimSpace(doc.Find("#event-calendar h2").First().Text()); title != "July 2026" {
			t.Errorf("%s title = %q, want July 2026", target, title)
		}
	}
	// Invalid forms render the current UTC month at 200 (no 400, no panic).
	cur := time.Now().UTC()
	wantCurrent := fmt.Sprintf("%s %d", time.Month(int(cur.Month())).String(), cur.Year())
	for _, target := range []string{
		"/events?year=2026&month=0",
		"/events?month=13",
		"/events?month=notanumber",
		"/events?year=bad&month=3",
		"/events?month=2026-99",
	} {
		rec := doBrowse(t, target, q)
		if rec.Code != 200 {
			t.Errorf("%s status = %d, want 200 fallback", target, rec.Code)
			continue
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		if title := strings.TrimSpace(doc.Find("#event-calendar h2").First().Text()); title != wantCurrent {
			t.Errorf("%s title = %q, want fallback %q", target, title, wantCurrent)
		}
	}
}

// TestCalendarMonthBoundaryClipping uses a synthetic Dec 30 2026 00:00 event
// with a 120-hour held duration (covers Dec 30..Jan 3 inclusive): the
// December grid shows Dec 30-31, the January grid shows Jan 1-3, nothing is
// duplicated outside the clip, and an event with no held dates is never placed.
func TestCalendarMonthBoundaryClipping(t *testing.T) {
	dec30 := packHolidayDate(2026, 12, 30, 0, 0)
	if d, ok := DecodeHolidayDate(dec30); !ok || d.Year != 2026 || d.Month != 12 || d.Day != 30 || d.Hour != 0 {
		t.Fatalf("fixture packed date decoded as %+v ok=%v", d, ok)
	}
	spanning := syntheticEvent("900", "Boundary Festival", 120, dec30)
	decOnly := syntheticEvent("901", "December Only", 24, packHolidayDate(2026, 12, 5, 0, 0))
	unscheduled := syntheticEvent("902", "No Held Dates", 24)
	recs := []EventRecord{spanning, decOnly, unscheduled}

	decVM := buildCalendarVM(recs, BrowseFilter{Year: 2026, Month: 12}, time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC))
	if chip := chipFor(calendarCell(decVM, "2026-12-30"), "900"); chip == nil || !chip.StartsHere {
		t.Errorf("Dec 30 should carry the starting chip for event 900, got %+v", chip)
	} else if !chip.RunningNow {
		t.Error("Dec 30 chip for event 900 should mark RunningNow (today covers it)")
	}
	if chip := chipFor(calendarCell(decVM, "2026-12-31"), "900"); chip == nil || chip.StartsHere {
		t.Errorf("Dec 31 should carry a continuation for event 900, got %+v", chip)
	}
	for _, week := range decVM.Weeks {
		for _, d := range week.Days {
			if strings.HasPrefix(d.DateISO, "2027-") {
				t.Errorf("December grid leaked a January cell %q", d.DateISO)
			}
		}
	}
	me900 := monthEventFor(decVM, "900")
	if me900 == nil || me900.RangeTxt != "Dec 30–31" {
		t.Errorf("December month summary for 900 = %+v, want range Dec 30–31", me900)
	}
	if me901 := monthEventFor(decVM, "901"); me901 == nil || me901.RangeTxt != "Dec 5" {
		t.Errorf("December month summary for 901 = %+v, want range Dec 5", me901)
	}
	if monthEventFor(decVM, "902") != nil {
		t.Error("unscheduled event 902 must not appear in the December month summary")
	}

	janVM := buildCalendarVM(recs, BrowseFilter{Year: 2027, Month: 1}, time.Date(2027, 1, 15, 0, 0, 0, 0, time.UTC))
	for _, iso := range []string{"2027-01-01", "2027-01-02", "2027-01-03"} {
		chip := chipFor(calendarCell(janVM, iso), "900")
		if chip == nil {
			t.Errorf("event 900 missing from January cell %s", iso)
			continue
		}
		if chip.StartsHere {
			t.Errorf("event 900 on %s is a continuation, not a start day", iso)
		}
	}
	for _, iso := range []string{"2027-01-04", "2027-01-05"} {
		if chip := chipFor(calendarCell(janVM, iso), "900"); chip != nil {
			t.Errorf("event 900 should be clipped out of %s (120h ends Jan 4 00:00)", iso)
		}
	}
	if chip := chipFor(calendarCell(janVM, "2027-01-05"), "901"); chip != nil {
		t.Error("December-only event 901 must not appear in the January grid")
	}
	if me := monthEventFor(janVM, "900"); me == nil || me.RangeTxt != "Jan 1–3" {
		t.Errorf("January month summary for 900 = %+v, want range Jan 1–3", me)
	}
	if len(janVM.MonthEvents) != 1 || janVM.MonthEvents[0].ID != "900" {
		t.Errorf("January month summary = %+v, want only event 900", janVM.MonthEvents)
	}
	for _, week := range janVM.Weeks {
		for _, d := range week.Days {
			if chip := chipFor(&d, "902"); chip != nil {
				t.Errorf("unscheduled event 902 placed on calendar cell %q", d.DateISO)
			}
		}
	}
}

// TestCalendarTodayHighlightAndRunningNow verifies that today's cell gets the
// distinct highlight and that Running now renders only for an event whose held
// dates actually cover today.
func TestCalendarTodayHighlightAndRunningNow(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	running := syntheticEvent("910", "Running Event", 72, packHolidayDate(2026, 12, 29, 0, 0)) // Dec 29..31
	past := syntheticEvent("911", "Past Event", 24, packHolidayDate(2026, 12, 1, 0, 0))
	future := syntheticEvent("912", "Future Event", 24, packHolidayDate(2026, 12, 31, 0, 0))
	recs := []EventRecord{running, past, future}

	cal := buildCalendarVM(recs, BrowseFilter{Year: 2026, Month: 12}, now)
	if chip := chipFor(calendarCell(cal, "2026-12-30"), "910"); chip == nil || !chip.RunningNow {
		t.Errorf("today cell chip for running event 910 = %+v, want RunningNow", chip)
	}
	if chip := chipFor(calendarCell(cal, "2026-12-29"), "910"); chip == nil || chip.RunningNow {
		t.Errorf("Dec 29 chip for 910 must not be RunningNow: %+v", chip)
	}
	if chip := chipFor(calendarCell(cal, "2026-12-31"), "912"); chip == nil || !chip.StartsHere || chip.RunningNow {
		t.Errorf("Dec 31 chip for future event 912 = %+v, want StartsHere without RunningNow", chip)
	}
	if chip := chipFor(calendarCell(cal, "2026-12-30"), "911"); chip != nil {
		t.Error("past event 911 must not be placed on today's cell")
	}
	if me := monthEventFor(cal, "910"); me == nil || !me.RunningNow || me.RangeTxt != "Dec 29–31" {
		t.Errorf("month summary for 910 = %+v, want Dec 29–31 RunningNow", me)
	}
	for _, id := range []string{"911", "912"} {
		if me := monthEventFor(cal, id); me == nil || me.RunningNow {
			t.Errorf("month summary for %s = %+v, want RunningNow=false", id, me)
		}
	}

	// Render the page with this deterministic calendar VM.
	bvm := buildBrowseVM(recs, BrowseFilter{Year: 2026, Month: 12})
	bvm.Calendar = cal
	html := renderBrowseVM(t, bvm)
	doc := semtest.ParseHTML(t, html)
	today := doc.Find("td[data-today='true']")
	if today.Length() != 1 {
		t.Fatalf("data-today cell count = %d, want 1", today.Length())
	}
	if iso, _ := today.Attr("data-date"); iso != "2026-12-30" {
		t.Errorf("today cell date = %q, want 2026-12-30", iso)
	}
	style, _ := today.Attr("style")
	if !strings.Contains(style, "border:1px solid var(--ox-2)") || !strings.Contains(style, "background:rgba(211,114,88,0.10)") {
		t.Errorf("today cell inline style = %q, want distinct border + background", style)
	}
	other := doc.Find("td.cal-day[data-date='2026-12-29']")
	if other.AttrOr("data-today", "") != "" {
		t.Error("non-today cell must not carry data-today")
	}
	if strings.Contains(other.AttrOr("style", ""), "rgba(211,114,88,0.10)") {
		t.Error("non-today cell must not share the today background")
	}
	nowDots := doc.Find(".cal-now")
	if nowDots.Length() != 1 {
		t.Errorf("Running-now dots = %d, want 1 (only event 910 covers today)", nowDots.Length())
	}
	if doc.Find("td[data-date='2026-12-30'] .cal-now").Length() != 1 {
		t.Error("Running-now dot missing from today's cell")
	}
	if n := doc.Find("#events-in-month .month-event-now-label").Length(); n != 1 {
		t.Errorf("month summary Running now labels = %d, want 1", n)
	}
	if doc.Find("#events-in-month li.month-event-row[data-event-id='910'] .month-event-now-label").Length() != 1 {
		t.Error("Running now label should belong to event 910")
	}

	// Viewing a non-current month renders neither today's highlight nor any
	// Running-now marker (nothing spans a date outside the held span).
	otherCal := buildCalendarVM(recs, BrowseFilter{Year: 2026, Month: 11}, now)
	otherVM := buildBrowseVM(recs, BrowseFilter{Year: 2026, Month: 11})
	otherVM.Calendar = otherCal
	otherHTML := renderBrowseVM(t, otherVM)
	otherDoc := semtest.ParseHTML(t, otherHTML)
	if n := otherDoc.Find("td[data-today='true']").Length(); n != 0 {
		t.Errorf("non-current month today cells = %d, want 0", n)
	}
	if n := otherDoc.Find(".cal-now").Length(); n != 0 {
		t.Errorf("non-current month Running-now dots = %d, want 0", n)
	}
	if strings.Contains(otherHTML, "Running now") {
		t.Error("non-current month must not render Running now text")
	}
}

// TestCalendarMonthSummaryAndUnscheduledDrawer checks the HTML contract:
// 7-column table, week rows of 7 cells, month summary outside <details>, an
// unscheduled drawer for no-date events, and no fabricated placement.
func TestCalendarMonthSummaryAndUnscheduledDrawer(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	rec := doBrowse(t, "/events?year=2026&month=8", q)
	if rec.Code != 200 {
		t.Fatalf("GET /events?year=2026&month=8 status = %d", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	table := doc.Find("#event-calendar table.events-calendar")
	if table.Length() != 1 {
		t.Fatalf("table.events-calendar count = %d, want 1", table.Length())
	}
	ths := table.Find("thead th[scope='col']")
	if ths.Length() != 7 {
		t.Fatalf("events-calendar th count = %d, want 7", ths.Length())
	}
	table.Find("tbody tr").Each(func(i int, tr *goquery.Selection) {
		if n := tr.Find("td").Length(); n != 7 {
			t.Errorf("week row %d td count = %d, want exactly 7", i, n)
		}
	})
	// Blank cells outside the month carry no fake day numbers.
	table.Find("td.cal-blank").Each(func(_ int, td *goquery.Selection) {
		if txt := strings.TrimSpace(td.Text()); txt != "" {
			t.Errorf("blank calendar cell contains text %q", txt)
		}
	})

	// August 2026: only the no-title Aug 7 events fall in the month; they stay
	// out of the visible grid and month summary and live in the unlisted drawer.
	if summary := doc.Find("#events-in-month"); summary.Length() != 0 {
		t.Errorf("August month summary must be absent when only unnamed rows fall in the month (rows=%d)", summary.Find("li.month-event-row").Length())
	}
	if doc.Find("details #events-in-month").Length() != 0 {
		t.Error("events-in-month summary must stay outside <details>")
	}
	if !strings.Contains(visibleTextOutsideDetails(t, body), "No events with known start dates fall in August 2026.") {
		t.Error("August caption missing honest no-known-dates note")
	}
	unlisted := doc.Find("details.cal-unlisted")
	if unlisted.Length() != 1 {
		t.Fatalf("unlisted records drawer count = %d, want 1", unlisted.Length())
	}
	if unlisted.AttrOr("open", "") != "" {
		t.Error("unlisted records drawer must be closed by default")
	}
	if rows := unlisted.Find("li.unlisted-row").Length(); rows != 5 {
		t.Errorf("unlisted rows = %d, want 5 (only no-title records)", rows)
	}
	for _, id := range []string{"1", "161", "281", "1879", "1896"} {
		if n := unlisted.Find("li.unlisted-row[data-event-id='" + id + "'] a[href='/events/" + id + "']").Length(); n != 1 {
			t.Errorf("unlisted row %s link = %d, want 1", id, n)
		}
		if n := doc.Find("td.cal-day .cal-event[data-cal-event='" + id + "']").Length(); n != 0 {
			t.Errorf("unnamed event %s placed on calendar grid (%d cells)", id, n)
		}
	}
	if span := strings.TrimSpace(unlisted.Find("li.unlisted-row[data-event-id='1879'] .unlisted-span").Text()); span != "Aug 7 – Oct 7 each year (61 days, no client title)" {
		t.Errorf("unlisted 1879 span = %q", span)
	}
	if summary := doc.Find("a[href='/events/62']"); summary.Length() != 1 || !strings.Contains(summary.Closest("tr.event-row").AttrOr("data-event-id", ""), "62") {
		t.Errorf("July event 62 link placement unexpected")
	}
	if doc.Find("#events-in-month a[href='/events/62']").Length() != 0 {
		t.Error("July event 62 must not appear in the August month summary")
	}
	// All 23 event links stay in the HTML (all-events drawer kept closed).
	allDrawer := doc.Find("details.cal-all-events")
	if allDrawer.Length() != 1 || allDrawer.AttrOr("open", "") != "" {
		t.Errorf("cal-all-events drawer missing or open by default")
	}
	if rows := allDrawer.Find("tr.event-row").Length(); rows != 23 {
		t.Errorf("all-events drawer rows = %d, want 23", rows)
	}

	// Unscheduled named records: 301 sentinel + 400..415 with no dates carry
	// plain copy about missing client dates (no sentinel integers outside details).
	uns := doc.Find("details.cal-unscheduled")
	if uns.Length() != 1 {
		t.Fatalf("unscheduled drawer count = %d, want 1", uns.Length())
	}
	if uns.AttrOr("open", "") != "" {
		t.Error("unscheduled drawer must be closed by default")
	}
	if n := uns.Find("li.unscheduled-row").Length(); n != 17 {
		t.Errorf("unscheduled rows = %d, want 17", n)
	}
	if uns.Find("a[href='/events/301']").Length() != 1 {
		t.Error("unscheduled drawer missing event 301 link")
	}
	if note := strings.TrimSpace(uns.Find("li.unscheduled-row[data-event-id='301'] .unscheduled-note").Text()); note != stranglethornSentinelNote {
		t.Errorf("event 301 unscheduled note = %q, want %q", note, stranglethornSentinelNote)
	}
	if txt := strings.TrimSpace(uns.Find("summary").Text()); !strings.HasPrefix(txt, "Events with no known dates") || strings.Contains(strings.ToLower(txt), "held") {
		t.Errorf("unscheduled summary = %q, want 'Events with no known dates' with no held jargon", txt)
	}
	for _, id := range []string{"301", "400", "401", "415"} {
		if n := doc.Find("td.cal-day .cal-event[data-cal-event='" + id + "']").Length(); n != 0 {
			t.Errorf("unscheduled event %s placed on calendar grid (%d cells)", id, n)
		}
		if n := doc.Find("td.cal-day a[href='/events/" + id + "']").Length(); n != 0 {
			t.Errorf("unscheduled event %s has a calendar-grid link (%d)", id, n)
		}
	}

	// July 2026 single-day placement: event 62 on Jul 4 only, range "Jul 4".
	rec = doBrowse(t, "/events?year=2026&month=7", q)
	doc = semtest.ParseHTML(t, rec.Body.String())
	if got := strings.TrimSpace(doc.Find("#events-in-month li.month-event-row[data-event-id='62'] .month-event-range").Text()); got != "Jul 4" {
		t.Errorf("event 62 July range = %q, want Jul 4", got)
	}
	day4 := doc.Find("#event-calendar td.cal-day[data-date='2026-07-04']")
	if day4.Find("a.cal-chip[href='/events/62']").Length() != 1 {
		t.Error("event 62 chip missing on Jul 4")
	}
	if doc.Find("#event-calendar td.cal-day[data-date='2026-07-05'] .cal-event[data-cal-event='62']").Length() != 0 {
		t.Error("event 62 should not appear on Jul 5")
	}
}

// TestCalendarNavPreservesFilterQuery pins that calendar nav links keep the
// filter query and that the filter form keeps its original action/input names.
func TestCalendarNavPreservesFilterQuery(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	rec := doBrowse(t, "/events?q=fireworks&year=2026&month=7", q)
	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if got := doc.Find("#event-calendar a[rel='prev']").AttrOr("href", ""); got != "/events?year=2026&month=6&q=fireworks" {
		t.Errorf("prev href with filter = %q", got)
	}
	if got := doc.Find("#event-calendar a[rel='next']").AttrOr("href", ""); got != "/events?year=2026&month=8&q=fireworks" {
		t.Errorf("next href with filter = %q", got)
	}
	form := doc.Find("form.bfilters")
	if form.AttrOr("action", "") != "/events" || form.AttrOr("method", "") != "get" {
		t.Errorf("filter form action/method = %q/%q, want /events get", form.AttrOr("action", ""), form.AttrOr("method", ""))
	}
	var names []string
	form.Find("input,select").Each(func(_ int, s *goquery.Selection) {
		if n, ok := s.Attr("name"); ok {
			names = append(names, n)
		}
	})
	if strings.Join(names, ",") != "q" {
		t.Errorf("filter form input names = %v, want [q]", names)
	}
	if form.Find("select").Length() != 0 {
		t.Errorf("filter form select count = %d, want 0", form.Find("select").Length())
	}
}
