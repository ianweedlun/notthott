package records_test

import (
	"context"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/gatekit"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Live gate for the curated default browse views on /spells and /objects
// (owner-approved curated-default pass, 2026-12-30). The existing
// browse_curation_gate_test.go stays untouched and must pass alongside this.
func TestBrowseCuratedDefaultLiveGate(t *testing.T) {
	pool := gatekit.ReadOnlyPool(t)
	base := gatekit.StartServer(t)
	ctx := context.Background()

	rawSpell, err := oracle2.QueryBrowseRecords(ctx, pool, "spell", oracle2.BrowseFilter{Page: 1, PageSize: 40})
	if err != nil {
		t.Fatalf("raw spell query: %v", err)
	}
	rawObject, err := oracle2.QueryBrowseRecords(ctx, pool, "object", oracle2.BrowseFilter{Page: 1, PageSize: 50})
	if err != nil {
		t.Fatalf("raw object query: %v", err)
	}
	rawSpellHrefs := rawIDsToHrefs("/spells/", rawSpell.Rows)
	rawObjectHrefs := rawIDsToHrefs("/objects/", rawObject.Rows)

	// ---- /spells default curated view ----
	spellDoc := gatekit.GetHTML(t, base, "/spells")
	spellRows := browseGateRows(spellDoc)
	if len(spellRows) != 40 {
		t.Fatalf("/spells curated page 1 rows = %d, want 40", len(spellRows))
	}
	assertCuratedRowsClean(t, "/spells", spellRows)
	if got, want := browseGateTotal(t, "/spells", spellDoc), browseGateSQLCount(t, "spell"); got != want {
		t.Errorf("/spells raw rmeta total = %d, want SQL %d", got, want)
	}
	for _, row := range spellRows {
		if got := curatedOwnerJunkSpell(row.Name); got {
			t.Errorf("/spells curated page 1 leaked dev/owner example %q", row.Name)
		}
	}
	if got := curatedRmetaText(spellDoc); !strings.Contains(got, "Showing") || !strings.Contains(got, "of") {
		t.Errorf("/spells missing Showing rmeta: %q", got)
	}
	curatedBanner := curatedBannerText(spellDoc)
	if !strings.Contains(curatedBanner, "Player-facing view (internal and test entries hidden)") {
		t.Errorf("/spells missing curated view banner: %q", curatedBanner)
	}
	if !strings.Contains(curatedBanner, "unique names") {
		t.Errorf("/spells banner missing unique-name count: %q", curatedBanner)
	}
	if txt, href := curatedBannerHref(spellDoc, "Show all spells"); txt == "" || href != "/spells?all=1" {
		t.Errorf("/spells Show-all link = %q %q, want /spells?all=1", txt, href)
	}
	if strings.Contains(curatedBanner, "OBJECT") {
		t.Errorf("/spells banner leaked OBJECT: %q", curatedBanner)
	}

	// Page 2 must be curated too (filter is SQL-side across all pages) and
	// must not repeat any page-1 name.
	next := spellDoc.Find("nav.pager a[rel='next']").AttrOr("href", "")
	if next == "" {
		t.Fatal("/spells curated page 1 missing next link")
	}
	if hasQueryParam(next, "all") {
		t.Errorf("/spells default next link must not carry all: %q", next)
	}
	spellDoc2 := gatekit.GetHTML(t, base, next)
	spellRows2 := browseGateRows(spellDoc2)
	if len(spellRows2) != 40 {
		t.Fatalf("/spells curated page 2 rows = %d, want 40", len(spellRows2))
	}
	assertCuratedRowsClean(t, "/spells?page=2", spellRows2)
	seen := map[string]bool{}
	for _, r := range spellRows {
		seen[strings.ToLower(r.Name)] = true
	}
	for _, r := range spellRows2 {
		if seen[strings.ToLower(r.Name)] {
			t.Errorf("/spells curated page 2 repeated a page-1 name: %q", r.Name)
		}
	}

	// ---- /spells?all=1 raw parity view ----
	spellAllDoc := gatekit.GetHTML(t, base, "/spells?all=1")
	if got := curatedRowHrefs(spellAllDoc); strings.Join(got, "|") != strings.Join(rawSpellHrefs, "|") {
		t.Errorf("/spells?all=1 first-page href sequence differs from raw query\ngot:  %v\nwant: %v", got, rawSpellHrefs)
	}
	if got := curatedRmetaText(spellAllDoc); !strings.Contains(got, "(all entries)") {
		t.Errorf("/spells?all=1 rmeta missing (all entries): %q", got)
	}
	if txt, href := curatedBannerHref(spellAllDoc, "Back to curated player view"); txt == "" || href != "/spells" {
		t.Errorf("/spells?all=1 Back link = %q %q, want /spells", txt, href)
	}
	allNext := spellAllDoc.Find("nav.pager a[rel='next']").AttrOr("href", "")
	if allNext == "" || !hasQueryParam(allNext, "all") {
		t.Errorf("/spells?all=1 next link must preserve all=1: %q", allNext)
	}
	spellAll2 := gatekit.GetHTML(t, base, allNext)
	if got := len(browseGateRows(spellAll2)); got != 40 {
		t.Errorf("/spells?all=1 page 2 rows = %d, want 40", got)
	}

	// ---- filters compose with curated default ----
	frostDoc := gatekit.GetHTML(t, base, "/spells?q=Frostbolt")
	frostRows := browseGateRows(frostDoc)
	if len(frostRows) == 0 {
		t.Fatal("/spells?q=Frostbolt curated returned 0 rows")
	}
	found116 := false
	for _, row := range frostRows {
		if !strings.Contains(strings.ToLower(row.Name), "frostbolt") {
			t.Errorf("/spells?q=Frostbolt row name %q does not match query", row.Name)
		}
	}
	for _, href := range curatedRowHrefs(frostDoc) {
		if href == "/spells/116" {
			found116 = true
		}
	}
	if !found116 {
		t.Errorf("/spells?q=Frostbolt curated missing /spells/116 (hrefs=%v)", curatedRowHrefs(frostDoc))
	}
	if got, want := browseGateTotal(t, "/spells?q=Frostbolt", frostDoc), curatedSQLCountName(t, ctx, "spell", "Frostbolt"); got != want {
		t.Errorf("/spells?q=Frostbolt rmeta total = %d, want SQL %d", got, want)
	}
	if _, href := curatedBannerHref(frostDoc, "Show all spells"); !hasQueryParam(href, "all") || !hasQueryParam(href, "q") {
		t.Errorf("/spells?q=Frostbolt Show-all href lost filter/all: %q", href)
	}

	// A raw-only dev name is hidden by default, honestly disclosed, and
	// reachable via Show all.
	devDoc := gatekit.GetHTML(t, base, "/spells?q=1d6")
	if rows := browseGateRows(devDoc); len(rows) != 0 {
		t.Errorf("/spells?q=1d6 curated rows = %v, want 0", rows)
	}
	_, raw := gatekit.RawGet(t, base, "/spells?q=1d6")
	if !strings.Contains(raw, "No player-facing spells match these filters") {
		t.Errorf("/spells?q=1d6 empty copy should name player-facing view: %s", raw)
	}
	// Empty state still offers the raw view link.
	showDevHref, showDevTxt := curatedAnyLinkHref(devDoc, "Show all spells")
	if showDevTxt == "" || !hasQueryParam(showDevHref, "all") || !hasQueryParam(showDevHref, "q") {
		t.Errorf("/spells?q=1d6 Show-all link = %q %q, want all=1&q=1d6", showDevTxt, showDevHref)
	}
	devAllRows := browseGateRows(gatekit.GetHTML(t, base, showDevHref))
	if len(devAllRows) != 1 || devAllRows[0].Name != "1d6" {
		t.Errorf("/spells?q=1d6&all=1 rows = %v, want single 1d6 row", devAllRows)
	}

	// class_set and power filters remain on the curated SQL path.
	csDoc := gatekit.GetHTML(t, base, "/spells?class_set=3")
	csRows := browseGateRows(csDoc)
	if len(csRows) == 0 {
		t.Fatal("/spells?class_set=3 curated returned 0 rows")
	}
	assertCuratedRowsClean(t, "/spells?class_set=3", csRows)
	powerDoc := gatekit.GetHTML(t, base, "/spells?power=Mana")
	powerRows := browseGateRows(powerDoc)
	if len(powerRows) == 0 {
		t.Fatal("/spells?power=Mana curated returned 0 rows")
	}
	assertCuratedRowsClean(t, "/spells?power=Mana", powerRows)
	if got, want := browseGateTotal(t, "/spells?power=Mana", powerDoc), curatedSQLCountPower(t, ctx, "Mana"); got != want {
		t.Errorf("/spells?power=Mana rmeta total = %d, want SQL %d", got, want)
	}

	// ---- /objects default curated view ----
	objDoc := gatekit.GetHTML(t, base, "/objects")
	objRows := browseGateRows(objDoc)
	if len(objRows) != 50 {
		t.Fatalf("/objects curated page 1 rows = %d, want 50", len(objRows))
	}
	assertCuratedRowsClean(t, "/objects", objRows)
	for _, row := range objRows {
		for _, bad := range []string{"Abom Wing Eye Portal", "Abandon hope", "Doodad_", "Collision"} {
			if strings.Contains(row.Name, bad) {
				t.Errorf("/objects curated page 1 leaked dev object %q: %q", bad, row.Name)
			}
		}
	}
	if got := objDoc.Find("ul.results > li .badge").Length(); got != 0 {
		t.Errorf("/objects default rows still render %d kind badge(s) (OBJECT)", got)
	}
	objDoc.Find("ul.results > li").Each(func(i int, li *goquery.Selection) {
		visible := visibleOutsideDetails(li)
		if regexp.MustCompile(`\bOBJECT\b`).MatchString(visible) {
			t.Errorf("/objects row %d still shows OBJECT label outside details: %q", i, visible)
		}
	})
	if got, want := browseGateTotal(t, "/objects", objDoc), browseGateSQLCount(t, "object"); got != want {
		t.Errorf("/objects raw rmeta total = %d, want SQL %d", got, want)
	}
	objBanner := curatedBannerText(objDoc)
	if !strings.Contains(objBanner, "Player-facing view (internal and test entries hidden)") {
		t.Errorf("/objects missing curated banner: %q", objBanner)
	}
	if txt, href := curatedBannerHref(objDoc, "Show all objects"); txt == "" || href != "/objects?all=1" {
		t.Errorf("/objects Show-all link = %q %q, want /objects?all=1", txt, href)
	}

	objNext := objDoc.Find("nav.pager a[rel='next']").AttrOr("href", "")
	if objNext == "" {
		t.Fatal("/objects curated page 1 missing next link")
	}
	if hasQueryParam(objNext, "all") {
		t.Errorf("/objects default next link must not carry all: %q", objNext)
	}
	objRows2 := browseGateRows(gatekit.GetHTML(t, base, objNext))
	if len(objRows2) != 50 {
		t.Errorf("/objects curated page 2 rows = %d, want 50", len(objRows2))
	}
	assertCuratedRowsClean(t, "/objects?page=2", objRows2)
	objSeen := map[string]bool{}
	for _, r := range objRows {
		objSeen[strings.ToLower(r.Name)] = true
	}
	for _, r := range objRows2 {
		if objSeen[strings.ToLower(r.Name)] {
			t.Errorf("/objects curated page 2 repeated a page-1 name: %q", r.Name)
		}
	}

	// ---- /objects?all=1 raw parity view ----
	objAllDoc := gatekit.GetHTML(t, base, "/objects?all=1")
	if got := curatedRowHrefs(objAllDoc); strings.Join(got, "|") != strings.Join(rawObjectHrefs, "|") {
		t.Errorf("/objects?all=1 first-page href sequence differs from raw query\ngot:  %v\nwant: %v", got, rawObjectHrefs)
	}
	if got := curatedRmetaText(objAllDoc); !strings.Contains(got, "(all entries)") {
		t.Errorf("/objects?all=1 rmeta missing (all entries): %q", got)
	}
	if txt, href := curatedBannerHref(objAllDoc, "Back to curated player view"); txt == "" || href != "/objects" {
		t.Errorf("/objects?all=1 Back link = %q %q, want /objects", txt, href)
	}
	objAllNext := objAllDoc.Find("nav.pager a[rel='next']").AttrOr("href", "")
	if objAllNext == "" || !hasQueryParam(objAllNext, "all") {
		t.Errorf("/objects?all=1 next link must preserve all=1: %q", objAllNext)
	}

	// ---- object filters compose with curated default ----
	anvilDoc := gatekit.GetHTML(t, base, "/objects?q=Anvil")
	anvilRows := browseGateRows(anvilDoc)
	if len(anvilRows) == 0 {
		t.Fatal("/objects?q=Anvil curated returned 0 rows (real anvils must remain)")
	}
	for _, row := range anvilRows {
		if !strings.Contains(strings.ToLower(row.Name), "anvil") {
			t.Errorf("/objects?q=Anvil curated row %q does not match query", row.Name)
		}
	}
	if got, want := browseGateTotal(t, "/objects?q=Anvil", anvilDoc), curatedSQLCountName(t, ctx, "object", "Anvil"); got != want {
		t.Errorf("/objects?q=Anvil rmeta total = %d, want SQL %d", got, want)
	}

	abomDoc := gatekit.GetHTML(t, base, "/objects?q=Abom")
	if rows := browseGateRows(abomDoc); len(rows) != 0 {
		t.Errorf("/objects?q=Abom curated rows = %v, want dev Abom objects hidden", rows)
	}
	if _, raw := gatekit.RawGet(t, base, "/objects?q=Abom"); !strings.Contains(raw, "No player-facing objects match these filters") {
		t.Errorf("/objects?q=Abom empty copy should name player-facing view: %s", raw)
	}
	abomShowHref, abomShowTxt := curatedAnyLinkHref(abomDoc, "Show all objects")
	if abomShowTxt == "" || !hasQueryParam(abomShowHref, "all") || !hasQueryParam(abomShowHref, "q") {
		t.Errorf("/objects?q=Abom Show-all link = %q %q, want all=1&q=Abom", abomShowTxt, abomShowHref)
	}
	abomAllRows := browseGateRows(gatekit.GetHTML(t, base, abomShowHref))
	if len(abomAllRows) == 0 {
		t.Errorf("/objects?q=Abom&all=1 returned no rows; expected the hidden Abom dev objects")
	}

	// ---- filter controls / option sequences unchanged ----
	for _, pair := range [][2]string{
		{"/spells", "/spells?all=1"},
		{"/objects", "/objects?all=1"},
	} {
		a := curatedOptionValues(gatekit.GetHTML(t, base, pair[0]))
		b := curatedOptionValues(gatekit.GetHTML(t, base, pair[1]))
		if len(a) == 0 {
			t.Errorf("%s has no filter selects", pair[0])
		}
		for name, va := range a {
			vb, ok := b[name]
			if !ok || strings.Join(va, ",") != strings.Join(vb, ",") {
				t.Errorf("%s select %q option values differ from %s: %v vs %v", pair[0], name, pair[1], va, vb)
			}
		}
	}
}

func rawIDsToHrefs(prefix string, rows []oracle2.BrowseRow) []string {
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, prefix+r.ID)
	}
	return out
}

