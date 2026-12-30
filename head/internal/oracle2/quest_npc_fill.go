package oracle2

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
)

// Shared read-only reader + view helpers for the additive
// annot:foreverfraddons quest.ffdb_giver_npcs / quest.ffdb_finisher_npcs
// payloads (foreverfraddons/forever-db `qg` / `qe` NPC `'c'` refs).
//
// Each property carries only the net-new NPC ids for one held quest (valid
// held NPC, not already present in that quest's held givers/finishers field).
// The display surfaces build a read-time union of the held givers/finishers
// typed-link list with the matching fill npc_ids, deduped strictly by
// (kind, id); base item/object entries are preserved untouched.

const (
	// QuestGiverFillProperty is the additive net-new NPC giver fill property.
	QuestGiverFillProperty = "ffdb_giver_npcs"
	// QuestFinisherFillProperty is the additive net-new NPC finisher fill property.
	QuestFinisherFillProperty = "ffdb_finisher_npcs"
	// QuestNPCFillLayer is the layer carrying the quest NPC fill statements.
	QuestNPCFillLayer = "annot:foreverfraddons"
	// QuestNPCFillBuild mirrors ObjectGiversBuild (slice target build label).
	QuestNPCFillBuild = "1.60.1.71542"
	// QuestNPCFillSliceBuild is the slice build date tag.
	QuestNPCFillSliceBuild = "2026-12-29"
	// QuestNPCFillSourceCommit is the pinned foreverfraddons/forever-db commit.
	QuestNPCFillSourceCommit = "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"
	// QuestGiverFillSource is the provenance source string for ffdb_giver_npcs.
	QuestGiverFillSource = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / qg NPC giver fill"
	// QuestFinisherFillSource is the provenance source string for ffdb_finisher_npcs.
	QuestFinisherFillSource = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / qe NPC finisher fill"
	// QuestGiverFillDerivation is the honest derivation label for the giver fill.
	QuestGiverFillDerivation = "server_qg_npc_giver_fill"
	// QuestFinisherFillDerivation is the honest derivation label for the finisher fill.
	QuestFinisherFillDerivation = "server_qe_npc_finisher_fill"
	// QuestGiverFillNote is the honest provenance note shared by every surface.
	QuestGiverFillNote = "Net-new NPC quest-giver links from annot:foreverfraddons quest.ffdb_giver_npcs (foreverfraddons/forever-db qg 'c' refs): NPCs that start the quest in server data, unioned at read time with the held quest.givers field. Recorded layer, not a complete live in-game census."
	// QuestFinisherFillNote is the honest provenance note shared by every surface.
	QuestFinisherFillNote = "Net-new NPC quest-finisher links from annot:foreverfraddons quest.ffdb_finisher_npcs (foreverfraddons/forever-db qe 'c' refs): NPCs that finish the quest in server data, unioned at read time with the held quest.finishers field. Recorded layer, not a complete live in-game census."
)

// HeldQuestNPCFill is the parsed quest.ffdb_*_npcs payload for one quest.
type HeldQuestNPCFill struct {
	QuestID       int64
	NPCIDs        []int64
	DeclaredCount int
	Derivation    string
	Attribution   string
	Source        string
	TargetBuild   string
	SliceBuild    string
	SourceCommit  string
	Layer         string
}

// ParseQuestNPCFillValue parses a quest.ffdb_*_npcs JSON value. ok is false
// when the value cannot be decoded or carries no positive npc ids.
func ParseQuestNPCFillValue(raw string) (*HeldQuestNPCFill, bool) {
	var v struct {
		NPCIDs       []int64 `json:"npc_ids"`
		Count        int     `json:"count"`
		Derivation   string  `json:"derivation"`
		Attribution  string  `json:"attribution"`
		Source       string  `json:"source"`
		TargetBuild  string  `json:"target_build"`
		SliceBuild   string  `json:"slice_build"`
		SourceCommit string  `json:"source_commit"`
	}
	if !decodeStatementJSON(raw, &v) {
		return nil, false
	}
	out := &HeldQuestNPCFill{
		DeclaredCount: v.Count,
		Derivation:    v.Derivation,
		Attribution:   v.Attribution,
		Source:        v.Source,
		TargetBuild:   v.TargetBuild,
		SliceBuild:    v.SliceBuild,
		SourceCommit:  v.SourceCommit,
	}
	ids := normalizeQuestNPCIDs(v.NPCIDs)
	if len(ids) == 0 {
		return out, false
	}
	out.NPCIDs = ids
	return out, true
}

