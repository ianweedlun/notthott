package oracle2

import (
	"fmt"
	"strconv"
	"strings"
)

// Rule 2B (DECISIONS-LOG 2026-12-28): reproducible numeric direction rules over
// raw before/after build-pair field values. Pure functions over structs only —
// no SQL, no HTTP, no memo caches (owner D1 rule).

const (
	DirectionalRuleVersion = "directional-2026-12-28.1"
	DirectionalLabel       = "Directional change (rule)"
	DirectionalNote        = "Deterministic numeric direction rules — not human-written buff/nerf opinions"
	DirectionalScope       = "Modified (shared-ID) rows only in SpellEffect and SpellMisc; added and removed rows excluded."
)

const (
	DirectionalIncrease   = "numeric increase"
	DirectionalDecrease   = "numeric decrease"
	DirectionalContextDep = "context-dependent (no direction assigned)"
	reasonRuleIncrease    = "all_changed_fields_rule_numeric_increase"
	reasonRuleDecrease    = "all_changed_fields_rule_numeric_decrease"
	reasonMixedDirection  = "mixed_rule_field_directions"
	reasonUncoveredField  = "uncovered_context_dependent_field"
	reasonNonNumericValue = "non_numeric_field_value"
)

// BuildDirectionalChange is one raw changed field on a modified DB2 row.
// Before/After are the exact display strings produced by the builddiff loader.
type BuildDirectionalChange struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// BuildDirectionalInput is one modified shared-ID row of SpellEffect or SpellMisc
// plus its row discriminators (before-side Effect / EffectAura) and spell label.
type BuildDirectionalInput struct {
	Table      string
	RowID      int64
	SpellID    int64
	SpellName  string
	Effect     int64
	EffectAura int64
	Changes    []BuildDirectionalChange
}

// BuildDirectionalRow is one classified modified row in the directional view.
// Field/Before/After mirror the first changed field for single-value readers;
// Changes always lists every changed field on the row with raw values.
type BuildDirectionalRow struct {
	Table          string                   `json:"table"`
	RowID          int64                    `json:"row_id"`
	SpellID        int64                    `json:"spell_id"`
	SpellName      string                   `json:"spell_name"`
	Field          string                   `json:"field"`
	Before         string                   `json:"before"`
	After          string                   `json:"after"`
	Changes        []BuildDirectionalChange `json:"changes"`
	Label          string                   `json:"label"`
	Direction      string                   `json:"direction"`
	DirectionLabel string                   `json:"direction_label"`
	ReasonCode     string                   `json:"reason_code"`
	Rule           string                   `json:"rule"`
	Reason         string                   `json:"reason"`
}

// BuildDirectionalityResult aggregates the row-level classification. Exactly one
// of NumericIncrease / NumericDecrease / ContextDependent is counted per input row.
type BuildDirectionalityResult struct {
	NumericIncrease             int
	NumericDecrease             int
	ContextDependent            int
	TotalModifiedRowsConsidered int
	Rows                        []BuildDirectionalRow
}

type buildDirectionalRule struct {
	table      string
	effect     int64
	effectAura int64
	field      string
	scoped     bool
	text       string
}

// Rule granularity: EffectBasePointsF and EffectRealPointsPerLevel are keyed by
// (table, Effect, EffectAura, field) because base-point and aura semantics depend
// on the effect and aura type. EffectBonusCoefficient and SpellMisc.Attributes_N
// are keyed by (table, field) with a rule text that explicitly restricts the
// meaning to the raw numeric column value (and, for bitmask columns, notes that
// setting/clearing flags moves the integer without implying spell benefit).
var buildDirectionalRules = []buildDirectionalRule{
	{
		table: "SpellEffect", effect: 2, effectAura: 0, field: "EffectBasePointsF", scoped: true,
		text: "Rule directional-2026-12-28.1 [SpellEffect.EffectBasePointsF, Effect=2 school damage, EffectAura=0]: compares raw positive base-point values; direction states numeric column change only, not spell benefit.",
	},
	{
		table: "SpellEffect", effect: 6, effectAura: 85, field: "EffectBasePointsF", scoped: true,
		text: "Rule directional-2026-12-28.1 [SpellEffect.EffectBasePointsF, Effect=6 apply aura, EffectAura=85]: compares raw positive base-point values; direction states numeric column change only, aura benefit polarity not inferred.",
	},
	{
		table: "SpellEffect", effect: 2, effectAura: 0, field: "EffectRealPointsPerLevel", scoped: true,
		text: "Rule directional-2026-12-28.1 [SpellEffect.EffectRealPointsPerLevel, Effect=2, EffectAura=0]: compares raw positive per-level scaling values; direction states numeric column change only, not spell benefit.",
	},
	{
		table: "SpellEffect", field: "EffectBonusCoefficient",
		text: "Rule directional-2026-12-28.1 [SpellEffect.EffectBonusCoefficient]: compares raw numeric scaling-coefficient values; direction states numeric column change only, not standalone spell benefit.",
	},
	{
		table: "SpellMisc", field: "Attributes_4",
		text: "Rule directional-2026-12-28.1 [SpellMisc.Attributes_4]: compares the raw integer bitmask value numerically; flags set or cleared move the integer, individual flag semantics not interpreted.",
	},
	{
		table: "SpellMisc", field: "Attributes_5",
		text: "Rule directional-2026-12-28.1 [SpellMisc.Attributes_5]: compares the raw integer bitmask value numerically; flags set or cleared move the integer, individual flag semantics not interpreted.",
	},
	{
		table: "SpellMisc", field: "Attributes_8",
		text: "Rule directional-2026-12-28.1 [SpellMisc.Attributes_8]: compares the raw integer bitmask value numerically; flags set or cleared move the integer, individual flag semantics not interpreted.",
	},
	{
		table: "SpellMisc", field: "Attributes_13",
		text: "Rule directional-2026-12-28.1 [SpellMisc.Attributes_13]: compares the raw integer bitmask value numerically; flags set or cleared move the integer, individual flag semantics not interpreted.",
	},
}