func curatedRowHrefs(doc *goquery.Document) []string {
	var out []string
	doc.Find(browseGateRowSelector).FilterFunction(func(_ int, s *goquery.Selection) bool {
		if !s.Is("tr") {
			return true
		}
		return s.Find("td a[href]").Length() >= 1
	}).Each(func(_ int, row *goquery.Selection) {
		var href string
		if row.Is("tr") {
			row.Find("a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
				if strings.TrimSpace(a.Text()) != "" {
					href = a.AttrOr("href", "")
					return false
				}
				return true
			})
		} else {
			href = row.Find("a[href]").First().AttrOr("href", "")
		}
		if href != "" {
			out = append(out, href)
		}
	})
	return out
}

func curatedOptionValues(doc *goquery.Document) map[string][]string {
	out := map[string][]string{}
	doc.Find("form.bfilters select").Each(func(_ int, s *goquery.Selection) {
		name := s.AttrOr("name", "")
		var vals []string
		s.Find("option").Each(func(_ int, o *goquery.Selection) {
			vals = append(vals, o.AttrOr("value", ""))
		})
		out[name] = vals
	})
	return out
}

func curatedRmetaText(doc *goquery.Document) string {
	out := ""
	doc.Find("p.rmeta").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		txt := strings.Join(strings.Fields(s.Text()), " ")
		if strings.Contains(txt, "Showing") {
			out = txt
			return false
		}
		return true
	})
	return out
}

