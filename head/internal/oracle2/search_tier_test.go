package oracle2

import "testing"

func hitHrefs(hits []SearchHit) []string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.Href
	}
	return out
}

// TestRankSearchHitsExactIDFirst pins that an exact-ID hit (Tier == 4) stays
// ahead of every name match, regardless of kind or name tier.
func TestRankSearchHitsExactIDFirst(t *testing.T) {
	hits := []SearchHit{
		{Kind: "item", ID: "3090", Name: "Tome of Frostbolt", Href: "/items/3090"},
		{Kind: "spell", ID: "116", Name: "Frostbolt", Href: "/spells/116"},
		{Kind: "quest", ID: "19019", Name: "Unrelated Quest", Tier: 4, Href: "/quests/19019"},
	}
	got := RankSearchHitsTierFirst(hits, "19019", nil)
	if got[0].Kind != "quest" || got[0].ID != "19019" {
		t.Fatalf("first hit = %s/%s, want exact-ID quest/19019", got[0].Kind, got[0].ID)
	}
}

// TestRankSearchHitsExactNameBeatsCrossKindSubstring pins the locked rule:
// an exact-name spell outranks a cross-kind substring item.
func TestRankSearchHitsExactNameBeatsCrossKindSubstring(t *testing.T) {
	hits := []SearchHit{
		{Kind: "item", ID: "3090", Name: "Tome of Frostbolt", Href: "/items/3090"},
		{Kind: "item", ID: "8816", Name: "Tome of Frostbolt V", Href: "/items/8816"},
		{Kind: "spell", ID: "2259", Name: "Frostbolt", Href: "/spells/2259"},
		{Kind: "npc", ID: "448", Name: "Hogger", Href: "/npcs/448"},
	}
	got := RankSearchHitsTierFirst(hits, "Frostbolt", nil)
	if got[0].Kind != "spell" || got[0].ID != "2259" {
		t.Fatalf("first hit = %s/%s, want exact-name spell/2259", got[0].Kind, got[0].ID)
	}
	// Prefix rows ("Tome...") actually substring, both below the exact name.
	if got[1].Kind != "item" || got[1].ID != "3090" {
		t.Fatalf("second hit = %s/%s, want item/3090 (order preserved inside substring tier)", got[1].Kind, got[1].ID)
	}
}

// TestRankSearchHitsSpellRankTieBreak pins that same-name spells sort by their
// data-driven rank (Rank 1 before Rank 2 ... then unranked), not by ID.
func TestRankSearchHitsSpellRankTieBreak(t *testing.T) {
	hits := []SearchHit{
		{Kind: "spell", ID: "8407", Name: "Frostbolt", Href: "/spells/8407"},
		{Kind: "spell", ID: "205", Name: "Frostbolt", Href: "/spells/205"},
		{Kind: "spell", ID: "9672", Name: "Frostbolt", Href: "/spells/9672"},
		{Kind: "spell", ID: "116", Name: "Frostbolt", Href: "/spells/116"},
		{Kind: "spell", ID: "837", Name: "Frostbolt", Href: "/spells/837"},
	}
	ranks := map[string]int{"116": 1, "205": 2, "837": 3, "8407": 6}
	got := RankSearchHitsTierFirst(hits, "Frostbolt", ranks)
	want := []string{"/spells/116", "/spells/205", "/spells/837", "/spells/8407", "/spells/9672"}
	gotHrefs := hitHrefs(got)
	for i := range want {
		if gotHrefs[i] != want[i] {
			t.Fatalf("rank order = %v, want %v", gotHrefs, want)
		}
	}
}

