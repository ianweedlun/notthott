package records

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Read-time union of the held quest givers/finishers typed-link field rows
// with the additive annot:foreverfraddons quest.ffdb_giver_npcs /
// quest.ffdb_finisher_npcs net-new NPC ids. Runs once on the request-local
// fieldRows copy before names/links/view-model assembly so the Given by /
// Finished by sections, quest map locations and provenance drawer all see the
// same union exactly once. Shared store caches are never mutated.
func mergeQuestNPCFillFieldRows(kind string, rows []oracle2.FieldRow) []oracle2.FieldRow {
	if kind != "quest" || len(rows) == 0 {
		return rows
	}
	giverFill := questFillNPCIDs(rows, oracle2.QuestGiverFillProperty)
	finisherFill := questFillNPCIDs(rows, oracle2.QuestFinisherFillProperty)
	if len(giverFill) == 0 && len(finisherFill) == 0 {
		return rows
	}
	fillRows := map[string]oracle2.FieldRow{}
	for _, r := range rows {
		if r.Property == oracle2.QuestGiverFillProperty || r.Property == oracle2.QuestFinisherFillProperty {
			if _, exists := fillRows[r.Property]; !exists {
				fillRows[r.Property] = r
			}
		}
	}
	out := make([]oracle2.FieldRow, len(rows))
	copy(out, rows)

	apply := func(prop, fillProp string, fillIDs []int64) {
		if len(fillIDs) == 0 {
			return
		}
		for i := range out {
			if out[i].Property != prop {
				continue
			}
			merged := oracle2.ApplyQuestNPCFillToRefMaps(decodeQuestRefMaps(out[i].ValueJSON), fillIDs)
			if raw, err := json.Marshal(merged); err == nil {
				out[i].ValueJSON = string(raw)
			}
			return
		}
		// No base givers/finishers field row held: synthesize the view row from
		// the fill so the section renders the held NPC links.
		merged := oracle2.ApplyQuestNPCFillToRefMaps(nil, fillIDs)
		raw, err := json.Marshal(merged)
		if err != nil {
			return
		}
		fr := fillRows[fillProp]
		out = append(out, oracle2.FieldRow{
			Kind:           "quest",
			EntityID:       fr.EntityID,
			Property:       prop,
			ValueJSON:      string(raw),
			Layer:          fr.Layer,
			Source:         fr.Source,
			TargetBuild:    fr.TargetBuild,
			StatementCount: 1,
		})
	}
	apply("givers", oracle2.QuestGiverFillProperty, giverFill)
	apply("finishers", oracle2.QuestFinisherFillProperty, finisherFill)
	return out
}

func questFillNPCIDs(rows []oracle2.FieldRow, property string) []int64 {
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

func decodeQuestRefMaps(raw string) []map[string]any {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var direct []map[string]any
	if err := json.Unmarshal([]byte(trimmed), &direct); err == nil {
		return direct
	}
	var inner string
	if err := json.Unmarshal([]byte(trimmed), &inner); err == nil {
		if err := json.Unmarshal([]byte(strings.TrimSpace(inner)), &direct); err == nil {
			return direct
		}
	}
	return nil
}
