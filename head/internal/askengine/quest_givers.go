package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Deterministic quest.givers intent: quest pickup / giver questions answered
// from the quest's held givers field (npc + item entries) unioned with the
// Slice 12 object_givers object-starter links (qg 'o' refs). The union count
// equals the sum of distinct (kind, id) giver links held for the quest.
//
//	"who gives quest <id/title>?"                 -> quest.givers
//	"where do I pick up quest <id/title>?"        -> quest.givers
//	"where can/do I get quest <id/title>?"        -> quest.givers
//	"where do I pick up <title>?" (no "item")     -> quest.givers when it resolves to a quest
//
// Explicit "quest" phrasings are intercepted before item sources so
// "where can I get quest 10?" never misroutes to item.sources. Bare phrasings
// only intercept when the target resolves to a held quest; every other target
// (spell, item, NPC, unresolved) falls through byte-identically. Numeric targets
// resolve by exact GetRecord("quest", id) — never substring name search.
// Turn-in phrasings belong to quest.turn_in and are guarded out here. No LLM,
// zero wowhead.

const questGiversIntent = "quest.givers"

var (
	questGiversWhoExplicitRe   = regexp.MustCompile(`(?i)^who\s+(?:gives?|gave)\s+(?:the\s+)?quest\s+#?(.+?)\s*[?.!]*$`)
	questGiversWhereExplicitRe = regexp.MustCompile(`(?i)^where\s+(?:can|do)\s+i\s+(?:pick\s+up|get)\s+(?:the\s+)?quest\s+#?(.+?)\s*[?.!]*$`)
	questGiversWhoBareRe       = regexp.MustCompile(`(?i)^who\s+(?:gives?|gave)\s+(.+?)\s*[?.!]*$`)
	questGiversPickupBareRe    = regexp.MustCompile(`(?i)^where\s+(?:can|do)\s+i\s+pick\s+up\s+(.+?)\s*[?.!]*$`)
	questGiversTurnInGuardRe   = regexp.MustCompile(`(?i)\bturn(?:-|\s+)in\b`)
)

// matchQuestGiversExplicitQuery reports whether text is one of the explicit
// "quest"-token giver phrasings (used by offline eval row classification).
func matchQuestGiversExplicitQuery(text string) bool {
	trimmed := strings.TrimSpace(text)
	if questGiversWhoExplicitRe.MatchString(trimmed) {
		return true
	}
	return questGiversWhereExplicitRe.MatchString(trimmed)
}

// wave2QuestGiversPreDispatch routes anchored giver pickup phrasings. Runs in
// engine.go BEFORE itemSourcesPatterns so explicit "quest" phrasing ("where
// can I get quest 10?") is never swallowed by item.sources. Bare phrasings
// without the quest token only intercept when the target resolves to a held
// quest; everything else falls through unchanged.
func wave2QuestGiversPreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" || questGiversTurnInGuardRe.MatchString(trimmed) {
		return nil, false
	}

	// 1. Explicit quest-token phrasings: always answer as quest.givers (never
	// fall through to item.sources), including not_found for unknown quests.
	var explicitTarget string
	if m := questGiversWhoExplicitRe.FindStringSubmatch(trimmed); m != nil {
		explicitTarget = strings.TrimSpace(m[1])
	} else if m := questGiversWhereExplicitRe.FindStringSubmatch(trimmed); m != nil {
		explicitTarget = strings.TrimSpace(m[1])
	}
	if explicitTarget != "" {
		r := questGiversAnswer(ctx, store, "quest "+explicitTarget)
		r.Query = trimmed
		return &r, true
	}

	// 2. Bare phrasings: only intercept when the target resolves to a quest
	// (or ambiguous quest candidates). Item-word queries and non-quest targets
	// fall through untouched.
	if wave2ItemWordRe.MatchString(trimmed) {
		return nil, false
	}
	var bareTarget string
	if m := questGiversWhoBareRe.FindStringSubmatch(trimmed); m != nil {
		bareTarget = strings.TrimSpace(m[1])
	} else if m := questGiversPickupBareRe.FindStringSubmatch(trimmed); m != nil {
		bareTarget = strings.TrimSpace(m[1])
	}
	if bareTarget == "" {
		return nil, false
	}
	rec, ids, _ := resolveQuestTarget(ctx, store, bareTarget)
	if rec == nil && len(ids) <= 1 {
		// Unresolved single-hit or unknown name: fall through unchanged.
		return nil, false
	}
	r := questGiversAnswer(ctx, store, bareTarget)
	r.Query = trimmed
	return &r, true
}

