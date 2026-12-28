package travel

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/apiv1"
)

func TestFormatFlightDuration(t *testing.T) {
	cases := []struct {
		sec  int
		want string
	}{
		{0, "0s"},
		{45, "45s"},
		{60, "1m 0s"},
		{78, "1m 18s"},
		{113, "1m 53s"},
		{343, "5m 43s"},
		{3600, "1h 0m 0s"},
		{3661, "1h 1m 1s"},
	}
	for _, tc := range cases {
		if got := formatFlightDuration(tc.sec); got != tc.want {
			t.Errorf("formatFlightDuration(%d) = %q, want %q", tc.sec, got, tc.want)
		}
	}
}

func TestBuildMeasuredFlightsVMSortMappingAndProvenance(t *testing.T) {
	res := oracle2.FlightDurationsResult{
		Available: true,
		Meta: oracle2.FlightDurationsMeta{
			Layer:        "world:inflight",
			SourceURL:    "https://github.com/LudiusMaximus/InFlight",
			SourceCommit: "38c6a71a612f9dc0b0fa756f985bc518f21d36e4",
			License:      "MIT",
			PairCount:    924,
		},
		Legs: []oracle2.FlightDurationLeg{
			{FromNode: 2, ToNode: 7, ToName: "Menethil Harbor, Wetlands", Seconds: 343, Layer: "world:inflight"},
			{FromNode: 2, ToNode: 4, ToName: "Sentinel Hill, Westfall", Seconds: 78, Layer: "world:inflight"},
			{FromNode: 2, ToNode: 43, ToName: "Aerie Peak, The Hinterlands", Seconds: 508, Layer: "world:inflight"},
			{FromNode: 2, ToNode: 99, ToName: "Estimated Leg", Seconds: 10, Estimated: true, Layer: "world:inflight"},
		},
	}
	nodesByID := map[string]NodeRecord{
		"4": {ID: "4", Name: "Sentinel Hill, Westfall"},
	}
	vm := buildMeasuredFlightsVM(res, nodesByID)
	if !vm.Available {
		t.Fatal("Available = false, want true")
	}
	if len(vm.Legs) != 3 {
		t.Fatalf("legs = %d, want 3 (estimated legs excluded)", len(vm.Legs))
	}
	wantOrder := []string{"43", "7", "4"} // Aerie Peak, Menethil Harbor, Sentinel Hill
	for i, wantTo := range wantOrder {
		if vm.Legs[i].ToNode != wantTo {
			t.Errorf("leg[%d].ToNode = %s, want %s (destination-name order)", i, vm.Legs[i].ToNode, wantTo)
		}
	}
	sh := vm.Legs[2]
	if sh.Href != "/travel/nodes/4" || sh.LinkText != "[Sentinel Hill, Westfall]" || sh.Duration != "1m 18s" || sh.Seconds != "78" || sh.Layer != "world:inflight" {
		t.Errorf("unexpected Sentinel Hill row VM: %+v", sh)
	}
	if vm.Layer != "world:inflight" || vm.SourceURL != "https://github.com/LudiusMaximus/InFlight" || vm.License != "MIT" || vm.SourceCommitShort != "38c6a71" {
		t.Errorf("unexpected provenance VM: %+v", vm)
	}
}

func assertTravelHeadingOrder(t *testing.T, doc *goquery.Document) {
	t.Helper()
	prev := 0
	doc.Find("main h1, main h2, main h3, main h4, main h5, main h6").Each(func(_ int, s *goquery.Selection) {
		tag := goquery.NodeName(s)
		lvl, _ := strconv.Atoi(tag[1:])
		if prev == 0 && lvl != 1 {
			t.Errorf("first main heading is h%d, want h1", lvl)
		} else if prev > 0 && lvl > prev+1 {
			t.Errorf("heading level skipped: h%d after h%d (%s)", lvl, prev, strings.TrimSpace(s.Text()))
		}
		prev = lvl
	})
	if prev == 0 {
		t.Error("no headings found in main")
	}
}

func renderDetailVMHTML(t *testing.T, vm DetailViewModel) string {
	t.Helper()
	var sb strings.Builder
	if err := DetailPage(render.PageMeta{Title: vm.DisplayName, Build: "1.60.1.71619"}, vm).Render(context.Background(), &sb); err != nil {
		t.Fatalf("render DetailPage: %v", err)
	}
	return sb.String()
}

