package semtest

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// ParseHTML parses an HTML response body into a goquery Document.
func ParseHTML(t *testing.T, body string) *goquery.Document {
	t.Helper()
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse html with goquery: %v", err)
	}
	return doc
}

// AssertNavLinks verifies that every expected nav link (href + label) appears in <nav>.
func AssertNavLinks(t *testing.T, doc *goquery.Document, expected []render.NavItem) {
	t.Helper()
	got := make(map[string]string)
	doc.Find("nav a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		got[href] = strings.TrimSpace(s.Text())
	})
	for _, item := range expected {
		label, ok := got[item.Href]
		if !ok {
			t.Errorf("missing nav link %q (%s)", item.Href, item.Label)
			continue
		}
		if label != item.Label {
			t.Errorf("nav link %q label = %q, want %q", item.Href, label, item.Label)
		}
	}
}

// AssertRawContainsAll verifies that raw HTML contains every required string (JS-off check).
func AssertRawContainsAll(t *testing.T, rawHTML string, required ...string) {
	t.Helper()
	for _, sub := range required {
		if !strings.Contains(rawHTML, sub) {
			t.Errorf("raw HTML missing required JS-off content %q", sub)
		}
	}
}
