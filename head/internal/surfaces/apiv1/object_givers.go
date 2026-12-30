package apiv1

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// objectStartersQuerier is the optional object quest-starter union read
// extension on Store backed by the shared oracle2 reader (object.quest_ids ∪
// reverse annot:foreverfraddons quest.object_givers).
type objectStartersQuerier interface {
	ObjectStartersForObject(ctx context.Context, objectID int64) (*oracle2.ObjectStarterQuestsForObject, error)
}

func (l livePGStore) ObjectStartersForObject(ctx context.Context, objectID int64) (*oracle2.ObjectStarterQuestsForObject, error) {
	return oracle2.QueryObjectStartersForObject(ctx, l.pool, objectID)
}

// attachSectionQuestObjectGivers adds the additive quest object-starter fields
// from the shared oracle2 quest.object_givers reader: fields.object_givers
// (sorted [{object_id, id, name, href}] rows), fields.object_givers_total and
// fields.object_givers_provenance. Only new keys are added; a quest with no
// held object starter omits every key (fields.givers/giver_npcs untouched).
func attachSectionQuestObjectGivers(ctx context.Context, sq sectionStatementQuerier, id string, ownStmts []oracle2.StatementRow, fields map[string]any) {
	if fields == nil {
		return
	}
	questID, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || questID <= 0 {
		return
	}
	givers, ok := oracle2.ObjectStartersForQuestFromStatements(questID, ownStmts)
	if !ok || givers == nil || len(givers.ObjectIDs) == 0 {
		return
	}
	ids := append([]int64(nil), givers.ObjectIDs...)
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	names := sectionEntityNames(ctx, sq, "object", ids)
	rows := make([]map[string]any, 0, len(ids))
	for _, oid := range ids {
		name := strings.TrimSpace(names[oid])
		if name == "" {
			name = fmt.Sprintf("Object %d", oid)
		}
		rows = append(rows, map[string]any{
			"object_id": oid,
			"id":        oid,
			"name":      name,
			"href":      fmt.Sprintf("/objects/%d", oid),
		})
	}
	layer := givers.Layer
	if strings.TrimSpace(layer) == "" {
		layer = oracle2.ObjectGiversLayer
	}
	attr := givers.Attribution
	if strings.TrimSpace(attr) == "" {
		attr = oracle2.ForeverFraddonsAttribution
	}
	source := givers.Source
	if strings.TrimSpace(source) == "" {
		source = oracle2.ObjectGiversSource
	}
	build := givers.TargetBuild
	if strings.TrimSpace(build) == "" {
		build = oracle2.ObjectGiversBuild
	}
	fields["object_givers"] = rows
	fields["object_givers_total"] = len(rows)
	fields["object_givers_provenance"] = map[string]any{
		"layer":         layer,
		"attribution":   attr,
		"source":        source,
		"target_build":  build,
		"slice_build":   givers.SliceBuild,
		"source_commit": givers.SourceCommit,
		"derivation":    givers.Derivation,
		"note":          oracle2.ObjectGiversNote,
	}
}

// attachSectionObjectStarterQuests adds the additive object-starter delta
// fields from the shared oracle2 object quest-starter union: only quests that
// are in reverse quest.object_givers and NOT already in the object's existing
// quest_ids field. fields.object_quest_ids/quest_links stay byte-identical;
// an object with no net-new starter quests omits the keys.
func attachSectionObjectStarterQuests(ctx context.Context, store Store, id string, fields map[string]any) {
	if fields == nil || store == nil {
		return
	}
	objectID, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || objectID <= 0 {
		return
	}
	q, ok := store.(objectStartersQuerier)
	if !ok {
		return
	}
	res, qerr := q.ObjectStartersForObject(ctx, objectID)
	if qerr != nil || res == nil {
		return
	}
	net := res.NetNew()
	if len(net) == 0 {
		return
	}
	rows := res.NetNewAPIRows()
	fields["object_starter_quests_extra"] = rows
	fields["object_starter_quests_extra_total"] = len(rows)
}