func curatedBannerText(doc *goquery.Document) string {
	out := ""
	doc.Find("p.rmeta").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		txt := strings.Join(strings.Fields(s.Text()), " ")
		if !strings.Contains(txt, "Showing") && (strings.Contains(txt, "Player-facing view") || strings.Contains(txt, "All entries")) {
			out = txt
			return false
		}
		return true
	})
	return out
}

func curatedBannerHref(doc *goquery.Document, linkSubstr string) (string, string) {
	var txt, href string
	doc.Find("p.rmeta a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		if strings.Contains(a.Text(), linkSubstr) {
			txt = strings.TrimSpace(a.Text())
			href = a.AttrOr("href", "")
			return false
		}
		return true
	})
	return txt, href
}

func curatedAnyLinkHref(doc *goquery.Document, linkSubstr string) (string, string) {
	var txt, href string
	doc.Find("a[href]").EachWithBreak(func(_ int, a *goquery.Selection) bool {
		if strings.Contains(a.Text(), linkSubstr) {
			txt = strings.TrimSpace(a.Text())
			href = a.AttrOr("href", "")
			return false
		}
		return true
	})
	return href, txt
}

func hasQueryParam(href, key string) bool {
	u, err := url.Parse(href)
	if err != nil {
		return false
	}
	return u.Query().Has(key)
}

