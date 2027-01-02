package records

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func assertCleanDesc(t *testing.T, got string) {
	t.Helper()
	if got == "" {
		t.Fatal("description is empty, want non-empty")
	}
	if n := utf8.RuneCountInString(got); n > maxMetaDescriptionRunes {
		t.Errorf("description length %d runes > %d: %q", n, maxMetaDescriptionRunes, got)
	}
	if !utf8.ValidString(got) {
		t.Errorf("description is not valid UTF-8: %q", got)
	}
	for _, bad := range []string{"$", "{", "}", "[{", "<"} {
		if strings.Contains(got, bad) {
			t.Errorf("description contains %q: %q", bad, got)
		}
	}
}

func TestPageDescriptionKinds(t *testing.T) {
	cases := []struct {
		name     string
		vm       DetailViewModel
		contains []string
	}{
		{
			name: "item",
			vm: DetailViewModel{
				Meta:        kindMeta{Kind: "item"},
				TargetBuild: "1.60.1.71619",
				Fields: []DetailField{
					{Property: "quality", Label: "Quality", Status: "present", Text: "Legendary (5)"},
					{Property: "item_level", Label: "Item level", Status: "present", Text: "80"},
					{Property: "inventory_type", Label: "Slot", Status: "present", Text: "Main Hand (13)"},
					{Property: "required_level", Label: "Required level", Status: "present", Text: "60"},
					{Property: "icon_id", Label: "Icon ID", Status: "present", Text: "135349"},
				},
			},
			contains: []string{"Item level 80", "Legendary (5)", "Main Hand (13)", "Build 1.60.1.71619"},
		},
		{
			name: "spell",
			vm: DetailViewModel{
				Meta:        kindMeta{Kind: "spell"},
				TargetBuild: "1.60.1.71619",
				Fields: []DetailField{
					{Property: "description", Label: "Description", Status: "present", Text: "Causes ${$m2} Frost damage $b", ClientText: true},
					{Property: "aura_description", Label: "Aura", Status: "present", Text: "Movement slowed by $w1%."},
					{Property: "power_cost", Label: "Power cost", Status: "present", Text: "25 Mana"},
					{Property: "subtext", Label: "Subtext", Status: "present", Text: "Rank 1"},
					{Property: "bonuses", Label: "Bonuses", Status: "present", Text: `[{"id":1}]`},
				},
			},
			contains: []string{"25 Mana", "Rank 1", "Build 1.60.1.71619", "Notthott WoW: Forever"},
		},
		{
			name: "quest",
			vm: DetailViewModel{
				Meta:        kindMeta{Kind: "quest"},
				TargetBuild: "1.60.1.71619",
				Fields: []DetailField{
					{Property: "objective_text", Label: "Objective", Status: "present", Text: "Speak with Chef Grual."},
					{Property: "level", Label: "Level", Status: "present", Text: "20"},
					{Property: "min_level", Label: "Minimum level", Status: "present", Text: "17"},
					{Property: "side", Label: "Side", Status: "present", Text: "Alliance"},
					{Property: "zone_name", Label: "Zone name", Status: "present", Text: "Duskwood"},
					{Property: "givers", Label: "Given by", Status: "present", Text: `[{"id":288,"kind":"npc"}]`},
				},
			},
			contains: []string{"Level 20", "Minimum level 17", "Alliance", "Duskwood", "Build 1.60.1.71619"},
		},
		{
			name: "npc",
			vm: DetailViewModel{
				Meta:        kindMeta{Kind: "npc"},
				TargetBuild: "1.60.1.71619",
				Fields: []DetailField{
					{Property: "level", Label: "Level", Status: "present", Text: "25"},
					{Property: "zone", Label: "Zone", Status: "present", Text: "", Links: []LinkedEntity{{Href: "/zones/10", Name: "Duskwood"}}},
				},
			},
			contains: []string{"Level 25", "Duskwood", "Build 1.60.1.71619"},
		},
	}

	outputs := map[string]string{}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := recordMetaDescription(tc.vm)
			assertCleanDesc(t, got)
			for _, sub := range tc.contains {
				if !strings.Contains(got, sub) {
					t.Errorf("description %q missing %q", got, sub)
				}
			}
			if strings.Contains(strings.ToLower(got), "layer build") || strings.Contains(strings.ToLower(got), "site build") {
				t.Errorf("description %q uses legacy provenance build labels", got)
			}
			if n := len(strings.Split(got, " · ")); n > 6 {
				t.Errorf("too many segments (%d): %q", n, got)
			}
			outputs[tc.name] = got
		})
	}
	if outputs["item"] == outputs["spell"] || outputs["quest"] == outputs["npc"] {
		t.Errorf("expected distinct descriptions across kinds: %v", outputs)
	}
}

