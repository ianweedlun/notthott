package diff

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

var p302RangeRe = regexp.MustCompile(`Showing (\d+)–(\d+) of`)

func p302GetPool(t *testing.T, target string, pool *pgxpool.Pool) (*httptest.ResponseRecorder, *goquery.Document) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
	if pool != nil {
		req = req.WithContext(platform.WithPool(req.Context(), pool))
	}
	w := httptest.NewRecorder()
	handleDiff(w, req)
	var doc *goquery.Document
	if strings.Contains(w.Header().Get("Content-Type"), "text/html") {
		d, err := goquery.NewDocumentFromReader(strings.NewReader(w.Body.String()))
		if err != nil {
			t.Fatalf("parse html: %v", err)
		}
		doc = d
	}
	return w, doc
}

func p302AssertNoInvertedRanges(t *testing.T, body string) {
	t.Helper()
	for _, m := range p302RangeRe.FindAllStringSubmatch(body, -1) {
		start, _ := strconv.Atoi(m[1])
		end, _ := strconv.Atoi(m[2])
		if start > end {
			t.Fatalf("inverted caption range in body: %q (start=%d > end=%d)", m[0], start, end)
		}
	}
}

func p302AssertBackToPage1(t *testing.T, w *httptest.ResponseRecorder, doc *goquery.Document, wantTable string) {
	t.Helper()
	if doc == nil {
		t.Fatal("expected parsed HTML document")
	}
	found := false
	doc.Find("a").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		if strings.TrimSpace(s.Text()) != "Back to page 1" {
			return true
		}
		href, ok := s.Attr("href")
		if !ok {
			t.Error("Back to page 1 link missing href")
			return false
		}
		u, err := url.Parse(href)
		if err != nil {
			t.Errorf("parse Back to page 1 href %q: %v", href, err)
			return false
		}
		q := u.Query()
		if u.Path == "/diff" && q.Get("mode") == "build" && q.Get("page") == "1" && q.Get("table") == wantTable {
			found = true
			return false
		}
		t.Errorf("Back to page 1 href query mismatch: href=%q parsed=%v", href, q)
		return false
	})
	if !found {
		t.Fatalf("expected Back to page 1 href to /diff with mode=build&page=1&table=%s in body", wantTable)
	}
}

func TestBuildDiffOutOfRangePositivePage302(t *testing.T) {
	pool := buildDiffTestPool(t)
	// SpellEffect has exactly 44 added IDs in the seeded pair: one page,
	// so page 2 is already out of range (the original fixture's shape).
	want := buildDiffQuerySummary(t, pool, "SpellEffect")
	if want.Added != 44 {
		t.Fatalf("seeded SpellEffect added = %d, want 44", want.Added)
	}

	for _, p := range []string{"2", "999"} {
		w, doc := p302GetPool(t, "/diff?mode=build&table=SpellEffect&page="+p, pool)
		body := w.Body.String()
		if w.Code != http.StatusOK {
			t.Fatalf("page=%s status = %d, want 200", p, w.Code)
		}
		if strings.Contains(body, "45–44") {
			t.Fatalf("page=%s still contains inverted 45–44 caption", p)
		}
		p302AssertNoInvertedRanges(t, body)
		if !strings.Contains(body, "Showing 0 of 44 added") {
			t.Fatalf("page=%s missing 'Showing 0 of 44 added' caption", p)
		}
		if !strings.Contains(body, "Back to page 1") {
			t.Fatalf("page=%s missing Back to page 1 text", p)
		}
		p302AssertBackToPage1(t, w, doc, "SpellEffect")
		if !strings.Contains(body, "href=\"/diff?mode=build&amp;page=1&amp;table=SpellEffect\"") {
			t.Fatalf("page=%s missing HTML-escaped ampersand in Back to page 1 href", p)
		}
	}

	// Normal page 1 caption for 44 items stays unchanged and carries no Back to page 1 link.
	w1, doc1 := p302GetPool(t, "/diff?mode=build&table=SpellEffect&page=1", pool)
	if w1.Code != http.StatusOK || !strings.Contains(w1.Body.String(), "Showing 44 of 44 added") {
		t.Fatalf("page=1 caption changed: status=%d", w1.Code)
	}
	if strings.Contains(w1.Body.String(), "Back to page 1") {
		t.Fatal("page=1 must not render Back to page 1 link")
	}
	_ = doc1

	// Invalid / non-positive pages keep strict HTTP 400.
	for _, p := range []string{"0", "-1", "-3", "abc"} {
		w, _ := p302GetPool(t, "/diff?mode=build&table=SpellEffect&page="+p, pool)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("page=%s expected HTTP 400, got %d", p, w.Code)
		}
	}

	// Unknown / XSS table names stay rejected (400) and never reflect unescaped markup.
	wXSS, _ := p302GetPool(t, "/diff?mode=build&table="+url.QueryEscape("<script>alert(1)</script>")+"&page=999", pool)
	if wXSS.Code != http.StatusBadRequest || strings.Contains(wXSS.Body.String(), "<script>alert(1)</script>") {
		t.Fatalf("XSS table not safely rejected: status=%d", wXSS.Code)
	}
}

func TestBuildDiffInRangePaginationUnchanged302(t *testing.T) {
	pool := buildDiffTestPool(t)
	// Hotfixes has thousands of added IDs in the seeded pair: pages 1 and 2
	// are both in range.
	want := buildDiffQuerySummary(t, pool, "Hotfixes")
	if want.Added <= buildDiffPageSize {
		t.Fatalf("seeded Hotfixes added = %d, want more than one page", want.Added)
	}

	w1, _ := p302GetPool(t, "/diff?mode=build&table=Hotfixes&page=1", pool)
	if w1.Code != http.StatusOK || !strings.Contains(w1.Body.String(), fmt.Sprintf("Showing 1–50 of %d added", want.Added)) {
		t.Fatalf("page 1 in-range caption broken: status=%d", w1.Code)
	}
	w2, _ := p302GetPool(t, "/diff?mode=build&table=Hotfixes&page=2", pool)
	b2 := w2.Body.String()
	if w2.Code != http.StatusOK || !strings.Contains(b2, fmt.Sprintf("Showing 51–100 of %d added", want.Added)) {
		t.Fatalf("page 2 in-range caption broken: status=%d", w2.Code)
	}
	if strings.Contains(b2, "Back to page 1") {
		t.Fatal("in-range page 2 must not render Back to page 1 link")
	}
	p302AssertNoInvertedRanges(t, b2)
}