func TestMeasuredFlightsSectionStatesSSR(t *testing.T) {
	baseVM := DetailViewModel{
		ID:          "2",
		Name:        "Stormwind, Elwynn",
		DisplayName: "Stormwind, Elwynn",
		TargetBuild: "1.60.1.71619",
		Fields: []FieldVM{
			{Property: "node_name", Label: "Name", ValueText: "Stormwind, Elwynn", Status: "present", ProvRow: fieldRow("taxi_node", "2", "node_name", `"Stormwind, Elwynn"`, "client:TaxiNodes.Name_lang")},
		},
	}

	// 1. Populated measured legs.
	legVM := baseVM
	legVM.MeasuredFlights = MeasuredFlightsVM{
		Available:         true,
		Layer:             "world:inflight",
		SourceURL:         "https://github.com/LudiusMaximus/InFlight",
		License:           "MIT",
		SourceCommitShort: "38c6a71",
		Legs: []MeasuredFlightRowVM{
			{ToNode: "4", ToName: "Sentinel Hill, Westfall", Href: "/travel/nodes/4", LinkText: "[Sentinel Hill, Westfall]", Duration: "1m 18s", Seconds: "78", Layer: "world:inflight"},
		},
	}
	doc := semtest.ParseHTML(t, renderDetailVMHTML(t, legVM))
	sec := doc.Find("section#measured-flights")
	if sec.Length() != 1 || strings.TrimSpace(sec.Find("h2").Text()) != "Measured flight times" {
		t.Fatalf("measured-flights section/h2 missing: %s", doc.Find("main").Text()[:200])
	}
	rows := sec.Find("tr.measured-flight-row")
	if rows.Length() != 1 || rows.First().AttrOr("data-to-node", "") != "4" || rows.First().AttrOr("data-seconds", "") != "78" {
		t.Errorf("measured rows wrong: %d", rows.Length())
	}
	a := sec.Find(`a.measured-flight-link[href="/travel/nodes/4"]`)
	if a.Length() != 1 || a.Text() != "[Sentinel Hill, Westfall]" {
		t.Errorf("destination link wrong: %v", a.Length())
	}
	ext := sec.Find(`a[href="https://github.com/LudiusMaximus/InFlight"]`)
	if ext.Length() != 1 || !strings.Contains(ext.AttrOr("rel", ""), "noopener") {
		t.Errorf("InFlight source link/rel missing: %d", ext.Length())
	}
	for _, sub := range []string{"world:inflight", "InFlight", "MIT", "38c6a71", "not client DB2 timers", "unrecorded legs show no time rather than an estimate"} {
		if !strings.Contains(sec.Text(), sub) {
			t.Errorf("section text missing %q: %s", sub, sec.Text())
		}
	}
	assertTravelHeadingOrder(t, doc)

	// 2. Honest zero-measurement state (empty != missing).
	emptyVM := baseVM
	emptyVM.MeasuredFlights = MeasuredFlightsVM{Available: true, Layer: "world:inflight", License: "MIT", SourceCommitShort: "38c6a71"}
	docE := semtest.ParseHTML(t, renderDetailVMHTML(t, emptyVM))
	secE := docE.Find("section#measured-flights")
	if !strings.Contains(secE.Text(), "No measured flight times held for departures from this node") {
		t.Errorf("zero-leg note missing: %s", secE.Text())
	}
	if secE.Find("table").Length() != 0 {
		t.Error("zero-leg state rendered an empty table")
	}
	if strings.Contains(strings.ToLower(secE.Text()), "no routes exist") {
		t.Error("zero-leg state claimed no routes exist")
	}

	// 3. Unavailable table/data state.
	unavailVM := baseVM
	unavailVM.MeasuredFlights = MeasuredFlightsVM{Available: false}
	docU := semtest.ParseHTML(t, renderDetailVMHTML(t, unavailVM))
	secU := docU.Find("section#measured-flights")
	if !strings.Contains(secU.Text(), "Measured flight times data not loaded") {
		t.Errorf("unavailable note missing: %s", secU.Text())
	}
	if secU.Find("table").Length() != 0 {
		t.Error("unavailable state rendered a table")
	}
}

func TestMeasuredFlightsHandlerWithoutPoolRendersUnavailable(t *testing.T) {
	s := sampleStub()
	rec := doDetail(t, "/travel/nodes/2", s)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	sec := doc.Find("section#measured-flights")
	if sec.Length() != 1 || !strings.Contains(sec.Text(), "Measured flight times data not loaded") {
		t.Errorf("pool-less handler section = %q", sec.Text())
	}
	if got := doc.Find("tr.outgoing-row").Length(); got != 2 {
		t.Errorf("existing outgoing topology changed: rows = %d, want 2", got)
	}
}

