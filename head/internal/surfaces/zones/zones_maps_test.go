package zones

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

type mapsFakeQuerier struct {
	rows             []oracle2.ZoneBrowseRow
	details          map[string]*oracle2.ZoneDetail
	lastBrowseFilter oracle2.ZoneBrowseFilter
}

func (f *mapsFakeQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "wowf-1.60.1.71542", StatementCount: 42}, nil
}

func (f *mapsFakeQuerier) QueryZoneBrowseOptions(context.Context) (oracle2.ZoneBrowseOptions, error) {
	return oracle2.ZoneBrowseOptions{States: []string{"ok"}, Continents: []int64{0, 1}}, nil
}

func (f *mapsFakeQuerier) QueryZonesBrowse(_ context.Context, filter oracle2.ZoneBrowseFilter) (oracle2.ZoneBrowseResult, error) {
	f.lastBrowseFilter = filter
	var matched []oracle2.ZoneBrowseRow
	for _, r := range f.rows {
		if filter.Query != "" && !strings.Contains(strings.ToLower(r.Name), strings.ToLower(filter.Query)) {
			continue
		}
		matched = append(matched, r)
	}
	total := len(matched)
	start := (filter.Page - 1) * filter.PageSize
	if start < 0 || start > total {
		start = total
	}
	end := start + filter.PageSize
	if end > total {
		end = total
	}
	return oracle2.ZoneBrowseResult{
		Rows: matched[start:end], Total: int64(total), Page: filter.Page, PageSize: filter.PageSize,
	}, nil
}

func (f *mapsFakeQuerier) QueryZoneDetail(_ context.Context, id string) (*oracle2.ZoneDetail, error) {
	return f.details[id], nil
}

func (f *mapsFakeQuerier) QueryZoneRoster(context.Context, string) ([]oracle2.ZoneRosterRef, []oracle2.ZoneRosterRef, error) {
	return nil, nil, nil
}

func setupMapsTestArt(t *testing.T, uimapIDs ...int64) string {
	t.Helper()
	dir := t.TempDir()
	artDir := filepath.Join(dir, "zone", "art")
	if err := os.MkdirAll(artDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range uimapIDs {
		f, err := os.Create(filepath.Join(artDir, fmt.Sprintf("%d.png", id)))
		if err != nil {
			t.Fatal(err)
		}
		img := image.NewRGBA(image.Rect(0, 0, 6, 4))
		img.Set(0, 0, color.RGBA{R: 80, G: 140, B: 90, A: 255})
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatal(err)
		}
		f.Close()
	}
	prev := mapArtDir
	SetMapArtDir(dir)
	t.Cleanup(func() { SetMapArtDir(prev) })
	return dir
}

func mapsTestServer(q Querier) http.Handler {
	mw := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(WithQuerier(r.Context(), q)))
		})
	}
	return platform.NewRouterWithPinger(nil, mw, Routes())
}

var (
	mapsArtSrcRe   = regexp.MustCompile(`<img[^>]+src="(/map-art/[^"]+)"`)
	mapsZoneHrefRe = regexp.MustCompile(`href="(/zones/[^"]+)"`)
	mapsDetailsRe  = regexp.MustCompile(`(?s)<details\b.*?</details>`)
	mapsCardRe     = regexp.MustCompile(`class="map-card `)
)

func TestMapsRoutesRegistered(t *testing.T) {
	foundGallery, foundByID := false, false
	for _, rt := range Routes() {
		if rt.Method == http.MethodGet && rt.Pattern == "/maps" {
			foundGallery = true
		}
		if rt.Method == http.MethodGet && rt.Pattern == "/maps/{id}" {
			foundByID = true
		}
	}
	if !foundGallery || !foundByID {
		t.Fatalf("routes missing: gallery=%v byID=%v", foundGallery, foundByID)
	}
}

func TestMapsGalleryHermetic200CountsArtAndBracketLinks(t *testing.T) {
	uimapArt := int64(1411)
	uimapNoArt := int64(9999)
	var rows []oracle2.ZoneBrowseRow
	for i := 1; i <= 30; i++ {
		u := uimapNoArt
		if i <= 10 {
			u = uimapArt
		}
		rows = append(rows, oracle2.ZoneBrowseRow{
			ID: fmt.Sprintf("%d", 1000+i), Name: fmt.Sprintf("Zone %d", i), UIMapID: &u,
		})
	}
	setupMapsTestArt(t, uimapArt)
	q := &mapsFakeQuerier{rows: rows}
	srv := mapsTestServer(q)

	req := httptest.NewRequest(http.MethodGet, "/maps", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /maps status = %d, want 200; body=%s", rec.Code, rec.Body.String()[:200])
	}
	body := rec.Body.String()
	if !strings.Contains(body, `data-total="30"`) || !strings.Contains(body, `data-count="24"`) {
		t.Fatalf("expected data-total=30 data-count=24 in page, got missing")
	}
	if got := mapsCardRe.FindAllString(body, -1); len(got) != 24 {
		t.Fatalf("rendered card count = %d, want 24", len(got))
	}
	// 10 rows with art have UiMap 1411 -> 10 thumbnails on page 1.
	imgs := mapsArtSrcRe.FindAllStringSubmatch(body, -1)
	if len(imgs) != 10 {
		t.Fatalf("img count = %d, want 10", len(imgs))
	}
	for _, m := range imgs {
		artReq := httptest.NewRequest(http.MethodGet, m[1], nil)
		artRec := httptest.NewRecorder()
		srv.ServeHTTP(artRec, artReq)
		if artRec.Code != http.StatusOK || !strings.HasPrefix(artRec.Header().Get("Content-Type"), "image/") {
			t.Fatalf("emitted art URL %s served status=%d type=%s", m[1], artRec.Code, artRec.Header().Get("Content-Type"))
		}
	}
	zoneLinks := mapsZoneHrefRe.FindAllStringSubmatch(body, -1)
	cardZoneLinks := 0
	for _, m := range zoneLinks {
		if strings.HasPrefix(m[1], "/zones/10") {
			cardZoneLinks++
		}
	}
	if cardZoneLinks != 24 {
		t.Fatalf("card zone links = %d, want 24 (all=%d)", cardZoneLinks, len(zoneLinks))
	}
	if !strings.Contains(body, ">["+"Zone 1"+"]</a>") {
		t.Fatalf("expected bracket record link [Zone 1] in rendered HTML")
	}
	if strings.Contains(body, "text-[11px]") {
		t.Fatal("literal text-[11px] found in output")
	}
	outside := mapsDetailsRe.ReplaceAllString(body, "")
	for _, banned := range []string{"statement model", "held layer(s)", "v_field_provenance", "winning statement", "Provenance-first", "tweaks-forever"} {
		if strings.Contains(outside, banned) {
			t.Fatalf("banned provenance-brag phrase %q outside <details>", banned)
		}
	}
	if !strings.Contains(body, `<details class="prov-drawer text-xs">`) {
		t.Fatal("expected collapsed prov-drawer elements")
	}
}

