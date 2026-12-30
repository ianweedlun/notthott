package zones

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io/fs"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/static"
)

type stubZonesQuerier struct {
	meta      oracle2.BuildMeta
	rows      []oracle2.ZoneBrowseRow
	total     int64
	mainZones int64
	opts      *oracle2.ZoneBrowseOptions
}

func (s *stubZonesQuerier) QueryZoneMainCount(context.Context) (int64, error) {
	return s.mainZones, nil
}

func (s *stubZonesQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return s.meta, nil
}

func (s *stubZonesQuerier) QueryZoneBrowseOptions(context.Context) (oracle2.ZoneBrowseOptions, error) {
	if s.opts != nil {
		return *s.opts, nil
	}
	return oracle2.ZoneBrowseOptions{States: []string{"normal"}}, nil
}

func (s *stubZonesQuerier) QueryZonesBrowse(_ context.Context, f oracle2.ZoneBrowseFilter) (oracle2.ZoneBrowseResult, error) {
	if (f.Page-1)*f.PageSize < 0 {
		return oracle2.ZoneBrowseResult{}, errors.New("ERROR: OFFSET must not be negative (SQLSTATE 2201X)")
	}
	if f.Query == "zzzznomatch" {
		return oracle2.ZoneBrowseResult{Total: 0, Page: f.Page, PageSize: f.PageSize}, nil
	}
	// Realistic stub: pages past the last page return zero rows while the true
	// total is still reported, as the live query does.
	out := oracle2.ZoneBrowseResult{Total: s.total, Page: f.Page, PageSize: f.PageSize}
	if s.total == 0 || f.Page > zoneLastPage(s.total, f.PageSize) {
		return out, nil
	}
	out.Rows = s.rows
	return out, nil
}

func (s *stubZonesQuerier) QueryZoneDetail(context.Context, string) (*oracle2.ZoneDetail, error) {
	return nil, nil
}

func zoneRun(q Querier, target string, hx bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if hx {
		req.Header.Set("HX-Request", "true")
	}
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	return rec
}

func TestZonesOutOfRangeReturnsHonest404(t *testing.T) {
	q := &stubZonesQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows: []oracle2.ZoneBrowseRow{
			{ID: "44", Name: "Duskwood", State: "normal"},
		},
		total: 120, // page size 50 -> last page 3
	}

	rec := zoneRun(q, "/zones?page=99999", false)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /zones?page=99999 status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "requested page 99999 is beyond the last page 3") {
		t.Error("out-of-range page missing explicit page/last-page wording")
	}
	if strings.Contains(body, "the export holds none of this kind") || strings.Contains(body, "No zones in this index") {
		t.Error("out-of-range page emitted the false zero-results empty state")
	}
	doc := semtest.ParseHTML(t, body)
	href, _ := doc.Find("a.link-primary").First().Attr("href")
	if href != "/zones?page=3" {
		t.Errorf("out-of-range link href = %q, want /zones?page=3", href)
	}
	lrec := zoneRun(q, href, false)
	if lrec.Code != http.StatusOK {
		t.Errorf("valid-page link %s status = %d, want 200", href, lrec.Code)
	}
	if !strings.Contains(lrec.Body.String(), "[Duskwood]") {
		t.Error("last page link did not render the index rows")
	}

	// page=1 valid-page non-regression.
	okRec := zoneRun(q, "/zones", false)
	if okRec.Code != http.StatusOK {
		t.Errorf("GET /zones status = %d, want 200", okRec.Code)
	}
	if !strings.Contains(okRec.Body.String(), "[Duskwood]") {
		t.Error("GET /zones page=1 missing row")
	}

	// HX-request out-of-range: honest 404 fragment, not full shell.
	hxRec := zoneRun(q, "/zones?page=99999", true)
	if hxRec.Code != http.StatusNotFound {
		t.Errorf("HX GET /zones?page=99999 status = %d, want 404", hxRec.Code)
	}
	hxBody := hxRec.Body.String()
	if !strings.Contains(hxBody, "requested page 99999 is beyond the last page 3") {
		t.Error("HX out-of-range page missing explicit page/last-page wording")
	}
	if strings.Contains(hxBody, "<!DOCTYPE html>") {
		t.Error("HX out-of-range page rendered the full page shell")
	}
	if strings.Contains(hxBody, "the export holds none of this kind") {
		t.Error("HX out-of-range page emitted the false empty state")
	}
	if !strings.Contains(hxBody, "page=3") {
		t.Error("HX out-of-range page missing link to the last page")
	}
}

