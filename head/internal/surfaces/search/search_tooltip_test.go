package search

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

func TestTooltipSpecFromHref(t *testing.T) {
	cases := []struct {
		href string
		want string
	}{
		{"/items/19019", "item:19019"},
		{"/spells/116", "spell:116"},
		{"/quests/54", "quest:54"},
		{"/npcs/61", "npc:61"},
		{"/objects/1732", "object:1732"},
		{"/items/19019?tab=sources#top", "item:19019"},
		{"/factions/72", ""},
		{"/zones/1519", ""},
		{"/dungeons/34", ""},
		{"/vendors/123", ""},
		{"/items/abc", ""},
		{"/items/", ""},
		{"/items/19/extra", ""},
		{"", ""},
	}
	for _, tc := range cases {
		if got := tooltipSpecFromHref(tc.href); got != tc.want {
			t.Errorf("tooltipSpecFromHref(%q) = %q, want %q", tc.href, got, tc.want)
		}
	}
}

func TestSearchTooltipsFullPageAndHTMXPartial(t *testing.T) {
	q4 := 4
	q5 := 5
	hits := []oracle2.SearchHit{
		{Kind: "item", ID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker", Quality: &q5, IconID: 135349, Tier: 4, Href: "/items/19019"},
		{Kind: "spell", ID: "116", Name: "Frostbolt", Quality: &q4, IconID: 135846, Tier: 3, Href: "/spells/116"},
		{Kind: "quest", ID: "54", Name: "Report to Goldshire", Tier: 2, Href: "/quests/54"},
		{Kind: "npc", ID: "61", Name: "Thuros Lightfingers", Tier: 2, Href: "/npcs/61"},
		{Kind: "object", ID: "1732", Name: "Stormwind Mailbox", Tier: 1, Href: "/objects/1732"},
		{Kind: "faction", ID: "72", Name: "Stormwind", Tier: 3, Href: "/factions/72"},
		{Kind: "zone", ID: "1519", Name: "Stormwind City", Tier: 3, Href: "/zones/1519"},
		{Kind: "dungeon", ID: "34", Name: "The Stockade", Tier: 2, Href: "/dungeons/34"},
	}

	mq := mockQuerier{
		resp: oracle2.SearchResponse{
			LiveKinds: []string{"item", "spell", "quest", "npc", "object", "faction", "zone"},
			Hits:      hits,
		},
	}

	router := platform.NewRouter(nil, Routes())

	// 1. Full page render via HTTP
	req := httptest.NewRequest(http.MethodGet, "/search?q=stormwind", nil)
	req = req.WithContext(WithQuerier(req.Context(), mq))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("full page status=%d", rec.Code)
	}
	fullHTML := rec.Body.String()

	if got := strings.Count(fullHTML, `<script src="/embed/tooltips.js" defer></script>`); got != 1 {
		t.Fatalf("expected exactly 1 tooltip script tag in full page, got %d", got)
	}
	if got := strings.Count(fullHTML, "/embed/tooltips.js"); got != 1 {
		t.Fatalf("expected /embed/tooltips.js once in full page, got %d", got)
	}

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(fullHTML))
	if err != nil {
		t.Fatalf("parse full html: %v", err)
	}

	supportedRe := regexp.MustCompile(`^/(items|spells|quests|npcs|objects)/(\d+)$`)
	pluralToKind := map[string]string{
		"items":   "item",
		"spells":  "spell",
		"quests":  "quest",
		"npcs":    "npc",
		"objects": "object",
	}

	supportedSeen := 0
	doc.Find("main a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		dn, hasDN := s.Attr("data-notthott")
		if m := supportedRe.FindStringSubmatch(href); m != nil {
			supportedSeen++
			want := pluralToKind[m[1]] + ":" + m[2]
			if !hasDN || dn != want {
				t.Errorf("supported link %q: got data-notthott=%q (present=%v), want %q", href, dn, hasDN, want)
			}
		} else if strings.HasPrefix(href, "/factions/") || strings.HasPrefix(href, "/zones/") || strings.HasPrefix(href, "/dungeons/") {
			if hasDN {
				t.Errorf("unsupported link %q must NOT have data-notthott, got %q", href, dn)
			}
		}
	})
	if supportedSeen != 5 {
		t.Fatalf("expected 5 supported links in <main>, got %d", supportedSeen)
	}

	for _, unsup := range []string{"/factions/72", "/zones/1519", "/dungeons/34"} {
		sel := doc.Find("main a[href='" + unsup + "']")
		if sel.Length() != 1 {
			t.Fatalf("expected unsupported link %q in <main>", unsup)
		}
		if _, has := sel.Attr("data-notthott"); has {
			t.Errorf("unsupported link %q must not carry data-notthott", unsup)
		}
	}

	// 2. HTMX partial render via HTTP
	hxReq := httptest.NewRequest(http.MethodGet, "/search?q=stormwind", nil)
	hxReq.Header.Set("HX-Request", "true")
	hxReq = hxReq.WithContext(WithQuerier(hxReq.Context(), mq))
	hxRec := httptest.NewRecorder()
	router.ServeHTTP(hxRec, hxReq)
	if hxRec.Code != http.StatusOK {
		t.Fatalf("hx status=%d", hxRec.Code)
	}
	hxHTML := hxRec.Body.String()
	if strings.Contains(hxHTML, "/embed/tooltips.js") || strings.Contains(hxHTML, "<script") {
		t.Fatalf("HTMX partial must contain 0 script tags")
	}

	// 3. Direct partial template render check
	var partialBuf bytes.Buffer
	err = SearchResults(SearchViewModel{
		Query: "stormwind",
		Hits:  hits,
	}).Render(context.Background(), &partialBuf)
	if err != nil {
		t.Fatalf("SearchResults.Render: %v", err)
	}
	partialHTML := partialBuf.String()
	if strings.Contains(partialHTML, "/embed/tooltips.js") || strings.Contains(partialHTML, "<script") {
		t.Fatalf("direct SearchResults partial must contain 0 script tags")
	}
	if !strings.Contains(partialHTML, `data-notthott="item:19019"`) || !strings.Contains(partialHTML, `data-notthott="spell:116"`) {
		t.Fatalf("partial HTML missing expected data-notthott attributes")
	}
}
