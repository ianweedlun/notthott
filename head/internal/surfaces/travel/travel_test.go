package travel

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type stubQuerier struct {
	meta     oracle2.BuildMeta
	nodes    []NodeRecord
	paths    []PathRecord
	metaErr  error
	nodesErr error
	nodeErr  error
	pathsErr error
}

func (s *stubQuerier) BuildMeta(context.Context) (oracle2.BuildMeta, error) {
	if s.metaErr != nil {
		return oracle2.BuildMeta{}, s.metaErr
	}
	return s.meta, nil
}

func (s *stubQuerier) Nodes(context.Context) ([]NodeRecord, error) {
	if s.nodesErr != nil {
		return nil, s.nodesErr
	}
	return s.nodes, nil
}

func (s *stubQuerier) Node(_ context.Context, id string) (*NodeRecord, error) {
	if s.nodeErr != nil {
		return nil, s.nodeErr
	}
	for i := range s.nodes {
		if s.nodes[i].ID == id {
			n := s.nodes[i]
			return &n, nil
		}
	}
	return nil, nil
}

func (s *stubQuerier) Paths(context.Context) ([]PathRecord, error) {
	if s.pathsErr != nil {
		return nil, s.pathsErr
	}
	return s.paths, nil
}

func testMeta() oracle2.BuildMeta {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 868731}
}

func fieldRow(kind, id, prop, valueJSON, src string) oracle2.FieldRow {
	return oracle2.FieldRow{
		Kind:           kind,
		EntityID:       id,
		Property:       prop,
		ValueJSON:      valueJSON,
		Rank:           "normal",
		Layer:          "client",
		Source:         src,
		TargetBuild:    "1.60.1.71619",
		StatementCount: 1,
	}
}

func mkNode(id int64, name string, cont int64, x, y float64) NodeRecord {
	ids := strconv.FormatInt(id, 10)
	cid := fmt.Sprintf("%d", cont)
	xs := strconv.FormatFloat(x, 'f', -1, 64)
	ys := strconv.FormatFloat(y, 'f', -1, 64)
	return NodeRecord{
		ID:           ids,
		Name:         name,
		ContinentID:  cont,
		HasContinent: true,
		X:            x,
		Y:            y,
		XText:        xs,
		YText:        ys,
		HasXY:        true,
		Fields: []oracle2.FieldRow{
			fieldRow("taxi_node", ids, "continent_id", cid, "client:TaxiNodes.ContinentID"),
			fieldRow("taxi_node", ids, "node_name", fmt.Sprintf("%q", name), "client:TaxiNodes.Name_lang"),
			fieldRow("taxi_node", ids, "x", xs, "client:TaxiNodes.Pos_0"),
			fieldRow("taxi_node", ids, "y", ys, "client:TaxiNodes.Pos_1"),
		},
	}
}

func mkPath(id, from, to, cost int64, pts []TaxiPoint, withPoints bool) PathRecord {
	idS := strconv.Itoa(int(id))
	p := PathRecord{
		ID:        idS,
		FromNode:  from,
		ToNode:    to,
		Cost:      cost,
		CostSet:   true,
		Points:    pts,
		HasPoints: withPoints,
		Fields: []oracle2.FieldRow{
			fieldRow("taxi_path", idS, "cost", fmt.Sprintf("%d", cost), "client:TaxiPath.Cost"),
			fieldRow("taxi_path", idS, "from_node", fmt.Sprintf("%d", from), "client:TaxiPath.FromTaxiNode"),
			fieldRow("taxi_path", idS, "to_node", fmt.Sprintf("%d", to), "client:TaxiPath.ToTaxiNode"),
		},
	}
	return p
}

func sampleStub() *stubQuerier {
	s := &stubQuerier{meta: testMeta()}
	// 55 nodes across continents 0, 1, 30, 2991 (so page 1 has 50, page 2 has 5).
	for i := 1; i <= 55; i++ {
		cont := int64(0)
		switch {
		case i > 52:
			cont = 30
		case i > 48:
			cont = 1
		}
		name := fmt.Sprintf("Flight Point %d", i)
		if i == 1 {
			name = "Northshire Abbey"
		}
		if i == 59 {
			name = "Dun Baldar, Alterac Valley"
		}
		s.nodes = append(s.nodes, mkNode(int64(i), name, cont, float64(-9000+i*100), float64(i*25)))
	}
	// Node 3361 on continent 2991.
	s.nodes = append(s.nodes, mkNode(3361, "Quest Path Zephras", 2991, 1000, 2000))

	// Paths: node 1 -> 2 (110 copper), 1 -> 3 (0 copper, missing points),
	// 4 -> 1 (1030 copper), 0 -> 2 (0 copper, unassigned from sentinel).
	s.paths = append(s.paths,
		mkPath(6, 1, 2, 110, []TaxiPoint{{X: -8900, Y: 25}, {X: -8700, Y: 80}, {X: -8800, Y: 50}}, true),
		mkPath(7, 1, 3, 0, nil, false),
		mkPath(8, 4, 1, 1030, []TaxiPoint{{X: -8600, Y: 100}, {X: -8800, Y: 50}, {X: -8700, Y: 25}}, true),
		mkPath(9, 0, 2, 0, nil, false),
		// Parallel paths 2 -> 5 (duplicate destination pair).
		mkPath(10, 2, 5, 210, []TaxiPoint{{X: -8800, Y: 50}, {X: -8600, Y: 125}}, true),
		mkPath(11, 2, 5, 210, []TaxiPoint{{X: -8800, Y: 50}, {X: -8600, Y: 125}}, true),
		// Degenerate identical-point geometry on node 6.
		mkPath(12, 6, 7, 5, []TaxiPoint{{X: 500, Y: 500}, {X: 500, Y: 500}}, true),
	)
	return s
}

