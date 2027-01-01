package records

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/platform"
)

const (
	frostbolt116Raw  = "Launches a bolt of frost at the enemy, causing ${$m2$*$<frostdamage>} to ${$M2*$<frostdamage>}  Frost damage and slowing movement speed by $s1% for $d."
	frostboltVars809 = "$power=${13.828124+0.018012*$PL+0.044141*$PL*$PL}\r\n" +
		"$healpower=${38.258376+0.904195*$PL+0.161311*$PL*$PL}\r\n" +
		"$frostdamage1=$?s11151[${1.02}][${1.0}]\r\n" +
		"$frostdamage2=$?s12952[${1.04}][${$<frostdamage1>}]\r\n" +
		"$frostdamage=$?s12953[${1.06}][${$<frostdamage2>}]"
)

func frostbolt116Input(durationMS int64) SpellTokenInput {
	return SpellTokenInput{
		Effects: []EffectBaseValue{
			{EffectIndex: 0, BasePoints: -40, Variance: 0, HasVariance: true, HasValue: true},
			{EffectIndex: 1, BasePoints: 19, Variance: 0.10526315867900848, HasVariance: true, HasValue: true},
		},
		DurationMS:   &durationMS,
		VariablesRaw: frostboltVars809,
	}
}

// TestSpellTokensFrostbolt116Hermetic locks the verified $mN/$MN formula and
// default-branch SpellDescriptionVariables resolution: base=19.0,
// Variance=0.10526315867900848 -> floor(19*(1-v/2))=17, floor(19*(1+v/2))=20;
// $frostdamage default branch = 1.0; $d 5000ms -> 5 sec; $s1 -> 40.
func TestSpellTokensFrostbolt116Hermetic(t *testing.T) {
	in := frostbolt116Input(5000)
	res := ComputeSpellTokens(frostbolt116Raw, in.Effects, in.tokenContext())
	want := "Launches a bolt of frost at the enemy, causing 17 to 20 Frost damage and slowing movement speed by 40% for 5 sec."
	if res.Text != want {
		t.Fatalf("Text = %q, want %q", res.Text, want)
	}
	for _, bad := range []string{"[value]", "[duration]", "$"} {
		if strings.Contains(res.Text, bad) {
			t.Errorf("Text leaked placeholder %q: %q", bad, res.Text)
		}
	}
	if !strings.Contains(res.Label, "Base effect value (unscaled)") {
		t.Errorf("Label = %q", res.Label)
	}
	if !strings.Contains(res.Note, "$m2") || !strings.Contains(res.Note, "Variance") {
		t.Errorf("Note missing range formula detail: %q", res.Note)
	}
	if !strings.Contains(res.Note, "default no-buff") {
		t.Errorf("Note missing default-condition variable rule: %q", res.Note)
	}
	if res.RawTemplate != frostbolt116Raw {
		t.Errorf("RawTemplate not verbatim")
	}
	if res.DurationToken != "$d" || res.DurationText != "5 sec" {
		t.Errorf("duration = %q / %q", res.DurationToken, res.DurationText)
	}
	var sawMin, sawMax, sawVar bool
	for _, r := range res.Ranges {
		if r.Token == "$m2" && r.MinText == "17" && r.MaxText == "20" && r.EffectIndex == 1 {
			sawMin = true
		}
		if r.Token == "$M2" && r.MinText == "17" && r.MaxText == "20" {
			sawMax = true
		}
	}
	for _, v := range res.Variables {
		if v.Name == "frostdamage" && v.Text == "1" {
			sawVar = true
		}
	}
	if !sawMin || !sawMax || !sawVar {
		t.Errorf("computed details missing: ranges=%+v vars=%+v", res.Ranges, res.Variables)
	}
}

func TestSpellTokensRank2And3Formula(t *testing.T) {
	// 205: base 29, Variance 0.12121211737394333 -> 27 to 30; 837: base 46,
	// Variance 0.1111111119389534 -> 43 to 48 (matches ForeverDB baseline render).
	cases := []struct {
		base, variance float64
		ms             int64
		want           string
	}{
		{29, 0.12121211737394333, 6000, "causing 27 to 30 Frost damage and slowing movement speed by 40% for 6 sec."},
		{46, 0.1111111119389534, 6000, "causing 43 to 48 Frost damage and slowing movement speed by 40% for 6 sec."},
	}
	for _, tc := range cases {
		in := SpellTokenInput{
			Effects: []EffectBaseValue{
				{EffectIndex: 0, BasePoints: -40, HasVariance: true, HasValue: true},
				{EffectIndex: 1, BasePoints: tc.base, Variance: tc.variance, HasVariance: true, HasValue: true},
			},
			DurationMS:   &tc.ms,
			VariablesRaw: frostboltVars809,
		}
		res := ComputeSpellTokens(frostbolt116Raw, in.Effects, in.tokenContext())
		if !strings.Contains(res.Text, tc.want) {
			t.Errorf("base=%v: Text = %q, want substring %q", tc.base, res.Text, tc.want)
		}
		if strings.Contains(res.Text, "[value]") || strings.Contains(res.Text, "[duration]") {
			t.Errorf("base=%v: unresolved placeholder left: %q", tc.base, res.Text)
		}
	}
}

