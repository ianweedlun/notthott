package events

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func assertW2SCleanEventsHTML(t *testing.T, label, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("%s: parse HTML: %v", label, err)
	}
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		cls, _ := s.Attr("class")
		for _, tok := range strings.Fields(cls) {
			if tok == "prov-drawer" {
				t.Errorf("%s: details has prov-drawer class token (%q)", label, cls)
			}
		}
	})
	removedExact := map[string]bool{
		"Schedule notes and provenance": true, "Raw client schedule values": true, "Fields & provenance": true,
	}
	doc.Find("summary").Each(func(_ int, s *goquery.Selection) {
		sum := strings.TrimSpace(s.Text())
		low := strings.ToLower(sum)
		if strings.Contains(low, "provenance") || strings.Contains(low, "map source") ||
			strings.Contains(low, "entrance source") || strings.Contains(low, "pin source") || removedExact[sum] {
			t.Errorf("%s: provenance/source/removed summary rendered: %q", label, sum)
		}
	})
	doc.Find("h2").Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(strings.ToLower(s.Text()), "provenance") {
			t.Errorf("%s: h2 mentions provenance: %q", label, s.Text())
		}
	})
	for _, mode := range []string{"full", "outside-details"} {
		c := doc.Clone()
		c.Find("script, style, noscript, template").Remove()
		if mode == "outside-details" {
			c.Find("details").Remove()
		}
		txt := c.Text()
		low := strings.ToLower(txt)
		for _, bad := range []string{"world:questie", "world:polestar", "world:eglink", "annot:cjber", "annot:foreverfraddons", "source layer"} {
			if strings.Contains(low, bad) {
				t.Errorf("%s (%s text): forbidden provenance string %q present", label, mode, bad)
			}
		}
	}
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		c := s.Clone()
		c.Find("summary").First().Remove()
		if strings.TrimSpace(c.Text()) == "" {
			t.Errorf("%s: empty <details> shell rendered (summary=%q)", label, strings.TrimSpace(s.Find("summary").First().Text()))
		}
	})
	return doc
}

func TestCleanUIWave2EventsShapes(t *testing.T) {
	// Detail shape 1: scheduled event with non-empty schedule dates and provenance rows.
	q := &stubQuerier{meta: testMeta(), events: sampleEvents()}
	q.stmts = map[string][]oracle2.StatementRow{
		"62": {
			{GUID: "holiday:62:dates:1", Kind: "holiday", EntityID: "62", Property: "dates", ValueJSON: `[104054784]`, Rank: "normal", Layer: "client", Source: "client:Holidays", TargetBuild: "1.60.1.71619"},
			{GUID: "holiday:62:dates:c1", Kind: "holiday", EntityID: "62", Property: "dates", ValueJSON: `[104054785]`, Rank: "normal", Layer: "world:polestar", Source: "world:polestar", TargetBuild: "1.60.1.71619"},
		},
	}
	r1 := doDetail(t, "/events/62", q)
	if r1.Code != 200 {
		t.Fatalf("event 62 detail status = %d", r1.Code)
	}
	d1 := assertW2SCleanEventsHTML(t, "event-62-scheduled", r1.Body.String())
	if got := strings.TrimSpace(d1.Find("h1").First().Text()); got != "Fireworks Spectacular" {
		t.Errorf("event 62 h1 = %q", got)
	}
	if d1.Find("#client-schedule-dates ul li.schedule-date-line").Length() == 0 {
		t.Error("schedule date rows missing from main DOM")
	}
	if d1.Find("tr[data-field]").Length() != 11 {
		t.Errorf("event field rows = %d, want 11", d1.Find("tr[data-field]").Length())
	}

	// Detail shape 2: sentinel event with no real schedule date (raw dump removed, plain note kept).
	hidden := EventRecord{
		ID: "301", Name: "Stranglethorn Fishing Extravaganza", Duration: "2", DurationSet: true, Flags: 3, FlagsSet: true,
		Fields: []oracle2.FieldRow{
			fieldRow("301", "name", `"Stranglethorn Fishing Extravaganza"`),
			fieldRow("301", "duration", `2`),
			fieldRow("301", "dates", `[536855424]`),
		},
	}
	q2 := &stubQuerier{meta: testMeta(), events: []EventRecord{hidden}}
	r2 := doDetail(t, "/events/301", q2)
	if r2.Code != 200 {
		t.Fatalf("event 301 detail status = %d", r2.Code)
	}
	d2 := assertW2SCleanEventsHTML(t, "event-301-sentinel", r2.Body.String())
	if strings.TrimSpace(d2.Find(".sentinel-note").Text()) == "" {
		t.Error("sentinel plain schedule note missing")
	}
	if strings.Contains(r2.Body.String(), "536855424") {
		t.Error("raw sentinel schedule value dumped into detail HTML")
	}

	// Browse shape: schedule column dates and clean drawer summaries retained.
	brec := doBrowse(t, "/events", &stubQuerier{meta: testMeta(), events: sampleEvents()})
	if brec.Code != 200 {
		t.Fatalf("events browse status = %d", brec.Code)
	}
	bdoc := assertW2SCleanEventsHTML(t, "events-browse", brec.Body.String())
	if bdoc.Find("tr.event-row").Length() == 0 || !strings.Contains(bdoc.Find("tr.event-row[data-event-id='62'] .event-dates").Text(), "Jul 04") {
		t.Error("event browse schedule cell rows missing")
	}
}
