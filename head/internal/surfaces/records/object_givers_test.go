package records

import (
	"bytes"
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
)

func syntheticObjectGiverVal(ids []int64) string {
	raw, _ := json.Marshal(map[string]any{
		"object_ids":    ids,
		"count":         len(ids),
		"derivation":    oracle2.ObjectGiversDerivation,
		"attribution":   oracle2.ForeverFraddonsAttribution,
		"source":        oracle2.ObjectGiversSource,
		"target_build":  oracle2.ObjectGiversBuild,
		"slice_build":   oracle2.ObjectGiversSliceBuild,
		"source_commit": oracle2.ObjectGiversSourceCommit,
	})
	return string(raw)
}

type objectGiverStmtSrc struct {
	union *oracle2.ObjectStarterQuestsForObject
}

func (f objectGiverStmtSrc) QueryStatementsByKinds(ctx context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

func (f objectGiverStmtSrc) ObjectStartersForObject(ctx context.Context, objectID int64) (*oracle2.ObjectStarterQuestsForObject, error) {
	return f.union, nil
}

func TestQuestObjectStartersFieldAndSectionParity(t *testing.T) {
	ogVal := syntheticObjectGiverVal([]int64{40, 31})
	giversVal := `[{"id":100,"kind":"npc"}]`
	rows := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "700", Property: "title", ValueJSON: `"Synthetic Object Quest"`, Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "quest", EntityID: "700", Property: "givers", ValueJSON: giversVal, Layer: "world:questie", TargetBuild: "1.60.1.69893"},
		{Kind: "quest", EntityID: "700", Property: "object_givers", ValueJSON: ogVal,
			Layer: oracle2.ObjectGiversLayer, Source: oracle2.ObjectGiversSource, TargetBuild: oracle2.ObjectGiversBuild},
	}
	names := map[oracle2.EntityRef]string{
		{Kind: "object", ID: "31"}: "Synthetic Object A",
		{Kind: "object", ID: "40"}: "Synthetic Object B",
		{Kind: "npc", ID: "100"}:   "Synthetic NPC Giver",
	}
	vm := buildDetailViewModel("quest", "700", rows, nil, names)

	// Existing givers field untouched and rendered as the NPC only.
	var giverField, ogField *DetailField
	for i := range vm.Fields {
		switch vm.Fields[i].Property {
		case "givers":
			giverField = &vm.Fields[i]
		case "object_givers":
			ogField = &vm.Fields[i]
		}
	}
	if giverField == nil || len(giverField.Links) != 1 || giverField.Links[0].Href != "/npcs/100" {
		t.Fatalf("givers field = %+v, want only /npcs/100", giverField)
	}
	if ogField == nil {
		t.Fatal("object_givers field row missing from quest detail view model")
	}
	if ogField.Label != "Object starters" {
		t.Errorf("object_givers label = %q, want Object starters", ogField.Label)
	}
	if len(ogField.Links) != 2 || ogField.Links[0].Href != "/objects/31" || ogField.Links[1].Href != "/objects/40" ||
		ogField.Links[0].Name != "Synthetic Object A" || ogField.Links[1].Name != "Synthetic Object B" {
		t.Errorf("object_givers field links = %+v, want sorted object links 31,40", ogField.Links)
	}

	byProp := map[string]oracle2.FieldRow{}
	for _, r := range rows {
		byProp[r.Property] = r
	}
	ovm := buildQuestObjectStarters(context.Background(), byProp, names, nil)
	if ovm == nil {
		t.Fatal("buildQuestObjectStarters returned nil")
	}
	if ovm.Total != 2 || len(ovm.Rows) != 2 || ovm.Rows[0].Href != "/objects/31" || ovm.Rows[1].Href != "/objects/40" {
		t.Errorf("object starters VM = %+v, want 2 sorted object rows", ovm)
	}
	if ovm.Layer != oracle2.ObjectGiversLayer || ovm.Build != oracle2.ObjectGiversBuild ||
		ovm.Source != oracle2.ObjectGiversSource ||
		ovm.Attribution != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" {
		t.Errorf("object starters provenance = %+v", ovm)
	}

	var buf bytes.Buffer
	if err := QuestObjectStartersSection(*ovm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render QuestObjectStartersSection: %v", err)
	}
	html := buf.String()
	for _, want := range []string{
		`data-section="quest-object-starters"`, "Object starters",
		`href="/objects/31"`, `href="/objects/40"`, "[Synthetic Object A]", "[Synthetic Object B]",
		"2 object(s)", "annot:foreverfraddons", "1.60.1.71542",
		"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("QuestObjectStartersSection missing %q in:\n%s", want, html)
		}
	}
	// Section row count (object links inside the block) equals Total.
	if got := strings.Count(html, `href="/objects/`); got != ovm.Total || got != 2 {
		t.Errorf("Object starters /objects/ link count = %d, want %d", got, ovm.Total)
	}
	if strings.Contains(html, "Synthetic NPC Giver") || strings.Contains(html, "Given by") {
		t.Errorf("Object starters section must stay distinct from NPC givers:\n%s", html)
	}

	// Quest without object_givers gets no VM and no section.
	noRows := []oracle2.FieldRow{
		{Kind: "quest", EntityID: "701", Property: "title", ValueJSON: `"Synthetic Plain Quest"`, Layer: "client"},
	}
	noProp := map[string]oracle2.FieldRow{"title": noRows[0]}
	if got := buildQuestObjectStarters(context.Background(), noProp, nil, nil); got != nil {
		t.Errorf("quest without object_givers produced VM: %+v", got)
	}
}

