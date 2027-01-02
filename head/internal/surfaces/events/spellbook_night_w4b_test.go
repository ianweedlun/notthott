package events

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type w4bRule struct {
	sel  string
	body string
}

// w4bCSSRules flattens a stylesheet into selector/body pairs (recursing into
// @media blocks) so the containment checks can reason about each rule.
func w4bCSSRules(css string) []w4bRule {
	var out []w4bRule
	i := 0
	for i < len(css) {
		open := strings.IndexByte(css[i:], '{')
		if open < 0 {
			break
		}
		open += i
		sel := strings.TrimSpace(css[i:open])
		depth := 1
		j := open + 1
		for j < len(css) && depth > 0 {
			switch css[j] {
			case '{':
				depth++
			case '}':
				depth--
			}
			j++
		}
		body := css[open+1 : j-1]
		if strings.HasPrefix(sel, "@") {
			out = append(out, w4bCSSRules(body)...)
		} else {
			out = append(out, w4bRule{sel: sel, body: body})
		}
		i = j
	}
	return out
}

func w4bAssertSingleHouseMain(t *testing.T, label string, doc *goquery.Document) *goquery.Selection {
	t.Helper()
	main := doc.Find("main")
	if main.Length() != 1 {
		t.Fatalf("%s: <main> count = %d, want 1", label, main.Length())
	}
	if main.Closest(".sp").Length() != 1 {
		t.Errorf("%s: main is not inside the W1 .sp sheet", label)
	}
	if doc.Find(".w4b-events").Length() != 1 {
		t.Errorf("%s: .w4b-events wrapper count = %d, want 1", label, doc.Find(".w4b-events").Length())
	}
	return main
}

func w4bAssertCleanChrome(t *testing.T, label, body string, doc *goquery.Document) {
	t.Helper()
	if doc.Find(".prov-drawer").Length() != 0 {
		t.Errorf("%s: .prov-drawer markup rendered", label)
	}
	if strings.Contains(body, "prov-drawer") {
		t.Errorf("%s: prov-drawer token present in page HTML", label)
	}
	if strings.Contains(body, "PageProvFooter") {
		t.Errorf("%s: PageProvFooter markup rendered", label)
	}
	if strings.Contains(body, "conflict (") {
		t.Errorf("%s: conflict badge copy rendered", label)
	}
	if strings.Contains(body, "fonts.googleapis") || strings.Contains(body, "fonts.gstatic") {
		t.Errorf("%s: external font stylesheet link emitted", label)
	}
	doc.Find("th").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Text()) == "Source" {
			t.Errorf("%s: <th> with text Source rendered", label)
		}
	})
	if doc.Find(`a[href="#"]`).Length() != 0 {
		t.Errorf("%s: href=\"#\" placeholder anchor rendered", label)
	}
	ids := map[string]bool{}
	doc.Find("[id]").Each(func(_ int, s *goquery.Selection) {
		if id, ok := s.Attr("id"); ok && id != "" {
			ids[id] = true
		}
	})
	doc.Find(`a[href^="#"]`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		id := strings.TrimPrefix(href, "#")
		if id == "" || !ids[id] {
			t.Errorf("%s: anchor href %q does not resolve to an existing DOM id", label, href)
		}
	})
	// Visible text outside <details>: no raw provenance layer strings and no
	// build pin leaking into the page body.
	clone := doc.Clone()
	clone.Find("details, style, script, noscript, template").Remove()
	vis := strings.ToLower(clone.Find("main").Text())
	for _, bad := range []string{"world:questie", "world:polestar", "world:eglink", "annot:cjber", "annot:foreverfraddons", "source layer"} {
		if strings.Contains(vis, bad) {
			t.Errorf("%s: forbidden provenance string %q present in visible text", label, bad)
		}
	}
	if strings.Contains(clone.Find(".w4b-events").Text(), "1.60") {
		t.Errorf("%s: build string 1.60 leaked into .w4b-events outside <details>", label)
	}
}

