package askengine

import (
	"strings"
	"testing"
)

func TestTrainersHeadlineNamesClientItemSourceAndRecordedTrainers(t *testing.T) {
	resp := Response{
		Status: "answered",
		Intent: "trainers.taught_by",
		Entity: &Entity{Kind: "spell", ID: 116, Name: "Frostbolt", Href: "/spells/116"},
		Fields: map[string]any{
			"recorded_count": 2,
			"trainer_export_scope": trainerExportCoverage{
				Trainers: 15, Spells: 703, Layer: "world:eglink", Build: "1.60.1.71542",
			},
			"learned_from_items": []map[string]any{
				{"item_id": int64(3090), "name": "Tome of Frostbolt", "href": "/items/3090", "required_level": int64(4)},
			},
			"learned_from_items_total": 1,
		},
		View: &ViewPayload{Kind: "trainers_taught_by", Rows: []map[string]any{
			{"npc_id": int64(3047), "name": "Archmage Shymm", "href": "/npcs/3047"},
			{"npc_id": int64(4568), "name": "Anastasia Hartwell", "href": "/npcs/4568"},
		}},
	}
	main, body := trainersHeadline(resp)
	if !strings.Contains(main, "Tome of Frostbolt (item 3090)") {
		t.Errorf("main must name Tome of Frostbolt (item 3090): %q", main)
	}
	if !strings.Contains(main, "2 recorded trainer(s)") {
		t.Errorf("main must name the recorded trainer count: %q", main)
	}
	for _, want := range []string{
		"Tome of Frostbolt (item 3090)",
		"client:ItemXItemEffect+ItemEffect TriggerType=6, build 1.60.1.71619",
		"Recorded trainer NPCs (world:eglink trainers.json; partial crowd-sourced slice, not a complete trainer list)",
		"Archmage Shymm (#3047)",
		"Anastasia Hartwell (#4568)",
		"15 trainers and 703 spells",
		"world:eglink · build 1.60.1.71542",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q: %q", want, body)
		}
	}
	// Never label the crowd-sourced trainer export as ForeverDB.net.
	if strings.Contains(strings.ToLower(main+body), "foreverdb.net") {
		t.Errorf("headline must not name ForeverDB.net: %q / %q", main, body)
	}
}

// Round-tripped fields (JSON decode: []any + float64 ids) must project the same.
func TestTrainersHeadlineItemSourceRoundTrippedShape(t *testing.T) {
	resp := Response{
		Status: "answered",
		Intent: "trainers.taught_by",
		Entity: &Entity{Kind: "spell", ID: 116, Name: "Frostbolt"},
		Fields: map[string]any{
			"recorded_count": float64(0),
			"learned_from_items": []any{
				map[string]any{"item_id": float64(3090), "name": "Tome of Frostbolt"},
			},
		},
	}
	main, body := trainersHeadline(resp)
	if !strings.Contains(main, "Tome of Frostbolt (item 3090) teaches Frostbolt (client item source)") {
		t.Errorf("item-only main = %q", main)
	}
	if !strings.Contains(body, "No recorded trainer NPC rows for this spell in the held trainer export.") {
		t.Errorf("item-only body = %q", body)
	}
}

func TestTrainerCoverageDescriptionCarriesLayerBuild(t *testing.T) {
	c := trainerExportCoverage{Trainers: 15, Spells: 703, Layer: "world:eglink", Build: "1.60.1.71542"}
	got := c.description()
	for _, want := range []string{"15 trainers and 703 spells", "not a complete trainer list", "world:eglink · build 1.60.1.71542", "not a client-verified complete class-trainer census"} {
		if !strings.Contains(got, want) {
			t.Errorf("description missing %q: %q", want, got)
		}
	}
}

func TestParseSpellRankResolvesRankNumbers(t *testing.T) {
	for _, tc := range []struct {
		in   string
		name string
		rank int
	}{
		{"Frostbolt rank 1", "Frostbolt", 1},
		{"Frostbolt rank 2", "Frostbolt", 2},
		{"Frostbolt rank 3", "Frostbolt", 3},
		{"Frostbolt r2", "Frostbolt", 2},
	} {
		name, rank, ok := parseSpellRank(tc.in)
		if !ok || name != tc.name || rank != tc.rank {
			t.Errorf("parseSpellRank(%q) = %q,%d,%v; want %q,%d,true", tc.in, name, rank, ok, tc.name, tc.rank)
		}
	}
	if _, _, ok := parseSpellRank("Frostbolt"); ok {
		t.Errorf("bare name should not parse as a rank fragment")
	}
}
