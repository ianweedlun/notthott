package search

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

// htmxChromeQuerier echoes the requested query and returns a small ranked hit
// set so tab counts and hrefs follow the current query like the live store.
type htmxChromeQuerier struct {
	hitsByQuery map[string][]oracle2.SearchHit
}

func (m htmxChromeQuerier) QueryBuildMeta(_ context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 380319}, nil
}

func (m htmxChromeQuerier) SearchEntities(_ context.Context, query, kindFilter string, limit int) (oracle2.SearchResponse, error) {
	resp := oracle2.SearchResponse{
		Query:      query,
		KindFilter: kindFilter,
		LiveKinds:  []string{"item", "spell", "quest", "npc", "object", "zone"},
	}
	if hits, ok := m.hitsByQuery[query]; ok {
		resp.Hits = hits
	} else if query != "" {
		// Default so any query still yields a small known hit set.
		resp.Hits = m.hitsByQuery["Stormwind"]
	}
	return resp, nil
}

func newHTMXChromeQuerier() htmxChromeQuerier {
	return htmxChromeQuerier{hitsByQuery: map[string][]oracle2.SearchHit{
		"Jitters": {
			{Kind: "item", ID: "1", Name: "Jitters", Href: "/items/1"},
		},
		"Stormwind": {
			{Kind: "item", ID: "2", Name: "Stormwind", Href: "/items/2"},
			{Kind: "spell", ID: "3", Name: "Stormwind Spell", Href: "/spells/3"},
		},
		"Frostbolt": {
			{Kind: "spell", ID: "116", Name: "Frostbolt", Href: "/spells/116"},
		},
	}}
}

func searchHTMXRequest(t *testing.T, target string, hx bool) (*httptest.ResponseRecorder, string) {
	t.Helper()
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if hx {
		req.Header.Set("HX-Request", "true")
	}
	req = req.WithContext(WithQuerier(req.Context(), newHTMXChromeQuerier()))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s status = %d, want 200", target, rec.Code)
	}
	return rec, rec.Body.String()
}

func TestSearchFullPageHasChromeSlotsAndHiddenQuery(t *testing.T) {
	_, body := searchHTMXRequest(t, "/search?q=Stormwind", false)
	doc := parseSearchDoc(t, body)

	if n := doc.Find("form nav.kind-tabs").Length(); n != 0 {
		t.Fatalf("nav.kind-tabs inside <form> count = %d, want 0", n)
	}
	if n := doc.Find("nav.kind-tabs a.ktab").Length(); n != 7 {
		t.Fatalf("kind tabs = %d, want 7", n)
	}
	if n := doc.Find("#search-kind-tabs-slot nav.kind-tabs").Length(); n != 1 {
		t.Fatalf("#search-kind-tabs-slot nav.kind-tabs count = %d, want 1", n)
	}
	hidden := doc.Find(`#search-kind-form #search-hidden-q-slot input[type="hidden"][name="q"]`)
	if hidden.Length() != 1 {
		t.Fatalf("hidden q input inside #search-hidden-q-slot count = %d, want 1", hidden.Length())
	}
	if v, _ := hidden.Attr("value"); v != "Stormwind" {
		t.Fatalf("hidden q value = %q, want Stormwind", v)
	}
	if n := strings.Count(body, `id="search-results"`); n != 1 {
		t.Fatalf(`id="search-results" count = %d, want 1`, n)
	}

	// Empty /search keeps the slots so a later htmx OOB swap has targets.
	_, emptyBody := searchHTMXRequest(t, "/search", false)
	emptyDoc := parseSearchDoc(t, emptyBody)
	if n := emptyDoc.Find("#search-kind-tabs-slot").Length(); n != 1 {
		t.Fatalf("empty page #search-kind-tabs-slot count = %d, want 1", n)
	}
	if n := emptyDoc.Find("#search-kind-tabs-slot nav.kind-tabs").Length(); n != 0 {
		t.Fatalf("empty page kind tabs count = %d, want 0", n)
	}
	if n := emptyDoc.Find("#search-kind-form #search-hidden-q-slot").Length(); n != 1 {
		t.Fatalf("empty page #search-hidden-q-slot count = %d, want 1", n)
	}
	if n := emptyDoc.Find(`#search-kind-form #search-hidden-q-slot input[name="q"]`).Length(); n != 0 {
		t.Fatalf("empty page hidden q input count = %d, want 0", n)
	}
}

