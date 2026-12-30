package events

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestDecodeHolidayDateVectors(t *testing.T) {
	cases := []struct {
		name string
		raw  uint32
		want DecodedHolidayDate
		ok   bool
	}{
		{"id141_winter_veil", 531872128, DecodedHolidayDate{Raw: 531872128, Recurring: true, Month: 12, Day: 15, Hour: 6, Minute: 0}, true},
		{"id335_love_is_in_the_air", 521320832, DecodedHolidayDate{Raw: 521320832, Recurring: true, Month: 2, Day: 11, Hour: 6, Minute: 0}, true},
		{"id324_hallows_end", 529824000, DecodedHolidayDate{Raw: 529824000, Recurring: true, Month: 10, Day: 18, Hour: 4, Minute: 0}, true},
		{"id341_midsummer", 525678848, DecodedHolidayDate{Raw: 525678848, Recurring: true, Month: 6, Day: 21, Hour: 4, Minute: 0}, true},
		{"id263_darkmoon", 419526912, DecodedHolidayDate{Raw: 419526912, Year: 2025, Month: 1, Day: 6, Hour: 4, Minute: 0}, true},
		{"id264_darkmoon", 414333184, DecodedHolidayDate{Raw: 414333184, Year: 2024, Month: 12, Day: 9, Hour: 4, Minute: 0}, true},
		{"id1840_call_to_arms", 439695872, DecodedHolidayDate{Raw: 439695872, Year: 2026, Month: 4, Day: 21, Hour: 8, Minute: 0}, true},
		{"id181_noblegarden", 104054784, DecodedHolidayDate{Raw: 104054784, Year: 2006, Month: 4, Day: 16, Hour: 0, Minute: 0}, true},
		{"id1896_unnamed", 446707712, DecodedHolidayDate{Raw: 446707712, Year: 2026, Month: 11, Day: 1, Hour: 0, Minute: 0}, true},
		{"id201_childrens_week", 390084608, DecodedHolidayDate{Raw: 390084608, Year: 2023, Month: 5, Day: 1, Hour: 0, Minute: 0}, true},
		{"id321_harvest_festival", 327301120, DecodedHolidayDate{Raw: 327301120, Year: 2019, Month: 9, Day: 9, Hour: 0, Minute: 0}, true},
		{"id161_sentinel", 536869376, DecodedHolidayDate{}, false},
		{"id281_sentinel", 536870208, DecodedHolidayDate{}, false},
		{"id301_sentinel", 536855424, DecodedHolidayDate{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := DecodeHolidayDate(tc.raw)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("DecodeHolidayDate(%d) = %+v, %v; want %+v, %v", tc.raw, got, ok, tc.want, tc.ok)
			}
			if tc.ok && tc.want.Recurring && regexp.MustCompile(`20[0-9]{2}`).MatchString(got.Label()) {
				t.Fatalf("recurring label contains Gregorian year: %q", got.Label())
			}
		})
	}
	if got := mustLabel(t, 531872128); got != "Every year, Dec 15 06:00" {
		t.Errorf("recurring label = %q, want %q", got, "Every year, Dec 15 06:00")
	}
	if got := mustLabel(t, 104054784); got != "2006-04-16 00:00" {
		t.Errorf("concrete label = %q, want %q", got, "2006-04-16 00:00")
	}
	if got, ok := DecodeHolidayDate(0); ok {
		t.Errorf("DecodeHolidayDate(0) = %+v, want ok=false for unfilled slot", got)
	}
}

func mustLabel(t *testing.T, raw uint32) string {
	t.Helper()
	d, ok := DecodeHolidayDate(raw)
	if !ok {
		t.Fatalf("expected %d to decode", raw)
	}
	return d.Label()
}

func TestDecodeHolidayDateCalendarAndClockBounds(t *testing.T) {
	pack := func(year0, month0, dom0, hour, minute uint32) uint32 {
		return year0<<24 | month0<<20 | dom0<<14 | hour<<6 | minute
	}
	invalid := map[string]uint32{
		"feb30_concrete": pack(24, 1, 29, 0, 0),  // 2024-02-30 must not roll to Mar 1
		"feb29_nonleap":  pack(23, 1, 28, 0, 0),  // 2023-02-29
		"hour31":         pack(24, 5, 0, 31, 0),  // hour field 31 is outside 0..23
		"minute63":       pack(24, 5, 0, 12, 63), // minute 63 is invalid
		"month14":        pack(24, 13, 0, 12, 0), // month0=13 -> month 14 is outside 1..12
		"sentinel_dom63": pack(31, 5, 63, 12, 0), // dom0 sentinel with non-sentinel month
	}
	for name, raw := range invalid {
		if got, ok := DecodeHolidayDate(raw); ok {
			t.Errorf("%s: DecodeHolidayDate(%d) = %+v, want ok=false", name, raw, got)
		}
	}
	// Recurring Feb 29 is a valid month/day recurrence (leap years exist).
	if d, ok := DecodeHolidayDate(pack(31, 1, 28, 6, 0)); !ok || !d.Recurring || d.Month != 2 || d.Day != 29 || d.Year != 0 {
		t.Errorf("recurring Feb 29 decode = %+v, ok=%v", d, ok)
	}
}

