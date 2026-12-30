package events

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type stubQuerier struct {
	meta      oracle2.BuildMeta
	events    []EventRecord
	stmts     map[string][]oracle2.StatementRow
	metaErr   error
	eventsErr error
	eventErr  error
	stmtsErr  error
}

func (s *stubQuerier) BuildMeta(context.Context) (oracle2.BuildMeta, error) {
	if s.metaErr != nil {
		return oracle2.BuildMeta{}, s.metaErr
	}
	return s.meta, nil
}

func (s *stubQuerier) Events(context.Context) ([]EventRecord, error) {
	if s.eventsErr != nil {
		return nil, s.eventsErr
	}
	return s.events, nil
}

func (s *stubQuerier) Event(_ context.Context, id string) (*EventRecord, error) {
	if s.eventErr != nil {
		return nil, s.eventErr
	}
	for i := range s.events {
		if s.events[i].ID == id {
			rec := s.events[i]
			return &rec, nil
		}
	}
	return nil, nil
}

func (s *stubQuerier) Statements(_ context.Context, id string) ([]oracle2.StatementRow, error) {
	if s.stmtsErr != nil {
		return nil, s.stmtsErr
	}
	return s.stmts[id], nil
}

func testMeta() oracle2.BuildMeta {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 868731}
}

func fieldRow(id, prop, valueJSON string) oracle2.FieldRow {
	return oracle2.FieldRow{
		Kind:           "holiday",
		EntityID:       id,
		Property:       prop,
		ValueJSON:      valueJSON,
		Rank:           "normal",
		Layer:          "client",
		Source:         "client:Holidays." + prop,
		TargetBuild:    "1.60.1.71619",
		StatementCount: 1,
	}
}

func sampleEvent62() EventRecord {
	id := "62"
	return EventRecord{
		ID: id, Name: "Fireworks Spectacular", Duration: "18", DurationSet: true, Flags: 1, FlagsSet: true,
		Fields: []oracle2.FieldRow{
			fieldRow(id, "calendar_filter_type", `3`),
			fieldRow(id, "calendar_flags", `[3]`),
			fieldRow(id, "dates", `[526449024]`),
			fieldRow(id, "duration", `18`),
			fieldRow(id, "flags", `1`),
			fieldRow(id, "holiday_description_id", `11`),
			fieldRow(id, "holiday_name_id", `12`),
			fieldRow(id, "name", `"Fireworks Spectacular"`),
			fieldRow(id, "priority", `4`),
			fieldRow(id, "region", `1`),
			fieldRow(id, "texture_file_data_ids", `[235457]`),
		},
	}
}

func sampleEventEmpty(id string, duration string, flags int64) EventRecord {
	return EventRecord{
		ID: id, Name: "", Duration: duration, DurationSet: true, Flags: flags, FlagsSet: true,
		Fields: []oracle2.FieldRow{
			fieldRow(id, "calendar_filter_type", `3`),
			fieldRow(id, "dates", `[527546368]`),
			fieldRow(id, "duration", duration),
			fieldRow(id, "flags", fmt.Sprintf("%d", flags)),
			fieldRow(id, "name", `""`),
		},
	}
}

func sampleEvents() []EventRecord {
	out := []EventRecord{sampleEventEmpty("1", "0", 0)}
	out = append(out, sampleEvent62())
	out = append(out, sampleEventEmpty("161", "15", 0))
	out = append(out, sampleEventEmpty("281", "8", 0))
	hidden := EventRecord{
		ID: "301", Name: "Stranglethorn Fishing Extravaganza", Duration: "2", DurationSet: true, Flags: 3, FlagsSet: true,
		Fields: []oracle2.FieldRow{
			fieldRow("301", "duration", `2`),
			fieldRow("301", "flags", `3`),
			fieldRow("301", "dates", `[536855424]`),
			fieldRow("301", "name", `"Stranglethorn Fishing Extravaganza"`),
		},
	}
	out = append(out, hidden)
	out = append(out, sampleEventEmpty("1879", "1464", 3))
	out = append(out, sampleEventEmpty("1896", "720", 3))
	// 16 more named events -> 23 total (5 honest empty names: 1,161,281,1879,1896).
	for i := 0; i < 16; i++ {
		id := fmt.Sprintf("%d", 400+i)
		nm := fmt.Sprintf("Festival %d", i+1)
		out = append(out, EventRecord{
			ID: id, Name: nm, Duration: "168", DurationSet: true, Flags: 1, FlagsSet: true,
			Fields: []oracle2.FieldRow{
				fieldRow(id, "duration", `168`),
				fieldRow(id, "flags", `1`),
				fieldRow(id, "name", `"`+nm+`"`),
			},
		})
	}
	return out
}

