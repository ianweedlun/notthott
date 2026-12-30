package records

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func syntheticLootUnionResult() *oracle2.NPCLootForNPC {
	dropVal := func(npcID int64, chance int) string {
		return fmt.Sprintf(`{"npcs":[{"npc_id":%d,"chance_per_10000":%d}],"count":1,"attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`, npcID, chance)
	}
	stmts := []oracle2.StatementRow{
		{Kind: "item_source", EntityID: "10", Property: "dropped_by", ValueJSON: dropVal(4306, 8600),
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop", TargetBuild: "1.60.1.71542"},
		{Kind: "item_source", EntityID: "11", Property: "dropped_by", ValueJSON: dropVal(4306, 0),
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop", TargetBuild: "1.60.1.71542"},
		{Kind: "item_source", EntityID: "12", Property: "dropped_by", ValueJSON: dropVal(4306, 2500),
			Layer: "annot:foreverfraddons", Source: "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / drop", TargetBuild: "1.60.1.71542"},
	}
	c30, c04 := 30.0, 0.4
	designed := []oracle2.NPCLootDesignedRow{
		{ItemID: 10, Origin: "designed", Chance: &c30, Layer: "world:polestar", Build: "1.60.1.71346", Source: "world:polestar item_source"},
		{ItemID: 13, Origin: "designed", Chance: &c04, Layer: "world:polestar", Build: "1.60.1.71346", Source: "world:polestar item_source"},
		{ItemID: 14, Origin: "recorded", Layer: "world:eglink", Build: "1.60.1.71542", Source: "world:eglink loot"},
	}
	names := map[int64]string{10: "Synthetic A", 11: "Synthetic B", 12: "Synthetic C", 13: "Synthetic D", 14: "Synthetic E"}
	res := oracle2.NPCLootForNPCFromStatements(4306, stmts, designed, names)
	return &res
}

type fakeLootStmtSrc struct {
	res *oracle2.NPCLootForNPC
}

func (f fakeLootStmtSrc) QueryStatementsByKinds(ctx context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

func (f fakeLootStmtSrc) LootDropsForNPC(ctx context.Context, npcID int64) (*oracle2.NPCLootForNPC, error) {
	return f.res, nil
}

// TestNPCLootVMRender pins the HTML Loot block: every union row is rendered
// (no cap), item links point at /items/<id> with [Name] links, and rate labels
// show exact % or the plain "drop rate unknown" (zero "held" wording outside
// <details>); attribution names the foreverfraddons GPL layer.
func TestNPCLootVMRender(t *testing.T) {
	res := syntheticLootUnionResult()
	vm := NPCLootForResult(res)
	if vm == nil {
		t.Fatal("NPCLootForResult(union) = nil, want Loot VM")
	}
	if vm.Total != 5 || len(vm.Rows) != 5 || vm.DroppedByTotal != 3 || vm.DesignedTotal != 3 {
		t.Fatalf("VM totals rows=%d total=%d dropped=%d designed=%d, want 5/5/3/3",
			len(vm.Rows), vm.Total, vm.DroppedByTotal, vm.DesignedTotal)
	}
	if vm.Build != "1.60.1.71542" {
		t.Errorf("VM build = %q, want 1.60.1.71542", vm.Build)
	}
	if !strings.Contains(vm.Attribution, "GPL-3.0") || !strings.Contains(vm.Attribution, "CC BY-SA 4.0") {
		t.Errorf("VM attribution = %q, want GPL + CC BY-SA 4.0", vm.Attribution)
	}

	var buf bytes.Buffer
	if err := NPCLootSection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render NPCLootSection: %v", err)
	}
	html := buf.String()
	for _, needle := range []string{
		`data-section="npc-loot"`, `aria-label="Loot"`, ">Loot<",
		`data-npc-loot-row="1"`, `data-item-id="10"`, `data-item-id="11"`, `data-item-id="12"`,
		`data-item-id="13"`, `data-item-id="14"`,
		`/items/10`, `[Synthetic A]`, `/items/13`, `[Synthetic D]`,
		`data-source="dropped_by+designed"`, `data-source="dropped_by"`, `data-source="designed"`,
		`data-loot-rate="86%"`, `data-loot-rate="drop rate unknown"`,
		"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
		"annot:foreverfraddons", "world:polestar", "1.60.1.71542",
	} {
		if !strings.Contains(html, needle) {
			t.Errorf("Loot HTML missing %q:\n%s", needle, html)
		}
	}
	if got := strings.Count(html, `data-npc-loot-row="1"`); got != len(vm.Rows) {
		t.Errorf("rendered Loot rows = %d, want %d", got, len(vm.Rows))
	}
	if got := strings.Count(html, "<tbody>"); got != 1 {
		t.Errorf("Loot tbody count = %d, want 1", got)
	}
	if strings.Contains(strings.ToLower(html), "wowhead") {
		t.Errorf("Loot HTML must never mention wowhead")
	}
	if strings.Contains(html, `data-loot-rate="0%"`) {
		t.Errorf("Loot HTML rendered a 0%% rate:\n%s", html)
	}
	if strings.Contains(html, `data-loot-rate="no held drop rate"`) || strings.Contains(html, `data-loot-rate="no held`) {
		t.Errorf("Loot HTML must not render the internal 'no held' rate wording:\n%s", html)
	}
	if strings.Contains(html, ">no held drop rate<") {
		t.Errorf("Loot HTML must not render 'no held drop rate' as a cell value:\n%s", html)
	}

	// Row model details.
	byID := map[int64]NPCLootRowVM{}
	for _, r := range vm.Rows {
		byID[r.ItemID] = r
	}
	if byID[10].SourceKey != "dropped_by+designed" || byID[10].RateText != "86%" || !byID[10].InDroppedBy || !byID[10].Designed {
		t.Errorf("row 10 VM = %+v", byID[10])
	}
	if byID[11].RateText != "drop rate unknown" || byID[11].Designed {
		t.Errorf("row 11 VM = %+v, want dropped_by-only drop rate unknown", byID[11])
	}
	if byID[13].RateText != "drop rate unknown" || byID[13].LootRecorded {
		t.Errorf("row 13 VM = %+v, want designed-only drop rate unknown", byID[13])
	}
	if byID[14].SourceKey != "recorded" {
		t.Errorf("row 14 VM = %+v, want recorded-only", byID[14])
	}

	// Empty/nil union -> nil VM (no Loot section).
	if got := NPCLootForResult(nil); got != nil {
		t.Errorf("nil union must produce nil VM, got %+v", got)
	}
	empty := oracle2.NPCLootForNPCFromStatements(288, nil, nil, nil)
	if got := NPCLootForResult(&empty); got != nil {
		t.Errorf("0-item NPC must produce nil VM, got %+v", got)
	}
}

// TestAttachNPCLootDisplay pins the detail-view wiring: NPCs with union rows
// get the Loot VM; 0-item NPCs and nil statement sources stay nil.
func TestAttachNPCLootDisplay(t *testing.T) {
	src := fakeLootStmtSrc{res: syntheticLootUnionResult()}
	dvm := &DetailViewModel{ID: "4306"}
	attachNPCLootDisplay(context.Background(), dvm, "4306", src)
	if dvm.NPCLoot == nil || len(dvm.NPCLoot.Rows) != 5 {
		t.Errorf("attachNPCLootDisplay did not attach VM: %+v", dvm.NPCLoot)
	}

	emptyRes := oracle2.NPCLootForNPCFromStatements(288, nil, nil, nil)
	empty := &DetailViewModel{ID: "288"}
	attachNPCLootDisplay(context.Background(), empty, "288", fakeLootStmtSrc{res: &emptyRes})
	if empty.NPCLoot != nil {
		t.Errorf("0-item NPC must not get a Loot VM: %+v", empty.NPCLoot)
	}

	bare := &DetailViewModel{ID: "4306"}
	attachNPCLootDisplay(context.Background(), bare, "4306", nil)
	if bare.NPCLoot != nil {
		t.Errorf("nil statement source must not attach VM: %+v", bare.NPCLoot)
	}
}
