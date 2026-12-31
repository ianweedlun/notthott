package layerindex

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestLayerIndexHtmxSwapOuterHTMLAndFragment pins the layer-index browse
// filter contract: every rendered element targeting #browse-results must swap
// outerHTML (the HX-Request response is the outer <div id="browse-results">
// fragment, so the innerHTML default nests duplicate ids), and the HX-Request
// response still returns that fragment without the page shell.
func TestLayerIndexHtmxSwapOuterHTMLAndFragment(t *testing.T) {
	store := &filterFakeStore{
		vendors:  makeVendors(10),
		trainers: makeTrainers(10),
	}
	for _, tc := range []struct {
		name    string
		path    string
		handler http.HandlerFunc
	}{
		{"vendors", "/vendors", handleVendors},
		{"trainers", "/trainers", handleTrainers},
	} {
		rec := layerGet(tc.handler, store, tc.path)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", tc.path, rec.Code)
		}
		assertLayerBrowseTargetsOuterHTML(t, tc.path, semtest.ParseHTML(t, rec.Body.String()))

		hrec := layerGetHX(tc.handler, store, tc.path+"?q=a", true)
		if hrec.Code != http.StatusOK {
			t.Fatalf("HX GET %s status = %d, want 200", tc.path, hrec.Code)
		}
		assertLayerHXFragment(t, tc.path, hrec.Body.String())
	}

	// /rares
	rareStore := rareTestQuerier()
	rareReq := httptest.NewRequest(http.MethodGet, "/rares", nil)
	rareReq = rareReq.WithContext(WithRareQuerier(rareReq.Context(), rareStore))
	rareRec := httptest.NewRecorder()
	handleRareIndex(rareRec, rareReq)
	if rareRec.Code != http.StatusOK {
		t.Fatalf("GET /rares status = %d, want 200", rareRec.Code)
	}
	assertLayerBrowseTargetsOuterHTML(t, "/rares", semtest.ParseHTML(t, rareRec.Body.String()))

	rareHX := httptest.NewRequest(http.MethodGet, "/rares?q=Rare", nil)
	rareHX = rareHX.WithContext(WithRareQuerier(rareHX.Context(), rareStore))
	rareHX.Header.Set("HX-Request", "true")
	rareHXRec := httptest.NewRecorder()
	handleRareIndex(rareHXRec, rareHX)
	if rareHXRec.Code != http.StatusOK {
		t.Fatalf("HX GET /rares status = %d, want 200", rareHXRec.Code)
	}
	assertLayerHXFragment(t, "/rares", rareHXRec.Body.String())

	// /trainers/in_place (renderInPlace is the exact handler output path).
	vm := InPlaceVM{
		Meta:     render.PageMeta{Title: "In-place trainers"},
		Title:    "In-place trainers",
		Lead:     "test",
		Total:    1,
		Page:     1,
		PageSize: 20,
	}
	ipRec := httptest.NewRecorder()
	renderInPlace(ipRec, httptest.NewRequest(http.MethodGet, "/trainers/in_place", nil), vm)
	assertLayerBrowseTargetsOuterHTML(t, "/trainers/in_place", semtest.ParseHTML(t, ipRec.Body.String()))

	ipHX := httptest.NewRequest(http.MethodGet, "/trainers/in_place", nil)
	ipHX.Header.Set("HX-Request", "true")
	ipHXRec := httptest.NewRecorder()
	renderInPlace(ipHXRec, ipHX, vm)
	assertLayerHXFragment(t, "/trainers/in_place", ipHXRec.Body.String())
}

func assertLayerBrowseTargetsOuterHTML(t *testing.T, path string, doc *goquery.Document) {
	t.Helper()
	targets := doc.Find(`[hx-target]`)
	if targets.Length() == 0 {
		t.Errorf("GET %s rendered no [hx-target] element", path)
		return
	}
	targets.Each(func(_ int, s *goquery.Selection) {
		target, _ := s.Attr("hx-target")
		if target != "#browse-results" {
			t.Errorf("GET %s unexpected hx-target %q", path, target)
			return
		}
		if swap, _ := s.Attr("hx-swap"); swap != "outerHTML" {
			t.Errorf("GET %s [hx-target=\"#browse-results\"] element hx-swap = %q, want outerHTML", path, swap)
		}
	})
}

func assertLayerHXFragment(t *testing.T, path, body string) {
	t.Helper()
	if strings.Contains(body, "<html") || strings.Contains(body, "<!DOCTYPE") {
		t.Errorf("HX GET %s rendered the full shell", path)
	}
	if n := strings.Count(body, `id="browse-results"`); n != 1 {
		t.Errorf("HX GET %s #browse-results count = %d, want 1", path, n)
	}
}