func w4bAssertH1ThenKrow(t *testing.T, label string, main *goquery.Selection) *goquery.Selection {
	t.Helper()
	h1 := main.Find("h1")
	if h1.Length() != 1 {
		t.Fatalf("%s: h1 count = %d, want 1", label, h1.Length())
	}
	if strings.TrimSpace(h1.Text()) == "" {
		t.Errorf("%s: h1 text is empty", label)
	}
	if !h1.Next().HasClass("krow") {
		t.Errorf("%s: dateline .krow must immediately follow <h1>, got next element %q", label, h1.Next().Get(0).Data)
	}
	h1Idx, krowIdx := -1, -1
	main.Find("*").Each(func(i int, s *goquery.Selection) {
		if s.Is("h1") && h1Idx == -1 {
			h1Idx = i
		}
		if s.HasClass("krow") && krowIdx == -1 {
			krowIdx = i
		}
	})
	if h1Idx < 0 || krowIdx < 0 || krowIdx < h1Idx {
		t.Errorf("%s: dateline .krow must come after <h1> in DOM order (h1Idx=%d krowIdx=%d)", label, h1Idx, krowIdx)
	}
	if strings.Contains(main.Find(".krow").First().Text(), "1.60") {
		t.Errorf("%s: build 1.60 leaked into dateline krow: %q", label, main.Find(".krow").First().Text())
	}
	return h1
}

