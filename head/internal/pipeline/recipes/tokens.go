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

// DoTTotalAmount computes a candidate $o total for integer-tick DoTs from
// unmodified, hotfix-applied client DB2 base values (basePoints =
// SpellEffect.EffectBasePointsF, auraPeriodMs = SpellEffect.EffectAuraPeriod,
// durationMs = SpellDuration.Duration via SpellMisc.DurationIndex — never
// character spell power, never talent multipliers, never tooltip coefficients
// such as Corruption's 0.2 note).
//
// Returns (abs(basePoints)*ticks, true) only when auraPeriodMs > 0, durationMs > 0,
// and durationMs/auraPeriodMs is an exact positive integer (ratio within 1e-9 of
// math.Round(ticks)). Otherwise returns (0, false): non-integer tick formatting
// is intentionally left unresolved per owner 5A discipline.
//
// Rules v1.2 row 5A currently keeps $o unmapped in production. This is a tested
// evidence-gated recipe candidate for owner rules-bump review ONLY.
func DoTTotalAmount(basePoints, auraPeriodMs, durationMs float64) (float64, bool) {
	if !(auraPeriodMs > 0) || !(durationMs > 0) {
		return 0, false
	}
	ticks := durationMs / auraPeriodMs
	if math.IsNaN(ticks) || math.IsInf(ticks, 0) {
		return 0, false
	}
	rounded := math.Round(ticks)
	if rounded <= 0 || math.Abs(ticks-rounded) > 1e-9 {
		return 0, false
	}
	return math.Abs(basePoints) * rounded, true
}
