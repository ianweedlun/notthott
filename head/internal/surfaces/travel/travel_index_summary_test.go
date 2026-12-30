package travel

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/apiv1"
)

func TestBuildIndexFlightSummaryVMMapping(t *testing.T) {
	rows := []indexSummaryLegRow{
		{fromNode: 4, toNode: 2, fromName: "SW fallback", toName: "SW2", seconds: 82},
		{fromNode: 2, toNode: 4, fromName: "SW fallback", toName: "Sentinel Hill, Westfall", seconds: 78},
		{fromNode: 999, toNode: 998, fromName: "Unlisted", toName: "Pair", seconds: 10},
	}
	names := map[string]string{
		"2": "Stormwind, Elwynn",
		"4": "Sentinel Hill, Westfall",
	}
	vm := buildIndexFlightSummaryVM(924, rows, names)
	if !vm.Available || vm.RouteCount != 924 || vm.RouteCountText != "924" {
		t.Fatalf("unexpected summary count fields: %+v", vm)
	}
	if len(vm.Legs) != 2 {
		t.Fatalf("legs len = %d, want 2 (only curated pairs present in rows, curated order)", len(vm.Legs))
	}
	first := vm.Legs[0]
	if first.FromID != "2" || first.ToID != "4" || first.SecondsText != "78" || first.Duration != "1m 18s" {
		t.Errorf("first leg mismatch: %+v", first)
	}
	if first.FromLinkText != "[Stormwind, Elwynn]" || first.ToLinkText != "[Sentinel Hill, Westfall]" {
		t.Errorf("house bracket link text mismatch: %+v", first)
	}
	if first.FromHref != "/travel/nodes/2" || first.ToHref != "/travel/nodes/4" {
		t.Errorf("href mismatch: %+v", first)
	}
	if second := vm.Legs[1]; second.FromName != "Sentinel Hill, Westfall" && second.FromName != "SW fallback" {
		// names map overrides both; verify explicit override below instead
	}
	if second := vm.Legs[1]; second.FromName != "Sentinel Hill, Westfall" || second.ToName != "Stormwind, Elwynn" {
		t.Errorf("expected taxi_node names map to override leg names: %+v", second)
	}
	if vm.Layer != "world:inflight" || vm.License != "MIT" || vm.CommitShort != "38c6a71" || vm.SourceURL != "https://github.com/LudiusMaximus/InFlight" {
		t.Errorf("provenance fields mismatch: %+v", vm)
	}
}

