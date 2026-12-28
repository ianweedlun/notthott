package records

// FormatSpellDescriptionDisplay renders a spell client tooltip template with
// token-free [value]/[duration] placeholders (or an honest template label),
// matching the /spells/<id> description row. The raw template stays in provenance.
func FormatSpellDescriptionDisplay(s string) string {
	return formatSpellDescriptionDisplay(s)
}
