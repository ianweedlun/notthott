package zones

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func zoneEnumValidationQuerier() *stubZonesQuerier {
	return &stubZonesQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:  []oracle2.ZoneBrowseRow{{ID: "12", Name: "Elwynn Forest", State: "ok"}},
		total: 1,
		opts: &oracle2.ZoneBrowseOptions{
			States:     []string{"no_uimap", "ok", "quest_sort"},
			Continents: []int64{0, 1},
		},
	}
}

func TestZonesUnknownEnumFiltersReturn400(t *testing.T) {
	q := zoneEnumValidationQuerier()

	for _, target := range []string{
		"/zones?state=bogus",
		"/zones?state=unknown",
		"/zones?continent=99999",
		"/zones?continent=-1",
		"/zones?continent=abc",
	} {
		rec := zoneRun(q, target, false)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s status = %d, want 400", target, rec.Code)
		}
	}

	for _, target := range []string{
		"/zones?state=",
		"/zones?state=no_uimap",
		"/zones?state=ok",
		"/zones?state=quest_sort",
		"/zones?continent=0",
		"/zones?continent=1",
	} {
		rec := zoneRun(q, target, false)
		if rec.Code != http.StatusOK {
			t.Errorf("GET %s status = %d, want 200", target, rec.Code)
		}
	}
}

func TestZonesEnumValidationKeepsPageAndEmptySemantics(t *testing.T) {
	q := zoneEnumValidationQuerier()
	if rec := zoneRun(q, "/zones?page=99999", false); rec.Code != http.StatusNotFound {
		t.Errorf("GET /zones?page=99999 status = %d, want 404", rec.Code)
	}
	rec := zoneRun(q, "/zones?q=zzzznomatch&state=ok", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /zones?q=zzzznomatch&state=ok status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "No zones match these filters") {
		t.Error("valid zero-result filter combo missing pinned empty-state copy")
	}
}

func TestZonesEveryRenderedEnumOptionIsAccepted(t *testing.T) {
	q := zoneEnumValidationQuerier()
	rec := zoneRun(q, "/zones", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /zones status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	checked := 0
	for _, param := range []string{"state", "continent"} {
		sel := doc.Find(`form.bfilters select[name="` + param + `"] option`)
		if sel.Length() == 0 {
			t.Fatalf("no %s <option> elements rendered", param)
		}
		sel.Each(func(_ int, opt *goquery.Selection) {
			v, _ := opt.Attr("value")
			target := "/zones?" + param + "=" + url.QueryEscape(v)
			checked++
			if got := zoneRun(q, target, false); got.Code != http.StatusOK {
				t.Errorf("GET %s status = %d, want 200", target, got.Code)
			}
		})
	}
	if checked != 7 {
		t.Errorf("checked %d rendered enum option values, want 7 (4 state + 3 continent)", checked)
	}
}