// objectGiverIDs reads the object_ids array from a quest.object_givers
// statement value (decoded map, JSON string, or bare array).
func objectGiverIDs(raw any) []int64 {
	var idsRaw any
	switch x := raw.(type) {
	case map[string]any:
		idsRaw = x["object_ids"]
	case string:
		trim := strings.TrimSpace(x)
		if trim == "" || trim == "null" {
			return nil
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(trim), &m); err == nil {
			idsRaw = m["object_ids"]
		} else {
			var inner string
			if err := json.Unmarshal([]byte(trim), &inner); err == nil {
				if err := json.Unmarshal([]byte(strings.TrimSpace(inner)), &m); err == nil {
					idsRaw = m["object_ids"]
				}
			}
		}
	case []any:
		idsRaw = x
	}
	var out []int64
	for _, el := range exRawArray(idsRaw) {
		if id, ok := exInt64(el); ok && id > 0 {
			out = append(out, id)
		}
	}
	return out
}

func questGiverKindRank(kind string) int {
	switch kind {
	case "npc":
		return 0
	case "item":
		return 1
	case "object":
		return 2
	default:
		return 3
	}
}

// questGiversAnswer reports a quest's held givers: the givers field unioned
// with object_givers object-starter links, deduped by (kind, id) and ordered
// deterministically (npc by id, then item by id, then object by id).
func questGiversAnswer(ctx context.Context, store Store, rawTarget string) Response {
	target := cleanExTarget(rawTarget)
	rec, ids, _ := resolveQuestTarget(ctx, store, target)
	if rec == nil {
		if len(ids) > 1 {
			return Response{
				Status:     "ambiguous",
				Intent:     questGiversIntent,
				Reason:     "quest_title_ambiguous",
				Candidates: exCandidatesForQuests(ctx, store, ids),
			}
		}
		titleFrag := leadingQuestRe.ReplaceAllString(target, "")
		return Response{
			Status:      "not_found",
			Intent:      questGiversIntent,
			Reason:      "quest_not_found",
			Suggestions: exSuggestRecords(ctx, store, "quest", titleFrag),
		}
	}
	title := rec.Name
	if title == "" {
		title = exStr(rec.Fields["title"])
	}
	if title == "" {
		title = fmt.Sprintf("Quest %d", rec.ID)
	}
	giversRaw := rec.Fields["givers"]
	objectRaw := rec.Fields["object_givers"]
	giverFillRaw := rec.Fields[oracle2.QuestGiverFillProperty]
	if q, ok := store.(excellenceQuerier); ok {
		if b, err := q.BatchEntityProps(ctx, "quest", []int64{rec.ID}, []string{"givers", "object_givers", oracle2.QuestGiverFillProperty}); err == nil {
			if v, present := b[rec.ID]["givers"]; present {
				giversRaw = v.Value
			}
			if v, present := b[rec.ID]["object_givers"]; present {
				objectRaw = v.Value
			}
			if v, present := b[rec.ID][oracle2.QuestGiverFillProperty]; present {
				giverFillRaw = v.Value
			}
		}
	}

	type giverRef struct {
		id      int64
		kind    string
		viaObj  bool
		newLink bool
	}
	var refs []giverRef
	seen := map[string]bool{}
	addRef := func(kind string, id int64, viaObj bool) bool {
		if id <= 0 {
			return false
		}
		if kind == "" {
			kind = "npc"
		}
		key := kind + ":" + strconv.FormatInt(id, 10)
		if seen[key] {
			return false
		}
		seen[key] = true
		refs = append(refs, giverRef{id: id, kind: kind, viaObj: viaObj, newLink: viaObj})
		return true
	}
	for _, el := range exRawArray(giversRaw) {
		m, ok := el.(map[string]any)
		if !ok || m == nil {
			continue
		}
		id, ok := exInt64(m["id"])
		if !ok {
			continue
		}
		addRef(exStr(m["kind"]), id, false)
	}
	contributedFill := false
	for _, nid := range oracle2.QuestNPCFillIDsAny(giverFillRaw) {
		if addRef("npc", nid, false) {
			contributedFill = true
		}
	}
	for _, oid := range objectGiverIDs(objectRaw) {
		addRef("object", oid, true)
	}
	sort.SliceStable(refs, func(i, j int) bool {
		ri, rj := questGiverKindRank(refs[i].kind), questGiverKindRank(refs[j].kind)
		if ri != rj {
			return ri < rj
		}
		return refs[i].id < refs[j].id
	})

	npcIDs := []int64{}
	contributedObject := false
	for _, rf := range refs {
		if rf.kind == "npc" {
			npcIDs = append(npcIDs, rf.id)
		}
		if rf.viaObj && rf.newLink {
			contributedObject = true
		}
	}
	npcNames := map[int64]string{}
	if len(npcIDs) > 0 {
		bp := batchPropsOrGet(ctx, store, "npc", npcIDs, []string{"name"})
		for id, m := range bp {
			if nm := exStr(m["name"].Value); nm != "" {
				npcNames[id] = nm
			}
		}
	}

	prov := append([]string(nil), rec.Provenance...)
	layers := append([]LayerRef(nil), rec.Layers...)
	if contributedObject || contributedFill {
		hasLayerProv := false
		for _, p := range prov {
			if strings.HasPrefix(p, oracle2.ObjectGiversLayer) {
				hasLayerProv = true
				break
			}
		}
		if !hasLayerProv {
			prov = append(prov, fmt.Sprintf("%s (%s)", oracle2.QuestNPCFillLayer, oracle2.ObjectGiversBuild))
		}
		hasLayerRef := false
		for _, l := range layers {
			if l.Layer == oracle2.QuestNPCFillLayer {
				hasLayerRef = true
				break
			}
		}
		if !hasLayerRef {
			src := oracle2.ObjectGiversSource
			if contributedFill && !contributedObject {
				src = oracle2.QuestGiverFillSource
			}
			layers = append(layers, LayerRef{Layer: oracle2.QuestNPCFillLayer, Build: oracle2.ObjectGiversBuild, Source: src})
		}
	}

	base := Response{
		Intent:     questGiversIntent,
		Entity:     &Entity{Kind: "quest", ID: rec.ID, Name: title, Href: kindHref("quest", rec.ID)},
		Provenance: prov,
		Layers:     layers,
		Build:      rec.Build,
	}

	npcTotal, itemTotal, objectTotal := 0, 0, 0
	mergedVals := make([]any, 0, len(refs))
	for _, rf := range refs {
		nm := ""
		if rf.kind == "npc" {
			nm = npcNames[rf.id]
		}
		if nm == "" {
			if rec2, err := store.GetRecord(ctx, rf.kind, rf.id); err == nil && rec2 != nil {
				nm = strings.TrimSpace(rec2.Name)
			}
		}
		if nm == "" {
			nm = fmt.Sprintf("%s #%d", rf.kind, rf.id)
		}
		switch rf.kind {
		case "npc":
			npcTotal++
		case "item":
			itemTotal++
		case "object":
			objectTotal++
		}
		mergedVals = append(mergedVals, map[string]any{"id": rf.id, "kind": rf.kind, "name": nm})
	}

	if len(mergedVals) == 0 {
		base.Status = "partial"
		base.Reason = "quest_giver_not_recorded"
		base.Missing = []string{"givers"}
		base.Fields = map[string]any{
			"title":              title,
			"giver_total":        0,
			"giver_npc_total":    0,
			"giver_item_total":   0,
			"giver_object_total": 0,
		}
		return base
	}

	fields := map[string]any{
		"title":              title,
		"givers":             mergedVals,
		"giver_total":        len(mergedVals),
		"giver_npc_total":    npcTotal,
		"giver_item_total":   itemTotal,
		"giver_object_total": objectTotal,
	}
	if contributedObject {
		fields["object_givers_layer"] = oracle2.ObjectGiversLayer
		fields["object_givers_attribution"] = oracle2.ForeverFraddonsAttribution
	}
	base.Status = "answered"
	base.Fields = fields
	return base
}

