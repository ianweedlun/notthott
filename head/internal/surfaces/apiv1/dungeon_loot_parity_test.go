package apiv1

import (
	"context"
	"errors"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type mergedDungeonLootStore struct {
	sectionParityStore
	drops   []oracle2.LedgerDropRate
	meta    []oracle2.StatementRow
	dropErr error
}

func (s *mergedDungeonLootStore) SectionLedgerDropRatesForNPCs(context.Context, []int64) ([]oracle2.LedgerDropRate, error) {
	return s.drops, s.dropErr
}

func (s *mergedDungeonLootStore) SectionDungeonItemMetaRows(context.Context, []string) ([]oracle2.StatementRow, error) {
	return s.meta, nil
}

func TestAttachSectionLootSourcesSharedMergedBuilderAndParity(t *testing.T) {
	ctx := context.Background()
	rows := []oracle2.FieldRow{
		{Kind: "dungeon", EntityID: "36", Property: "encounters", ValueJSON: `[{"boss_npc":{"id":639}}]`},
	}
	lootRows := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "101", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance":90,"source_id":639,"source_kind":"npc"}]`}, // quality 1 cloth
		{Kind: "item_source", EntityID: "102", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance":15,"source_id":639,"source_kind":"npc"}]`}, // quality 3 blue
		{Kind: "item_source", EntityID: "103", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance":5,"source_id":639,"source_kind":"npc"}]`},  // quality 4 epic
	}
	drops := []oracle2.LedgerDropRate{
		{ItemID: 104, NPCID: 639, ChancePer10000: 2000, Layer: "community:foreverdb"},
		{ItemID: 105, NPCID: 639, ChancePer10000: 0, RateUnknown: true, Layer: "community:foreverdb"},
	}
	meta := []oracle2.StatementRow{
		{Kind: "item", EntityID: "101", Property: "quality", ValueJSON: `1`},
		{Kind: "item", EntityID: "102", Property: "quality", ValueJSON: `3`},
		{Kind: "item", EntityID: "103", Property: "quality", ValueJSON: `4`},
		{Kind: "item", EntityID: "104", Property: "quality", ValueJSON: `3`},
		{Kind: "item", EntityID: "105", Property: "quality", ValueJSON: `3`},
	}
	s := &mergedDungeonLootStore{
		sectionParityStore: sectionParityStore{loot: lootRows},
		drops:              drops,
		meta:               meta,
	}
	fields := map[string]any{}
	attachSectionLootSources(ctx, s, "36", rows, fields)

	ls, ok := fields["loot_sources"].([]map[string]any)
	if !ok || len(ls) != 5 || fields["loot_sources_total"] != 5 {
		t.Fatalf("loot_sources = %+v total=%v, want 5 rows and total 5", fields["loot_sources"], fields["loot_sources_total"])
	}
	// Quality 4 first (103), then quality 3 by chance desc (104@20%, 102@15%, 105 nil), then quality 1 (101@90%).
	wantIDs := []int{103, 104, 102, 105, 101}
	for i, want := range wantIDs {
		gotID, isInt := ls[i]["item_id"].(int64)
		if !isInt || int(gotID) != want {
			t.Errorf("ls[%d] item_id = %v (%T), want %d", i, ls[i]["item_id"], ls[i]["item_id"], want)
		}
		if ls[i]["chance_text"] == "0%" {
			t.Errorf("ls[%d] chance_text rendered 0%%", i)
		}
	}
	if ls[3]["chance"] != nil || ls[3]["chance_text"] != "not recorded" {
		t.Errorf("unknown-rate Ledger item 105 chance = %v text=%v, want nil / not recorded", ls[3]["chance"], ls[3]["chance_text"])
	}

	// Fail-open on Ledger drop query error still emits canonical rows via shared builder.
	s.dropErr = errors.New("ledger down")
	f2 := map[string]any{}
	attachSectionLootSources(ctx, s, "36", rows, f2)
	ls2, ok := f2["loot_sources"].([]map[string]any)
	if !ok || len(ls2) != 3 || f2["loot_sources_total"] != 3 {
		t.Fatalf("fail-open loot_sources total = %v len=%d, want 3", f2["loot_sources_total"], len(ls2))
	}
}
