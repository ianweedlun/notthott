package search

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

func waveAHrefs(hits []oracle2.SearchHit) []string {
	out := make([]string, 0, len(hits))
	for _, h := range hits {
		out = append(out, h.Href)
	}
	return out
}

// TestFilterMultiTokenHitsDeadMines pins the Wave A relevance rule: for the
// two-token query "dead mines", every token must match at a word boundary or
// the concatenated tokens must appear in the alphanumeric name. "Mine!" and
// "Deadliness" trigram noise is dropped; concatenated "Deadmines" records
// are kept.
func TestFilterMultiTokenHitsDeadMines(t *testing.T) {
	hits := []oracle2.SearchHit{
		{Kind: "item", ID: "1927", Name: "Deadmines Cleaver", Href: "/items/1927"},
		{Kind: "spell", ID: "30902", Name: "Deadliness", Href: "/spells/30902"},
		{Kind: "spell", ID: "1265054", Name: "Mine!", Href: "/spells/1265054"},
		{Kind: "spell", ID: "1265055", Name: "Mine!", Href: "/spells/1265055"},
		{Kind: "item", ID: "9999", Name: "Deadlines", Href: "/items/9999"},
		{Kind: "dungeon", ID: "36", Name: "Deadmines", Href: "/dungeons/36"},
		{Kind: "zone", ID: "1581", Name: "The Deadmines", Href: "/zones/1581"},
		{Kind: "object", ID: "1692", Name: "Deep Elem Mine", Href: "/objects/1692"},
		{Kind: "npc", ID: "598", Name: "Defias Miner", Href: "/npcs/598"},
	}
	got := filterMultiTokenHits(hits, "dead mines")
	want := []string{"/items/1927", "/dungeons/36", "/zones/1581"}
	if strings.Join(waveAHrefs(got), "|") != strings.Join(want, "|") {
		t.Fatalf("dead mines kept = %v, want %v", waveAHrefs(got), want)
	}
}

// TestFilterMultiTokenHitsSingleWordUnchanged pins that single-token queries
// (and queries below the applicability floor) pass hits through untouched.
func TestFilterMultiTokenHitsSingleWordUnchanged(t *testing.T) {
	hits := []oracle2.SearchHit{
		{Kind: "spell", ID: "116", Name: "Frostbolt", Href: "/spells/116"},
		{Kind: "item", ID: "3829", Name: "Frost Oil", Href: "/items/3829"},
	}
	for _, q := range []string{"frost", "a b", "ab"} {
		got := filterMultiTokenHits(hits, q)
		if strings.Join(waveAHrefs(got), "|") != "/spells/116|/items/3829" {
			t.Fatalf("query %q kept = %v, want unchanged", q, waveAHrefs(got))
		}
	}
}

