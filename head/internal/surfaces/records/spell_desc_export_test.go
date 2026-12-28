package records

import "testing"

func TestFormatSpellDescriptionDisplayExportParity(t *testing.T) {
	in := "Deals $s1 damage over $d."
	if got, want := FormatSpellDescriptionDisplay(in), formatSpellDescriptionDisplay(in); got != want || got != "Deals [value] damage over [duration]." {
		t.Fatalf("FormatSpellDescriptionDisplay(%q) = %q, want %q", in, got, want)
	}
}
