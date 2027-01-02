package records

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestComputeSpellBaseTokens(t *testing.T) {
	fbRaw := "Launches a bolt of frost at the enemy, causing ${$m2$*$<frostdamage>} to ${$M2*$<frostdamage>}  Frost damage and slowing movement speed by $s1% for $d."
	thunderRaw := "Blasts your enemy with lightning, dealing $s2 Nature damage and then jumping to additional nearby enemies.  Each jump reduces that victim's Nature resistance by $s1. Affects $x1 targets. Your primary target is also consumed by a cyclone, slowing its attack speed by $27648s1% for $d."

	cases := []struct {
		name      string
		in        string
		effects   []EffectBaseValue
		want      string
		wantLabel bool
		wantMixed bool
	}{
		{
			name:      "simple integer 585",
			in:        "Smite an enemy for $s1 Holy damage.",
			effects:   []EffectBaseValue{{EffectIndex: 0, BasePoints: 15, HasValue: true}},
			want:      "Smite an enemy for 15 Holy damage.",
			wantLabel: true,
		},
		{
			name:      "frostbolt negative base abs and brace plus duration uncomputed",
			in:        fbRaw,
			effects:   []EffectBaseValue{{EffectIndex: 0, BasePoints: -40, HasValue: true}, {EffectIndex: 1, BasePoints: 19, HasValue: true}},
			want:      "Launches a bolt of frost at the enemy, causing [value] to [value] Frost damage and slowing movement speed by 40% for [duration].",
			wantLabel: true,
			wantMixed: true,
		},
		{
			name:      "two direct tokens percent 87",
			in:        "Attack speed increased by $s1%\r\nMovement speed increased by $s2%",
			effects:   []EffectBaseValue{{EffectIndex: 0, BasePoints: 50, HasValue: true}, {EffectIndex: 1, BasePoints: 25, HasValue: true}},
			want:      "Attack speed increased by 50% Movement speed increased by 25%",
			wantLabel: true,
		},
		{
			name:      "true zero is zero when row present",
			in:        "Deals $s1 bonus damage.",
			effects:   []EffectBaseValue{{EffectIndex: 0, BasePoints: 0, HasValue: true}},
			want:      "Deals 0 bonus damage.",
			wantLabel: true,
		},
		{
			name:      "missing effect row never emits bogus zero",
			in:        "Deals $s2 damage and $s1 bonus.",
			effects:   []EffectBaseValue{{EffectIndex: 0, BasePoints: 12, HasValue: true}},
			want:      "Deals [value] damage and 12 bonus.",
			wantLabel: true,
			wantMixed: true,
		},
		{
			name:    "null base points never emits zero",
			in:      "Deals $s1 damage.",
			effects: []EffectBaseValue{{EffectIndex: 0, BasePoints: 0, HasValue: false}},
			want:    "Deals [value] damage.",
		},
		{
			name:      "fractional base values exact decimals",
			in:        "Restores $s1 and $s2 health.",
			effects:   []EffectBaseValue{{EffectIndex: 0, BasePoints: 47.5, HasValue: true}, {EffectIndex: 1, BasePoints: 128.75, HasValue: true}},
			want:      "Restores 47.5 and 128.75 health.",
			wantLabel: true,
		},
		{
			name:      "float32 noisy real cleans to float32 decimal",
			in:        "Deals $s1 damage.",
			effects:   []EffectBaseValue{{EffectIndex: 0, BasePoints: 1362.3450927734375, HasValue: true}},
			want:      "Deals 1362.3451 damage.",
			wantLabel: true,
		},
		{
			name:      "scaling class nonzero rejected",
			in:        "Increases damage by $s1.",
			effects:   []EffectBaseValue{{EffectIndex: 0, BasePoints: 25, ScalingClass: 2, HasValue: true}},
			want:      "Increases damage by [value].",
			wantLabel: false,
		},
		{
			name:      "ambiguous duplicate slot rejected",
			in:        "Increases damage by $s1.",
			effects:   []EffectBaseValue{{EffectIndex: 0, BasePoints: 10, HasValue: true}, {EffectIndex: 0, BasePoints: 12, HasValue: true}},
			want:      "Increases damage by [value].",
			wantLabel: false,
		},
		{
			name:      "agreeing duplicate slot accepted",
			in:        "Increases damage by $s1.",
			effects:   []EffectBaseValue{{EffectIndex: 0, BasePoints: 10, HasValue: true}, {EffectIndex: 0, BasePoints: 10, HasValue: true}},
			want:      "Increases damage by 10.",
			wantLabel: true,
		},
		{
			name:    "compound division uncomputed",
			in:      "Ratio is $s1/$s2 damage.",
			effects: []EffectBaseValue{{EffectIndex: 0, BasePoints: 10, HasValue: true}, {EffectIndex: 1, BasePoints: 2, HasValue: true}},
			want:    "Ratio is [value]/[value] damage.",
		},
		{
			name:    "compound multiply uncomputed",
			in:      "Product $s1*$s2.",
			effects: []EffectBaseValue{{EffectIndex: 0, BasePoints: 10, HasValue: true}, {EffectIndex: 1, BasePoints: 2, HasValue: true}},
			want:    "Product [value]*[value].",
		},
		{
			name:    "min function uncomputed",
			in:      "At most min($s1, $s2) damage.",
			effects: []EffectBaseValue{{EffectIndex: 0, BasePoints: 10, HasValue: true}, {EffectIndex: 1, BasePoints: 2, HasValue: true}},
			want:    "At most min([value], [value]) damage.",
		},
		{
			name:    "stuns duration dollar d never computed from effect 0",
			in:      "Stuns for $d.",
			effects: []EffectBaseValue{{EffectIndex: 0, BasePoints: 0, HasValue: true}},
			want:    "Stuns for [duration].",
		},
		{
			name: "21992 cross-spell token falls back to clean non-leaking label",
			in:   thunderRaw,
			effects: []EffectBaseValue{
				{EffectIndex: 0, BasePoints: -25, HasValue: true},
				{EffectIndex: 1, BasePoints: 300, HasValue: true},
			},
			want: "Client tooltip template (raw formula tokens in provenance)",
		},
		{
			name:    "conditional expression keeps house label",
			in:      "$?$a446847[Teaches you how to craft a Goblin Mortar][]",
			effects: []EffectBaseValue{{EffectIndex: 0, BasePoints: 5, HasValue: true}},
			want:    "Client tooltip template with conditional expressions (variable values not computed; full template in provenance)",
		},
		{
			name:    "bare dollar s without index uncomputed",
			in:      "Deals $s damage.",
			effects: []EffectBaseValue{{EffectIndex: 0, BasePoints: 5, HasValue: true}},
			want:    "Deals [value] damage.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeSpellBaseTokens(tc.in, tc.effects)
			if got.Text != tc.want {
				t.Fatalf("Text = %q, want %q", got.Text, tc.want)
			}
			if strings.Contains(got.Text, "$") {
				t.Errorf("Text leaked '$': %q", got.Text)
			}
			if (got.Label != "") != tc.wantLabel {
				t.Errorf("Label = %q, wantLabel %v", got.Label, tc.wantLabel)
			}
			if got.Label != "" && !strings.Contains(got.Label, "Base effect value (unscaled)") {
				t.Errorf("Label missing required phrase: %q", got.Label)
			}
			if got.Mixed != tc.wantMixed {
				t.Errorf("Mixed = %v, want %v", got.Mixed, tc.wantMixed)
			}
			if got.RawTemplate != tc.in {
				t.Errorf("RawTemplate not verbatim: %q", got.RawTemplate)
			}
			if tc.wantMixed && got.Label != "" && !strings.Contains(got.Note, "Mixed base-computed/uncomputed tokens") {
				t.Errorf("mixed Note missing mixed statement: %q", got.Note)
			}
		})
	}
}