func findBuildDirectionalRule(in BuildDirectionalInput, field string) (buildDirectionalRule, bool) {
	for _, r := range buildDirectionalRules {
		if r.scoped && r.table == in.Table && r.field == field && r.effect == in.Effect && r.effectAura == in.EffectAura {
			return r, true
		}
	}
	for _, r := range buildDirectionalRules {
		if !r.scoped && r.table == in.Table && r.field == field {
			return r, true
		}
	}
	return buildDirectionalRule{}, false
}

func directionalLabelFor(dir string) string {
	return DirectionalLabel + ": " + dir
}

func distinctJoin(parts []string) string {
	seen := map[string]bool{}
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return strings.Join(out, " | ")
}

// EvaluateBuildDirectionality classifies each modified row. A row is labelled
// numeric increase (or decrease) only when EVERY changed field on that row matches
// a rule for its discriminator and every changed value moves in that same numeric
// direction; otherwise the row is context-dependent with an explicit reason.
func EvaluateBuildDirectionality(inputs []BuildDirectionalInput) BuildDirectionalityResult {
	res := BuildDirectionalityResult{
		Rows:                        make([]BuildDirectionalRow, 0, len(inputs)),
		TotalModifiedRowsConsidered: len(inputs),
	}
	for _, in := range inputs {
		row := BuildDirectionalRow{
			Table:     in.Table,
			RowID:     in.RowID,
			SpellID:   in.SpellID,
			SpellName: in.SpellName,
			Label:     DirectionalLabel,
			Changes:   make([]BuildDirectionalChange, len(in.Changes)),
		}
		copy(row.Changes, in.Changes)
		if len(in.Changes) > 0 {
			row.Field = in.Changes[0].Field
			row.Before = in.Changes[0].Before
			row.After = in.Changes[0].After
		}

		allUp, allDown := len(in.Changes) > 0, len(in.Changes) > 0
		var uncovered, nonNumeric []string
		var ruleTexts []string
		for _, ch := range in.Changes {
			r, ok := findBuildDirectionalRule(in, ch.Field)
			if !ok {
				allUp, allDown = false, false
				uncovered = append(uncovered, ch.Field)
				continue
			}
			ruleTexts = append(ruleTexts, r.text)
			b, errB := strconv.ParseFloat(ch.Before, 64)
			a, errA := strconv.ParseFloat(ch.After, 64)
			if errB != nil || errA != nil {
				allUp, allDown = false, false
				nonNumeric = append(nonNumeric, ch.Field)
				continue
			}
			if !(a > b) {
				allUp = false
			}
			if !(a < b) {
				allDown = false
			}
		}

		switch {
		case allUp:
			res.NumericIncrease++
			row.Direction = DirectionalIncrease
			row.DirectionLabel = directionalLabelFor(row.Direction)
			row.ReasonCode = reasonRuleIncrease
			row.Rule = distinctJoin(ruleTexts)
			row.Reason = fmt.Sprintf("All %d changed field(s) on this row match explicit field rules and increased numerically (after > before).", len(in.Changes))
		case allDown:
			res.NumericDecrease++
			row.Direction = DirectionalDecrease
			row.DirectionLabel = directionalLabelFor(row.Direction)
			row.ReasonCode = reasonRuleDecrease
			row.Rule = distinctJoin(ruleTexts)
			row.Reason = fmt.Sprintf("All %d changed field(s) on this row match explicit field rules and decreased numerically (after < before).", len(in.Changes))
		default:
			res.ContextDependent++
			row.Direction = DirectionalContextDep
			row.DirectionLabel = directionalLabelFor(row.Direction)
			switch {
			case len(nonNumeric) > 0:
				row.ReasonCode = reasonNonNumericValue
				row.Reason = "Non-numeric raw value(s) in field(s) " + strings.Join(nonNumeric, ", ") + "; no direction assigned."
			case len(uncovered) > 0:
				row.ReasonCode = reasonUncoveredField
				row.Reason = "Field(s) " + strings.Join(uncovered, ", ") + " are enum IDs, radius-index slots or unlisted context-dependent columns without an unambiguous magnitude rule, or the row mixes them with directional fields."
			default:
				row.ReasonCode = reasonMixedDirection
				row.Reason = "Changed fields match rules individually but move in mixed numeric directions on the same row; no single row direction assigned."
			}
			if rt := distinctJoin(ruleTexts); rt != "" {
				row.Rule = "Context-dependent row: no row-level direction assigned. Component field reference (not applied to whole row): " + rt
			} else {
				row.Rule = "Context-dependent row: no rule polarity assigned to the changed field(s); raw before/after values are shown without a numeric increase/decrease label."
			}
		}
		res.Rows = append(res.Rows, row)
	}
	return res
}
