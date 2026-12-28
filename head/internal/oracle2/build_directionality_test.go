package oracle2

import (
	"strings"
	"testing"
)

func TestEvaluateBuildDirectionalityRows(t *testing.T) {
	in := []BuildDirectionalInput{
		{
			Table: "SpellEffect", RowID: 10, SpellID: 133, SpellName: "Frostbolt", Effect: 2, EffectAura: 0,
			Changes: []BuildDirectionalChange{
				{Field: "EffectBasePointsF", Before: "18.0", After: "20.0"},
				{Field: "EffectRealPointsPerLevel", Before: "0.6", After: "0.7"},
			},
		},
		{
			Table: "SpellEffect", RowID: 11, SpellID: 11538, SpellName: "S", Effect: 2, EffectAura: 0,
			Changes: []BuildDirectionalChange{
				{Field: "EffectBonusCoefficient", Before: "1.0", After: "0.0"},
			},
		},
		{
			Table: "SpellMisc", RowID: 12, SpellID: 703, SpellName: "Rogue", Effect: 0, EffectAura: 0,
			Changes: []BuildDirectionalChange{
				{Field: "Attributes_4", Before: "0", After: "1048576"},
			},
		},
		{
			Table: "SpellEffect", RowID: 13, SpellID: 22841, SpellName: "M", Effect: 6, EffectAura: 140,
			Changes: []BuildDirectionalChange{
				{Field: "EffectAura", Before: "140", After: "65"},
				{Field: "EffectBonusCoefficient", Before: "1.0", After: "0.0"},
			},
		},
		{
			Table: "SpellEffect", RowID: 14, SpellID: 23722, SpellName: "R", Effect: 2, EffectAura: 0,
			Changes: []BuildDirectionalChange{
				{Field: "EffectBonusCoefficient", Before: "1.0", After: "0.0"},
				{Field: "EffectRadiusIndex_0", Before: "14", After: "0"},
				{Field: "EffectRadiusIndex_1", Before: "0", After: "14"},
			},
		},
		{
			// EffectBasePointsF outside scoped (Effect, EffectAura) is context-dependent.
			Table: "SpellEffect", RowID: 15, SpellID: 999, SpellName: "U", Effect: 1, EffectAura: 0,
			Changes: []BuildDirectionalChange{
				{Field: "EffectBasePointsF", Before: "-5.0", After: "-2.0"},
			},
		},
		{
			// Pure ruled fields moving in opposite directions -> mixed, context-dependent.
			Table: "SpellEffect", RowID: 16, SpellID: 1000, SpellName: "X", Effect: 2, EffectAura: 0,
			Changes: []BuildDirectionalChange{
				{Field: "EffectBasePointsF", Before: "10.0", After: "12.0"},
				{Field: "EffectBonusCoefficient", Before: "1.0", After: "0.5"},
			},
		},
	}

	got := EvaluateBuildDirectionality(in)
	if got.NumericIncrease != 2 || got.NumericDecrease != 1 || got.ContextDependent != 4 || got.TotalModifiedRowsConsidered != 7 {
		t.Fatalf("counts = inc:%d dec:%d ctx:%d total:%d, want 2/1/4/7",
			got.NumericIncrease, got.NumericDecrease, got.ContextDependent, got.TotalModifiedRowsConsidered)
	}
	if len(got.Rows) != 7 || got.NumericIncrease+got.NumericDecrease+got.ContextDependent != got.TotalModifiedRowsConsidered {
		t.Fatalf("row count reconciliation failed: %+v", got)
	}
	wantDirs := []string{
		DirectionalIncrease, DirectionalDecrease, DirectionalIncrease,
		DirectionalContextDep, DirectionalContextDep, DirectionalContextDep, DirectionalContextDep,
	}
	for i, want := range wantDirs {
		r := got.Rows[i]
		if r.Direction != want {
			t.Errorf("row %d direction = %q, want %q", i, r.Direction, want)
		}
		if r.Label != DirectionalLabel {
			t.Errorf("row %d label = %q, want %q", i, r.Label, DirectionalLabel)
		}
		if r.Rule == "" || r.Reason == "" {
			t.Errorf("row %d missing rule/reason: %+v", i, r)
		}
		if strings.Contains(strings.ToLower(r.Rule), "buff") || strings.Contains(strings.ToLower(r.Rule), "nerf") {
			t.Errorf("row %d rule text contains editorial label: %q", i, r.Rule)
		}
		if r.Changes == nil || len(r.Changes) != len(in[i].Changes) {
			t.Errorf("row %d changes length mismatch", i)
		}
	}
	if got.Rows[0].Before != "18.0" || got.Rows[0].After != "20.0" || got.Rows[0].Field != "EffectBasePointsF" {
		t.Errorf("first-field projection wrong: %+v", got.Rows[0])
	}
}
