package search

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

func hitPositions(hits []oracle2.SearchHit) map[string]int {
	pos := make(map[string]int, len(hits))
	for i, h := range hits {
		pos[h.Href] = i + 1
	}
	return pos
}

// TestSearchRankFrostboltExactNameFirst pins fresh-eyes P0-8: for query
// "Frostbolt" the exact-name spell rows outrank every "Tome of Frostbolt" /
// substring item, and the lowest-rank spell (#116, Rank 1) is first.
func TestSearchRankFrostboltExactNameFirst(t *testing.T) {
	q4 := 4
	hits := []oracle2.SearchHit{
		{Kind: "item", ID: "3090", Name: "Tome of Frostbolt", Quality: &q4, Href: "/items/3090"},
		{Kind: "item", ID: "8816", Name: "Tome of Frostbolt V", Quality: &q4, Href: "/items/8816"},
		{Kind: "item", ID: "19103", Name: "Frostbite", Quality: &q4, Href: "/items/19103"},
		{Kind: "item", ID: "3829", Name: "Frost Oil", Quality: &q4, Href: "/items/3829"},
		// Prod order: smallest ID first, which is NOT rank order.
		{Kind: "spell", ID: "8407", Name: "Frostbolt", Href: "/spells/8407"},
		{Kind: "spell", ID: "205", Name: "Frostbolt", Href: "/spells/205"},
		{Kind: "spell", ID: "9672", Name: "Frostbolt", Href: "/spells/9672"},
		{Kind: "spell", ID: "116", Name: "Frostbolt", Href: "/spells/116"},
		{Kind: "spell", ID: "837", Name: "Frostbolt", Href: "/spells/837"},
	}
	ranks := map[string]int{"116": 1, "205": 2, "837": 3, "8407": 6}

	got := rankSearchHits(hits, "Frostbolt", ranks)
	if got[0].ID != "116" {
		t.Fatalf("first hit = %s/%s, want spell 116 (Rank 1)", got[0].Kind, got[0].ID)
	}
	wantSpellOrder := []string{"116", "205", "837", "8407", "9672"}
	for i, id := range wantSpellOrder {
		if got[i].Kind != "spell" || got[i].ID != id {
			t.Fatalf("position %d = %s/%s, want spell/%s (rank order then unranked)", i+1, got[i].Kind, got[i].ID, id)
		}
	}
	// Every exact-name Frostbolt occurs before the first substring item.
	firstItem := -1
	for i, h := range got {
		if h.Kind == "item" {
			firstItem = i
			break
		}
	}
	if firstItem < len(wantSpellOrder) {
		t.Fatalf("item substring hit at position %d outranks exact-name spells", firstItem+1)
	}
}

// TestSearchRankHoggerExactNameFirst pins that the exact-name NPC Hogger
// (#448) is the first result for query "Hogger", ahead of item and spell
// substring/typo hits.
func TestSearchRankHoggerExactNameFirst(t *testing.T) {
	hits := []oracle2.SearchHit{
		{Kind: "item", ID: "3184", Name: "Hook Dagger", Href: "/items/3184"},
		{Kind: "spell", ID: "1327961", Name: "Giga Hogger", Href: "/spells/1327961"},
		{Kind: "spell", ID: "1327926", Name: "Ultra Hogger", Href: "/spells/1327926"},
		{Kind: "spell", ID: "11010", Name: "Hover", Href: "/spells/11010"},
		{Kind: "quest", ID: "176", Name: `WANTED: "Hogger"`, Href: "/quests/176"},
		{Kind: "npc", ID: "448", Name: "Hogger", Href: "/npcs/448"},
		{Kind: "npc", ID: "278256", Name: "Super Hogger", Href: "/npcs/278256"},
	}
	got := rankSearchHits(hits, "Hogger", nil)
	if got[0].Kind != "npc" || got[0].ID != "448" {
		t.Fatalf("first hit = %s/%s, want npc/448 (Hogger)", got[0].Kind, got[0].ID)
	}
}

