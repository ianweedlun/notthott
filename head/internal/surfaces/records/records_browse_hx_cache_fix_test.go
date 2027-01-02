package records_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func fix1HeaderHasToken(h http.Header, key, token string) (bool, int) {
	found := false
	count := 0
	for _, v := range h.Values(key) {
		for _, tok := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(tok), token) {
				found = true
				count++
			}
		}
	}
	return found, count
}

func fix1AssertClearLinks(t *testing.T, doc *goquery.Document, contextLabel, wantBare string, wantCount int) {
	t.Helper()
	links := doc.Find("a.bf-clear")
	if links.Length() != wantCount {
		t.Fatalf("%s a.bf-clear count = %d, want %d", contextLabel, links.Length(), wantCount)
	}
	links.Each(func(_ int, s *goquery.Selection) {
		for _, attr := range [][2]string{
			{"href", wantBare},
			{"hx-get", wantBare},
			{"hx-target", "#browse-results"},
			{"hx-swap", "outerHTML"},
			{"hx-push-url", "true"},
		} {
			if got := s.AttrOr(attr[0], ""); got != attr[1] {
				t.Errorf("%s a.bf-clear %s = %q, want %q", contextLabel, attr[0], got, attr[1])
			}
		}
		if got := strings.TrimSpace(s.Text()); got != "Clear filters" {
			t.Errorf("%s a.bf-clear text = %q, want Clear filters", contextLabel, got)
		}
		if !strings.Contains(" "+s.AttrOr("class", "")+" ", " bf-clear ") {
			t.Errorf("%s anchor class missing bf-clear: %q", contextLabel, s.AttrOr("class", ""))
		}
	})
}

func TestBrowseHXResponseCacheAndVaryHeaders(t *testing.T) {
	router := newOfflineRouter()

	for _, base := range []string{"/items", "/spells", "/quests", "/npcs", "/objects"} {
		// HX fragment response: no-store + Vary HX-Request, fragment body only.
		hxReq := httptest.NewRequest(http.MethodGet, base, nil)
		hxReq.Header.Set("HX-Request", "true")
		hxRec := httptest.NewRecorder()
		router.ServeHTTP(hxRec, hxReq)
		if hxRec.Code != http.StatusOK {
			t.Fatalf("HX GET %s status = %d, want 200", base, hxRec.Code)
		}
		if cc := hxRec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
			t.Errorf("HX GET %s Cache-Control = %q, want no-store", base, cc)
		}
		if ok, n := fix1HeaderHasToken(hxRec.Header(), "Vary", "HX-Request"); !ok || n != 1 {
			t.Errorf("HX GET %s Vary HX-Request present=%v count=%d values=%v, want exactly 1", base, ok, n, hxRec.Header().Values("Vary"))
		}
		hxBody := hxRec.Body.String()
		if !strings.Contains(hxBody, `id="browse-results"`) {
			t.Errorf("HX GET %s body missing id=\"browse-results\"", base)
		}
		if strings.Contains(hxBody, `class="navbar site-nav"`) || strings.Contains(hxBody, "<html") {
			t.Errorf("HX GET %s body unexpectedly contains full shell", base)
		}

		// Full document response: Vary HX-Request, full shell + browse table.
		fullRec := httptest.NewRecorder()
		router.ServeHTTP(fullRec, httptest.NewRequest(http.MethodGet, base, nil))
		if fullRec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", base, fullRec.Code)
		}
		if ok, n := fix1HeaderHasToken(fullRec.Header(), "Vary", "HX-Request"); !ok || n != 1 {
			t.Errorf("GET %s Vary HX-Request present=%v count=%d values=%v, want exactly 1", base, ok, n, fullRec.Header().Values("Vary"))
		}
		fullBody := fullRec.Body.String()
		fullDoc := semtest.ParseHTML(t, fullBody)
		if fullDoc.Find("nav.site-nav").Length() != 1 || fullDoc.Find(".sp").Length() == 0 || fullDoc.Find("table.browse-table").Length() != 1 {
			t.Errorf("GET %s full page missing shell (.site-nav/.sp) or table.browse-table", base)
		}
	}

	// Out-of-range browse 404 HTML responses (full page and HX fragment).
	oorFull := httptest.NewRecorder()
	router.ServeHTTP(oorFull, httptest.NewRequest(http.MethodGet, "/items?page=99999", nil))
	if oorFull.Code != http.StatusNotFound {
		t.Fatalf("GET /items?page=99999 status = %d, want 404", oorFull.Code)
	}
	if ok, _ := fix1HeaderHasToken(oorFull.Header(), "Vary", "HX-Request"); !ok {
		t.Errorf("out-of-range full 404 missing Vary HX-Request (Vary=%v)", oorFull.Header().Values("Vary"))
	}
	oorHXReq := httptest.NewRequest(http.MethodGet, "/items?page=99999", nil)
	oorHXReq.Header.Set("HX-Request", "true")
	oorHX := httptest.NewRecorder()
	router.ServeHTTP(oorHX, oorHXReq)
	if oorHX.Code != http.StatusNotFound {
		t.Fatalf("HX GET /items?page=99999 status = %d, want 404", oorHX.Code)
	}
	if ok, _ := fix1HeaderHasToken(oorHX.Header(), "Vary", "HX-Request"); !ok {
		t.Errorf("out-of-range HX 404 missing Vary HX-Request (Vary=%v)", oorHX.Header().Values("Vary"))
	}
	if cc := oorHX.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Errorf("out-of-range HX 404 Cache-Control = %q, want no-store", cc)
	}

	// Existing Vary values are preserved and HX-Request is not duplicated.
	customVaryRouter := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Origin")
		w.Header().Add("Vary", "HX-Request, Accept-Encoding")
		router.ServeHTTP(w, r)
	})
	cvRec := httptest.NewRecorder()
	customVaryRouter.ServeHTTP(cvRec, httptest.NewRequest(http.MethodGet, "/items?q=sword", nil))
	if ok, n := fix1HeaderHasToken(cvRec.Header(), "Vary", "HX-Request"); !ok || n != 1 {
		t.Errorf("pre-set Vary HX-Request duplicated: present=%v count=%d values=%v", ok, n, cvRec.Header().Values("Vary"))
	}
	if ok, _ := fix1HeaderHasToken(cvRec.Header(), "Vary", "Origin"); !ok {
		t.Errorf("pre-set Vary Origin lost: values=%v", cvRec.Header().Values("Vary"))
	}
	if ok, _ := fix1HeaderHasToken(cvRec.Header(), "Vary", "Accept-Encoding"); !ok {
		t.Errorf("pre-set Vary Accept-Encoding lost: values=%v", cvRec.Header().Values("Vary"))
	}
}