// ParseQuestNPCFillAny parses the decoded value shape stored in RecordData
// fields (decoded map, JSON string, or bare id list). ok is false when no
// positive npc ids are present.
func ParseQuestNPCFillAny(raw any) (*HeldQuestNPCFill, bool) {
	if raw == nil {
		return nil, false
	}
	switch x := raw.(type) {
	case map[string]any:
		out := &HeldQuestNPCFill{
			DeclaredCount: questNPFIntValue(x["count"]),
			Derivation:    questNPFStrValue(x["derivation"]),
			Attribution:   questNPFStrValue(x["attribution"]),
			Source:        questNPFStrValue(x["source"]),
			TargetBuild:   questNPFStrValue(x["target_build"]),
			SliceBuild:    questNPFStrValue(x["slice_build"]),
			SourceCommit:  questNPFStrValue(x["source_commit"]),
		}
		ids := questNPFFlexibleIDs(x["npc_ids"])
		if len(ids) == 0 {
			return out, false
		}
		out.NPCIDs = ids
		return out, true
	case string:
		return ParseQuestNPCFillValue(x)
	case []any, []int64, []map[string]any:
		ids := questNPFFlexibleIDs(raw)
		if len(ids) == 0 {
			return nil, false
		}
		return &HeldQuestNPCFill{NPCIDs: ids, DeclaredCount: len(ids)}, true
	default:
		rawBytes, err := json.Marshal(raw)
		if err != nil {
			return nil, false
		}
		return ParseQuestNPCFillValue(string(rawBytes))
	}
}

// QuestNPCFillIDsAny extracts sorted unique positive NPC ids from any decoded
// fill value shape (nil/empty when absent or malformed).
func QuestNPCFillIDsAny(raw any) []int64 {
	if parsed, ok := ParseQuestNPCFillAny(raw); ok && parsed != nil {
		return append([]int64(nil), parsed.NPCIDs...)
	}
	return nil
}

// QuestNPCFillForQuestFromStatements returns the parsed fill payload for one
// quest from its own statements. ok is false when no valid statement is held.
func QuestNPCFillForQuestFromStatements(questID int64, property string, questStmts []StatementRow) (*HeldQuestNPCFill, bool) {
	_, parsed, ok := SelectQuestNPCFillStatement(questID, property, questStmts)
	return parsed, ok
}

// SelectQuestNPCFillStatement picks the quest.ffdb_*_npcs statement for one
// quest from its entity statements (preferring the annot:foreverfraddons
// layer, then GUID order) and parses it.
func SelectQuestNPCFillStatement(questID int64, property string, stmts []StatementRow) (StatementRow, *HeldQuestNPCFill, bool) {
	qstr := strconv.FormatInt(questID, 10)
	var cands []StatementRow
	for _, st := range stmts {
		if st.Kind != "quest" || st.Property != property {
			continue
		}
		if strings.TrimSpace(st.EntityID) != qstr {
			continue
		}
		cands = append(cands, st)
	}
	if len(cands) == 0 {
		return StatementRow{}, nil, false
	}
	sort.SliceStable(cands, func(i, j int) bool {
		li := cands[i].Layer == QuestNPCFillLayer
		lj := cands[j].Layer == QuestNPCFillLayer
		if li != lj {
			return li
		}
		return cands[i].GUID < cands[j].GUID
	})
	for _, st := range cands {
		if parsed, ok := ParseQuestNPCFillValue(st.ValueJSON); ok {
			parsed.QuestID = questID
			parsed.Layer = st.Layer
			return st, parsed, true
		}
	}
	return StatementRow{}, nil, false
}

func normalizeQuestNPCIDs(ids []int64) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func questNPFStrValue(v any) string {
	s, _ := v.(string)
	return s
}

func questNPFIntValue(v any) int {
	n, _ := questNPFInt64(v)
	return int(n)
}

func questNPFInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int8:
		return int64(x), true
	case int16:
		return int64(x), true
	case int32:
		return int64(x), true
	case int64:
		return x, true
	case uint:
		return int64(x), true
	case uint64:
		return int64(x), true
	case float32:
		if float64(int64(x)) == float64(x) {
			return int64(x), true
		}
	case float64:
		if float64(int64(x)) == x {
			return int64(x), true
		}
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return n, err == nil
	}
	return 0, false
}

func questNPFFlexibleIDs(v any) []int64 {
	switch x := v.(type) {
	case []int64:
		return normalizeQuestNPCIDs(x)
	case []any:
		out := make([]int64, 0, len(x))
		for _, el := range x {
			if id, ok := questNPFInt64(el); ok && id > 0 {
				out = append(out, id)
			}
		}
		return normalizeQuestNPCIDs(out)
	case []map[string]any:
		out := make([]int64, 0, len(x))
		for _, m := range x {
			if id, ok := questNPFInt64(m["id"]); ok && id > 0 {
				out = append(out, id)
			}
		}
		return normalizeQuestNPCIDs(out)
	}
	return nil
}

// QuestNPCRef is one typed giver/finisher reference (kind defaults to npc).
type QuestNPCRef struct {
	ID   int64
	Kind string
}

func normalizeQuestNPCRefKind(kind string) string {
	k := strings.ToLower(strings.TrimSpace(kind))
	if k == "" {
		return "npc"
	}
	return k
}

// QuestNPCRefKey returns the strict (kind, id) dedupe key for a reference.
func QuestNPCRefKey(kind string, id int64) string {
	return normalizeQuestNPCRefKind(kind) + ":" + strconv.FormatInt(id, 10)
}

