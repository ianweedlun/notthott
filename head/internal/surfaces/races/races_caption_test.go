package races

import (
	"fmt"
	"html"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// raceCaptionText returns the text of the /races browse caption (counts +
// view-aware clause + toggle label).
func raceCaptionText(doc *goquery.Document) string {
	sel := doc.Find("p[data-race-shown]")
	if sel.Length() != 1 {
		return ""
	}
	return strings.TrimSpace(sel.First().Text())
}

// TestRaceCaptionIsViewAware pins the F2 copy fix: the caption's explanatory
// clause must describe the view actually rendered while the counts stay
// dynamic. Fixtures hold 3 client races, 2 with class rows (Human, Orc) and
// 1 without (Fel Orc); the live page holds 58 / 10 / 48 respectively.
func TestRaceCaptionIsViewAware(t *testing.T) {
	q := sampleFixtures(t)
	tests := []struct {
		name string
		url  string
		want string
	}{
		{
			name: "default playable",
			url:  "/races",
			want: "Showing 2 of 3 race cards — the default view lists the playable races with held character-creation rows",
		},
		{
			name: "explicit all=0",
			url:  "/races?all=0",
			want: "Showing 2 of 3 race cards — the default view lists the playable races with held character-creation rows",
		},
		{
			name: "all client",
			url:  "/races?all=1",
			want: "Showing 3 of 3 race cards — all client races, including the 1 without held class rows",
		},
		{
			// Live /races?all=1&q=orc returns 3 of 58; the fixture has two
			// "orc" names (Orc and Fel Orc), so the filtered view is 2 of 3.
			name: "filtered all-client by q",
			url:  "/races?all=1&q=orc",
			want: "Showing 2 of 3 race cards — filtered by name, short name or lore \"orc\"",
		},
		{
			name: "filtered default by classes",
			url:  "/races?classes=held",
			want: "Showing 2 of 3 race cards — filtered by races with held class rows",
		},
		{
			name: "filtered all-client by classes=none",
			url:  "/races?all=1&classes=none",
			want: "Showing 1 of 3 race cards — filtered by races with no held class rows",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, doc := serveTest(t, q, tt.url)
			if rec.Code != 200 {
				t.Fatalf("%s status = %d, want 200", tt.url, rec.Code)
			}
			got := raceCaptionText(doc)
			if !strings.Contains(got, tt.want) {
				t.Fatalf("%s caption = %q\nwant it to contain %q", tt.url, got, tt.want)
			}
		})
	}
}

// TestRaceCaptionServerRendered asserts the clause and the count marker are in
// the raw HTTP response — the JavaScript-off rendering — and not injected by
// client script. The counts themselves sit in <strong> tags, so the raw body
// is checked for the escaped clause plus the data-race-shown marker.
func TestRaceCaptionServerRendered(t *testing.T) {
	q := sampleFixtures(t)
	tests := []struct {
		url    string
		clause string
		shown  int
	}{
		{"/races", "the default view lists the playable races with held character-creation rows", 2},
		{"/races?all=1", "all client races, including the 1 without held class rows", 3},
		{"/races?all=1&q=orc", "filtered by name, short name or lore \"orc\"", 2},
	}
	for _, tt := range tests {
		rec, _ := serveTest(t, q, tt.url)
		body := rec.Body.String()
		if !strings.Contains(body, html.EscapeString("race cards — "+tt.clause)) {
			t.Fatalf("%s: clause not in the server-rendered body (JS-off): %q", tt.url, tt.clause)
		}
		if !strings.Contains(body, fmt.Sprintf("data-race-shown=\"%d\"", tt.shown)) {
			t.Fatalf("%s: count marker not in the server-rendered body: data-race-shown=%d", tt.url, tt.shown)
		}
	}
}
