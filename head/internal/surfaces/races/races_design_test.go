package races

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

// TestBuildRaceMobileRowsMatchesAvailability proves the mobile class-chip
// rows are derived from the exact same availability booleans as the desktop
// matrix: chips are exactly the available columns' class names (in column
// order) and the count equals the number of available cells.
func TestBuildRaceMobileRowsMatchesAvailability(t *testing.T) {
	classes := []ClassCol{
		{ID: 1, Name: "Warrior"},
		{ID: 2, Name: "Paladin"},
		{ID: 3, Name: "Hunter"},
		{ID: 4, Name: "Rogue"},
		{ID: 5, Name: "Priest"},
		{ID: 7, Name: "Shaman"},
		{ID: 8, Name: "Mage"},
		{ID: 9, Name: "Warlock"},
		{ID: 11, Name: "Druid"},
	}
	avail := func(b ...bool) []MatrixCellVM {
		cells := make([]MatrixCellVM, len(classes))
		for i := range classes {
			if i < len(b) {
				cells[i].Available = b[i]
			}
		}
		return cells
	}
	rows := []MatrixRowVM{
		{RaceID: "1", Name: "Human", Href: "/races/1", Cells: avail(true, true, true, true, true, false, true, true, false)},
		{RaceID: "2", Name: "Orc", Href: "/races/2", Cells: avail(true, false, true, true, false, true, true, true, false)},
		{RaceID: "12", Name: "Fel Orc", Href: "/races/12", Cells: avail()},
		{RaceID: "77", Name: "Synthetic All", Href: "/races/77", Cells: avail(true, true, true, true, true, true, true, true, true)},
	}
	mobile := buildRaceMobileRows(classes, rows)
	if len(mobile) != len(rows) {
		t.Fatalf("mobile rows = %d, want %d", len(mobile), len(rows))
	}
	for i, src := range rows {
		mr := mobile[i]
		var want []string
		for c, cell := range src.Cells {
			if cell.Available {
				want = append(want, classes[c].Name)
			}
		}
		if mr.Count != len(want) {
			t.Errorf("race %s: count = %d, want %d", src.RaceID, mr.Count, len(want))
		}
		if mr.Count != len(mr.Chips) {
			t.Errorf("race %s: count = %d but chips = %d", src.RaceID, mr.Count, len(mr.Chips))
		}
		if strings.Join(mr.Chips, "|") != strings.Join(want, "|") {
			t.Errorf("race %s: chips = %v, want %v", src.RaceID, mr.Chips, want)
		}
		if mr.RaceID != src.RaceID || mr.Name != src.Name || mr.Href != src.Href {
			t.Errorf("race %s: identity mismatch mobile=%+v src=%+v", src.RaceID, mr, src)
		}
	}
}

// TestRenderedMobileChipsMatchMatrix proves in rendered HTML that for every
// matrix row the mobile row's chip names and count equal the matrix row's
// available cells/column headers, and the faction-summary class count equals
// the matrix availability count.
func TestRenderedMobileChipsMatchMatrix(t *testing.T) {
	q := sampleFixtures(t)
	for _, url := range []string{"/races", "/races?all=1"} {
		_, doc := serveTest(t, q, url)
		// Column headers.
		var headers []string
		doc.Find(`table[data-matrix="race-class"] thead th[data-class-id]`).Each(func(_ int, s *goquery.Selection) {
			headers = append(headers, strings.TrimSpace(s.Text()))
		})
		if len(headers) != 9 {
			t.Fatalf("%s: matrix headers = %d, want 9", url, len(headers))
		}
		matrixRows := doc.Find("tr[data-matrix-race]")
		mobRows := doc.Find(".race-mob-list .race-mob-row")
		if matrixRows.Length() != mobRows.Length() {
			t.Fatalf("%s: matrix rows = %d, mobile rows = %d", url, matrixRows.Length(), mobRows.Length())
		}
		matrixAvail := map[string]int{}
		matrixNames := map[string][]string{}
		matrixRows.Each(func(_ int, tr *goquery.Selection) {
			id, _ := tr.Attr("data-matrix-race")
			var names []string
			tr.Find("td[data-available]").Each(func(i int, td *goquery.Selection) {
				if td.AttrOr("data-available", "") == "true" && i < len(headers) {
					names = append(names, headers[i])
				}
			})
			matrixAvail[id] = len(names)
			matrixNames[id] = names
		})
		mobRows.Each(func(_ int, mr *goquery.Selection) {
			id, _ := mr.Attr("data-mob-race")
			var chips []string
			mr.Find(".r-chip").Each(func(_ int, c *goquery.Selection) {
				chips = append(chips, strings.TrimSpace(c.Text()))
			})
			want := matrixAvail[id]
			if len(chips) != want {
				t.Errorf("%s race %s: mobile chips = %d (%v), matrix available = %d (%v)", url, id, len(chips), chips, want, matrixNames[id])
			}
			countText := strings.TrimSpace(mr.Find(".r-cnt").Text())
			if countText != itoa(want)+" classes" {
				t.Errorf("%s race %s: mobile count text = %q, want %q", url, id, countText, itoa(want)+" classes")
			}
			if want == 0 {
				if mr.Find(".r-zero").Length() != 1 {
					t.Errorf("%s race %s: zero-class row must render 'No matching classes'", url, id)
				}
			}
			if strings.Join(chips, "|") != strings.Join(matrixNames[id], "|") {
				t.Errorf("%s race %s: mobile chips = %v, matrix columns = %v", url, id, chips, matrixNames[id])
			}
		})
		// Faction summary counts agree with the matrix availability counts.
		doc.Find("[data-race-card]").Each(func(_ int, card *goquery.Selection) {
			id, _ := card.Attr("data-race-card")
			if _, ok := matrixAvail[id]; !ok {
				return // non-playable race has no matrix row
			}
			want := itoa(matrixAvail[id]) + " of 9 classes"
			got := strings.TrimSpace(card.Find(".fac-cnt").Text())
			if got != want {
				t.Errorf("%s race %s: faction summary = %q, want %q", url, id, got, want)
			}
		})
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf []byte
	for n > 0 {
		buf = append([]byte{byte('0' + n%10)}, buf...)
		n /= 10
	}
	if neg {
		buf = append([]byte{'-'}, buf...)
	}
	return string(buf)
}