func curatedOwnerJunkSpell(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	if strings.HasPrefix(low, "ab effect") || strings.HasPrefix(low, "about to spawn") {
		return true
	}
	if low == "1d6" || regexp.MustCompile(`^-[0-9.]+%`).MatchString(low) {
		return true
	}
	return false
}

func assertCuratedRowsClean(t *testing.T, path string, rows []browseGateRow) {
	t.Helper()
	seen := map[string]bool{}
	for i, row := range rows {
		if row.Name == "" {
			t.Errorf("%s row %d: empty name", path, i)
			continue
		}
		if browseGateTestMarkerRe.MatchString(row.Name) {
			t.Errorf("%s row %d: test/placeholder marker leaked: %q", path, i, row.Name)
		}
		if browseGateVersionRe.MatchString(row.Name) {
			t.Errorf("%s row %d: version-prefixed name leaked: %q", path, i, row.Name)
		}
		key := strings.ToLower(row.Name)
		if seen[key] {
			t.Errorf("%s row %d: duplicate lowercase name in curated results: %q", path, i, row.Name)
		}
		seen[key] = true
	}
}

func visibleOutsideDetails(sel *goquery.Selection) string {
	clone := sel.Clone()
	clone.Find("details").Remove()
	return strings.Join(strings.Fields(clone.Text()), " ")
}