func TestSearchHTMXResponseSyncsKindTabsAndHiddenQuery(t *testing.T) {
	rec, body := searchHTMXRequest(t, "/search?q=Stormwind", true)

	if got := rec.Header().Get("HX-Push-Url"); got != "/search?q=Stormwind" {
		t.Fatalf("HX-Push-Url = %q, want /search?q=Stormwind", got)
	}
	if strings.Contains(body, "Jitters") {
		t.Fatal("partial body must not carry a stale Jitters query")
	}
	if strings.Contains(body, "<script") {
		t.Fatal("SearchResults partial (HTMX target) must contain 0 script tags")
	}
	if n := strings.Count(body, `id="search-results"`); n != 1 {
		t.Fatalf(`id="search-results" count = %d, want 1`, n)
	}

	doc := parseSearchDoc(t, body)
	tabsSlot := doc.Find(`#search-kind-tabs-slot[hx-swap-oob="innerHTML"]`)
	if tabsSlot.Length() != 1 {
		t.Fatalf("OOB tabs slot count = %d, want 1", tabsSlot.Length())
	}
	tabs := tabsSlot.Find("nav.kind-tabs a.ktab")
	if tabs.Length() != 7 {
		t.Fatalf("OOB kind tabs = %d, want 7", tabs.Length())
	}
	tabs.Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if !strings.Contains(href, "q=Stormwind") {
			t.Errorf("OOB tab href = %q, want q=Stormwind", href)
		}
	})
	// Counts follow the current query (1 item + 1 spell, uncapped exact totals).
	if got := strings.TrimSpace(doc.Find(`#search-kind-tabs-slot a[href$="kind=item"] .cnt`).Text()); got != "1" {
		t.Errorf("OOB item tab count = %q, want 1", got)
	}
	if got := strings.TrimSpace(doc.Find(`#search-kind-tabs-slot a[href$="kind=spell"] .cnt`).Text()); got != "1" {
		t.Errorf("OOB spell tab count = %q, want 1", got)
	}

	hiddenSlot := doc.Find(`#search-hidden-q-slot[hx-swap-oob="innerHTML"]`)
	if hiddenSlot.Length() != 1 {
		t.Fatalf("OOB hidden q slot count = %d, want 1", hiddenSlot.Length())
	}
	hidden := hiddenSlot.Find(`input[type="hidden"][name="q"]`)
	if hidden.Length() != 1 {
		t.Fatalf("OOB hidden q input count = %d, want 1", hidden.Length())
	}
	if v, _ := hidden.Attr("value"); v != "Stormwind" {
		t.Fatalf("OOB hidden q value = %q, want Stormwind", v)
	}

	// After searching Jitters, the Stormwind partial still carries only Stormwind.
	_, jittersBody := searchHTMXRequest(t, "/search?q=Jitters", true)
	jdoc := parseSearchDoc(t, jittersBody)
	if strings.Contains(jittersBody, "q=Stormwind") {
		t.Fatal("Jitters partial must not carry Stormwind hrefs")
	}
	jdoc.Find(`#search-kind-tabs-slot[hx-swap-oob="innerHTML"] nav.kind-tabs a.ktab`).Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		if !strings.Contains(href, "q=Jitters") {
			t.Errorf("Jitters tab href = %q, want q=Jitters", href)
		}
	})
	if v, _ := jdoc.Find(`#search-hidden-q-slot input[name="q"]`).Attr("value"); v != "Jitters" {
		t.Errorf("Jitters hidden q = %q, want Jitters", v)
	}
}

func TestSearchHTMXPushURLCanonicalAndEmptyQuery(t *testing.T) {
	// kind filter non-empty is preserved (no empty kind=).
	rec, _ := searchHTMXRequest(t, "/search?q=Jitters&kind=spell", true)
	if got := rec.Header().Get("HX-Push-Url"); got != "/search?q=Jitters&kind=spell" {
		t.Fatalf("HX-Push-Url = %q, want /search?q=Jitters&kind=spell", got)
	}

	// Empty query: canonical /search, tabs cleared, hidden q slot emptied.
	rec, body := searchHTMXRequest(t, "/search", true)
	if got := rec.Header().Get("HX-Push-Url"); got != "/search" {
		t.Fatalf("empty HX-Push-Url = %q, want /search", got)
	}
	doc := parseSearchDoc(t, body)
	if n := doc.Find(`#search-kind-tabs-slot[hx-swap-oob="innerHTML"] nav.kind-tabs`).Length(); n != 0 {
		t.Fatalf("empty query OOB tabs nav = %d, want 0 (tabs cleared)", n)
	}
	if n := doc.Find(`#search-hidden-q-slot[hx-swap-oob="innerHTML"] input[name="q"]`).Length(); n != 0 {
		t.Fatalf("empty query OOB hidden q = %d, want 0", n)
	}
	if n := strings.Count(body, `id="search-results"`); n != 1 {
		t.Fatalf(`id="search-results" count = %d, want 1`, n)
	}
}

func TestSearchHTMXQueryIsEscaped(t *testing.T) {
	raw := `<script>alert(1)</script>`
	target := "/search?q=" + url.QueryEscape(raw)
	rec, body := searchHTMXRequest(t, target, true)

	if strings.Contains(body, raw) {
		t.Fatal("raw query must never be emitted unescaped")
	}
	if strings.Contains(body, "<script") {
		t.Fatal("partial response must contain 0 script tags")
	}
	doc := parseSearchDoc(t, body)
	hidden := doc.Find(`#search-hidden-q-slot[hx-swap-oob="innerHTML"] input[name="q"]`)
	if v, _ := hidden.Attr("value"); v != raw {
		t.Fatalf("hidden q value = %q, want raw query round-tripped", v)
	}
	wantPush := "/search?q=" + url.QueryEscape(raw)
	if got := rec.Header().Get("HX-Push-Url"); got != wantPush {
		t.Fatalf("HX-Push-Url = %q, want %q", got, wantPush)
	}
	if strings.Contains(rec.Header().Get("HX-Push-Url"), "\n") {
		t.Fatal("HX-Push-Url must stay header-safe")
	}
}