func doBrowse(t *testing.T, target string, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if q != nil {
		req = req.WithContext(WithQuerier(req.Context(), q))
	}
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	return rec
}

func doDetail(t *testing.T, target string, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	router := chi.NewRouter()
	router.Get("/travel/nodes/{id}", handleDetail)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if q != nil {
		req = req.WithContext(WithQuerier(req.Context(), q))
	}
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

func TestRoutesExportsExpectedPatterns(t *testing.T) {
	routes := Routes()
	if len(routes) < 2 {
		t.Fatalf("len(Routes()) = %d, want at least 2", len(routes))
	}
	if routes[0].Method != http.MethodGet || routes[0].Pattern != "/travel" {
		t.Fatalf("routes[0] = %+v", routes[0])
	}
	if routes[1].Method != http.MethodGet || routes[1].Pattern != "/travel/nodes/{id}" {
		t.Fatalf("routes[1] = %+v", routes[1])
	}
}

func TestNilPoolReturns503(t *testing.T) {
	recB := doBrowse(t, "/travel", nil)
	if recB.Code != http.StatusServiceUnavailable {
		t.Errorf("browse without pool = %d, want 503", recB.Code)
	}
	recD := doDetail(t, "/travel/nodes/1", nil)
	if recD.Code != http.StatusServiceUnavailable {
		t.Errorf("detail without pool = %d, want 503", recD.Code)
	}
}

func TestBrowseSummaryCountsAndPagination(t *testing.T) {
	s := sampleStub()
	rec := doBrowse(t, "/travel", s)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String()[:200])
	}
	body := rec.Body.String()
	if !strings.Contains(body, `<strong>56</strong> flight points · <strong>7</strong> flight routes — ticket prices shown in silver and gold.`) {
		t.Errorf("summary counts missing exact totals: %s", body[:400])
	}
	doc := semtest.ParseHTML(t, body)
	if got := doc.Find("tr.travel-row").Length(); got != 50 {
		t.Fatalf("page 1 rows = %d, want 50", got)
	}
	// All linked node names use [Name].
	doc.Find("tr.travel-row a.node-link").Each(func(_ int, sel *goquery.Selection) {
		txt := sel.Text()
		if !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
			t.Errorf("node link text %q lacks brackets", txt)
		}
	})
	// Last page link and page links all resolve 200 via handler.
	lastHref := ""
	doc.Find("nav.pager a").Each(func(_ int, sel *goquery.Selection) {
		href, _ := sel.Attr("href")
		r2 := doBrowse(t, href, s)
		if r2.Code != http.StatusOK {
			t.Errorf("pagination href %s returned %d", href, r2.Code)
		}
		if sel.HasClass("pager-last") {
			lastHref = href
		}
	})
	if lastHref != "/travel?page=2" {
		t.Errorf("lastHref = %q, want /travel?page=2", lastHref)
	}
	rec2 := doBrowse(t, lastHref, s)
	if rec2.Code != http.StatusOK {
		t.Fatalf("page 2 status = %d", rec2.Code)
	}
	if got := semtest.ParseHTML(t, rec2.Body.String()).Find("tr.travel-row").Length(); got != 6 {
		t.Fatalf("page 2 rows = %d, want 6", got)
	}
}

