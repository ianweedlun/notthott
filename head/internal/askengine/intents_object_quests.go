package askengine

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Deterministic object.quests intent: narrow object quest-starter questions
// answered from the shared oracle2 union of the existing object.quest_ids field
// and the reverse annot:foreverfraddons quest.object_givers index (qg 'o'
// refs — gameobjects that start a quest in server data):
//
//	"what quests does object <id/name> start?"   -> object.quests
//	"which quests start from object <id/name>?"  -> object.quests
//	"quests started by object <id/name>"         -> object.quests
//	"quests from object <id/name>"               -> object.quests
//
// The target must resolve to a held object entity. Bare numeric targets resolve
// through GetRecord("object", id) by exact ID — never substring name search.
// Non-numeric targets use exact object-name resolution (multiple exact matches
// return an honest ambiguous answer; an unresolved target falls through
// untouched). The union count equals the object API union by construction. No
// LLM, zero wowhead.

const intentObjectQuests = "object.quests"

var (
	objectQuestsDoesRe  = regexp.MustCompile(`(?i)^what\s+quests\s+(?:does|do)\s+object\s+(.+?)\s+start\s*$`)
	objectQuestsWhichRe = regexp.MustCompile(`(?i)^which\s+quests\s+start\s+from\s+object\s+(.+?)\s*$`)
	objectQuestsFromRe  = regexp.MustCompile(`(?i)^quests\s+(?:started\s+by|from)\s+object\s+(.+?)\s*$`)
)

// objectQuestsStore is the optional store extension exposing the shared
// object quest-starter union (object.quest_ids ∪ reverse quest.object_givers).
type objectQuestsStore interface {
	ObjectStarterQuests(ctx context.Context, objectID int64) (*oracle2.ObjectStarterQuestsForObject, error)
}

// ObjectStarterQuests loads the held object quest-starter union from
// PostgreSQL via the shared oracle2 reader.
func (s *Oracle2Store) ObjectStarterQuests(ctx context.Context, objectID int64) (*oracle2.ObjectStarterQuestsForObject, error) {
	if s == nil || s.pool == nil {
		return nil, nil
	}
	return oracle2.QueryObjectStartersForObject(ctx, s.pool, objectID)
}

// normalizeObjectQuestsQuery strips trailing sentence punctuation and
// collapses whitespace.
func normalizeObjectQuestsQuery(text string) string {
	s := strings.TrimSpace(text)
	s = strings.TrimRight(s, "?!. \t\r\n")
	return strings.Join(strings.Fields(s), " ")
}

// matchObjectQuestsQuery returns the captured object target for the anchored
// object quest-starter phrasings.
func matchObjectQuestsQuery(text string) (string, bool) {
	norm := normalizeObjectQuestsQuery(text)
	if norm == "" {
		return "", false
	}
	for _, re := range []*regexp.Regexp{objectQuestsDoesRe, objectQuestsWhichRe, objectQuestsFromRe} {
		if m := re.FindStringSubmatch(norm); m != nil {
			t := strings.TrimSpace(m[1])
			if t == "" {
				return "", false
			}
			return t, true
		}
	}
	return "", false
}

// resolveObjectQuestsTarget resolves an object.quests target to a held object
// record. Bare numeric ids (optionally prefixed with '#') resolve through the
// exact GetRecord("object", id) path only — never SearchRecordsByName, whose
// substring hits on digit strings cause false ambiguities. Non-numeric names
// resolve through exact object-name matching; more than one exact match yields
// an ambiguous result with candidate ids/names.
func resolveObjectQuestsTarget(ctx context.Context, store Store, target string) (*RecordData, []Candidate, string) {
	t := strings.TrimSpace(cleanExTarget(target))
	if t == "" {
		return nil, nil, "not_found"
	}
	idStr := strings.TrimPrefix(t, "#")
	if isAllDigits(idStr) {
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil || id <= 0 {
			return nil, nil, "not_found"
		}
		rec, gerr := store.GetRecord(ctx, "object", id)
		if gerr != nil || rec == nil {
			return nil, nil, "not_found"
		}
		if rec.Kind != "" && rec.Kind != "object" {
			return nil, nil, "not_found"
		}
		return rec, nil, "ok"
	}
	ids := exactIDsByNameProp(ctx, store, "object", "name", t)
	if len(ids) == 0 {
		return nil, nil, "not_found"
	}
	if len(ids) > 1 {
		cands := make([]Candidate, 0, len(ids))
		for _, id := range ids {
			name := ""
			if rec, err := store.GetRecord(ctx, "object", id); err == nil && rec != nil {
				name = strings.TrimSpace(rec.Name)
			}
			if name == "" {
				name = fmt.Sprintf("Object %d", id)
			}
			cands = append(cands, Candidate{Kind: "object", ID: id, Name: name, Href: kindHref("object", id)})
		}
		return nil, cands, "ambiguous"
	}
	rec, gerr := store.GetRecord(ctx, "object", ids[0])
	if gerr != nil || rec == nil {
		return nil, nil, "not_found"
	}
	if rec.Kind != "" && rec.Kind != "object" {
		return nil, nil, "not_found"
	}
	return rec, nil, "ok"
}