func doBrowse(t *testing.T, target string, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	return rec
}

func doDetail(t *testing.T, target string, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	router := chi.NewRouter()
	router.Get("/events/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func visibleMainText(t *testing.T, body string) string {
	t.Helper()
	doc := semtest.ParseHTML(t, body)
	doc.Find("script, style, noscript, template, details, svg").Remove()
	return doc.Find("main").Text()
}

func TestRoutesRegistersBrowseAndDetail(t *testing.T) {
	routes := Routes()
	if len(routes) != 3 || routes[0].Pattern != "/events" || routes[1].Pattern != "/events/{id}" || routes[2].Pattern != "/holidays" {
		t.Fatalf("unexpected routes: %+v", routes)
	}
	for _, rt := range routes {
		if rt.Method != http.MethodGet {
			t.Errorf("route %s method = %s", rt.Pattern, rt.Method)
		}
		if strings.HasPrefix(rt.Pattern, "/api/") {
			t.Errorf("no API routes allowed, got %s", rt.Pattern)
		}
	}
}

func TestBrowseRenders23EventsWithDecodedFlags(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	if len(q.events) != 23 {
		t.Fatalf("fixture has %d events, want 23", len(q.events))
	}
	rec := doBrowse(t, "/events", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /events status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>World events — Notthott</title>") {
		t.Error("browse page missing <title>World events — Notthott</title>")
	}
	doc := semtest.ParseHTML(t, body)
	if h1 := strings.TrimSpace(doc.Find("h1").Text()); h1 != "World events" {
		t.Errorf("h1 = %q, want World events", h1)
	}
	if rows := doc.Find("tr.event-row").Length(); rows != 23 {
		t.Fatalf("event row count = %d, want 23", rows)
	}
	if !strings.Contains(body, "23 world events from the client Holidays table") {
		t.Error("missing honest totals line")
	}
	if !strings.Contains(body, "5 without a client name") {
		t.Error("missing honest empty-name count")
	}
	if got := strings.Count(body, `<script src="/embed/tooltips.js" defer></script>`); got != 1 {
		t.Errorf("tooltips script count = %d, want 1", got)
	}
	// 5 honest empty names.
	emptyIDs := []string{"1", "161", "281", "1879", "1896"}
	for _, id := range emptyIDs {
		row := doc.Find("tr.event-row[data-event-id='" + id + "']")
		if row.Length() != 1 {
			t.Fatalf("empty event %s row missing", id)
		}
		if text := strings.TrimSpace(row.Find("a[href='/events/" + id + "']").Text()); text != "[(name not available)]" {
			t.Errorf("event %s name text = %q, want [(name not available)]", id, text)
		}
	}
	if got := doc.Find("tr.event-row a[href^='/events/']").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.TrimSpace(s.Text()) == "[(name not available)]"
	}).Length(); got != 5 {
		t.Errorf("honest empty-name links = %d, want 5", got)
	}
	// Decoded flags and duration from SQL values.
	row62 := doc.Find("tr.event-row[data-event-id='62']")
	if row62.Length() != 1 {
		t.Fatal("event 62 row missing")
	}
	if text := strings.TrimSpace(row62.Find("a[href='/events/62']").Text()); text != "[Fireworks Spectacular]" {
		t.Errorf("event 62 name = %q", text)
	}
	if d := strings.TrimSpace(row62.Find(".event-duration").Text()); d != "Duration 18" {
		t.Errorf("event 62 duration = %q", d)
	}
	if f := strings.TrimSpace(row62.Find(".event-flags").Text()); f != "Flags: Is regionwide" {
		t.Errorf("event 62 flags = %q, want Flags: Is regionwide", f)
	}
	row301 := doc.Find("tr.event-row[data-event-id='301']")
	if f := strings.TrimSpace(row301.Find(".event-flags").Text()); f != "Flags: Is regionwide · Don't show in calendar" {
		t.Errorf("event 301 flags = %q", f)
	}
	row1 := doc.Find("tr.event-row[data-event-id='1']")
	if f := strings.TrimSpace(row1.Find(".event-flags").Text()); f != "Flags: No flags" {
		t.Errorf("event 1 flags = %q, want Flags: No flags", f)
	}
	if d := strings.TrimSpace(row1.Find(".event-duration").Text()); d != "Duration 0" {
		t.Errorf("event 1 duration = %q, want Duration 0 (explicit zero)", d)
	}
	if visible := visibleMainText(t, body); strings.Contains(visible, "_") {
		t.Errorf("visible main text contains underscore: %q", visible[:minInt(len(visible), 120)])
	}
}