func TestBrowseFiltersAndEmptyState(t *testing.T) {
	s := sampleStub()
	// Case-insensitive substring q.
	rec := doBrowse(t, "/travel?q=northshire", s)
	doc := semtest.ParseHTML(t, rec.Body.String())
	if got := doc.Find("tr.travel-row").Length(); got != 1 {
		t.Fatalf("q=northshire rows = %d, want 1", got)
	}
	// Continent filter from real held values only (0, 1, 30, 2991 in select; never 999).
	recC := doBrowse(t, "/travel?continent=30", s)
	docC := semtest.ParseHTML(t, recC.Body.String())
	rows := docC.Find("tr.travel-row")
	if rows.Length() != 3 {
		t.Fatalf("continent=30 rows = %d, want 3", rows.Length())
	}
	opts := map[string]bool{}
	docC.Find("form.bfilters select[name=continent] option").Each(func(_ int, sel *goquery.Selection) {
		v, _ := sel.Attr("value")
		opts[v] = true
	})
	for _, want := range []string{"", "0", "1", "30", "2991"} {
		if !opts[want] {
			t.Errorf("missing continent option %q (got %v)", want, opts)
		}
	}
	if opts["99"] {
		t.Error("unexpected empty-facet option 99")
	}

	// Combined filter and pagination param preservation.
	recComb := doBrowse(t, "/travel?q=flight&continent=0", s)
	if recComb.Code != http.StatusOK {
		t.Fatalf("combined status = %d", recComb.Code)
	}

	// Nonexistent q -> 200, honest 0 results, no node links.
	recEmpty := doBrowse(t, "/travel?q=zzzznotanode", s)
	if recEmpty.Code != http.StatusOK {
		t.Fatalf("empty q status = %d, want 200", recEmpty.Code)
	}
	docE := semtest.ParseHTML(t, recEmpty.Body.String())
	if got := docE.Find("tr.travel-row a.node-link").Length(); got != 0 {
		t.Fatalf("empty q emitted %d node links", got)
	}
	if !strings.Contains(visibleMainText(t, recEmpty.Body.String()), "0 results matching these filters") {
		t.Errorf("empty q missing honest 0-results copy")
	}
	// Every link on empty page returns non-404 or is /travel / /.
	docE.Find("main a[href]").Each(func(_ int, sel *goquery.Selection) {
		href, _ := sel.Attr("href")
		if href == "/travel" || strings.HasPrefix(href, "/travel?") || href == "/" || href == "/travel/map" {
			return
		}
		t.Errorf("unexpected link on empty page: %s", href)
	})
}

func TestBrowsePageValidationAndOverflow(t *testing.T) {
	s := sampleStub()
	for _, bad := range []string{"/travel?page=abc", "/travel?page=0", "/travel?page=-1", "/travel?continent=abc"} {
		if code := doBrowse(t, bad, s).Code; code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", bad, code)
		}
	}
	for _, oor := range []string{"/travel?page=999", "/travel?page=9223372036854775807"} {
		rec := doBrowse(t, oor, s)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", oor, rec.Code)
		}
		// Last-valid-page link on OutOfRangePage must resolve 200.
		doc := semtest.ParseHTML(t, rec.Body.String())
		doc.Find("main a.link-primary[href]").Each(func(_ int, sel *goquery.Selection) {
			href, _ := sel.Attr("href")
			if c := doBrowse(t, href, s).Code; c != http.StatusOK {
				t.Errorf("out-of-range recovery href %s status = %d", href, c)
			}
		})
	}
	// Direct PageOffsetOverflows helper sanity.
	if !platformPageOffsetOverflows(math.MaxInt, defaultPageSize) {
		t.Fatal("expected math.MaxInt page to overflow offset")
	}
}

func platformPageOffsetOverflows(page, size int) bool {
	return (page - 1) > math.MaxInt/size
}

func TestDetailStatusCodes(t *testing.T) {
	s := sampleStub()
	for _, bad := range []string{"/travel/nodes/abc", "/travel/nodes/1.5", "/travel/nodes/%20"} {
		if code := doDetail(t, bad, s).Code; code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", bad, code)
		}
	}
	for _, miss := range []string{"/travel/nodes/999999", "/travel/nodes/0"} {
		rec := doDetail(t, miss, s)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", miss, rec.Code)
		}
		// All links on 404 page still resolve 200.
		doc := semtest.ParseHTML(t, rec.Body.String())
		doc.Find("main a[href]").Each(func(_ int, sel *goquery.Selection) {
			href, _ := sel.Attr("href")
			if href == "/" || href == "/travel" {
				return
			}
			if strings.HasPrefix(href, "/travel/nodes/") && doDetail(t, href, s).Code != http.StatusOK {
				t.Errorf("404 page dead link %s", href)
			}
		})
	}
}

