package records

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Quest steps and Quest chain additive sections on /quests/{id}. Both mirror
// the apiv1 additive fields (`fields.steps` and `fields.chain`): the same
// deterministic candidate order (ascending numeric quest ID), the same
// existence filter against kind='quest' statements before the cap, and the
// same fixed per-group cap so HTML link lists equal JSON arrays 1-to-1.

const (
	questChainGroupCap   = 15
	questChainMissingCap = 5
)

type QuestStepNPC struct {
	ID   int64
	Name string
	Href string
}

type QuestStepObjectiveVM struct {
	Kind     string
	Count    int64
	Target   int64
	Label    string // exact visible label text, shared verbatim with API objectives[].label
	Prefix   string // text before the bracketed link when LinkHref != ""
	LinkHref string // "" when target must render unlinked
	LinkName string // unbracketed target name passed to render.RecordLink
}

type QuestStepsVM struct {
	Givers         []QuestStepNPC
	Finishers      []QuestStepNPC
	ObjectiveText  string
	Objectives     []QuestStepObjectiveVM
	ObjectiveLayer string
	Layers         []string
	LayerNote      string
}

type QuestChainItemVM struct {
	ID       int64
	Title    string
	Relation string
	Href     string
}

type QuestChainGroupVM struct {
	Key        string
	Label      string
	Items      []QuestChainItemVM
	Total      int
	MissingIDs []int64
}

type QuestChainVM struct {
	Groups       []QuestChainGroupVM
	HasLinks     bool
	LookupFailed bool
	Layers       []string
	LayerNote    string
}

type questRelationEntry struct {
	RelationType   string `json:"relation_type"`
	RelatedQuestID int64  `json:"related_quest_id"`
}

