package search

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// TestSearchTableNarrowScreenHidesIDColumn guards R7-fix1: at 390px on
// /search?q=thunderfury the widened Record cell pushed the ID column past the
// viewport (ID right edge 407 > 390, truncating #19019 to #190). Below 640px
// the standalone ID column is hidden via scoped CSS while its th/td stay in
// the DOM (desktop and parsers keep their cells), and record names/meta wrap
// so the remaining columns fit the table wrapper without inner scrolling.
func TestSearchTableNarrowScreenHidesIDColumn(t *testing.T) {
	vm := SearchViewModel{
		Query: "thunderfury",
		Hits: []oracle2.SearchHit{
			{Kind: "item", ID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker", Href: "/items/19019"},
			{Kind: "item", ID: "17802", Name: "Thunderfury, Blessed Blade of the Windseeker DEPRECATED", Href: "/items/17802"},
			{Kind: "spell", ID: "116", Name: "Frostbolt", Href: "/spells/116"},
		},
		SpellRanks: map[string]string{"116": "Rank 1"},
	}

	var buf bytes.Buffer
	if err := SearchResults(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("SearchResults.Render: %v", err)
	}
	body := buf.String()

	for _, want := range []string{
		`@media (max-width: 639px)`,
		`table.search-results .col-id { display: none; }`,
		`table.search-results .search-record-row { flex-wrap: wrap;`,
		`table.search-results .search-record-row a.s-name { overflow-wrap: break-word; word-break: normal; min-width: 0; }`,
		`class="table table-sm w-full search-results"`,
		`<th scope="col" class="col-id">ID</th>`,
		`class="font-mono text-xs tabular-nums text-base-content/70 col-id"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("search results HTML missing %q", want)
		}
	}
	if strings.Contains(body, "overflow-wrap: anywhere") {
		t.Error("search results CSS must keep overflow-wrap: break-word (no anywhere mid-word splits)")
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(body))
	if err != nil {
		t.Fatalf("parse HTML: %v", err)
	}
	// The ID cells stay in the DOM: every row keeps three <td> cells (Record,
	// Kind, ID) even though CSS hides the ID column below 640px.
	if got := doc.Find("table.search-results tbody tr").Length(); got != 3 {
		t.Fatalf("result rows = %d, want 3", got)
	}
	doc.Find("table.search-results tbody tr").Each(func(i int, tr *goquery.Selection) {
		if got := tr.Find("td").Length(); got != 3 {
			t.Errorf("row %d <td> count = %d, want 3 (ID cell must remain in DOM)", i, got)
		}
		if got := tr.Find("td.col-id").Length(); got != 1 {
			t.Errorf("row %d ID cell class count = %d, want 1", i, got)
		}
	})
	if got := doc.Find("table.search-results thead th.col-id").Length(); got != 1 {
		t.Fatalf("ID header .col-id count = %d, want 1", got)
	}
	// The long record name stays intact (CSS wraps it, markup is not truncated).
	if !strings.Contains(body, "[Thunderfury, Blessed Blade of the Windseeker]") {
		t.Error("long record name lost from result link")
	}
	// Rank label preserved on the ranked spell row.
	if !strings.Contains(body, "Rank 1") {
		t.Error("Rank 1 label missing from rendered results")
	}
}
