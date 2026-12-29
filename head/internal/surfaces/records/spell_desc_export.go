package records

import (
	"context"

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

// ComputeSpellDescriptionForDetail formats a spell tooltip template through the
// same shipped ComputeSpellTokens pipeline as ComputeSpellDescriptionForID, but
// resolves the pinned token inputs through ctx (honouring
// WithSpellTokenInputForTest and returning empty inputs for synthetic custom
// queriers so hermetic fixture renders never leak host client data).
func ComputeSpellDescriptionForDetail(ctx context.Context, id string, raw string) SpellBaseResult {
	in := spellTokenInputForDetail(ctx, id)
	return ComputeSpellTokens(raw, in.Effects, in.tokenContext())
}

// applySpellBaseDescriptionToView updates the visible /spells/<id> description
// and aura_description rows from preloaded SpellEffect base values and, when ≥1
// token is computed, carries the explicit unscaled base-effect label +
// mixed-token note on the field's provenance Source (rendered beside the
// untouched raw ProvRow.ValueJSON inside div[data-field="description"] in the
// provenance drawer). $wN aura tokens (e.g. "Movement slowed by $w1%." →
// "Movement slowed by 40%.") resolve through the same pipeline as $sN/$mN/$MN.
func applySpellBaseDescriptionToView(ctx context.Context, vm *DetailViewModel, rawID string) {
	for _, prop := range []string{"description", "aura_description"} {
		for i := range vm.Fields {
			f := &vm.Fields[i]
			if f.Property != prop || f.Status != "present" {
				continue
			}
			raw, ok := oracle2.DecodeJSONString(f.ProvRow.ValueJSON)
			if !ok {
				break
			}
			res := ComputeSpellDescriptionForDetail(ctx, rawID, raw)
			if res.Text != "" {
				f.Text = res.Text
			}
			if res.Label != "" {
				// The note carries the computed token list and the documented
				// $mN/$MN formula + default-branch variable rule; the verbatim
				// raw template stays in ProvRow.ValueJSON inside the drawer.
				provNote := res.Note
				if provNote == "" {
					provNote = res.Label + " · unscaled SpellEffect.EffectBasePointsF (difficulty 0, abs base points); raw formula template preserved verbatim in raw below."
				}
				if f.ProvRow.Source != "" {
					f.ProvRow.Source += " · " + provNote
				} else {
					f.ProvRow.Source = provNote
				}
			}
			break
		}
	}
}