func questGiverSourceLabel(m map[string]any) string {
	nm := exStr(m["name"])
	id, _ := exInt64(m["id"])
	kind := exStr(m["kind"])
	if nm == "" {
		nm = fmt.Sprintf("%s #%d", kind, id)
	}
	switch kind {
	case "npc", "":
		return fmt.Sprintf("%s (#%d)", nm, id)
	case "item":
		return fmt.Sprintf("item %s (#%d)", nm, id)
	case "object":
		return fmt.Sprintf("object %s (#%d)", nm, id)
	default:
		return fmt.Sprintf("%s %s (#%d)", kind, nm, id)
	}
}

func joinGiverLabels(labels []string, lastWord string) string {
	switch len(labels) {
	case 0:
		return ""
	case 1:
		return labels[0]
	case 2:
		return labels[0] + " " + lastWord + " " + labels[1]
	}
	return strings.Join(labels[:len(labels)-1], ", ") + ", " + lastWord + " " + labels[len(labels)-1]
}

// wave2GiversHeadline is the deterministic main/body projection shared by the
// JSON Ask API and the HTML Ask surface.
func wave2GiversHeadline(resp Response) (string, string) {
	title := exStr(resp.Fields["title"])
	if title == "" && resp.Entity != nil {
		title = resp.Entity.Name
	}
	if title == "" {
		title = "Quest"
	}
	qid := int64(0)
	if resp.Entity != nil {
		qid = resp.Entity.ID
	}
	switch resp.Status {
	case "not_found":
		return "No such quest", fmt.Sprintf("No quest matched %q, so no giver is reported.", resp.Query)
	case "ambiguous":
		return "Multiple quests share this title", "More than one quest variant matches; pick a specific quest from the linked candidates so a giver is not guessed."
	case "partial":
		return fmt.Sprintf("Giver not recorded for %s", title), fmt.Sprintf("Quest %s (#%d) has no held giver link recorded (reason: %s). Zone and turn-in targets are never substituted as givers.", title, qid, resp.Reason)
	}
	var labels []string
	allNPC := true
	for _, el := range exRawArray(resp.Fields["givers"]) {
		m, ok := el.(map[string]any)
		if !ok {
			continue
		}
		if kind := exStr(m["kind"]); kind != "" && kind != "npc" {
			allNPC = false
		}
		labels = append(labels, questGiverSourceLabel(m))
	}
	if len(labels) == 0 {
		return fmt.Sprintf("Giver not recorded for %s", title), "No held giver link recorded for this quest."
	}
	var main string
	if allNPC {
		main = fmt.Sprintf("Pick up %s from %s", title, joinGiverLabels(labels, "or"))
	} else {
		main = fmt.Sprintf("%s (#%d) starts from %s", title, qid, joinGiverLabels(labels, "or"))
	}
	body := fmt.Sprintf("%s (quest #%d) has %d held giver link(s): %s. Givers come from the quest's held givers field unioned with held foreverfraddons filler links (annot:foreverfraddons NPC giver fill and object starters).", title, qid, len(labels), strings.Join(labels, ", "))
	if len(resp.Provenance) > 0 {
		body += " Source: " + strings.Join(resp.Provenance, ", ") + "."
	}
	return main, body
}
