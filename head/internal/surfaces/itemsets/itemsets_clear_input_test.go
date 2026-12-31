package itemsets

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func newItemsetsTestRouter(q Querier) http.Handler {
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
		})
	}
	return platform.NewRouterWithPinger(nil, mw, Routes())
}

func itemsetsSampleQuerier() *stubQuerier {
	return &stubQuerier{
		meta:   oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:   []oracle2.ItemSetBrowseRow{{ID: "1001", Name: "Duskweave", MemberCount: 2, IconID: int64Ptr(132724)}},
		total:  1,
		skills: []int64{197},
	}
}

func TestBrowseSkillFilterValidation(t *testing.T) {
	router := newItemsetsTestRouter(itemsetsSampleQuerier())
	cases := []struct {
		target string
		want   int
	}{
		{target: "/item-sets?skill=abc", want: http.StatusBadRequest},
		{target: "/item-sets?skill=zzz", want: http.StatusBadRequest},
		{target: "/item-sets?skill=", want: http.StatusOK},
		{target: "/item-sets?skill=0", want: http.StatusOK},
		{target: "/item-sets?skill=197", want: http.StatusOK},
		{target: "/item-sets?class=wizard", want: http.StatusBadRequest},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("GET %s status = %d, want %d", tc.target, rec.Code, tc.want)
		}
	}
}

func TestBrowseClearFiltersSlotAndOOB(t *testing.T) {
	router := newItemsetsTestRouter(itemsetsSampleQuerier())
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
	rec := get("/item-sets", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /item-sets status = %d, want 200", rec.Code)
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
	rec = get("/item-sets?skill=197", false)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /item-sets?skill=197 status = %d, want 200", rec.Code)
	}
	doc = semtest.ParseHTML(t, rec.Body.String())
	slot = doc.Find("form.bfilters #bf-clear-slot")
	if slot.Length() != 1 {
		t.Fatalf("filtered page form slot count = %d, want 1", slot.Length())
	}
	clear := slot.Find(`a.bf-clear[href="/item-sets"]`)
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
	rec = get("/item-sets?skill=197", true)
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
	if oob.Find(`a.bf-clear[href="/item-sets"]`).Length() != 1 {
		t.Error("HX partial OOB slot missing Clear filters anchor")
	}
	if !strings.Contains(body, `<a class="bf-clear link link-hover text-xs text-base-content/70 pb-1" href="/item-sets">Clear filters</a>`) {
		t.Error("HX partial raw body missing server-rendered Clear filters markup")
	}

	// Unfiltered HX partial: OOB carrier is empty (clears slot, no anchor).
	rec = get("/item-sets", true)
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
