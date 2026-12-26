package apiv1

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Additive fields.steps and fields.chain on /api/v1/quests/{id} only, mirroring
// the HTML `Quest steps` and `Quest chain` sections. Both packages use the same
// numeric ascending candidate order, the same kind='quest' existence filter
// BEFORE capping, the same per-group cap of 15, and byte-identical label strings.
// Optional query failures omit only these optional keys and keep base fields.

const questChainGroupCap = 15

type questStepsNPCRaw struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
}

type questStepsPrereqRaw struct {
	Quest int64  `json:"quest"`
	Mode  string `json:"mode"`
}

type questStepsTypedObjRaw struct {
	Count  *int64 `json:"count"`
	Kind   string `json:"kind"`
	N      int64  `json:"n"`
	Target *int64 `json:"target"`
}

type questStepsRelRaw struct {
	RelationType   string `json:"relation_type"`
	RelatedQuestID int64  `json:"related_quest_id"`
}

func questStepsAppendUniqueStr(dst []string, s string) []string {
	if s == "" {
		return dst
	}
	for _, have := range dst {
		if have == s {
			return dst
		}
	}
	return append(dst, s)
}

// questStepsCountableObjectiveKind reports whether kind has a player-facing
// countable step label; event/unidentified/unknown kinds are omitted from bullets.
func questStepsCountableObjectiveKind(kind string) bool {
	switch kind {
	case "item", "kill", "talk", "object", "npc":
		return true
	}
	return false
}

// questStepsKeepObjective mirrors records.questKeepObjective: only countable
// kinds with a positive non-null target render as step bullets.
func questStepsKeepObjective(o questStepsTypedObjRaw) bool {
	return questStepsCountableObjectiveKind(o.Kind) && o.Target != nil && *o.Target > 0
}

// questStepsObjectiveParts mirrors records.questObjectiveParts 1:1. Callers must
// only pass retained objectives (questStepsKeepObjective). Non-positive or null
// count renders an unquantified verb label with no number and no multiplication sign.
func questStepsObjectiveParts(kind string, count *int64, target int64, targetExists bool, targetName string) (label string) {
	var verb, fallback string
	switch kind {
	case "item":
		verb, fallback = "Collect", fmt.Sprintf("Item #%d", target)
	case "kill":
		verb, fallback = "Kill", fmt.Sprintf("NPC #%d", target)
	case "talk":
		verb, fallback = "Talk to", fmt.Sprintf("NPC #%d", target)
	case "object":
		verb, fallback = "Use", fmt.Sprintf("Object #%d", target)
	case "npc":
		verb, fallback = "Target", fmt.Sprintf("NPC #%d", target)
	default:
		return ""
	}
	namePart := fallback
	if targetExists && targetName != "" {
		namePart = "[" + targetName + "]"
	}
	if count != nil && *count > 0 {
		return fmt.Sprintf("%s %d × %s", verb, *count, namePart)
	}
	return fmt.Sprintf("%s %s", verb, namePart)
}