func TestFormatSpellDescriptionDisplayMatchesNilEffects(t *testing.T) {
	for _, in := range []string{
		"Launches a bolt of frost at the enemy, causing ${$m2$*$<frostdamage>} to ${$M2*$<frostdamage>}  Frost damage and slowing movement speed by $s1% for $d.",
		"Causes ${$m2} Frost damage $b and slows by $s2%.",
		"Heals the target of $o1 damage over $d.",
		"Reduces duration by $d%.",
		"Teleport to Stormwind.",
	} {
		if got, want := formatSpellDescriptionDisplay(in), ComputeSpellBaseTokens(in, nil).Text; got != want {
			t.Errorf("formatSpellDescriptionDisplay(%q) = %q, ComputeSpellBaseTokens nil = %q", in, got, want)
		}
	}
}

type spellBaseStubQuerier struct {
	Querier
	rows []oracle2.FieldRow
}

func (q spellBaseStubQuerier) QueryBuildMeta(context.Context) (oracle2.BuildMeta, error) {
	return oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 10}, nil
}
func (q spellBaseStubQuerier) QueryEntityExists(context.Context, string, string) (bool, error) {
	return true, nil
}
func (q spellBaseStubQuerier) QueryFieldProvenance(context.Context, string, string) ([]oracle2.FieldRow, error) {
	return q.rows, nil
}
func (q spellBaseStubQuerier) QueryEntityStatements(context.Context, string, string) ([]oracle2.StatementRow, error) {
	return nil, nil
}
func (q spellBaseStubQuerier) ResolveEntityNames(context.Context, []oracle2.EntityRef) (map[oracle2.EntityRef]string, error) {
	return map[oracle2.EntityRef]string{}, nil
}

