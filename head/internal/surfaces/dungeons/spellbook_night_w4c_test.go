package dungeons

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func w4cVaryHasHX(rec *httptest.ResponseRecorder) bool {
	for _, v := range rec.Header().Values("Vary") {
		for _, tok := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), "HX-Request") {
				return true
			}
		}
	}
	return false
}

func w4cAssertAnchorsResolveAndIDsUnique(t *testing.T, doc *goquery.Document) {
	t.Helper()
	ids := map[string]bool{}
	doc.Find("[id]").Each(func(_ int, s *goquery.Selection) {
		id := s.AttrOr("id", "")
		if id == "" {
			return
		}
		if ids[id] {
			t.Errorf("duplicate DOM id %q on rendered page", id)
		}
		ids[id] = true
	})
	checked := 0
	doc.Find(`a[href^="#"]`).Each(func(_ int, s *goquery.Selection) {
		href := s.AttrOr("href", "")
		frag := strings.TrimPrefix(href, "#")
		if frag == "" {
			t.Errorf("empty fragment href %q", href)
			return
		}
		checked++
		if !ids[frag] {
			t.Errorf("fragment link %q has no matching id in DOM", href)
		}
	})
	if checked == 0 {
		t.Error("expected at least one in-page fragment anchor (skip link) to validate")
	}
}

func w4cAssertNoProvDrawerMarkup(t *testing.T, doc *goquery.Document) {
	t.Helper()
	if doc.Find(".prov-drawer, details.prov-drawer").Length() != 0 {
		t.Error("prov-drawer element present in rendered DOM")
	}
	clone := doc.Clone()
	clone.Find("style, script").Remove()
	inner, err := clone.Html()
	if err != nil {
		t.Fatalf("serialize page body: %v", err)
	}
	if strings.Contains(inner, "prov-drawer") {
		t.Error("prov-drawer markup/class string present outside <style>/<script>")
	}
}

func w4cAssertHXTargetFormsSwapOuter(t *testing.T, doc *goquery.Document) {
	t.Helper()
	n := 0
	doc.Find(`form[hx-target="#browse-results"]`).Each(func(_ int, f *goquery.Selection) {
		n++
		if got := f.AttrOr("hx-swap", ""); got != "outerHTML" {
			t.Errorf("form hx-target=#browse-results hx-swap = %q, want outerHTML", got)
		}
	})
	if n == 0 {
		t.Error("expected at least one form[hx-target=\"#browse-results\"] on browse page")
	}
}