func questStepsSortedCandIDs(m map[int64]string) []int64 {
	ids := make([]int64, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func questStepsAttach(ctx context.Context, store Store, id string, rows []oracle2.FieldRow, fields map[string]any) {
	if fields == nil || store == nil {
		return
	}
	sq, _ := store.(sectionStatementQuerier)
	if sq == nil {
		return
	}
	byProp := make(map[string]oracle2.FieldRow, len(rows))
	for _, r := range rows {
		byProp[r.Property] = r
	}

	// Chain relation rows for this quest (optional query: failure omits optional fields).
	relRows, err := sq.SectionStatements(ctx, []string{"quest_relation"}, []string{id})
	if err != nil {
		return
	}
	prevCand := map[int64]string{}
	nextCand := map[int64]string{}
	bcCand := map[int64]string{}
	grpCand := map[int64]string{}
	chainLayers := make([]string, 0, 2)
	for _, st := range relRows {
		if st.Kind != "quest_relation" || st.Property != "relations" || st.EntityID != id {
			continue
		}
		arr, ok := sectionDecodeArray[questStepsRelRaw](st.ValueJSON)
		if !ok {
			continue
		}
		for _, e := range arr {
			if e.RelatedQuestID <= 0 {
				continue
			}
			switch e.RelationType {
			case "pre_quest_single":
				if _, exists := prevCand[e.RelatedQuestID]; !exists {
					prevCand[e.RelatedQuestID] = "pre_quest_single"
				}
			case "next_in_chain":
				if _, exists := nextCand[e.RelatedQuestID]; !exists {
					nextCand[e.RelatedQuestID] = "next_in_chain"
				}
			case "breadcrumb":
				if _, exists := bcCand[e.RelatedQuestID]; !exists {
					bcCand[e.RelatedQuestID] = "breadcrumb"
				}
			case "in_group_with":
				if _, exists := grpCand[e.RelatedQuestID]; !exists {
					grpCand[e.RelatedQuestID] = "in_group_with"
				}
			}
		}
		chainLayers = questStepsAppendUniqueStr(chainLayers, st.Layer)
	}
	if r, ok := byProp["prereq"]; ok {
		if arr, ok := sectionDecodeArray[questStepsPrereqRaw](r.ValueJSON); ok {
			for _, pr := range arr {
				if pr.Quest <= 0 {
					continue
				}
				if _, exists := prevCand[pr.Quest]; !exists {
					prevCand[pr.Quest] = "prereq"
				}
			}
			if len(arr) > 0 {
				chainLayers = questStepsAppendUniqueStr(chainLayers, r.Layer)
			}
		}
	}

	var giverLinks, finisherLinks []questStepsNPCRaw
	if r, ok := byProp["givers"]; ok {
		giverLinks, _ = sectionDecodeArray[questStepsNPCRaw](r.ValueJSON)
	}
	if r, ok := byProp["finishers"]; ok {
		finisherLinks, _ = sectionDecodeArray[questStepsNPCRaw](r.ValueJSON)
	}
	objectiveText := ""
	if r, ok := byProp["objective_text"]; ok {
		if s, ok := oracle2.DecodeJSONString(r.ValueJSON); ok {
			objectiveText = s
		}
	}
	var typedObjs []questStepsTypedObjRaw
	if r, ok := byProp["typed_objectives"]; ok {
		typedObjs, _ = sectionDecodeArray[questStepsTypedObjRaw](r.ValueJSON)
	}

	idSet := map[string]bool{}
	addID := func(n int64) {
		if n > 0 {
			idSet[strconv.FormatInt(n, 10)] = true
		}
	}
	for qid := range prevCand {
		addID(qid)
	}
	for qid := range nextCand {
		addID(qid)
	}
	for qid := range bcCand {
		addID(qid)
	}
	for qid := range grpCand {
		addID(qid)
	}
	for _, l := range append(append([]questStepsNPCRaw{}, giverLinks...), finisherLinks...) {
		addID(l.ID)
	}
	for _, o := range typedObjs {
		if o.Target != nil {
			addID(*o.Target)
		}
	}
	lookupIDs := make([]string, 0, len(idSet))
	for s := range idSet {
		lookupIDs = append(lookupIDs, s)
	}
	sort.Strings(lookupIDs)

	existsByKind := map[string]map[string]bool{}
	nameByKind := map[string]map[string]string{}
	lookupKind := func(k string) bool {
		return k == "quest" || k == "item" || k == "npc" || k == "object"
	}
	if len(lookupIDs) > 0 {
		lrows, err := sq.SectionStatements(ctx, []string{"quest", "item", "npc", "object"}, lookupIDs)
		if err != nil {
			return
		}
		for _, st := range lrows {
			if !lookupKind(st.Kind) {
				continue
			}
			if existsByKind[st.Kind] == nil {
				existsByKind[st.Kind] = map[string]bool{}
			}
			if nameByKind[st.Kind] == nil {
				nameByKind[st.Kind] = map[string]string{}
			}
			existsByKind[st.Kind][st.EntityID] = true
			if nameByKind[st.Kind][st.EntityID] == "" {
				if (st.Kind == "quest" && st.Property == "title") || (st.Kind != "quest" && st.Property == "name") {
					if s, ok := oracle2.DecodeJSONString(st.ValueJSON); ok && strings.TrimSpace(s) != "" {
						nameByKind[st.Kind][st.EntityID] = strings.TrimSpace(s)
					}
				}
			}
		}
	}
	targetExists := func(kind, idStr string) bool {
		return existsByKind[kind] != nil && existsByKind[kind][idStr]
	}
	targetName := func(kind, idStr string) string {
		return nameByKind[kind][idStr]
	}

	// Build fields.steps.
	giversOut := make([]map[string]any, 0, len(giverLinks))
	for _, l := range giverLinks {
		if l.ID <= 0 {
			continue
		}
		kind := l.Kind
		if kind == "" {
			kind = "npc"
		}
		ns := strconv.FormatInt(l.ID, 10)
		nm := targetName(kind, ns)
		if nm == "" {
			nm = fmt.Sprintf("%s %s", strings.ToUpper(kind), ns)
		}
		giversOut = append(giversOut, map[string]any{"id": l.ID, "name": nm})
	}
	finishersOut := make([]map[string]any, 0, len(finisherLinks))
	for _, l := range finisherLinks {
		if l.ID <= 0 {
			continue
		}
		kind := l.Kind
		if kind == "" {
			kind = "npc"
		}
		ns := strconv.FormatInt(l.ID, 10)
		nm := targetName(kind, ns)
		if nm == "" {
			nm = fmt.Sprintf("%s %s", strings.ToUpper(kind), ns)
		}
		finishersOut = append(finishersOut, map[string]any{"id": l.ID, "name": nm})
	}
	objsOut := make([]map[string]any, 0, len(typedObjs))
	stepLayers := make([]string, 0, 3)
	if len(giversOut) > 0 {
		if r, ok := byProp["givers"]; ok {
			stepLayers = questStepsAppendUniqueStr(stepLayers, r.Layer)
		}
	}
	if len(finishersOut) > 0 {
		if r, ok := byProp["finishers"]; ok {
			stepLayers = questStepsAppendUniqueStr(stepLayers, r.Layer)
		}
	}
	for _, o := range typedObjs {
		if !questStepsKeepObjective(o) {
			continue
		}
		lkKind := ""
		switch o.Kind {
		case "item":
			lkKind = "item"
		case "kill", "talk", "npc":
			lkKind = "npc"
		case "object":
			lkKind = "object"
		}
		tidStr := strconv.FormatInt(*o.Target, 10)
		ex := lkKind != "" && targetExists(lkKind, tidStr)
		tname := ""
		if lkKind != "" {
			tname = targetName(lkKind, tidStr)
		}
		label := questStepsObjectiveParts(o.Kind, o.Count, *o.Target, ex, tname)
		var countOut any
		if o.Count != nil {
			countOut = *o.Count
		}
		objsOut = append(objsOut, map[string]any{
			"kind": o.Kind, "count": countOut, "target": *o.Target, "target_name": tname, "label": label,
		})
	}
	if len(objsOut) > 0 {
		if r, ok := byProp["typed_objectives"]; ok {
			stepLayers = questStepsAppendUniqueStr(stepLayers, r.Layer)
		}
	}
	fields["steps"] = map[string]any{
		"givers":         giversOut,
		"finishers":      finishersOut,
		"objective_text": objectiveText,
		"objectives":     objsOut,
		"layers":         stepLayers,
	}

	// Build fields.chain (existence filter BEFORE cap; arrays match HTML links).
	buildGroup := func(cand map[int64]string) ([]map[string]any, int) {
		ids := questStepsSortedCandIDs(cand)
		valid := make([]map[string]any, 0, len(ids))
		for _, qid := range ids {
			qs := strconv.FormatInt(qid, 10)
			if targetExists("quest", qs) {
				title := targetName("quest", qs)
				if title == "" {
					title = fmt.Sprintf("Quest #%d", qid)
				}
				valid = append(valid, map[string]any{"id": qid, "title": title, "relation": cand[qid]})
			}
		}
		total := len(valid)
		if len(valid) > questChainGroupCap {
			valid = valid[:questChainGroupCap]
		}
		return valid, total
	}
	prevList, prevTotal := buildGroup(prevCand)
	nextList, nextTotal := buildGroup(nextCand)
	bcList, bcTotal := buildGroup(bcCand)
	grpList, grpTotal := buildGroup(grpCand)
	fields["chain"] = map[string]any{
		"previous":          prevList,
		"next":              nextList,
		"breadcrumbs":       bcList,
		"group":             grpList,
		"previous_total":    prevTotal,
		"next_total":        nextTotal,
		"breadcrumbs_total": bcTotal,
		"group_total":       grpTotal,
		"layers":            chainLayers,
	}
}