func TestSpellDetailRouteBaseValuesAndProvenance(t *testing.T) {
	raw := "Smite an enemy for $s1 Holy damage over $d."
	rawJSON, err := json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	nameJSON, _ := json.Marshal("Smite Test")
	rows := []oracle2.FieldRow{
		{Kind: "spell", EntityID: "585", Property: "name", ValueJSON: string(nameJSON), Layer: "client", Source: "client:SpellName.Name_lang", TargetBuild: "1.60.1.71619", StatementCount: 1},
		{Kind: "spell", EntityID: "585", Property: "description", ValueJSON: string(rawJSON), Layer: "client", Source: "client:Spell.Description_lang", TargetBuild: "1.60.1.71619", StatementCount: 1},
	}
	baseRouter := platform.NewRouter(nil, Routes())
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := WithQuerier(r.Context(), spellBaseStubQuerier{rows: rows})
		ctx = WithSpellBaseEffectsForTest(ctx, map[string][]EffectBaseValue{
			"585": {{EffectIndex: 0, BasePoints: 15, HasValue: true}},
		})
		baseRouter.ServeHTTP(w, r.WithContext(ctx))
	})

	req := httptest.NewRequest(http.MethodGet, "/spells/585", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	doc := semtest.ParseHTML(t, body)
	tr := doc.Find(`tr[data-field='description']`)
	if tr.Length() != 1 {
		t.Fatalf("tr[data-field='description'] count = %d, want 1", tr.Length())
	}
	th := strings.TrimSpace(tr.First().Find("th").First().Text())
	if th != "Description" {
		t.Errorf("visible description label = %q, want Description", th)
	}
	td := tr.First().Find("td").First().Text()
	if strings.TrimSpace(td) != "Smite an enemy for 15 Holy damage over [duration]." {
		t.Errorf("visible description cell = %q", td)
	}
	if strings.Contains(td, "$") {
		t.Errorf("visible description leaked $: %q", td)
	}
	// Clean single-winner UI: provenance chrome (including the raw template
	// drawer) is intentionally removed.
	if n := doc.Find(`details.prov-drawer`).Length(); n != 0 {
		t.Errorf("details.prov-drawer count = %d, want 0", n)
	}
	if n := doc.Find(`[data-page-prov-footer]`).Length(); n != 0 {
		t.Errorf("data-page-prov-footer count = %d, want 0", n)
	}
}
