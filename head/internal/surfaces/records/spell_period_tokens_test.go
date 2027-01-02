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
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func fireball133TokenFixture() ([]EffectBaseValue, SpellTokenContext) {
	dur := int64(4000)
	effects := []EffectBaseValue{
		{EffectIndex: 0, BasePoints: 20, HasValue: true, AuraPeriodMS: 0},
		{EffectIndex: 1, BasePoints: 1, HasValue: true, AuraPeriodMS: 2000},
	}
	return effects, SpellTokenContext{DurationMS: &dur}
}

func TestComputeSpellTokensFireball133PeriodAndDotV13(t *testing.T) {
	effects, tc := fireball133TokenFixture()

	resDesc := ComputeSpellTokens("Hurls a fiery ball that causes $s1 Fire damage and an additional $o2 Fire damage over $d.", effects, tc)
	wantDesc := "Hurls a fiery ball that causes 20 Fire damage and an additional 2 Fire damage over 4 sec."
	if resDesc.Text != wantDesc {
		t.Fatalf("Fireball description Text = %q, want %q", resDesc.Text, wantDesc)
	}

	resAura := ComputeSpellTokens("$s2 Fire damage every $t2 seconds.", effects, tc)
	wantAura := "1 Fire damage every 2 seconds."
	if resAura.Text != wantAura {
		t.Fatalf("Fireball aura Text = %q, want %q", resAura.Text, wantAura)
	}
	for _, res := range []SpellBaseResult{resDesc, resAura} {
		if strings.Contains(res.Text, "[value]") || strings.Contains(res.Text, "[duration]") || strings.Contains(res.Text, "$") {
			t.Errorf("resolved Fireball text leaked placeholder or token: %q", res.Text)
		}
	}
	var sawT, sawO bool
	for _, c := range resAura.Computed {
		if c.Token == "$t2" && c.EffectIndex == 1 && c.Value == 2 && c.Text == "2" {
			sawT = true
		}
	}
	for _, c := range resDesc.Computed {
		if c.Token == "$o2" && c.EffectIndex == 1 && c.Value == 2 && c.Text == "2" {
			sawO = true
		}
	}
	if !sawT || !sawO {
		t.Errorf("Computed missing $t2/$o2 entries: aura=%+v desc=%+v", resAura.Computed, resDesc.Computed)
	}
}

