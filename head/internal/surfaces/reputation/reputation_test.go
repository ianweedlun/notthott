package reputation

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type stubRepQuerier struct {
	meta    oracle2.BuildMeta
	faction oracle2.FactionRow
	total   int64
}

func (s *stubRepQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return s.meta, nil
}

func (s *stubRepQuerier) QueryReputationOverview(_ context.Context, f oracle2.ReputationOverviewFilter) (oracle2.ReputationOverview, error) {
	// Realistic stub: pages past the last page return zero factions while the
	// true total is still reported, as the live query does.
	out := oracle2.ReputationOverview{
		TotalFactions:  s.total,
		TotalRepQuests: 700,
		Page:           f.Page,
		PageSize:       f.PageSize,
	}
	if s.total == 0 || f.Page > reputationLastPage(s.total, f.PageSize) {
		return out, nil
	}
	out.Factions = []oracle2.FactionRow{s.faction}
	return out, nil
}

func (s *stubRepQuerier) QueryFactionDetail(context.Context, string) (*oracle2.FactionDetail, error) {
	return nil, nil
}

func repRun(q Querier, target string, hx bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if hx {
		req.Header.Set("HX-Request", "true")
	}
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	handleOverview(rec, req)
	return rec
}

func TestReputationOutOfRangeReturnsHonest404(t *testing.T) {
	q := &stubRepQuerier{
		meta:    oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		faction: oracle2.FactionRow{ID: 72, Name: "Stormwind", RepQuestCount: 700},
		total:   120, // page size 50 -> last page 3
	}

	rec := repRun(q, "/reputation?page=99999", false)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /reputation?page=99999 status = %d, want 404", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "requested page 99999 is beyond the last page 3") {
		t.Error("out-of-range page missing explicit page/last-page wording")
	}
	if strings.Contains(body, "the export holds none of this kind") || strings.Contains(body, "No factions in this index") {
		t.Error("out-of-range page emitted the false zero-results empty state")
	}
	doc := semtest.ParseHTML(t, body)
	href, _ := doc.Find("a.link-primary").First().Attr("href")
	if href != "/reputation?page=3" {
		t.Errorf("out-of-range link href = %q, want /reputation?page=3", href)
	}
	lrec := repRun(q, href, false)
	if lrec.Code != http.StatusOK {
		t.Errorf("valid-page link %s status = %d, want 200", href, lrec.Code)
	}
	if !strings.Contains(lrec.Body.String(), "[Stormwind]") {
		t.Error("last page link did not render the index rows")
	}

	// page=1 valid-page non-regression.
	okRec := repRun(q, "/reputation", false)
	if okRec.Code != http.StatusOK {
		t.Errorf("GET /reputation status = %d, want 200", okRec.Code)
	}
	if !strings.Contains(okRec.Body.String(), "[Stormwind]") {
		t.Error("GET /reputation page=1 missing row")
	}

	// HX-request out-of-range: honest 404 fragment, not full shell.
	hxRec := repRun(q, "/reputation?page=99999", true)
	if hxRec.Code != http.StatusNotFound {
		t.Errorf("HX GET /reputation?page=99999 status = %d, want 404", hxRec.Code)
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

func TestReputationOutOfRangeTotalZeroLinksPageOne(t *testing.T) {
	q := &stubRepQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		total: 0,
	}
	rec := repRun(q, "/reputation?page=99999", false)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET /reputation?page=99999 (total=0) status = %d, want 404", rec.Code)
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
	if href != "/reputation?page=1" {
		t.Errorf("total=0 out-of-range link href = %q, want /reputation?page=1", href)
	}
	okRec := repRun(q, "/reputation", false)
	if okRec.Code != http.StatusOK {
		t.Fatalf("GET /reputation (total=0) status = %d, want 200", okRec.Code)
	}
	if !strings.Contains(okRec.Body.String(), "the export holds none of this kind") {
		t.Error("total=0 page=1 should render the true empty state")
	}
}

func TestReputationBelowRangePageStillBadRequest(t *testing.T) {
	q := &stubRepQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, total: 1}
	for _, target := range []string{"/reputation?page=0", "/reputation?page=-1", "/reputation?page=abc"} {
		rec := repRun(q, target, false)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400", target, rec.Code)
		}
	}
}