func TestDetailContentRoutesAndUnassignedZero(t *testing.T) {
	s := sampleStub()
	// Node 2 has outgoing 2->5 twice (parallel paths) and incoming from 1 and from 0.
	rec := doDetail(t, "/travel/nodes/2", s)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	if h1 := strings.TrimSpace(doc.Find("h1").Text()); h1 != "Flight Point 2" {
		t.Errorf("h1 = %q", h1)
	}
	if got := doc.Find("tr.outgoing-row").Length(); got != 2 {
		t.Errorf("outgoing rows = %d, want 2 (parallel paths counted separately)", got)
	}
	if got := doc.Find("tr.incoming-row").Length(); got != 2 {
		t.Errorf("incoming rows = %d, want 2 (1->2 and 0->2)", got)
	}
	// Unassigned from_node 0 must render plain text, never a link to /travel/nodes/0.
	if strings.Contains(body, `href="/travel/nodes/0"`) {
		t.Fatal("dead link to /travel/nodes/0 emitted")
	}
	// Exact copper values present in text; cost 0 renders plainly.
	if !strings.Contains(body, "210 copper") || !strings.Contains(body, "0 copper") {
		t.Error("expected cost text missing")
	}
	// Every /travel/nodes/{id} link resolves 200.
	doc.Find(`a[href^="/travel/nodes/"]`).Each(func(_ int, sel *goquery.Selection) {
		href, _ := sel.Attr("href")
		txt := sel.Text()
		if !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") {
			t.Errorf("linked name %q lacks brackets", txt)
		}
		if c := doDetail(t, href, s).Code; c != http.StatusOK {
			t.Errorf("route link %s status = %d", href, c)
		}
	})

	// Node 1: 2 outgoing (1->2 cost 110, 1->3 cost 0), 1 incoming (4->1 cost 1030).
	rec1 := doDetail(t, "/travel/nodes/1", s)
	doc1 := semtest.ParseHTML(t, rec1.Body.String())
	if got := doc1.Find("tr.outgoing-row").Length(); got != 2 {
		t.Errorf("node 1 outgoing rows = %d, want 2", got)
	}
	if got := doc1.Find("tr.incoming-row").Length(); got != 1 {
		t.Errorf("node 1 incoming rows = %d, want 1", got)
	}
	costs := map[string]string{}
	doc1.Find("tr.outgoing-row").Each(func(_ int, sel *goquery.Selection) {
		tid, _ := sel.Attr("data-to-node")
		c, _ := sel.Attr("data-cost-copper")
		costs[tid] = c
	})
	if costs["2"] != "110" || costs["3"] != "0" {
		t.Errorf("outgoing cost-copper attrs = %v, want 2:110 3:0", costs)
	}
}

func TestSVGProjectionAndDegeneratePoints(t *testing.T) {
	s := sampleStub()
	rec1 := doDetail(t, "/travel/nodes/1", s)
	doc1 := semtest.ParseHTML(t, rec1.Body.String())
	svg := doc1.Find("svg[role=img]")
	if svg.Length() != 1 {
		t.Fatalf("svg[role=img] count = %d, want 1", svg.Length())
	}
	if _, ok := svg.Attr("viewBox"); !ok {
		t.Fatal("missing viewBox")
	}
	if svg.Find("title").Length() != 1 || svg.Find("desc").Length() != 1 {
		t.Fatal("missing svg title or desc")
	}
	// Node 1 has only 1 path with points (1->2); 1->3 has nil points.
	if got := svg.Find("polyline").Length(); got != 1 {
		t.Fatalf("polyline count = %d, want 1", got)
	}
	checkPolygonsInBounds(t, doc1)

	// Identical-point path on node 6 must not divide by zero or emit NaN/Inf.
	rec6 := doDetail(t, "/travel/nodes/6", s)
	doc6 := semtest.ParseHTML(t, rec6.Body.String())
	if strings.Contains(doc6.Find("svg").Text(), "NaN") || strings.Contains(rec6.Body.String(), "points=\"NaN") {
		t.Fatal("NaN in SVG")
	}
	checkPolygonsInBounds(t, doc6)

	// Node 3 has no outgoing paths at all -> honest empty plot message.
	rec3 := doDetail(t, "/travel/nodes/3", s)
	doc3 := semtest.ParseHTML(t, rec3.Body.String())
	if doc3.Find("svg[role=img]").Length() != 0 {
		t.Error("unexpected SVG on node with no outgoing waypoints")
	}
	if doc3.Find(".empty-plot").Length() != 1 {
		t.Error("missing honest empty plot state")
	}
}

func checkPolygonsInBounds(t *testing.T, doc *goquery.Document) {
	t.Helper()
	doc.Find("svg[role=img] polyline").Each(func(_ int, sel *goquery.Selection) {
		p, _ := sel.Attr("points")
		if strings.Contains(p, "NaN") || strings.Contains(p, "Inf") || strings.TrimSpace(p) == "" {
			t.Fatalf("bad polyline points %q", p)
		}
		for _, pair := range strings.Fields(p) {
			parts := strings.Split(pair, ",")
			if len(parts) != 2 {
				t.Fatalf("malformed coord %q", pair)
			}
			x, errX := strconv.ParseFloat(parts[0], 64)
			y, errY := strconv.ParseFloat(parts[1], 64)
			if errX != nil || errY != nil || x < -0.01 || x > svgViewWidth+0.01 || y < -0.01 || y > svgViewHeight+0.01 {
				t.Fatalf("coord out of viewBox: %q", pair)
			}
		}
	})
}