func curatedSQLCountName(t *testing.T, ctx context.Context, kind, q string) int64 {
	t.Helper()
	pool := gatekit.ReadOnlyPool(t)
	var n int64
	if err := pool.QueryRow(ctx, `
SELECT count(*)::bigint
  FROM public.entities e
  JOIN public.v_field_provenance n ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'
 WHERE e.kind = $1 AND (n.value_json #>> '{}') ILIKE $2`, kind, "%"+q+"%").Scan(&n); err != nil {
		t.Fatalf("curated SQL name count (%s %q): %v", kind, q, err)
	}
	return n
}

func curatedSQLCountPower(t *testing.T, ctx context.Context, power string) int64 {
	t.Helper()
	pool := gatekit.ReadOnlyPool(t)
	var n int64
	if err := pool.QueryRow(ctx, `
SELECT count(DISTINCT e.id)::bigint
  FROM public.entities e
 WHERE e.kind = 'spell'
   AND EXISTS (SELECT 1 FROM public.field_provenance_mat fpc
                WHERE fpc.kind = 'spell' AND fpc.entity_id = e.id AND fpc.property = 'power_cost'
                  AND substring(fpc.value_json #>> '{}' from '^[0-9]+%? ([A-Za-z]+)') = $1)`, power).Scan(&n); err != nil {
		t.Fatalf("curated SQL power count (%s): %v", power, err)
	}
	return n
}