func TestBrowseCalendarMonthGridAndNav(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}

	// July 2026: Fireworks Spectacular starts Jul 4 06:00 (18 hours).
	rec := doBrowse(t, "/events?month=2026-07", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /events?month=2026-07 status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	cal := doc.Find("#event-calendar")
	if cal.Length() != 1 {
		t.Fatal("calendar section missing")
	}
	if wd := cal.Find("thead th[scope='col']"); wd.Length() != 7 {
		t.Errorf("calendar weekday columns = %d, want 7", wd.Length())
	} else {
		wantWD := []string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
		wd.Each(func(i int, s *goquery.Selection) {
			if got := strings.TrimSpace(s.Text()); got != wantWD[i] {
				t.Errorf("weekday header %d = %q, want %q", i, got, wantWD[i])
			}
		})
	}
	// Sunday-first grid: July 1 2026 is a Wednesday (column index 3) and every
	// week row has exactly seven <td> cells.
	firstWeek := cal.Find("tbody tr").First().Find("td")
	if firstWeek.Length() != 7 {
		t.Errorf("first week cells = %d, want 7", firstWeek.Length())
	}
	if dayISO, _ := firstWeek.Eq(3).Attr("data-date"); dayISO != "2026-07-01" {
		t.Errorf("July 1 2026 cell data-date at column 3 = %q, want 2026-07-01", dayISO)
	}
	if days := cal.Find("td.cal-day").Length(); days != 31 {
		t.Errorf("July 2026 day cells = %d, want 31", days)
	}
	if title := strings.TrimSpace(cal.Find("h2").First().Text()); title != "July 2026" {
		t.Errorf("calendar title = %q, want July 2026", title)
	}
	day4 := cal.Find("td.cal-day[data-date='2026-07-04']")
	if day4.Length() != 1 {
		t.Fatalf("day cell 2026-07-04 missing")
	}
	chip := day4.Find("a.cal-chip[href='/events/62']")
	if chip.Length() != 1 || strings.TrimSpace(chip.Text()) != "[Fireworks Spectacular]" {
		t.Errorf("July 4 chip = %d %q, want [Fireworks Spectacular]", chip.Length(), chip.Text())
	}
	if meta := strings.TrimSpace(day4.Find(".cal-chip-meta").Text()); !strings.Contains(meta, "06:00") || !strings.Contains(meta, "18 hours") {
		t.Errorf("July 4 chip meta = %q, want 06:00 and 18 hours", meta)
	}
	// Jul 5 is not covered: 06:00 + 18 hours ends exactly at midnight.
	if bars := cal.Find("td.cal-day[data-date='2026-07-05'] span.cal-bar").Length(); bars != 0 {
		t.Errorf("Jul 5 continuation bars = %d, want 0 (18h ends at midnight)", bars)
	}
	// Nav links: previous June 2026, next August 2026, explicit year/month params.
	if got, _ := cal.Find("a[rel='prev']").Attr("href"); got != "/events?year=2026&month=6" {
		t.Errorf("prev month href = %q, want /events?year=2026&month=6", got)
	}
	if got, _ := cal.Find("a[rel='next']").Attr("href"); got != "/events?year=2026&month=8" {
		t.Errorf("next month href = %q, want /events?year=2026&month=8", got)
	}
	if got := strings.TrimSpace(cal.Find("nav[aria-label='Calendar month'] a.link").Text()); got != "Today" {
		t.Errorf("Today link text = %q, want Today", got)
	}
	if got, _ := cal.Find("nav[aria-label='Calendar month'] a.link").Attr("href"); !strings.HasPrefix(got, "/events?year=") || !strings.Contains(got, "&month=") {
		t.Errorf("Today link href = %q, want /events?year=...&month=...", got)
	}

	// August 2026: recurring Aug 7 events are the no-title rows; they are kept
	// out of the visible grid and listed only in the closed unlisted drawer.
	rec = doBrowse(t, "/events?month=2026-08", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /events?month=2026-08 status = %d", rec.Code)
	}
	doc = semtest.ParseHTML(t, rec.Body.String())
	cal = doc.Find("#event-calendar")
	if n := cal.Find("td.cal-day a.cal-chip[href='/events/1879']").Length(); n != 0 {
		t.Errorf("Aug 7 calendar chip for unnamed 1879 = %d, want 0 (hidden from grid)", n)
	}
	if n := cal.Find("td.cal-day[data-date='2026-08-08'] span.cal-bar").Length(); n != 0 {
		t.Errorf("Aug 8 continuation bars = %d, want 0 (unnamed 1879 not on grid)", n)
	}
	if n := cal.Find("td.cal-day .cal-event[data-cal-event='1879']").Length(); n != 0 {
		t.Errorf("Aug calendar grid places unnamed 1879 in %d cells", n)
	}
	unlisted := doc.Find("details.cal-unlisted")
	if unlisted.Length() != 1 || unlisted.AttrOr("open", "") != "" {
		t.Fatalf("unlisted records drawer missing or open by default")
	}
	row1879 := unlisted.Find("li.unlisted-row[data-event-id='1879']")
	if row1879.Length() != 1 || row1879.Find("a[href='/events/1879']").Length() != 1 {
		t.Fatal("unlisted drawer missing 1879 row/link")
	}
	if span := strings.TrimSpace(row1879.Find(".unlisted-span").Text()); span != "Aug 7 – Oct 7 each year (61 days, no client title)" {
		t.Errorf("unlisted 1879 span = %q", span)
	}
	// All 23 rows stay in HTML inside the closed full-list drawer.
	if rows := doc.Find("details.cal-all-events tr.event-row").Length(); rows != 23 {
		t.Errorf("full-list drawer rows = %d, want 23", rows)
	}
	// The all-events drawer stays closed.
	if doc.Find("details.cal-all-events[open]").Length() != 0 {
		t.Error("all-events drawer must be closed by default")
	}

	// Invalid calendar params fall back to the current server month (never an
	// error, never a panic).
	now := time.Now().UTC()
	wantCurrent := fmt.Sprintf("%s %d", time.Month(int(now.Month())).String(), now.Year())
	for _, target := range []string{
		"/events?month=2026-13",
		"/events?month=abc",
		"/events?month=2026-7",
		"/events?month=0",
		"/events?month=13",
		"/events?year=abc&month=5",
		"/events?year=2026&month=0",
		"/events?year=2026&month=99",
	} {
		rec = doBrowse(t, target, q)
		if rec.Code != http.StatusOK {
			t.Errorf("%s status = %d, want 200 (graceful fallback)", target, rec.Code)
			continue
		}
		doc = semtest.ParseHTML(t, rec.Body.String())
		if title := strings.TrimSpace(doc.Find("#event-calendar h2").First().Text()); title != wantCurrent {
			t.Errorf("%s calendar title = %q, want fallback %q", target, title, wantCurrent)
		}
	}
}

