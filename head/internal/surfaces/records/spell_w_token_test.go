package records

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

// TestComputeSpellTokensWTokenAura locks the $wN aura/periodic token rule:
// $wN = |SpellEffect.EffectBasePointsF| of effect slot N (1-based), the same
// unscaled base as $sN. Values below are the pinned 1.60.1.71619 SpellEffect
// rows verified on this host: 116 effect 1 = -40.0; 702 = -4.0; 17 = 57.0;
// 772 = 5.0.
func TestComputeSpellTokensWTokenAura(t *testing.T) {
	cases := []struct {
		name   string
		tmpl   string
		base   float64
		want   string
		winTxt string
	}{
		{"frostbolt_slow", "Movement slowed by $w1%.", -40, "Movement slowed by 40%.", "40"},
		{"demo_shout", "Physical damage done reduced by $w1.", -4, "Physical damage done reduced by 4.", "4"},
		{"power_word_shield", "Absorbs $w1 damage.", 57, "Absorbs 57 damage.", "57"},
		{"rend_bleed", "Bleeding for $w1 damage every $t2 seconds.", 5, "Bleeding for 5 damage every [value] seconds.", "5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			effects := []EffectBaseValue{{EffectIndex: 0, BasePoints: tc.base, HasValue: true}}
			res := ComputeSpellTokens(tc.tmpl, effects, SpellTokenContext{})
			if res.Text != tc.want {
				t.Fatalf("Text = %q, want %q", res.Text, tc.want)
			}
			if strings.Contains(res.Text, "$") {
				t.Errorf("Text leaked raw token: %q", res.Text)
			}
			var sawW bool
			for _, c := range res.Computed {
				if c.Token == "$w1" && c.Text == tc.winTxt && c.EffectIndex == 0 {
					sawW = true
				}
			}
			if !sawW {
				t.Errorf("Computed missing $w1=%s entry: %+v", tc.winTxt, res.Computed)
			}
			if res.Label == "" || !strings.Contains(res.Note, "$wN =") {
				t.Errorf("Label/Note missing $wN formula: label=%q note=%q", res.Label, res.Note)
			}
		})
	}

	// Unheld slot stays a clean placeholder (never invented).
	res := ComputeSpellTokens("Movement slowed by $w2%.", []EffectBaseValue{{EffectIndex: 0, BasePoints: -40, HasValue: true}}, SpellTokenContext{})
	if res.Text != "Movement slowed by [value]." {
		t.Errorf("missing effect slot 2: Text = %q, want clean [value] placeholder", res.Text)
	}
}

// TestComputeSpellTokensWTokenPinnedEffects cross-checks the resolved $wN
// values against the PG spell-token sidecars when SPELL_BASE_TEST_PG_DSN is
// set (skipped otherwise).
func TestComputeSpellTokensWTokenPinnedEffects(t *testing.T) {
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
		tmpl string
		want string
	}{
		{"116", "Movement slowed by $w1%.", "Movement slowed by 40%."},
		{"702", "Physical damage done reduced by $w1.", "Physical damage done reduced by 4."},
		{"17", "Absorbs $w1 damage.", "Absorbs 57 damage."},
		{"772", "Bleeding for $w1 damage every $t2 seconds.", "Bleeding for 5 damage every [value] seconds."},
	}
	for _, tc := range cases {
		res := ComputeSpellDescriptionForID(tc.id, tc.tmpl)
		if res.Text != tc.want {
			t.Errorf("spell %s: Text = %q, want %q", tc.id, res.Text, tc.want)
		}
	}
}

// TestApplySpellBaseDescriptionToViewResolvesAura proves the /spells/<id> page
// pipeline formats aura_description through the same token pipeline as
// description, keeping the raw $w1 template in provenance.
func TestApplySpellBaseDescriptionToViewResolvesAura(t *testing.T) {
	descRaw := frostbolt116Raw
	auraRaw := "Movement slowed by $w1%."
	descVal, _ := json.Marshal(descRaw)
	auraVal, _ := json.Marshal(auraRaw)
	rows := []oracle2.FieldRow{
		{Kind: "spell", EntityID: "116", Property: "name", ValueJSON: `"Frostbolt"`, Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "spell", EntityID: "116", Property: "description", ValueJSON: string(descVal), Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "spell", EntityID: "116", Property: "aura_description", ValueJSON: string(auraVal), Layer: "client", TargetBuild: "1.60.1.71619"},
	}
	vm := buildDetailViewModel("spell", "116", rows, nil, nil)
	ctx := WithSpellTokenInputForTest(context.Background(), map[string]SpellTokenInput{"116": frostbolt116Input(5000)})
	applySpellBaseDescriptionToView(ctx, &vm, "116")

	var desc, aura *DetailField
	for i := range vm.Fields {
		switch vm.Fields[i].Property {
		case "description":
			desc = &vm.Fields[i]
		case "aura_description":
			aura = &vm.Fields[i]
		}
	}
	if desc == nil || aura == nil {
		t.Fatalf("missing fields: desc=%v aura=%v", desc, aura)
	}
	if !strings.Contains(desc.Text, "17 to 20 Frost damage") || !strings.Contains(desc.Text, "slowing movement speed by 40% for 5 sec") {
		t.Errorf("description Text = %q", desc.Text)
	}
	if aura.Text != "Movement slowed by 40%." {
		t.Errorf("aura_description Text = %q, want %q", aura.Text, "Movement slowed by 40%.")
	}
	if strings.Contains(aura.Text, "[value]") || strings.Contains(aura.Text, "$w1") {
		t.Errorf("aura_description leaked placeholder/token: %q", aura.Text)
	}
	// Raw template stays verbatim in the provenance drawer row.
	if !strings.Contains(string(aura.ProvRow.ValueJSON), "$w1") {
		t.Errorf("aura ProvRow.ValueJSON = %q, want raw $w1 preserved", string(aura.ProvRow.ValueJSON))
	}
	if !strings.Contains(aura.ProvRow.Source, "$w1=40") && !strings.Contains(aura.ProvRow.Source, "Computed tokens") {
		t.Errorf("aura provenance Source missing computed token note: %q", aura.ProvRow.Source)
	}
}
