package titles

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestBrowseSearchMatchesCleanedLabelsNotRawPlaceholders pins the /titles
// browse filter haystack to the cleaned display labels. The raw CharTitles
// names carry the client "%s" placeholder (e.g. "%s of the Magram"), so a
// haystack built from raw names made q=% and q=%s match every title. Searching
// over cleanTitleDisplay(rec.Name)/cleanTitleDisplay(rec.NameAlt) keeps
// player-readable words searchable while placeholder tokens match nothing.
func TestBrowseSearchMatchesCleanedLabelsNotRawPlaceholders(t *testing.T) {
	q := &stubQuerier{meta: testMeta(), titles: sampleTitles()}

	rowCount := func(target string) (int, int, string) {
		t.Helper()
		rec := doBrowse(t, target, q)
		doc := semtest.ParseHTML(t, rec.Body.String())
		return rec.Code, doc.Find(".title-row").Length(), rec.Body.String()
	}

	// Placeholder/wildcard tokens match nothing: no raw title contains "_" and
	// every "%s" is stripped from the cleaned labels before matching.
	for _, term := range []string{"%", "%s", "_"} {
		target := "/titles?" + url.Values{"q": {term}}.Encode()
		code, rows, body := rowCount(target)
		if code != http.StatusOK {
			t.Errorf("GET %s status = %d, want 200", target, code)
		}
		if rows != 0 {
			t.Errorf("GET %s rows = %d, want 0 (search must use cleaned labels)", target, rows)
		}
		if !strings.Contains(body, "No titles match these filters.") {
			t.Errorf("GET %s missing filtered empty state", target)
		}
	}

	// Control: cleaned display labels remain searchable.
	code, rows, _ := rowCount("/titles?" + url.Values{"q": {"magram"}}.Encode())
	if code != http.StatusOK {
		t.Errorf("GET /titles?q=magram status = %d, want 200", code)
	}
	if rows != 1 {
		t.Errorf("GET /titles?q=magram rows = %d, want 1", rows)
	}
	code, rows, _ = rowCount("/titles?" + url.Values{"q": {"of the"}}.Encode())
	if code != http.StatusOK {
		t.Errorf("GET /titles?q=of+the status = %d, want 200", code)
	}
	if rows < 1 {
		t.Errorf("GET /titles?q=of+the rows = %d, want >= 1", rows)
	}

	// Unfiltered index still lists the full stub set.
	code, rows, _ = rowCount("/titles")
	if code != http.StatusOK {
		t.Errorf("GET /titles status = %d, want 200", code)
	}
	if rows != 41 {
		t.Errorf("GET /titles rows = %d, want 41", rows)
	}

	// The wildcard filter keeps the pagination gate: page 2 is out of range.
	rec := doBrowse(t, "/titles?"+url.Values{"q": {"%"}, "page": {"2"}}.Encode(), q)
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /titles?q=%%25&page=2 status = %d, want 404", rec.Code)
	}

	// Unfiltered page renders clean labels only (no raw "%s" dump or prov-drawer).
	rec = doBrowse(t, "/titles", q)
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Find("details.prov-drawer").Length() != 0 || doc.Find("[data-raw-title-id]").Length() != 0 {
		t.Error("unfiltered titles page must not render prov-drawer or raw title dump")
	}
	if got := strings.TrimSpace(doc.Find("tr.title-row[data-title-id='1017'] a[href='/titles/1017']").Text()); got != "[of the Magram]" {
		t.Errorf("title 1017 clean label = %q, want [of the Magram]", got)
	}
}
