package zones

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func w4cZVaryHasHX(rec *httptest.ResponseRecorder) bool {
	for _, v := range rec.Header().Values("Vary") {
		for _, tok := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), "HX-Request") {
				return true
			}
		}
	}
	return false
}

func w4cZDocHygiene(t *testing.T, doc *goquery.Document) {
	t.Helper()
	if doc.Find(".prov-drawer, details.prov-drawer").Length() != 0 {
		t.Error("prov-drawer element present in rendered DOM")
	}
	clone := doc.Clone()
	clone.Find("style, script").Remove()
	if inner, err := clone.Html(); err != nil {
		t.Fatalf("serialize body: %v", err)
	} else if strings.Contains(inner, "prov-drawer") {
		t.Error("prov-drawer class string present in rendered markup outside <style>/<script>")
	}
	ids := map[string]bool{}
	doc.Find("[id]").Each(func(_ int, s *goquery.Selection) {
		id := s.AttrOr("id", "")
		if id == "" {
			return
		}
		if ids[id] {
			t.Errorf("duplicate DOM id %q", id)
		}
		ids[id] = true
	})
	checked := 0
	doc.Find(`a[href^="#"]`).Each(func(_ int, s *goquery.Selection) {
		href := s.AttrOr("href", "")
		frag := strings.TrimPrefix(href, "#")
		if frag == "" || !ids[frag] {
			t.Errorf("fragment href %q does not resolve to an existing DOM id", href)
			return
		}
		checked++
	})
	if checked == 0 {
		t.Error("expected at least one fragment anchor (skip link) on full page")
	}
	doc.Find(`form[hx-target="#browse-results"]`).Each(func(_ int, f *goquery.Selection) {
		if got := f.AttrOr("hx-swap", ""); got != "outerHTML" {
			t.Errorf("form hx-target=#browse-results hx-swap = %q, want outerHTML", got)
		}
	})
}

func TestSpellbookNightW4CZonesBrowseAndDetailContracts(t *testing.T) {
	q := &stubZonesQuerier{
		meta:      oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:      []oracle2.ZoneBrowseRow{{ID: "12", Name: "Elwynn Forest", State: "ok"}, {ID: "44", Name: "Duskwood", State: "ok"}},
		total:     2,
		mainZones: 2,
		opts: &oracle2.ZoneBrowseOptions{
			States:     []string{"no_uimap", "ok", "quest_sort"},
			Continents: []int64{0, 1},
		},
	}
	for _, target := range []string{"/zones", "/zones?q=west"} {
		rec := zoneRun(q, target, false)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", target, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		if doc.Find("table.results.grid").Length() != 1 {
			t.Errorf("GET %s table.results.grid count = %d, want 1", target, doc.Find("table.results.grid").Length())
		}
		if form := doc.Find("form.bfilters"); !form.HasClass("filters") {
			t.Error("zones form.bfilters missing layered house filters class")
		}
		if doc.Find("form.bfilters #bf-clear-slot").Length() != 1 {
			t.Error("zones form missing #bf-clear-slot wrapper")
		}
		h1 := doc.Find("main h1").First()
		if strings.TrimSpace(h1.Text()) != "Zones" || !h1.Next().HasClass("krow") {
			t.Errorf("zones browse h1/krow contract failed (h1=%q next.krow=%v)", h1.Text(), h1.Next().HasClass("krow"))
		}
		w4cZDocHygiene(t, doc)
	}
	fdoc := semtest.ParseHTML(t, zoneRun(q, "/zones?q=west", false).Body.String())
	clear := fdoc.Find(`form.bfilters a.bf-clear`)
	if clear.Length() != 1 {
		t.Fatalf("zones filtered a.bf-clear count = %d, want 1", clear.Length())
	}
	for attr, want := range map[string]string{
		"href":        "/zones",
		"hx-get":      "/zones",
		"hx-target":   "#browse-results",
		"hx-swap":     "outerHTML",
		"hx-push-url": "true",
	} {
		if got := clear.AttrOr(attr, ""); got != want {
			t.Errorf("zones a.bf-clear %s = %q, want %q", attr, got, want)
		}
	}
	if strings.TrimSpace(clear.Text()) != "Clear filters" {
		t.Errorf("zones a.bf-clear text = %q", clear.Text())
	}

	// Detail page with closed fields drawer, roster and map hooks.
	minLv, maxLv := int64(1), int64(10)
	dq := &detailStubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		det: &oracle2.ZoneDetail{
			ID: "12", Name: "Elwynn Forest", State: "ok", UIMapID: int64PtrZ(1429),
			LevelRange: &oracle2.ZoneLevelRange{Min: &minLv, Max: &maxLv}, LevelRangeSource: "zone",
			Fields: []oracle2.FieldRow{{Kind: "zone", EntityID: "12", Property: "area_bit", ValueJSON: "126", Layer: "client", StatementCount: 1}},
		},
	}
	drec := runZoneDetail(dq, "12")
	if drec.Code != http.StatusOK {
		t.Fatalf("GET /zones/12 status = %d, want 200", drec.Code)
	}
	ddoc := semtest.ParseHTML(t, drec.Body.String())
	if h1 := ddoc.Find("main h1"); h1.Length() != 1 || strings.TrimSpace(h1.Text()) != "Elwynn Forest" || !h1.Next().HasClass("krow") {
		t.Errorf("zone detail h1/krow contract failed (h1=%q count=%d next.krow=%v)", ddoc.Find("main h1").Text(), h1.Length(), h1.Next().HasClass("krow"))
	}
	if ddoc.Find("figure.zone-map").Length() != 1 {
		t.Error("zone detail figure.zone-map missing")
	}
	rows := ddoc.Find("tr[data-field]")
	if rows.Length() == 0 {
		t.Error("zone detail rendered 0 tr[data-field] rows")
	}
	rows.Each(func(i int, r *goquery.Selection) {
		if r.ParentsFiltered("details").Length() == 0 {
			t.Errorf("zone detail tr[data-field] #%d is outside a <details> drawer", i)
		}
	})
	if n := ddoc.Find(`script[src="/embed/tooltips.js"]`).Length(); n != 1 {
		t.Errorf("zone detail tooltips.js count = %d, want 1", n)
	}
	w4cZDocHygiene(t, ddoc)
}