func questAppendUniqueString(dst []string, s string) []string {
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

// questObjectiveParts returns the exact label string and optional link pieces
// for one typed_objectives entry. Mirrored 1:1 by questStepsObjectiveParts in
// apiv1 so HTML data-label and API label strings are byte-identical.
func questObjectiveParts(kind string, count, target int64, targetExists bool, targetName string) (label, prefix, href, linkName string) {
	tid := strconv.FormatInt(target, 10)
	switch kind {
	case "item":
		if targetExists && targetName != "" {
			return fmt.Sprintf("Collect %d × [%s]", count, targetName), fmt.Sprintf("Collect %d × ", count), "/items/" + tid, targetName
		}
		return fmt.Sprintf("Collect %d × Item #%d", count, target), "", "", ""
	case "kill":
		if targetExists && targetName != "" {
			return fmt.Sprintf("Kill %d × [%s]", count, targetName), fmt.Sprintf("Kill %d × ", count), "/npcs/" + tid, targetName
		}
		return fmt.Sprintf("Kill %d × NPC #%d", count, target), "", "", ""
	case "talk":
		if targetExists && targetName != "" {
			return fmt.Sprintf("Talk to %d × [%s]", count, targetName), fmt.Sprintf("Talk to %d × ", count), "/npcs/" + tid, targetName
		}
		return fmt.Sprintf("Talk to %d × NPC #%d", count, target), "", "", ""
	case "object":
		if targetExists && targetName != "" {
			return fmt.Sprintf("Use %d × [%s]", count, targetName), fmt.Sprintf("Use %d × ", count), "/objects/" + tid, targetName
		}
		return fmt.Sprintf("Use %d × Object #%d", count, target), "", "", ""
	case "npc":
		if targetExists && targetName != "" {
			return fmt.Sprintf("Target %d × [%s]", count, targetName), fmt.Sprintf("Target %d × ", count), "/npcs/" + tid, targetName
		}
		return fmt.Sprintf("Target %d × NPC #%d", count, target), "", "", ""
	default:
		lbl := "Objective"
		switch kind {
		case "event":
			lbl = "Event"
		case "unidentified", "":
			lbl = "Objective"
		default:
			lbl = strings.ToUpper(kind[:1]) + kind[1:]
		}
		return fmt.Sprintf("%s %d × target #%d", lbl, count, target), "", "", ""
	}
}

func questSortedCandidateIDs(m map[int64]string) []int64 {
	ids := make([]int64, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func buildQuestStepsAndChain(ctx context.Context, id string, byProp map[string]oracle2.FieldRow, baseNames map[oracle2.EntityRef]string, stmtSrc StatementQuerier) (*QuestStepsVM, *QuestChainVM) {
	// 1. Givers / finishers in exact held fields order (same source as fields table).
	var giverLinks, finisherLinks []jsonEntityLink
	if r, ok := byProp["givers"]; ok {
		giverLinks, _ = decodeJSONArray[jsonEntityLink](r.ValueJSON)
	}
	if r, ok := byProp["finishers"]; ok {
		finisherLinks, _ = decodeJSONArray[jsonEntityLink](r.ValueJSON)
	}

	// 2. Objectives text and typed objectives.
	objectiveText := ""
	if r, ok := byProp["objective_text"]; ok {
		if s, ok := oracle2.DecodeJSONString(r.ValueJSON); ok {
			objectiveText = s
		}
	}
	var typedObjs []jsonTypedObjective
	if r, ok := byProp["typed_objectives"]; ok {
		typedObjs, _ = decodeJSONArray[jsonTypedObjective](r.ValueJSON)
	}

	// 3. Chain candidates from quest_relation + prereq.
	prevCand := map[int64]string{}
	nextCand := map[int64]string{}
	bcCand := map[int64]string{}
	grpCand := map[int64]string{}
	var chainLayers []string
	relStmtFailed := false
	if stmtSrc != nil {
		relRows, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"quest_relation"}, []string{id})
		if err != nil {
			relStmtFailed = true
		} else {
			for _, st := range relRows {
				if st.Kind != "quest_relation" || st.Property != "relations" || st.EntityID != id {
					continue
				}
				arr, ok := decodeJSONArray[questRelationEntry](st.ValueJSON)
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
				chainLayers = questAppendUniqueString(chainLayers, st.Layer)
			}
		}
	}
	if r, ok := byProp["prereq"]; ok {
		if arr, ok := decodeJSONArray[jsonPrereq](r.ValueJSON); ok {
			for _, pr := range arr {
				if pr.Quest <= 0 {
					continue
				}
				if _, exists := prevCand[pr.Quest]; !exists {
					prevCand[pr.Quest] = "prereq"
				}
			}
			if len(arr) > 0 {
				chainLayers = questAppendUniqueString(chainLayers, r.Layer)
			}
		}
	}

	// 4. One batched cross-entity statement read for existence + names.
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
	for _, l := range append(append([]jsonEntityLink{}, giverLinks...), finisherLinks...) {
		addID(l.ID)
	}
	for _, o := range typedObjs {
		addID(o.Target)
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
	if stmtSrc != nil && len(lookupIDs) > 0 {
		lrows, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"quest", "item", "npc", "object"}, lookupIDs)
		if err == nil {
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
	}
	targetExists := func(kind, idStr string) bool {
		return existsByKind[kind] != nil && existsByKind[kind][idStr]
	}
	targetName := func(kind, idStr string) string {
		if n := nameByKind[kind][idStr]; n != "" {
			return n
		}
		return baseNames[oracle2.EntityRef{Kind: kind, ID: idStr}]
	}

	// 5. Build Steps VM.
	stepsVM := &QuestStepsVM{
		Givers:        make([]QuestStepNPC, 0, len(giverLinks)),
		Finishers:     make([]QuestStepNPC, 0, len(finisherLinks)),
		ObjectiveText: objectiveText,
		Objectives:    make([]QuestStepObjectiveVM, 0, len(typedObjs)),
	}
	var stepLayers []string
	buildNPCs := func(links []jsonEntityLink) []QuestStepNPC {
		out := make([]QuestStepNPC, 0, len(links))
		for _, l := range links {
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
			out = append(out, QuestStepNPC{ID: l.ID, Name: nm, Href: entityHref(kind, ns)})
		}
		return out
	}
	stepsVM.Givers = buildNPCs(giverLinks)
	stepsVM.Finishers = buildNPCs(finisherLinks)
	if len(stepsVM.Givers) > 0 {
		if r, ok := byProp["givers"]; ok {
			stepLayers = questAppendUniqueString(stepLayers, r.Layer)
		}
	}
	if len(stepsVM.Finishers) > 0 {
		if r, ok := byProp["finishers"]; ok {
			stepLayers = questAppendUniqueString(stepLayers, r.Layer)
		}
	}
	for _, o := range typedObjs {
		lkKind := ""
		switch o.Kind {
		case "item":
			lkKind = "item"
		case "kill", "talk", "npc":
			lkKind = "npc"
		case "object":
			lkKind = "object"
		}
		tidStr := strconv.FormatInt(o.Target, 10)
		ex := lkKind != "" && targetExists(lkKind, tidStr)
		tname := ""
		if lkKind != "" {
			tname = targetName(lkKind, tidStr)
		}
		label, prefix, href, linkName := questObjectiveParts(o.Kind, o.Count, o.Target, ex, tname)
		stepsVM.Objectives = append(stepsVM.Objectives, QuestStepObjectiveVM{
			Kind: o.Kind, Count: o.Count, Target: o.Target,
			Label: label, Prefix: prefix, LinkHref: href, LinkName: linkName,
		})
	}
	if len(stepsVM.Objectives) > 0 {
		stepsVM.ObjectiveLayer = byProp["typed_objectives"].Layer
		stepLayers = questAppendUniqueString(stepLayers, stepsVM.ObjectiveLayer)
	}
	stepsVM.Layers = stepLayers
	stepsVM.LayerNote = strings.Join(stepLayers, " · ")

	// 6. Build Chain VM: existence filter BEFORE cap; sorted by quest ID.
	buildGroup := func(key, label string, cand map[int64]string) (QuestChainGroupVM, int) {
		ids := questSortedCandidateIDs(cand)
		valid := make([]QuestChainItemVM, 0, len(ids))
		var missing []int64
		for _, qid := range ids {
			qs := strconv.FormatInt(qid, 10)
			if targetExists("quest", qs) {
				title := targetName("quest", qs)
				if title == "" {
					title = fmt.Sprintf("Quest #%d", qid)
				}
				valid = append(valid, QuestChainItemVM{
					ID: qid, Title: title, Relation: cand[qid], Href: "/quests/" + qs,
				})
			} else {
				missing = append(missing, qid)
			}
		}
		total := len(valid)
		if len(valid) > questChainGroupCap {
			valid = valid[:questChainGroupCap]
		}
		if len(missing) > questChainMissingCap {
			missing = missing[:questChainMissingCap]
		}
		if total == 0 {
			return QuestChainGroupVM{}, 0
		}
		return QuestChainGroupVM{Key: key, Label: label, Items: valid, Total: total, MissingIDs: missing}, total
	}

	chainVM := &QuestChainVM{Layers: chainLayers, LayerNote: strings.Join(chainLayers, " · ")}
	var groups []QuestChainGroupVM
	for _, spec := range []struct {
		key, label string
		cand       map[int64]string
	}{
		{"previous", "Previous / prerequisite quests", prevCand},
		{"next", "Next quest", nextCand},
		{"breadcrumbs", "Breadcrumb quests", bcCand},
		{"group", "In group with", grpCand},
	} {
		g, n := buildGroup(spec.key, spec.label, spec.cand)
		if n > 0 {
			groups = append(groups, g)
		}
	}
	chainVM.Groups = groups
	chainVM.HasLinks = len(groups) > 0
	chainVM.LookupFailed = !chainVM.HasLinks && relStmtFailed
	return stepsVM, chainVM
}
