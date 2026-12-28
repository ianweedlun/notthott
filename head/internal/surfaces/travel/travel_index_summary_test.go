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
