package apiv1

import (
	"sort"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// attachSectionQuestNPCFill unions the additive annot:foreverfraddons
// quest.ffdb_giver_npcs / quest.ffdb_finisher_npcs net-new NPC ids into the
// read-time fields.givers / fields.finishers lists, deduped strictly by
// (kind, id) via the shared oracle2 helper. Base item/object entries are
// preserved untouched; if a quest holds a fill but no base givers/finishers
// row, the union starts from the fill list. Only this read-time view is
// changed — the stored quest.givers/quest.finishers statements and provenance
// rows stay raw.
func attachSectionQuestNPCFill(rows []oracle2.FieldRow, fields map[string]any) {
	if fields == nil || len(rows) == 0 {
		return
	}
	giverFill := sectionQuestFillNPCIDs(rows, oracle2.QuestGiverFillProperty)
	if len(giverFill) > 0 {
		base, _ := fields["givers"].([]any)
		fields["givers"] = oracle2.ApplyQuestNPCFillToRefAny(base, giverFill)
	}
	finisherFill := sectionQuestFillNPCIDs(rows, oracle2.QuestFinisherFillProperty)
	if len(finisherFill) > 0 {
		base, _ := fields["finishers"].([]any)
		fields["finishers"] = oracle2.ApplyQuestNPCFillToRefAny(base, finisherFill)
	}
}

func sectionQuestFillNPCIDs(rows []oracle2.FieldRow, property string) []int64 {
	seen := map[int64]bool{}
	var out []int64
	for _, r := range rows {
		if r.Property != property {
			continue
		}
		parsed, ok := oracle2.ParseQuestNPCFillValue(r.ValueJSON)
		if !ok || parsed == nil {
			continue
		}
		for _, id := range parsed.NPCIDs {
			if id <= 0 || seen[id] {
				continue
			}
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func uniquePositiveIDs(ids []int64) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}
