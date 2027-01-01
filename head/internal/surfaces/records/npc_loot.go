package records

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Additive NPC Loot block from the shared held loot-drop union
// (annot:foreverfraddons item_source.dropped_by recorded loot-drop table +
// held designed/recorded item_source rows naming the NPC). The rendered Loot
// table row count equals the record API fields.loot_total by construction.

type NPCLootRowVM struct {
	ItemID      int64
	ItemLink    LinkedEntity
	IconID      int64
	Quality     *int
	InDroppedBy bool
	LootRecorded bool
	Designed    bool
	SourceKey   string
	RateText    string
	Layer       string
}

type NPCLootVM struct {
	Rows            []NPCLootRowVM
	Total           int
	DroppedByTotal  int
	DesignedTotal   int
	Layers          []string
	LayerText       string
	Build           string
	Attribution     string
	Note            string
}

// NPCLootForResult converts the shared oracle2 union result into the HTML Loot
// block VM. Returns nil when the NPC holds no union loot rows (no Loot section
// rendered, matching sibling optional sections).
func NPCLootForResult(res *oracle2.NPCLootForNPC) *NPCLootVM {
	if res == nil || len(res.Rows) == 0 {
		return nil
	}
	vm := &NPCLootVM{
		Rows:           make([]NPCLootRowVM, 0, len(res.Rows)),
		Total:          len(res.Rows),
		DroppedByTotal: res.DroppedByTotal,
		DesignedTotal:  res.DesignedTotal,
		Layers:         res.LayerNames(),
		LayerText:      strings.Join(res.LayerNames(), " + "),
		Build:          res.TargetBuild(),
		Attribution:    res.AttributionText(),
		Note:           res.NoteText(),
	}
	for _, r := range res.Rows {
		vm.Rows = append(vm.Rows, NPCLootRowVM{
			ItemID:       r.ItemID,
			ItemLink:     LinkedEntity{Href: fmt.Sprintf("/items/%d", r.ItemID), Name: r.Name},
			InDroppedBy:  r.InDroppedBy,
			LootRecorded: r.InDroppedBy,
			Designed:     r.Designed,
			SourceKey:    r.OriginKey(),
			RateText:     npcLootRateLabel(r.RateText),
			Layer:        r.Layer,
		})
	}
	return vm
}

// npcLootQuerier is the optional reverse loot-drop read extension used to read
// the shared oracle2 union for one NPC.
type npcLootQuerier interface {
	LootDropsForNPC(ctx context.Context, npcID int64) (*oracle2.NPCLootForNPC, error)
}

func (p pgStatementQuerier) LootDropsForNPC(ctx context.Context, npcID int64) (*oracle2.NPCLootForNPC, error) {
	return oracle2.QueryNPCLootForNPCMerged(ctx, p.pool, npcID)
}

// attachNPCLootDisplay sets vm.NPCLoot when the NPC holds union loot rows;
// otherwise the Loot block is omitted.
func attachNPCLootDisplay(ctx context.Context, vm *DetailViewModel, id string, stmtSrc StatementQuerier) {
	if vm == nil {
		return
	}
	npcID, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || npcID <= 0 {
		return
	}
	pq, ok := stmtSrc.(npcLootQuerier)
	if !ok {
		return
	}
	res, qerr := pq.LootDropsForNPC(ctx, npcID)
	if qerr != nil {
		return
	}
	vm.NPCLoot = NPCLootForResult(res)
	enrichNPCLootRowMeta(ctx, stmtSrc, vm.NPCLoot)
}

// enrichNPCLootRowMeta resolves client icons and quality colors for every
// rendered Loot row in one batched query.
func enrichNPCLootRowMeta(ctx context.Context, stmtSrc StatementQuerier, vm *NPCLootVM) {
	if vm == nil || len(vm.Rows) == 0 {
		return
	}
	ids := make([]int64, 0, len(vm.Rows))
	for _, r := range vm.Rows {
		ids = append(ids, r.ItemID)
	}
	meta := resolveItemRowMeta(ctx, stmtSrc, ids)
	for i := range vm.Rows {
		m, ok := meta[vm.Rows[i].ItemID]
		if !ok {
			continue
		}
		vm.Rows[i].IconID = m.IconID
		vm.Rows[i].Quality = m.Quality
		vm.Rows[i].ItemLink.Quality = m.Quality
	}
}
