package records_test

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
)

// QA-UX-ROUND-91 RED-2 live gate: default browse listings must not lead with
// client test/placeholder rows, while the displayed "of N" total keeps
// counting every raw entity row (the same raw figure the home curated cards
// disclose).
type browseGateRow struct {
	Name   string
	Detail string
}

var (
	browseGateTestMarkerRe = regexp.MustCompile(`(?i)(test|placeholder|\[ph|dnt|unused|deprecated|do not translate|on map dungeon)`)
	browseGateVersionRe    = regexp.MustCompile(`^[0-9]+\.[0-9]`)
	browseGateGreenItemRe  = regexp.MustCompile(`^[0-9]+ Green `)
	browseGateTotalRe      = regexp.MustCompile(`of\s+([0-9,]+)\s+results`)
)

// Browse result rows come in two DOM shapes: legacy list rows
// (<ul class="results"><li>) and aligned reference-table rows
// (<table class="browse-table|results|table-sm"><tbody><tr>). Table candidates
// are filtered to rows carrying a linked record cell so header/helper rows are
// never counted as entities.
const browseGateRowSelector = "ul.results > li, table.browse-table > tbody > tr, table.results > tbody > tr, table.table-sm > tbody > tr"

func browseGateRows(doc *goquery.Document) []browseGateRow {
	var out []browseGateRow
	rows := doc.Find(browseGateRowSelector).FilterFunction(func(_ int, s *goquery.Selection) bool {
		if !s.Is("tr") {
			return true
		}
		return s.Find("td a[href]").Length() >= 1
	})
	rows.Each(func(_ int, rowSel *goquery.Selection) {
		isTableRow := rowSel.Is("tr")
		name := strings.TrimSpace(rowSel.Find("a").First().Text())
		if isTableRow {
			// First anchor with visible text (skips any icon-only anchor).
			rowSel.Find("a").EachWithBreak(func(_ int, a *goquery.Selection) bool {
				if txt := strings.TrimSpace(a.Text()); txt != "" {
					name = txt
					return false
				}
				return true
			})
		}
		name = strings.TrimPrefix(name, "[")
		name = strings.TrimSuffix(name, "]")
		detail := strings.TrimSpace(rowSel.Find(".bdet").Text())
		if detail == "" && isTableRow {
			// Table rows have no .bdet line: the detail is the meta columns
			// after the name cell (index 0 is the linked name + badge).
			var cells []string
			rowSel.Find("td").Each(func(i int, td *goquery.Selection) {
				if i == 0 {
					return
				}
				if txt := strings.TrimSpace(td.Text()); txt != "" {
					cells = append(cells, txt)
				}
			})
			detail = strings.TrimSpace(strings.Join(cells, " "))
		}
		out = append(out, browseGateRow{Name: name, Detail: detail})
	})
	return out
}

func browseGateTotal(t *testing.T, path string, doc *goquery.Document) int64 {
	t.Helper()
	var showing string
	doc.Find("p.rmeta").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		txt := strings.TrimSpace(s.Text())
		if strings.Contains(txt, "Showing") {
			showing = txt
			return false
		}
		return true
	})
	m := browseGateTotalRe.FindStringSubmatch(showing)
	if m == nil {
		t.Fatalf("%s: could not read 'of N results' total from %q", path, showing)
	}
	n, err := strconv.ParseInt(strings.ReplaceAll(m[1], ",", ""), 10, 64)
	if err != nil {
		t.Fatalf("%s: parse total %q: %v", path, m[1], err)
	}
	return n
}

func browseGateSQLCount(t *testing.T, kind string) int64 {
	t.Helper()
	pool := gatekit.ReadOnlyPool(t)
	var n int64
	if err := pool.QueryRow(t.Context(), `SELECT count(*)::bigint FROM public.entities WHERE kind = $1`, kind).Scan(&n); err != nil {
		t.Fatalf("SQL count %s: %v", kind, err)
	}
	return n
}