func TestMeasuredFlightsLivePG(t *testing.T) {
	rawDSN := os.Getenv("NOTTHOTT_DSN")
	if rawDSN == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG measured flight times HTML test")
	}
	roDSN, err := gatekit.BuildReadOnlyServerDSN(rawDSN)
	if err != nil {
		t.Fatalf("read-only DSN: %v", err)
	}
	pool, err := platform.OpenPool(context.Background(), roDSN)
	if err != nil {
		t.Fatalf("open read-only pool: %v", err)
	}
	defer pool.Close()

	router := platform.NewRouter(pool, Routes(), apiv1.Routes())
	get := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Code, rec.Body.String()
	}

	code, body := get("/travel/nodes/2")
	if code != http.StatusOK {
		t.Fatalf("/travel/nodes/2 status = %d, want 200", code)
	}
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find("section#measured-flights")
	if sec.Length() != 1 || strings.TrimSpace(sec.Find("h2").Text()) != "Measured flight times" {
		t.Fatalf("missing Measured flight times section on /travel/nodes/2")
	}
	assertTravelHeadingOrder(t, doc)

	apiCode, apiBody := get("/api/v1/travel/flights?from=2&limit=200")
	if apiCode != http.StatusOK {
		t.Fatalf("flight API status = %d", apiCode)
	}
	var payload struct {
		Available bool `json:"available"`
		Count     int  `json:"count"`
		Legs      []struct {
			ToNode        int    `json:"to_node"`
			Seconds       int    `json:"seconds"`
			DurationLabel string `json:"duration_label"`
		} `json:"legs"`
	}
	if err := json.Unmarshal([]byte(apiBody), &payload); err != nil {
		t.Fatalf("decode API response: %v", err)
	}
	if !payload.Available || payload.Count == 0 {
		t.Fatalf("API flight data unavailable: %+v", payload)
	}
	if got := sec.Find("tr.measured-flight-row").Length(); got != payload.Count {
		t.Fatalf("HTML measured rows = %d, want API count %d", got, payload.Count)
	}

	type legKey struct {
		to   string
		secs string
	}
	seen := map[legKey]bool{}
	sec.Find("tr.measured-flight-row").Each(func(_ int, tr *goquery.Selection) {
		to := tr.AttrOr("data-to-node", "")
		secs := tr.AttrOr("data-seconds", "")
		seen[legKey{to: to, secs: secs}] = true
		link := tr.Find("a.measured-flight-link")
		if href := link.AttrOr("href", ""); href != "/travel/nodes/"+to {
			t.Errorf("row to=%s href = %q", to, href)
		} else if c, _ := get(href); c != http.StatusOK {
			t.Errorf("destination link %s returned %d, want 200", href, c)
		}
		if txt := link.Text(); !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
			t.Errorf("link text %q lacks house brackets", txt)
		}
	})
	matched := 0
	for _, l := range payload.Legs {
		k := legKey{to: strconv.Itoa(l.ToNode), secs: strconv.Itoa(l.Seconds)}
		if !seen[k] {
			t.Errorf("API leg %d -> %ds missing from HTML rows", l.ToNode, l.Seconds)
			continue
		}
		matched++
		row := sec.Find(fmt.Sprintf(`tr.measured-flight-row[data-to-node="%s"]`, k.to)).First()
		if !strings.Contains(row.Text(), l.DurationLabel) {
			t.Errorf("row to=%s missing duration label %q: %s", k.to, l.DurationLabel, row.Text())
		}
	}
	if matched < 10 {
		t.Errorf("cross-checked legs = %d, want >=10", matched)
	}

	shRow := sec.Find(`tr.measured-flight-row[data-to-node="4"]`)
	if shRow.Length() != 1 || shRow.AttrOr("data-seconds", "") != "78" || !strings.Contains(shRow.Text(), "1m 18s") || shRow.Find(`a[href="/travel/nodes/4"]`).Length() != 1 {
		t.Errorf("Stormwind -> Sentinel Hill 1m 18s row/link mismatch: %s", shRow.Text())
	}
	for _, sub := range []string{"world:inflight", "InFlight", "MIT", "38c6a71", "not client DB2 timers", "unrecorded legs show no time rather than an estimate"} {
		if !strings.Contains(sec.Text(), sub) {
			t.Errorf("live section attribution missing %q", sub)
		}
	}
	if sec.Find(`a[href="https://github.com/LudiusMaximus/InFlight"]`).Length() != 1 {
		t.Error("live section missing InFlight GitHub source link")
	}

	// Find a real taxi_node with zero measured outgoing legs and verify honest note.
	var zeroID string
	err = pool.QueryRow(context.Background(), `
SELECT n.entity_id
  FROM public.v_field_provenance n
 WHERE n.kind = 'taxi_node' AND n.property = 'node_name'
   AND NOT EXISTS (SELECT 1 FROM public.flight_durations f WHERE f.from_node = n.entity_id::int)
 ORDER BY n.entity_id::int
 LIMIT 1`).Scan(&zeroID)
	if err != nil {
		t.Fatalf("query zero-measurement taxi node: %v", err)
	}
	zCode, zBody := get("/travel/nodes/" + zeroID)
	if zCode != http.StatusOK {
		t.Fatalf("zero-measurement node %s status = %d, want 200", zeroID, zCode)
	}
	zSec := semtest.ParseHTML(t, zBody).Find("section#measured-flights")
	if !strings.Contains(zSec.Text(), "No measured flight times held for departures from this node") {
		t.Errorf("node %s zero-measurement note missing: %s", zeroID, zSec.Text())
	}
	if strings.Contains(strings.ToLower(zSec.Text()), "no routes exist") {
		t.Errorf("node %s zero-measurement section claimed no routes exist", zeroID)
	}
	t.Logf("live cross-check: %d/%d legs matched API on /travel/nodes/2; zero-leg node %s verified", matched, payload.Count, zeroID)
}
