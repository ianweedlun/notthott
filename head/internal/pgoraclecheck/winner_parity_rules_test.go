package pgoraclecheck

import (
	"sort"
	"testing"
)

func TestWinnerCandidateLessPrefersNonBlankDespiteGuid(t *testing.T) {
	// Blank string carries lexicographically smaller guid (and even a preferred
	// rank in one case) yet non-blank must win under 001's preference order.
	cands := []winnerCandidate{
		newWinnerCandidate("object", "name", "object:1:name:0-blank", "normal", `"   "`, "client"),
		newWinnerCandidate("object", "name", "object:1:name:9-real", "normal", `"Crate of Supplies"`, "world:questie"),
	}
	sort.Slice(cands, func(i, j int) bool { return winnerCandidateLess(cands[i], cands[j]) })
	if cands[0].valText != `"Crate of Supplies"` {
		t.Fatalf("expected non-blank winner, got %s", cands[0].valText)
	}

	// Exact JSON type awareness: string "0" is NOT blank, numeric 0 is not a string.
	if w := winnerBlankStringWeight(mustDecode(t, `"0"`)); w != 0 {
		t.Errorf(`blank weight for JSON string "0" = %d, want 0`, w)
	}
	if w := winnerBlankStringWeight(mustDecode(t, `0`)); w != 0 {
		t.Errorf("blank weight for JSON number 0 = %d, want 0", w)
	}
	if w := winnerBlankStringWeight(mustDecode(t, `""`)); w != 1 {
		t.Errorf(`blank weight for "" = %d, want 1`, w)
	}
}

func TestWinnerCandidateLessPrefersValidNPCLevelRange(t *testing.T) {
	cands := []winnerCandidate{
		newWinnerCandidate("npc", "level", "npc:89:level:1", "normal", `[51, 50]`, "world:questie"),
		newWinnerCandidate("npc", "level", "npc:89:level:z-valid", "normal", `[51, 60]`, "world:polestar"),
	}
	// Without weight, 'npc:89:level:1' sorts first by guid and picks [51,50].
	sort.Slice(cands, func(i, j int) bool { return winnerCandidateLess(cands[i], cands[j]) })
	if cands[0].valText != `[51, 60]` {
		t.Fatalf("expected [51, 60] to beat inverted [51, 50] despite guid, got %s", cands[0].valText)
	}

	// Type-aware guards: strings that look numeric ("50") are NOT JSON numbers;
	// non-array and wrong-length values get weight 1 and never panic.
	for _, bad := range []string{`"50"`, `"[51, 60]"`, `["50", "60"]`, `[60, "50"]`, `[51]`, `[51, 60, 70]`, `{"min": 51}`} {
		c := newWinnerCandidate("npc", "level", "g", "normal", bad, "l")
		if c.npcLevelWeight != 1 {
			t.Errorf("npcLevelWeight for %s = %d, want 1", bad, c.npcLevelWeight)
		}
	}
	// Scientific-notation numbers decode as json.Number and compare exactly.
	if c := newWinnerCandidate("npc", "level", "g", "normal", `[5.1e1, 6e1]`, "l"); c.npcLevelWeight != 0 {
		t.Errorf("scientific-notation valid range got weight %d, want 0", c.npcLevelWeight)
	}
	// Non-npc level properties never get the npc.level penalty.
	if c := newWinnerCandidate("quest", "level", "g", "normal", `[51]`, "l"); c.npcLevelWeight != 0 {
		t.Errorf("quest level must not receive npc.level weight, got %d", c.npcLevelWeight)
	}
	// After weights tie, rank DESC then guid ASC still applies.
	a := newWinnerCandidate("npc", "level", "npc:1:level:a", "normal", `[10, 20]`, "l1")
	b := newWinnerCandidate("npc", "level", "npc:1:level:b", "preferred", `[10, 20]`, "l2")
	if !winnerCandidateLess(b, a) {
		t.Error("expected rank DESC preferred to win when weights tie")
	}
}

func TestWinnerCandidateNegativeMoneyExclusion(t *testing.T) {
	if !winnerCandidateExcluded("quest", "money", "-200000") {
		t.Error("negative numeric quest.money must be excluded")
	}
	if !winnerCandidateExcluded("quest", "money", "-9007199254740993") {
		t.Error("large negative integer money (beyond float64 exact int) must be excluded")
	}
	for _, okVal := range []string{"0", "100", `"-300"`, `"0"`, `"abc"`} {
		if winnerCandidateExcluded("quest", "money", okVal) {
			t.Errorf("value %s must NOT be excluded as negative numeric money", okVal)
		}
	}
	if winnerCandidateExcluded("item", "sell_price", "-5") {
		t.Error("negative money filter must apply only to kind='quest' property='money'")
	}

	// End-to-end exclusion + sort: only the non-negative candidate survives and
	// wins despite a larger guid; a group with only negative money has no winner.
	group := []winnerCandidate{}
	for _, v := range []struct{ guid, val string }{
		{"quest:1:money:1", "-300000"},
		{"quest:1:money:9", "5000"},
	} {
		if !winnerCandidateExcluded("quest", "money", v.val) {
			group = append(group, newWinnerCandidate("quest", "money", v.guid, "normal", v.val, "l"))
		}
	}
	sort.Slice(group, func(i, j int) bool { return winnerCandidateLess(group[i], group[j]) })
	if len(group) != 1 || group[0].valText != "5000" {
		t.Fatalf("expected only non-negative 5000 candidate to survive, got %+v", group)
	}
}

func mustDecode(t *testing.T, s string) any {
	t.Helper()
	v, ok := decodeWinnerValueJSON(s)
	if !ok {
		t.Fatalf("decode failed: %s", s)
	}
	return v
}
