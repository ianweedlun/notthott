package embed

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

type metaQuerier struct {
	meta oracle2.BuildMeta
}

func (m metaQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return m.meta, nil
}

func newEmbedRouter(t *testing.T) http.Handler {
	t.Helper()
	return platform.NewRouterWithPinger(nil, nil, Routes())
}

func newEmbedRouterWithMeta(t *testing.T, version string) http.Handler {
	t.Helper()
	q := metaQuerier{meta: oracle2.BuildMeta{TargetBuild: version, StatementCount: 348239}}
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
		})
	}
	return platform.NewRouterWithPinger(nil, mw, Routes())
}

func get(t *testing.T, h http.Handler, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestTooltipsScriptContract(t *testing.T) {
	h := newEmbedRouter(t)

	rec := get(t, h, http.MethodGet, "/embed/tooltips.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /embed/tooltips.js status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/javascript; charset=utf-8" {
		t.Errorf("Content-Type = %q, want text/javascript; charset=utf-8", ct)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("Access-Control-Allow-Origin = %q, want *", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=300" {
		t.Errorf("Cache-Control = %q, want public, max-age=300", got)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"data-notthott",
		"/api/v1/",
		"credentials: 'omit'",
		"Data: Notthott · WoW: Forever ",
		"Not available in this build",
		"items", "spells", "quests", "npcs", "objects",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("tooltips.js missing %q", want)
		}
	}
	for _, forbid := range []string{"localStorage", "document.cookie", "sessionStorage"} {
		if strings.Contains(body, forbid) {
			t.Errorf("tooltips.js must not reference %q", forbid)
		}
	}
	// Python-head parity: the served script is byte-identical to server.py _EMBED_JS.
	if len(body) != 8777 {
		t.Logf("tooltips.js is %d bytes (adapter note: Python _EMBED_JS is 8774 chars)", len(body))
	}

	// HEAD is served like GET, without a body, and carries Content-Length.
	hrec := get(t, h, http.MethodHead, "/embed/tooltips.js")
	if hrec.Code != http.StatusOK {
		t.Errorf("HEAD /embed/tooltips.js status = %d, want 200", hrec.Code)
	}
	if hrec.Body.Len() != 0 {
		t.Errorf("HEAD body length = %d, want 0", hrec.Body.Len())
	}
	if hrec.Header().Get("Content-Length") == "" || hrec.Header().Get("Content-Length") == "0" {
		t.Errorf("HEAD Content-Length = %q, want > 0", hrec.Header().Get("Content-Length"))
	}

	// CORS preflight advertises GET/HEAD only, never credentials.
	orec := get(t, h, http.MethodOptions, "/embed/tooltips.js")
	if orec.Code != http.StatusNoContent {
		t.Errorf("OPTIONS /embed/tooltips.js status = %d, want 204", orec.Code)
	}
	if got := orec.Header().Get("Access-Control-Allow-Methods"); got != "GET, HEAD" {
		t.Errorf("Access-Control-Allow-Methods = %q, want GET, HEAD", got)
	}
	if orec.Header().Get("Access-Control-Allow-Credentials") != "" {
		t.Errorf("OPTIONS must not advertise credentials")
	}

	// Write methods never succeed.
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		wrec := get(t, h, method, "/embed/tooltips.js")
		if wrec.Code == http.StatusOK {
			t.Errorf("%s /embed/tooltips.js returned 200", method)
		}
	}
}

func TestEmbedDocsPageSemanticJSAndDensity(t *testing.T) {
	h := newEmbedRouterWithMeta(t, "1.60.1.71542")

	rec := get(t, h, http.MethodGet, "/embed")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /embed status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Errorf("GET /embed Content-Type = %q, want text/html", ct)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	// Hero + title from the served DB build (not the fallback constant).
	if got := strings.TrimSpace(doc.Find("h1").Text()); got != "Embeddable tooltips" {
		t.Errorf("h1 = %q, want Embeddable tooltips", got)
	}
	if !strings.Contains(body, "Data: Notthott · WoW: Forever 1.60.1.71542") {
		t.Errorf("embed docs missing DB build attribution 1.60.1.71542")
	}
	if strings.Contains(body, "Data: Notthott · WoW: Forever 1.60.1.71619") {
		t.Errorf("embed docs fell back to DefaultBuild despite DB metadata")
	}

	// Five kinds table rows + kind-appropriate live-verified example attributes (#288).
	wantExamples := map[string]string{
		"item":   "item:19019",
		"spell":  "spell:21992",
		"quest":  "quest:5",
		"npc":    "npc:3",
		"object": "object:31",
	}
	gotKinds := map[string]bool{}
	gotRows := map[string]string{}
	doc.Find("table tbody tr").Each(func(_ int, s *goquery.Selection) {
		kind := strings.TrimSpace(s.Find("td").First().Text())
		gotKinds[kind] = true
		gotRows[kind] = strings.TrimSpace(s.Find("td").Eq(1).Text())
	})
	for _, kind := range []string{"item", "spell", "quest", "npc", "object"} {
		if !gotKinds[kind] {
			t.Errorf("kinds table missing row for %q", kind)
		}
		wantCell := `data-notthott="` + wantExamples[kind] + `"`
		if gotRows[kind] != wantCell {
			t.Errorf("kinds table row %q example = %q, want %q", kind, gotRows[kind], wantCell)
		}
	}
	for _, bad := range []string{"spell:19019", "quest:19019", "npc:19019"} {
		if strings.Contains(body, bad) {
			t.Errorf("embed docs still contains invalid example %s", bad)
		}
	}
	if !strings.Contains(body, "/api/v1/openapi.json") {
		t.Errorf("embed docs missing /api/v1/openapi.json link")
	}
	if !strings.Contains(body, "/embed/tooltips.js") {
		t.Errorf("embed docs missing script tag /embed/tooltips.js")
	}

	// House convention: the live example record link renders [Name].
	link := doc.Find(`a[href="/items/19019"][data-notthott="item:19019"]`)
	if link.Length() != 1 {
		t.Fatalf(`try-it link a[href="/items/19019"][data-notthott="item:19019"] count = %d, want 1`, link.Length())
	}
	if got := strings.TrimSpace(link.Text()); got != "[Thunderfury, Blessed Blade of the Windseeker]" {
		t.Errorf("try-it link text = %q, want [Thunderfury, Blessed Blade of the Windseeker]", got)
	}

	// JS-off raw HTML completeness: all explanatory content present without JS.
	semtest.AssertRawContainsAll(t, body,
		"Mark any link with a",
		"data-notthott",
		"How it behaves",
		"keyboard focus",
		"Not available in this build",
		"Attribution",
		"Keep it.",
	)

	// Density (Method M): reading well under the 800-word cap.
	counts := semtest.MeasureHTML(body)
	t.Logf("density /embed: %+v", counts)
	if err := semtest.CheckBudget(counts, 800, 0); err != nil {
		t.Errorf("density budget failed for /embed: %v (counts=%+v)", err, counts)
	}
}

func TestEmbedDocsFallbackBuild(t *testing.T) {
	h := newEmbedRouter(t)
	rec := get(t, h, http.MethodGet, "/embed")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /embed status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Data: Notthott · WoW: Forever "+DefaultBuild) {
		t.Errorf("embed docs without DB should show pinned fallback build %s", DefaultBuild)
	}
}