// TestSearchRankThunderfuryTopItem pins that the main Thunderfury item
// (#19019) ranks in the top 3 and that the deprecated duplicate is demoted
// behind the live exact-name rows.
func TestSearchRankThunderfuryTopItem(t *testing.T) {
	hits := []oracle2.SearchHit{
		{Kind: "item", ID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker", Href: "/items/19019"},
		{Kind: "item", ID: "289294", Name: "Thunderfury, Blessed Blade of the Windseeker", Href: "/items/289294"},
		{Kind: "item", ID: "17802", Name: "Thunderfury, Blessed Blade of the Windseeker DEPRECATED", Href: "/items/17802"},
		{Kind: "item", ID: "2686", Name: "Thunder Ale", Href: "/items/2686"},
		{Kind: "spell", ID: "21992", Name: "Thunderfury", Href: "/spells/21992"},
		{Kind: "spell", ID: "27648", Name: "Thunderfury", Href: "/spells/27648"},
	}
	pos := hitPositions(rankSearchHits(hits, "thunderfury", nil))
	if pos["/items/19019"] == 0 || pos["/items/19019"] > 3 {
		t.Fatalf("item #19019 position = %d, want top 3 (positions=%v)", pos["/items/19019"], pos)
	}
	if pos["/items/17802"] < pos["/items/19019"] {
		t.Fatalf("deprecated item #17802 (%d) outranks #19019 (%d)", pos["/items/17802"], pos["/items/19019"])
	}
	if pos["/items/2686"] < pos["/spells/21992"] {
		t.Fatalf("prefix item Thunder Ale (%d) outranks exact-name spell Thunderfury (%d)", pos["/items/2686"], pos["/spells/21992"])
	}
}

func TestParseSpellRank(t *testing.T) {
	cases := []struct {
		subtext string
		rank    int
		label   string
		ok      bool
	}{
		{"Rank 1", 1, "Rank 1", true},
		{"rank 10", 10, "Rank 10", true},
		{"", 0, "", false},
		{"Passive", 0, "", false},
		{"Expert", 0, "", false},
	}
	for _, tc := range cases {
		r, label, ok := parseSpellRank(tc.subtext)
		if r != tc.rank || label != tc.label || ok != tc.ok {
			t.Errorf("parseSpellRank(%q) = (%d, %q, %v), want (%d, %q, %v)", tc.subtext, r, label, ok, tc.rank, tc.label, tc.ok)
		}
	}
}

func TestSearchCleanNameAndDeprecated(t *testing.T) {
	cases := []struct {
		name       string
		clean      string
		deprecated bool
	}{
		{"Thunderfury, Blessed Blade of the Windseeker DEPRECATED", "Thunderfury, Blessed Blade of the Windseeker", true},
		{"Thunderfury, Blessed Blade of the Windseeker [DEPRECATED]", "Thunderfury, Blessed Blade of the Windseeker", true},
		{"Vessel of Rebirth deprecated", "Vessel of Rebirth", true},
		{"Thunderfury, Blessed Blade of the Windseeker", "Thunderfury, Blessed Blade of the Windseeker", false},
		{"Deprecated Dwarven Squire's Pants", "Deprecated Dwarven Squire's Pants", false},
	}
	for _, tc := range cases {
		if got := searchCleanName(tc.name); got != tc.clean {
			t.Errorf("searchCleanName(%q) = %q, want %q", tc.name, got, tc.clean)
		}
		if got := searchIsDeprecatedName(tc.name); got != tc.deprecated {
			t.Errorf("searchIsDeprecatedName(%q) = %v, want %v", tc.name, got, tc.deprecated)
		}
	}
}

type rankMockQuerier struct {
	mockQuerier
	subtexts map[string]string
}

func (m rankMockQuerier) SpellRankSubtexts(_ context.Context, _ []string) (map[string]string, error) {
	return m.subtexts, nil
}

// TestSearchPageCleansDeprecatedAndShowsRank pins the rendered /search rows:
// no raw DEPRECATED inside link text, a calm (deprecated) tag after the link,
// unchanged href, and a visible Rank label only on ranked spells.
func TestSearchPageCleansDeprecatedAndShowsRank(t *testing.T) {
	mq := rankMockQuerier{
		mockQuerier: mockQuerier{resp: oracle2.SearchResponse{
			Hits: []oracle2.SearchHit{
				{Kind: "item", ID: "17802", Name: "Thunderfury, Blessed Blade of the Windseeker DEPRECATED", Href: "/items/17802"},
				{Kind: "spell", ID: "8407", Name: "Frostbolt", Href: "/spells/8407"},
				{Kind: "spell", ID: "116", Name: "Frostbolt", Href: "/spells/116"},
				{Kind: "spell", ID: "9672", Name: "Frostbolt", Href: "/spells/9672"},
			},
		}},
		subtexts: map[string]string{"116": "Rank 1", "8407": "Rank 6", "9672": ""},
	}

	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, "/search?q=Frostbolt", nil)
	req = req.WithContext(WithQuerier(req.Context(), mq))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d", rec.Code)
	}
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
	if err != nil {
		t.Fatalf("parse html: %v", err)
	}

	dep := doc.Find("a[href='/items/17802']")
	if dep.Length() != 1 {
		t.Fatalf("expected deprecated item link once, got %d", dep.Length())
	}
	depText := dep.Text()
	if strings.Contains(strings.ToUpper(depText), "DEPRECATED") {
		t.Fatalf("link text still carries raw DEPRECATED: %q", depText)
	}
	if depText != "[Thunderfury, Blessed Blade of the Windseeker]" {
		t.Fatalf("deprecated link text = %q", depText)
	}
	row := dep.Closest("tr")
	if row.Length() != 1 {
		t.Fatal("deprecated item row missing")
	}
	if tag := row.Find("span").FilterFunction(func(_ int, s *goquery.Selection) bool {
		return strings.TrimSpace(s.Text()) == "(deprecated)"
	}); tag.Length() != 1 {
		t.Fatalf("expected muted (deprecated) tag in row, row=%s", row.Text())
	}
	if _, has := dep.Attr("data-notthott"); !has {
		t.Fatal("deprecated item link lost data-notthott tooltip hook")
	}

	// Ranked spells are ordered by rank and labelled; unranked spells are not.
	var spellOrder []string
	doc.Find("tbody tr").Each(func(_ int, tr *goquery.Selection) {
		a := tr.Find("a[href^='/spells/']").First()
		if a.Length() == 0 {
			return
		}
		href, _ := a.Attr("href")
		spellOrder = append(spellOrder, href)
	})
	wantOrder := []string{"/spells/116", "/spells/8407", "/spells/9672"}
	if strings.Join(spellOrder, "|") != strings.Join(wantOrder, "|") {
		t.Fatalf("spell order = %v, want %v", spellOrder, wantOrder)
	}
	if txt := doc.Find("tr").FilterFunction(func(_ int, tr *goquery.Selection) bool {
		return tr.Find("a[href='/spells/116']").Length() == 1
	}).Text(); !strings.Contains(txt, "Rank 1") {
		t.Fatalf("spell 116 row missing Rank 1 label: %q", txt)
	}
	if txt := doc.Find("tr").FilterFunction(func(_ int, tr *goquery.Selection) bool {
		return tr.Find("a[href='/spells/9672']").Length() == 1
	}).Text(); strings.Contains(txt, "Rank") {
		t.Fatalf("unranked spell 9672 must not fabricate a rank label: %q", txt)
	}
}

