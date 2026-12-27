package layerindex

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func TestTrainerDetailTypographyNoTinyTextAndProseMaxWidth(t *testing.T) {
	core := &oracle2.TrainerRecordCore{
		Availability: "available",
		Fields:       map[string]any{"npc_id": int64(11031), "name": "Humphry"},
		Missing:      []string{},
		Gaps:         []string{},
		Provenance: map[string]any{
			"name":     map[string]any{"layer": "oracle", "source": "oracle:npcs", "status": "available"},
			"recorded": map[string]any{"layer": "world:eglink", "source": "oracle:trainers", "status": "available"},
		},
		Layers: map[string]string{"world:eglink": "available", "annot:cjber": "available"},
		Attribution: map[string]string{
			"world:eglink": "Data from Efficient Games.",
			"annot:cjber":  "Data from cjber.",
		},
		Recorded: map[string]any{
			"availability":    "available",
			"services_count":  1,
			"trainer_type":    int64(2),
			"tradeskill":      true,
			"sources_players": int64(5),
			"last_seen":       "2026-12-01",
			"services": []map[string]any{
				{"spell_id": int64(2018), "name": "Blacksmithing", "rank_text": "Apprentice", "level": int64(5), "skill": int64(164), "entry_sources": int64(5)},
			},
			"eg_pin": map[string]any{"build": "1.60.1.71619"},
		},
		ClassTrainer: map[string]any{
			"class":             "WARRIOR",
			"trainer_index":     int64(1),
			"class_spell_count": int64(1),
			"confidence":        "server-derived, low confidence",
			"caveat":            "Class-level list: not per-NPC; individual trainers may offer a subset.",
			"spells": []map[string]any{
				{"spell_id": int64(6673), "name": "Battle Shout", "level": int64(1), "fee_copper": int64(10), "skill_line": int64(26)},
			},
		},
		TrainerSets: []map[string]any{
			{
				"set_id":     int64(42),
				"confidence": "server-derived, low confidence",
				"npcs": []map[string]any{
					{"npc_id": int64(11031), "name": "Humphry"},
					{"npc_id": int64(1383), "name": "Snarl"},
					{"npc_id": int64(2836), "name": "Brikk Keencraft"},
				},
				"recipes": []map[string]any{
					{"spell_id": int64(2660), "name": "Rough Sharpening Stone", "resolved": true, "fee_copper": int64(10), "required_base_skill": int64(1), "required_level": int64(1), "confidence": "server-derived, low confidence"},
				},
			},
		},
		Annotations: map[string]any{
			"abilities": []map[string]any{
				{"required_spell_id": int64(2018), "name": "Blacksmithing", "derivation": "server", "confidence": "server-derived, low confidence"},
			},
		},
	}

	vm := buildTrainerDetailVM(11031, core, oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001})
	vm.Meta = render.PageMeta{Title: vm.Name, Build: "1.60.1.71619", StatementCount: 863001}

	var buf bytes.Buffer
	if err := TrainerDetailPage(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render TrainerDetailPage: %v", err)
	}
	html := buf.String()

	doc := semtest.ParseHTML(t, html)
	mainHTML, err := doc.Find("main").Html()
	if err != nil {
		t.Fatalf("extract <main> HTML: %v", err)
	}
	if strings.Contains(mainHTML, "text-[11px]") {
		t.Fatalf("rendered <main> HTML must not contain text-[11px]")
	}

	var foundBuild, foundConfidence, foundSummary, foundDrawerBox bool
	doc.Find("span").Each(func(_ int, s *goquery.Selection) {
		txt := strings.TrimSpace(s.Text())
		cls, _ := s.Attr("class")
		if strings.HasPrefix(txt, "Build 1.60.1.71619") {
			foundBuild = true
			if !strings.Contains(cls, "text-xs") || !strings.Contains(cls, "text-base-content/80") {
				t.Errorf("Build span class = %q, want text-xs and text-base-content/80", cls)
			}
		}
		if txt == "(server-derived, low confidence)" {
			if s.Parent().Is("h3") {
				foundConfidence = true
				if !strings.Contains(cls, "text-xs") || !strings.Contains(cls, "text-base-content/80") {
					t.Errorf("Set confidence span class = %q, want text-xs and text-base-content/80", cls)
				}
			}
		}
	})
	if !foundBuild {
		t.Error("Build span not found")
	}
	if !foundConfidence {
		t.Error("Set confidence span not found")
	}

	doc.Find("details.prov-drawer > summary").Each(func(_ int, s *goquery.Selection) {
		if strings.TrimSpace(s.Text()) == "Where this came from" {
			foundSummary = true
			cls, _ := s.Attr("class")
			if !strings.Contains(cls, "text-xs") {
				t.Errorf("provenance summary class = %q, want text-xs", cls)
			}
		}
	})
	if !foundSummary {
		t.Error("Where this came from summary not found")
	}

	doc.Find("details.prov-drawer > div").Each(func(_ int, s *goquery.Selection) {
		foundDrawerBox = true
		cls, _ := s.Attr("class")
		if !strings.Contains(cls, "text-xs") {
			t.Errorf("provenance drawer div class = %q, want text-xs", cls)
		}
	})
	if !foundDrawerBox {
		t.Error("provenance drawer div not found")
	}

	var foundServicesProse, foundCaveat, foundCoset bool
	doc.Find("p").Each(func(_ int, s *goquery.Selection) {
		txt := strings.TrimSpace(s.Text())
		cls, _ := s.Attr("class")
		if strings.HasPrefix(txt, "Services observed by") {
			foundServicesProse = true
			if !strings.Contains(cls, "max-w-[65ch]") {
				t.Errorf("services prose <p> class = %q, want max-w-[65ch]", cls)
			}
		}
		if strings.Contains(txt, "Class-level list: not per-NPC") {
			foundCaveat = true
			if !strings.Contains(cls, "max-w-[65ch]") {
				t.Errorf("class caveat <p> class = %q, want max-w-[65ch]", cls)
			}
		}
		if strings.HasPrefix(txt, "Co-set trainer NPCs:") {
			foundCoset = true
			if !strings.Contains(cls, "max-w-sm") {
				t.Errorf("co-set NPCs <p> class = %q, want max-w-sm", cls)
			}
		}
	})
	if !foundServicesProse || !foundCaveat || !foundCoset {
		t.Errorf("missing expected prose <p>: services=%v caveat=%v coset=%v", foundServicesProse, foundCaveat, foundCoset)
	}

	if got := doc.Find(`script[src="/embed/tooltips.js"]`).Length(); got != 1 {
		t.Errorf("tooltips.js script count = %d, want 1", got)
	}
	if got := doc.Find(`a[data-notthott]`).Length(); got < 4 {
		t.Errorf("data-notthott links count = %d, want >= 4", got)
	}
}

func TestTrainerNotFoundTypographyNoTinyText(t *testing.T) {
	var buf bytes.Buffer
	meta := render.PageMeta{Title: "Trainer not available", Build: "1.60.1.71619", StatementCount: 863001}
	if err := TrainerNotFoundPage(meta, 999999).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render TrainerNotFoundPage: %v", err)
	}
	doc := semtest.ParseHTML(t, buf.String())
	mainHTML, err := doc.Find("main").Html()
	if err != nil {
		t.Fatalf("extract <main> HTML: %v", err)
	}
	if strings.Contains(mainHTML, "text-[11px]") {
		t.Fatalf("TrainerNotFoundPage <main> HTML must not contain text-[11px]")
	}
}