func TestProvenanceDrawersClosedAndNoJargonOutsideDetails(t *testing.T) {
	s := sampleStub()
	pages := []string{}
	recB := doBrowse(t, "/travel", s)
	pages = append(pages, recB.Body.String())
	for _, u := range []string{"/travel/nodes/1", "/travel/nodes/2", "/travel/nodes/3"} {
		pages = append(pages, doDetail(t, u, s).Body.String())
	}
	jargon := []string{"statement model", "held layer", "v_field_provenance", "winning statement", "Provenance-first", "tweaks-forever"}
	for i, body := range pages {
		if strings.Contains(body, "text-[11px]") {
			t.Errorf("page %d contains forbidden text-[11px]", i)
		}
		visible := strings.ToLower(visibleMainText(t, body))
		for _, j := range jargon {
			if strings.Contains(visible, strings.ToLower(j)) {
				t.Errorf("page %d jargon %q outside details", i, j)
			}
		}
		doc := semtest.ParseHTML(t, body)
		drawers := doc.Find("details.prov-drawer")
		if drawers.Length() == 0 {
			t.Fatalf("page %d has no details.prov-drawer", i)
		}
		drawers.Each(func(_ int, sel *goquery.Selection) {
			if _, ok := sel.Attr("open"); ok {
				t.Errorf("page %d prov-drawer has open attr", i)
			}
		})
		firstTxt := drawers.First().Text()
		for _, sub := range []string{"layer", "build", "source", "client", "1.60.1.71619"} {
			if !strings.Contains(firstTxt, sub) {
				t.Errorf("page %d first prov-drawer missing %q (text=%s)", i, sub, firstTxt)
			}
		}
	}
}

func TestFormatCostAndContinentFallback(t *testing.T) {
	if got := formatCost(0); got != "0 copper" {
		t.Errorf("formatCost(0) = %q", got)
	}
	if got := formatCost(42); got != "42 copper" {
		t.Errorf("formatCost(42) = %q", got)
	}
	if got := formatCost(1234); got != "12 silver 34 copper (1234 copper)" {
		t.Errorf("formatCost(1234) = %q", got)
	}
	if got := continentDisplayName(12345); got != "Continent ID 12345" {
		t.Errorf("continentDisplayName(12345) = %q", got)
	}
}

func TestBrowseDensityWithinHouseNorm(t *testing.T) {
	s := sampleStub()
	for i := 56; i <= 101; i++ {
		s.nodes = append(s.nodes, mkNode(int64(i), fmt.Sprintf("The Long Flight Point Name %d", i), 1, 0, 0))
	}
	rec := doBrowse(t, "/travel", s)
	m := semtest.MeasureHTML(rec.Body.String())
	if m.Reading > 800 {
		t.Errorf("browse Method M reading = %d, exceeds 800", m.Reading)
	}
}

func TestQuerierErrorsReturn500(t *testing.T) {
	s := sampleStub()
	s.nodesErr = errors.New("boom")
	if c := doBrowse(t, "/travel", s).Code; c != http.StatusInternalServerError {
		t.Errorf("nodesErr browse status = %d, want 500", c)
	}
}

func TestFormatCopperRange(t *testing.T) {
	cases := []struct {
		min, max int64
		want     string
	}{
		{0, 0, "0c"},
		{0, 50, "0c–50c"},
		{50, 50, "50c"},
		{50, 830, "50c–8s 30c"},
		{830, 830, "8s 30c"},
		{110, 630, "1s 10c–6s 30c"},
		{110, 1020, "1s 10c–10s 20c"},
		{205, 205, "2s 5c"},
		{10000, 10000, "1g"},
		{10050, 10050, "1g 50c"},
		{10100, 10100, "1g 1s"},
		{10000, 12345, "1g–1g 23s 45c"},
		{830, 50, "50c–8s 30c"},
	}
	for _, tc := range cases {
		if got := fmtCopperRange(tc.min, tc.max); got != tc.want {
			t.Errorf("fmtCopperRange(%d,%d) = %q, want %q", tc.min, tc.max, got, tc.want)
		}
	}
}