// objectQuestsPreDispatch routes the anchored object quest-starter phrasings.
// Runs early in dispatch before the NPC quest-giver phrasings so "what quests
// does object <x> start?" never misroutes to npc.quests_given. Unresolved or
// non-object targets fall through unchanged.
func objectQuestsPreDispatch(ctx context.Context, store Store, text string) (*Response, bool) {
	if store == nil {
		return nil, false
	}
	target, ok := matchObjectQuestsQuery(text)
	if !ok {
		return nil, false
	}
	rec, cands, st := resolveObjectQuestsTarget(ctx, store, target)
	switch st {
	case "ambiguous":
		return &Response{
			Status:     "ambiguous",
			Intent:     intentObjectQuests,
			Reason:     "object_ambiguous",
			Query:      strings.TrimSpace(text),
			Candidates: cands,
		}, true
	case "ok":
		if rec == nil {
			return nil, false
		}
		q, ok := store.(objectQuestsStore)
		if !ok {
			return nil, false
		}
		res, err := q.ObjectStarterQuests(ctx, rec.ID)
		if err != nil {
			if errors.Is(err, ErrLayerUnavailable) {
				ent := entityFromRecord(rec)
				return &Response{
					Status:  "partial",
					Intent:  intentObjectQuests,
					Query:   strings.TrimSpace(text),
					Reason:  "object_quests_unavailable",
					Entity:  &ent,
					Fields:  map[string]any{"object_id": rec.ID, "object_name": objectQuestsObjectName(rec)},
					Missing: []string{"object_quests"},
				}, true
			}
			return &Response{Status: "error", Intent: intentObjectQuests, Reason: err.Error()}, true
		}
		resp := ObjectQuestsResponse(rec, res)
		resp.Query = strings.TrimSpace(text)
		return &resp, true
	default:
		return nil, false
	}
}

func objectQuestsObjectName(rec *RecordData) string {
	if rec != nil && strings.TrimSpace(rec.Name) != "" {
		return strings.TrimSpace(rec.Name)
	}
	if rec != nil {
		return fmt.Sprintf("Object %d", rec.ID)
	}
	return "Object"
}

// ObjectQuestsResponse builds the deterministic object.quests answer from the
// shared oracle2 union (object.quest_ids ∪ reverse quest.object_givers). The
// view row set/count equals the union by construction (cap max(200, N),
// truncated false, total_matching == len(rows) == N).
func ObjectQuestsResponse(rec *RecordData, res *oracle2.ObjectStarterQuestsForObject) Response {
	if rec == nil {
		rec = &RecordData{Kind: "object"}
	}
	objEnt := entityFromRecord(rec)
	objName := objectQuestsObjectName(rec)

	if res == nil {
		res = &oracle2.ObjectStarterQuestsForObject{ObjectID: rec.ID}
	}
	ls := newLayerSet()
	if res.QuestIDsTotal > 0 && strings.TrimSpace(res.QuestIDLayer) != "" {
		ls.add(res.QuestIDLayer, res.QuestIDBuild, res.QuestIDSource)
	}
	if res.ObjectGiversTotal > 0 {
		ls.add(res.ObjectGiversLayerName(), res.ObjectGiversBuildString(), res.ObjectGiversSourceString())
	}
	prov := ls.provenance()
	layers := ls.refs()
	build := firstLayerBuild(ls)

	provFields := map[string]any{
		"layers":                      res.LayerNames(),
		"attribution":                 oracle2.ForeverFraddonsAttribution,
		"note":                        oracle2.ObjectQuestsUnionNote,
		"object_givers_layer":         res.ObjectGiversLayerName(),
		"object_givers_attribution":   res.ObjectGiversAttribution(),
		"object_givers_source":        res.ObjectGiversSourceString(),
		"object_givers_target_build":  res.ObjectGiversBuildString(),
		"object_givers_slice_build":   res.ObjectGiversSlice,
		"object_givers_source_commit": res.ObjectGiversCommit,
		"quest_ids_layer":             res.QuestIDLayer,
		"quest_ids_source":            res.QuestIDSource,
		"quest_ids_target_build":      res.QuestIDBuild,
	}

	if len(res.Rows) == 0 {
		fields := map[string]any{
			"object_id":                rec.ID,
			"object_name":              objName,
			"object_quests_total":      0,
			"in_quest_ids_total":       0,
			"in_object_givers_total":   0,
			"object_quests_provenance": provFields,
		}
		return Response{
			Status:     "partial",
			Intent:     intentObjectQuests,
			Reason:     "object_quests_not_recorded",
			Entity:     &objEnt,
			Fields:     fields,
			Missing:    []string{"object_quests"},
			Provenance: prov,
			Layers:     layers,
			Build:      build,
		}
	}

	rows := res.UnionAPIRows()
	total := len(rows)
	capN := 200
	if total > capN {
		capN = total
	}
	alt := fmt.Sprintf("%s (#%d): %d held quest link(s) from object.quest_ids union quest.object_givers (%d in quest_ids, %d in object_givers, %d net-new in object_givers only).",
		objName, rec.ID, total, res.QuestIDsTotal, res.ObjectGiversTotal, res.NetNewTotal)
	view := &ViewPayload{
		Kind:       "dungeon_level",
		Mode:       "object_quests",
		Alt:        clampExpandAlt(alt),
		TotalMatch: intPtr(total),
		Cap:        capN,
		Truncated:  false,
		Provenance: prov,
		Gaps:       []GapEntry{},
		Rows:       rows,
	}
	fields := map[string]any{
		"object_id":                  rec.ID,
		"object_name":                objName,
		"object_quests_total":        total,
		"in_quest_ids_total":         res.QuestIDsTotal,
		"in_object_givers_total":     res.ObjectGiversTotal,
		"overlap_total":              res.OverlapTotal,
		"net_new_object_giver_total": res.NetNewTotal,
		"object_quests_provenance":   provFields,
	}
	if p := res.ObjectGiversAttribution(); p != "" {
		fields["attribution"] = p
	}
	return Response{
		Status:     "answered",
		Intent:     intentObjectQuests,
		Entity:     &objEnt,
		Fields:     fields,
		View:       view,
		Provenance: prov,
		Layers:     layers,
		Build:      build,
	}
}

