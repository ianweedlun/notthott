package coverage_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
	"github.com/ianweedlun/notthott/head/internal/surfaces/coverage"
	"github.com/ianweedlun/notthott/head/internal/surfaces/models"
)

// TestModelsCoverageExportDetailsDrawer pins fresh-eyes P1-17: the visible
// /models/coverage page is a calm plain-English summary (dynamic counts, no
// ops notes), while every original technical detail string stays preserved in
// the DOM inside one closed "Model export details" drawer.
func TestModelsCoverageExportDetailsDrawer(t *testing.T) {
	h := platform.NewRouterWithPinger(nil, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(coverage.WithQuerier(r.Context(), stubCoverageQuerier{})))
		})
	}, coverage.Routes())

	// Unwired state: plain visible lead, original ops paragraph inside details.
	_ = models.SetDir("")
	recUnwired := httptest.NewRecorder()
	h.ServeHTTP(recUnwired, httptest.NewRequest(http.MethodGet, "/models/coverage", nil))
	if recUnwired.Code != http.StatusOK {
		t.Fatalf("unwired /models/coverage = %d", recUnwired.Code)
	}
	unwiredRaw := recUnwired.Body.String()
	unwiredDoc := semtest.ParseHTML(t, unwiredRaw)
	if unwiredDoc.Find("nav.site-nav").Length() != 1 || unwiredDoc.Find("footer").Length() < 1 {
		t.Fatalf("unwired shell chrome missing nav.site-nav or footer")
	}
	unwiredClone := goquery.CloneDocument(unwiredDoc)
	unwiredClone.Find("details, script, style, nav.site-nav, footer").Remove()
	unwiredVisible := strings.Join(strings.Fields(unwiredClone.Text()), " ")
	if !strings.Contains(unwiredVisible, "unavailable — not zero") {
		t.Errorf("unwired visible lead missing calm unavailable wording: %q", unwiredVisible)
	}
	for _, banned := range []string{"toolkit/", "CLIENT-DISCOVERY", "--models-dir", "1.60."} {
		if strings.Contains(unwiredVisible, banned) {
			t.Errorf("unwired visible text (outside <details>) contains ops string %q", banned)
		}
	}
	if !strings.Contains(unwiredRaw, "not wired to this head") || !strings.Contains(unwiredRaw, "--models-dir") {
		t.Errorf("unwired raw HTML lost the preserved ops explanation or --models-dir flag")
	}
	if !strings.Contains(unwiredRaw, "Model export details") {
		t.Errorf("unwired raw HTML missing Model export details drawer summary")
	}

	// Wired state: dynamic summary outside details, ops/tooling details inside.
	dir := t.TempDir()
	manifest := map[string]any{
		"schema":        "notthott-model-manifest/1",
		"build":         "1.60.1.71542",
		"build_key":     "8974db196b2e67b4609f41ce1a88f552",
		"locale":        "enUS",
		"layer":         "base",
		"source_db":     "wowf-1.60.1.71542.sqlite",
		"source_sha256": "102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42",
		"counts": map[string]any{
			"requested": 1500, "exported": 1473, "export-failed": 27,
		},
		"first_set": map[string]any{
			"requested": 1500, "item": 1000, "creature": 500,
			"item_universe_lod0_fdids": 4215, "item_universe_all_lod_fdids": 4877,
			"creature_universe_fdids": 1071,
		},
		"models": map[string]any{
			"148234": map[string]any{
				"fdid": 148234, "first_set_kind": "item", "file": "148234.glb",
				"sha256": strings.Repeat("a", 64), "status": "exported",
				"materials": 3, "textures": 3,
				"entities": []map[string]any{{"item_id": 19019}},
			},
			"126061": map[string]any{
				"fdid": 126061, "first_set_kind": "creature", "file": "126061.glb",
				"sha256": strings.Repeat("b", 64), "status": "exported",
				"materials": 0, "textures": 0,
				"creature_ids_sample": []int64{2671},
			},
			"126062": map[string]any{
				"fdid": 126062, "first_set_kind": "item", "file": "126062.glb",
				"sha256": strings.Repeat("c", 64), "status": "exported",
				"materials": 0, "textures": 0,
				"entities": []map[string]any{{"item_id": 1234}},
			},
		},
	}
	raw, _ := json.Marshal(manifest)
	_ = os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0o644)
	if err := models.SetDir(dir); err != nil {
		t.Fatalf("SetDir: %v", err)
	}
	t.Cleanup(func() { _ = models.SetDir("") })

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/models/coverage", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("wired /models/coverage = %d", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)

	// Drawer is closed by default and titled Model export details.
	drawer := doc.Find("details").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.TrimSpace(s.ChildrenFiltered("summary").Text()) == "Model export details"
	})
	if drawer.Length() != 1 {
		t.Fatalf("Model export details drawer count = %d, want 1", drawer.Length())
	}
	if _, open := drawer.Attr("open"); open {
		t.Errorf("Model export details drawer must be closed by default")
	}

	// Visible text (everything outside every <details>) is the calm summary.
	if doc.Find("nav.site-nav").Length() != 1 || doc.Find("footer").Length() < 1 {
		t.Fatalf("wired shell chrome missing nav.site-nav or footer")
	}
	wiredClone := goquery.CloneDocument(doc)
	wiredClone.Find("details, script, style, nav.site-nav, footer").Remove()
	visible := strings.Join(strings.Fields(wiredClone.Text()), " ")
	if !strings.Contains(visible, "3D models:") ||
		!strings.Contains(visible, "1,473 of 1,500 exported (98%)") ||
		!strings.Contains(visible, "27 models could not be exported") {
		t.Errorf("wired visible lead missing dynamic summary: %q", visible)
	}
	if !strings.Contains(visible, "client display assets") {
		t.Errorf("wired visible lead missing client-display-assets note: %q", visible)
	}
	for _, banned := range []string{"toolkit/", "CLIENT-DISCOVERY", "--models-dir", "1.60."} {
		if strings.Contains(visible, banned) {
			t.Errorf("wired visible text (outside <details>) contains ops string %q: %q", banned, visible)
		}
	}

	// Every original ops string is preserved inside the drawer's raw HTML.
	for _, want := range []string{
		"--models-dir",
		"CLIENT-DISCOVERY-2.md",
		"hated-wow-mcp 0.10.1",
		"wow.export 0.2.19",
		"1.60.1.71542",
		"1.60.1.71619",
		"unverified at install scope",
		"0/0 materials",
		"1 item + 1 creature",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("wired /models/coverage lost preserved ops string %q", want)
		}
	}
	if got := drawer.Find("p").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.Contains(s.Text(), "--models-dir")
	}).Length(); got == 0 {
		t.Errorf("ops lead with --models-dir is not inside the Model export details drawer")
	}

	// Tables and links stay in the DOM.
	if got := drawer.Find("table").Length(); got != 2 {
		t.Errorf("tables inside Model export details = %d, want 2 (facet + manifest status)", got)
	}
	if got := doc.Find(`a[href="/coverage"]`).Length(); got < 1 {
		t.Errorf("/models/coverage lost the Coverage link")
	}
}

func visibleText(doc *goquery.Document) string {
	clone := goquery.CloneDocument(doc)
	clone.Find("details").Remove()
	return strings.Join(strings.Fields(clone.Text()), " ")
}
