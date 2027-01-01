package records

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestMergeItemSourceLedgerEntriesDedupPrecedenceAndOrder(t *testing.T) {
	c30 := 30.0
	c100 := 100.0
	canonical := []itemSourceLedgerEntry{
		{raw: itemSourceRaw{SourceID: 50, SourceKind: "npc", Chance: &c30}, basis: "chance", layer: "world:eglink"},
		{raw: itemSourceRaw{SourceID: 60, SourceKind: "npc", Chance: nil}, basis: "designed", layer: "world:polestar"},
		{raw: itemSourceRaw{SourceID: 70, SourceKind: "npc", Chance: &c100}, basis: "designed", layer: "world:polestar"},
		{raw: itemSourceRaw{SourceID: 900, SourceKind: "object"}, basis: "chance", layer: "world:polestar"},
	}
	drops := []oracle2.LedgerDropRate{
		{ItemID: 1, NPCID: 50, ChancePer10000: 9999, Layer: oracle2.LedgerForeverDBLayer}, // canonical 30% wins over Ledger 99.99%
		{ItemID: 1, NPCID: 60, ChancePer10000: 250, Layer: oracle2.LedgerForeverDBLayer},  // fills nil canonical chance -> 2.5%
		{ItemID: 1, NPCID: 80, ChancePer10000: 5000, Layer: oracle2.LedgerForeverDBLayer}, // new NPC 80 at 50%
		{ItemID: 1, NPCID: 80, ChancePer10000: 1200, Layer: oracle2.LedgerWhatItDropsLayer},
		{ItemID: 1, NPCID: 90, ChancePer10000: 0, Layer: oracle2.LedgerForeverDBLayer}, // zero excluded
	}
	got, extra := mergeItemSourceLedgerEntries(canonical, drops)
	if len(got) != 5 {
		t.Fatalf("merged len = %d, want 5: %+v", len(got), got)
	}
	wantOrder := []int64{70, 80, 50, 60, 900}
	for i, id := range wantOrder {
		if got[i].raw.SourceID != id {
			t.Fatalf("row[%d] sourceID = %d, want %d (order %+v)", i, got[i].raw.SourceID, id, got)
		}
	}
	if got[0].raw.Chance == nil || *got[0].raw.Chance != 100 {
		t.Errorf("row0 chance = %+v, want 100", got[0].raw.Chance)
	}
	if got[1].raw.Chance == nil || *got[1].raw.Chance != 50 {
		t.Errorf("dedup NPC 80 chance = %v, want 50 (highest Ledger chance per npc)", *got[1].raw.Chance)
	}
	if got[2].raw.Chance == nil || *got[2].raw.Chance != 30 || got[2].basis != "chance" {
		t.Errorf("canonical chance not preferred for NPC 50: %+v", got[2])
	}
	if got[3].raw.Chance == nil || *got[3].raw.Chance != 2.5 || got[3].basis != "designed" {
		t.Errorf("nil canonical chance not filled for NPC 60: %+v", got[3])
	}
	if got[4].raw.Chance != nil || got[4].raw.SourceKind != "object" {
		t.Errorf("object row should trail NPCs: %+v", got[4])
	}
	if len(extra) != 1 || extra[0] != oracle2.LedgerForeverDBLayer {
		t.Errorf("extra layers = %v", extra)
	}
	// Canonical input slice not mutated (row 60 chance must still be nil).
	if canonical[1].raw.Chance != nil {
		t.Error("canonical input entry mutated")
	}
}

func TestItemSourceQuestRewardLinksAndLabels(t *testing.T) {
	rewards := []oracle2.LedgerItemReward{
		{QuestID: "7787", ItemID: 19019, Kind: "item", Layer: oracle2.LedgerForeverDBLayer},
		{QuestID: "7787", ItemID: 19019, Kind: "item", Layer: oracle2.LedgerForeverDBLayer, OriginKey: "dup"},
		{QuestID: "bad", ItemID: 1, Layer: oracle2.LedgerForeverDBLayer},
		{QuestID: "100", ItemID: 2, Layer: oracle2.LedgerForeverDBLayer},
	}
	names := map[oracle2.EntityRef]string{{Kind: "quest", ID: "7787"}: "Rise, Thunderfury!"}
	links, layers := itemSourceQuestRewardLinks(rewards, names)
	if len(links) != 2 || links[0].Href != "/quests/100" || links[1].Href != "/quests/7787" {
		t.Fatalf("quest links = %+v, want sorted 100, 7787 deduped", links)
	}
	if links[1].Name != "Rise, Thunderfury!" {
		t.Errorf("quest 7787 name = %q", links[1].Name)
	}
	if len(layers) != 1 || layers[0] != oracle2.LedgerForeverDBLayer {
		t.Errorf("quest reward layers = %v", layers)
	}
	if itemSourceBasisLabel("drop_rate") != "Drop table" {
		t.Errorf("basis label = %q", itemSourceBasisLabel("drop_rate"))
	}
}

