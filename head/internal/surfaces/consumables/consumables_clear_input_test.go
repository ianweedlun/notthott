package consumables

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestEscapeLikeQueryConsumables(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{in: "a%b_c\\d", want: `a\%b\_c\\d`},
		{in: "heal", want: "heal"},
		{in: `\`, want: `\\`},
		{in: "%", want: `\%`},
		{in: "_", want: `\_`},
		{in: "%_%", want: `\%\_\%`},
	}
	for _, tc := range cases {
		if got := escapeLikeQuery(tc.in); got != tc.want {
			t.Errorf("escapeLikeQuery(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
	if got := likeNameSQL("$1"); got != `name ILIKE $1 ESCAPE '\'` {
		t.Errorf("likeNameSQL($1) = %q, want escaped ILIKE clause", got)
	}
}

func TestBrowseEscapedWildcardQueryReachesQuerier(t *testing.T) {
	q := sampleQuerier()
	router := newTestRouter(q)
	for _, tc := range []struct {
		target string
		want   string
	}{
		{target: "/consumables?q=%25", want: "%"},
		{target: "/consumables?q=_", want: "_"},
		{target: "/consumables?q=heal", want: "heal"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", tc.target, rec.Code)
		}
		if q.lastFilt.Query != tc.want {
			t.Errorf("GET %s parsed q = %q, want %q", tc.target, q.lastFilt.Query, tc.want)
		}
	}
}

func TestBrowseClearFiltersSlotAndOOB(t *testing.T) {
	router := newTestRouter(sampleQuerier())
	get := func(target string, hx bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if hx {
			req.Header.Set("HX-Request", "true")
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	// Unfiltered full page: stable wrapper exists, no Clear filters anchor.
	rec := get("/consumables", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /consumables status = %d, want 200", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	if doc.Find("#bf-clear-slot").Length() != 1 {
		t.Fatalf("unfiltered page #bf-clear-slot count = %d, want 1", doc.Find("#bf-clear-slot").Length())
	}
	if doc.Find("form.bfilters a.bf-clear").Length() != 0 {
		t.Errorf("unfiltered page form.bfilters a.bf-clear count = %d, want 0", doc.Find("form.bfilters a.bf-clear").Length())
	}
	slot := doc.Find("form.bfilters #bf-clear-slot")
	if style, _ := slot.Attr("style"); !strings.Contains(style, "display:contents") {
		t.Errorf("unfiltered slot style = %q, want display:contents", style)
	}

	// Active filter full page: anchor lives inside the stable slot.
	rec = get("/consumables?quality=1", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /consumables?quality=1 status = %d, want 200", rec.Code)
	}
	doc = semtest.ParseHTML(t, rec.Body.String())
	slot = doc.Find("form.bfilters #bf-clear-slot")
	if slot.Length() != 1 {
		t.Fatalf("filtered page form slot count = %d, want 1", slot.Length())
	}
	clear := slot.Find(`a.bf-clear[href="/consumables"]`)
	if clear.Length() != 1 {
		t.Fatalf("filtered page slot anchor count = %d, want 1", clear.Length())
	}
	if got := strings.TrimSpace(clear.Text()); got != "Clear filters" {
		t.Errorf("clear anchor text = %q, want Clear filters", got)
	}
	if doc.Find("form.bfilters a.bf-clear").Length() != 1 {
		t.Errorf("filtered page form.bfilters a.bf-clear count = %d, want 1", doc.Find("form.bfilters a.bf-clear").Length())
	}

	// Active filter HX partial: OOB carrier updates the form slot server-side.
	rec = get("/consumables?quality=1", true)
	body := rec.Body.String()
	if strings.Contains(body, "<!DOCTYPE html>") {
		t.Error("HX fragment unexpectedly rendered full document")
	}
	doc = semtest.ParseHTML(t, body)
	if doc.Find("#browse-results").Length() != 1 {
		t.Errorf("HX partial #browse-results count = %d, want 1", doc.Find("#browse-results").Length())
	}
	oob := doc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`)
	if oob.Length() != 1 {
		t.Fatalf("HX partial OOB slot count = %d, want 1", oob.Length())
	}
	if oob.Find(`a.bf-clear[href="/consumables"]`).Length() != 1 {
		t.Error("HX partial OOB slot missing Clear filters anchor")
	}
	if !strings.Contains(body, `<a class="bf-clear link link-hover text-xs text-base-content/70 pb-1" href="/consumables" hx-get="/consumables" hx-target="#browse-results" hx-swap="outerHTML" hx-push-url="true">Clear filters</a>`) {
		t.Error("HX partial raw body missing server-rendered Clear filters markup")
	}

	// Unfiltered HX partial: OOB carrier is empty (clears slot, no anchor).
	rec = get("/consumables", true)
	body = rec.Body.String()
	doc = semtest.ParseHTML(t, body)
	if doc.Find("a.bf-clear").Length() != 0 {
		t.Errorf("unfiltered HX partial a.bf-clear count = %d, want 0", doc.Find("a.bf-clear").Length())
	}
	oob = doc.Find(`#bf-clear-slot[hx-swap-oob="innerHTML"]`)
	if oob.Length() != 1 {
		t.Fatalf("unfiltered HX partial OOB slot count = %d, want 1", oob.Length())
	}
	if oob.Find("a").Length() != 0 {
		t.Error("unfiltered HX partial OOB slot must be empty (no anchor)")
	}
}
