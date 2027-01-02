package pets

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func assertW2SCleanPetsHTML(t *testing.T, label, html string) *goquery.Document {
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
		"Data details & provenance": true, "All statements & provenance": true, "Fields & provenance": true,
	}
	doc.Find("summary").Each(func(_ int, s *goquery.Selection) {
		sum := strings.TrimSpace(s.Text())
		low := strings.ToLower(sum)
		if strings.Contains(low, "provenance") || strings.Contains(low, "map source") ||
			strings.Contains(low, "entrance source") || strings.Contains(low, "pin source") || removedExact[sum] {
			t.Errorf("%s: provenance/source/removed summary rendered: %q", label, sum)
		}
	})
	doc.Find("h2, th").Each(func(_ int, s *goquery.Selection) {
		if strings.Contains(strings.ToLower(s.Text()), "provenance") {
			t.Errorf("%s: heading/column header mentions provenance: %q", label, s.Text())
		}
	})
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

func TestCleanUIWave2PetsShapes(t *testing.T) {
	q := sampleQuerier(t)
	// Shape 1: pet family with full fields (and a non-client layer on a FieldRow that formerly fed provenance rows).
	q.recs[0].Fields[0].Layer = "annot:cjber"
	q.recs[0].Fields[0].StatementCount = 2
	r1, _ := serveTest(t, q, "/pets/1")
	if r1.Code != 200 {
		t.Fatalf("pet 1 status = %d", r1.Code)
	}
	d1 := assertW2SCleanPetsHTML(t, "pet-1-detail", r1.Body.String())
	if got := strings.TrimSpace(d1.Find("h1").First().Text()); got != "Wolf" {
		t.Errorf("pet 1 h1 = %q, want Wolf", got)
	}
	if d1.Find("#fields tbody tr").Length() == 0 {
		t.Error("pet field rows missing from clean Fields drawer")
	}
	if d1.Find(`a[href="/pets"]`).Length() == 0 {
		t.Error("pet navigation links missing")
	}

	// Shape 2: pet family with food mask 0 and missing icon (sparse fields).
	r2, _ := serveTest(t, q, "/pets/28")
	if r2.Code != 200 {
		t.Fatalf("pet 28 status = %d", r2.Code)
	}
	d2 := assertW2SCleanPetsHTML(t, "pet-28-sparse", r2.Body.String())
	if got := strings.TrimSpace(d2.Find("h1").First().Text()); got != "Remote Control" {
		t.Errorf("pet 28 h1 = %q, want Remote Control", got)
	}
	if d2.Find("#fields tbody tr").Length() != 4 {
		t.Errorf("pet 28 field rows = %d, want 4", d2.Find("#fields tbody tr").Length())
	}
	if d2.Find(`[data-creatures-by-family="omitted"]`).Length() != 1 {
		t.Error("pet family omission note lost")
	}

	// Browse shape: pet cards render clean family links and Data notes without prov-drawer.
	rb, _ := serveTest(t, q, "/pets")
	bdoc := assertW2SCleanPetsHTML(t, "pets-browse", rb.Body.String())
	if bdoc.Find(`a[href="/pets/1"]`).Length() == 0 {
		t.Error("browse pet family link missing")
	}
}