func TestPageDescriptionEmptyAndExcluded(t *testing.T) {
	cases := []DetailViewModel{
		{Meta: kindMeta{Kind: "item"}},
		{
			Meta: kindMeta{Kind: "item"},
			Fields: []DetailField{
				{Property: "description", Status: "present", Text: "Clean looking text"},
				{Property: "item_level", Status: "present", Text: `{"a":1}`},
				{Property: "quality", Status: "present", Text: `{"q":5}`},
				{Property: "inventory_type", Status: "present", Text: "$b$w1"},
				{Property: "required_level", Status: "empty", Text: "0"},
			},
		},
		{
			Meta: kindMeta{Kind: "npc"},
			Fields: []DetailField{
				{Property: "level", Status: "present", Text: "[25, 30]"},
			},
		},
	}
	for i, vm := range cases {
		if got := recordMetaDescription(vm); got != "" {
			t.Errorf("case %d: expected empty string fallback, got %q", i, got)
		}
	}
}

func TestPageDescriptionRuneTruncation(t *testing.T) {
	vm := DetailViewModel{
		Meta:        kindMeta{Kind: "spell"},
		TargetBuild: "1.60.1.71619",
		Fields: []DetailField{
			{Property: "power_cost", Status: "present", Text: strings.TrimSpace(strings.Repeat("mana words ", 5))},
			{Property: "subtext", Status: "present", Text: strings.TrimSpace(strings.Repeat("rank phrase ", 3))},
			{Property: "cast_time_ms", Label: "Cast time", Status: "present", Text: strings.TrimSpace(strings.Repeat("1.5 seconds roughly ", 3))},
			{Property: "cooldown_ms", Label: "Cooldown", Status: "present", Text: strings.TrimSpace(strings.Repeat("twenty seconds cooldown ", 2))},
		},
	}
	got := recordMetaDescription(vm)
	assertCleanDesc(t, got)
	suffix := " · Build 1.60.1.71619 · Notthott WoW: Forever"
	if !strings.HasSuffix(got, suffix) {
		t.Fatalf("description should preserve clean build suffix: %q", got)
	}
	if strings.Contains(strings.ToLower(got), "layer build") || strings.Contains(strings.ToLower(got), "site build") {
		t.Fatalf("description should not contain legacy provenance build labels: %q", got)
	}
	fullBody := strings.Join([]string{
		vm.Fields[0].Text,
		vm.Fields[1].Text,
		"Cast time: " + vm.Fields[2].Text,
		"Cooldown: " + vm.Fields[3].Text,
	}, " · ")
	if utf8.RuneCountInString(fullBody+suffix) <= maxMetaDescriptionRunes {
		t.Fatalf("test fixture did not exceed %d runes before truncation", maxMetaDescriptionRunes)
	}
	prefix := strings.TrimSuffix(got, suffix)
	if !strings.HasPrefix(fullBody, prefix) {
		t.Fatalf("truncated body %q is not a prefix of %q", prefix, fullBody)
	}
	if len(prefix) < len(fullBody) && fullBody[len(prefix)] != ' ' {
		t.Errorf("truncation cut mid-word: next char in %q", fullBody)
	}
}
