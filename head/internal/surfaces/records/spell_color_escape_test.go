package records

import (
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestStripClientColorEscapesHexDescription(t *testing.T) {
	in := "|cff9d9d9dYour chance to glance isn't affected by weapon skill above your max.|r"
	want := "Your chance to glance isn't affected by weapon skill above your max."
	got := formatSpellDescriptionDisplay(in)
	if got != want {
		t.Fatalf("formatSpellDescriptionDisplay(%q) = %q, want %q", in, got, want)
	}
	if strings.Contains(got, "|") {
		t.Fatalf("formatSpellDescriptionDisplay(%q) leaked pipe: %q", in, got)
	}
}

func TestStripClientColorEscapesUppercaseHexDescription(t *testing.T) {
	in := "Gives your melee weapon attacks a benefit depending on the weapon. |CFFFFFFFFAxe/Polearm:|R Increases your critical strike chance by $s1%."
	got := formatSpellDescriptionDisplay(in)
	if strings.Contains(got, "|") {
		t.Fatalf("formatSpellDescriptionDisplay(%q) leaked pipe: %q", in, got)
	}
	if !strings.Contains(got, "Axe/Polearm:") || !strings.Contains(got, "Increases your critical strike chance") {
		t.Fatalf("formatSpellDescriptionDisplay(%q) lost text: %q", in, got)
	}
}

func TestStripClientColorEscapesNamedColors(t *testing.T) {
	in := "|cnNORMAL_FONT_COLOR:Lock Appearance|r |cnGREEN_FONT_COLOR:<Right Click>|r"
	got := stripClientColorEscapes(in)
	if strings.Contains(got, "|") {
		t.Fatalf("stripClientColorEscapes(%q) = %q, leaked pipe", in, got)
	}
	if !strings.Contains(got, "Lock Appearance") || !strings.Contains(got, "<Right Click>") {
		t.Fatalf("stripClientColorEscapes(%q) lost words: %q", in, got)
	}
}

func TestStripClientColorEscapesAuraDisplay(t *testing.T) {
	in := "|cFF00AA99Bonus Event: Honor|r Honor gains increased by $s1%."
	got := formatAuraDisplay(in)
	if strings.Contains(got, "|") {
		t.Fatalf("formatAuraDisplay(%q) leaked pipe: %q", in, got)
	}
	if !strings.Contains(got, "Bonus Event: Honor") || !strings.Contains(got, "Honor gains increased by") {
		t.Fatalf("formatAuraDisplay(%q) lost text: %q", in, got)
	}
}

func TestStripClientColorEscapesPlainPassThrough(t *testing.T) {
	// Plain fixtures without a pipe must be byte-identical to the token
	// pipeline output (fast path).
	for _, s := range []string{
		"Teleport to Stormwind.",
		"Causes ${$m2} Frost damage $b and slows by $s2%.",
		"Launches a bolt of frost at the enemy, causing ${$m2$*$<frostdamage>} to ${$M2*$<frostdamage>}  Frost damage and slowing movement speed by $s1% for $d.",
	} {
		want := ComputeSpellBaseTokens(s, nil).Text
		if got := formatSpellDescriptionDisplay(s); got != want {
			t.Errorf("formatSpellDescriptionDisplay(%q) = %q, want byte-identical %q", s, got, want)
		}
	}

	plainAura := "Movement slowed by $w1%."
	if got, want := formatAuraDisplay(plainAura), "Movement slowed by [value]."; got != want {
		t.Errorf("formatAuraDisplay(%q) = %q, want %q", plainAura, got, want)
	}

	// A pipe that is not a client color/reset escape stays untouched.
	const pipeText = "plain text with | pipe no codes"
	if got := stripClientColorEscapes(pipeText); got != pipeText {
		t.Errorf("stripClientColorEscapes(%q) = %q, want unchanged", pipeText, got)
	}
	const pipeColorish = "a |b table |cell"
	if got := stripClientColorEscapes(pipeColorish); got != pipeColorish {
		t.Errorf("stripClientColorEscapes(%q) = %q, want unchanged", pipeColorish, got)
	}
}

func TestStripClientColorEscapesPureAndIdempotent(t *testing.T) {
	in := "|cff9d9d9dYour chance to glance|r"
	first := stripClientColorEscapes(in)
	second := stripClientColorEscapes(in)
	if first != second {
		t.Fatalf("stripClientColorEscapes not deterministic: %q vs %q", first, second)
	}
	if in != "|cff9d9d9dYour chance to glance|r" {
		t.Fatalf("input string mutated: %q", in)
	}
	if again := stripClientColorEscapes(first); again != first {
		t.Fatalf("stripClientColorEscapes not idempotent: %q -> %q", first, again)
	}
}

func TestStripSpellDisplayColorEscapesLeavesProvenanceRaw(t *testing.T) {
	raw := `"|cff9d9d9dYour chance to glance isn't affected by weapon skill above your max.|r"`
	vm := DetailViewModel{Fields: []DetailField{
		{
			Property: "description",
			Status:   "present",
			Text:     "|cff9d9d9dYour chance to glance isn't affected by weapon skill above your max.|r",
			ProvRow:  oracle2.FieldRow{ValueJSON: raw},
		},
		{
			Property: "aura_description",
			Status:   "present",
			Text:     "|cFF00AA99Bonus Event: Honor|r Honor gains increased by 0%.",
		},
		{
			Property: "subtext",
			Status:   "present",
			Text:     "|cnNORMAL_FONT_COLOR:Instant|r",
		},
		{
			Property: "name",
			Status:   "present",
			Text:     "|cff00ff00Glance Tooltip Hint|r",
		},
	}}
	stripSpellDisplayColorEscapes(&vm)
	if strings.Contains(vm.Fields[0].Text, "|") || vm.Fields[0].Text != "Your chance to glance isn't affected by weapon skill above your max." {
		t.Errorf("description text = %q, want clean", vm.Fields[0].Text)
	}
	if strings.Contains(vm.Fields[1].Text, "|") || vm.Fields[1].Text != "Bonus Event: Honor Honor gains increased by 0%." {
		t.Errorf("aura text = %q, want clean", vm.Fields[1].Text)
	}
	if strings.Contains(vm.Fields[2].Text, "|") || vm.Fields[2].Text != "Instant" {
		t.Errorf("subtext = %q, want clean", vm.Fields[2].Text)
	}
	if vm.Fields[3].Text != "|cff00ff00Glance Tooltip Hint|r" {
		t.Errorf("non spell-text field changed: %q", vm.Fields[3].Text)
	}
	if vm.Fields[0].ProvRow.ValueJSON != raw {
		t.Errorf("provenance ValueJSON mutated: %q", vm.Fields[0].ProvRow.ValueJSON)
	}
}