func syntheticObjectUnion31() *oracle2.ObjectStarterQuestsForObject {
	objStmts := []oracle2.StatementRow{{
		GUID: "o", Kind: "object", EntityID: "31", Property: "quest_ids", ValueJSON: `[10,20]`, Layer: "world:questie",
	}}
	giver := func(qid int64) oracle2.StatementRow {
		return oracle2.StatementRow{
			GUID: "g" + strconv.FormatInt(qid, 10), Kind: "quest", EntityID: strconv.FormatInt(qid, 10), Property: "object_givers",
			ValueJSON: syntheticObjectGiverVal([]int64{31}), Layer: oracle2.ObjectGiversLayer,
			Source: oracle2.ObjectGiversSource, TargetBuild: oracle2.ObjectGiversBuild,
		}
	}
	names := map[int64]string{10: "Synthetic Quest 10", 20: "Synthetic Quest 20", 30: "Synthetic Quest 30"}
	return oracle2.ObjectStartersForObjectFromStatements(31, objStmts, []oracle2.StatementRow{giver(20), giver(30)}, names)
}

func TestObjectStarterExtraQuestsVMRenderAndZeroDuplicateLinks(t *testing.T) {
	union := syntheticObjectUnion31()
	names := map[oracle2.EntityRef]string{
		{Kind: "quest", ID: "10"}:  "Synthetic Quest 10",
		{Kind: "quest", ID: "20"}:  "Synthetic Quest 20",
		{Kind: "quest", ID: "30"}:  "Synthetic Quest 30",
		{Kind: "object", ID: "31"}: "Synthetic Object A",
	}
	evm := buildObjectStarterExtraQuests(context.Background(), 31, objectGiverStmtSrc{union: union}, names, nil)
	if evm == nil {
		t.Fatal("buildObjectStarterExtraQuests returned nil, want net-new quest 30")
	}
	if evm.Total != 1 || len(evm.Rows) != 1 || evm.Rows[0].Href != "/quests/30" || evm.Rows[0].Name != "Synthetic Quest 30" {
		t.Fatalf("object extra VM = %+v, want 1 row quest 30", evm)
	}
	if evm.Layer != oracle2.ObjectGiversLayer || evm.Build != oracle2.ObjectGiversBuild ||
		evm.Attribution != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" {
		t.Errorf("object extra provenance = %+v", evm)
	}

	var buf bytes.Buffer
	if err := ObjectStarterExtraQuestsSection(*evm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render ObjectStarterExtraQuestsSection: %v", err)
	}
	sectionHTML := buf.String()
	for _, want := range []string{
		`data-section="object-starter-quests-extra"`, "Additional object-started quests",
		`href="/quests/30"`, "[Synthetic Quest 30]", "1 quest(s)",
		"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
		"annot:foreverfraddons", "1.60.1.71542",
	} {
		if !strings.Contains(sectionHTML, want) {
			t.Errorf("ObjectStarterExtraQuestsSection missing %q in:\n%s", want, sectionHTML)
		}
	}
	if strings.Contains(sectionHTML, "/quests/10") || strings.Contains(sectionHTML, "/quests/20") {
		t.Errorf("extra section must not repeat existing quest_ids links:\n%s", sectionHTML)
	}

	// Full object DetailPage: delta section rendered once, and none of its
	// links already appear in the existing quest-list fields.
	fieldRows := []oracle2.FieldRow{
		{Kind: "object", EntityID: "31", Property: "name", ValueJSON: `"Synthetic Object A"`, Layer: "client", TargetBuild: "1.60.1.71619"},
		{Kind: "object", EntityID: "31", Property: "quest_ids", ValueJSON: `[10,20]`, Layer: "world:questie", TargetBuild: "1.60.1.69893"},
		{Kind: "object", EntityID: "31", Property: "quest_links", ValueJSON: `[10]`, Layer: "world:questie", TargetBuild: "1.60.1.69893"},
	}
	vm := buildDetailViewModel("object", "31", fieldRows, nil, names)
	if err := attachDetailExtras(context.Background(), &vm, fieldRows, names, "1.60.1.71619",
		objectGiverStmtSrc{union: union}, nil); err != nil {
		t.Fatalf("attachDetailExtras: %v", err)
	}
	if vm.ObjectStarterExtraQuests == nil || vm.ObjectStarterExtraQuests.Total != 1 {
		t.Fatalf("attachDetailExtras did not attach object extra VM: %+v", vm.ObjectStarterExtraQuests)
	}
	var page bytes.Buffer
	if err := DetailPage(render.PageMeta{Title: "Synthetic Object A"}, vm).Render(context.Background(), &page); err != nil {
		t.Fatalf("render DetailPage: %v", err)
	}
	pageHTML := page.String()
	if got := strings.Count(pageHTML, `href="/quests/30"`); got != 1 {
		t.Errorf("object page /quests/30 link count = %d, want 1 (extra section only)", got)
	}
	if strings.Contains(pageHTML, `href="/quests/10"`) == false || strings.Count(pageHTML, `href="/quests/10"`) == 0 {
		t.Errorf("existing quest_ids link /quests/10 missing from object page")
	}
	// Zero overlap: the delta href must not equal any existing quest-list field href.
	for _, f := range vm.Fields {
		if f.Property != "quest_ids" && f.Property != "quest_links" {
			continue
		}
		for _, l := range f.Links {
			if l.Href == "/quests/30" {
				t.Errorf("field %s already links %s; extra section would duplicate it", f.Property, l.Href)
			}
		}
	}

	// Object with only an overlapping giver yields a nil VM (no section).
	onlyOverlap := oracle2.ObjectStartersForObjectFromStatements(31,
		[]oracle2.StatementRow{{Kind: "object", EntityID: "31", Property: "quest_ids", ValueJSON: `[20]`, Layer: "world:questie"}},
		[]oracle2.StatementRow{{
			GUID: "g20", Kind: "quest", EntityID: "20", Property: "object_givers",
			ValueJSON: syntheticObjectGiverVal([]int64{31}), Layer: oracle2.ObjectGiversLayer,
		}}, nil)
	if got := buildObjectStarterExtraQuests(context.Background(), 31, objectGiverStmtSrc{union: onlyOverlap}, names, nil); got != nil {
		t.Errorf("overlap-only object produced extra VM: %+v", got)
	}
	if got := buildObjectStarterExtraQuests(context.Background(), 31, nil, names, nil); got != nil {
		t.Errorf("nil statement source produced extra VM: %+v", got)
	}
}
