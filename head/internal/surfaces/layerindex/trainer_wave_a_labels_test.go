package layerindex

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

var testSkillNames = map[int64]string{171: "Alchemy", 164: "Blacksmithing", 129: "First Aid", 165: "Leatherworking"}

func TestTrainerSkillLineLabelNeverBareDigits(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{int64(6), "Class spell"},
		{int64(8), "Class spell"},
		{int64(237), "Class spell"},
		{int64(171), "Alchemy"},
		{int64(164), "Blacksmithing"},
		{int64(129), "First Aid"},
		{int64(9999), "Class spell"},
		{int64(0), "—"},
		{nil, "—"},
		{"171", "Alchemy"},
		{"6", "Class spell"},
		{"Cooking", "Cooking"},
		{"", "—"},
	}
	for _, tc := range cases {
		got := trainerSkillLineLabelWithNames(tc.in, testSkillNames)
		if got != tc.want {
			t.Errorf("trainerSkillLineLabel(%v) = %q, want %q", tc.in, got, tc.want)
		}
		if isAllDigits(strings.TrimSpace(got)) {
			t.Errorf("trainerSkillLineLabel(%v) = %q is bare digit-only", tc.in, got)
		}
	}
	for _, id := range []int64{6, 8, 237, 171, 9999} {
		if got := trainerSkillLineLabelForIDWithNames(id, testSkillNames); isAllDigits(got) {
			t.Errorf("trainerSkillLineLabelForID(%d) = %q is bare digit-only", id, got)
		}
	}
}

func TestTrainerWaveACraftedRenderingAndCap(t *testing.T) {
	// 150 class spells prove the raised cap (>100) without a DB.
	spells := make([]map[string]any, 0, 150)
	for i := 0; i < 150; i++ {
		spells = append(spells, map[string]any{
			"spell_id": int64(1000 + i), "name": fmt.Sprintf("Spell %d", i),
			"level": int64(1), "fee_copper": int64(10), "skill_line": int64(6),
		})
	}
	core := &oracle2.TrainerRecordCore{
		Availability: "available",
		Fields:       map[string]any{"npc_id": int64(223), "name": "Dan Golthas"},
		Layers:       map[string]string{},
		ClassTrainer: map[string]any{
			"class": "MAGE", "trainer_index": int64(0),
			"class_spell_count": int64(150),
			"confidence":        "server-derived, low confidence",
			"spells":            spells,
		},
		TrainerSets: []map[string]any{
			{
				"set_id":     int64(1),
				"confidence": "server-derived, low confidence",
				"npcs":       []map[string]any{},
				"recipes": []map[string]any{
					{"spell_id": int64(2153), "name": "Handstitched Leather Pants", "resolved": true, "fee_copper": int64(50), "required_base_skill": int64(15), "confidence": "server-derived, low confidence"},
				},
			},
		},
	}
	vm := buildTrainerDetailVM(223, core, oracle2.BuildMeta{TargetBuild: "1.60.1.71619"})
	if len(vm.ClassSpells) != 150 {
		t.Fatalf("ClassSpells shown = %d, want 150 (cap raised above 100)", len(vm.ClassSpells))
	}
	if vm.ClassSkillLineIDs != "6" {
		t.Errorf("ClassSkillLineIDs = %q, want %q (drawer-only raw IDs)", vm.ClassSkillLineIDs, "6")
	}

	applyTrainerCrafted(&vm, map[int64]TrainerCraftedVM{
		2153: {
			ItemID: 2303, SkillLine: 165, SkillLineName: "Leatherworking",
			Reagents: []TrainerReagentVM{{ItemID: 2318, Count: 4}, {ItemID: 2320, Count: 1}},
		},
	}, map[int64]string{
		2303: "Handstitched Leather Pants",
		2318: "Light Leather",
		2320: "Fine Thread",
	})
	if got := vm.TrainerSets[0].Profession; got != "Leatherworking" {
		t.Fatalf("Profession = %q, want Leatherworking", got)
	}
	if vm.TrainerSets[0].Recipes[0].CraftedItemID != 2303 {
		t.Fatalf("CraftedItemID = %d, want 2303", vm.TrainerSets[0].Recipes[0].CraftedItemID)
	}

	vm.Meta = render.PageMeta{Title: vm.Name, Build: "1.60.1.71619"}
	var buf bytes.Buffer
	if err := TrainerDetailPage(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		"Profession: Leatherworking",
		`href="/items/2303"`, `data-notthott="item:2303"`, "[Handstitched Leather Pants]",
		`href="/items/2318"`, `data-notthott="item:2318"`, "[Light Leather]",
		`href="/items/2320"`, `data-notthott="item:2320"`,
		"Class spell",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered HTML missing %q", want)
		}
	}
	if strings.Contains(html, "<td class=\"font-mono\">6</td>") {
		t.Error("Skill line cell rendered bare digit-only 6 outside provenance drawer")
	}

	// Profession table keeps its original 5 columns (no new <th>).
	doc := semtest.ParseHTML(t, html)
	thCount := 0
	doc.Find("#cjber-sets table th").Each(func(_ int, s *goquery.Selection) { thCount++ })
	if thCount != 5 {
		t.Errorf("profession table th count = %d, want 5 (unchanged)", thCount)
	}
	// Every Skill line cell (class table) is human, never digit-only.
	doc.Find("#cjber-class table tbody tr").Each(func(_ int, s *goquery.Selection) {
		tds := s.Find("td")
		if tds.Length() >= 4 {
			cell := strings.TrimSpace(tds.Eq(3).Text())
			if isAllDigits(cell) {
				t.Errorf("class Skill line cell = %q is bare digit-only", cell)
			}
		}
	})
}

func TestTrainerWaveACraftedNameEscaping(t *testing.T) {
	vm := TrainerDetailVM{
		ID: 1, Name: "Tester",
		Meta: render.PageMeta{Title: "Tester"},
		TrainerSets: []TrainerSetVM{{
			SetID: 1,
			Recipes: []TrainerSetRecipeVM{{
				SpellID: 2153, Name: "Recipe", Resolved: true, Fee: "—",
				RequiredSkill: "15", RequiredLevel: "—", Confidence: "x",
			}},
		}},
	}
	applyTrainerCrafted(&vm, map[int64]TrainerCraftedVM{
		2153: {ItemID: 2303, SkillLineName: "Leatherworking"},
	}, map[int64]string{2303: "<script>alert(1)</script>"})
	var buf bytes.Buffer
	if err := TrainerDetailPage(vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render: %v", err)
	}
	html := buf.String()
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Error("crafted item name was not escaped")
	}
	if !strings.Contains(html, "&lt;script&gt;") {
		t.Error("escaped crafted item name not found in rendered HTML")
	}
	// Tooltip-link contract: every item link carries data-notthott item:<id>.
	assertMainTooltipLinks(t, html, 1)
}
