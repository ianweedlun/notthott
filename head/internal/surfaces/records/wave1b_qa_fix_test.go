package records

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestBuildItemSourcesCapsBeforeEnsureNamesAndResolvesLedgerNPCs(t *testing.T) {
	ctx := context.Background()
	// 60 Ledger-only NPC drops: 40 measured (at 10%..10% tie -> npc_id asc) + unknown-rate NPCs.
	drops := make([]oracle2.LedgerDropRate, 0, 65)
	for i := int64(1); i <= 60; i++ {
		drops = append(drops, oracle2.LedgerDropRate{
			ItemID: 414, NPCID: 1000 + i, ChancePer10000: 1000, Layer: oracle2.LedgerForeverDBLayer, TargetBuild: "1.60.1.71619",
		})
	}
	// Add an unknown-rate Ledger NPC (lower chance than the 60 positive rows so outside top 30).
	drops = append(drops, oracle2.LedgerDropRate{
		ItemID: 414, NPCID: 5000, ChancePer10000: 0, RateUnknown: true, Layer: oracle2.LedgerWhatItDropsLayer,
	})
	src := okLedgerStmtSrc{
		drops:   drops,
		rewards: []oracle2.LedgerItemReward{{QuestID: "7787", ItemID: 414, Kind: "item", Layer: oracle2.LedgerForeverDBLayer}},
	}
	allNames := map[oracle2.EntityRef]string{}
	var ensuredNPCIDs []string
	ensureCalls := 0
	ensureNames := func(_ context.Context, refs []oracle2.EntityRef) error {
		ensureCalls++
		for _, r := range refs {
			switch r.Kind {
			case "npc":
				ensuredNPCIDs = append(ensuredNPCIDs, r.ID)
				allNames[r] = "Resolved NPC " + r.ID
			case "quest":
				allNames[r] = "Resolved Quest " + r.ID
			}
		}
		return nil
	}

	vm, err := buildItemSources(ctx, "414", allNames, ensureNames, src, "1.60.1.71619")
	if err != nil {
		t.Fatalf("buildItemSources: %v", err)
	}
	if vm.Total != 61 || len(vm.Rows) != itemSourceRowCap {
		t.Fatalf("Total/rows = %d/%d, want 61/%d", vm.Total, len(vm.Rows), itemSourceRowCap)
	}
	if ensureCalls != 1 {
		t.Errorf("ensureNames called %d times, want 1 batched call", ensureCalls)
	}
	// Never resolves more NPC names than the displayed cap, and every ensured NPC
	// is one of the 30 displayed rows (cap BEFORE ensureNames).
	if len(ensuredNPCIDs) != len(vm.Rows) {
		t.Fatalf("ensured NPC refs = %d, want %d (only displayed rows): %v", len(ensuredNPCIDs), len(vm.Rows), ensuredNPCIDs)
	}
	ensuredSet := map[string]bool{}
	for _, id := range ensuredNPCIDs {
		ensuredSet[id] = true
	}
	var sb strings.Builder
	if err := ItemSourcesSection(*vm).Render(ctx, &sb); err != nil {
		t.Fatalf("render ItemSourcesSection: %v", err)
	}
	html := sb.String()
	if strings.Contains(html, "[NPC ") {
		t.Errorf("rendered Sources contains raw [NPC fallback: %s", html)
	}
	for i, row := range vm.Rows {
		wantName := "Resolved NPC " + fmt.Sprint(1001+i)
		if row.SourceName != wantName {
			t.Errorf("row[%d] SourceName = %q, want %q (chance order tie-break by npc_id)", i, row.SourceName, wantName)
		}
		if row.SourceHref != fmt.Sprintf("/npcs/%d", 1001+i) {
			t.Errorf("row[%d] SourceHref = %q", i, row.SourceHref)
		}
		if !ensuredSet[fmt.Sprint(1001+i)] {
			t.Errorf("displayed npc %d not in ensureNames refs", 1001+i)
		}
	}
	// Unknown-rate NPC 5000 is beyond cap 30 (nil chance sorts after positive chances)
	// and must NOT have had its name fetched.
	if ensuredSet["5000"] {
		t.Errorf("undisplayed NPC 5000 name was resolved despite cap")
	}
	if len(vm.QuestRewards) != 1 || vm.QuestRewards[0].Name != "Resolved Quest 7787" {
		t.Errorf("quest rewards names not ensured: %+v", vm.QuestRewards)
	}
}

