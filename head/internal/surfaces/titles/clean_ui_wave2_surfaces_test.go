package titles

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func assertW2SCleanTitlesHTML(t *testing.T, label, html string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("%s: parse HTML: %v", label, err)
	}
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		cls, _ := s.Attr("class")
		for _, tok := range strings.Fields(cls) {
			if tok == "prov-drawer" {
				t.Errorf("%s: details has prov-drawer class token (%q)", label, cls)
			}
		}
	})
	removedExact := map[string]bool{
		"Notes & provenance": true, "Raw game title strings": true,
		"How to earn — not recorded": true, "Fields & provenance": true,
	}
	doc.Find("summary").Each(func(_ int, s *goquery.Selection) {
		sum := strings.TrimSpace(s.Text())
		low := strings.ToLower(sum)
		if strings.Contains(low, "provenance") || strings.Contains(low, "map source") ||
			strings.Contains(low, "entrance source") || strings.Contains(low, "pin source") || removedExact[sum] {
			t.Errorf("%s: provenance/source/removed summary rendered: %q", label, sum)
		}
	})
	if doc.Find("[data-raw-title-id]").Length() != 0 {
		t.Errorf("%s: raw game title dump rows rendered", label)
	}
	for _, mode := range []string{"full", "outside-details"} {
		c := doc.Clone()
		c.Find("script, style, noscript, template").Remove()
		if mode == "outside-details" {
			c.Find("details").Remove()
		}
		txt := c.Text()
		low := strings.ToLower(txt)
		for _, bad := range []string{"world:questie", "world:polestar", "world:eglink", "annot:cjber", "annot:foreverfraddons", "source layer"} {
			if strings.Contains(low, bad) {
				t.Errorf("%s (%s text): forbidden provenance string %q present", label, mode, bad)
			}
		}
	}
	doc.Find("details").Each(func(_ int, s *goquery.Selection) {
		c := s.Clone()
		c.Find("summary").First().Remove()
		if strings.TrimSpace(c.Text()) == "" {
			t.Errorf("%s: empty <details> shell rendered (summary=%q)", label, strings.TrimSpace(s.Find("summary").First().Text()))
		}
	})
	return doc
}

func TestCleanUIWave2TitlesShapes(t *testing.T) {
	// Browse shape: non-empty name list with cleaned labels and zero raw %s or provenance drawers.
	qb := &stubQuerier{meta: testMeta(), titles: sampleTitles()}
	rb := doBrowse(t, "/titles", qb)
	if rb.Code != 200 {
		t.Fatalf("browse status = %d", rb.Code)
	}
	bdoc := assertW2SCleanTitlesHTML(t, "titles-browse", rb.Body.String())
	if bdoc.Find("tr.title-row").Length() != 41 || bdoc.Find("tr.title-row a.ti-name").Length() != 41 {
		t.Fatalf("title name links = %d, want 41 non-empty name list rows", bdoc.Find("tr.title-row a.ti-name").Length())
	}
	if strings.Contains(bdoc.Find("tbody").Text(), "%s") {
		t.Error("raw percent-s token leaked into title list")
	}

	// Detail shape 1: title record with multi-statement provenance rows and %s source string.
	q := &stubQuerier{meta: testMeta(), titles: sampleTitles()}
	q.stmts = map[string][]oracle2.StatementRow{
		"144": {
			{GUID: "title:144:name:1", Kind: "title", EntityID: "144", Property: "name", ValueJSON: `"Bloodsail Admiral %s"`, Rank: "normal", Layer: "client", Source: "client:CharTitles.Name_lang", TargetBuild: "1.60.1.71619"},
			{GUID: "title:144:name:c1", Kind: "title", EntityID: "144", Property: "name", ValueJSON: `"Admiral %s"`, Rank: "normal", Layer: "annot:foreverfraddons", Source: "annot:foreverfraddons", TargetBuild: "1.60.1.71619"},
		},
	}
	r1 := doDetail(t, "/titles/144", q)
	if r1.Code != 200 {
		t.Fatalf("detail 144 status = %d", r1.Code)
	}
	d1 := assertW2SCleanTitlesHTML(t, "title-144-detail", r1.Body.String())
	if got := strings.TrimSpace(d1.Find("h1").First().Text()); got != "Bloodsail Admiral" {
		t.Errorf("detail 144 h1 = %q, want Bloodsail Admiral", got)
	}
	if d1.Find("tr[data-field]").Length() == 0 {
		t.Error("title field rows missing from main DOM")
	}

	// Detail shape 2: missing-earn title (no How to earn empty shell or gap drawer).
	q2 := &stubQuerier{meta: testMeta(), titles: []TitleRecord{{
		ID: "1352", Name: "Grand Marshal %s", MaskID: "64",
		Fields: []oracle2.FieldRow{fieldRow("1352", "name", `"Grand Marshal %s"`)},
	}}}
	r2 := doDetail(t, "/titles/1352", q2)
	if r2.Code != 200 {
		t.Fatalf("detail 1352 status = %d", r2.Code)
	}
	d2 := assertW2SCleanTitlesHTML(t, "title-1352-missing-earn", r2.Body.String())
	if got := strings.TrimSpace(d2.Find("h1").First().Text()); got != "Grand Marshal" {
		t.Errorf("detail 1352 h1 = %q, want Grand Marshal", got)
	}
}