// objectQuestsHeadline is the deterministic main/body projection shared by the
// JSON Ask API and the HTML Ask surface.
func objectQuestsHeadline(resp Response) (string, string) {
	f := resp.Fields
	if f == nil {
		f = map[string]any{}
	}
	objName := exStr(f["object_name"])
	objID := fieldInt64(f, "object_id")
	if resp.Entity != nil {
		if objName == "" {
			objName = resp.Entity.Name
		}
		if objID == 0 {
			objID = resp.Entity.ID
		}
	}
	if objName == "" {
		objName = fmt.Sprintf("Object %d", objID)
	}

	prov := ""
	if pv, ok := f["object_quests_provenance"].(map[string]any); ok {
		if src := exStr(pv["object_givers_source"]); src != "" {
			prov = fmt.Sprintf("object_givers layer %s build %s (source: %s; %s)",
				exStr(pv["object_givers_layer"]), exStr(pv["object_givers_target_build"]),
				src, exStr(pv["object_givers_attribution"]))
		}
	}
	if prov == "" {
		prov = fmt.Sprintf("object_givers layer %s build %s (source: %s; %s)",
			oracle2.ObjectGiversLayer, oracle2.ObjectGiversBuild, oracle2.ObjectGiversSource, oracle2.ForeverFraddonsAttribution)
	}

	if resp.Status != "answered" {
		main := fmt.Sprintf("No held quest-starter links recorded for %s", objName)
		body := fmt.Sprintf("No held quest-starter links recorded for this object; absence from held sources is not proof no quests start here. Object %s (#%d) has no held object.quest_ids or reverse quest.object_givers link on record (%s). %s",
			objName, objID, prov, oracle2.ObjectQuestsUnionNote)
		return main, body
	}

	total := int(fieldInt64(f, "object_quests_total"))
	inQ := int(fieldInt64(f, "in_quest_ids_total"))
	inG := int(fieldInt64(f, "in_object_givers_total"))
	netNew := int(fieldInt64(f, "net_new_object_giver_total"))
	main := fmt.Sprintf("%s (#%d): %d held quest link(s)", objName, objID, total)
	if total == 1 {
		main = fmt.Sprintf("%s (#%d): 1 held quest link", objName, objID)
	}
	body := fmt.Sprintf("%s has %d held quest-starter link(s) from the read-time union object.quest_ids ∪ quest.object_givers: %d from object.quest_ids, %d from reverse quest.object_givers (%d net-new beyond object.quest_ids). %s Source layers: %s. %s",
		objName, total, inQ, inG, netNew, prov,
		strings.Join(mapKeysSortedFromProvenance(resp), ", "), oracle2.ObjectQuestsUnionNote)
	return main, body
}

// mapKeysSortedFromProvenance returns the layer names recorded for the answer
// (empty slice when none) for stable headline wording.
func mapKeysSortedFromProvenance(resp Response) []string {
	out := make([]string, 0, len(resp.Layers))
	seen := map[string]bool{}
	for _, l := range resp.Layers {
		if l.Layer != "" && !seen[l.Layer] {
			seen[l.Layer] = true
			out = append(out, l.Layer)
		}
	}
	sort.Strings(out)
	return out
}