func TestBrowseFareCellsReadableAndHeadersClean(t *testing.T) {
	s := sampleStub()
	rec := doBrowse(t, "/travel", s)
	doc := semtest.ParseHTML(t, rec.Body.String())
	headers := []string{}
	doc.Find("table.travel-table thead th").Each(func(_ int, sel *goquery.Selection) {
		headers = append(headers, strings.TrimSpace(sel.Text()))
	})
	wantHeaders := []string{"Flight point", "Continent", "Outbound", "Inbound", "Ticket price"}
	if strings.Join(headers, "|") != strings.Join(wantHeaders, "|") {
		t.Errorf("travel headers = %v, want %v", headers, wantHeaders)
	}
	// Node 1 has outgoing 1->2 (110 copper) and 1->3 (0 copper): 0c–1s 10c.
	row1 := doc.Find(`tr.travel-row[data-node-id="1"]`)
	if got := strings.TrimSpace(row1.Find("span.cost-range").Text()); got != "0c–1s 10c" {
		t.Errorf("node 1 cost cell = %q, want 0c–1s 10c", got)
	}
	// Node 4 has one outgoing fare (1030 copper = 10s 30c).
	row4 := doc.Find(`tr.travel-row[data-node-id="4"]`)
	if got := strings.TrimSpace(row4.Find("span.cost-range").Text()); got != "10s 30c" {
		t.Errorf("node 4 cost cell = %q, want 10s 30c", got)
	}
	// Every row keeps its 5 columns.
	doc.Find("tr.travel-row").Each(func(_ int, sel *goquery.Selection) {
		if got := sel.Find("td").Length(); got != 5 {
			t.Errorf("row td count = %d, want 5", got)
		}
	})
	if got := strings.Count(visibleMainText(t, rec.Body.String()), "Min–max copper"); got != 0 {
		t.Errorf("Min–max copper visible outside details = %d, want 0", got)
	}
	if got := strings.Count(visibleMainText(t, rec.Body.String()), "outgoing fare in copper"); got != 0 {
		t.Errorf("old copper explanation visible outside details = %d, want 0", got)
	}
}

