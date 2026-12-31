package camping

import (
	"strings"
	"testing"
)

func TestIsPlaceholderReagentPolish(t *testing.T) {
	for _, s := range []string{
		"Current beta profession recipe",
		"current beta profession recipe",
		"  BETA PROFESSION RECIPE ",
		"placeholder",
		"Placeholder reagent",
	} {
		if !isPlaceholderReagent(s) {
			t.Errorf("isPlaceholderReagent(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"Crystal Vial", "Empty Vial", "Primal Mana", ""} {
		if isPlaceholderReagent(s) {
			t.Errorf("isPlaceholderReagent(%q) = true, want false", s)
		}
	}
}

func polishPlaceholderQuerier() stubQuerier {
	return stubQuerier{
		objPresent: true,
		stPresent:  true,
		objects: []CampingObject{
			{
				ItemID: 279962, Profession: "Herbalism", SkillRequired: i64(1),
				EffectText: "A fragrant candle.",
				Reagents:   []Reagent{{ItemID: nil, Name: "Current beta profession recipe", Count: 1}},
				Source:     fixtureSource, SourceCommit: fixtureCommit, SourceLicense: "GPL-3.0-or-later",
			},
			{
				ItemID: 279956, Profession: "Herbalism", SkillRequired: i64(20),
				EffectText: "Restores mana at a well you place outdoors.",
				Reagents: []Reagent{
					{ItemID: nil, Name: "Current beta profession recipe", Count: 1},
					{ItemID: i64(12345), Name: "Crystal Vial", Count: 2},
				},
				Source: fixtureSource, SourceCommit: fixtureCommit, SourceLicense: "GPL-3.0-or-later",
			},
			{
				ItemID: 300002, Profession: "Blacksmithing", SkillRequired: i64(25),
				EffectText: "A portable forge.",
				Source:     fixtureSource, SourceCommit: fixtureCommit, SourceLicense: "GPL-3.0-or-later",
			},
		},
		items: map[string]ItemInfo{
			"279962": {Name: "Incense Candle", IconID: 135760},
			"279956": {Name: "Mana Well", IconID: 135761},
			"12345":  {Name: "Crystal Vial", IconID: 135762},
		},
	}
}

func TestPlaceholderReagentNeverRenderedPolish(t *testing.T) {
	SetIconDir("")
	t.Cleanup(func() { SetIconDir("") })
	code, body := serve(t, polishPlaceholderQuerier(), "/camping")
	if code != 200 {
		t.Fatalf("code=%d", code)
	}
	lower := strings.ToLower(body)
	if strings.Contains(lower, "current beta profession") || strings.Contains(lower, "beta profession recipe") {
		t.Error("placeholder reagent text rendered on page")
	}
	if !strings.Contains(body, "[Incense Candle]") {
		t.Error("Incense Candle card missing")
	}
	// Placeholder-only card and the reagent-less card both show the clean line.
	if got := strings.Count(body, "Reagents not yet recorded"); got < 2 {
		t.Errorf("Reagents not yet recorded count = %d, want >= 2", got)
	}
	// Real reagent still renders linked with its count; placeholder dropped.
	for _, want := range []string{
		`href="/items/12345" data-notthott="item:12345">[Crystal Vial]`,
		"2x ",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing real reagent %q", want)
		}
	}
	if strings.Contains(body, `href="#"`) {
		t.Error("href=# found")
	}
}
