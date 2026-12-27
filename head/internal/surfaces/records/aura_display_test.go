package records

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestFormatAuraDisplay(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "percent_token",
			in:   "Movement slowed by $w1%.",
			want: "Movement slowed by [value].",
		},
		{
			name: "plain_token_period",
			in:   "Increases armor by $w1.",
			want: "Increases armor by [value].",
		},
		{
			name: "mid_sentence_token",
			in:   "Absorbs $w1 Frost damage.",
			want: "Absorbs [value] Frost damage.",
		},
		{
			name: "line_break_and_multiple_tokens",
			in:   "Slows attack speed by $s1%$band movement by $w1%.",
			want: "Slows attack speed by [value] and movement by [value].",
		},
		{
			name: "token_free_passthrough",
			in:   "Instant cast",
			want: "Instant cast",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := formatAuraDisplay(tc.in)
			if got != tc.want {
				t.Fatalf("formatAuraDisplay(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if strings.Contains(got, "$w1") || strings.Contains(got, "$") {
				t.Fatalf("formatAuraDisplay(%q) leaked raw token: %q", tc.in, got)
			}
		})
	}

	conditionals := []string{
		"Absorbs $w1 Frost damage.$?$w2!=0[ $w2% chance...][]",
		"Deals ${$m1+10} damage.",
	}
	for _, in := range conditionals {
		got := formatAuraDisplay(in)
		if strings.Contains(got, "$") {
			t.Errorf("formatAuraDisplay(%q) contains '$': %q", in, got)
		}
		if !strings.Contains(got, "variable values not computed") {
			t.Errorf("formatAuraDisplay(%q) missing explanation: %q", in, got)
		}
	}
}

func TestPropertyLabelsCoverage(t *testing.T) {
	if got := propertyLabels["aura_description"]; got != "Aura description" {
		t.Fatalf("propertyLabels[aura_description] = %q, want %q", got, "Aura description")
	}

	for kind, props := range preferredPropOrder {
		for _, prop := range props {
			t.Run(kind+"/"+prop, func(t *testing.T) {
				if _, ok := propertyLabels[prop]; !ok {
					t.Errorf("propertyLabels missing preferredPropOrder[%q] key %q", kind, prop)
				}
				lbl := labelForProperty(kind, prop)
				if lbl == "" {
					t.Errorf("labelForProperty(%q, %q) is empty", kind, prop)
				}
				if strings.Contains(lbl, "_") {
					t.Errorf("labelForProperty(%q, %q) = %q contains underscore", kind, prop, lbl)
				}
				if strings.Contains(prop, "_") && lbl == prop {
					t.Errorf("labelForProperty(%q, %q) fell back to raw snake_case", kind, prop)
				}
			})
		}
	}
}

func TestBuildDetailViewModelAuraDescriptionFormatRow(t *testing.T) {
	rawVal, err := json.Marshal("Movement slowed by $w1%.")
	if err != nil {
		t.Fatal(err)
	}
	nameVal, _ := json.Marshal("Frostbolt")

	rows := []oracle2.FieldRow{
		{Kind: "spell", EntityID: "116", Property: "name", ValueJSON: string(nameVal), Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "spell", EntityID: "116", Property: "aura_description", ValueJSON: string(rawVal), Layer: "client", TargetBuild: "1.60.1.71619"},
	}

	vm := buildDetailViewModel("spell", "116", rows, nil, nil)
	var auraField *DetailField
	for i := range vm.Fields {
		if vm.Fields[i].Property == "aura_description" {
			auraField = &vm.Fields[i]
			break
		}
	}
	if auraField == nil {
		t.Fatal("aura_description field not found in DetailViewModel")
	}
	if auraField.Label != "Aura description" {
		t.Errorf("Label = %q, want %q", auraField.Label, "Aura description")
	}
	if !auraField.ClientText {
		t.Errorf("ClientText = false, want true")
	}
	if auraField.Text == "" {
		t.Errorf("Text is empty")
	}
	if strings.Contains(auraField.Text, "$w1") {
		t.Errorf("Text %q still contains $w1", auraField.Text)
	}
	if auraField.Text != "Movement slowed by [value]." {
		t.Errorf("Text = %q, want %q", auraField.Text, "Movement slowed by [value].")
	}
	if !auraField.HasProv || !strings.Contains(string(auraField.ProvRow.ValueJSON), "$w1") {
		t.Errorf("ProvRow.ValueJSON = %q, want raw $w1 preserved", string(auraField.ProvRow.ValueJSON))
	}
}
