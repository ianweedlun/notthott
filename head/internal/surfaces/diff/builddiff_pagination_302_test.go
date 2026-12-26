package diff

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	_ "modernc.org/sqlite"
)

var p302RangeRe = regexp.MustCompile(`Showing (\d+)–(\d+) of`)

func p302WriteSnapshot(t *testing.T, dir, filename, version, key string, spellIDs []int) string {
	t.Helper()
	path := filepath.Join(dir, filename)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open fixture db: %v", err)
	}
	defer db.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("exec %s: %v", q, err)
		}
	}
	exec(`CREATE TABLE _meta (key TEXT, value TEXT)`)
	exec(`INSERT INTO _meta (key, value) VALUES ('build_version', ?), ('build_key', ?)`, version, key)
	exec(`CREATE TABLE Spell (ID INTEGER PRIMARY KEY, Name_lang TEXT)`)
	exec(`CREATE TABLE ItemSparse (ID INTEGER PRIMARY KEY, Display_lang TEXT)`)
	exec(`INSERT INTO ItemSparse (ID, Display_lang) VALUES (900, 'Same Item')`)
	for _, id := range spellIDs {
		exec(`INSERT INTO Spell (ID, Name_lang) VALUES (?, ?)`, id, fmt.Sprintf("Name%d", id))
	}
	return path
}

func p302SetEnv(t *testing.T, pa, pb string) {
	t.Helper()
	t.Setenv("NOTTHOTT_BUILD_DIFF_A", pa)
	t.Setenv("NOTTHOTT_BUILD_DIFF_B", pb)
	buildDiffResetCache()
	t.Cleanup(buildDiffResetCache)
}

func p302Get(t *testing.T, target string) (*httptest.ResponseRecorder, *goquery.Document) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil)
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
	dir := t.TempDir()
	var idsB []int
	for i := 1; i <= 44; i++ {
		idsB = append(idsB, i)
	}
	pa := p302WriteSnapshot(t, dir, "wowf-1.0.1.100.sqlite", "1.0.1.100", "p302-a", nil)
	pb := p302WriteSnapshot(t, dir, "wowf-1.0.1.200.sqlite", "1.0.1.200", "p302-b", idsB)
	p302SetEnv(t, pa, pb)

	for _, p := range []string{"2", "999"} {
		w, doc := p302Get(t, "/diff?mode=build&table=Spell&page="+p)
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
		p302AssertBackToPage1(t, w, doc, "Spell")
		if !strings.Contains(body, "href=\"/diff?mode=build&amp;page=1&amp;table=Spell\"") {
			t.Fatalf("page=%s missing HTML-escaped ampersand in Back to page 1 href", p)
		}
	}

	// Normal page 1 caption for 44 items stays unchanged and carries no Back to page 1 link.
	w1, doc1 := p302Get(t, "/diff?mode=build&table=Spell&page=1")
	if w1.Code != http.StatusOK || !strings.Contains(w1.Body.String(), "Showing 44 of 44 added") {
		t.Fatalf("page=1 caption changed: status=%d", w1.Code)
	}
	if strings.Contains(w1.Body.String(), "Back to page 1") {
		t.Fatal("page=1 must not render Back to page 1 link")
	}
	_ = doc1

	// Invalid / non-positive pages keep strict HTTP 400.
	for _, p := range []string{"0", "-1", "-3", "abc"} {
		w, _ := p302Get(t, "/diff?mode=build&table=Spell&page="+p)
		if w.Code != http.StatusBadRequest {
			t.Fatalf("page=%s expected HTTP 400, got %d", p, w.Code)
		}
	}

	// Unknown / XSS table names stay rejected (400) and never reflect unescaped markup.
	wXSS, _ := p302Get(t, "/diff?mode=build&table="+url.QueryEscape("<script>alert(1)</script>")+"&page=999")
	if wXSS.Code != http.StatusBadRequest || strings.Contains(wXSS.Body.String(), "<script>alert(1)</script>") {
		t.Fatalf("XSS table not safely rejected: status=%d", wXSS.Code)
	}
}

func TestBuildDiffInRangePaginationUnchanged302(t *testing.T) {
	dir := t.TempDir()
	var idsB []int
	for i := 1; i <= 55; i++ {
		idsB = append(idsB, i)
	}
	pa := p302WriteSnapshot(t, dir, "wowf-1.0.1.100.sqlite", "1.0.1.100", "p302-55a", nil)
	pb := p302WriteSnapshot(t, dir, "wowf-1.0.1.200.sqlite", "1.0.1.200", "p302-55b", idsB)
	p302SetEnv(t, pa, pb)

	w1, _ := p302Get(t, "/diff?mode=build&table=Spell&page=1")
	if w1.Code != http.StatusOK || !strings.Contains(w1.Body.String(), "Showing 1–50 of 55 added") {
		t.Fatalf("page 1 in-range caption broken: status=%d", w1.Code)
	}
	w2, _ := p302Get(t, "/diff?mode=build&table=Spell&page=2")
	b2 := w2.Body.String()
	if w2.Code != http.StatusOK || !strings.Contains(b2, "Showing 51–55 of 55 added") {
		t.Fatalf("page 2 in-range caption broken: status=%d", w2.Code)
	}
	if strings.Contains(b2, "Back to page 1") {
		t.Fatal("in-range page 2 must not render Back to page 1 link")
	}
	p302AssertNoInvertedRanges(t, b2)
}
