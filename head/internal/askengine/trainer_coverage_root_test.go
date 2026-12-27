package askengine

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestTrainerHeadlineDistinguishesUnrecordedFromUnknown(t *testing.T) {
	for _, tc := range []struct {
		reason             string
		entity             *Entity
		main, bodyContains string
	}{
		{"trainer_not_found", &Entity{Kind: "spell", ID: 42001, Name: "Sample Spell"}, "No recorded trainers for Sample Spell in held trainer export", "#42001"},
		{"spell_not_found", nil, "No such spell", "No spell matches"},
	} {
		main, body := trainersHeadline(Response{Status: "not_found", Intent: "trainers.taught_by", Reason: tc.reason, Entity: tc.entity})
		if main != tc.main || !strings.Contains(body, tc.bodyContains) {
			t.Errorf("%s: headline/body = %q / %q", tc.reason, main, body)
		}
	}
}

func TestTrainerExportCoverageDescription(t *testing.T) {
	c := trainerExportCoverage{Trainers: 7, Spells: 31}
	if got := c.description(); !strings.Contains(got, "7 trainers and 31 spells") || !strings.Contains(got, "not a complete trainer list") {
		t.Fatalf("coverage = %q", got)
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
