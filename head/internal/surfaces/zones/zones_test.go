package zones

import (
	"context"
	"net/http"
	"net/http/httptest"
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