func TestComputeSpellTokensPeriodAndDotGuardsV13(t *testing.T) {
	ptrDur := func(v int64) *int64 { return &v }

	cases := []struct {
		name string
		tmpl string
		eff  []EffectBaseValue
		tc   SpellTokenContext
		want string
	}{
		{
			name: "non-contiguous slot EffectIndex 1 resolves via field index not slice position",
			tmpl: "$t2",
			eff:  []EffectBaseValue{{EffectIndex: 1, BasePoints: 10, HasValue: true, AuraPeriodMS: 3000}},
			tc:   SpellTokenContext{DurationMS: ptrDur(12000)},
			want: "3",
		},
		{
			name: "non-contiguous slot $o2 total",
			tmpl: "$o2",
			eff:  []EffectBaseValue{{EffectIndex: 1, BasePoints: 10, HasValue: true, AuraPeriodMS: 3000}},
			tc:   SpellTokenContext{DurationMS: ptrDur(12000)},
			want: "40",
		},
		{
			name: "non-contiguous slot $t1/$o1 without EffectIndex 0 stay placeholder",
			tmpl: "$t1 and $o1",
			eff:  []EffectBaseValue{{EffectIndex: 1, BasePoints: 10, HasValue: true, AuraPeriodMS: 3000}},
			tc:   SpellTokenContext{DurationMS: ptrDur(12000)},
			want: "[value] and [value]",
		},
		{
			name: "non-integer tick count exact product 5597",
			tmpl: "Bleeds for $o1 damage.",
			eff:  []EffectBaseValue{{EffectIndex: 0, BasePoints: 30, HasValue: true, AuraPeriodMS: 3000}},
			tc:   SpellTokenContext{DurationMS: ptrDur(10000)},
			want: "Bleeds for 100 damage.",
		},
		{
			name: "period<=0 $o guard never emits 0 (period 0)",
			tmpl: "Deals $o1 total.",
			eff:  []EffectBaseValue{{EffectIndex: 0, BasePoints: 290, HasValue: true, AuraPeriodMS: 0}},
			tc:   SpellTokenContext{DurationMS: ptrDur(30000)},
			want: "Deals [value] total.",
		},
		{
			name: "negative period $o guard",
			tmpl: "Deals $o1 total.",
			eff:  []EffectBaseValue{{EffectIndex: 0, BasePoints: 290, HasValue: true, AuraPeriodMS: -2000}},
			tc:   SpellTokenContext{DurationMS: ptrDur(30000)},
			want: "Deals [value] total.",
		},
		{
			name: "fractional total never rounded to 33",
			tmpl: "Deals $o1 total.",
			eff:  []EffectBaseValue{{EffectIndex: 0, BasePoints: 10, HasValue: true, AuraPeriodMS: 3000}},
			tc:   SpellTokenContext{DurationMS: ptrDur(10000)},
			want: "Deals [value] total.",
		},
		{
			name: "half-period $t formats 1.5",
			tmpl: "Every $t1 sec.",
			eff:  []EffectBaseValue{{EffectIndex: 0, BasePoints: 4, HasValue: true, AuraPeriodMS: 1500}},
			tc:   SpellTokenContext{},
			want: "Every 1.5 sec.",
		},
		{
			name: "period<=0 $t guard leaves placeholder",
			tmpl: "Every $t1 sec.",
			eff:  []EffectBaseValue{{EffectIndex: 0, BasePoints: 4, HasValue: true, AuraPeriodMS: 0}},
			tc:   SpellTokenContext{},
			want: "Every [value] sec.",
		},
		{
			name: "missing duration leaves $o unresolved while $t resolves",
			tmpl: "$o1 every $t1",
			eff:  []EffectBaseValue{{EffectIndex: 0, BasePoints: 10, HasValue: true, AuraPeriodMS: 3000}},
			tc:   SpellTokenContext{DurationMS: nil},
			want: "[value] every 3",
		},
		{
			name: "zero duration leaves $o unresolved",
			tmpl: "Deals $o1 total.",
			eff:  []EffectBaseValue{{EffectIndex: 0, BasePoints: 10, HasValue: true, AuraPeriodMS: 3000}},
			tc:   SpellTokenContext{DurationMS: ptrDur(0)},
			want: "Deals [value] total.",
		},
		{
			name: "disagreeing periods leave $t and $o unresolved",
			tmpl: "$t1 and $o1",
			eff: []EffectBaseValue{
				{EffectIndex: 0, BasePoints: 10, HasValue: true, AuraPeriodMS: 2000},
				{EffectIndex: 0, BasePoints: 10, HasValue: true, AuraPeriodMS: 3000},
			},
			tc:   SpellTokenContext{DurationMS: ptrDur(4000)},
			want: "[value] and [value]",
		},
		{
			name: "agreeing duplicate periods resolve $t and $o",
			tmpl: "$t1 and $o1",
			eff: []EffectBaseValue{
				{EffectIndex: 0, BasePoints: 10, HasValue: true, AuraPeriodMS: 2000},
				{EffectIndex: 0, BasePoints: 10, HasValue: true, AuraPeriodMS: 2000},
			},
			tc:   SpellTokenContext{DurationMS: ptrDur(4000)},
			want: "2 and 20",
		},
		{
			name: "nonzero ScalingClass excluded from agreement and lookup",
			tmpl: "Every $t1 sec.",
			eff: []EffectBaseValue{
				{EffectIndex: 0, BasePoints: 10, HasValue: true, ScalingClass: 2, AuraPeriodMS: 9999},
				{EffectIndex: 0, BasePoints: 10, HasValue: true, ScalingClass: 0, AuraPeriodMS: 2000},
			},
			tc:   SpellTokenContext{},
			want: "Every 2 sec.",
		},
		{
			name: "trailing alphanumeric boundary never half-matches $t2abc or $o2abc",
			tmpl: "Tokens $t2abc $o2xyz.",
			eff:  []EffectBaseValue{{EffectIndex: 1, BasePoints: 10, HasValue: true, AuraPeriodMS: 2000}},
			tc:   SpellTokenContext{DurationMS: ptrDur(4000)},
			want: "Tokens [value]abc [value]xyz.",
		},
		{
			name: "bare arithmetic compound stays uncomputed",
			tmpl: "Ratio $o1/$s1 damage.",
			eff:  []EffectBaseValue{{EffectIndex: 0, BasePoints: 10, HasValue: true, AuraPeriodMS: 2000}},
			tc:   SpellTokenContext{DurationMS: ptrDur(4000)},
			want: "Ratio [value]/[value] damage.",
		},
		{
			name: "brace arithmetic expression never half-replaced",
			tmpl: "Total ${$t1*2} seconds.",
			eff:  []EffectBaseValue{{EffectIndex: 0, BasePoints: 10, HasValue: true, AuraPeriodMS: 2000}},
			tc:   SpellTokenContext{},
			want: "Total [value] seconds.",
		},
		{
			name: "conditional template early return unchanged",
			tmpl: "$?$a123[Every $t1 sec.][$o1]",
			eff:  []EffectBaseValue{{EffectIndex: 0, BasePoints: 10, HasValue: true, AuraPeriodMS: 2000}},
			tc:   SpellTokenContext{DurationMS: ptrDur(4000)},
			want: "Client tooltip template with conditional expressions (variable values not computed)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ComputeSpellTokens(tc.tmpl, tc.eff, tc.tc)
			if got.Text != tc.want {
				t.Fatalf("Text = %q, want %q", got.Text, tc.want)
			}
			if strings.Contains(got.Text, "$") {
				t.Errorf("Text leaked raw $ token: %q", got.Text)
			}
		})
	}
}

