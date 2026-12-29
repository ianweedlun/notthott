package askengine

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// Amended 2026-12-29 under orchestrator amendment grant t_63ed5b39: copy
// assertions updated to the rules-v1.6 honest headline; must still distinguish
// trainer_not_found (0 trainers) from ambiguous/unknown entity.
func TestTrainerHeadlineDistinguishesUnrecordedFromUnknown(t *testing.T) {
	for _, tc := range []struct {
		reason             string
		entity             *Entity
		main, bodyContains string
	}{
		{"trainer_not_found", &Entity{Kind: "spell", ID: 42001, Name: "Sample Spell"}, "No trainers or item learn sources held for Sample Spell", "#42001"},
		{"spell_not_found", nil, "No such spell", "No spell matches"},
	} {
		main, body := trainersHeadline(Response{Status: "not_found", Intent: "trainers.taught_by", Reason: tc.reason, Entity: tc.entity})
		if main != tc.main || !strings.Contains(body, tc.bodyContains) {
			t.Errorf("%s: headline/body = %q / %q", tc.reason, main, body)
		}
		if strings.Contains(main+body, "15 trainers") || strings.Contains(main+body, "not a complete trainer list") || strings.Contains(main+body, "held trainer export") {
			t.Errorf("%s: retired prose leaked: %q / %q", tc.reason, main, body)
		}
	}
}

// Amended 2026-12-29 under grant t_63ed5b39: the old description() pinned the
// retired "7 trainers and 31 spells / not a complete trainer list" copy. The
// test now pins that trainer_not_found stays distinct from ambiguous and that
// scope numbers never return as user-facing prose.
func TestTrainerExportCoverageDescription(t *testing.T) {
	main, body := trainersHeadline(Response{
		Status: "not_found", Intent: "trainers.taught_by", Reason: "trainer_not_found",
		Entity: &Entity{Kind: "spell", ID: 42001, Name: "Sample Spell"},
		Fields: map[string]any{"trainer_export_scope": trainerExportCoverage{Trainers: 7, Spells: 31}},
	})
	if !strings.Contains(main, "No trainers or item learn sources held for Sample Spell") {
		t.Fatalf("not_found headline = %q", main)
	}
	if !strings.Contains(body, "#42001") {
		t.Fatalf("not_found body must name the spell id: %q", body)
	}
	for _, banned := range []string{"7 trainers and 31 spells", "15 trainers and 703 spells", "not a complete trainer list"} {
		if strings.Contains(main+" "+body, banned) {
			t.Fatalf("retired scope prose %q leaked: %q / %q", banned, main, body)
		}
	}
	ambMain, _ := trainersHeadline(Response{Status: "ambiguous", Intent: "trainers.taught_by", Query: "Frostbolt"})
	if ambMain != "Ambiguous spell" || ambMain == main {
		t.Fatalf("ambiguous headline = %q (must differ from not_found %q)", ambMain, main)
	}
}

func TestTrainerNPCIDsDedupeAcrossSources(t *testing.T) {
	rows := []expandTrainerRow{
		{NPCID: 8, Layer: "first"}, {NPCID: 3, Layer: "first"},
		{NPCID: 8, Layer: "first"}, {NPCID: 8, Layer: "second"}, {NPCID: 3, Layer: "second"},
	}
	if got := trainerNPCIDs(rows); !slices.Equal(got, []int64{3, 8}) {
		t.Fatalf("trainer IDs = %v", got)
	}
}

type trainerCoverageStore struct {
	memStore
}

func (s *trainerCoverageStore) QueryTrainersTaughtBy(_ context.Context, rec *RecordData) (*Response, error) {
	return &Response{Status: "answered", Intent: "trainers.taught_by", Entity: &Entity{ID: rec.ID}}, nil
}

func TestTrainerNamedRankPreservesFullSpellName(t *testing.T) {
	rec := func(id int64, rank string) *RecordData {
		return &RecordData{Kind: "spell", ID: id, Name: "Light of the Vale", Fields: map[string]any{"subtext": rank}}
	}
	store := &trainerCoverageStore{memStore{records: map[string]map[int64]*RecordData{"spell": {1: rec(1, "Rank 1"), 2: rec(2, "Rank 2"), 3: rec(3, "Rank 3"), 4: rec(4, "Rank 3")}}}}
	for _, tc := range []struct {
		frag, status string
		id           int64
	}{
		{"Light of the Vale rank 1", "answered", 1},
		{"Light of the Vale Rank 2", "answered", 2},
		{"Light of the Vale rank 3", "ambiguous", 0},
		{"Light of the Vale rank 4", "not_found", 0},
	} {
		got := trainerTaughtByAnswer(context.Background(), store, tc.frag)
		if got.Status != tc.status || (tc.id != 0 && (got.Entity == nil || got.Entity.ID != tc.id)) {
			t.Errorf("%q: status=%q entity=%+v; want %q id=%d", tc.frag, got.Status, got.Entity, tc.status, tc.id)
		}
	}
}