// TestBrowseDefaultListingsCuratedLiveGate probes the exact RED-2 failure on
// the real pinned oracle DB through the Go head.
func TestBrowseDefaultListingsCuratedLiveGate(t *testing.T) {
	base := gatekit.StartServer(t)

	type pageCase struct {
		kind        string
		path        string
		minRows     int
		extraJunk   func(string) bool
		checkDetail func(browseGateRow) string
	}
	cases := []pageCase{
		{
			kind:    "item",
			path:    "/items",
			minRows: 50,
			extraJunk: func(name string) bool {
				return strings.Contains(strings.ToLower(name), "test") || browseGateGreenItemRe.MatchString(name)
			},
		},
		{
			kind:    "spell",
			path:    "/spells",
			minRows: 40,
			extraJunk: func(name string) bool {
				return browseGateVersionRe.MatchString(name) || strings.Contains(name, "1.60.0") || strings.Contains(name, "1.50 Sound")
			},
		},
		{
			kind:    "npc",
			path:    "/npcs",
			minRows: 50,
			extraJunk: func(name string) bool {
				return strings.HasPrefix(name, "1.") || (len(name) > 0 && name[0] >= '0' && name[0] <= '9') || len([]rune(name)) <= 1
			},
		},
		{
			kind:    "object",
			path:    "/objects",
			minRows: 50,
			extraJunk: func(name string) bool {
				allDigit := name != "" && strings.Trim(name, "0123456789") == ""
				return allDigit || len([]rune(name)) <= 1 || strings.Contains(strings.ToLower(name), "collision")
			},
		},
		{
			kind:    "faction",
			path:    "/reputation",
			minRows: 50,
			extraJunk: func(name string) bool {
				return browseGateVersionRe.MatchString(name)
			},
		},
		{
			kind:    "zone",
			path:    "/zones",
			minRows: 50,
			checkDetail: func(row browseGateRow) string {
				d := strings.ToLower(row.Detail)
				for _, bad := range []string{"state ", "no_uimap", "quest_sort"} {
					if strings.Contains(d, bad) {
						return bad
					}
				}
				return ""
			},
		},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.kind, func(t *testing.T) {
			doc := gatekit.GetHTML(t, base, tc.path)
			rows := browseGateRows(doc)
			if len(rows) < tc.minRows {
				t.Fatalf("%s: parsed %d rows, want at least %d", tc.path, len(rows), tc.minRows)
			}
			seen := map[string]bool{}
			for i, row := range rows {
				if row.Name == "" {
					t.Errorf("%s row %d: empty parsed name", tc.path, i)
					continue
				}
				if browseGateTestMarkerRe.MatchString(row.Name) {
					t.Errorf("%s row %d: test/placeholder name leaked onto page 1: %q", tc.path, i, row.Name)
				}
				if tc.extraJunk != nil && tc.extraJunk(row.Name) {
					t.Errorf("%s row %d: junk/dev name leaked onto page 1: %q", tc.path, i, row.Name)
				}
				key := strings.ToLower(row.Name)
				if seen[key] {
					t.Errorf("%s row %d: duplicate-name copy on page 1: %q", tc.path, i, row.Name)
				}
				seen[key] = true
				if tc.checkDetail != nil {
					if bad := tc.checkDetail(row); bad != "" {
						t.Errorf("%s row %d: row detail still prints raw %q: %q", tc.path, i, bad, row.Detail)
					}
				}
			}

			gotTotal := browseGateTotal(t, tc.path, doc)
			wantTotal := browseGateSQLCount(t, tc.kind)
			if gotTotal != wantTotal {
				t.Errorf("%s: displayed total %d != raw entities count %d for kind %s", tc.path, gotTotal, wantTotal, tc.kind)
			}
			t.Logf("%s: %d rows clean, total %d reconciles with entities(kind=%s)", tc.path, len(rows), gotTotal, tc.kind)
		})
	}
}

// QA-UX-ROUND-92 YELLOW-4 live gate: stat-filtered /items listings use the
// same ordering key and must also keep the "NN Green <Class> <slot>" client
// template-item family off page 1.
func TestBrowseItemsStatFilterDeprioritizesGreenTemplateLiveGate(t *testing.T) {
	base := gatekit.StartServer(t)
	for _, path := range []string{"/items?stat=stamina", "/items?stat=agility"} {
		doc := gatekit.GetHTML(t, base, path)
		rows := browseGateRows(doc)
		if len(rows) < 50 {
			t.Fatalf("%s: parsed %d rows, want at least 50", path, len(rows))
		}
		for i, row := range rows {
			if browseGateGreenItemRe.MatchString(row.Name) {
				t.Errorf("%s row %d: NN Green template item leaked onto page 1: %q", path, i, row.Name)
			}
		}
	}
}
