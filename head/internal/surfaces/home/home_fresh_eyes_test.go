package home

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// TestHomeFreshEyesP07GridAndHero pins the fresh-eyes P0-7/P2 home fixes
// hermetically: the card count shown is the linked destination total (same
// raw count as the destination page's "of N results"), What's new is moved
// from Combat & loot into The world without changing the href multiset, and
// the hero submit button reads "Go".
func TestHomeFreshEyesP07GridAndHero(t *testing.T) {
	rec, doc := serveCuratedHome(t, liveMeasuredCounts(), ruledCuratedCounts())
	if rec.Code != 200 {
		t.Fatalf("GET / status = %d; body=%s", rec.Code, rec.Body.String())
	}

	// 1. Every counted card renders the linked destination total, never a
	// curated primary (fresh-eyes P0-7). The constants match liveMeasuredCounts
	// (the raw public.entities totals the destination pages report).
	wantCounts := map[string]string{
		"zone":     "1,460",
		"faction":  "253",
		"item":     "32,104",
		"spell":    "33,200",
		"title":    "41",
		"mount":    "144",
		"holiday":  "23",
		"dungeon":  "48",
		"quest":    "6,362",
		"npc":      "15,817",
		"object":   "14,716",
		"item_set": "545",
		"talent":   "467",
	}
	counted := doc.Find(".intent-card .icount[data-count-kind]")
	if counted.Length() != len(wantCounts) {
		t.Fatalf("counted home cards = %d, want %d", counted.Length(), len(wantCounts))
	}
	counted.Each(func(_ int, s *goquery.Selection) {
		kind, _ := s.Attr("data-count-kind")
		if got := strings.TrimSpace(s.Text()); got != wantCounts[kind] {
			t.Errorf("home card %s count = %q, want destination total %q", kind, got, wantCounts[kind])
		}
	})

	// 2. What's new moved into The world on the home grid; Combat & loot no
	// longer carries it. DatabaseGroups itself stays untouched (22 cells).
	groups := map[string][]string{}
	doc.Find(".intent-group").Each(func(_ int, g *goquery.Selection) {
		title := strings.TrimSpace(g.Find("h3").First().Text())
		g.Find(".intent-card").Each(func(_ int, a *goquery.Selection) {
			href, _ := a.Attr("href")
			groups[title] = append(groups[title], href)
		})
	})
	contains := func(list []string, want string) bool {
		for _, s := range list {
			if s == want {
				return true
			}
		}
		return false
	}
	if !contains(groups["The world"], "/whats-new") {
		t.Errorf("The world group missing /whats-new: %v", groups["The world"])
	}
	if contains(groups["Combat & loot"], "/whats-new") {
		t.Errorf("Combat & loot still carries /whats-new: %v", groups["Combat & loot"])
	}
	total := 0
	for _, hrefs := range groups {
		total += len(hrefs)
	}
	if total != 22 {
		t.Fatalf("home grid cards = %d, want 22 (href multiset unchanged)", total)
	}
	// Href multiset equals the flattened shared DatabaseGroups taxonomy.
	wantHrefs := map[string]int{}
	for _, g := range render.DatabaseGroups() {
		for _, l := range g.Links {
			wantHrefs[l.Href]++
		}
	}
	gotHrefs := map[string]int{}
	for _, hrefs := range groups {
		for _, h := range hrefs {
			gotHrefs[h]++
		}
	}
	for href, n := range wantHrefs {
		if gotHrefs[href] != n {
			t.Errorf("home href %q count = %d, want %d", href, gotHrefs[href], n)
		}
	}
	if len(gotHrefs) != len(wantHrefs) {
		t.Errorf("home href kinds = %d, want %d", len(gotHrefs), len(wantHrefs))
	}

	// 3. Hero submit button reads Go (and JS keeps it on an empty box).
	btn := doc.Find(`form.omni button[type="submit"]`)
	if btn.Length() != 1 {
		t.Fatalf("hero submit button count = %d, want 1", btn.Length())
	}
	if got := strings.TrimSpace(btn.Text()); got != "Go" {
		t.Errorf("hero submit label = %q, want Go", got)
	}
	if got, _ := btn.Attr("data-empty-label"); got != "Go" {
		t.Errorf("hero submit data-empty-label = %q, want Go", got)
	}
}

