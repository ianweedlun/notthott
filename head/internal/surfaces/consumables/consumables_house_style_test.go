package consumables

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestConsumablesHouseStyleContracts(t *testing.T) {
	router := newTestRouter(sampleQuerier())
	get := func(target string) string {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", target, rec.Code)
		}
		return rec.Body.String()
	}

	unfiltered := get("/consumables")
	udoc := semtest.ParseHTML(t, unfiltered)
	if udoc.Find(".cons-house").Length() != 1 {
		t.Errorf("unfiltered .cons-house count = %d, want 1", udoc.Find(".cons-house").Length())
	}
	if udoc.Find("table.consumables-table.grid").Length() != 1 {
		t.Errorf("consumables table.grid count = %d, want 1", udoc.Find("table.consumables-table.grid").Length())
	}
	form := udoc.Find("form.bfilters")
	if form.AttrOr("hx-target", "") != "#browse-results" || form.AttrOr("hx-swap", "") != "outerHTML" || form.AttrOr("hx-get", "") != "/consumables" {
		t.Errorf("form.bfilters htmx contract changed: %v", form.Nodes)
	}
	if udoc.Find("form.bfilters a.bf-clear").Length() != 0 {
		t.Error("unfiltered form must not render Clear filters anchor")
	}
	if udoc.Find("details.prov-drawer").Length() != 0 {
		t.Error("unfiltered page must not render prov-drawer")
	}

	filtered := get("/consumables?quality=1")
	fdoc := semtest.ParseHTML(t, filtered)
	clear := fdoc.Find("form.bfilters a.bf-clear")
	if clear.Length() != 1 {
		t.Fatalf("filtered clear anchor count = %d, want 1", clear.Length())
	}
	for _, want := range [][2]string{
		{"href", "/consumables"},
		{"hx-get", "/consumables"},
		{"hx-target", form.AttrOr("hx-target", "")},
		{"hx-swap", form.AttrOr("hx-swap", "")},
		{"hx-push-url", "true"},
	} {
		if got := clear.AttrOr(want[0], ""); got != want[1] {
			t.Errorf("a.bf-clear %s = %q, want %q", want[0], got, want[1])
		}
	}
	if !strings.Contains(filtered, "of <strong>120</strong> results") {
		t.Error("filtered count line missing of <strong>N</strong> results")
	}
}
