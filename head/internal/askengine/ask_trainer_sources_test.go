package askengine

import (
	"encoding/json"
	"strings"
	"testing"
)

// Amended 2026-12-29 under orchestrator amendment grant t_63ed5b39 (rules v1.6):
// the old expectations pinned the measured-wrong 15-trainer EG slice, the
// source-less Tome of Frostbolt (3090) headline, and the `15 trainers and 703
// spells / not a complete trainer list` prose. The test now proves the
// reference-backed 116 answer and the source-backed item learn path, and that
// the retired scope prose never returns to user-facing main/body.
func TestTrainersHeadlineNamesClientItemSourceAndRecordedTrainers(t *testing.T) {
	resp := Response{
		Status: "answered",
		Intent: "trainers.taught_by",
		Entity: &Entity{Kind: "spell", ID: 116, Name: "Frostbolt", Href: "/spells/116"},
		Fields: map[string]any{
			"recorded_count": 26,
			"trainer_synthesis": map[string]any{
				"exact_layer":            "annot:foreverfraddons",
				"exact_build":            "1.60.1.71542",
				"slice_build":            "2026-12-29",
				"attribution":            "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
				"trainer_count":          float64(26),
				"per_npc_recorded_count": float64(26),
				"eg_observed_count":      float64(2),
			},
			"eg_observed_count": 2,
			"trainer_export_scope": trainerExportCoverage{
				Trainers: 1700, Spells: 1600, Layer: "oracle:synth-trainer", Build: "1.60.1.71619",
			},
			"learned_from_items":       []map[string]any{},
			"learned_from_items_total": 0,
		},
		View: &ViewPayload{Kind: "trainers_taught_by", Rows: []map[string]any{
			{"npc_id": int64(3047), "name": "Archmage Shymm", "href": "/npcs/3047", "zone_name": "Orgrimmar"},
			{"npc_id": int64(331), "name": "Maginor Dumas", "href": "/npcs/331", "zone_name": "Stormwind City"},
		}},
	}
	main, body := trainersHeadline(resp)
	if main != "26 recorded trainers teach Frostbolt" {
		t.Errorf("main = %q, want recorded-trainer lead", main)
	}
	for _, want := range []string{
		"26 recorded per-NPC trainer rows",
		"annot:foreverfraddons",
		"build 1.60.1.71542",
		"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
		"2 corroborated by world:eglink observed rows",
		"Archmage Shymm (#3047, Orgrimmar)",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q: %q", want, body)
		}
	}
	for _, banned := range []string{
		"15 trainers and 703 spells", "not a complete trainer list",
		"tome of frostbolt", "/items/3090", "foreverdb.net", "wowhead",
	} {
		if strings.Contains(strings.ToLower(main+" "+body), banned) {
			t.Errorf("user-facing headline/body must not contain %q: %q / %q", banned, main, body)
		}
	}

	// Source-backed item learn source (held acquisition evidence + non-obsolete
	// ItemClass) still leads as an item source.
	itemResp := Response{
		Status: "answered",
		Intent: "trainers.taught_by",
		Entity: &Entity{Kind: "spell", ID: 900, Name: "Frostbolt"},
		Fields: map[string]any{
			"recorded_count": 0,
			"learned_from_items": []map[string]any{
				{"item_id": int64(4000), "name": "Source-Backed Tome", "href": "/items/4000", "required_level": int64(4)},
			},
			"learned_from_items_total": 1,
		},
	}
	main, body = trainersHeadline(itemResp)
	if main != "Source-Backed Tome (item 4000) teaches Frostbolt (client item source, source-backed)" {
		t.Errorf("source-backed item main = %q", main)
	}
	for _, want := range []string{
		"Source-backed client item learn source (client:ItemXItemEffect+ItemEffect TriggerType=6, build 1.60.1.71619)",
		"Source-Backed Tome (item 4000)",
		"No trainer rows held for this spell.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("source-backed item body missing %q: %q", want, body)
		}
	}
}

// Round-tripped fields (JSON decode: []any + float64 ids) must project the same.
func TestTrainersHeadlineItemSourceRoundTrippedShape(t *testing.T) {
	resp := Response{
		Status: "answered",
		Intent: "trainers.taught_by",
		Entity: &Entity{Kind: "spell", ID: 900, Name: "Frostbolt"},
		Fields: map[string]any{
			"recorded_count": float64(0),
			"learned_from_items": []any{
				map[string]any{"item_id": float64(4000), "name": "Source-Backed Tome"},
			},
		},
	}
	main, body := trainersHeadline(resp)
	if !strings.Contains(main, "Source-Backed Tome (item 4000) teaches Frostbolt (client item source, source-backed)") {
		t.Errorf("item-only main = %q", main)
	}
	if !strings.Contains(body, "No trainer rows held for this spell.") {
		t.Errorf("item-only body = %q", body)
	}
	if strings.Contains(main+body, "15 trainers and 703 spells") || strings.Contains(main+body, "not a complete trainer list") {
		t.Errorf("retired scope prose leaked: %q / %q", main, body)
	}
	// A source-less item must never reach this projection; an empty item list
	// with 0 trainers renders the honest empty headline.
	empty := Response{
		Status: "answered",
		Intent: "trainers.taught_by",
		Entity: &Entity{Kind: "spell", ID: 901, Name: "Sample"},
		Fields: map[string]any{"recorded_count": float64(0), "learned_from_items": []any{}},
	}
	emain, _ := trainersHeadline(empty)
	if !strings.Contains(emain, "No trainers or item learn sources held for Sample") {
		t.Errorf("empty headline = %q", emain)
	}
}

// Amended 2026-12-29 under grant t_63ed5b39: trainerExportCoverage is
// structured metadata only (description() was retired), so this unit test now
// pins that the old prose is absent from the structured value and from any
// headline that carries the scope field.
func TestTrainerCoverageDescriptionCarriesLayerBuild(t *testing.T) {
	c := trainerExportCoverage{Trainers: 15, Spells: 703, Layer: "world:eglink", Build: "1.60.1.71542"}
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, banned := range []string{"15 trainers and 703 spells", "not a complete trainer list"} {
		if strings.Contains(string(b), banned) {
			t.Errorf("structured scope metadata carries retired prose %q: %s", banned, b)
		}
	}
	resp := Response{
		Status: "answered", Intent: "trainers.taught_by",
		Entity: &Entity{Kind: "spell", ID: 902, Name: "Sample Spell"},
		Fields: map[string]any{"recorded_count": 1, "trainer_export_scope": c},
		View:   &ViewPayload{Kind: "trainers_taught_by", Rows: []map[string]any{{"npc_id": int64(5), "name": "Trainer"}}},
	}
	main, body := trainersHeadline(resp)
	for _, banned := range []string{"15 trainers and 703 spells", "not a complete trainer list"} {
		if strings.Contains(main+" "+body, banned) {
			t.Errorf("headline surfaced retired scope prose %q: %q / %q", banned, main, body)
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
