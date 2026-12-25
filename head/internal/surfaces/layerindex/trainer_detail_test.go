package layerindex

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
)

func TestTrainerDetailRouteIsRegistered(t *testing.T) {
	found := false
	for _, r := range Routes() {
		if r.Pattern == "/trainers/{id}" {
			found = true
		}
	}
	if !found {
		t.Fatal("layerindex.Routes() does not register /trainers/{id}")
	}
}

func TestTrainerDetailVMRendersTrainerSurface(t *testing.T) {
	core := &oracle2.TrainerRecordCore{
		Availability: "available",
		Fields:       map[string]any{"npc_id": int64(927), "name": "Brother Wilhelm"},
		Missing:      []string{},
		Gaps:         []string{},
		Provenance: map[string]any{
			"name":       map[string]any{"layer": "oracle", "source": "oracle:npcs", "status": "available"},
			"recorded":   map[string]any{"layer": "world:eglink", "source": "oracle:trainers", "status": "available"},
			"annotation": map[string]any{"layer": "community:foreverdb", "source": "oracle:trainers", "status": "available"},
		},
		Layers: map[string]string{"world:eglink": "available", "annot:cjber": "available"},
		Attribution: map[string]string{
			"world:eglink": "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0.",
			"annot:cjber":  "Data from cjber SkillUp Forever & Tweaks Forever (GPL-3.0-or-later; CMaNGOS classic-db server-derived, low confidence).",
		},
		Recorded: map[string]any{
			"availability":    "available",
			"services_count":  1,
			"trainer_type":    int64(0),
			"tradeskill":      false,
			"sources_players": int64(3),
			"last_seen":       "2026-12-01",
			"positions": []map[string]any{
				{"ui_map": int64(37), "zone_id": nil, "zone_name": nil, "map_x": 0.5, "map_y": 0.25},
			},
			"services": []map[string]any{
				{
					"spell_id":      int64(20271),
					"name":          "Judgement",
					"rank_text":     "Rank 1",
					"level":         int64(4),
					"skill":         int64(184),
					"skill_rank":    int64(1),
					"costs_raw":     map[string]any{},
					"costs_decoded": []map[string]any{{"key": "4", "standing": nil, "copper": int64(20), "provenance": "raw_unmapped"}},
					"entry_sources": int64(3),
				},
			},
			"eg_pin": map[string]any{"build": "1.60.1.71542"},
		},
		ClassTrainer: map[string]any{
			"class":             "PALADIN",
			"trainer_index":     int64(2),
			"class_spell_count": int64(1),
			"confidence":        "server-derived, low confidence",
			"caveat":            "Class-level list: not per-NPC.",
			"spells": []map[string]any{
				{"spell_id": int64(20271), "name": "Judgement", "level": int64(4), "fee_copper": int64(100), "skill_line": int64(184)},
			},
		},
		TrainerSets: []map[string]any{
			{
				"set_id":     int64(7),
				"confidence": "server-derived, low confidence",
				"npcs":       []map[string]any{{"npc_id": int64(927), "name": "Brother Wilhelm"}},
				"recipes": []map[string]any{
					{"spell_id": int64(2259), "name": "Alchemy", "resolved": true, "fee_copper": int64(500), "required_base_skill": int64(60), "required_level": int64(10), "confidence": "server-derived, low confidence"},
				},
			},
		},
		Annotations: map[string]any{
			"abilities": []map[string]any{
				{"required_spell_id": int64(20271), "name": "Judgement", "derivation": "server", "confidence": "server-derived, low confidence"},
			},
		},
	}

	vm := buildTrainerDetailVM(927, core, oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 574280})
	vm.Meta = render.PageMeta{Title: vm.Name, Build: "1.60.1.71619", StatementCount: 574280}

	var buf bytes.Buffer
	if err := TrainerDetailPage(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render trainer detail: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		"Brother Wilhelm",
		`id="eg-recorded"`,
		`id="cjber-class"`,
		`id="cjber-sets"`,
		`id="cjber-abilities"`,
		"Recorded services (EG Link)",
		"Recorded positions",
		"UiMap #37",
		"(0.5000, 0.2500)",
		"Recorded costs",
		"[Judgement]",
		"Class spell list with level and fee",
		"Fee",
		"Set #7",
		"Alchemy",
		"Requires spell",
		"prov-drawer",
		"Where this came from",
		"/api/v1/trainers/927",
		"server-derived, low confidence",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("trainer detail HTML missing %q", want)
		}
	}
	// The trainer surface must not be the NPC record fields table.
	if strings.Contains(html, "Fields &amp; provenance") {
		t.Error("trainer detail rendered the NPC record fields table instead of the trainer surface")
	}
}