func TestScheduleSummaryAndDetailLines(t *testing.T) {
	// 5 values plus trailing zero slots: summary keeps first 3 and reports +2 more.
	raws := []uint64{104054784, 338884608, 355530752, 372520960, 389167104, 0, 0}
	summary, more := holidayScheduleSummary(raws, true)
	if summary != "2006-04-16 00:00; 2020-04-12 00:00; 2021-04-04 00:00" || more != 2 {
		t.Errorf("summary = %q more=%d", summary, more)
	}
	lines := holidayScheduleDetailLines(raws, true)
	if len(lines) != 5 || lines[0] != "2006-04-16 00:00 (raw 104054784)" {
		t.Errorf("detail lines = %#v", lines)
	}
	sSummary, sMore := holidayScheduleSummary([]uint64{536855424}, true)
	if sSummary != sentinelScheduleNote || sMore != 0 {
		t.Errorf("sentinel summary = %q more=%d", sSummary, sMore)
	}
	sLines := holidayScheduleDetailLines([]uint64{536855424}, true)
	if len(sLines) != 1 || !strings.Contains(sLines[0], "no scheduled date (client sentinel)") || !strings.Contains(sLines[0], "(raw 536855424)") {
		t.Errorf("sentinel detail lines = %#v", sLines)
	}
	for _, bad := range []string{"2017", "2042", "2099"} {
		if strings.Contains(sLines[0], bad) {
			t.Errorf("sentinel line contains fabricated year %s: %s", bad, sLines[0])
		}
	}
}

func TestScheduleHTMLRenderOutsideProvenanceDrawer(t *testing.T) {
	// Browse: 23 event rows still render with compact date summaries.
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	brec := doBrowse(t, "/events", q)
	if brec.Code != 200 {
		t.Fatalf("browse status = %d", brec.Code)
	}
	bdoc := semtest.ParseHTML(t, brec.Body.String())
	if n := bdoc.Find("tr.event-row").Length(); n != 23 {
		t.Errorf("tr.event-row = %d, want 23", n)
	}
	r62 := strings.TrimSpace(bdoc.Find("tr.event-row[data-event-id='62'] .event-dates").Text())
	if !strings.Contains(r62, "Client schedule dates:") || !strings.Contains(r62, "Every year, Jul 04 06:00") {
		t.Errorf("row 62 schedule cell = %q", r62)
	}
	if strings.Contains(visibleMainText(t, brec.Body.String()), "_") {
		t.Errorf("browse visible main text contains underscore")
	}
	if !strings.Contains(bdoc.Find("footer details.prov-drawer").Text(), holidayDateDisclosure) ||
		!strings.Contains(bdoc.Find("footer details.prov-drawer").Text(), "client:Holidays.Date_*") {
		t.Errorf("browse provenance drawer missing exact schedule disclosure / source")
	}

	// Detail: all dates paired with raw integers outside closed <details> drawers.
	datesJSON := `[104054784, 338884608, 355530752, 372520960, 389167104, 405256192, 422901760, 439449600, 455555712, 473184896, 489716352, 506821248]`
	rec := buildEventRecord("181", []oracle2.FieldRow{
		fieldRow("181", "dates", datesJSON),
		fieldRow("181", "name", `"Noblegarden"`),
	})
	dq := &stubQuerier{meta: testMeta(), events: []EventRecord{rec}}
	dres := doDetail(t, "/events/181", dq)
	if dres.Code != 200 {
		t.Fatalf("detail status = %d", dres.Code)
	}
	ddoc := semtest.ParseHTML(t, dres.Body.String())
	items := ddoc.Find("#client-schedule-dates ul li.schedule-date-line")
	if items.Length() != 12 {
		t.Fatalf("schedule-date-line count = %d, want 12", items.Length())
	}
	if ddoc.Find("details #client-schedule-dates").Length() != 0 {
		t.Errorf("schedule section must not be nested inside a details drawer")
	}
	prov := ddoc.Find("#client-schedule-dates details.prov-drawer")
	if prov.Length() != 1 {
		t.Fatalf("schedule provenance drawer count = %d, want 1", prov.Length())
	}
	if prov.AttrOr("open", "") != "" {
		t.Errorf("schedule provenance drawer must be closed by default")
	}
	ptxt := prov.Text()
	for _, want := range []string{"1.60.1.71619", "every year", "not held", "client"} {
		if !strings.Contains(ptxt, want) {
			t.Errorf("schedule provenance drawer missing %q", want)
		}
	}
	first := items.First().Text()
	if !strings.Contains(first, "2006-04-16 00:00") || !strings.Contains(first, "(raw 104054784)") {
		t.Errorf("first schedule line = %q", first)
	}
	visible := visibleMainText(t, dres.Body.String())
	if strings.Contains(visible, "_") {
		t.Errorf("detail visible main text contains underscore")
	}
	if strings.Contains(visible, "1.60.") {
		t.Errorf("detail visible text leaks build string outside details")
	}
	if !strings.Contains(visible, "Client schedule dates") {
		t.Errorf("detail visible text missing %q", "Client schedule dates")
	}
}
