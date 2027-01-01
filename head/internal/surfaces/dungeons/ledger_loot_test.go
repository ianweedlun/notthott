package dungeons

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type ledgerLootStubQuerier struct {
	*lootStubQuerier
	drops []oracle2.LedgerDropRate
	err   error
}

func (q ledgerLootStubQuerier) LedgerDropRatesForNPCs(context.Context, []int64) ([]oracle2.LedgerDropRate, error) {
	return q.drops, q.err
}

func TestLedgerDropRateStatementsAndDungeonMerge(t *testing.T) {
	bosses := map[int64]string{639: "Edwin VanCleef"}
	drops := []oracle2.LedgerDropRate{
		{ItemID: 5191, NPCID: 639, ChancePer10000: 5000, Layer: "community:foreverdb", OriginKey: "foreverdb-loot-quests"},
		{ItemID: 5191, NPCID: 639, ChancePer10000: 2000, Layer: "annot:whatitdrops", OriginKey: "whatitdrops-cmangos"},
		{ItemID: 8888, NPCID: 639, ChancePer10000: 0, Layer: "community:foreverdb"},     // zero excluded
		{ItemID: 7777, NPCID: 4242, ChancePer10000: 9000, Layer: "community:foreverdb"}, // unmatched boss excluded
	}
	rows := ledgerDropRateStatements(drops, bosses)
	if len(rows) != 1 || rows[0].Property != "drop_rate" || rows[0].EntityID != "5191" {
		t.Fatalf("ledgerDropRateStatements = %+v, want single deduped row for item 5191", rows)
	}
	collected, total := collectMatchedLoot(rows, bosses)
	if total != 1 || len(collected) != 1 || collected[0].chance == nil || *collected[0].chance != 20 {
		t.Fatalf("collectMatchedLoot on Ledger rows = total %d %+v, want total 1 chance 20", total, collected)
	}
	vmRows := buildLootRows(collected, bosses, nil)
	if len(vmRows) != 1 || lootBasisLabel(vmRows[0].Basis) != "Drop table" {
		t.Errorf("Ledger loot basis label = %+v", vmRows)
	}

	// Merging Ledger-only pair alongside canonical designed base: measured rate wins
	// and pair total increases when a new pair arrives.
	baseStmts := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "100", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance":10,"source_id":639,"source_kind":"npc"}]`},
	}
	mergedStmts := append(append([]oracle2.StatementRow(nil), baseStmts...), rows...)
	all, tot := collectMatchedLoot(mergedStmts, bosses)
	if tot != 2 || len(all) != 2 {
		t.Fatalf("combined total = %d, want 2 distinct (item,boss) pairs", tot)
	}
}

func TestLoadDungeonLootLedgerFailOpenAndMerge(t *testing.T) {
	rec := deadminesStubRec() // boss 639 matched
	baseSources := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "2589", Property: "designed", Layer: "world:polestar", ValueJSON: `[{"chance":13,"source_id":639,"source_kind":"npc"}]`},
	}
	meta := []oracle2.StatementRow{{Kind: "item", EntityID: "2589", Property: "name", ValueJSON: `"Defias Rapier"`}}

	// 1. Error from Ledger optional querier -> fail-open to canonical rows.
	errQ := ledgerLootStubQuerier{
		lootStubQuerier: &lootStubQuerier{
			stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: rec},
			sourceRows:  baseSources, metaRows: meta,
		},
		err: errors.New("synthetic ledger outage"),
	}
	rowsErr, totalErr, lerr := loadDungeonLoot(context.Background(), errQ, rec)
	if lerr != nil || totalErr != 1 || len(rowsErr) != 1 || rowsErr[0].ItemID != "2589" {
		t.Fatalf("fail-open loadDungeonLoot = rows=%d total=%d err=%v (%+v)", len(rowsErr), totalErr, lerr, rowsErr)
	}

	// 2. Successful Ledger batch query -> new pairs merged and names filled via ItemMetaRows.
	okQ := ledgerLootStubQuerier{
		lootStubQuerier: &lootStubQuerier{
			stubQuerier: &stubQuerier{meta: oracle2.BuildMeta{TargetBuild: "1.60.1.71619"}, rec: rec},
			sourceRows:  baseSources, metaRows: meta,
		},
		drops: []oracle2.LedgerDropRate{{ItemID: 5191, NPCID: 639, ChancePer10000: 2000, Layer: "community:foreverdb"}},
	}
	rowsOK, totalOK, lerr := loadDungeonLoot(context.Background(), okQ, rec)
	if lerr != nil || totalOK != 2 || len(rowsOK) != 2 {
		t.Fatalf("merged loadDungeonLoot = rows=%d total=%d err=%v", len(rowsOK), totalOK, lerr)
	}
	foundNew := false
	for _, r := range rowsOK {
		if r.ItemID == "5191" && r.ChanceText == "20%" && r.BossNPCID == 639 {
			foundNew = true
		}
		if strings.Contains(r.ItemName, "community:") {
			t.Errorf("layer leaked into item name: %+v", r)
		}
	}
	if !foundNew {
		t.Errorf("Ledger item 5191 at 20%% not in merged rows: %+v", rowsOK)
	}
}