func TestZonesOutOfRangeTotalZeroLinksPageOne(t *testing.T) {
	q := &stubZonesQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		total: 0,
	}
	rec := zoneRun(q, "/zones?page=99999", false)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /zones?page=99999 (total=0) status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "requested page 99999 is beyond the last page 1") {
		t.Error("total=0 out-of-range missing explicit page/last-page wording")
	}
	if strings.Contains(body, "the export holds none of this kind") {
		t.Error("total=0 out-of-range emitted the false empty state")
	}
	doc := semtest.ParseHTML(t, body)
	href, _ := doc.Find("a.link-primary").First().Attr("href")
	if href != "/zones?page=1" {
		t.Errorf("total=0 out-of-range link href = %q, want /zones?page=1", href)
	}
	okRec := zoneRun(q, "/zones", false)
	if okRec.Code != http.StatusOK {
		t.Fatalf("GET /zones (total=0) status = %d, want 200", okRec.Code)
	}
	if !strings.Contains(okRec.Body.String(), "the export holds none of this kind") {
		t.Error("total=0 page=1 should render the true empty state")
	}
}

func TestZonesBelowRangePageStillBadRequest(t *testing.T) {
	q := &stubZonesQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, total: 1}
	for _, target := range []string{"/zones?page=0", "/zones?page=-1", "/zones?page=abc"} {
		rec := zoneRun(q, target, false)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400", target, rec.Code)
		}
	}
}

func TestZonesFilteredZeroOutOfRangeAndMaxInt64(t *testing.T) {
	q := &stubZonesQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:  []oracle2.ZoneBrowseRow{{ID: "44", Name: "Duskwood", State: "normal"}},
		total: 120,
	}

	for _, hx := range []bool{false, true} {
		rec := zoneRun(q, "/zones?page=99999&q=zzzznomatch", hx)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("filtered OOR (hx=%v) status = %d, want 404", hx, rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "requested page 99999 is beyond the last page 1") {
			t.Errorf("filtered OOR (hx=%v) missing page/last-page wording", hx)
		}
		if strings.Contains(body, "This index holds no records in the pinned export") ||
			strings.Contains(body, "the export holds none of this kind") {
			t.Errorf("filtered OOR (hx=%v) emitted false export-empty claim", hx)
		}
		if !strings.Contains(body, "No zones match these filters") {
			t.Errorf("filtered OOR (hx=%v) missing filtered-empty copy", hx)
		}
		doc := semtest.ParseHTML(t, body)
		href, _ := doc.Find("a.link-primary").First().Attr("href")
		if href != "/zones?page=1&q=zzzznomatch" {
			t.Errorf("filtered OOR (hx=%v) link href = %q, want /zones?page=1&q=zzzznomatch", hx, href)
		}
		p1 := zoneRun(q, href, false)
		if p1.Code != http.StatusOK || !strings.Contains(p1.Body.String(), "No zones match these filters") {
			t.Errorf("filtered OOR recovery link %s failed: status=%d", href, p1.Code)
		}
	}

	for _, p := range []string{"9223372036854775807", "184467440737095518"} {
		rec := zoneRun(q, "/zones?page="+p, false)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET /zones?page=%s status = %d, want 404", p, rec.Code)
		}
		body := rec.Body.String()
		if strings.Contains(body, "OFFSET must not be negative") || strings.Contains(body, "SQLSTATE") || strings.Contains(body, "database error") {
			t.Errorf("GET /zones?page=%s leaked SQL/driver text", p)
		}
		if !strings.Contains(body, "requested page "+p+" is beyond the last page 3") {
			t.Errorf("GET /zones?page=%s missing requested-page wording", p)
		}
	}

	if bad := zoneRun(q, "/zones?page=9223372036854775808", false); bad.Code != http.StatusBadRequest {
		t.Errorf("GET /zones?page=MaxInt64+1 status = %d, want 400", bad.Code)
	}
}