// failLedgerStmtSrc wraps fillStubQuerier and implements the optional Ledger
// interfaces returning an error to prove fail-open behavior.
type failLedgerStmtSrc struct {
	fillStubQuerier
}

func (failLedgerStmtSrc) LedgerDropRatesForItem(context.Context, string) ([]oracle2.LedgerDropRate, error) {
	return nil, errors.New("synthetic ledger failure")
}
func (failLedgerStmtSrc) LedgerItemRewardsForItem(context.Context, string) ([]oracle2.LedgerItemReward, error) {
	return nil, errors.New("synthetic ledger failure")
}
func (failLedgerStmtSrc) LedgerQuestRewards(context.Context, string) ([]oracle2.LedgerItemReward, *int64, error) {
	return nil, nil, errors.New("synthetic ledger failure")
}

type okLedgerStmtSrc struct {
	fillStubQuerier
	drops   []oracle2.LedgerDropRate
	rewards []oracle2.LedgerItemReward
	money   *int64
}

func (q okLedgerStmtSrc) LedgerDropRatesForItem(context.Context, string) ([]oracle2.LedgerDropRate, error) {
	return q.drops, nil
}
func (q okLedgerStmtSrc) LedgerItemRewardsForItem(context.Context, string) ([]oracle2.LedgerItemReward, error) {
	return q.rewards, nil
}
func (q okLedgerStmtSrc) LedgerQuestRewards(context.Context, string) ([]oracle2.LedgerItemReward, *int64, error) {
	return q.rewards, q.money, nil
}

func TestBuildItemSourcesLedgerFailOpenAndQuestLinkRender(t *testing.T) {
	ctx := context.Background()
	stmts := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "808", Property: "designed", ValueJSON: `[{"chance":10,"source_id":40,"source_kind":"npc"}]`, Layer: "world:polestar"},
	}
	canonSrc := failLedgerStmtSrc{fillStubQuerier{stmts: stmts}}
	vmFail, err := buildItemSources(ctx, "808", map[oracle2.EntityRef]string{}, nil, canonSrc, "1.60.1.71619")
	if err != nil || vmFail.Total != 1 || len(vmFail.QuestRewards) != 0 {
		t.Fatalf("fail-open buildItemSources = %+v err=%v", vmFail, err)
	}

	okSrc := okLedgerStmtSrc{
		fillStubQuerier: fillStubQuerier{stmts: nil},
		drops:           []oracle2.LedgerDropRate{{ItemID: 19019, NPCID: 639, ChancePer10000: 500, Layer: oracle2.LedgerForeverDBLayer}},
		rewards:         []oracle2.LedgerItemReward{{QuestID: "7787", ItemID: 19019, Kind: "item", Layer: oracle2.LedgerForeverDBLayer}},
	}
	allNames := map[oracle2.EntityRef]string{{Kind: "quest", ID: "7787"}: "Rise, Thunderfury!", {Kind: "npc", ID: "639"}: "Edwin VanCleef"}
	vmOK, err := buildItemSources(ctx, "19019", allNames, nil, okSrc, "1.60.1.71619")
	if err != nil {
		t.Fatalf("buildItemSources ok: %v", err)
	}
	var sb strings.Builder
	if err := ItemSourcesSection(*vmOK).Render(ctx, &sb); err != nil {
		t.Fatalf("render ItemSourcesSection: %v", err)
	}
	html := sb.String()
	if !strings.Contains(html, `href="/quests/7787"`) || !strings.Contains(html, "Rise, Thunderfury!") || strings.Contains(html, "No item-source rows recorded") {
		t.Errorf("rendered Sources missing quest link: %s", html)
	}
	if !strings.Contains(html, `href="/npcs/639"`) || !strings.Contains(html, "5%") {
		t.Errorf("rendered Sources missing NPC drop row: %s", html)
	}

	// Quest rewards fail-open: error returns nil rows, canonical map untouched.
	_, m := fetchLedgerQuestRewards(ctx, failLedgerStmtSrc{}, "421")
	if m != nil {
		t.Errorf("expected nil money on ledger error")
	}
}
