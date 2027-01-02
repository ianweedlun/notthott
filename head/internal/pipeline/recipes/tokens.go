package recipes

import "math"

// DefaultTooltipBaseRule states the owner rule (2026-12-26) governing every
// helper in this file: all helpers take unmodified, hotfix-applied client DB2
// base values (SpellEffect.EffectBasePointsF, SpellEffect.EffectAuraPeriod,
// SpellDuration.Duration via SpellMisc.DurationIndex) — NEVER character spell
// power, NEVER gear bonuses, and NEVER talent multipliers or tooltip spell
// coefficients. Default pages show the default spell.
const DefaultTooltipBaseRule = "unmodified hotfix-applied client DB2 base values only: no talents, no gear, no character spell power"

// AbsSAmount returns math.Abs(effectBasePointsF) for a $s amount.
//
// It takes an unmodified, hotfix-applied client DB2 base value
// (SpellEffect.EffectBasePointsF — never character spell power, never talent
// multipliers). This matches the owner-ruled $s amount source (ORACLE.md v1.2
// Q1 EffectBasePointsF) and PROPOSES a positive abs display for negative bases
// backed by ForeverDB render evidence (e.g. -25 rendered as 25 on spell 21992).
// ORACLE.md v1.2 Q3 / ruling text mentions -20 for cross-spell $27648s1 while
// ForeverDB renders 20% — rules-bump decision is owner-only and not made here.
func AbsSAmount(effectBasePointsF float64) float64 {
	return math.Abs(effectBasePointsF)
}

// DoTTotalAmount computes a $o DoT total under the ORACLE v1.3 exact-product
// integer-total guard (owner-delegated cross-reference verification) from
// unmodified, hotfix-applied client DB2 base values (basePoints =
// SpellEffect.EffectBasePointsF, auraPeriodMs = SpellEffect.EffectAuraPeriod,
// durationMs = SpellDuration.Duration via SpellMisc.DurationIndex — never
// character spell power, never talent multipliers, never tooltip coefficients
// such as Corruption's 0.2 note).
//
// Returns (rounded, true) for rounded = math.Round(q) with
// q = math.Abs(basePoints)*durationMs/auraPeriodMs iff auraPeriodMs > 0,
// durationMs > 0, basePoints != 0, all inputs and q are finite, rounded > 0,
// and math.Abs(q-rounded) < 1e-6 (exact integer total). Otherwise returns
// (0, false): fractional totals, non-positive period/duration, zero base, and
// NaN/Inf inputs stay unresolved (never rounded or emitted as 0).
func DoTTotalAmount(basePoints, auraPeriodMs, durationMs float64) (float64, bool) {
	if math.IsNaN(basePoints) || math.IsInf(basePoints, 0) ||
		math.IsNaN(auraPeriodMs) || math.IsInf(auraPeriodMs, 0) ||
		math.IsNaN(durationMs) || math.IsInf(durationMs, 0) {
		return 0, false
	}
	if !(auraPeriodMs > 0) || !(durationMs > 0) || basePoints == 0 {
		return 0, false
	}
	q := math.Abs(basePoints) * durationMs / auraPeriodMs
	if math.IsNaN(q) || math.IsInf(q, 0) {
		return 0, false
	}
	rounded := math.Round(q)
	if rounded <= 0 || math.Abs(q-rounded) >= 1e-6 {
		return 0, false
	}
	return rounded, true
}