func TestZoneMapPinCoordinates(t *testing.T) {
	renderMap := func(vm DetailViewModel) string {
		t.Helper()
		var sb strings.Builder
		if err := ZoneMap(vm).Render(context.Background(), &sb); err != nil {
			t.Fatalf("render ZoneMap: %v", err)
		}
		return sb.String()
	}
	attrVal := func(el interface{ Attr(string) (string, bool) }, name string) string {
		t.Helper()
		v, ok := el.Attr(name)
		if !ok {
			t.Fatalf("missing attribute %s", name)
		}
		return v
	}

	pin := PinVM{Kind: "dungeon", Name: "Deadmines", Href: "/dungeons/36", XPct: 38.2, YPct: 77.5, Letter: "D", Title: "Dungeon: Deadmines"}

	t.Run("art viewBox scales percent to pixels", func(t *testing.T) {
		vm := DetailViewModel{ID: "40", Name: "Westfall", HasArt: true, ArtURL: "/map-art/1436.png", ArtW: 1002, ArtH: 668, Pins: []PinVM{pin}}
		doc := semtest.ParseHTML(t, renderMap(vm))
		svg := doc.Find("figure.zone-map svg").First()
		if svg.Length() == 0 {
			t.Fatal("art map svg not found")
		}
		vb := attrVal(svg, "viewBox")
		var minX, minY, vbW, vbH float64
		if _, err := fmt.Sscanf(vb, "%f %f %f %f", &minX, &minY, &vbW, &vbH); err != nil || minX != 0 || minY != 0 || vbW != 1002 || vbH != 668 {
			t.Fatalf("viewBox = %q, want 0 0 1002 668 (err=%v)", vb, err)
		}
		c := svg.Find("circle").First()
		cx, errX := strconv.ParseFloat(attrVal(c, "cx"), 64)
		cy, errY := strconv.ParseFloat(attrVal(c, "cy"), 64)
		r, errR := strconv.ParseFloat(attrVal(c, "r"), 64)
		if errX != nil || errY != nil || errR != nil {
			t.Fatalf("bad circle coords cx=%q cy=%q r=%q: %v %v %v", attrVal(c, "cx"), attrVal(c, "cy"), attrVal(c, "r"), errX, errY, errR)
		}
		gotXPct := cx / vbW * 100
		gotYPct := cy / vbH * 100
		t.Logf("rendered circle cx=%.2f cy=%.2f r=%.2f viewBox=%q -> relative to <img> box x=%.4f%% y=%.4f%%", cx, cy, r, vb, gotXPct, gotYPct)
		if math.Abs(gotXPct-38.2) > 0.05 || math.Abs(gotYPct-77.5) > 0.05 {
			t.Errorf("pin center relative to image = (%.4f%%, %.4f%%), want (38.2%%, 77.5%%) within 0.05", gotXPct, gotYPct)
		}
		if r <= 0 {
			t.Errorf("circle radius = %.2f, want > 0", r)
		}
		txt := svg.Find("text").First()
		tx, _ := strconv.ParseFloat(attrVal(txt, "x"), 64)
		ty, _ := strconv.ParseFloat(attrVal(txt, "y"), 64)
		if math.Abs(tx-cx) > 0.01 || math.Abs(ty-cy) > 0.01 {
			t.Errorf("pin label (x=%.2f y=%.2f) not centered on circle (cx=%.2f cy=%.2f)", tx, ty, cx, cy)
		}
	})

	t.Run("schematic fallback unchanged", func(t *testing.T) {
		vm := DetailViewModel{ID: "40", Name: "Westfall", HasArt: false, Pins: []PinVM{pin}}
		doc := semtest.ParseHTML(t, renderMap(vm))
		svg := doc.Find("figure.zone-map svg").First()
		if vb, _ := svg.Attr("viewBox"); vb != "0 0 100 100" {
			t.Fatalf("schematic viewBox = %q, want 0 0 100 100", vb)
		}
		c := svg.Find("circle").First()
		if cx, _ := c.Attr("cx"); cx != "38.20" {
			t.Errorf("schematic cx = %q, want 38.20", cx)
		}
		if cy, _ := c.Attr("cy"); cy != "77.50" {
			t.Errorf("schematic cy = %q, want 77.50", cy)
		}
	})
}

