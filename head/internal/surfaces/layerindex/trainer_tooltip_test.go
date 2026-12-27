package layerindex

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

var (
	supportedHrefRE = regexp.MustCompile(`^/(npcs|quests|objects|spells|items)/(\d+)$`)
	supportedAttrRE = regexp.MustCompile(`^(item|spell|quest|npc|object):[0-9]+$`)
)

func hrefSegmentToKind(seg string) string {
	switch seg {
	case "npcs":
		return "npc"
	case "quests":
		return "quest"
	case "objects":
		return "object"
	case "spells":
		return "spell"
	case "items":
		return "item"
	default:
		return ""
	}
}

func assertMainTooltipLinks(t *testing.T, html string, minCovered int) int {
	t.Helper()
	doc := semtest.ParseHTML(t, html)
	covered := 0
	doc.Find("main a").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		dn, hasDN := s.Attr("data-notthott")
		if m := supportedHrefRE.FindStringSubmatch(href); m != nil {
			want := hrefSegmentToKind(m[1]) + ":" + m[2]
			if !hasDN || dn != want {
				t.Errorf("supported link href=%q data-notthott=%q (has=%v), want %q", href, dn, hasDN, want)
			}
			covered++
			return
		}
		if hasDN {
			t.Errorf("non-supported link href=%q must not carry data-notthott (got %q)", href, dn)
		}
	})
	doc.Find("a[data-notthott]").Each(func(_ int, s *goquery.Selection) {
		dn, _ := s.Attr("data-notthott")
		if !supportedAttrRE.MatchString(dn) {
			t.Errorf("invalid data-notthott attribute %q", dn)
		}
	})
	if covered < minCovered {
		t.Errorf("covered supported links in <main> = %d, want >= %d", covered, minCovered)
	}
	return covered
}

func TestTrainerDetailTooltipsAndScript(t *testing.T) {
	core := &oracle2.TrainerRecordCore{
		Availability: "available",
		Fields:       map[string]any{"npc_id": int64(927), "name": "Brother Wilhelm"},
		Layers:       map[string]string{"world:eglink": "available", "annot:cjber": "available"},
		Recorded: map[string]any{
			"availability":    "available",
			"services_count":  2,
			"trainer_type":    int64(0),
			"tradeskill":      false,
			"sources_players": int64(3),
			"last_seen":       "2026-12-01",
			"services": []map[string]any{
				{"spell_id": int64(20271), "name": "Judgement", "rank_text": "Rank 1", "level": int64(4), "skill": int64(184), "entry_sources": int64(3)},
				{"spell_id": int64(99999), "name": "", "rank_text": "", "level": int64(10), "skill": int64(184), "entry_sources": int64(1)},
			},
			"eg_pin": map[string]any{"build": "1.60.1.71619"},
		},
		ClassTrainer: map[string]any{
			"class":             "PALADIN",
			"trainer_index":     int64(2),
			"class_spell_count": int64(1),
			"confidence":        "server-derived, low confidence",
			"spells": []map[string]any{
				{"spell_id": int64(19740), "name": "Blessing of Might", "level": int64(4), "fee_copper": int64(100), "skill_line": int64(184)},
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
				{"required_spell_id": int64(635), "name": "Holy Light", "derivation": "server", "confidence": "server-derived, low confidence"},
			},
		},
	}

	vm := buildTrainerDetailVM(927, core, oracle2.BuildMeta{TargetBuild: "1.60.1.71619", StatementCount: 863001})
	vm.Meta = render.PageMeta{Title: vm.Name, Build: "1.60.1.71619", StatementCount: 863001}

	var buf bytes.Buffer
	if err := TrainerDetailPage(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render TrainerDetailPage: %v", err)
	}
	html := buf.String()

	// 1 /npcs/927 + 2 Services + 1 ClassSpells + 1 TrainerSets + 1 Abilities = 6 supported links.
	// Co-set /trainers/927 link must NOT carry data-notthott.
	assertMainTooltipLinks(t, html, 6)

	doc := semtest.ParseHTML(t, html)
	if n := doc.Find(`script[src="/embed/tooltips.js"][defer]`).Length(); n != 1 {
		t.Errorf("TrainerDetailPage tooltips.js script count = %d, want 1", n)
	}
	if n := strings.Count(html, `<script src="/embed/tooltips.js" defer>`); n != 1 {
		t.Errorf("TrainerDetailPage literal script count = %d, want 1", n)
	}
	if n := doc.Find(`a[href="/trainers/927"][data-notthott]`).Length(); n != 0 {
		t.Errorf("co-set /trainers/927 link must not carry data-notthott")
	}
}

func TestTrainerNotFoundTooltipsAndScript(t *testing.T) {
	meta := render.PageMeta{Title: "Trainer #999999", Build: "1.60.1.71619", StatementCount: 863001}
	var buf bytes.Buffer
	if err := TrainerNotFoundPage(meta, 999999).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render TrainerNotFoundPage: %v", err)
	}
	html := buf.String()
	assertMainTooltipLinks(t, html, 1)
	if n := strings.Count(html, `<script src="/embed/tooltips.js" defer>`); n != 1 {
		t.Errorf("TrainerNotFoundPage script count = %d, want 1", n)
	}
}

func TestTrainersIndexFullPageAndPartialScriptCount(t *testing.T) {
	store := newLayerStore()
	rec := layerGet(handleTrainers, store, "/trainers")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /trainers status = %d, want 200", rec.Code)
	}
	fullHTML := rec.Body.String()
	assertMainTooltipLinks(t, fullHTML, 0)

	doc := semtest.ParseHTML(t, fullHTML)
	if n := doc.Find(`script[src="/embed/tooltips.js"][defer]`).Length(); n != 1 {
		t.Errorf("LayerPage(/trainers) tooltips.js script count = %d, want 1", n)
	}
	if n := strings.Count(fullHTML, `<script src="/embed/tooltips.js" defer>`); n != 1 {
		t.Errorf("LayerPage(/trainers) literal script count = %d, want 1", n)
	}

	// Render HTMX partial directly: must have 0 <script> tags.
	vm := IndexVM{
		Kind:       "trainers",
		NameHeader: "Trainer",
		Headers:    []string{"Type", "Services"},
		Rows: []IndexRow{
			{ID: 1430, Href: "/trainers/1430", Name: "Tomas", Cells: []string{"cooking", "3"}},
		},
		Total: 1, Start: 1, End: 1,
	}
	var pbuf bytes.Buffer
	if err := BrowseResults(vm).Render(context.Background(), &pbuf); err != nil {
		t.Fatalf("render BrowseResults partial: %v", err)
	}
	partialHTML := pbuf.String()
	if strings.Contains(partialHTML, "<script") || strings.Contains(partialHTML, "/embed/tooltips.js") {
		t.Errorf("BrowseResults HTMX partial must contain 0 script tags, got: %s", partialHTML)
	}
}