func TestTrainerDetailVMClassOnlyRendersHonestEmptyState(t *testing.T) {
	core := &oracle2.TrainerRecordCore{
		Availability: "partial",
		Fields:       map[string]any{"npc_id": int64(542), "name": "Califex of the Deep Wood"},
		Missing:      []string{"recorded_services"},
		Gaps:         []string{"eglink_trainer_not_recorded"},
		Provenance:   map[string]any{"name": map[string]any{"layer": "oracle", "source": "oracle:npcs", "status": "available"}},
		Layers:       map[string]string{"world:eglink": "missing", "annot:cjber": "available"},
		Attribution:  map[string]string{},
		ClassTrainer: map[string]any{
			"class":             "DRUID",
			"trainer_index":     int64(0),
			"class_spell_count": int64(1),
			"confidence":        "server-derived, low confidence",
			"spells":            []map[string]any{{"spell_id": int64(5176), "name": "Wrath", "level": int64(1), "fee_copper": int64(10), "skill_line": int64(574)}},
		},
	}
	vm := buildTrainerDetailVM(542, core, oracle2.BuildMeta{TargetBuild: "1.60.1.71619"})
	vm.Meta = render.PageMeta{Title: vm.Name, Build: "1.60.1.71619"}
	var buf bytes.Buffer
	if err := TrainerDetailPage(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	if !strings.Contains(html, "No EG Link recorded services for this trainer") {
		t.Error("class-only trainer missing honest EG empty state")
	}
	if !strings.Contains(html, "DRUID") || !strings.Contains(html, "[Wrath]") {
		t.Error("class-only trainer missing class trainer surface")
	}
}

func TestFormatTrainerSkillTextAndNumeric(t *testing.T) {
	cases := []struct {
		skill any
		rank  any
		want  string
	}{
		{"Cooking", int64(10), "Cooking (10)"},
		{"Engineering", nil, "Engineering"},
		{int64(184), int64(1), "184 (1)"},
		{nil, int64(10), "—"},
	}
	for _, tc := range cases {
		if got := formatTrainerSkill(tc.skill, tc.rank); got != tc.want {
			t.Errorf("formatTrainerSkill(%v, %v) = %q, want %q", tc.skill, tc.rank, got, tc.want)
		}
	}
}

func TestWriteTrainerLayerUnavailableDoesNotLeakErr(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/trainers/1430", nil)
	rec := httptest.NewRecorder()
	secretErr := errors.New(`sql: Scan error on column index 3, name "skill": converting driver.Value type string ("Cooking") to a int64: invalid syntax`)

	writeTrainerLayerUnavailable(rec, req, 1430, secretErr)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	body := rec.Body.String()
	for _, forbidden := range []string{"sql:", "Scan error", "driver.Value", "invalid syntax"} {
		if strings.Contains(body, forbidden) {
			t.Errorf("unavailable HTML leaked %q in body", forbidden)
		}
	}
	for _, want := range []string{"trainer_layer_unavailable", "oracle:trainers", "Trainer #1430"} {
		if !strings.Contains(body, want) {
			t.Errorf("unavailable HTML missing %q", want)
		}
	}
}
