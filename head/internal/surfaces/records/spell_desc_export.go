package records

import (
	"context"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// FormatSpellDescriptionDisplay renders a spell client tooltip template with
// token-free [value]/[duration] placeholders (or an honest template label),
// matching the /spells/<id> fallback display when no effect base rows are given.
// The raw template stays in provenance. Computing $sN base values requires
// spell-scoped EffectBaseValue inputs (use FormatSpellDescriptionWithBase) so
// identical templates across ranks never borrow another spell's numbers.
func FormatSpellDescriptionDisplay(s string) string {
	return formatSpellDescriptionDisplay(s)
}

// FormatSpellDescriptionWithBase formats a spell tooltip description, computing
// unambiguous $sN tokens from the supplied SpellEffect base rows and leaving
// complex/uncomputed tokens on the clean house placeholders. Provenance label
// and note carry the explicit unscaled base-effect label and verbatim template.
func FormatSpellDescriptionWithBase(s string, effects []EffectBaseValue) SpellBaseResult {
	return ComputeSpellBaseTokens(s, effects)
}

// applySpellBaseDescriptionToView updates the visible /spells/<id> description
// row from preloaded SpellEffect base values and, when ≥1 token is computed,
// carries the explicit unscaled base-effect label + mixed-token note on the
// description field's provenance Source (rendered beside the untouched raw
// ProvRow.ValueJSON inside div[data-field="description"] in the provenance drawer).
func applySpellBaseDescriptionToView(ctx context.Context, vm *DetailViewModel, rawID string) {
	for i := range vm.Fields {
		f := &vm.Fields[i]
		if f.Property != "description" || f.Status != "present" {
			continue
		}
		raw, ok := oracle2.DecodeJSONString(f.ProvRow.ValueJSON)
		if !ok {
			return
		}
		res := ComputeSpellBaseTokens(raw, spellBaseEffectsForDetail(ctx, rawID))
		if res.Text != "" {
			f.Text = res.Text
		}
		if res.Label != "" {
			provNote := res.Label + " · unscaled SpellEffect.EffectBasePointsF (difficulty 0, abs base points); raw formula template preserved verbatim in raw below."
			if res.Mixed {
				computedList := make([]string, 0, len(res.Computed))
				for _, c := range res.Computed {
					computedList = append(computedList, c.Token+"="+c.Text)
				}
				provNote = res.Label + " · Mixed base-computed/uncomputed tokens: computed " +
					strings.Join(computedList, ", ") + "; remaining [value]/[duration] tokens are uncomputed placeholders (not computed)."
			}
			if f.ProvRow.Source != "" {
				f.ProvRow.Source += " · " + provNote
			} else {
				f.ProvRow.Source = provNote
			}
		}
		return
	}
}