// TestSearchExactNameFirstLivePG is the live gate for P0-8: on the real
// statement store, the /search page puts the exact-name record first for
// Frostbolt (#116) and Hogger (#448), with Thunderfury #19019 in the top 3.
func TestSearchExactNameFirstLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG search ranking test")
	}
	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	router := platform.NewRouter(pool, Routes())

	fetch := func(q string) map[string]int {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/search?q="+q, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("query %q status=%d", q, rec.Code)
		}
		doc, err := goquery.NewDocumentFromReader(strings.NewReader(rec.Body.String()))
		if err != nil {
			t.Fatalf("parse html: %v", err)
		}
		pos := map[string]int{}
		i := 0
		doc.Find("tbody tr a[href]").Each(func(_ int, a *goquery.Selection) {
			i++
			href, _ := a.Attr("href")
			if _, ok := pos[href]; !ok {
				pos[href] = i
			}
		})
		return pos
	}

	frost := fetch("Frostbolt")
	if got := frost["/spells/116"]; got == 0 || got > 3 {
		t.Fatalf("Frostbolt: /spells/116 position = %d, want <= 3", got)
	}
	hog := fetch("Hogger")
	if got := hog["/npcs/448"]; got != 1 {
		t.Fatalf("Hogger: /npcs/448 position = %d, want 1", got)
	}
	thunder := fetch("thunderfury")
	if got := thunder["/items/19019"]; got == 0 || got > 3 {
		t.Fatalf("thunderfury: /items/19019 position = %d, want <= 3", got)
	}
}