func TestBrowseClearFiltersHTMXContract(t *testing.T) {
	router := newOfflineRouter()

	for _, target := range []string{"/items?q=sword", "/items?q=zzzznomatch", "/spells?q=frostbolt"} {
		bare := target
		if i := strings.IndexByte(bare, '?'); i >= 0 {
			bare = bare[:i]
		}

		// Filtered full page: filter-bar Clear link wired for htmx partial swap + push URL.
		fullRec := httptest.NewRecorder()
		router.ServeHTTP(fullRec, httptest.NewRequest(http.MethodGet, target, nil))
		if fullRec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", target, fullRec.Code)
		}
		fullBody := fullRec.Body.String()
		fullDoc := semtest.ParseHTML(t, fullBody)
		fix1AssertClearLinks(t, fullDoc, "GET "+target, bare, 1)
		if got := strings.Count(fullBody, "/* filter-history-sync */"); got != 1 {
			t.Errorf("GET %s filter-history-sync count = %d, want 1", target, got)
		}
		if !strings.Contains(fullBody, "htmx:restored") || !strings.Contains(fullBody, "popstate") {
			t.Errorf("GET %s filter-history-sync guards missing", target)
		}

		// Filtered HX fragment: OOB Clear link carries the same htmx attributes.
		hxReq := httptest.NewRequest(http.MethodGet, target, nil)
		hxReq.Header.Set("HX-Request", "true")
		hxRec := httptest.NewRecorder()
		router.ServeHTTP(hxRec, hxReq)
		if hxRec.Code != http.StatusOK {
			t.Fatalf("HX GET %s status = %d, want 200", target, hxRec.Code)
		}
		hxBody := hxRec.Body.String()
		hxDoc := semtest.ParseHTML(t, hxBody)
		fix1AssertClearLinks(t, hxDoc, "HX GET "+target, bare, 1)
		if strings.Contains(hxBody, "/* filter-history-sync */") {
			t.Errorf("HX GET %s fragment must not include filter-history-sync script", target)
		}
	}
}