func setupWestfallArtFixture(t *testing.T) *detailStubQuerier {
	t.Helper()
	dir := t.TempDir()
	f, err := os.Create(filepath.Join(dir, "1436.png"))
	if err != nil {
		t.Fatalf("create fixture png: %v", err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 1002, 668))); err != nil {
		t.Fatalf("encode fixture png: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close fixture png: %v", err)
	}
	oldDir := mapArtDir
	SetMapArtDir(dir)
	t.Cleanup(func() { SetMapArtDir(oldDir) })
	uimap := int64(1436)
	return &detailStubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"},
		det: &oracle2.ZoneDetail{
			ID: "40", Name: "Westfall", UIMapID: &uimap,
			Pins: []oracle2.ZonePin{{Kind: "dungeon", ID: "36", Name: "Deadmines", XPct: 38.2, YPct: 77.5}},
		},
	}
}

func TestZoneMapDetailDefaultAndZoomScript(t *testing.T) {
	q := setupWestfallArtFixture(t)
	rec := runZoneDetail(q, "40")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /zones/40 status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	svg := doc.Find("figure.zone-map svg").First()
	if vb, _ := svg.Attr("viewBox"); vb != "0 0 1002 668" {
		t.Errorf("default viewBox = %q, want 0 0 1002 668", vb)
	}
	c := svg.Find("a.zone-pin circle").First()
	if cx, _ := c.Attr("cx"); cx != "382.76" {
		t.Errorf("entity pin cx = %q, want 382.76", cx)
	}
	if cy, _ := c.Attr("cy"); cy != "517.70" {
		t.Errorf("entity pin cy = %q, want 517.70", cy)
	}
	if href, _ := svg.Find("a.zone-pin").First().Attr("href"); href != "/dungeons/36" {
		t.Errorf("entity pin href = %q, want /dungeons/36", href)
	}
	if doc.Find(`script[src="/static/zonemap.js"][defer]`).Length() != 1 {
		t.Errorf("expected deferred /static/zonemap.js script tag, got %d", doc.Find(`script[src="/static/zonemap.js"]`).Length())
	}
	if doc.Find("g.url-pin").Length() != 0 {
		t.Error("default page without ?pin= rendered a .url-pin marker")
	}
	if strings.Contains(body, "Shared URL pin:") || strings.Contains(body, "Invalid pin parameter") {
		t.Error("default page rendered URL-pin caption/note without ?pin=")
	}
}