func TestSpellDetailViewAndHeroComputePeriodAndDotV13(t *testing.T) {
	effects, tokCtx := fireball133TokenFixture()
	in := SpellTokenInput{Effects: effects, DurationMS: tokCtx.DurationMS}

	const rawDesc = "|cff9d9d9dHurls a fiery ball that causes $s1 Fire damage and an additional $o2 Fire damage over $d.|r"
	const rawAura = "$s2 Fire damage every $t2 seconds."
	const wantDesc = "Hurls a fiery ball that causes 20 Fire damage and an additional 2 Fire damage over 4 sec."
	const wantAura = "1 Fire damage every 2 seconds."

	mkVM := func() DetailViewModel {
		descVal, _ := json.Marshal(rawDesc)
		auraVal, _ := json.Marshal(rawAura)
		rows := []oracle2.FieldRow{
			{Kind: "spell", EntityID: "133", Property: "name", ValueJSON: `"Fireball"`, Layer: "client", TargetBuild: "1.60.1.71619"},
			{Kind: "spell", EntityID: "133", Property: "description", ValueJSON: string(descVal), Layer: "client", TargetBuild: "1.60.1.71619"},
			{Kind: "spell", EntityID: "133", Property: "aura_description", ValueJSON: string(auraVal), Layer: "client", TargetBuild: "1.60.1.71619"},
		}
		return buildDetailViewModel("spell", "133", rows, nil, nil)
	}

	t.Run("view model Fields and hero lines", func(t *testing.T) {
		vm := mkVM()
		ctx := WithSpellTokenInputForTest(context.Background(), map[string]SpellTokenInput{"133": in})
		applySpellBaseDescriptionToView(ctx, &vm, "133")
		stripSpellDisplayColorEscapes(&vm)

		fieldText := map[string]string{}
		for _, f := range vm.Fields {
			fieldText[f.Property] = f.Text
			if f.Property == "description" || f.Property == "aura_description" {
				if strings.Contains(f.Text, "[value]") || strings.Contains(f.Text, "$") || strings.Contains(f.Text, "|") {
					t.Errorf("%s field leaked placeholder/token/escape: %q", f.Property, f.Text)
				}
			}
		}
		if fieldText["description"] != wantDesc || fieldText["aura_description"] != wantAura {
			t.Fatalf("Fields text = desc %q / aura %q, want %q / %q",
				fieldText["description"], fieldText["aura_description"], wantDesc, wantAura)
		}

		heroLines := map[string]string{}
		for _, hl := range spellHeroLines(vm) {
			heroLines[hl.Property] = hl.Text
		}
		if heroLines["description"] != wantDesc || heroLines["aura_description"] != wantAura {
			t.Errorf("spellHeroLines = %+v, want description/aura computed text", heroLines)
		}

		var buf strings.Builder
		if err := DetailPage(render.PageMeta{Title: "Fireball", Build: "1.60.1.71619"}, vm).Render(context.Background(), &buf); err != nil {
			t.Fatalf("render DetailPage: %v", err)
		}
		doc := semtest.ParseHTML(t, buf.String())
		hero := doc.Find("div.tooltip-hero.spell-tooltip-hero")
		if hero.Length() != 1 {
			t.Fatalf("tooltip hero count = %d, want 1", hero.Length())
		}
		gotHeroDesc := strings.TrimSpace(hero.Find("[data-hero-field='description']").First().Text())
		gotHeroAura := strings.TrimSpace(hero.Find("[data-hero-field='aura_description']").First().Text())
		if gotHeroDesc != wantDesc || gotHeroAura != wantAura {
			t.Errorf("rendered hero lines = %q / %q, want %q / %q", gotHeroDesc, gotHeroAura, wantDesc, wantAura)
		}
	})

	t.Run("full /spells/133 route renders computed description and aura", func(t *testing.T) {
		vm := mkVM()
		rows := make([]oracle2.FieldRow, len(vm.Fields))
		for i, f := range vm.Fields {
			rows[i] = f.ProvRow
		}
		baseRouter := platform.NewRouter(nil, Routes())
		h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := WithQuerier(r.Context(), spellBaseStubQuerier{rows: rows})
			ctx = WithSpellTokenInputForTest(ctx, map[string]SpellTokenInput{"133": in})
			baseRouter.ServeHTTP(w, r.WithContext(ctx))
		})
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/spells/133", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /spells/133 status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		doc := semtest.ParseHTML(t, rec.Body.String())
		for _, tc := range []struct{ prop, want string }{
			{"description", wantDesc},
			{"aura_description", wantAura},
		} {
			heroTxt := strings.TrimSpace(doc.Find("div.tooltip-hero.spell-tooltip-hero [data-hero-field='" + tc.prop + "']").First().Text())
			if heroTxt != tc.want {
				t.Errorf("hero [data-hero-field=%s] = %q, want %q", tc.prop, heroTxt, tc.want)
			}
			td := strings.TrimSpace(doc.Find(`tr[data-field='` + tc.prop + `']`).First().Find("td").First().Text())
			if td != tc.want {
				t.Errorf("field row td for %s = %q, want %q", tc.prop, td, tc.want)
			}
		}
	})
}