func TestSpellbookNightW4CDungeonsHouseContracts(t *testing.T) {
	q := &stubQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:  []oracle2.DungeonBrowseRow{{ID: "36", Name: "Deadmines", InstanceType: "dungeon", EncounterCount: int64Ptr(8)}, {ID: "728", Name: "Uldaman", InstanceType: "dungeon", EncounterCount: int64Ptr(2)}},
		total: 2,
		types: []string{"dungeon", "raid"},
	}

	for _, tc := range []struct {
		target string
		hx     bool
	}{{"/dungeons", false}, {"/dungeons?type=dungeon", false}} {
		rec := w4cDgBrowse(q, tc.target, tc.hx)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", tc.target, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		if doc.Find("table.results.grid").Length() != 1 {
			t.Errorf("GET %s table.results.grid count = %d, want 1 (grid layered on results)", tc.target, doc.Find("table.results.grid").Length())
		}
		form := doc.Find("form.bfilters")
		if !form.HasClass("filters") {
			t.Errorf("form.bfilters missing house filters class: class=%q", form.AttrOr("class", ""))
		}
		w4cAssertHXTargetFormsSwapOuter(t, doc)
		h1 := doc.Find("main h1").First()
		if strings.TrimSpace(h1.Text()) != "Dungeons" {
			t.Errorf("browse h1 = %q, want Dungeons", h1.Text())
		}
		if h1.Next().HasClass("krow") == false {
			t.Errorf("browse .krow dateline must immediately follow <h1>")
		}
		w4cAssertNoProvDrawerMarkup(t, doc)
		w4cAssertAnchorsResolveAndIDsUnique(t, doc)
	}

	frec := w4cDgBrowse(q, "/dungeons?type=dungeon", false)
	fdoc := semtest.ParseHTML(t, frec.Body.String())
	clear := fdoc.Find(`form.bfilters #bf-clear-slot a.bf-clear`)
	if clear.Length() != 1 {
		t.Fatalf("filtered form a.bf-clear count = %d, want 1", clear.Length())
	}
	for attr, want := range map[string]string{
		"href":        "/dungeons",
		"hx-get":      "/dungeons",
		"hx-target":   "#browse-results",
		"hx-swap":     "outerHTML",
		"hx-push-url": "true",
	} {
		if got := clear.AttrOr(attr, ""); got != want {
			t.Errorf("form a.bf-clear %s = %q, want %q", attr, got, want)
		}
	}
	if got := strings.TrimSpace(clear.Text()); got != "Clear filters" {
		t.Errorf("form a.bf-clear text = %q, want Clear filters", got)
	}

	// Detail page rendered through the real handler.
	dq := &stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rec:  deadminesStubRec(),
	}
	drec := newDetailReq(t, "/dungeons/36", dq)
	if drec.Code != http.StatusOK {
		t.Fatalf("GET /dungeons/36 status = %d, want 200", drec.Code)
	}
	ddoc := semtest.ParseHTML(t, drec.Body.String())
	if dh1 := ddoc.Find("main h1"); dh1.Length() != 1 || strings.TrimSpace(dh1.Text()) != "Deadmines" {
		t.Fatalf("detail h1 = %q (count %d), want single Deadmines", ddoc.Find("main h1").Text(), dh1.Length())
	} else if !dh1.Next().HasClass("krow") {
		t.Error("detail .krow dateline must immediately follow <h1> (no eyebrow above h1)")
	}
	if ddoc.Find("details[open]").Length() != 0 {
		t.Error("detail provenance/fields drawers must stay closed by default")
	}
	w4cAssertNoProvDrawerMarkup(t, ddoc)
	w4cAssertAnchorsResolveAndIDsUnique(t, ddoc)
}

func TestSpellbookNightW4CDungeonsHXCacheHeaders(t *testing.T) {
	q := &stubQuerier{
		meta:  oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 573612},
		rows:  []oracle2.DungeonBrowseRow{{ID: "36", Name: "Deadmines", InstanceType: "dungeon", EncounterCount: int64Ptr(8)}},
		total: 3,
		types: []string{"dungeon", "raid"},
	}
	for _, target := range []string{"/dungeons?type=dungeon", "/dungeons?page=99999"} {
		rec := w4cDgBrowse(q, target, true)
		if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
			t.Fatalf("HX GET %s status = %d", target, rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
			t.Errorf("HX GET %s Cache-Control = %q, want no-store", target, cc)
		}
		if !w4cVaryHasHX(rec) {
			t.Errorf("HX GET %s missing Vary: HX-Request (Vary=%q)", target, rec.Header().Values("Vary"))
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		if doc.Find("#browse-results").Length() != 1 {
			t.Errorf("HX GET %s #browse-results count = %d, want 1", target, doc.Find("#browse-results").Length())
		}
	}
	full := w4cDgBrowse(q, "/dungeons?type=dungeon", false)
	if !w4cVaryHasHX(full) {
		t.Errorf("full-page GET /dungeons missing Vary: HX-Request")
	}
}

func w4cDgBrowse(q Querier, target string, hx bool) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if hx {
		req.Header.Set("HX-Request", "true")
	}
	req = req.WithContext(WithQuerier(req.Context(), q))
	rec := httptest.NewRecorder()
	handleBrowse(rec, req)
	return rec
}
