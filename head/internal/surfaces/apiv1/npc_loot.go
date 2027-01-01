package apiv1

import (
	"context"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// npcLootQuerier is the optional reverse loot-drop read extension on Store
// backed by the shared oracle2 union reader (annot:foreverfraddons
// item_source.dropped_by + held designed/recorded item_source rows naming the
// NPC).
type npcLootQuerier interface {
	LootDropsForNPC(ctx context.Context, npcID int64) (*oracle2.NPCLootForNPC, error)
}

func (l livePGStore) LootDropsForNPC(ctx context.Context, npcID int64) (*oracle2.NPCLootForNPC, error) {
	return oracle2.QueryNPCLootForNPCMerged(ctx, l.pool, npcID)
}

// attachSectionNpcLoot adds the additive NPC Loot fields from the shared
// loot-drop union: fields.loot (full sorted list of every union item),
// loot_total, loot_dropped_by_total, loot_designed_total and
// loot_provenance. Only new keys are added; an NPC with no held loot rows
// omits every loot key (matching sibling optional section behavior).
func attachSectionNpcLoot(ctx context.Context, store Store, id string, fields map[string]any) {
	if fields == nil || store == nil {
		return
	}
	npcID, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || npcID <= 0 {
		return
	}
	q, ok := store.(npcLootQuerier)
	if !ok {
		return
	}
	res, err := q.LootDropsForNPC(ctx, npcID)
	if err != nil || res == nil || len(res.Rows) == 0 {
		return
	}
	rows := res.APIRows()
	fields["loot"] = rows
	fields["loot_total"] = len(rows)
	fields["loot_dropped_by_total"] = res.DroppedByTotal
	fields["loot_designed_total"] = res.DesignedTotal
	fields["loot_provenance"] = map[string]any{
		"layers":       res.LayerNames(),
		"attribution":  res.AttributionText(),
		"source":       res.SourceText(),
		"target_build": res.TargetBuild(),
		"note":         res.NoteText(),
	}
}