func TestBrowseFilterAndParams(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	rec := doBrowse(t, "/events?q=fireworks", q)
	doc := semtest.ParseHTML(t, rec.Body.String())
	if rows := doc.Find("tr.event-row").Length(); rows != 1 {
		t.Errorf("q=fireworks rows = %d, want 1", rows)
	}
	rec = doBrowse(t, "/events?q=zzzznomatch", q)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "No world events match these filters.") {
		t.Errorf("filtered empty state wrong: code=%d", rec.Code)
	}
	for _, target := range []string{"/events?page=abc", "/events?page=0", "/events?page=-1"} {
		rec = doBrowse(t, target, q)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", target, rec.Code)
		}
	}
	rec = doBrowse(t, "/events?page=2", q)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "Out of range") {
		t.Errorf("/events?page=2 should be honest 404, got %d", rec.Code)
	}
	rec = doBrowse(t, "/events", &stubQuerier{meta: testMeta()})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "No world events are recorded for this build.") {
		t.Errorf("empty-store state wrong: code=%d", rec.Code)
	}
}

func TestDetailRendersAllStatementsAndDecodes(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	q.stmts = map[string][]oracle2.StatementRow{
		"62": {{
			GUID: "holiday:62:flags:1", Kind: "holiday", EntityID: "62", Property: "flags",
			ValueJSON: `1`, Rank: "normal", Layer: "client",
			Source: "client:Holidays.Flags", TargetBuild: "1.60.1.71619",
		}},
	}
	rec := doDetail(t, "/events/62", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /events/62 status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>Fireworks Spectacular — Notthott</title>") {
		t.Errorf("detail title missing; body head: %s", body[:minInt(len(body), 300)])
	}
	doc := semtest.ParseHTML(t, body)
	if h1 := strings.TrimSpace(doc.Find("h1").Text()); h1 != "Fireworks Spectacular" {
		t.Errorf("h1 = %q", h1)
	}
	rows := doc.Find("tr[data-field]")
	if rows.Length() != 11 {
		t.Fatalf("event 62 statement rows = %d, want 11", rows.Length())
	}
	seen := map[string]bool{}
	rows.Each(func(_ int, s *goquery.Selection) {
		prop, _ := s.Attr("data-field")
		seen[prop] = true
		label := strings.TrimSpace(s.Find("td").Eq(0).Text())
		if label == "" || strings.Contains(label, "_") {
			t.Errorf("property %s label = %q", prop, label)
		}
		drawer := doc.Find("footer div[data-field='" + prop + "']")
		if drawer.Length() != 1 {
			t.Errorf("property %s drawer count = %d, want 1", prop, drawer.Length())
		}
		if raw := strings.TrimSpace(drawer.Find("code").First().Text()); raw == "" && prop != "" {
			t.Errorf("property %s drawer raw empty", prop)
		}
	})
	for _, want := range []string{"name", "duration", "flags", "region", "calendar_flags", "dates", "holiday_name_id", "holiday_description_id", "priority", "calendar_filter_type", "texture_file_data_ids"} {
		if !seen[want] {
			t.Errorf("missing statement row %q", want)
		}
	}
	checks := map[string][]string{
		"flags":                  {"Is regionwide"},
		"region":                 {"US"},
		"calendar_flags":         {"Alliance", "Horde"},
		"duration":               {"18"},
		"priority":               {"4"},
		"holiday_name_id":        {"12"},
		"holiday_description_id": {"11"},
		"calendar_filter_type":   {"Enum code — raw value in provenance"},
		"dates":                  {"1 recorded calendar value — raw in provenance"},
		"texture_file_data_ids":  {"1 texture file ID — raw in provenance"},
	}
	for prop, wants := range checks {
		val := strings.TrimSpace(doc.Find("tr[data-field='" + prop + "'] td").Eq(1).Text())
		for _, want := range wants {
			if !strings.Contains(val, want) {
				t.Errorf("field %s value = %q, want it to contain %q", prop, val, want)
			}
		}
	}
	if raw := strings.TrimSpace(doc.Find("footer div[data-field='flags'] code").First().Text()); raw != "1" {
		t.Errorf("flags drawer raw = %q, want 1", raw)
	}
	if raw := strings.TrimSpace(doc.Find("footer div[data-field='dates'] code").First().Text()); raw != "[526449024]" {
		t.Errorf("dates drawer raw = %q, want [526449024]", raw)
	}
	if visible := visibleMainText(t, body); strings.Contains(visible, "_") {
		t.Errorf("visible main text contains underscore: %q", visible[:minInt(len(visible), 120)])
	}
	if strings.Count(body, `<script src="/embed/tooltips.js" defer></script>`) != 1 {
		t.Error("detail page must load tooltips script exactly once")
	}
}

