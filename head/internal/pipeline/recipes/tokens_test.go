package recipes

import (
	"fmt"
	"testing"
)

func TestAbsSAmount(t *testing.T) {
	// Fixture provenance (pinned hotfix-applied client SQLite, SpellEffect
	// columns SpellID, EffectIndex, EffectBasePointsF, DifficultyID=0):
	// - 21992 EffectIndex 0 EffectBasePointsF=-25 ($s1): ForeverDB renders
	//   "reduces that victim's Nature resistance by 25" (retrieved 2026-12-26,
	//   https://foreverdb.net/spell/21992).
	// - 21992 EffectIndex 1 EffectBasePointsF=300 ($s2), same URL.
	// - 27648 EffectIndex 0 EffectBasePointsF=-20: cross-spell $27648s1 on
	//   21992 rendered "20%" on https://foreverdb.net/spell/21992 (retrieved
	//   2026-12-26); note ORACLE.md v1.2 Q3 brief text said -20 (flagged for
	//   owner ruling; abs proposal not yet a production rule).
	cases := []struct {
		name string
		base float64
		want float64
	}{
		{"21992 $s1 negative base", -25, 25},
		{"21992 $s2 positive base", 300, 300},
		{"27648 cross-spell $27648s1 negative base", -20, 20},
		{"true zero stays zero (ORACLE v1.2 Q1)", 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := AbsSAmount(tc.base); got != tc.want {
				t.Fatalf("AbsSAmount(%v) = %v, want %v", tc.base, got, tc.want)
			}
		})
	}
}

func TestDoTTotalAmountVerifiedExamples(t *testing.T) {
	// Fixture provenance: computed from pinned hotfix-applied client SQLite
	// SpellEffect (SpellID, EffectIndex = token suffix - 1, DifficultyID=0,
	// EffectBasePointsF, EffectAuraPeriod) + SpellMisc.DurationIndex ->
	// SpellDuration.Duration; retrieved 2026-12-26 and matched verbatim against
	// ForeverDB rendered HTML (retrieved 2026-12-26).
	cases := []struct {
		spellID  int
		token    string
		base     float64
		period   float64
		dur      float64
		want     float64
		url      string
		verbatim string
	}{
		// SpellEffect 133 EffectIndex=1: EffectBasePointsF=1, EffectAuraPeriod=2000;
		// SpellDuration (SpellMisc.DurationIndex=35).Duration=4000.
		{133, "$o2", 1, 2000, 4000, 2, "https://foreverdb.net/spell/133",
			"... and an additional 2 Fire damage over 4 sec."},
		// SpellEffect 172 EffectIndex=0: EffectBasePointsF=10, EffectAuraPeriod=3000;
		// SpellDuration (DurationIndex=29).Duration=12000. Tooltip coefficient
		// note 0.2 NOT applied in default base number (owner default-only rule).
		{172, "$o1", 10, 3000, 12000, 40, "https://foreverdb.net/spell/172",
			"Corrupts the target, causing 40 Shadow damage over 12 sec."},
		// SpellEffect 589 EffectIndex=0: EffectBasePointsF=5, EffectAuraPeriod=3000;
		// SpellDuration (DurationIndex=85).Duration=18000.
		{589, "$o1", 5, 3000, 18000, 30, "https://foreverdb.net/spell/589",
			"... causes 30 Shadow damage over 18 sec."},
		// SpellEffect 139 EffectIndex=0: EffectBasePointsF=9, EffectAuraPeriod=3000;
		// SpellDuration (DurationIndex=8).Duration=15000.
		{139, "$o1", 9, 3000, 15000, 45, "https://foreverdb.net/spell/139",
			"Heals the target of 45 damage over 15 sec."},
		// SpellEffect 339 EffectIndex=1: EffectBasePointsF=5, EffectAuraPeriod=3000;
		// SpellDuration (DurationIndex=29).Duration=12000.
		{339, "$o2", 5, 3000, 12000, 20, "https://foreverdb.net/spell/339",
			"... causes 20 Nature damage over 12 sec."},
		// Non-integer tick count (10000/3000) with exact integer product:
		// 30*10000/3000 = 100 and 60*10000/3000 = 200 (ORACLE v1.3 guard).
		{5597, "$o1", 30, 3000, 10000, 100, "https://foreverdb.net/spell/5597",
			"Causes the target to bleed for 100 damage over 10 sec."},
		{5598, "$o1", 60, 3000, 10000, 200, "https://foreverdb.net/spell/5598",
			"Causes the target to bleed for 200 damage over 10 sec."},
	}
	for _, tc := range cases {
		t.Run(fmt.Sprintf("spell_%d_%s", tc.spellID, tc.token), func(t *testing.T) {
			got, ok := DoTTotalAmount(tc.base, tc.period, tc.dur)
			if !ok || got != tc.want {
				t.Fatalf("DoTTotalAmount(%v, %v, %v) = (%v, %v), want (%v, true) — %s quote %q",
					tc.base, tc.period, tc.dur, got, ok, tc.want, tc.url, tc.verbatim)
			}
		})
	}
}

func TestDoTTotalAmountNegativeAndUnresolvedCases(t *testing.T) {
	cases := []struct {
		name   string
		base   float64
		period float64
		dur    float64
	}{
		{"zero period", 5, 0, 12000},
		{"negative sentinel duration", 5, 3000, -1},
		{"non-integer ticks 10000/3000", 5, 3000, 10000},
		{"zero duration", 5, 3000, 0},
		{"negative period", 5, -3000, 12000},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := DoTTotalAmount(tc.base, tc.period, tc.dur); ok || got != 0 {
				t.Fatalf("DoTTotalAmount(%v, %v, %v) = (%v, %v), want (0, false)",
					tc.base, tc.period, tc.dur, got, ok)
			}
		})
	}

	// Negative basePoints are allowed (abs applied) when ticks are integral.
	if got, ok := DoTTotalAmount(-5, 3000, 12000); !ok || got != 20 {
		t.Fatalf("negative basePoints: got (%v, %v), want (20, true)", got, ok)
	}
}
