package records

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Additive quest Object starters + object additional object-started quests
// blocks from the shared oracle2 readers (annot:foreverfraddons
// quest.object_givers and the read-time object.quest_ids ∪ object_givers
// union). The rendered Object starters row count equals the quest API
// fields.object_givers_total by construction; the object extra block lists
// only net-new quest links (in_object_givers && !in_quest_ids) so it never
// duplicates an existing object quest-list link.

type QuestObjectStartersVM struct {
	Rows        []LinkedEntity
	Total       int
	Layer       string
	Build       string
	Source      string
	Attribution string
}

type ObjectStarterExtraQuestsVM struct {
	Rows        []LinkedEntity
	Total       int
	Layer       string
	Build       string
	Attribution string
}

// buildQuestObjectStarters reads the quest.object_givers field row and
// resolves held object names for the Object starters section. Returns nil when
// the quest holds no object_givers row (section omitted).
func buildQuestObjectStarters(
	ctx context.Context,
	byProp map[string]oracle2.FieldRow,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
) *QuestObjectStartersVM {
	r, ok := byProp["object_givers"]
	if !ok {
		return nil
	}
	parsed, ok := oracle2.ParseObjectGiversValue(r.ValueJSON)
	if !ok || parsed == nil || len(parsed.ObjectIDs) == 0 {
		return nil
	}
	ids := append([]int64(nil), parsed.ObjectIDs...)
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	refs := make([]oracle2.EntityRef, 0, len(ids))
	for _, oid := range ids {
		refs = append(refs, oracle2.EntityRef{Kind: "object", ID: strconv.FormatInt(oid, 10)})
	}
	if ensureNames != nil {
		_ = ensureNames(ctx, refs)
	}
	rows := make([]LinkedEntity, 0, len(ids))
	for _, oid := range ids {
		os := strconv.FormatInt(oid, 10)
		rows = append(rows, LinkedEntity{
			Href: "/objects/" + os,
			Name: lookupEntityName(allNames, "object", os, "Object"),
		})
	}
	layer := strings.TrimSpace(r.Layer)
	if layer == "" {
		layer = oracle2.ObjectGiversLayer
	}
	build := strings.TrimSpace(r.TargetBuild)
	if build == "" {
		build = strings.TrimSpace(parsed.TargetBuild)
	}
	if build == "" {
		build = oracle2.ObjectGiversBuild
	}
	source := strings.TrimSpace(r.Source)
	if source == "" {
		source = strings.TrimSpace(parsed.Source)
	}
	if source == "" {
		source = oracle2.ObjectGiversSource
	}
	attr := strings.TrimSpace(parsed.Attribution)
	if attr == "" {
		attr = oracle2.ForeverFraddonsAttribution
	}
	return &QuestObjectStartersVM{
		Rows:        rows,
		Total:       len(rows),
		Layer:       layer,
		Build:       build,
		Source:      source,
		Attribution: attr,
	}
}

// objectStarterQuestsQuerier is the optional object quest-starter union read
// extension used to read the shared oracle2 union for one object.
type objectStarterQuestsQuerier interface {
	ObjectStartersForObject(ctx context.Context, objectID int64) (*oracle2.ObjectStarterQuestsForObject, error)
}

func (p pgStatementQuerier) ObjectStartersForObject(ctx context.Context, objectID int64) (*oracle2.ObjectStarterQuestsForObject, error) {
	return oracle2.QueryObjectStartersForObject(ctx, p.pool, objectID)
}

// buildObjectStarterExtraQuests returns the additive "Additional
// object-started quests" VM for the net-new delta only (in_object_givers &&
// !in_quest_ids). Returns nil when the delta is empty (section omitted).
func buildObjectStarterExtraQuests(
	ctx context.Context,
	objectID int64,
	stmtSrc StatementQuerier,
	allNames map[oracle2.EntityRef]string,
	ensureNames func(context.Context, []oracle2.EntityRef) error,
) *ObjectStarterExtraQuestsVM {
	if objectID <= 0 || stmtSrc == nil {
		return nil
	}
	q, ok := stmtSrc.(objectStarterQuestsQuerier)
	if !ok {
		return nil
	}
	res, err := q.ObjectStartersForObject(ctx, objectID)
	if err != nil || res == nil {
		return nil
	}
	net := res.NetNew()
	if len(net) == 0 {
		return nil
	}
	sort.Slice(net, func(i, j int) bool { return net[i].QuestID < net[j].QuestID })
	refs := make([]oracle2.EntityRef, 0, len(net))
	for _, link := range net {
		refs = append(refs, oracle2.EntityRef{Kind: "quest", ID: strconv.FormatInt(link.QuestID, 10)})
	}
	if ensureNames != nil {
		_ = ensureNames(ctx, refs)
	}
	rows := make([]LinkedEntity, 0, len(net))
	for _, link := range net {
		qs := strconv.FormatInt(link.QuestID, 10)
		rows = append(rows, LinkedEntity{
			Href: "/quests/" + qs,
			Name: lookupEntityName(allNames, "quest", qs, "Quest"),
		})
	}
	return &ObjectStarterExtraQuestsVM{
		Rows:        rows,
		Total:       len(rows),
		Layer:       res.ObjectGiversLayerName(),
		Build:       res.ObjectGiversBuildString(),
		Attribution: res.ObjectGiversAttribution(),
	}
}
