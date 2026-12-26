package layerindex

import (
	"net/http"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/semtest"
)

// TestIndexTableWrapInlineScroll checks that BrowseResults wraps the index table
// in a local horizontal scroll container so wide tables never overflow the page
// at 390px (QA-61 #294), without depending on global app.css rules.
func TestIndexTableWrapInlineScroll(t *testing.T) {
	store := newLayerStore()
	cases := []struct {
		name    string
		handler http.HandlerFunc
		target  string
	}{
		{"vendors", handleVendors, "/vendors"},
		{"trainers", handleTrainers, "/trainers"},
		{"vendors_hx", handleVendors, "/vendors?q=Susan"},
	}
	for _, tc := range cases {
		rec := layerGet(tc.handler, store, tc.target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", tc.name, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		wrap := doc.Find("div.sources-tablewrap").First()
		if wrap.Length() == 0 {
			t.Fatalf("%s missing div.sources-tablewrap", tc.name)
		}
		style, _ := wrap.Attr("style")
		compact := strings.ReplaceAll(style, " ", "")
		if !strings.Contains(compact, "overflow-x:auto") {
			t.Errorf("%s .sources-tablewrap style = %q, want inline overflow-x: auto", tc.name, style)
		}
		if !strings.Contains(compact, "max-width:100%") {
			t.Errorf("%s .sources-tablewrap style = %q, want inline max-width: 100%%", tc.name, style)
		}
	}
}

// TestIndexOutOfRangeDocumentTitle checks that out-of-range 404 pages keep status
// 404 and render a house document title rather than the generic Notthott — Notthott.
func TestIndexOutOfRangeDocumentTitle(t *testing.T) {
	store := newLayerStore()
	for _, tc := range []struct {
		handler http.HandlerFunc
		target  string
		want    string
	}{
		{handleVendors, "/vendors?page=999", "Vendors — Notthott"},
		{handleTrainers, "/trainers?page=999", "Trainers — Notthott"},
	} {
		rec := layerGet(tc.handler, store, tc.target)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", tc.target, rec.Code)
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		got := strings.TrimSpace(doc.Find("title").First().Text())
		if got != tc.want {
			t.Errorf("%s <title> = %q, want %q", tc.target, got, tc.want)
		}
	}
}
