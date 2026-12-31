package layerindex

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestEscapeLikeWildcards(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{"all metacharacters", `a%b_c\d`, `a\%b\_c\\d`},
		{"plain name", "Bouden", "Bouden"},
		{"empty", "", ""},
		{"only percent", "%", `\%`},
		{"only underscore", "_", `\_`},
		{"only backslash", `\`, `\\`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := escapeLikeWildcards(tc.in); got != tc.want {
				t.Errorf("escapeLikeWildcards(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestLayerIndexFilterEnumValidation pins the HTML 400 invalid_filter contract
// for unknown tier and out-of-range zone enum values while valid options stay
// 200 (and the offline /rares?zone=17 stub path stays 200).
func TestLayerIndexFilterEnumValidation(t *testing.T) {
	trainerStore := &filterFakeStore{trainers: makeTrainers(30)}
	for _, tc := range []struct {
		target  string
		want    int
		bodyHas string
	}{
		{"/trainers?tier=bogus", http.StatusBadRequest, "invalid_filter"},
		{"/trainers?tier=ZZZ", http.StatusBadRequest, "invalid_filter"},
		{"/trainers?tier=EG", http.StatusOK, ""},
		{"/trainers?tier=EG%2Bcjber", http.StatusOK, ""},
		{"/trainers?tier=cjber", http.StatusOK, ""},
		{"/trainers?zone=0", http.StatusBadRequest, "invalid_filter"},
		{"/trainers?zone=99999", http.StatusBadRequest, "invalid_filter"},
		{"/trainers?zone=abc", http.StatusBadRequest, "invalid_filter"},
	} {
		rec := layerGet(handleTrainers, trainerStore, tc.target)
		if rec.Code != tc.want {
			t.Errorf("GET %s status = %d, want %d; body = %.200s", tc.target, rec.Code, tc.want, rec.Body.String())
			continue
		}
		if tc.bodyHas != "" && !strings.Contains(rec.Body.String(), tc.bodyHas) {
			t.Errorf("GET %s body missing %q: %.200s", tc.target, tc.bodyHas, rec.Body.String())
		}
	}

	rareStore := rareTestQuerier()
	for _, tc := range []struct {
		target  string
		want    int
		bodyHas string
	}{
		{"/rares?zone=abc", http.StatusBadRequest, "invalid_filter"},
		{"/rares?zone=unknown", http.StatusBadRequest, "invalid_filter"},
		{"/rares?zone=0", http.StatusBadRequest, "invalid_filter"},
		{"/rares?zone=-999", http.StatusBadRequest, "invalid_filter"},
		{"/rares?zone=99999", http.StatusBadRequest, "invalid_filter"},
		{"/rares?zone=17", http.StatusOK, ""},
	} {
		rec := rareGet(rareStore, tc.target)
		if rec.Code != tc.want {
			t.Errorf("GET %s status = %d, want %d; body = %.200s", tc.target, rec.Code, tc.want, rec.Body.String())
			continue
		}
		if tc.bodyHas != "" && !strings.Contains(rec.Body.String(), tc.bodyHas) {
			t.Errorf("GET %s body missing %q: %.200s", tc.target, tc.bodyHas, rec.Body.String())
		}
	}
}

func rareIndexHXGet(store RareQuerier, target string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if store != nil {
		req = req.WithContext(WithRareQuerier(req.Context(), store))
	}
	req.Header.Set("HX-Request", "true")
	rec := httptest.NewRecorder()
	handleRareIndex(rec, req)
	return rec
}

// TestLayerIndexClearSlotOOB pins the /vendors, /trainers, and /rares
// Clear-filters contract: the form always carries a stable #bf-clear-slot
// wrapper whose Clear link is rendered only when filters are active, and every
// HX-Request fragment carries an out-of-band carrier refreshing that slot.
func TestLayerIndexClearSlotOOB(t *testing.T) {
	type route struct {
		name     string
		base     string
		filtered string
		full     func(target string) *httptest.ResponseRecorder
		hx       func(target string) *httptest.ResponseRecorder
	}
	indexStore := &filterFakeStore{
		vendors:  makeVendors(12),
		trainers: makeTrainers(12),
	}
	vendorsHX := func(target string) *httptest.ResponseRecorder {
		return layerGetHX(handleVendors, indexStore, target, true)
	}
	trainersHX := func(target string) *httptest.ResponseRecorder {
		return layerGetHX(handleTrainers, indexStore, target, true)
	}
	rareStore := rareTestQuerier()
	raresHX := func(target string) *httptest.ResponseRecorder {
		return rareIndexHXGet(rareStore, target)
	}
	routes := []route{
		{
			name: "vendors", base: "/vendors", filtered: "/vendors?q=Blacksmith",
			full: func(target string) *httptest.ResponseRecorder { return layerGet(handleVendors, indexStore, target) },
			hx:   vendorsHX,
		},
		{
			name: "trainers", base: "/trainers", filtered: "/trainers?tier=EG",
			full: func(target string) *httptest.ResponseRecorder { return layerGet(handleTrainers, indexStore, target) },
			hx:   trainersHX,
		},
		{
			name: "rares", base: "/rares", filtered: "/rares?q=Rare+1",
			full: func(target string) *httptest.ResponseRecorder { return rareGet(rareStore, target) },
			hx:   raresHX,
		},
	}
	for _, rt := range routes {
		t.Run(rt.name, func(t *testing.T) {
			// Unfiltered full page: stable slot wrapper, no Clear link.
			rec := rt.full(rt.base)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want 200", rt.base, rec.Code)
			}
			doc := semtest.ParseHTML(t, rec.Body.String())
			if n := doc.Find("form.bfilters #bf-clear-slot").Length(); n != 1 {
				t.Errorf("GET %s form.bfilters #bf-clear-slot count = %d, want 1", rt.base, n)
			}
			if n := doc.Find("form.bfilters a.bf-clear").Length(); n != 0 {
				t.Errorf("GET %s unfiltered form.bfilters a.bf-clear count = %d, want 0", rt.base, n)
			}
			if n := doc.Find("#bf-clear-slot").Length(); n != 1 {
				t.Errorf("GET %s full page #bf-clear-slot count = %d, want 1", rt.base, n)
			}

			// Filtered full page: Clear link inside the slot with the base href.
			frec := rt.full(rt.filtered)
			if frec.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want 200", rt.filtered, frec.Code)
			}
			fdoc := semtest.ParseHTML(t, frec.Body.String())
			link := fdoc.Find(`form.bfilters #bf-clear-slot a.bf-clear[href="` + rt.base + `"]`)
			if link.Length() != 1 {
				t.Errorf(`GET %s form.bfilters #bf-clear-slot a.bf-clear[href=%q] count = %d, want 1`, rt.filtered, rt.base, link.Length())
			} else if got := strings.TrimSpace(link.Text()); got != "Clear filters" {
				t.Errorf("GET %s Clear filters text = %q", rt.filtered, got)
			}
			if n := fdoc.Find("#bf-clear-slot").Length(); n != 1 {
				t.Errorf("GET %s full page #bf-clear-slot count = %d, want 1", rt.filtered, n)
			}

			// Filtered HX fragment: one #browse-results and an OOB carrier link.
			hrec := rt.hx(rt.filtered)
			if hrec.Code != http.StatusOK {
				t.Fatalf("HX GET %s status = %d, want 200", rt.filtered, hrec.Code)
			}
			hbody := hrec.Body.String()
			if strings.Contains(hbody, "<html") || strings.Contains(hbody, "<!DOCTYPE") {
				t.Errorf("HX GET %s rendered the full shell", rt.filtered)
			}
			if n := strings.Count(hbody, `id="browse-results"`); n != 1 {
				t.Errorf("HX GET %s #browse-results count = %d, want 1", rt.filtered, n)
			}
			hdoc := semtest.ParseHTML(t, hbody)
			oob := hdoc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`)
			if oob.Length() != 1 {
				t.Fatalf(`HX GET %s OOB #bf-clear-slot[hx-swap-oob="innerHTML"] count = %d, want 1`, rt.filtered, oob.Length())
			}
			if n := oob.Find(`a.bf-clear[href="` + rt.base + `"]`).Length(); n != 1 {
				t.Errorf("HX GET %s OOB a.bf-clear[href=%q] count = %d, want 1", rt.filtered, rt.base, n)
			}
			if want := `<a class="bf-clear" href="` + rt.base + `">Clear filters</a>`; !strings.Contains(hbody, want) {
				t.Errorf("HX GET %s OOB link markup missing %q", rt.filtered, want)
			}

			// Unfiltered HX fragment: carrier present with no anchor.
			uhrec := rt.hx(rt.base)
			if uhrec.Code != http.StatusOK {
				t.Fatalf("HX GET %s status = %d, want 200", rt.base, uhrec.Code)
			}
			uhbody := uhrec.Body.String()
			if n := strings.Count(uhbody, `id="browse-results"`); n != 1 {
				t.Errorf("HX GET %s #browse-results count = %d, want 1", rt.base, n)
			}
			uhdoc := semtest.ParseHTML(t, uhbody)
			uoob := uhdoc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`)
			if uoob.Length() != 1 {
				t.Fatalf(`HX GET %s OOB #bf-clear-slot[hx-swap-oob="innerHTML"] count = %d, want 1`, rt.base, uoob.Length())
			}
			if n := uoob.Find("a").Length(); n != 0 {
				t.Errorf("HX GET %s unfiltered OOB slot contains %d <a>, want 0", rt.base, n)
			}
		})
	}
}