func TestSpellbookNightW4CMapsGalleryNightContracts(t *testing.T) {
	q := &mapsFakeQuerier{rows: []oracle2.ZoneBrowseRow{
		{ID: "10", Name: "Durotar", UIMapID: int64PtrZ(1411), State: "ok"},
		{ID: "11", Name: "Tirisfal Glades", State: "ok"},
	}}
	srv := mapsTestServer(q)
	req := httptest.NewRequest(http.MethodGet, "/maps", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /maps status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if h1 := doc.Find("main h1").First(); strings.TrimSpace(h1.Text()) != "Maps" || !h1.Next().HasClass("krow") {
		t.Errorf("/maps h1/krow contract failed (h1=%q next.krow=%v)", h1.Text(), h1.Next().HasClass("krow"))
	}
	if doc.Find("#maps-gallery li.map-card").Length() != 2 {
		t.Errorf("/maps gallery cards = %d, want 2", doc.Find("#maps-gallery li.map-card").Length())
	}
	w4cZDocHygiene(t, doc)
}

func TestSpellbookNightW4CZonesHXCacheHeaders(t *testing.T) {
	q := &stubZonesQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		rows:  []oracle2.ZoneBrowseRow{{ID: "12", Name: "Elwynn Forest", State: "ok"}},
		total: 3,
	}
	for _, target := range []string{"/zones?q=elwynn", "/zones?page=99999"} {
		rec := zoneRun(q, target, true)
		if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
			t.Fatalf("HX GET %s status = %d", target, rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("HX GET %s Cache-Control = %q, want no-store", target, cc)
		}
		if !w4cZVaryHasHX(rec) {
			t.Errorf("HX GET %s missing Vary: HX-Request", target)
		}
		body := rec.Body.String()
		if strings.Contains(body, "<script") || strings.Contains(body, "/* filter-history-sync */") {
			t.Errorf("HX GET %s fragment contains script or history-sync marker", target)
		}
		if doc := semtest.ParseHTML(t, body); doc.Find("#browse-results").Length() != 1 {
			t.Errorf("HX GET %s #browse-results count != 1", target)
		}
	}
	if full := zoneRun(q, "/zones", false); !w4cZVaryHasHX(full) {
		t.Error("full-page GET /zones missing Vary: HX-Request")
	}
}

func int64PtrZ(v int64) *int64 { return &v }