func TestIndexFlightSummaryHermeticBrowseUnavailable(t *testing.T) {
	if got := loadIndexFlightSummaryVM(context.Background()); got.Available {
		t.Fatalf("nil pool summary Available = true, want false")
	}
	rec := doBrowse(t, "/travel", sampleStub())
	if rec.Code != http.StatusOK {
		t.Fatalf("browse status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find("section#measured-flight-summary")
	if sec.Length() != 1 {
		t.Fatalf("section#measured-flight-summary count = %d, want 1", sec.Length())
	}
	if sec.ParentsFiltered("details").Length() != 0 {
		t.Error("summary section must not sit inside a <details> drawer")
	}
	if sec.Find(`a[href="/travel/map"]`).Length() != 1 {
		t.Error("summary section missing /travel/map link")
	}
	if m := semtest.MeasureHTML(body); m.Reading > 800 {
		t.Errorf("browse Method M reading = %d, exceeds 800", m.Reading)
	}
}

func TestIndexFlightSummaryLivePG(t *testing.T) {
	rawDSN := os.Getenv("NOTTHOTT_DSN")
	if rawDSN == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG /travel index summary test")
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

	var dbCount int64
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM public.flight_durations`).Scan(&dbCount); err != nil {
		t.Fatalf("count flight_durations: %v", err)
	}

	loaded := loadIndexFlightSummaryVM(platform.WithPool(context.Background(), pool))
	if !loaded.Available || loaded.RouteCount != dbCount {
		t.Fatalf("loader summary = (available=%v, count=%d), want count %d", loaded.Available, loaded.RouteCount, dbCount)
	}

	router := platform.NewRouter(pool, Routes(), apiv1.Routes())
	get := func(path string) (int, string) {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec.Code, rec.Body.String()
	}

	code, body := get("/travel")
	if code != http.StatusOK {
		t.Fatalf("/travel status = %d, want 200", code)
	}
	doc := semtest.ParseHTML(t, body)
	sec := doc.Find("section#measured-flight-summary")
	if sec.Length() != 1 {
		t.Fatalf("live section#measured-flight-summary count = %d, want 1", sec.Length())
	}
	if sec.ParentsFiltered("details").Length() != 0 {
		t.Fatal("live summary section sits inside a closed <details> drawer")
	}
	countText := strings.TrimSpace(sec.Find("strong.measured-route-count").First().Text())
	wantCount := strconv.FormatInt(dbCount, 10)
	if countText != wantCount {
		t.Fatalf("HTML route count = %q, want SQL count %s", countText, wantCount)
	}

	rows := sec.Find("tr.measured-summary-row")
	if rows.Length() < 6 || rows.Length() > 8 {
		t.Fatalf("sample leg rows = %d, want 6..8", rows.Length())
	}
	nodeLinksChecked := 0
	rows.Each(func(_ int, tr *goquery.Selection) {
		fromID := tr.AttrOr("data-from-node", "")
		toID := tr.AttrOr("data-to-node", "")
		secAttr := tr.AttrOr("data-seconds", "")
		fromInt, err1 := strconv.Atoi(fromID)
		toInt, err2 := strconv.Atoi(toID)
		secInt, err3 := strconv.Atoi(secAttr)
		if err1 != nil || err2 != nil || err3 != nil {
			t.Errorf("bad data attrs on row: %s %s %s", fromID, toID, secAttr)
			return
		}
		var dbSec int
		if qerr := pool.QueryRow(context.Background(), `SELECT seconds FROM public.flight_durations WHERE from_node=$1 AND to_node=$2`, fromInt, toInt).Scan(&dbSec); qerr != nil {
			t.Errorf("pair (%s,%s) not found in flight_durations: %v", fromID, toID, qerr)
			return
		}
		if dbSec != secInt {
			t.Errorf("pair (%s,%s) data-seconds=%d != DB seconds=%d", fromID, toID, secInt, dbSec)
		}
		if got := strings.TrimSpace(tr.Find("td.measured-summary-duration").Text()); got != formatFlightDuration(dbSec) {
			t.Errorf("pair (%s,%s) duration label = %q, want %q", fromID, toID, got, formatFlightDuration(dbSec))
		}
		links := tr.Find(`a[href^="/travel/nodes/"]`)
		if links.Length() != 2 {
			t.Errorf("pair (%s,%s) has %d node links, want 2", fromID, toID, links.Length())
			return
		}
		links.Each(func(_ int, a *goquery.Selection) {
			href := a.AttrOr("href", "")
			txt := a.Text()
			if !strings.HasPrefix(txt, "[") || !strings.HasSuffix(txt, "]") || len(txt) < 3 {
				t.Errorf("link %s text %q lacks house brackets", href, txt)
			}
			c, _ := get(href)
			if c != http.StatusOK {
				t.Errorf("node link %s returned HTTP %d, want 200", href, c)
			}
			nodeLinksChecked++
		})
	})
	t.Logf("verified %d sample legs against flight_durations and %d node links over HTTP", rows.Length(), nodeLinksChecked)

	for _, sub := range []string{"world:inflight", "MIT", "38c6a71", "estimated: false", "Boats/zeppelin times and per-leg sample counts are not recorded"} {
		if !strings.Contains(sec.Text(), sub) {
			t.Errorf("summary provenance/honest note missing %q (text=%q)", sub, sec.Text())
		}
	}
	if sec.Find(`a[href="https://github.com/LudiusMaximus/InFlight"]`).Length() != 1 {
		t.Error("missing upstream InFlight license link URL")
	}
	if sec.Find(`a[href="/travel/map"]`).Length() != 1 {
		t.Error("missing /travel/map link")
	}
	if mc, _ := get("/travel/map"); mc != http.StatusOK {
		t.Errorf("/travel/map returned %d, want 200", mc)
	}
	jsonHref := fmt.Sprint("/api/v1/travel/flights?from=2&to=4")
	if sec.Find(`a[href="`+jsonHref+`"]`).Length() != 1 {
		t.Error("missing JSON example link")
	}
	if jc, jbody := get(jsonHref); jc != http.StatusOK || !strings.Contains(jbody, `"duration_label":"1m 18s"`) {
		t.Errorf("JSON example %s status=%d body snippet=%.120s", jsonHref, jc, jbody)
	}
	if m := semtest.MeasureHTML(body); m.Reading > 800 {
		t.Errorf("live /travel Method M reading = %d, exceeds 800", m.Reading)
	}
}

func TestTravelFlightDurationPickerLivePG(t *testing.T) {
	rawDSN := os.Getenv("NOTTHOTT_DSN")
	if rawDSN == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG /travel flight duration picker test")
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

	// Default page: picker form outside <details>, placeholder selects, full node JSON.
	code, body := get("/travel")
	if code != http.StatusOK {
		t.Fatalf("/travel status = %d, want 200", code)
	}
	doc := semtest.ParseHTML(t, body)
	picker := doc.Find("form.flight-picker")
	if picker.Length() != 1 {
		t.Fatalf("picker form count = %d, want 1", picker.Length())
	}
	if picker.ParentsFiltered("details").Length() != 0 {
		t.Error("picker form must sit outside <details>")
	}
	fromSel := picker.Find(`select[name="from"]`)
	toSel := picker.Find(`select[name="to"]`)
	if fromSel.Length() != 1 || toSel.Length() != 1 {
		t.Fatalf("from/to select count = %d/%d, want 1/1", fromSel.Length(), toSel.Length())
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
	var nodeCount int
	if err := pool.QueryRow(context.Background(), `SELECT count(DISTINCT entity_id) FROM public.v_field_provenance WHERE kind = 'taxi_node' AND property = 'node_name'`).Scan(&nodeCount); err != nil {
		t.Fatalf("count taxi nodes: %v", err)
	}
	for _, sel := range []goquery.Selection{*fromSel, *toSel} {
		if sel.Find("option").Length() != nodeCount+1 {
			t.Errorf("select options = %d, want %d (placeholder + node count)", sel.Find("option").Length(), nodeCount+1)
		}
		sel.Find("option").Each(func(i int, opt *goquery.Selection) {
			if i == 0 {
				return
			}
			val := opt.AttrOr("value", "")
			lbl := opt.AttrOr("label", "")
			if val == "" || lbl == "" {
				t.Errorf("node option missing value/label: value=%q label=%q", val, lbl)
			}
			if strings.TrimSpace(opt.Text()) != "" {
				t.Errorf("node option value=%q carries a text node %q; label attr only keeps the word budget", val, opt.Text())
			}
		})
	}
	if fromSel.Find(`option[value="2"]`).Length() != 1 {
		t.Error("from select missing node 2 option")
	}
	if got := fromSel.Find(`option[value="2"]`).AttrOr("label", ""); got != "Stormwind, Elwynn" {
		t.Errorf("from option 2 label = %q, want Stormwind, Elwynn", got)
	}
	// Pre-existing continent select options stay identical.
	contOpts := []string{}
	doc.Find(`select[name="continent"] option`).Each(func(_ int, sel *goquery.Selection) {
		contOpts = append(contOpts, sel.AttrOr("value", ""))
	})
	if strings.Join(contOpts, ",") != ",0,1,30,2991" {
		t.Errorf("continent option values = %v, want empty,0,1,30,2991", contOpts)
	}
	// Tables stay outside <details>.
	for _, sel := range []string{"table.travel-table", "table.measured-summary-table"} {
		tbl := doc.Find(sel)
		if tbl.Length() != 1 {
			t.Errorf("%s count = %d, want 1", sel, tbl.Length())
		}
		if tbl.ParentsFiltered("details").Length() != 0 {
			t.Errorf("%s sits inside <details>", sel)
		}
	}

	// Known sample pair Stormwind -> Sentinel Hill (2 -> 4, 78s).
	type pairRow struct {
		from, to, secs int
	}
	var secs int
	if err := pool.QueryRow(context.Background(), `SELECT seconds FROM public.flight_durations WHERE from_node = 2 AND to_node = 4 AND estimated = false`).Scan(&secs); err != nil {
		t.Fatalf("query 2->4 seconds: %v", err)
	}
	code, body = get("/travel?from=2&to=4")
	if code != http.StatusOK {
		t.Fatalf("/travel?from=2&to=4 status = %d, want 200", code)
	}
	doc = semtest.ParseHTML(t, body)
	res := doc.Find("p.flight-duration-result")
	if res.Length() != 1 {
		t.Fatalf("result block count = %d, want 1", res.Length())
	}
	if got := res.AttrOr("data-seconds", ""); got != strconv.Itoa(secs) {
		t.Errorf("result data-seconds = %q, want %d", got, secs)
	}
	if !strings.Contains(res.Text(), formatFlightDuration(secs)) {
		t.Errorf("result text = %q, want %q", res.Text(), formatFlightDuration(secs))
	}
	selFrom := doc.Find(`form.flight-picker select[name="from"]`)
	selTo := doc.Find(`form.flight-picker select[name="to"]`)
	if selFrom.Find(`option[value="2"][selected]`).Length() != 1 || selTo.Find(`option[value="4"][selected]`).Length() != 1 {
		t.Errorf("selected SSR options missing: from=%s to=%s", selFrom.Text(), selTo.Text())
	}

	// A pair NOT in the default 8 sample rows proves the picker queries all held routes.
	var off pairRow
	if err := pool.QueryRow(context.Background(), `SELECT from_node, to_node, seconds FROM public.flight_durations WHERE estimated = false AND NOT (from_node = 2 AND to_node = 4) ORDER BY from_node, to_node LIMIT 1 OFFSET 5`).Scan(&off.from, &off.to, &off.secs); err != nil {
		t.Fatalf("query off-sample pair: %v", err)
	}
	isSample := false
	for _, p := range indexFlightSamplePairs() {
		if p[0] == off.from && p[1] == off.to {
			isSample = true
		}
	}
	if isSample {
		t.Fatalf("off-sample picker pair %d->%d unexpectedly in default sample", off.from, off.to)
	}
	code, body = get(fmt.Sprintf("/travel?from=%d&to=%d", off.from, off.to))
	if code != http.StatusOK {
		t.Fatalf("off-sample pair status = %d, want 200", code)
	}
	doc = semtest.ParseHTML(t, body)
	res = doc.Find("p.flight-duration-result")
	if res.Length() != 1 || res.AttrOr("data-seconds", "") != strconv.Itoa(off.secs) || !strings.Contains(res.Text(), formatFlightDuration(off.secs)) {
		t.Errorf("off-sample %d->%d result = %q (want seconds %d / %s)", off.from, off.to, res.Text(), off.secs, formatFlightDuration(off.secs))
	}

	// A pair with no direct measured route shows the clean no-route message.
	var noFrom, noTo string
	if err := pool.QueryRow(context.Background(), `
WITH n AS (
  SELECT entity_id FROM public.v_field_provenance
   WHERE kind = 'taxi_node' AND property = 'node_name'
   ORDER BY entity_id::int LIMIT 12
)
SELECT a.entity_id, b.entity_id
  FROM n a CROSS JOIN n b
 WHERE a.entity_id <> b.entity_id
   AND NOT EXISTS (
     SELECT 1 FROM public.flight_durations f
      WHERE f.from_node = a.entity_id::int AND f.to_node = b.entity_id::int)
 ORDER BY a.entity_id::int, b.entity_id::int
 LIMIT 1`).Scan(&noFrom, &noTo); err != nil {
		t.Fatalf("query no-route pair: %v", err)
	}
	code, body = get(fmt.Sprintf("/travel?from=%s&to=%s", noFrom, noTo))
	if code != http.StatusOK {
		t.Fatalf("no-route pair status = %d, want 200", code)
	}
	doc = semtest.ParseHTML(t, body)
	noRes := doc.Find("p.flight-duration-result.flight-duration-none")
	if noRes.Length() != 1 || !strings.Contains(noRes.Text(), "No direct measured flight between these endpoints.") {
		t.Errorf("no-route message = %q", noRes.Text())
	}

	// One-sided selection asks for both endpoints instead of guessing.
	code, body = get("/travel?from=2")
	if code != http.StatusOK {
		t.Fatalf("one-sided status = %d, want 200", code)
	}
	doc = semtest.ParseHTML(t, body)
	if !strings.Contains(doc.Find("p.flight-duration-result").Text(), "Choose both an origin and a destination.") {
		t.Errorf("one-sided message = %q", doc.Find("p.flight-duration-result").Text())
	}
}