// ExtractQuestNPCRefs parses a base givers/finishers ref list (decoded []any,
// []map[string]any, or JSON string) into typed refs, preserving order.
func ExtractQuestNPCRefs(raw any) []QuestNPCRef {
	if raw == nil {
		return nil
	}
	var arr []any
	switch x := raw.(type) {
	case []any:
		arr = x
	case []map[string]any:
		arr = make([]any, 0, len(x))
		for _, m := range x {
			arr = append(arr, m)
		}
	case string:
		trimmed := strings.TrimSpace(x)
		if trimmed == "" || trimmed == "null" {
			return nil
		}
		if err := json.Unmarshal([]byte(trimmed), &arr); err != nil {
			var inner string
			if err2 := json.Unmarshal([]byte(trimmed), &inner); err2 != nil {
				return nil
			}
			if err3 := json.Unmarshal([]byte(strings.TrimSpace(inner)), &arr); err3 != nil {
				return nil
			}
		}
	default:
		return nil
	}
	out := make([]QuestNPCRef, 0, len(arr))
	for _, el := range arr {
		m, ok := el.(map[string]any)
		if !ok || m == nil {
			continue
		}
		id, ok := questNPFInt64(m["id"])
		if !ok || id <= 0 {
			continue
		}
		kind := questNPFStrValue(m["kind"])
		out = append(out, QuestNPCRef{ID: id, Kind: normalizeQuestNPCRefKind(kind)})
	}
	return out
}

// MergeQuestNPCRefs merges a base givers/finishers ref list with fill npc_ids
// (kind "npc"), deduping strictly by (kind, id). Base refs keep their order
// (first occurrence wins, item/object entries untouched); net-new NPC ids are
// appended sorted ascending, so the result is deterministic.
func MergeQuestNPCRefs(base []QuestNPCRef, fillNPCIDs []int64) []QuestNPCRef {
	out := make([]QuestNPCRef, 0, len(base)+len(fillNPCIDs))
	seen := map[string]bool{}
	for _, ref := range base {
		if ref.ID <= 0 {
			continue
		}
		kind := normalizeQuestNPCRefKind(ref.Kind)
		key := QuestNPCRefKey(kind, ref.ID)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, QuestNPCRef{ID: ref.ID, Kind: kind})
	}
	ids := normalizeQuestNPCIDs(fillNPCIDs)
	for _, id := range ids {
		key := QuestNPCRefKey("npc", id)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, QuestNPCRef{ID: id, Kind: "npc"})
	}
	return out
}

// ApplyQuestNPCFillToRefMaps merges fill npc_ids into a decoded list of ref
// maps, cloning each base map so shared values are never mutated. Base maps
// preserve all their keys and order; net-new NPC entries are appended as
// {"id": <int64>, "kind": "npc"} sorted ascending.
func ApplyQuestNPCFillToRefMaps(base []map[string]any, fillNPCIDs []int64) []map[string]any {
	out := make([]map[string]any, 0, len(base)+len(fillNPCIDs))
	seen := map[string]bool{}
	for _, m := range base {
		if m == nil {
			continue
		}
		id, hasID := questNPFInt64(m["id"])
		if hasID && id > 0 {
			kind := normalizeQuestNPCRefKind(questNPFStrValue(m["kind"]))
			key := QuestNPCRefKey(kind, id)
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		cp := make(map[string]any, len(m))
		for k, v := range m {
			cp[k] = v
		}
		out = append(out, cp)
	}
	for _, id := range normalizeQuestNPCIDs(fillNPCIDs) {
		key := QuestNPCRefKey("npc", id)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, map[string]any{"id": id, "kind": "npc"})
	}
	return out
}

// ApplyQuestNPCFillToRefAny is the []any form of ApplyQuestNPCFillToRefMaps
// used by the API fields map; non-map elements stay untouched.
func ApplyQuestNPCFillToRefAny(base []any, fillNPCIDs []int64) []any {
	maps := make([]map[string]any, 0, len(base))
	extras := make([]any, 0)
	for _, el := range base {
		if m, ok := el.(map[string]any); ok && m != nil {
			maps = append(maps, m)
		} else {
			extras = append(extras, el)
		}
	}
	merged := ApplyQuestNPCFillToRefMaps(maps, fillNPCIDs)
	out := make([]any, 0, len(merged)+len(extras))
	for _, m := range merged {
		out = append(out, m)
	}
	out = append(out, extras...)
	return out
}

// QuestNPCRefsNPCIDs returns the sorted unique NPC ids in a ref list.
func QuestNPCRefsNPCIDs(refs []QuestNPCRef) []int64 {
	ids := make([]int64, 0, len(refs))
	for _, ref := range refs {
		if normalizeQuestNPCRefKind(ref.Kind) == "npc" && ref.ID > 0 {
			ids = append(ids, ref.ID)
		}
	}
	return normalizeQuestNPCIDs(ids)
}