func TestW4bEventsBrowseHouseSheet(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	rec := doBrowse(t, "/events?year=2026&month=7", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /events?year=2026&month=7 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	main := w4bAssertSingleHouseMain(t, "events-browse", doc)
	h1 := w4bAssertH1ThenKrow(t, "events-browse", main)
	if got := strings.TrimSpace(h1.Text()); got != "World events" {
		t.Errorf("browse h1 = %q, want World events", got)
	}
	if doc.Find("hr.rule").Length() != 1 {
		t.Errorf("browse gold rule hr.rule count = %d, want 1", doc.Find("hr.rule").Length())
	}
	if doc.Find("p.meta").Length() == 0 {
		t.Error("browse mono count .meta line missing under the h1 block")
	}
	if doc.Find("form.bfilters.filters[method='get']").Length() != 1 {
		t.Error("house .filters must layer onto the browse filter form.bfilters")
	}
	if form := doc.Find("form.bfilters"); form.Find("button[type='submit']").Length() != 1 {
		t.Error("filter bar must carry one submit button")
	} else if got := strings.TrimSpace(form.Find("button[type='submit']").Text()); got != "Apply" {
		t.Errorf("filter submit button text = %q, want Apply", got)
	}
	if doc.Find("#event-calendar.card").Length() != 1 {
		t.Error("house .card panel must wrap the calendar/month section")
	}
	if doc.Find("details.cal-all-events table.grid").Length() != 1 {
		t.Error("house .grid must layer onto the all-events table")
	}
	if doc.Find("details.cal-all-events").Length() != 1 {
		t.Error("all-events table drawer missing")
	}
	w4bAssertCleanChrome(t, "events-browse", body, doc)
}

func TestW4bEventsBrowseCalendarHooksAndFlags(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	rec := doBrowse(t, "/events?year=2026&month=7", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /events status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	cal := doc.Find("#event-calendar")
	if cal.Length() != 1 {
		t.Fatalf("#event-calendar count = %d, want 1", cal.Length())
	}
	if cal.Find("table.events-calendar").Length() != 1 {
		t.Errorf("table.events-calendar count = %d, want 1", cal.Find("table.events-calendar").Length())
	}
	if days := cal.Find("td.cal-day[data-date]").Length(); days <= 0 {
		t.Errorf("td.cal-day[data-date] count = %d, want > 0", days)
	}
	if blank := cal.Find("td.cal-blank").Length(); blank != 0 && strings.TrimSpace(cal.Find("td.cal-blank").First().Text()) != "" {
		t.Error("blank calendar cell carries text")
	}
	if cal.Find("thead th[scope='col']").Length() != 7 {
		t.Errorf("weekday header count = %d, want 7", cal.Find("thead th[scope='col']").Length())
	}
	chips := cal.Find("a.cal-chip[href^='/events/']")
	if chips.Length() == 0 {
		t.Fatal("no a.cal-chip links rendered on the July month grid fixture")
	}
	chips.Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if !strings.HasPrefix(href, "/events/") {
			t.Errorf("cal-chip href = %q, want /events/{id}", href)
		}
		if strings.TrimSpace(s.Text()) == "" {
			t.Error("cal-chip label text is empty")
		}
	})
	if meta := cal.Find(".cal-chip-meta").Length(); meta == 0 {
		t.Error("cal-chip-meta line missing on start-day chips")
	} else if strings.TrimSpace(cal.Find(".cal-chip-meta").First().Text()) == "" {
		t.Error("cal-chip-meta text is empty")
	}
	if cal.Find("#events-in-month").Length() != 1 {
		t.Errorf("#events-in-month count = %d, want 1", cal.Find("#events-in-month").Length())
	}
	if cal.Find("details #events-in-month").Length() != 0 {
		t.Error("#events-in-month must stay outside <details>")
	}
	if doc.Find("#event-calendar #ev-drawers").Length() != 0 {
		t.Error("#ev-drawers must stay outside #event-calendar")
	}
	if doc.Find("#ev-drawers > details").Length() != 4 {
		t.Errorf("#ev-drawers > details count = %d, want 4", doc.Find("#ev-drawers > details").Length())
	}
	// Flag/duration cells carry real text, never a colour-only marker.
	rows := doc.Find("details.cal-all-events tr.event-row")
	if rows.Length() != 23 {
		t.Fatalf("all-events rows = %d, want 23", rows.Length())
	}
	rows.Each(func(_ int, tr *goquery.Selection) {
		id := tr.AttrOr("data-event-id", "")
		if got := strings.TrimSpace(tr.Find(".event-flags").Text()); !strings.HasPrefix(got, "Flags: ") || got == "Flags: " {
			t.Errorf("event %s .event-flags text = %q, want a non-empty Flags: label", id, got)
		}
		if got := strings.TrimSpace(tr.Find(".event-duration").Text()); got == "" {
			t.Errorf("event %s .event-duration text is empty", id)
		}
		if got := strings.TrimSpace(tr.Find(".event-dates").Text()); got == "" {
			t.Errorf("event %s .event-dates text is empty", id)
		}
	})
	// Legend entries map to event links with their own label text.
	legend := cal.Find(".events-cal-legend li.cal-legend-item")
	if legend.Length() == 0 {
		t.Error("colour legend entries missing")
	}
	legend.Each(func(_ int, li *goquery.Selection) {
		if strings.TrimSpace(li.Find("a[href^='/events/']").Text()) == "" {
			t.Errorf("legend entry %q has no event link label", li.AttrOr("data-event-id", ""))
		}
	})
}

