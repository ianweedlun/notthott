package recipes

import (
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func statMap(vals []ItemStatValue) map[int]int {
	out := map[int]int{}
	for _, v := range vals {
		out[v.StatTypeID] = v.ValueInt
	}
	return out
}

func TestDecodeItemStatsVerifiedVectors(t *testing.T) {
	cases := []struct {
		name      string
		in        ItemStatInput
		pts       [5]float64
		wantStats map[int]int
	}{
		{
			name: "Thunderfury 19019",
			in: ItemStatInput{
				ItemLevel: 80, OverallQualityID: 5, InventoryType: 13,
				BonusStat:         [10]int{3, 7, 51, 55, -1, -1, -1, -1, -1, -1},
				StatPercentEditor: [10]int64{2174, 3478, 3478, 3913},
			},
			pts:       [5]float64{0, 0, 0, 23.0, 0}, // EpicF_3 = 23.0
			wantStats: map[int]int{3: 5, 7: 8, 51: 8, 55: 9},
		},
		{
			name: "Ice-covered Bracers 763",
			in: ItemStatInput{
				ItemLevel: 12, OverallQualityID: 2, InventoryType: 9, // wrist -> pi 2
				BonusStat:         [10]int{3, -1, -1, -1, -1, -1, -1, -1, -1, -1},
				StatPercentEditor: [10]int64{10000},
			},
			pts:       [5]float64{0, 0, 1.0, 0, 0}, // GoodF_2 = 1.0
			wantStats: map[int]int{3: 1},
		},
		{
			name: "Riverpaw Leather Vest 821",
			in: ItemStatInput{
				ItemLevel: 13, OverallQualityID: 2, InventoryType: 5, // chest -> pi 0
				BonusStat:         [10]int{7, 3, -1, -1, -1, -1, -1, -1, -1, -1},
				StatPercentEditor: [10]int64{6667, 3333},
			},
			pts:       [5]float64{3.0, 0, 0, 0, 0}, // GoodF_0 = 3.0
			wantStats: map[int]int{7: 2, 3: 1},
		},
		{
			name: "Silver Defias Belt 832",
			in: ItemStatInput{
				ItemLevel: 15, OverallQualityID: 2, InventoryType: 6, // waist -> pi 1
				BonusStat:         [10]int{7, 4, -1, -1, -1, -1, -1, -1, -1, -1},
				StatPercentEditor: [10]int64{6667, 6667},
			},
			pts:       [5]float64{0, 3.0, 0, 0, 0}, // GoodF_1 = 3.0
			wantStats: map[int]int{7: 2, 4: 2},
		},
		{
			name: "Night Watch Shortsword 935",
			in: ItemStatInput{
				ItemLevel: 20, OverallQualityID: 3, InventoryType: 13, // rare weapon -> pi 3
				BonusStat:         [10]int{7, -1, -1, -1, -1, -1, -1, -1, -1, -1},
				StatPercentEditor: [10]int64{8000},
			},
			pts:       [5]float64{0, 0, 0, 5.0, 0}, // SuperiorF_3 = 5.0
			wantStats: map[int]int{7: 4},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DecodeItemStats(tc.in, tc.pts, true)
			if m := statMap(got); !reflect.DeepEqual(m, tc.wantStats) {
				t.Fatalf("DecodeItemStats = %#v, want %#v", m, tc.wantStats)
			}
			for _, v := range got {
				if v.SourceField != "ItemSparse.StatPercentEditor_"+strconv.Itoa(v.SlotIndex) {
					t.Errorf("SourceField = %q slot %d", v.SourceField, v.SlotIndex)
				}
				if v.CanonicalName != StatTypeName(v.StatTypeID) {
					t.Errorf("CanonicalName = %q", v.CanonicalName)
				}
			}
		})
	}

	// Thunderfury exact unrounded budget shares (rounding transparency).
	tf := DecodeItemStats(cases[0].in, cases[0].pts, true)
	wantUnrounded := []float64{5.0002, 7.9994, 7.9994, 8.9999}
	for i, v := range tf {
		if math.Abs(v.ValueUnrounded-wantUnrounded[i]) > 1e-9 {
			t.Errorf("unrounded[%d] = %v, want %v", i, v.ValueUnrounded, wantUnrounded[i])
		}
	}
	if tf[0].RandPropPoints != 23.0 || tf[0].StatPercentEditor != 2174 {
		t.Errorf("provenance fields missing: %+v", tf[0])
	}
}

