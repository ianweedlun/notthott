package records

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestFormatSpellDescriptionDisplay(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "frostbolt_116",
			in:   "Launches a bolt of frost at the enemy, causing ${$m2$*$<frostdamage>} to ${$M2*$<frostdamage>}  Frost damage and slowing movement speed by $s1% for $d.",
			want: "Launches a bolt of frost at the enemy, causing [value] to [value] Frost damage and slowing movement speed by [value] for [duration].",
		},
		{
			name: "line_break_and_brace",
			in:   "Causes ${$m2} Frost damage $b and slows by $s2%.",
			want: "Causes [value] Frost damage and slows by [value].",
		},
		{
			name: "duration_at_sentence_end",
			in:   "Heals the target of $o1 damage over $d.",
			want: "Heals the target of [value] damage over [duration].",
		},
		{
			name: "duration_percent",
			in:   "Reduces duration by $d%.",
			want: "Reduces duration by [duration].",
		},
		{
			name: "token_free_passthrough",
			in:   "Teleport to Stormwind.",
			want: "Teleport to Stormwind.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := formatSpellDescriptionDisplay(tc.in)
			if got != tc.want {
				t.Fatalf("formatSpellDescriptionDisplay(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if strings.Contains(got, "$") {
				t.Fatalf("formatSpellDescriptionDisplay(%q) leaked '$': %q", tc.in, got)
			}
		})
	}

	cond := "Deals $s1 damage.$?$s2!=0[ Extra $s2.][]"
	gotCond := formatSpellDescriptionDisplay(cond)
	if strings.Contains(gotCond, "$") {
		t.Fatalf("conditional %q leaked '$': %q", cond, gotCond)
	}
	if !strings.Contains(gotCond, "variable values not computed") {
		t.Fatalf("conditional %q missing explanation: %q", cond, gotCond)
	}

	varied := []string{
		"+$s1 Armor.",
		"Inflicts $m2 Fire damage and $o1 over $d.",
		"Absorbs $w1 damage.$bLasts $d.",
		"Burns for ${$m2*$<mult>} Fire damage over $d.",
		"$?$a446847[Teaches you how to craft a Goblin Mortar][]",
		"$@spelldesc710",
		"Increases $<stat> by $s1%.",
		"Reduces damage taken by $s1% for $d.",
		"Restores ${$m1+10} mana$Bevery $t1 sec.",
		"Deals $s1 to $s2 Shadow damage.",
	}
	for _, in := range varied {
		got := formatSpellDescriptionDisplay(in)
		if got == "" {
			t.Errorf("formatSpellDescriptionDisplay(%q) returned empty", in)
		}
		if strings.Contains(got, "$") {
			t.Errorf("formatSpellDescriptionDisplay(%q) leaked '$': %q", in, got)
		}
		if strings.Contains(got, "..") {
			t.Errorf("formatSpellDescriptionDisplay(%q) contains '..': %q", in, got)
		}
		if strings.Contains(got, "[value][value]") {
			t.Errorf("formatSpellDescriptionDisplay(%q) contains glued '[value][value]': %q", in, got)
		}
	}
}

func TestBuildDetailViewModelSpellDescriptionFormatRow(t *testing.T) {
	rawDesc := "Launches a bolt of frost at the enemy, causing ${$m2$*$<frostdamage>} to ${$M2*$<frostdamage>}  Frost damage and slowing movement speed by $s1% for $d."
	rawVal, err := json.Marshal(rawDesc)
	if err != nil {
		t.Fatal(err)
	}
	nameVal, _ := json.Marshal("Frostbolt")

	rows := []oracle2.FieldRow{
		{Kind: "spell", EntityID: "116", Property: "name", ValueJSON: string(nameVal), Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "spell", EntityID: "116", Property: "description", ValueJSON: string(rawVal), Layer: "client", TargetBuild: "1.60.1.71619"},
	}

	vm := buildDetailViewModel("spell", "116", rows, nil, nil)
	var descField *DetailField
	for i := range vm.Fields {
		if vm.Fields[i].Property == "description" {
			descField = &vm.Fields[i]
			break
		}
	}
	if descField == nil {
		t.Fatal("description field not found in DetailViewModel")
	}
	if descField.Label != "Description" {
		t.Errorf("Label = %q, want %q", descField.Label, "Description")
	}
	if !descField.ClientText {
		t.Errorf("ClientText = false, want true")
	}
	want := "Launches a bolt of frost at the enemy, causing [value] to [value] Frost damage and slowing movement speed by [value] for [duration]."
	if descField.Text != want {
		t.Errorf("Text = %q, want %q", descField.Text, want)
	}
	if strings.Contains(descField.Text, "$") {
		t.Errorf("Text %q still contains '$'", descField.Text)
	}
	if !descField.HasProv || !strings.Contains(string(descField.ProvRow.ValueJSON), "${$m2") || !strings.Contains(string(descField.ProvRow.ValueJSON), "$s1") {
		t.Errorf("ProvRow.ValueJSON = %q, want raw template preserved", string(descField.ProvRow.ValueJSON))
	}
}

func TestBuildDetailViewModelQuestDescriptionUnchanged(t *testing.T) {
	rawDesc := "Speak with Marshal Dughan in Goldshire, $N."
	rawVal, err := json.Marshal(rawDesc)
	if err != nil {
		t.Fatal(err)
	}
	titleVal, _ := json.Marshal("Kobold Camp Cleanup")

	rows := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "7", Property: "title", ValueJSON: string(titleVal), Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "quest", EntityID: "7", Property: "description", ValueJSON: string(rawVal), Layer: "client", TargetBuild: "1.60.1.71619"},
	}

	vm := buildDetailViewModel("quest", "7", rows, nil, nil)
	var descField *DetailField
	for i := range vm.Fields {
		if vm.Fields[i].Property == "description" {
			descField = &vm.Fields[i]
			break
		}
	}
	if descField == nil {
		t.Fatal("quest description field not found in DetailViewModel")
	}
	if descField.Label != "Description" {
		t.Errorf("Label = %q, want %q", descField.Label, "Description")
	}
	if !descField.ClientText {
		t.Errorf("ClientText = false, want true")
	}
	if descField.Text != rawDesc {
		t.Errorf("quest description Text = %q, want unchanged %q", descField.Text, rawDesc)
	}
}