func TestDetailEmptyNameAndNotFound(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	rec := doDetail(t, "/events/1", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /events/1 status = %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "<title>World event #1 — Notthott</title>") {
		t.Error("empty-name event title should be World event #1")
	}
	doc := semtest.ParseHTML(t, body)
	if h1 := strings.TrimSpace(doc.Find("h1").Text()); h1 != "(name not available)" {
		t.Errorf("empty-name h1 = %q", h1)
	}
	nameRow := doc.Find("tr[data-field='name']")
	if !strings.Contains(nameRow.Find("td").Eq(1).Text(), "empty — no HolidayNames row") {
		t.Errorf("empty-name row value = %q", nameRow.Find("td").Eq(1).Text())
	}
	if doc.Find("img").Length() != 0 {
		t.Error("events surface is text-first; no <img> expected")
	}

	rec = doDetail(t, "/events/99999", q)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /events/99999 status = %d, want 404", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "World event not available") {
		t.Error("404 page is not the honest not-found page")
	}
	rec = doDetail(t, "/events/abc", q)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET /events/abc status = %d, want 400", rec.Code)
	}
}

func TestDatabaseErrorsAndNoPool(t *testing.T) {
	rec := doBrowse(t, "/events", &stubQuerier{metaErr: errors.New("boom")})
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("meta error status = %d", rec.Code)
	}
	rec = doBrowse(t, "/events", &stubQuerier{meta: testMeta(), eventsErr: errors.New("boom")})
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("events error status = %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/events", nil)
	w := httptest.NewRecorder()
	handleBrowse(w, req)
	if w.Code != http.StatusServiceUnavailable {
		t.Errorf("no-pool status = %d, want 503", w.Code)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