// TestRankSearchHitsThunderPrefixQualityFirstItem pins the prefix-tier
// tie-break: within the prefix tier, items sort by quality DESC, so
// Thunderfury (quality 5) is the first item ahead of Thunderbrew's Boot
// Flask (quality 2) and Thunder Ale (quality 1) even when the input arrives
// in ID order. The exact-name spell [Thunder] still ranks first overall.
func TestRankSearchHitsThunderPrefixQualityFirstItem(t *testing.T) {
	q5, q2, q1 := 5, 2, 1
	hits := []oracle2.SearchHit{
		{Kind: "item", ID: "744", Name: "Thunderbrew's Boot Flask", Quality: &q2, Href: "/items/744"},
		{Kind: "item", ID: "2686", Name: "Thunder Ale", Quality: &q1, Href: "/items/2686"},
		{Kind: "item", ID: "4480", Name: "Thundering Charm", Quality: &q1, Href: "/items/4480"},
		{Kind: "item", ID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker", Quality: &q5, Href: "/items/19019"},
		{Kind: "spell", ID: "474564", Name: "Thunder", Href: "/spells/474564"},
		{Kind: "spell", ID: "926", Name: "Thunderclap", Href: "/spells/926"},
	}
	got := rankSearchHits(hits, "thunder", nil)
	if got[0].Href != "/spells/474564" {
		t.Fatalf("first hit = %s, want exact spell /spells/474564 (all=%v)", got[0].Href, waveAHrefs(got))
	}
	firstItem := "/items/19019"
	found := false
	for _, h := range got {
		if h.Kind == "item" {
			if h.Href != firstItem {
				t.Fatalf("first item = %s, want %s (all=%v)", h.Href, firstItem, waveAHrefs(got))
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no item hits ranked")
	}
	// Quality 2 flask stays ahead of quality 1 ale among the remaining items.
	pos := hitPositions(got)
	if pos["/items/744"] > pos["/items/2686"] {
		t.Fatalf("Thunderbrew's Boot Flask (%d) should outrank Thunder Ale (%d)", pos["/items/744"], pos["/items/2686"])
	}
}

// TestRankSearchHitsDeadMinesJoinedExactFirst pins that after the multi-token
// filter the exact concatenated-name record (the Deadmines dungeon) ranks
// first overall for "dead mines".
func TestRankSearchHitsDeadMinesJoinedExactFirst(t *testing.T) {
	hits := []oracle2.SearchHit{
		{Kind: "item", ID: "1927", Name: "Deadmines Cleaver", Href: "/items/1927"},
		{Kind: "spell", ID: "1265054", Name: "Mine!", Href: "/spells/1265054"},
		{Kind: "zone", ID: "1581", Name: "The Deadmines", Href: "/zones/1581"},
		{Kind: "dungeon", ID: "36", Name: "Deadmines", Href: "/dungeons/36"},
	}
	filtered := filterMultiTokenHits(hits, "dead mines")
	got := rankSearchHits(filtered, "dead mines", nil)
	if len(got) == 0 || got[0].Href != "/dungeons/36" {
		t.Fatalf("first hit = %v, want /dungeons/36 (all=%v)", waveAHrefs(got), waveAHrefs(got))
	}
	for _, h := range got {
		if h.Name == "Mine!" {
			t.Fatalf("Mine! noise survived ranking: %v", waveAHrefs(got))
		}
	}
}

// TestFilterInternalKindHitsAndGroups pins Wave A group suppression at the
// handler/group-builder level: internal kinds produce no groups and are
// dropped from the rendered hit set, while real kinds survive.
func TestFilterInternalKindHitsAndGroups(t *testing.T) {
	hits := []oracle2.SearchHit{
		{Kind: "item", ID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker", Href: "/items/19019"},
		{Kind: "item_detail", ID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker", Href: ""},
		{Kind: "object", ID: "19019", Name: "Box of Assorted Parts", Href: "/objects/19019"},
		{Kind: "object_spawn", ID: "19019", Name: "Box of Assorted Parts", Href: ""},
		{Kind: "quest_relation", ID: "19019", Name: "Some relation", Href: ""},
		{Kind: "trainer_service", ID: "19019", Name: "Some service", Href: ""},
	}
	filtered := filterInternalKindHits(hits)
	if got, want := strings.Join(waveAHrefs(filtered), "|"), "/items/19019|/objects/19019"; got != want {
		t.Fatalf("filterInternalKindHits = %v, want %v", waveAHrefs(filtered), want)
	}
	groups := groupSearchHits(hits, 0)
	var labels []string
	for _, g := range groups {
		labels = append(labels, g.Label)
		if g.Label == "Item detail rows" || g.Label == "Object spawn rows" {
			t.Fatalf("internal group survived groupSearchHits: %v", labels)
		}
	}
	if strings.Join(labels, "|") != "Items|Objects" {
		t.Fatalf("group labels = %v, want [Items Objects]", labels)
	}
}

// TestSearchHandlerHidesInternalKindGroups pins the rendered page: a real
// handler response for q=19019 shows the Items group and the item link, with
// no "Item detail rows" / "Object spawn rows" headers and no item_detail
// picker option.
func TestSearchHandlerHidesInternalKindGroups(t *testing.T) {
	mq := mockQuerier{resp: oracle2.SearchResponse{
		LiveKinds: []string{"item", "item_detail", "object", "object_spawn"},
		Hits: []oracle2.SearchHit{
			{Kind: "item", ID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker", Href: "/items/19019"},
			{Kind: "item_detail", ID: "19019", Name: "Thunderfury detail", Href: ""},
			{Kind: "object", ID: "19019", Name: "Box of Assorted Parts", Href: "/objects/19019"},
			{Kind: "object_spawn", ID: "19019", Name: "Box spawn", Href: ""},
		},
	}}
	router := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, "/search?q=19019", nil)
	req = req.WithContext(WithQuerier(req.Context(), mq))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, bad := range []string{"Item detail rows", "Object spawn rows", `<option value="item_detail"`, `<option value="object_spawn"`} {
		if strings.Contains(body, bad) {
			t.Errorf("rendered page contains internal marker %q", bad)
		}
	}
	if !strings.Contains(body, `href="/items/19019"`) {
		t.Error("rendered page missing /items/19019 link")
	}
	if !strings.Contains(body, ">Items <span") && !strings.Contains(body, "Items") {
		t.Error("rendered page missing Items group header")
	}
}
