package layerindex

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

const historySyncMarker = "/* filter-history-sync */"

// TestLayerIndexHistorySyncFullPageOnly pins that the URL->form history-sync
// script is rendered exactly once on the full /vendors, /trainers, and /rares
// pages and never in the HX-Request fragment (so swaps cannot duplicate it).
func TestLayerIndexHistorySyncFullPageOnly(t *testing.T) {
	indexStore := &filterFakeStore{
		vendors:  makeVendors(12),
		trainers: makeTrainers(12),
	}
	rareStore := rareTestQuerier()

	type route struct {
		name     string
		base     string
		filtered string
		full     func(target string) *httptest.ResponseRecorder
		hx       func(target string) *httptest.ResponseRecorder
	}
	routes := []route{
		{
			name: "vendors", base: "/vendors", filtered: "/vendors?q=zz",
			full: func(target string) *httptest.ResponseRecorder { return layerGet(handleVendors, indexStore, target) },
			hx: func(target string) *httptest.ResponseRecorder {
				return layerGetHX(handleVendors, indexStore, target, true)
			},
		},
		{
			name: "trainers", base: "/trainers", filtered: "/trainers?q=zz",
			full: func(target string) *httptest.ResponseRecorder { return layerGet(handleTrainers, indexStore, target) },
			hx: func(target string) *httptest.ResponseRecorder {
				return layerGetHX(handleTrainers, indexStore, target, true)
			},
		},
		{
			name: "rares", base: "/rares", filtered: "/rares?q=Rare+1",
			full: func(target string) *httptest.ResponseRecorder { return rareGet(rareStore, target) },
			hx:   func(target string) *httptest.ResponseRecorder { return rareIndexHXGet(rareStore, target) },
		},
	}
	for _, rt := range routes {
		t.Run(rt.name, func(t *testing.T) {
			for _, target := range []string{rt.base, rt.filtered} {
				rec := rt.full(target)
				if rec.Code != http.StatusOK {
					t.Fatalf("GET %s status = %d, want 200", target, rec.Code)
				}
				body := rec.Body.String()
				if n := strings.Count(body, historySyncMarker); n != 1 {
					t.Errorf("GET %s history-sync marker count = %d, want 1", target, n)
				}
				doc := semtest.ParseHTML(t, body)
				if n := doc.Find("form.bfilters").Length(); n != 1 {
					t.Errorf("GET %s form.bfilters count = %d, want 1", target, n)
				}
				if n := doc.Find("form.bfilters #bf-clear-slot").Length(); n != 1 {
					t.Errorf("GET %s form.bfilters #bf-clear-slot count = %d, want 1", target, n)
				}
			}

			hrec := rt.hx(rt.filtered)
			if hrec.Code != http.StatusOK {
				t.Fatalf("HX GET %s status = %d, want 200", rt.filtered, hrec.Code)
			}
			hbody := hrec.Body.String()
			if n := strings.Count(hbody, historySyncMarker); n != 0 {
				t.Errorf("HX GET %s history-sync marker count = %d, want 0", rt.filtered, n)
			}
			hdoc := semtest.ParseHTML(t, hbody)
			if n := hdoc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`).Length(); n != 1 {
				t.Errorf(`HX GET %s OOB #bf-clear-slot[hx-swap-oob="innerHTML"] count = %d, want 1`, rt.filtered, n)
			}
		})
	}
}
