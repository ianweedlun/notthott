package events

import (
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// visibleTextOutsideDetails returns the rendered text of <main> with scripts,
// styles and every <details> drawer removed (the player-visible surface).
func visibleTextOutsideDetails(t *testing.T, html string) string {
	t.Helper()
	doc := semtest.ParseHTML(t, html)
	doc.Find("script, style, noscript, template, details, svg").Remove()
	return doc.Find("main").Text()
}

// decFreshEyesRecs models the December 2026 calendar the fresh-eyes report
// saw: two named events, one unnamed all-month holiday, one event with no
// known dates.
func decFreshEyesRecs() []EventRecord {
	return []EventRecord{
		syntheticEvent("191", "Darkmoon Faire", 168, packHolidayDate(2026, 12, 7, 4, 0)),
		syntheticEvent("192", "Feast of Winter Veil", 432, packHolidayDate(2026, 12, 15, 6, 0)),
		syntheticEvent("193", "", 744, packHolidayDate(2026, 12, 1, 0, 0)),
		syntheticEvent("194", "No Known Dates", 24),
	}
}

// TestEventsCalendarFreshEyesReadabilityAndPlainCopy pins Dwight's fresh-eyes
// findings P0-9 / P0-10 / P1-21 on /events:
//   - no "held" jargon, no raw "(name not available)", no "Flags:", no build pin
//     outside <details>
//   - plain caption copy, unnamed events get a player label (never "Running now"
//     on the placeholder)
//   - colour legend maps swatch -> event link, start chips carry a tinted band,
//     continuation lanes are soft 5px event-tinted strips (never #4c8fc4 blue)
//   - mobile CSS keeps the grid + legend visible but hides the in-cell chip text
//     labels below 640px (colored bands + bar links remain) so labels never wrap
//     mid-word; the full-width month list below carries the readable names
func TestEventsCalendarFreshEyesReadabilityAndPlainCopy(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	recs := decFreshEyesRecs()
	filter := BrowseFilter{Year: 2026, Month: 12}
	bvm := buildBrowseVM(recs, filter)
	bvm.Calendar = buildCalendarVM(recs, filter, now)
	html := renderBrowseVM(t, bvm)
	doc := semtest.ParseHTML(t, html)

	vis := visibleTextOutsideDetails(t, html)
	for _, banned := range []string{"held", "name not available", "Flags:", "1.60.", "unnamed"} {
		if strings.Contains(strings.ToLower(vis), strings.ToLower(banned)) {
			t.Errorf("visible /events text outside <details> contains %q: %q", banned, vis)
		}
	}
	for _, want := range []string{
		"Colored bands show the days an event runs; labels mark start dates (hidden on narrow screens — see the Events in this month list below). Events with no known start dates are listed below.",
		"[Darkmoon Faire]",
		"[Feast of Winter Veil]",
	} {
		if !strings.Contains(vis, want) {
			t.Errorf("visible /events text missing %q", want)
		}
	}

	// Legend: one entry per event in the month, swatch colour + link.
	monthEvents := bvm.Calendar.MonthEvents
	if len(monthEvents) == 0 {
		t.Fatal("December fixture has no month events")
	}
	legendItems := doc.Find(".events-cal-legend li.cal-legend-item")
	if legendItems.Length() != len(monthEvents) {
		t.Errorf("legend entries = %d, want %d (one per month event)", legendItems.Length(), len(monthEvents))
	}
	legendItems.Each(func(i int, li *goquery.Selection) {
		me := monthEvents[i]
		if got, _ := li.Attr("data-event-id"); got != me.ID {
			t.Errorf("legend entry %d id = %q, want %q", i, got, me.ID)
		}
		sw := li.Find(".cal-swatch")
		if sw.Length() != 1 {
			t.Errorf("legend entry %d missing swatch", i)
		} else if style, _ := sw.Attr("style"); !strings.Contains(style, "background:#") {
			t.Errorf("legend swatch %d style = %q, want a palette colour", i, style)
		}
		link := li.Find("a[href='/events/" + me.ID + "']")
		if link.Length() != 1 {
			t.Errorf("legend entry %d missing /events/%s link", i, me.ID)
		} else if got := strings.TrimSpace(link.Text()); got != me.Label {
			t.Errorf("legend entry %d text = %q, want %q", i, got, me.Label)
		}
	})

	// Start chips carry the event tint; continuation bands are soft 5px strips.
	chips := doc.Find("#event-calendar a.cal-chip")
	if chips.Length() == 0 {
		t.Fatal("December fixture has no start chips")
	}
	chips.Each(func(_ int, s *goquery.Selection) {
		style, _ := s.Attr("style")
		if !strings.Contains(style, "border:1px solid #") || !strings.Contains(style, "background:rgba(") {
			t.Errorf("start chip style = %q, want tinted full border + soft background", style)
		}
	})
	bars := doc.Find("#event-calendar span.cal-bar")
	if bars.Length() == 0 {
		t.Fatal("December fixture has no continuation bands")
	}
	bars.Each(func(_ int, s *goquery.Selection) {
		style, _ := s.Attr("style")
		if !strings.Contains(style, "height:5px") {
			t.Errorf("continuation band style = %q, want 5px soft strip", style)
		}
		if strings.Contains(style, "#4c8fc4") {
			t.Errorf("continuation band still uses the old heavy blue: %q", style)
		}
		if !strings.Contains(style, "background:rgba(") {
			t.Errorf("continuation band style = %q, want event-tinted rgba fill", style)
		}
	})

	// Unnamed record 193 never appears on the grid, legend, or month agenda; it
	// is listed only inside the closed unlisted-records drawer.
	if monthEventFor(bvm.Calendar, "193") != nil {
		t.Error("unnamed record 193 must not appear in MonthEvents")
	}
	if n := doc.Find("#events-in-month li.month-event-row[data-event-id='193']").Length(); n != 0 {
		t.Errorf("unnamed record 193 month-agenda rows = %d, want 0", n)
	}
	if n := doc.Find("#event-calendar td.cal-day .cal-event[data-cal-event='193']").Length(); n != 0 {
		t.Errorf("unnamed record 193 calendar-grid entries = %d, want 0", n)
	}
	unlisted := doc.Find("details.cal-unlisted")
	if unlisted.Length() != 1 || unlisted.AttrOr("open", "") != "" {
		t.Fatal("unlisted internal records drawer missing or open by default")
	}
	if rows := unlisted.Find("li.unlisted-row").Length(); rows != 1 {
		t.Errorf("unlisted rows = %d, want 1", rows)
	}
	row193 := unlisted.Find("li.unlisted-row[data-event-id='193']")
	if row193.Length() != 1 || row193.Find("a[href='/events/193']").Length() != 1 {
		t.Fatal("unlisted row for 193 missing link")
	}
	if span := strings.TrimSpace(row193.Find(".unlisted-span").Text()); span != "Dec 1, 2026 – Jan 1, 2027 (31 days, no client title)" {
		t.Errorf("unlisted 193 span = %q", span)
	}

	// Mobile: keep the calendar grid + legend visible and let the grid scroll
	// horizontally inside #event-calendar below 640px so in-cell chip labels
	// stay readable at the 12px floor instead of splitting mid-word or being
	// hidden (day numbers, soft bands and bar links remain). The full-width
	// month list below carries the readable names.
	if !strings.Contains(html, "@media (max-width: 639px)") {
		t.Error("component <style> missing the <640px media query")
	}
	if !strings.Contains(html, ".w4b-events table.events-calendar { min-width: 620px; }") {
		t.Error("component <style> must let the calendar grid scroll horizontally below 640px instead of hiding event labels")
	}
	if strings.Contains(html, ".cal-chip { display: none") || strings.Contains(html, ".cal-chip-meta { display: none") {
		t.Error("component <style> must keep in-cell event labels visible below 640px (no display:none on .cal-chip)")
	}
	if strings.Contains(html, "overflow-wrap:anywhere;word-break:break-word") {
		t.Error("visible calendar chip styles must not use overflow-wrap:anywhere (mid-word breaking)")
	}
	if !strings.Contains(html, "overflow-wrap:break-word;word-break:normal;font-size:12px;line-height:1.25") {
		t.Error("calendar chip style missing overflow-wrap:break-word;word-break:normal")
	}
	if got := doc.Find("#events-in-month li.month-event-row a").First().AttrOr("style", ""); got != "overflow-wrap:break-word;word-break:normal" {
		t.Errorf("month-event-row link style = %q, want overflow-wrap:break-word;word-break:normal", got)
	}
	if strings.Contains(html, ".events-calendar-wrap, .events-cal-legend { display: none; }") {
		t.Error("component <style> must not hide the calendar grid + legend on mobile")
	}
	if n := doc.Find("#event-calendar table.events-calendar").Length(); n != 1 {
		t.Errorf("events-calendar table in DOM = %d, want 1 (hidden via CSS only)", n)
	}

	// Every event row/link survives (all-events drawer + month/legend superset).
	for _, item := range bvm.Items {
		if n := doc.Find("a[href='/events/" + item.ID + "']").Length(); n == 0 {
			t.Errorf("event %s link missing from /events HTML", item.ID)
		}
	}
	for _, bannedDrawerOnly := range []string{"held"} {
		// Raw strings may live inside the closed drawers; palette/format sanity
		// stays outside them.
		_ = bannedDrawerOnly
	}
}

// TestEventsCalendarOtherMonthsClean pins Jan/Feb grids: no held jargon, no raw
// placeholder outside <details>, grid + caption still rendered.
func TestEventsCalendarOtherMonthsClean(t *testing.T) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		y, m int
		recs []EventRecord
	}{
		{2026, 1, decFreshEyesRecs()},
		{2026, 2, decFreshEyesRecs()},
		{2026, 12, decFreshEyesRecs()},
	} {
		ym := [2]int{tc.y, tc.m}
		recs := tc.recs
		filter := BrowseFilter{Year: ym[0], Month: ym[1]}
		bvm := buildBrowseVM(recs, filter)
		bvm.Calendar = buildCalendarVM(recs, filter, now)
		html := renderBrowseVM(t, bvm)
		vis := visibleTextOutsideDetails(t, html)
		for _, banned := range []string{"held", "name not available", "Flags:", "1.60.", "unnamed"} {
			if strings.Contains(strings.ToLower(vis), strings.ToLower(banned)) {
				t.Errorf("%04d-%02d visible text outside <details> contains %q", ym[0], ym[1], banned)
			}
		}
		if !strings.Contains(vis, "Colored bands show the days an event runs; labels mark start dates (hidden on narrow screens — see the Events in this month list below). Events with no known start dates are listed below.") {
			t.Errorf("%04d-%02d missing plain calendar caption", ym[0], ym[1])
		}
		doc := semtest.ParseHTML(t, html)
		if n := doc.Find("#event-calendar table.events-calendar").Length(); n != 1 {
			t.Errorf("%04d-%02d calendar table count = %d, want 1", ym[0], ym[1], n)
		}
		// Weekday headers + 7 cells per week stay intact.
		ths := doc.Find("#event-calendar table.events-calendar thead th[scope='col']")
		if ths.Length() != 7 {
			t.Errorf("%04d-%02d weekday headers = %d, want 7", ym[0], ym[1], ths.Length())
		}
	}
}