func TestZoneDetailURLPin(t *testing.T) {
	q := setupWestfallArtFixture(t)

	t.Run("valid pin renders SSR marker and provenance", func(t *testing.T) {
		rec := runZoneDetail(q, "40?pin=38.2,77.5,"+url.QueryEscape("Deadmines Entrance"))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		doc := semtest.ParseHTML(t, body)
		g := doc.Find("g.url-pin").First()
		if g.Length() != 1 {
			t.Fatalf("g.url-pin count = %d, want 1", g.Length())
		}
		if xp, _ := g.Attr("data-x-pct"); xp != "38.2" {
			t.Errorf("data-x-pct = %q, want 38.2", xp)
		}
		if yp, _ := g.Attr("data-y-pct"); yp != "77.5" {
			t.Errorf("data-y-pct = %q, want 77.5", yp)
		}
		if al, _ := g.Attr("aria-label"); al != "Deadmines Entrance" {
			t.Errorf("aria-label = %q, want Deadmines Entrance", al)
		}
		c := g.Find("circle").First()
		if cx, _ := c.Attr("cx"); cx != "382.76" {
			t.Errorf("url pin circle cx = %q, want 382.76", cx)
		}
		if cy, _ := c.Attr("cy"); cy != "517.70" {
			t.Errorf("url pin circle cy = %q, want 517.70", cy)
		}
		if !strings.Contains(body, "Shared URL pin:") || !strings.Contains(body, "Deadmines Entrance") || !strings.Contains(body, "not a database record") {
			t.Error("missing URL-pin provenance caption")
		}
		svg := doc.Find("figure.zone-map svg").First()
		if ix, _ := svg.Attr("data-initial-pin-x"); ix != "382.76" {
			t.Errorf("svg data-initial-pin-x = %q, want 382.76", ix)
		}
		if iy, _ := svg.Attr("data-initial-pin-y"); iy != "517.70" {
			t.Errorf("svg data-initial-pin-y = %q, want 517.70", iy)
		}
	})

	t.Run("XSS label escaped", func(t *testing.T) {
		payload := "<script>window.__xss=1</script>"
		rec := runZoneDetail(q, "40?pin=50,50,"+url.QueryEscape(payload))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		if strings.Contains(body, "<script>window.__xss") {
			t.Error("raw <script> XSS payload rendered unescaped")
		}
		if !strings.Contains(body, "&lt;script&gt;") {
			t.Error("expected escaped &lt;script&gt; in HTML")
		}
		if semtest.ParseHTML(t, body).Find("g.url-pin").Length() != 1 {
			t.Error("XSS URL pin should still render its marker safely")
		}
	})

	t.Run("label rune truncation and empty default", func(t *testing.T) {
		long := strings.Repeat("é", 95)
		rec := runZoneDetail(q, "40?pin=10,20,"+url.QueryEscape(long))
		g := semtest.ParseHTML(t, rec.Body.String()).Find("g.url-pin").First()
		al, _ := g.Attr("aria-label")
		if n := utf8.RuneCountInString(al); n != 80 {
			t.Errorf("truncated aria-label rune count = %d, want 80", n)
		}
		if strings.Trim(al, "é") != "" {
			t.Error("truncated label split or altered multibyte runes")
		}
		rec2 := runZoneDetail(q, "40?pin=10,20,")
		g2 := semtest.ParseHTML(t, rec2.Body.String()).Find("g.url-pin").First()
		if al2, _ := g2.Attr("aria-label"); al2 != "Shared pin" {
			t.Errorf("empty label default = %q, want Shared pin", al2)
		}
	})

	t.Run("invalid pin parameters render note and no marker", func(t *testing.T) {
		for _, target := range []string{
			"40?pin=abc,50,x", "40?pin=250,-5,bad", "40?pin=NaN,50,x",
			"40?pin=50,%2BInf,x", "40?pin=10", "40?pin=",
		} {
			rec := runZoneDetail(q, target)
			if rec.Code != http.StatusOK {
				t.Errorf("%s status = %d, want 200", target, rec.Code)
			}
			body := rec.Body.String()
			if strings.Contains(body, `class="url-pin"`) || semtest.ParseHTML(t, body).Find(".url-pin").Length() != 0 {
				t.Errorf("%s rendered a .url-pin marker", target)
			}
			if !strings.Contains(body, "Invalid pin parameter") {
				t.Errorf("%s missing invalid pin note", target)
			}
		}
	})
}

func TestZoneMapStaticEmbed(t *testing.T) {
	info, err := fs.Stat(static.FS, "zonemap.js")
	if err != nil {
		t.Fatalf("zonemap.js missing from static.FS: %v", err)
	}
	if info.Size() <= 1500 {
		t.Errorf("zonemap.js embedded size = %d, want > 1500", info.Size())
	}
}
