package oracle

import (
	"reflect"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
	"github.com/ianweedlun/notthott/head/internal/pipeline/polestar"
)

// Owner ruling N1 (prep branch only): Questie NPC 89 ("Infernal") carries the
// inverted source range '51-50' while Polestar has the clean [51,60].
// parseLevelRange must reject a > b (never swap to [50,51]) so the NPC level
// ladder falls through to Polestar.
func TestParseLevelRangeInvertedRejected(t *testing.T) {
	cases := []struct {
		name           string
		in             string
		wantLo, wantHi int64
		wantOK         bool
	}{
		{"inverted NPC 89 questie typo", "51-50", 0, 0, false},
		{"ascending range", "50-51", 50, 51, true},
		{"single level unchanged", "50", 50, 50, true},
		{"empty", "", 0, 0, false},
		{"equal bounds single point allowed", "50-50", 50, 50, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lo, hi, ok := parseLevelRange(tc.in)
			if lo != tc.wantLo || hi != tc.wantHi || ok != tc.wantOK {
				t.Errorf("parseLevelRange(%q) = (%d, %d, %v), want (%d, %d, %v)",
					tc.in, lo, hi, ok, tc.wantLo, tc.wantHi, tc.wantOK)
			}
		})
	}
	// Malformed inputs stay not-ok (exact partial values are caller-ignored).
	for _, in := range []string{"abc", "51-", "50-"} {
		if _, _, ok := parseLevelRange(in); ok {
			t.Errorf("parseLevelRange(%q) ok = true, want false", in)
		}
	}
}

// questieRange mirrors the production caller in oracle.go: qRange is set
// only when parseLevelRange reports ok.
func questieRange(s string) []int64 {
	if lo, hi, ok := parseLevelRange(s); ok {
		return []int64{lo, hi}
	}
	return nil
}

func TestChooseNPCLevelInvertedQuestieFallsThroughToPolestar(t *testing.T) {
	// NPC 89: Questie '51-50' (rejected) + Polestar [51,60] -> Polestar wins.
	got, src := chooseNPCLevel(questieRange("51-50"), []int64{51, 60}, nil, 89, nil)
	if !reflect.DeepEqual(got, []int64{51, 60}) || src != polestar.Layer {
		t.Errorf("chooseNPCLevel NPC89 = (%v, %s), want ([51 60], %s)", got, src, polestar.Layer)
	}

	// Only the inverted Questie range and no fallback: no level chosen.
	got, src = chooseNPCLevel(questieRange("51-50"), nil, nil, 89, nil)
	if got != nil || src != "" {
		t.Errorf("chooseNPCLevel inverted-only = (%v, %q), want (nil, \"\")", got, src)
	}

	// Only the inverted Questie range plus an EG Link fallback: EG Link wins.
	got, src = chooseNPCLevel(questieRange("51-50"), nil, nil, 89, []int64{11, 13})
	if !reflect.DeepEqual(got, []int64{11, 13}) || src != eglink.Layer {
		t.Errorf("chooseNPCLevel inverted+eglink = (%v, %s), want ([11 13], %s)", got, src, eglink.Layer)
	}

	// Emission for NPC 89 after the fix: one Polestar base row [51,60], and
	// no Questie conflict row (the inverted range never became a qRange).
	b := newBuilder(DefaultTargetBuild)
	emitNPCLevel(b, 89, questieRange("51-50"), []int64{51, 60}, nil, nil)
	if len(b.stmts) != 1 || len(b.quals) != 0 {
		t.Fatalf("emitNPCLevel NPC89 = %d stmts/%d quals, want 1/0", len(b.stmts), len(b.quals))
	}
	if b.stmts[0].GUID != "npc:89:level:1" || b.stmts[0].ValueJSON != "[51,60]" || b.stmts[0].Layer != polestar.Layer {
		t.Errorf("npc89 base = %+v, want [51,60] on polestar layer", b.stmts[0])
	}
}
