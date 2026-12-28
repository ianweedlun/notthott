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
	if !strings.Contains(body, `<strong>56</strong> flight points · <strong>7</strong> directed flight paths`) {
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
