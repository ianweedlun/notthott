package records

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
)

func recordsQuestFillVal(ids []int64, derivation, source string) string {
	raw, _ := json.Marshal(map[string]any{
		"npc_ids":       ids,
		"count":         len(ids),
		"derivation":    derivation,
		"attribution":   oracle2.ForeverFraddonsAttribution,
		"source":        source,
		"target_build":  oracle2.QuestNPCFillBuild,
		"slice_build":   oracle2.QuestNPCFillSliceBuild,
		"source_commit": oracle2.QuestNPCFillSourceCommit,
	})
	return string(raw)
}

func TestQuestNPCPageFillUnionAndQuietPresentation(t *testing.T) {
	giverVal := recordsQuestFillVal([]int64{100, 200, 55}, oracle2.QuestGiverFillDerivation, oracle2.QuestGiverFillSource)
	finVal := recordsQuestFillVal([]int64{400, 300}, oracle2.QuestFinisherFillDerivation, oracle2.QuestFinisherFillSource)
	rows := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "700", Property: "title", ValueJSON: `"Synthetic Fill Quest"`, Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "quest", EntityID: "700", Property: "givers", ValueJSON: `[{"id":100,"kind":"item"},{"id":55,"kind":"npc"}]`, Layer: "world:questie"},
		{Kind: "quest", EntityID: "700", Property: "finishers", ValueJSON: `[{"id":300,"kind":"npc"}]`, Layer: "world:questie"},
		{Kind: "quest", EntityID: "700", Property: oracle2.QuestGiverFillProperty, ValueJSON: giverVal, Layer: oracle2.QuestNPCFillLayer, Source: oracle2.QuestGiverFillSource, TargetBuild: oracle2.QuestNPCFillBuild},
		{Kind: "quest", EntityID: "700", Property: oracle2.QuestFinisherFillProperty, ValueJSON: finVal, Layer: oracle2.QuestNPCFillLayer, Source: oracle2.QuestFinisherFillSource, TargetBuild: oracle2.QuestNPCFillBuild},
	}
	origGivers := rows[1].ValueJSON
	origFinishers := rows[2].ValueJSON
	merged := mergeQuestNPCFillFieldRows("quest", rows)
	if rows[1].ValueJSON != origGivers || rows[2].ValueJSON != origFinishers {
		t.Fatalf("merge mutated the input field rows")
	}
	names := map[oracle2.EntityRef]string{
		{Kind: "npc", ID: "55"}:   "Synthetic Giver 55",
		{Kind: "npc", ID: "100"}:  "Synthetic Giver 100",
		{Kind: "npc", ID: "200"}:  "Synthetic Giver 200",
		{Kind: "npc", ID: "300"}:  "Synthetic Turnin 300",
		{Kind: "npc", ID: "400"}:  "Synthetic Turnin 400",
		{Kind: "item", ID: "100"}: "Synthetic Item 100",
	}
	vm := buildDetailViewModel("quest", "700", merged, nil, names)

	var giverField, finisherField, giverFillField, finisherFillField *DetailField
	for i := range vm.Fields {
		switch vm.Fields[i].Property {
		case "givers":
			giverField = &vm.Fields[i]
		case "finishers":
			finisherField = &vm.Fields[i]
		case oracle2.QuestGiverFillProperty:
			giverFillField = &vm.Fields[i]
		case oracle2.QuestFinisherFillProperty:
			finisherFillField = &vm.Fields[i]
		}
	}
	if giverField == nil || len(giverField.Links) != 4 {
		t.Fatalf("givers field = %+v, want 4 links (item 100 + npc 55,100,200)", giverField)
	}
	wantHrefs := []string{"/items/100", "/npcs/55", "/npcs/100", "/npcs/200"}
	for i, want := range wantHrefs {
		if giverField.Links[i].Href != want {
			t.Errorf("givers link[%d] = %q, want %q", i, giverField.Links[i].Href, want)
		}
	}
	if giverField.Links[0].Name != "Synthetic Item 100" || giverField.Links[2].Name != "Synthetic Giver 100" {
		t.Errorf("givers names wrong: %+v", giverField.Links)
	}
	if finisherField == nil || len(finisherField.Links) != 2 ||
		finisherField.Links[0].Href != "/npcs/300" || finisherField.Links[1].Href != "/npcs/400" {
		t.Fatalf("finishers field = %+v, want npc 300 + 400", finisherField)
	}
	if giverFillField == nil || len(giverFillField.Links) != 3 ||
		giverFillField.Links[0].Href != "/npcs/55" || giverFillField.Links[1].Href != "/npcs/100" || giverFillField.Links[2].Href != "/npcs/200" {
		t.Errorf("ffdb_giver_npcs field = %+v", giverFillField)
	}
	if finisherFillField == nil || len(finisherFillField.Links) != 2 {
		t.Errorf("ffdb_finisher_npcs field = %+v", finisherFillField)
	}

	// Fill rows stay hidden outside <details> but render inside the provenance drawer.
	visible, hidden := classifyDetailFields("quest", vm.Fields)
	for _, f := range visible {
		if f.Property == oracle2.QuestGiverFillProperty || f.Property == oracle2.QuestFinisherFillProperty {
			t.Errorf("%s must not render in the visible fields table", f.Property)
		}
	}
	hiddenSet := map[string]bool{}
	for _, f := range hidden {
		hiddenSet[f.Property] = true
	}
	if !hiddenSet[oracle2.QuestGiverFillProperty] || !hiddenSet[oracle2.QuestFinisherFillProperty] {
		t.Errorf("fill properties must be hidden detail fields: hidden=%v", hiddenSet)
	}

	// Render into a shell-like collector and assert nothing leaks outside <details>.
	ctx := render.WithPageProvCollector(context.Background())
	var bodyBuf bytes.Buffer
	if err := DetailFieldsSection(vm).Render(ctx, &bodyBuf); err != nil {
		t.Fatalf("render DetailFieldsSection: %v", err)
	}
	var footerBuf bytes.Buffer
	if err := render.PageProvFooter().Render(ctx, &footerBuf); err != nil {
		t.Fatalf("render PageProvFooter: %v", err)
	}
	bodyHTML := bodyBuf.String()
	footerHTML := footerBuf.String()
	// Given by NPC links (3) + Finished by NPC links (2); item link stays item.
	if got := strings.Count(bodyHTML, `href="/npcs/`); got != 5 {
		t.Errorf("visible /npcs/ link count = %d, want 5 (3 giver union + 2 finisher union)", got)
	}
	if !strings.Contains(bodyHTML, `href="/items/100"`) {
		t.Errorf("visible givers item 100 link missing")
	}
	for _, leak := range []string{"Data from", "CC BY", "annot:", "wowhead"} {
		if strings.Contains(bodyHTML, leak) {
			t.Errorf("visible fields HTML leaked %q outside <details>", leak)
		}
	}
	// Clean single-winner UI: the footer provenance drawer renders empty, so
	// no annot:foreverfraddons layer or attribution chrome reaches the page.
	if strings.TrimSpace(footerHTML) != "" {
		t.Errorf("clean UI: PageProvFooter must render empty, got: %s", footerHTML)
	}
	if strings.Contains(footerHTML, oracle2.QuestNPCFillLayer) || strings.Contains(footerHTML, "annot:") || strings.Contains(footerHTML, "Data from") {
		t.Errorf("clean UI: footer provenance drawer leaked fill provenance: %s", footerHTML)
	}
	// No provenance token may appear in the visible fields HTML either (ignore
	// content inside any legitimate <details> block).
	detailsRe := regexp.MustCompile(`(?s)<details\b.*?</details>`)
	visibleOutside := detailsRe.ReplaceAllString(bodyHTML, "")
	for _, tok := range []string{"Data from", "CC BY", "annot:", oracle2.QuestNPCFillLayer} {
		if strings.Contains(visibleOutside, tok) {
			t.Errorf("visible fields HTML leaked %q outside <details>", tok)
		}
	}

	// Fill-only quest (no base givers/finishers row) synthesizes the view rows.
	onlyRows := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "701", Property: "title", ValueJSON: `"Synthetic Fill Only"`, Layer: "client"},
		{Kind: "quest", EntityID: "701", Property: oracle2.QuestGiverFillProperty,
			ValueJSON: recordsQuestFillVal([]int64{77}, oracle2.QuestGiverFillDerivation, oracle2.QuestGiverFillSource),
			Layer:     oracle2.QuestNPCFillLayer, Source: oracle2.QuestGiverFillSource, TargetBuild: oracle2.QuestNPCFillBuild},
		{Kind: "quest", EntityID: "701", Property: oracle2.QuestFinisherFillProperty,
			ValueJSON: recordsQuestFillVal([]int64{88}, oracle2.QuestFinisherFillDerivation, oracle2.QuestFinisherFillSource),
			Layer:     oracle2.QuestNPCFillLayer, Source: oracle2.QuestFinisherFillSource, TargetBuild: oracle2.QuestNPCFillBuild},
	}
	vmOnly := buildDetailViewModel("quest", "701", mergeQuestNPCFillFieldRows("quest", onlyRows), nil,
		map[oracle2.EntityRef]string{{Kind: "npc", ID: "77"}: "Synthetic Fill Giver 77", {Kind: "npc", ID: "88"}: "Synthetic Fill Turnin 88"})
	var onlyGivers, onlyFinishers *DetailField
	for i := range vmOnly.Fields {
		switch vmOnly.Fields[i].Property {
		case "givers":
			onlyGivers = &vmOnly.Fields[i]
		case "finishers":
			onlyFinishers = &vmOnly.Fields[i]
		}
	}
	if onlyGivers == nil || len(onlyGivers.Links) != 1 || onlyGivers.Links[0].Href != "/npcs/77" {
		t.Fatalf("fill-only givers field = %+v", onlyGivers)
	}
	if onlyFinishers == nil || len(onlyFinishers.Links) != 1 || onlyFinishers.Links[0].Href != "/npcs/88" {
		t.Fatalf("fill-only finishers field = %+v", onlyFinishers)
	}

	// Fixtures without fill rows merge to the exact same rows (no change).
	plain := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "702", Property: "title", ValueJSON: `"Synthetic Plain"`, Layer: "client"},
		{Kind: "quest", EntityID: "702", Property: "givers", ValueJSON: `[{"id":55,"kind":"npc"}]`, Layer: "world:questie"},
	}
	plainMerged := mergeQuestNPCFillFieldRows("quest", plain)
	if len(plainMerged) != 2 || plainMerged[1].ValueJSON != plain[1].ValueJSON {
		t.Errorf("plain fixture changed: %+v", plainMerged)
	}
}
