package events

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestEventsS6ToggleAndUniquenessContract pins the owner-locked S6 Variant C
// (Month calendar / Agenda list toggle) structure on /events: one calendar
// table, one #events-in-month section, button-based segmented toggle with
// progressive-enhancement hooks, a single top strip for the filter form and
// count line, and the four bottom drawers in one unframed stack.
func TestEventsS6ToggleAndUniquenessContract(t *testing.T) {
	recs := append(sampleEvents(), syntheticEvent("910", "Feast of Winter Veil", 72, packHolidayDate(2026, 12, 29, 0, 0)))
	q := &stubQuerier{meta: testMeta(), events: recs}
	beforeNow := time.Now().UTC()
	rec := doBrowse(t, "/events?year=2026&month=12", q)
	afterNow := time.Now().UTC()
	if rec.Code != 200 {
		t.Fatalf("GET /events?year=2026&month=12 status = %d", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	if n := doc.Find("#event-calendar").Length(); n != 1 {
		t.Errorf("#event-calendar count = %d, want 1", n)
	}
	if n := doc.Find("#event-calendar table.events-calendar").Length(); n != 1 {
		t.Errorf("calendar table count = %d, want 1", n)
	}
	if n := doc.Find("table.events-calendar").Length(); n != 1 {
		t.Errorf("document-wide calendar table count = %d, want 1", n)
	}
	if n := doc.Find("#event-calendar thead th[scope='col']").Length(); n != 7 {
		t.Errorf("#event-calendar weekday header count = %d, want exactly 7 (drawers stay outside #event-calendar)", n)
	}
	if n := doc.Find("[id='events-in-month']").Length(); n != 1 {
		t.Errorf("#events-in-month count = %d, want exactly 1 in the document", n)
	}
	if n := doc.Find("details #events-in-month").Length(); n != 0 {
		t.Errorf("events-in-month summary must not sit inside <details> (count=%d)", n)
	}
	if n := doc.Find("[data-evpane='cal']").Length(); n != 1 {
		t.Errorf("calendar pane count = %d, want 1", n)
	}
	if n := doc.Find("[data-evpane='agenda']").Length(); n != 1 {
		t.Errorf("agenda pane count = %d, want 1", n)
	}
	if n := doc.Find("#ev-host").Length(); n != 1 {
		t.Errorf("#ev-host count = %d, want 1", n)
	}
	if mode := doc.Find("#ev-host").AttrOr("data-evmode", ""); mode != "cal" {
		t.Errorf("#ev-host data-evmode = %q, want cal default", mode)
	}
	if n := doc.Find("#ev-drawers").Length(); n != 1 {
		t.Errorf("#ev-drawers count = %d, want 1", n)
	}
	if n := doc.Find("#event-calendar #ev-drawers").Length(); n != 0 {
		t.Errorf("#ev-drawers inside #event-calendar = %d, want 0 (keeps calendar table the only th count)", n)
	}
	if n := doc.Find("a[href='#']").Length(); n != 0 {
		t.Errorf("href=\"#\" anchors = %d, want 0", n)
	}

	// Segmented toggle: two real buttons, never anchors.
	if n := doc.Find(".ev-seg-bar a").Length(); n != 0 {
		t.Errorf("segmented toggle anchors = %d, want 0 (buttons only)", n)
	}
	seg := doc.Find(".ev-seg-bar button.ev-seg-btn")
	if seg.Length() != 2 {
		t.Fatalf("segmented toggle buttons = %d, want 2", seg.Length())
	}
	calBtn := doc.Find(".ev-seg-bar button.ev-seg-btn[data-evmode='cal']")
	agBtn := doc.Find(".ev-seg-bar button.ev-seg-btn[data-evmode='agenda']")
	if calBtn.Length() != 1 || agBtn.Length() != 1 {
		t.Fatalf("segmented toggle button modes missing: cal=%d agenda=%d", calBtn.Length(), agBtn.Length())
	}
	if calBtn.AttrOr("type", "") != "button" || agBtn.AttrOr("type", "") != "button" {
		t.Errorf("segmented toggle button type = %q/%q, want button", calBtn.AttrOr("type", ""), agBtn.AttrOr("type", ""))
	}
	if strings.TrimSpace(calBtn.Text()) != "Month calendar" || calBtn.AttrOr("aria-pressed", "") != "true" {
		t.Errorf("Month calendar button = %q pressed=%q", strings.TrimSpace(calBtn.Text()), calBtn.AttrOr("aria-pressed", ""))
	}
	if strings.TrimSpace(agBtn.Text()) != "Agenda list" || agBtn.AttrOr("aria-pressed", "") != "false" {
		t.Errorf("Agenda list button = %q pressed=%q", strings.TrimSpace(agBtn.Text()), agBtn.AttrOr("aria-pressed", ""))
	}

	// Month nav: real links inside #event-calendar, h2 title preserved.
	if got := doc.Find("#event-calendar nav[aria-label='Calendar month'] a[rel='prev']").AttrOr("href", ""); got != "/events?year=2026&month=11" {
		t.Errorf("prev href = %q", got)
	}
	if got := doc.Find("#event-calendar nav[aria-label='Calendar month'] a[rel='next']").AttrOr("href", ""); got != "/events?year=2027&month=1" {
		t.Errorf("next href = %q", got)
	}
	wantTodayA := fmt.Sprintf("/events?year=%d&month=%d", beforeNow.Year(), int(beforeNow.Month()))
	wantTodayB := fmt.Sprintf("/events?year=%d&month=%d", afterNow.Year(), int(afterNow.Month()))
	if got := doc.Find("#event-calendar nav[aria-label='Calendar month'] a.mn-today").AttrOr("href", ""); got != wantTodayA && got != wantTodayB {
		t.Errorf("today href = %q", got)
	}
	if got := strings.TrimSpace(doc.Find("#event-calendar h2").First().Text()); got != "December 2026" {
		t.Errorf("calendar h2 = %q, want December 2026", got)
	}
	if got := strings.TrimSpace(doc.Find("#events-in-month h2").Text()); got != "Events in December 2026" {
		t.Errorf("agenda h2 = %q, want Events in December 2026", got)
	}

	// Filter form keeps its live action/method/input name and preserves the
	// viewed month through form-associated hidden inputs.
	form := doc.Find("form#ev-filter-form.bfilters")
	if form.Length() != 1 {
		t.Fatalf("filter form count = %d, want 1", form.Length())
	}
	if form.AttrOr("action", "") != "/events" || form.AttrOr("method", "") != "get" {
		t.Errorf("filter form action/method = %q/%q", form.AttrOr("action", ""), form.AttrOr("method", ""))
	}
	if names := form.Find("input,select").Length(); names != 1 {
		t.Errorf("filter form own controls = %d, want 1 (q)", names)
	}
	if form.Find("input[name='q']").Length() != 1 {
		t.Error("filter form missing q input")
	}
	for _, want := range []struct{ name, value string }{{"year", "2026"}, {"month", "12"}} {
		inp := doc.Find("input[type='hidden'][name='" + want.name + "'][form='ev-filter-form']")
		if inp.Length() != 1 || inp.AttrOr("value", "") != want.value {
			t.Errorf("hidden %s input = %d value=%q, want 1 value=%q", want.name, inp.Length(), inp.AttrOr("value", ""), want.value)
		}
	}

	// Top strip carries the count line and the quiet narrow-screen hint.
	if n := doc.Find(".ev-top p.rmeta").Length(); n != 1 {
		t.Errorf(".ev-top rmeta count = %d, want 1", n)
	}
	if got := strings.Join(strings.Fields(doc.Find("p.rmeta").First().Text()), " "); got != "Showing 1–24 of 24 results" {
		t.Errorf("rmeta = %q, want Showing 1–24 of 24 results", got)
	}
	hint := doc.Find(".narrow-hint")
	if hint.Length() != 1 {
		t.Errorf(".narrow-hint count = %d, want 1", hint.Length())
	} else if !strings.Contains(strings.ToLower(hint.Text()), "agenda list") {
		t.Errorf(".narrow-hint text = %q, want Agenda list suggestion", hint.Text())
	}

	// Agenda list: grid class on the <ul>, one card per month event.
	ul := doc.Find("#events-in-month ul.agenda-grid")
	if ul.Length() != 1 {
		t.Fatalf("agenda grid ul count = %d, want 1", ul.Length())
	}
	rows := ul.Find("li.month-event-row")
	if rows.Length() == 0 {
		t.Fatal("agenda rows = 0, want > 0")
	}
	rows.Each(func(_ int, li *goquery.Selection) {
		if id := li.AttrOr("data-event-id", ""); id == "" {
			t.Error("agenda row missing data-event-id")
		}
		if r := strings.TrimSpace(li.Find(".month-event-range").Text()); r == "" {
			t.Error("agenda row missing range pill text")
		}
	})

	// Four bottom drawers in one stack, closed by default, exact summaries.
	drawers := doc.Find("#ev-drawers > details")
	if drawers.Length() != 4 {
		t.Fatalf("#ev-drawers > details count = %d, want 4", drawers.Length())
	}
	var summaries []string
	drawers.Each(func(_ int, d *goquery.Selection) {
		if _, open := d.Attr("open"); open {
			t.Errorf("drawer %q open by default", strings.TrimSpace(d.ChildrenFiltered("summary").Text()))
		}
		summaries = append(summaries, strings.TrimSpace(d.ChildrenFiltered("summary").Text()))
	})
	wantSummaries := []string{
		"Schedule notes",
		"Unlisted internal calendar records (5)",
		"Events with no known dates (17)",
		"All world events — list (24)",
	}
	for i, want := range wantSummaries {
		if summaries[i] != want {
			t.Errorf("drawer %d summary = %q, want %q", i, summaries[i], want)
		}
	}

	// Mandatory mobile open-drawer overflow guard + drawer-scoped wrap rules.
	for _, want := range []string{
		".w4b-events #ev-drawers details, .w4b-events #ev-drawers details p, .w4b-events #ev-drawers details li, .w4b-events #ev-drawers details td, .w4b-events #ev-drawers details th { overflow-wrap:anywhere }",
		".w4b-events #ev-drawers table{width:100% !important;table-layout:fixed !important;min-width:0 !important} .w4b-events #ev-drawers th, .w4b-events #ev-drawers td{overflow-wrap:break-word !important;word-break:normal !important;width:auto !important; white-space:normal !important} .w4b-events #ev-drawers div{max-width:100% !important}",
		".ev-seg-on[data-evmode=\"cal\"] [data-evpane=\"agenda\"] { display: none; }",
		".ev-seg-on[data-evmode=\"agenda\"] [data-evpane=\"cal\"] { display: none; }",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page HTML missing required S6 C rule: %q", want)
		}
	}
	if !strings.Contains(body, "ev-seg-on") || !strings.Contains(body, "data-evmode") {
		t.Error("progressive-enhancement toggle script missing")
	}
}

// TestEventsS6DrawersStayOnMonthsWithoutAgenda pins that the 4 drawers still
// render on a month whose only hits are unnamed records (no agenda pane).
func TestEventsS6DrawersStayOnMonthsWithoutAgenda(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	rec := doBrowse(t, "/events?year=2026&month=8", q)
	if rec.Code != 200 {
		t.Fatalf("GET August status = %d", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if n := doc.Find("#events-in-month").Length(); n != 0 {
		t.Errorf("August #events-in-month count = %d, want 0", n)
	}
	if n := doc.Find("#ev-drawers > details").Length(); n != 4 {
		t.Errorf("August #ev-drawers > details count = %d, want 4", n)
	}
	if n := doc.Find("#event-calendar table.events-calendar").Length(); n != 1 {
		t.Errorf("August calendar table count = %d, want 1", n)
	}
}