func TestDecodeItemStatsSlotAndQualityRules(t *testing.T) {
	// RANGEDRIGHT wand (26/19) -> pi 3 vs non-wand (26/other) -> pi 0.
	wand := ItemStatInput{ItemLevel: 30, OverallQualityID: 2, InventoryType: 26, SubClass: 19,
		BonusStat: [10]int{7}, StatPercentEditor: [10]int64{10000}}
	pts := [5]float64{4, 9, 8, 6, 2}
	if got := statMap(DecodeItemStats(wand, pts, true)); got[7] != 6 {
		t.Errorf("wand RANGEDRIGHT should use pi 3 (pts 6), got %v", got)
	}
	wand.SubClass = 1
	if got := statMap(DecodeItemStats(wand, pts, true)); got[7] != 4 {
		t.Errorf("non-wand RANGEDRIGHT should use pi 0 (pts 4), got %v", got)
	}

	// Mana stat id 0 (BonusStat == 0) must NOT be skipped by a b<=0 guard.
	mana := ItemStatInput{ItemLevel: 20, OverallQualityID: 2, InventoryType: 5,
		BonusStat: [10]int{0, -1}, StatPercentEditor: [10]int64{10000, 10000}}
	gotMana := DecodeItemStats(mana, [5]float64{3}, true)
	if len(gotMana) != 1 || gotMana[0].StatTypeID != 0 || gotMana[0].CanonicalName != "Mana" || gotMana[0].ValueInt != 3 {
		t.Fatalf("Mana stat id 0 mishandled: %+v", gotMana)
	}

	// Unmapped stat ID uses honest fallback label.
	unk := mana
	unk.BonusStat = [10]int{99, -1}
	if got := DecodeItemStats(unk, [5]float64{3}, true); len(got) != 1 || got[0].CanonicalName != "Stat type 99" {
		t.Errorf("unknown stat name = %+v", got)
	}

	// Padding -1, StatPercentEditor <= 0, and rounded value 0 skipped.
	skip := ItemStatInput{ItemLevel: 20, OverallQualityID: 2, InventoryType: 5,
		BonusStat:         [10]int{-1, 7, 4, -1, -1, -1, -1, -1, -1, -1},
		StatPercentEditor: [10]int64{10000, 0, 100, 10000}}
	if got := DecodeItemStats(skip, [5]float64{3}, true); len(got) != 0 {
		// 4 (str) spe=100 pts=3 -> 0.03 -> round 0 skipped; slot 0 is b=-1 padding.
		t.Errorf("expected all skipped, got %+v", got)
	}
	// Negative SPE skipped.
	neg := mana
	neg.BonusStat = [10]int{7, -1}
	neg.StatPercentEditor = [10]int64{-5000}
	if got := DecodeItemStats(neg, [5]float64{3}, true); len(got) != 0 {
		t.Errorf("negative SPE should skip: %+v", got)
	}

	// Poor/common quality and !hasRand skipped.
	common := mana
	common.OverallQualityID = 1
	if got := DecodeItemStats(common, [5]float64{3}, true); len(got) != 0 {
		t.Errorf("common quality should skip: %+v", got)
	}
	if got := DecodeItemStats(mana, [5]float64{3}, false); got != nil {
		t.Errorf("!hasRand should return nil, got %+v", got)
	}

	// Curve / squish IDs nonzero skip all stats.
	for _, mod := range []func(*ItemStatInput){
		func(i *ItemStatInput) { i.ItemSquishEraID = 1 },
		func(i *ItemStatInput) { i.PlayerLevelToItemLevelCurveID = 2 },
		func(i *ItemStatInput) { i.ItemLevelOffsetCurveID = 3 },
	} {
		in := mana
		mod(&in)
		if got := DecodeItemStats(in, [5]float64{3}, true); got != nil {
			t.Errorf("nonzero curve/squish ID should skip: %+v", got)
		}
	}

	// Duplicate stat type in two slots deduplicates keeping lowest slot index.
	dup := ItemStatInput{ItemLevel: 80, OverallQualityID: 2, InventoryType: 5,
		BonusStat:         [10]int{5, 5},
		StatPercentEditor: [10]int64{10000, 8000}}
	dgot := DecodeItemStats(dup, [5]float64{3}, true)
	if len(dgot) != 1 || dgot[0].SlotIndex != 0 || dgot[0].ValueInt != 3 {
		t.Errorf("duplicate stat dedupe = %+v, want one row from slot 0", dgot)
	}
}

func TestStatFilterTokensAndOptions(t *testing.T) {
	for raw, wantID := range map[string]int{
		"STAMINA": 7, "Stamina": 7, "strength": 4, "agility": 3, "intellect": 5, "spirit": 6,
		"crit": 32, "CRIT_RATING": 32, "crit_melee": 19, "crit_spell": 21,
		"hit": 31, "hit_rating": 31, "haste": 36, "expertise": 37,
		"attack_power": 38, "ap": 38, "spell_power": 45, "sp": 45, "armor_pen": 44,
		"mp5": 43, "mana_regen": 43, "resilience": 35, "mastery": 49, "versatility": 40,
		"defense": 12, "dodge": 13, "parry": 14, "block": 15,
		"spell_damage": 42, "spell_healing": 41, "fire_resist": 51, "nature_resist": 55,
		"arcane_resist": 56, "frost_resist": 52, "shadow_resist": 54,
	} {
		canon, id, ok := ResolveStatToken(raw)
		if !ok || id != wantID || canon != strings.ToLower(canon) {
			t.Errorf("ResolveStatToken(%q) = %q, %d, %v", raw, canon, id, ok)
		}
		if ids, present := StatFilterTokens()[strings.ToLower(raw)]; !present || !reflect.DeepEqual(ids, []int{wantID}) {
			t.Errorf("StatFilterTokens[%q] = %v", strings.ToLower(raw), ids)
		}
	}
	if _, _, ok := ResolveStatToken("banana"); ok {
		t.Error("unknown stat token banana must not resolve")
	}
	opts1, opts2 := FilterOptions(), FilterOptions()
	if !reflect.DeepEqual(opts1, opts2) || len(opts1) != len(canonicalStatFilters()) {
		t.Fatalf("FilterOptions not deterministic/complete: %d", len(opts1))
	}
	seen := map[string]bool{}
	for i, o := range opts1 {
		if seen[o.Token] {
			t.Errorf("duplicate option token %q", o.Token)
		}
		seen[o.Token] = true
		if i > 0 && opts1[i-1].Label > o.Label {
			t.Errorf("options not sorted by Label: %q before %q", opts1[i-1].Label, o.Label)
		}
	}
	if !strings.Contains(AllowedStatTokensText(), "stamina") || !strings.Contains(AllowedStatTokensText(), "crit") {
		t.Errorf("AllowedStatTokensText missing tokens: %s", AllowedStatTokensText())
	}
}