func TestW4bEventsBrowseScopedStyleAndMobileContainment(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	rec := doBrowse(t, "/events?year=2026&month=7", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /events status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	style := doc.Find(".w4b-events style")
	if style.Length() == 0 {
		t.Fatal("scoped <style> block missing inside .w4b-events wrapper")
	}
	css := style.First().Text()
	if !strings.Contains(css, ".w4b-events") {
		t.Fatal("scoped stylesheet has no .w4b-events selector")
	}
	rules := w4bCSSRules(css)
	if len(rules) == 0 {
		t.Fatal("scoped stylesheet parsed to zero rules")
	}
	scrollRules := 0
	for _, r := range rules {
		compact := strings.ReplaceAll(r.body, " ", "")
		if strings.Contains(compact, "overflow-x:auto") {
			scrollRules++
			for _, sel := range strings.Split(r.sel, ",") {
				if !strings.HasPrefix(strings.TrimSpace(sel), ".w4b-events") {
					t.Errorf("overflow-x rule selector %q is not scoped under .w4b-events", strings.TrimSpace(sel))
				}
			}
		}
		if strings.Contains(compact, "display:none") {
			for _, sel := range strings.Split(r.sel, ",") {
				s := strings.TrimSpace(sel)
				if strings.Contains(s, ".cal-chip") || strings.Contains(s, ".cal-day") {
					t.Errorf("rule %q hides calendar chip/day cells with display:none", s)
				}
			}
		}
		for _, sel := range strings.Split(r.sel, ",") {
			if !strings.HasPrefix(strings.TrimSpace(sel), ".w4b-events") {
				t.Errorf("stylesheet rule %q is not scoped under .w4b-events", strings.TrimSpace(sel))
			}
		}
	}
	if scrollRules == 0 {
		t.Error("scoped stylesheet has no overflow-x:auto containment rule for the wide month grid")
	}
}

func TestW4bEventsDetailHouseSheet(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	rec := doDetail(t, "/events/62", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /events/62 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	main := w4bAssertSingleHouseMain(t, "event-62", doc)
	h1 := w4bAssertH1ThenKrow(t, "event-62", main)
	if got := strings.TrimSpace(h1.Text()); got != "Fireworks Spectacular" {
		t.Errorf("detail h1 = %q, want Fireworks Spectacular", got)
	}
	if doc.Find("hr.rule").Length() != 1 {
		t.Errorf("detail gold rule hr.rule count = %d, want 1", doc.Find("hr.rule").Length())
	}
	cols := main.Find(".cols")
	if cols.Length() != 1 {
		t.Fatalf(".cols count = %d, want 1", cols.Length())
	}
	mainCol := cols.Find(".main")
	margin := cols.Find(".margin")
	if mainCol.Length() != 1 || margin.Length() != 1 {
		t.Fatalf("two-column layout missing: .main=%d .margin=%d", mainCol.Length(), margin.Length())
	}
	if !strings.Contains(margin.Text(), "Quick facts") {
		t.Errorf("margin missing Quick facts block: %q", margin.Text())
	}
	if margin.Find(".kv").Length() == 0 {
		t.Error("Quick facts margin must carry .kv fact rows")
	}
	margin.Find(".kv").Each(func(_ int, s *goquery.Selection) {
		if s.Find("span").Length() != 2 {
			t.Errorf("quick-fact .kv row must be label+value: %q", s.Text())
		} else if strings.TrimSpace(s.Find("span").Eq(1).Text()) == "" {
			t.Errorf("quick-fact .kv value is empty: %q", s.Text())
		}
	})
	if got := strings.TrimSpace(doc.Find("title").First().Text()); got != "Fireworks Spectacular — Notthott" {
		t.Errorf("<title> = %q, want Fireworks Spectacular — Notthott", got)
	}
	if main.Find("#fields table.grid").Length() != 1 {
		t.Error("house .grid table missing for the event fields section")
	}
	if rows := doc.Find("tr[data-field]").Length(); rows != 11 {
		t.Errorf("tr[data-field] count = %d, want 11", rows)
	}
	doc.Find("tr[data-field]").Each(func(_ int, tr *goquery.Selection) {
		if strings.TrimSpace(tr.Find("td").Eq(0).Text()) == "" {
			t.Errorf("field %q label cell is empty", tr.AttrOr("data-field", ""))
		}
		if strings.TrimSpace(tr.Find("td").Eq(2).Text()) == "" {
			t.Errorf("field %q status cell is empty", tr.AttrOr("data-field", ""))
		}
	})
	if doc.Find("#client-schedule-dates").Length() != 1 {
		t.Fatalf("#client-schedule-dates count = %d, want 1", doc.Find("#client-schedule-dates").Length())
	}
	if lines := doc.Find("#client-schedule-dates ul li.schedule-date-line").Length(); lines == 0 {
		t.Error("schedule-date-line rows missing on the scheduled detail fixture")
	}
	if doc.Find("details #client-schedule-dates").Length() != 0 {
		t.Error("#client-schedule-dates must not sit inside <details>")
	}
	if doc.Find("#client-schedule-dates details").Length() != 1 {
		t.Errorf("#client-schedule-dates details count = %d, want 1 closed notes drawer", doc.Find("#client-schedule-dates details").Length())
	}
	if doc.Find(".map, .mappin").Length() != 0 {
		t.Error("map plate rendered on an event record (events have no coordinates)")
	}
	if doc.Find("img").Length() != 0 {
		t.Error("events surface is text-first; no <img> expected")
	}
	if got := strings.Count(body, `<script src="/embed/tooltips.js" defer></script>`); got != 1 {
		t.Errorf("tooltips script count = %d, want 1", got)
	}
	if doc.Find("a[data-notthott]").Length() != 0 {
		t.Error("data-notthott tooltip hooks must not be emitted for holiday/event records")
	}
	w4bAssertCleanChrome(t, "event-62", body, doc)
}

func TestW4bEventsDetailSentinelAndEmptyNameStates(t *testing.T) {
	sentinel := EventRecord{
		ID: "301", Name: "Stranglethorn Fishing Extravaganza", Duration: "2", DurationSet: true, Flags: 3, FlagsSet: true,
		Fields: []oracle2.FieldRow{
			fieldRow("301", "name", `"Stranglethorn Fishing Extravaganza"`),
			fieldRow("301", "duration", `2`),
			fieldRow("301", "flags", `3`),
			fieldRow("301", "dates", `[536855424]`),
		},
	}
	q := &stubQuerier{meta: testMeta(), events: []EventRecord{sentinel}}
	rec := doDetail(t, "/events/301", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /events/301 status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if got := strings.TrimSpace(doc.Find(".sentinel-note").Text()); got != stranglethornSentinelNote {
		t.Errorf("301 sentinel note = %q, want %q", got, stranglethornSentinelNote)
	}
	if doc.Find("#client-schedule-dates ul li.schedule-date-line").Length() != 0 {
		t.Error("301 sentinel detail must not dump raw schedule-date lines")
	}
	if doc.Find("#client-schedule-dates details").Length() != 1 {
		t.Errorf("301 schedule notes drawer count = %d, want 1", doc.Find("#client-schedule-dates details").Length())
	}
	if strings.Contains(rec.Body.String(), "536855424") {
		t.Error("301 detail must not dump the raw client schedule value")
	}

	// Empty-name record keeps the pinned h1 and the honest empty-name row.
	q2 := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	rec = doDetail(t, "/events/1", q2)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /events/1 status = %d, want 200", rec.Code)
	}
	doc = semtest.ParseHTML(t, rec.Body.String())
	if got := strings.TrimSpace(doc.Find("h1").Text()); got != "(name not available)" {
		t.Errorf("empty-name detail h1 = %q, want (name not available)", got)
	}
	if got := strings.TrimSpace(doc.Find("#client-schedule-dates details").Text()); !strings.Contains(got, "Schedule notes") {
		t.Errorf("empty-name detail schedule notes drawer text = %q", got)
	}
	w4bAssertCleanChrome(t, "event-1", rec.Body.String(), doc)
}

func TestW4bEventsCleanChromeAcrossStates(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	pages := []struct {
		label  string
		target string
		query  Querier
		detail bool
	}{
		{"browse-july", "/events?year=2026&month=7", q, false},
		{"browse-august", "/events?year=2026&month=8", q, false},
		{"browse-filter-empty", "/events?q=zzzznomatch", q, false},
		{"browse-filter-hit", "/events?q=fireworks", q, false},
		{"browse-empty-store", "/events", &stubQuerier{meta: testMeta()}, false},
		{"detail-62", "/events/62", q, true},
		{"detail-1", "/events/1", q, true},
		{"detail-not-found", "/events/99999", q, true},
		{"browse-out-of-range", "/events?page=2", q, false},
	}
	for _, tc := range pages {
		var rec *httptest.ResponseRecorder
		if tc.detail {
			rec = doDetail(t, tc.target, tc.query)
		} else {
			rec = doBrowse(t, tc.target, tc.query)
		}
		if rec.Body.Len() == 0 {
			t.Fatalf("%s: empty response body (status %d)", tc.label, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		if doc.Find("main").Length() != 1 {
			t.Errorf("%s: <main> count = %d, want 1", tc.label, doc.Find("main").Length())
		}
		w4bAssertCleanChrome(t, tc.label, rec.Body.String(), doc)
	}

	// Browse empty-filter state keeps the plain sentence and a bare-route reset.
	rec := doBrowse(t, "/events?q=zzzznomatch", q)
	doc := semtest.ParseHTML(t, rec.Body.String())
	if !strings.Contains(rec.Body.String(), "No world events match these filters.") {
		t.Error("filter-empty state missing the plain sentence")
	}
	if doc.Find(".empty-note a[href='/events']").Length() != 1 {
		t.Error("filter-empty state missing Clear filters link to /events")
	}

	// Out-of-range page keeps its plain explanation and valid-page link.
	rec = doBrowse(t, "/events?page=2", q)
	doc = semtest.ParseHTML(t, rec.Body.String())
	if rec.Code != http.StatusNotFound {
		t.Errorf("/events?page=2 status = %d, want 404", rec.Code)
	}
	if !strings.Contains(doc.Find("h1").Text(), "Page not available") {
		t.Errorf("out-of-range h1 = %q, want Page not available", doc.Find("h1").Text())
	}
	if doc.Find(".pfoot a[href='/events']").Length() == 0 {
		t.Error("out-of-range page missing link back to /events")
	}

	// Not-found page keeps the honest message and a link back to the index.
	rec = doDetail(t, "/events/99999", q)
	if rec.Code != http.StatusNotFound {
		t.Errorf("/events/99999 status = %d, want 404", rec.Code)
	}
	doc = semtest.ParseHTML(t, rec.Body.String())
	if got := strings.TrimSpace(doc.Find("h1").Text()); got != "World event not available" {
		t.Errorf("not-found h1 = %q, want World event not available", got)
	}
	if doc.Find(".pfoot a[href='/events']").Length() != 1 {
		t.Error("not-found page missing link back to /events")
	}
}

func TestW4bEventsHolidaysAliasRendersHouseBrowse(t *testing.T) {
	router := chi.NewRouter()
	for _, rt := range Routes() {
		router.Method(rt.Method, rt.Pattern, rt.Handler)
	}
	req := httptest.NewRequest(http.MethodGet, "/holidays?year=2026&month=7", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("GET /holidays status = %d, want 301", rec.Code)
	}
	loc := rec.Header().Get("Location")
	if loc != "/events?year=2026&month=7" {
		t.Fatalf("/holidays Location = %q, want /events?year=2026&month=7", loc)
	}
	req = httptest.NewRequest(http.MethodGet, loc, nil)
	req = req.WithContext(WithQuerier(req.Context(), &stubQuerier{meta: testMeta(), events: sampleEvents()}))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", loc, rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	main := w4bAssertSingleHouseMain(t, "holidays-alias", doc)
	if got := strings.TrimSpace(main.Find("h1").Text()); got != "World events" {
		t.Errorf("holidays alias h1 = %q, want World events", got)
	}
	if doc.Find("#event-calendar table.events-calendar").Length() != 1 {
		t.Error("holidays alias must land on the rebuilt events calendar page")
	}
}