func TestBuildItemSourcesUnknownLedgerRateRendersUnknownNotZero(t *testing.T) {
	ctx := context.Background()
	src := okLedgerStmtSrc{
		drops: []oracle2.LedgerDropRate{
			{ItemID: 414, NPCID: 70, ChancePer10000: 0, RateUnknown: true, Layer: oracle2.LedgerWhatItDropsLayer},
			{ItemID: 414, NPCID: 71, ChancePer10000: 500, Layer: oracle2.LedgerForeverDBLayer},
		},
	}
	// Canonical NPC 70 has nil chance; NPC 71 already has 5% canonical chance.
	stmts := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "414", Property: "chance", Layer: "world:eglink", ValueJSON: `[{"source_id":71,"source_kind":"npc","chance":5}]`},
		{Kind: "item_source", EntityID: "414", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"source_id":70,"source_kind":"npc","chance":null}]`},
	}
	src.fillStubQuerier.stmts = stmts
	vm, err := buildItemSources(ctx, "414", map[oracle2.EntityRef]string{}, nil, src, "1.60.1.71619")
	if err != nil || len(vm.Rows) != 2 {
		t.Fatalf("buildItemSources err=%v rows=%d", err, len(vm.Rows))
	}
	for _, r := range vm.Rows {
		lbl := itemSourceChanceLabel(r.ChanceText)
		if lbl == "0%" {
			t.Errorf("row %s rendered 0%% (%q)", r.SourceHref, lbl)
		}
		if r.SourceHref == "/npcs/70" && lbl != "unknown" {
			t.Errorf("NPC 70 unknown-rate label = %q, want unknown", lbl)
		}
		if r.SourceHref == "/npcs/71" && lbl != "5%" {
			t.Errorf("NPC 71 canonical 5%% displaced = %q, want 5%%", lbl)
		}
	}
}

func TestItemDataGapNoteSourcesAndNoSourcesBranches(t *testing.T) {
	ctx := context.Background()
	// Branch 1: weapon with a quest-reward source and no weapon damage fields.
	withQuestSrc := DetailViewModel{
		Meta:     kindMeta{Kind: "item"},
		TypeLine: "Two-Hand Sword",
		ItemSources: &ItemSourcesVM{
			QuestRewards: []LinkedEntity{{Href: "/quests/7787", Name: "Rise, Thunderfury!"}},
		},
	}
	note := itemDataGapNote(withQuestSrc)
	if strings.Contains(strings.ToLower(note), "source") || strings.Contains(strings.ToLower(note), "drop-source") {
		t.Errorf("gap note with quest-reward source still claims source details missing: %q", note)
	}
	if note != "Weapon damage range is not recorded for this item yet." {
		t.Errorf("weapon gap note = %q", note)
	}
	if itemTypeIsWeapon(withQuestSrc.TypeLine) {
		var sb strings.Builder
		if err := recItemSourcesCard(withQuestSrc).Render(ctx, &sb); err != nil {
			t.Fatal(err)
		}
		h := sb.String()
		if strings.Contains(h, "No verified source details recorded yet.") || strings.Contains(h, "drop-source details") {
			t.Errorf("hero source card contradicts rendered quest source: %s", h)
		}
	}

	// Non-weapon item with quest rewards and no sources rows: no gap note and no
	// "No verified source details recorded yet." (summary link points to Sources).
	nonWeapon := withQuestSrc
	nonWeapon.TypeLine = "Leather"
	if n := itemDataGapNote(nonWeapon); n != "" {
		t.Errorf("non-weapon item with sources gap note = %q, want empty", n)
	}
	var sb2 strings.Builder
	if err := recItemSourcesCard(nonWeapon).Render(ctx, &sb2); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sb2.String(), "No verified source details recorded yet.") || !strings.Contains(sb2.String(), `href="#item-sources"`) {
		t.Errorf("non-weapon hero card should link to #item-sources without no-source note: %s", sb2.String())
	}

	// Branch 2: item with no sources at all keeps the honest full gap note.
	noSrcWeapon := DetailViewModel{Meta: kindMeta{Kind: "item"}, TypeLine: "Two-Hand Sword", ItemSources: &ItemSourcesVM{}}
	if n := itemDataGapNote(noSrcWeapon); n != "We don't have weapon damage or drop-source details for this item yet." {
		t.Errorf("no-source weapon gap note = %q", n)
	}
	noSrcCloth := DetailViewModel{Meta: kindMeta{Kind: "item"}, TypeLine: "Cloth", ItemSources: nil}
	if n := itemDataGapNote(noSrcCloth); n != "We don't have stats or drop-source details for this item yet." {
		t.Errorf("no-source non-weapon gap note = %q", n)
	}

	// Weapon with real damage fields recorded does not even get the weapon-damage note.
	hasDmg := withQuestSrc
	hasDmg.Fields = []DetailField{{Property: "damage", Status: "present", Text: "58 - 108"}}
	if n := itemDataGapNote(hasDmg); n != "" {
		t.Errorf("weapon with damage fields gap note = %q, want empty", n)
	}
}
