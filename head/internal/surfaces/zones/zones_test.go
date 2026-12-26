package zones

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

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type stubZonesQuerier struct {
	meta  oracle2.BuildMeta
	rows  []oracle2.ZoneBrowseRow
	total int64
}

func (s *stubZonesQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return s.meta, nil
}

func (s *stubZonesQuerier) QueryZoneBrowseOptions(context.Context) (oracle2.ZoneBrowseOptions, error) {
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