func TestMapsGalleryFilterPaginationAndEmptyState(t *testing.T) {
	u := int64(1411)
	setupMapsTestArt(t, u)
	q := &mapsFakeQuerier{
		rows: []oracle2.ZoneBrowseRow{
			{ID: "14", Name: "Durotar", UIMapID: &u},
			{ID: "215", Name: "Mulgore", UIMapID: &u},
		},
	}
	srv := mapsTestServer(q)

	// q filter wired through to QueryZonesBrowse.
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/maps?q=dur", nil))
	if rec.Code != http.StatusOK || q.lastBrowseFilter.Query != "dur" {
		t.Fatalf("q filter not passed: code=%d filter=%+v", rec.Code, q.lastBrowseFilter)
	}
	if !strings.Contains(rec.Body.String(), `value="dur"`) {
		t.Fatal("search input did not retain q value")
	}

	// page=2 (page size 24, only 2 rows -> lastPage=1 -> out of range 404); page_size=1 makes 2 pages.
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/maps?page_size=1&page=2", nil))
	if rec.Code != http.StatusOK || q.lastBrowseFilter.Page != 2 {
		t.Fatalf("page=2 failed: code=%d filter=%+v", rec.Code, q.lastBrowseFilter)
	}

	// Bogus q -> honest empty state 200, 0 card links, back-to-all link.
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/maps?q=zzzznomatch", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("empty search code = %d, want 200", rec.Code)
	}
	if len(mapsCardRe.FindAllString(body, -1)) != 0 {
		t.Fatal("expected 0 map cards on bogus search")
	}
	if !strings.Contains(body, `href="/maps"`) || !strings.Contains(body, "Show all maps") {
		t.Fatal("missing back-to-all link on empty state")
	}

	for _, target := range []string{"/maps?page=abc", "/maps?page=0", "/maps?page=-1", "/maps?page_size=0", "/maps?page_size=99", "/maps?page_size=abc"} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", target, rec.Code)
		}
	}
}

func TestMapsByIDBridgeSemantics(t *testing.T) {
	q := &mapsFakeQuerier{
		details: map[string]*oracle2.ZoneDetail{
			"145":  {ID: "145", Name: "Algaz Gate"},
			"1036": {ID: "1036", Name: "Angerfang Encampment"},
		},
	}
	srv := mapsTestServer(q)

	cases := []struct {
		target     string
		wantStatus int
		wantLoc    string
	}{
		{"/maps/145", http.StatusMovedPermanently, "/zones/145"},
		{"/maps/145?focus=12%2C34", http.StatusMovedPermanently, "/zones/145?focus=12%2C34"},
		{"/maps/1036?map_layers=npc&focus=1%2C2", http.StatusMovedPermanently, "/zones/1036?map_layers=npc&focus=1%2C2"},
		{"/maps/99999999", http.StatusNotFound, ""},
		{"/maps/abc", http.StatusBadRequest, ""},
		{"/maps/1abc", http.StatusBadRequest, ""},
		{"/maps/0", http.StatusBadRequest, ""},
		{"/maps/-5", http.StatusBadRequest, ""},
		{"/maps/1%0d%0aX-Test:1", http.StatusBadRequest, ""},
		{"/maps/145?bad=%zz", http.StatusBadRequest, ""},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		srv.ServeHTTP(rec, req)
		if rec.Code != tc.wantStatus {
			t.Errorf("%s status = %d, want %d", tc.target, rec.Code, tc.wantStatus)
		}
		loc := rec.Header().Get("Location")
		if loc != tc.wantLoc {
			t.Errorf("%s Location = %q, want %q", tc.target, loc, tc.wantLoc)
		}
		if rec.Header().Get("X-Test") != "" {
			t.Errorf("%s leaked injected X-Test header", tc.target)
		}
		if strings.HasPrefix(loc, "http:") || strings.HasPrefix(loc, "https:") || strings.HasPrefix(loc, "//") {
			t.Errorf("%s emitted open redirect %q", tc.target, loc)
		}
	}
}