func TestSpellTokensDurationFormatting(t *testing.T) {
	for _, tc := range []struct {
		ms   int64
		want string
	}{
		{1500, "Stuns for 1.5 sec."},
		{5000, "Stuns for 5 sec."},
		{60000, "Stuns for 1 min."},
	} {
		ms := tc.ms
		in := SpellTokenInput{DurationMS: &ms}
		res := ComputeSpellTokens("Stuns for $d.", in.Effects, in.tokenContext())
		if res.Text != tc.want {
			t.Errorf("ms=%d: Text = %q, want %q", tc.ms, res.Text, tc.want)
		}
	}
	// No positive duration held -> legacy [duration] placeholder.
	res := ComputeSpellTokens("Stuns for $d.", nil, SpellTokenContext{})
	if res.Text != "Stuns for [duration]." {
		t.Errorf("no duration: Text = %q", res.Text)
	}
}

func TestSpellTokensUnresolvedConditionalsStayPlaceholder(t *testing.T) {
	// $<power> depends on $PL (player level): must not be invented.
	in := SpellTokenInput{
		Effects:      []EffectBaseValue{{EffectIndex: 0, BasePoints: 25, Variance: 0.2, HasVariance: true, HasValue: true}},
		DurationMS:   nil,
		VariablesRaw: "$power=${6.568597+0.672028*$PL+0.031721*$PL*$PL}",
	}
	res := ComputeSpellTokens("Restores ${$<power>} health.", in.Effects, in.tokenContext())
	if !strings.Contains(res.Text, "[value]") {
		t.Errorf("Text = %q, want unresolved [value] for $PL chain", res.Text)
	}
	if strings.Contains(res.Text, "$") {
		t.Errorf("Text leaked $: %q", res.Text)
	}
	if !strings.Contains(res.Note, "unresolved") && !strings.Contains(res.Note, "[value]") {
		t.Errorf("Note should disclose unresolved conditional: %q", res.Note)
	}
	// Template-level conditional keeps the honest label (legacy behavior).
	res2 := ComputeSpellTokens("$?s123[Deals $s1 damage.][]", in.Effects, in.tokenContext())
	if !strings.Contains(res2.Text, "conditional expressions") {
		t.Errorf("template conditional Text = %q", res2.Text)
	}
}

// TestSpellTokensFrostbolt116RealPin reads the PG spell-token sidecars when
// SPELL_BASE_TEST_PG_DSN is set (skipped otherwise).
func TestSpellTokensFrostbolt116RealPin(t *testing.T) {
	dsn := os.Getenv("SPELL_BASE_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("SPELL_BASE_TEST_PG_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	prev := platform.DefaultPool()
	platform.SetDefaultPool(pool)
	t.Cleanup(func() { platform.SetDefaultPool(prev); pool.Close() })

	cases := []struct {
		id   string
		raw  string
		want []string
	}{
		{"116", frostbolt116Raw, []string{"17 to 20 Frost damage", "40%", "for 5 sec"}},
		{"205", frostbolt116Raw, []string{"27 to 30 Frost damage", "40%", "for 6 sec"}},
		{"837", frostbolt116Raw, []string{"43 to 48 Frost damage", "40%", "for 6 sec"}},
	}
	for _, tc := range cases {
		res := ComputeSpellDescriptionForID(tc.id, tc.raw)
		for _, w := range tc.want {
			if !strings.Contains(res.Text, w) {
				t.Errorf("spell %s: Text = %q, want %q", tc.id, res.Text, w)
			}
		}
		for _, bad := range []string{"[value]", "[duration]", "${", "$<"} {
			if strings.Contains(res.Text, bad) {
				t.Errorf("spell %s: Text leaked %q: %q", tc.id, bad, res.Text)
			}
		}
	}
}