var (
	liveResultsTotalRe = regexp.MustCompile(`Showing\s+[^\n]*?\bof\s+([0-9][0-9,]*)\s+results`)
	liveMountsTotalRe  = regexp.MustCompile(`([0-9][0-9,]*)\s+mounts\b`)
	liveTalentsTotalRe = regexp.MustCompile(`([0-9][0-9,]*)\s+talents`)
)

func parseIntCommas(t *testing.T, raw string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(strings.ReplaceAll(strings.TrimSpace(raw), ",", ""), 10, 64)
	if err != nil {
		t.Fatalf("parse count %q: %v", raw, err)
	}
	return n
}

func destinationTotal(t *testing.T, doc *goquery.Document, re *regexp.Regexp) int64 {
	t.Helper()
	text := strings.Join(strings.Fields(doc.Find("main").Text()), " ")
	m := re.FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("could not parse destination total with %q from main text %q", re.String(), text)
	}
	return parseIntCommas(t, m[1])
}

// TestHomeCardCountsMatchLinkedPageTotalsLive is the live prod-DSN gate:
// every counted home card's displayed number must equal the total the page
// its href opens reports on the same binary, so home and the destination can
// never drift silently again (fresh-eyes P0-7).
func TestHomeCardCountsMatchLinkedPageTotalsLive(t *testing.T) {
	base := gatekit.StartServer(t)
	homeDoc := gatekit.GetHTML(t, base, "/")

	type destCase struct {
		kind string
		href string
		re   *regexp.Regexp
	}
	cases := []destCase{
		{"talent", "/talents", liveTalentsTotalRe},
		{"title", "/titles", liveResultsTotalRe},
		{"mount", "/mounts", liveMountsTotalRe},
		{"item", "/items", liveResultsTotalRe},
		{"item_set", "/item-sets", liveResultsTotalRe},
		{"spell", "/spells", liveResultsTotalRe},
		{"zone", "/zones", liveResultsTotalRe},
		{"dungeon", "/dungeons", liveResultsTotalRe},
		{"quest", "/quests", liveResultsTotalRe},
		{"npc", "/npcs", liveResultsTotalRe},
		{"object", "/objects", liveResultsTotalRe},
		{"holiday", "/events", liveResultsTotalRe},
		{"faction", "/reputation", liveResultsTotalRe},
	}

	seen := map[string]bool{}
	for _, tc := range cases {
		seen[tc.kind] = true
		// Locate the home card by its href and read the displayed number.
		var card *goquery.Selection
		homeDoc.Find(".intent-card").EachWithBreak(func(_ int, s *goquery.Selection) bool {
			if href, _ := s.Attr("href"); href == tc.href {
				card = s
				return false
			}
			return true
		})
		if card == nil {
			t.Errorf("home card for %s (%s) missing", tc.kind, tc.href)
			continue
		}
		countSel := card.Find(`.icount[data-count-kind="` + tc.kind + `"]`)
		if countSel.Length() != 1 {
			t.Errorf("home card %s missing counted display", tc.kind)
			continue
		}
		homeCount := parseIntCommas(t, strings.TrimSpace(countSel.Text()))

		destDoc := gatekit.GetHTML(t, base, tc.href)
		destCount := destinationTotal(t, destDoc, tc.re)
		if homeCount != destCount {
			t.Errorf("home card %s shows %d but %s reports %d", tc.kind, homeCount, tc.href, destCount)
		}
	}

	// Every counted home card must be covered by the gate above.
	homeDoc.Find(".intent-card .icount[data-count-kind]").Each(func(_ int, s *goquery.Selection) {
		kind, _ := s.Attr("data-count-kind")
		if !seen[kind] {
			t.Errorf("counted home card kind %q has no destination check in this live gate", kind)
		}
	})
}