func TestBrowsePlaceholderNodeLabels(t *testing.T) {
	s := sampleStub()
	s.nodes = append(s.nodes,
		mkNode(424, "Generic, World target for Zeppelin Paths", 0, 0, 0),
		mkNode(436, "Generic, World target", 0, 0, 0),
	)
	rec := doBrowse(t, "/travel?q=generic", s)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	vis := visibleMainText(t, rec.Body.String())
	if strings.Contains(vis, "Generic, World target") {
		t.Errorf("raw placeholder name visible outside details: %q", vis)
	}
	for _, want := range []string{"[Zeppelin waypoint (generic)]", "[World target waypoint (generic)]"} {
		if !strings.Contains(vis, want) {
			t.Errorf("clean placeholder label %q missing from visible text", want)
		}
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if doc.Find(`tr.travel-row[data-node-id="424"] a.node-link[href="/travel/nodes/424"]`).Length() != 1 {
		t.Error("placeholder node 424 link href changed")
	}
	if doc.Find(`tr.travel-row[data-node-id="436"] a.node-link[href="/travel/nodes/436"]`).Length() != 1 {
		t.Error("placeholder node 436 link href changed")
	}
	drawer := doc.Find("details.prov-drawer").Text()
	for _, raw := range []string{"Generic, World target for Zeppelin Paths", "Generic, World target"} {
		if !strings.Contains(drawer, raw) {
			t.Errorf("provenance drawer missing raw placeholder string %q", raw)
		}
	}
	if got := strings.TrimSpace(doc.Find("tr.travel-row[data-node-id='424'] a.node-link").Text()); got != "[Zeppelin waypoint (generic)]" {
		t.Errorf("node 424 link text = %q", got)
	}
	// Detail page uses the same clean label and keeps the raw name in the drawer.
	drec := doDetail(t, "/travel/nodes/424", s)
	ddoc := semtest.ParseHTML(t, drec.Body.String())
	if h1 := strings.TrimSpace(ddoc.Find("h1").Text()); h1 != "Zeppelin waypoint (generic)" {
		t.Errorf("node 424 h1 = %q, want Zeppelin waypoint (generic)", h1)
	}
}

func TestBuildFlightPickerVM(t *testing.T) {
	nodes := []NodeRecord{
		{ID: "4", Name: "Sentinel Hill, Westfall"},
		{ID: "2", Name: "Stormwind, Elwynn"},
		{ID: "19", Name: "Booty Bay, Stranglethorn"},
		{ID: "20", Name: "Booty Bay, Stranglethorn"},
		{ID: "24", Name: "Generic, World target for Zeppelin Paths"},
	}
	vm := buildFlightPickerVM(nodes, "", "")
	if vm.Active || vm.Status != "" {
		t.Errorf("empty picker active=%v status=%q, want false/empty", vm.Active, vm.Status)
	}
	if len(vm.Options) != 5 {
		t.Fatalf("options len = %d, want 5", len(vm.Options))
	}
	// Options sort by numeric node ID.
	wantValues := []string{"2", "4", "19", "20", "24"}
	for i, want := range wantValues {
		if vm.Options[i].Value != want {
			t.Errorf("option %d value = %q, want %q", i, vm.Options[i].Value, want)
		}
	}
	if vm.Options[0].Label != "Stormwind, Elwynn" {
		t.Errorf("option 0 label = %q", vm.Options[0].Label)
	}
	if vm.Options[2].Label != "Booty Bay, Stranglethorn (#19)" || vm.Options[3].Label != "Booty Bay, Stranglethorn (#20)" {
		t.Errorf("duplicate names not disambiguated: %q / %q", vm.Options[2].Label, vm.Options[3].Label)
	}
	if vm.Options[4].Label != "Zeppelin waypoint (generic)" {
		t.Errorf("placeholder option label = %q", vm.Options[4].Label)
	}

	one := buildFlightPickerVM(nodes, "2", "")
	if !one.Active || one.Status != flightPickerStatusChooseBoth || one.FromLabel != "Stormwind, Elwynn" {
		t.Errorf("one-sided picker = %+v", one)
	}
	both := buildFlightPickerVM(nodes, "2", "4")
	if both.Status != flightPickerStatusQuery || both.FromLabel != "Stormwind, Elwynn" || both.ToLabel != "Sentinel Hill, Westfall" {
		t.Errorf("both-sided picker = %+v", both)
	}
	unknown := buildFlightPickerVM(nodes, "999", "4")
	if unknown.Status != flightPickerStatusQuery || unknown.FromLabel != "" {
		t.Errorf("unknown endpoint picker = %+v", unknown)
	}
}

type flightLookupStub struct {
	*stubQuerier
	res       FlightDurationLookupResult
	err       error
	gotFrom   int
	gotTo     int
	callCount int
}

func (s *flightLookupStub) DirectFlightDuration(_ context.Context, from, to int) (FlightDurationLookupResult, error) {
	s.callCount++
	s.gotFrom, s.gotTo = from, to
	return s.res, s.err
}

func TestApplyFlightDurationLookup(t *testing.T) {
	nodes := []NodeRecord{
		{ID: "2", Name: "Stormwind, Elwynn"},
		{ID: "4", Name: "Sentinel Hill, Westfall"},
	}
	base := buildFlightPickerVM(nodes, "2", "4")

	stub := &flightLookupStub{
		stubQuerier: sampleStub(),
		res:         FlightDurationLookupResult{Available: true, Found: true, Seconds: 78},
	}
	got := applyFlightDurationLookup(context.Background(), stub, base, nodes)
	if got.Status != flightPickerStatusOK || got.Duration != "1m 18s" || got.Seconds != "78" {
		t.Errorf("found lookup = %+v", got)
	}
	if stub.gotFrom != 2 || stub.gotTo != 4 || stub.callCount != 1 {
		t.Errorf("lookup args from=%d to=%d calls=%d", stub.gotFrom, stub.gotTo, stub.callCount)
	}
	if got.FromName != "Stormwind, Elwynn" || got.ToName != "Sentinel Hill, Westfall" {
		t.Errorf("lookup names = %q / %q", got.FromName, got.ToName)
	}

	none := &flightLookupStub{stubQuerier: sampleStub(), res: FlightDurationLookupResult{Available: true, Found: false}}
	if got := applyFlightDurationLookup(context.Background(), none, base, nodes); got.Status != flightPickerStatusNone {
		t.Errorf("no-route status = %q, want none", got.Status)
	}

	unavail := &flightLookupStub{stubQuerier: sampleStub(), res: FlightDurationLookupResult{Available: false}}
	if got := applyFlightDurationLookup(context.Background(), unavail, base, nodes); got.Status != flightPickerStatusUnavailable {
		t.Errorf("unavailable status = %q, want unavailable", got.Status)
	}

	// A stub without the optional interface is honestly unavailable, never a panic.
	if got := applyFlightDurationLookup(context.Background(), sampleStub(), base, nodes); got.Status != flightPickerStatusUnavailable {
		t.Errorf("no-lookup status = %q, want unavailable", got.Status)
	}

	// Choose-both never queries the sidecar.
	one := buildFlightPickerVM(nodes, "2", "")
	if got := applyFlightDurationLookup(context.Background(), &flightLookupStub{stubQuerier: sampleStub()}, one, nodes); got.Status != flightPickerStatusChooseBoth {
		t.Errorf("choose-both status = %q", got.Status)
	}
}

func TestFlightDurationPickerTemplate(t *testing.T) {
	renderPicker := func(vm FlightPickerVM) string {
		var sb strings.Builder
		if err := flightDurationPicker(vm).Render(context.Background(), &sb); err != nil {
			t.Fatalf("render flightDurationPicker: %v", err)
		}
		return sb.String()
	}

	okVM := FlightPickerVM{
		Options: []SelectOption{
			{Value: "2", Label: "Stormwind, Elwynn"},
			{Value: "4", Label: "Sentinel Hill, Westfall"},
		},
		From:      "2",
		To:        "4",
		FromLabel: "Stormwind, Elwynn",
		ToLabel:   "Sentinel Hill, Westfall",
		FromKnown: true,
		ToKnown:   true,
		Active:    true,
		Status:    flightPickerStatusOK,
		Duration:  "1m 18s",
		Seconds:   "78",
		FromName:  "Stormwind, Elwynn",
		ToName:    "Sentinel Hill, Westfall",
	}
	html := renderPicker(okVM)
	doc := semtest.ParseHTML(t, "<html><body>"+html+"</body></html>")
	form := doc.Find("form.flight-picker")
	if form.Length() != 1 {
		t.Fatalf("picker form count = %d, want 1", form.Length())
	}
	if got, _ := form.Attr("action"); got != "/travel" {
		t.Errorf("form action = %q, want /travel", got)
	}
	if got, _ := form.Attr("method"); got != "get" {
		t.Errorf("form method = %q, want get", got)
	}
	fromSel := form.Find(`select[name="from"]`)
	toSel := form.Find(`select[name="to"]`)
	if fromSel.Length() != 1 || toSel.Length() != 1 {
		t.Fatalf("from/to select count = %d/%d, want 1/1", fromSel.Length(), toSel.Length())
	}
	if got := fromSel.Find("option").Length(); got != 3 {
		t.Errorf("from option count = %d, want 3 (placeholder + 2 nodes)", got)
	}
	if v, _ := fromSel.Find("option").First().Attr("value"); v != "" {
		t.Errorf("from placeholder value = %q, want empty", v)
	}
	if txt := strings.TrimSpace(fromSel.Find("option").First().Text()); txt != "Choose origin" {
		t.Errorf("from placeholder label = %q", txt)
	}
	if txt := strings.TrimSpace(toSel.Find("option").First().Text()); txt != "Choose destination" {
		t.Errorf("to placeholder label = %q", txt)
	}
	// Node options carry their visible label in the label attribute and no text
	// nodes (keeps the 50-row page inside its word budget).
	opt2 := fromSel.Find(`option[value="2"]`)
	if opt2.Length() != 1 {
		t.Fatalf("from option value=2 count = %d, want 1", opt2.Length())
	}
	if got := opt2.AttrOr("label", ""); got != "Stormwind, Elwynn" {
		t.Errorf("from option value=2 label = %q", got)
	}
	if txt := strings.TrimSpace(opt2.Text()); txt != "" {
		t.Errorf("from option value=2 has text node %q, want empty (label attr only)", txt)
	}
	if fromSel.Find(`option[value="2"][selected]`).Length() != 1 || toSel.Find(`option[value="4"][selected]`).Length() != 1 {
		t.Errorf("selected options missing: %d / %d", fromSel.Find(`option[value="2"][selected]`).Length(), toSel.Find(`option[value="4"][selected]`).Length())
	}
	if got := strings.TrimSpace(form.Find("button[type='submit']").Text()); got != "Find flight time" {
		t.Errorf("button label = %q", got)
	}
	res := doc.Find("p.flight-duration-result")
	if res.Length() != 1 {
		t.Fatalf("result block count = %d, want 1", res.Length())
	}
	if sec := res.AttrOr("data-seconds", ""); sec != "78" {
		t.Errorf("result data-seconds = %q, want 78", sec)
	}
	if !strings.Contains(res.Text(), "1m 18s") {
		t.Errorf("result text = %q, want duration 1m 18s", res.Text())
	}

	// No-route and partial states render clean copy without crashing.
	noneHTML := renderPicker(FlightPickerVM{Options: okVM.Options, Active: true, Status: flightPickerStatusNone})
	if !strings.Contains(noneHTML, "No direct measured flight between these endpoints.") {
		t.Error("none-state copy missing")
	}
	if strings.Contains(noneHTML, "flight-duration-text") {
		t.Error("none state rendered a duration")
	}
	chooseHTML := renderPicker(FlightPickerVM{Options: okVM.Options, Active: true, Status: flightPickerStatusChooseBoth})
	if !strings.Contains(chooseHTML, "Choose both an origin and a destination.") {
		t.Error("choose-both copy missing")
	}
	unavailHTML := renderPicker(FlightPickerVM{Options: okVM.Options, Active: true, Status: flightPickerStatusUnavailable})
	if !strings.Contains(unavailHTML, "Measured flight times are not available right now.") {
		t.Error("unavailable copy missing")
	}
}

func TestBrowseFlightDurationEndpointValidation(t *testing.T) {
	s := sampleStub()
	for _, bad := range []string{"/travel?from=abc&to=4", "/travel?from=2&to=x", "/travel?from=0", "/travel?from=-3&to=4"} {
		if code := doBrowse(t, bad, s).Code; code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400", bad, code)
		}
	}
}