// TestRankSearchHitsDeprecatedDemoted pins that a trailing DEPRECATED row is
// demoted behind live exact-name rows of the same tier.
func TestRankSearchHitsDeprecatedDemoted(t *testing.T) {
	hits := []SearchHit{
		{Kind: "item", ID: "17802", Name: "Thunderfury, Blessed Blade of the Windseeker DEPRECATED", Href: "/items/17802"},
		{Kind: "item", ID: "289294", Name: "Thunderfury, Blessed Blade of the Windseeker", Href: "/items/289294"},
		{Kind: "item", ID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker", Href: "/items/19019"},
	}
	got := RankSearchHitsTierFirst(hits, "thunderfury", nil)
	if got[len(got)-1].ID != "17802" {
		t.Fatalf("deprecated row not demoted: order = %v", hitHrefs(got))
	}
	if got[0].ID != "19019" || got[1].ID != "289294" {
		t.Fatalf("live exact-name order = %v, want 19019 then 289294", hitHrefs(got))
	}
}

// TestRankSearchHitsCommaSubtitleBase pins that a comma-titled record matches
// its base name in the exact-name tier (Thunderfury).
func TestRankSearchHitsCommaSubtitleBase(t *testing.T) {
	hits := []SearchHit{
		{Kind: "item", ID: "2686", Name: "Thunder Ale", Href: "/items/2686"},
		{Kind: "spell", ID: "21992", Name: "Thunderfury", Href: "/spells/21992"},
		{Kind: "item", ID: "19019", Name: "Thunderfury, Blessed Blade of the Windseeker", Href: "/items/19019"},
	}
	got := RankSearchHitsTierFirst(hits, "thunderfury", nil)
	if got[0].Kind != "item" || got[0].ID != "19019" {
		t.Fatalf("first hit = %s/%s, want item/19019 (KindOrder breaks exact-name tie)", got[0].Kind, got[0].ID)
	}
	if got[1].Kind != "spell" || got[1].ID != "21992" {
		t.Fatalf("second hit = %s/%s, want spell/21992", got[1].Kind, got[1].ID)
	}
	if got[2].ID != "2686" {
		t.Fatalf("third hit = %s/%s, want item/2686 (prefix last)", got[2].Kind, got[2].ID)
	}
}

// TestRankSearchHitsIdempotent pins that re-running the ranker on its own
// output returns the same order.
func TestRankSearchHitsIdempotent(t *testing.T) {
	hits := []SearchHit{
		{Kind: "item", ID: "3090", Name: "Tome of Frostbolt", Href: "/items/3090"},
		{Kind: "spell", ID: "205", Name: "Frostbolt", Href: "/spells/205"},
		{Kind: "spell", ID: "116", Name: "Frostbolt", Href: "/spells/116"},
		{Kind: "npc", ID: "448", Name: "Frostbolt Trainer", Href: "/npcs/448"},
	}
	ranks := map[string]int{"116": 1, "205": 2}
	once := RankSearchHitsTierFirst(hits, "frostbolt", ranks)
	twice := RankSearchHitsTierFirst(once, "frostbolt", ranks)
	for i := range once {
		if once[i].Href != twice[i].Href {
			t.Fatalf("not idempotent at %d: %v vs %v", i, hitHrefs(once), hitHrefs(twice))
		}
	}
}

// TestRankSearchHitsShortInputs pins the passthrough guards.
func TestRankSearchHitsShortInputs(t *testing.T) {
	one := []SearchHit{{Kind: "spell", ID: "116", Name: "Frostbolt", Href: "/spells/116"}}
	if got := RankSearchHitsTierFirst(one, "frostbolt", nil); len(got) != 1 || got[0].ID != "116" {
		t.Fatalf("single-hit passthrough changed: %+v", got)
	}
	two := []SearchHit{
		{Kind: "item", ID: "1", Name: "B", Href: "/items/1"},
		{Kind: "item", ID: "2", Name: "A", Href: "/items/2"},
	}
	if got := RankSearchHitsTierFirst(two, "  ", nil); got[0].ID != "1" || got[1].ID != "2" {
		t.Fatalf("blank query must preserve order, got %+v", got)
	}
}

func TestSearchTierMergeCapBounds(t *testing.T) {
	cases := []struct {
		limit int
		want  int
	}{
		{1, 100},
		{20, 100},
		{25, 100},
		{50, 200},
		{100, 400},
		{0, 200},
	}
	for _, tc := range cases {
		if got := SearchTierMergeCap(tc.limit); got != tc.want {
			t.Errorf("SearchTierMergeCap(%d) = %d, want %d", tc.limit, got, tc.want)
		}
	}
}

func TestParseSpellRankShared(t *testing.T) {
	if r, label, ok := ParseSpellRank("Rank 1"); !ok || r != 1 || label != "Rank 1" {
		t.Fatalf("ParseSpellRank(Rank 1) = (%d, %q, %v)", r, label, ok)
	}
	if _, _, ok := ParseSpellRank("Passive"); ok {
		t.Fatal("ParseSpellRank(Passive) must not report ok")
	}
}

func TestCleanSearchNameShared(t *testing.T) {
	if got := CleanSearchName("Vessel of Rebirth deprecated"); got != "Vessel of Rebirth" {
		t.Fatalf("CleanSearchName = %q", got)
	}
	if !IsDeprecatedSearchName("Name [DEPRECATED]") {
		t.Fatal("IsDeprecatedSearchName missed bracketed token")
	}
	if IsDeprecatedSearchName("Deprecated Dwarven Squire's Pants") {
		t.Fatal("IsDeprecatedSearchName must only match a trailing token")
	}
}
