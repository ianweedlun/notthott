package layerindex

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestTrainerInPlaceHistorySyncFullPageOnly pins that /trainers/in_place reuses
// the shared layerIndexHistorySync script (which already targets
// form.bfilters) exactly once on the full page and never in the HX fragment,
// so htmx Back/Forward restores the name/zone/label controls from the URL.
func TestTrainerInPlaceHistorySyncFullPageOnly(t *testing.T) {
	_, serve := newInPlaceHTMLServer(t)

	for _, target := range []string{"/trainers/in_place", "/trainers/in_place?name=fire"} {
		code, body := inPlaceHTMLGet(t, serve, target)
		if code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", target, code)
		}
		if n := strings.Count(body, historySyncMarker); n != 1 {
			t.Errorf("GET %s history-sync marker count = %d, want 1", target, n)
		}
		doc := semtest.ParseHTML(t, body)
		if n := doc.Find("form.bfilters").Length(); n != 1 {
			t.Errorf("GET %s form.bfilters count = %d, want 1", target, n)
		}
		if n := doc.Find(`form.bfilters input[type="search"][name="name"]`).Length(); n != 1 {
			t.Errorf("GET %s form.bfilters input[name=name] count = %d, want 1", target, n)
		}
		if n := doc.Find(`form.bfilters select[name="zone"]`).Length(); n != 1 {
			t.Errorf("GET %s form.bfilters select[name=zone] count = %d, want 1", target, n)
		}
		if n := doc.Find(`form.bfilters input[type="search"][name="label"]`).Length(); n != 1 {
			t.Errorf("GET %s form.bfilters input[name=label] count = %d, want 1", target, n)
		}
		// The script must live outside the form and outside #browse-results.
		if n := doc.Find(`form.bfilters script`).Length(); n != 0 {
			t.Errorf("GET %s script inside form.bfilters count = %d, want 0", target, n)
		}
		if n := doc.Find(`#browse-results script`).Length(); n != 0 {
			t.Errorf("GET %s script inside #browse-results count = %d, want 0", target, n)
		}
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/trainers/in_place?name=fire", nil)
	req.Header.Set("HX-Request", "true")
	serve(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HX GET /trainers/in_place?name=fire status = %d, want 200", rec.Code)
	}
	hbody := rec.Body.String()
	if n := strings.Count(hbody, historySyncMarker); n != 0 {
		t.Errorf("HX GET history-sync marker count = %d, want 0", n)
	}
	hdoc := semtest.ParseHTML(t, hbody)
	if n := hdoc.Find(`#browse-results`).Length(); n != 1 {
		t.Errorf("HX GET #browse-results count = %d, want 1", n)
	}
	if n := hdoc.Find(`#browse-results p.count`).Length(); n != 1 {
		t.Errorf("HX GET #browse-results p.count count = %d, want 1", n)
	}
	if n := hdoc.Find(`form.bfilters`).Length(); n != 0 {
		t.Errorf("HX GET form.bfilters count = %d, want 0", n)
	}
}
