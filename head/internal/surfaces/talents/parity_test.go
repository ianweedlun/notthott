package talents

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func doSlug(t *testing.T, target string, q Querier) *httptest.ResponseRecorder {
	t.Helper()
	router := chi.NewRouter()
	router.Get("/talents/{id}", handleTree)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(WithQuerier(context.Background(), q))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestClassPageRendersThreeTrees(t *testing.T) {
	q := newPlannerStub()
	q.tabs[0].SpellIconID = 135810
	q.tabs[0].BackgroundFile = "MageFire"
	rec := doSlug(t, "/talents/mage", q)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /talents/mage status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	if got := doc.Find("[data-tree-panel]").Length(); got != 3 {
		t.Errorf("tree panel count = %d, want 3", got)
	}
	if got := doc.Find("[data-tree-header]").Length(); got != 3 {
		t.Errorf("tree header count = %d, want 3", got)
	}
	if doc.Find(`img[data-tree-icon][src="/icons/135810.png"]`).Length() == 0 {
		t.Error("tree header icon missing /icons/135810.png")
	}
	if bg, _ := doc.Find(`[data-tree-panel][data-tab-id="41"]`).Attr("data-bg"); bg != "MageFire" {
		t.Errorf("data-bg attribute = %q, want MageFire", bg)
	}
	if doc.Find("article.talent-cell").Length() != 25 {
		t.Errorf("class cell count = %d, want 25 (16 Fire + 9 Frost)", doc.Find("article.talent-cell").Length())
	}
	if doc.Find("#talent-level[data-level-input][min='10'][value='60']").Length() != 1 {
		t.Error("level input missing or wrong default/min")
	}
	if got := strings.Count(body, `<script src="/embed/tooltips.js" defer></script>`); got != 1 {
		t.Errorf("tooltips script count = %d, want 1", got)
	}
	if got := strings.Count(body, `<script src="/static/talents.js" defer></script>`); got != 1 {
		t.Errorf("talents.js script count = %d, want 1", got)
	}
	if got := strings.Count(body, plannerDisclosureText); got != 1 {
		t.Errorf("disclosure count = %d, want 1", got)
	}
	// Cross-tree ?b= restores both trees on the class page.
	rec2 := doSlug(t, "/talents/mage?b=26:3,37:4", q)
	doc2 := semtest.ParseHTML(t, rec2.Body.String())
	if v, _ := doc2.Find(`article.talent-cell[data-talent-id='26']`).Attr("data-rank"); v != "3" {
		t.Errorf("SSR 26 rank = %q, want 3", v)
	}
	if v, _ := doc2.Find(`article.talent-cell[data-talent-id='37']`).Attr("data-rank"); v != "4" {
		t.Errorf("SSR 37 rank = %q, want 4", v)
	}
	if v := strings.TrimSpace(doc2.Find("[data-total-spent]").Text()); v != "7" {
		t.Errorf("class total spent = %q, want 7", v)
	}
	if bad := doSlug(t, "/talents/mage?b=oops", q); bad.Code != http.StatusBadRequest {
		t.Errorf("malformed class ?b= status = %d, want 400", bad.Code)
	}
	if upper := doSlug(t, "/talents/Mage", q); upper.Code != http.StatusOK {
		t.Errorf("uppercase class slug status = %d, want 200", upper.Code)
	}
	if unk := doSlug(t, "/talents/notaclass", q); unk.Code != http.StatusBadRequest {
		t.Errorf("unknown slug status = %d, want 400", unk.Code)
	}
}

func TestBrowseLinksClassPages(t *testing.T) {
	rec := doBrowse(t, newTestStub())
	doc := semtest.ParseHTML(t, rec.Body.String())
	if doc.Find(`a[data-class-calc='mage'][href='/talents/mage']`).Length() != 1 {
		t.Error("browse page missing /talents/mage calculator link")
	}
}

func TestBuildArrowVMsPairs(t *testing.T) {
	tals := plannerFireTalents()
	arrows := buildArrowVMs(tals)
	// plannerFireTalents has two prereq pairs: 29->32 and 33->36.
	if len(arrows) != 2 {
		t.Fatalf("arrow count = %d, want 2", len(arrows))
	}
	found := map[string]ArrowVM{}
	for _, a := range arrows {
		found[a.FromID+"->"+a.ToID] = a
	}
	if a, ok := found["33->36"]; !ok || a.FromRow != 4 || a.ToRow != 6 {
		t.Errorf("33->36 arrow missing or wrong rows: %+v", a)
	}
}

func TestTalentArtHandler(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "composites"), 0o755); err != nil {
		t.Fatal(err)
	}
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	if err := os.WriteFile(filepath.Join(dir, "composites", "MageFire.png"), pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	SetTalentBgDir(dir)
	defer SetTalentBgDir("")

	router := chi.NewRouter()
	for _, rt := range Routes() {
		if rt.Pattern == "/talent-art/{file}" {
			router.Get(rt.Pattern, rt.Handler)
		}
	}
	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	ok := get("/talent-art/MageFire.png")
	if ok.Code != http.StatusOK || ok.Header().Get("Content-Type") != "image/png" {
		t.Errorf("valid art status=%d type=%q", ok.Code, ok.Header().Get("Content-Type"))
	}
	for _, bad := range []string{"/talent-art/Missing.png", "/talent-art/evil.txt", "/talent-art/MageFire.png.png/extra"} {
		if rec := get(bad); rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", bad, rec.Code)
		}
	}
}
