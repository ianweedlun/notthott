package oracle2

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Shared read-only reader + view helpers for the additive
// annot:foreverfraddons quest.object_givers payload (foreverfraddons/forever-db
// `qg` object-starter refs: gameobjects such as books, posters and chests that
// start a quest in server data). One reader so the quest API/page, the object
// API/page additions and the ask engine report the exact same object/quest
// links.
//
// Object starters are gameobjects and are never folded into quest.givers /
// quest.giver_npcs (NPC givers). The object-side view is a read-time union of
// the existing object.quest_ids field and the reverse quest.object_givers
// index; the net-new delta (in_object_givers && !in_quest_ids) is what object
// pages add without ever duplicating an existing quest-link row.

const (
	// ObjectGiversLayer is the layer carrying quest.object_givers statements.
	ObjectGiversLayer = "annot:foreverfraddons"
	// ObjectGiversBuild is the slice target build for quest.object_givers.
	ObjectGiversBuild = "1.60.1.71542"
	// ObjectGiversSource is the provenance source string for quest.object_givers.
	ObjectGiversSource = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / qg object refs"
	// ObjectGiversSliceBuild is the slice build date tag.
	ObjectGiversSliceBuild = "2026-12-29"
	// ObjectGiversSourceCommit is the pinned foreverfraddons/forever-db commit.
	ObjectGiversSourceCommit = "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"
	// ObjectGiversDerivation is the honest derivation label (server qg refs).
	ObjectGiversDerivation = "server_qg_object_refs"
	// ObjectGiversNote is the honest provenance note shared by every surface.
	ObjectGiversNote = "Object-starter links from annot:foreverfraddons quest.object_givers (foreverfraddons/forever-db qg 'o' refs): gameobjects that start the quest in server data, listed separately from NPC givers (quest.givers). Recorded layer, not a complete live in-game census."
	// ObjectQuestsUnionNote is the honest note for the object-side union of
	// object.quest_ids and the reverse quest.object_givers index.
	ObjectQuestsUnionNote = "Union of held quest-starter link sources for this object: the existing object.quest_ids field plus the reverse annot:foreverfraddons quest.object_givers index (foreverfraddons/forever-db qg 'o' refs, gameobjects that start quests). Recorded layers, not a complete live in-game census."
)

// HeldObjectGivers is the parsed quest.object_givers payload for one quest.
type HeldObjectGivers struct {
	QuestID       int64
	ObjectIDs     []int64
	DeclaredCount int
	Derivation    string
	Attribution   string
	Source        string
	TargetBuild   string
	SliceBuild    string
	SourceCommit  string
	Layer         string
}

// ParseObjectGiversValue parses a quest.object_givers JSON value. ok is false
// when the value cannot be decoded or carries no positive object ids.
func ParseObjectGiversValue(raw string) (*HeldObjectGivers, bool) {
	var v struct {
		ObjectIDs    []int64 `json:"object_ids"`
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
	out := &HeldObjectGivers{
		DeclaredCount: v.Count,
		Derivation:    v.Derivation,
		Attribution:   v.Attribution,
		Source:        v.Source,
		TargetBuild:   v.TargetBuild,
		SliceBuild:    v.SliceBuild,
		SourceCommit:  v.SourceCommit,
	}
	seen := map[int64]bool{}
	ids := make([]int64, 0, len(v.ObjectIDs))
	for _, id := range v.ObjectIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return out, false
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out.ObjectIDs = ids
	return out, true
}

// SelectObjectGiversStatement picks the quest.object_givers statement for one
// quest from its entity statements (preferring the annot:foreverfraddons
// layer, then GUID order) and parses it. ok is false when no valid statement
// exists.
func SelectObjectGiversStatement(questID int64, stmts []StatementRow) (StatementRow, *HeldObjectGivers, bool) {
	qstr := strconv.FormatInt(questID, 10)
	var cands []StatementRow
	for _, st := range stmts {
		if st.Kind != "quest" || st.Property != "object_givers" {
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
		li := cands[i].Layer == ObjectGiversLayer
		lj := cands[j].Layer == ObjectGiversLayer
		if li != lj {
			return li
		}
		return cands[i].GUID < cands[j].GUID
	})
	for _, st := range cands {
		if parsed, ok := ParseObjectGiversValue(st.ValueJSON); ok {
			parsed.QuestID = questID
			parsed.Layer = st.Layer
			return st, parsed, true
		}
	}
	return StatementRow{}, nil, false
}

// ObjectStartersForQuestFromStatements returns the sorted object ids for one
// quest from its own quest statements (pure read of quest.object_givers —
// zero reliance on object.quest_ids).
func ObjectStartersForQuestFromStatements(questID int64, questStmts []StatementRow) (*HeldObjectGivers, bool) {
	_, parsed, ok := SelectObjectGiversStatement(questID, questStmts)
	return parsed, ok
}

func objectGiversStatementsForQuest(ctx context.Context, pool *pgxpool.Pool, questID int64) ([]StatementRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements
 WHERE kind = 'quest' AND property = 'object_givers' AND entity_id = $1
 ORDER BY (CASE WHEN layer = 'annot:foreverfraddons' THEN 0 ELSE 1 END), guid ASC`, strconv.FormatInt(questID, 10))
	if err != nil {
		return nil, fmt.Errorf("query quest object_givers for quest: %w", err)
	}
	defer rows.Close()
	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan quest object_givers for quest: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// QueryObjectStartersForQuest returns the held quest.object_givers payload for
// one quest (nil when no valid statement is held).
func QueryObjectStartersForQuest(ctx context.Context, pool *pgxpool.Pool, questID int64) (*HeldObjectGivers, error) {
	if pool == nil || questID <= 0 {
		return nil, nil
	}
	stmts, err := objectGiversStatementsForQuest(ctx, pool, questID)
	if err != nil {
		return nil, err
	}
	if _, parsed, ok := SelectObjectGiversStatement(questID, stmts); ok {
		return parsed, nil
	}
	return nil, nil
}

// ObjectStarterQuestLink is one union row for an object: the quest id plus
// which link sources name it (existing object.quest_ids, reverse
// quest.object_givers) and the resolved quest name.
type ObjectStarterQuestLink struct {
	QuestID        int64
	Name           string
	InQuestIDs     bool
	InObjectGivers bool
}

// Href returns the quest record path.
func (l ObjectStarterQuestLink) Href() string {
	return fmt.Sprintf("/quests/%d", l.QuestID)
}

// DisplayName returns the resolved quest name or a stable fallback.
func (l ObjectStarterQuestLink) DisplayName() string {
	if strings.TrimSpace(l.Name) != "" {
		return strings.TrimSpace(l.Name)
	}
	return fmt.Sprintf("Quest %d", l.QuestID)
}

// APIRow returns the canonical object-side net-new row map shared by the
// object API and page VM: {quest_id, id, name, href}.
func (l ObjectStarterQuestLink) APIRow() map[string]any {
	return map[string]any{
		"quest_id": l.QuestID,
		"id":       l.QuestID,
		"name":     l.DisplayName(),
		"href":     l.Href(),
	}
}

// UnionAPIRow returns the canonical Ask union row map: {quest_id, id, name,
// title, href, in_quest_ids, in_object_givers}.
func (l ObjectStarterQuestLink) UnionAPIRow() map[string]any {
	name := l.DisplayName()
	return map[string]any{
		"quest_id":         l.QuestID,
		"id":               l.QuestID,
		"name":             name,
		"title":            name,
		"href":             l.Href(),
		"in_quest_ids":     l.InQuestIDs,
		"in_object_givers": l.InObjectGivers,
	}
}

// ObjectStarterQuestsForObject is the single shared read result for an
// object's held quest-starter union: object.quest_ids ∪ reverse
// quest.object_givers, deduped and sorted by quest_id, with per-row source
// flags and a net-new delta helper.
type ObjectStarterQuestsForObject struct {
	ObjectID int64
	Rows     []ObjectStarterQuestLink

	HasObjectGivers    bool
	ObjectGiversLayer  string
	ObjectGiversSource string
	ObjectGiversBuild  string
	ObjectGiversAttrib string
	ObjectGiversSlice  string
	ObjectGiversCommit string
	HasQuestIDs        bool
	QuestIDLayer       string
	QuestIDSource      string
	QuestIDBuild       string
	QuestIDsTotal      int
	ObjectGiversTotal  int
	OverlapTotal       int
	NetNewTotal        int
}

// ObjectGiversLayerName is the object_givers layer name (honest default).
func (o *ObjectStarterQuestsForObject) ObjectGiversLayerName() string {
	if o != nil && strings.TrimSpace(o.ObjectGiversLayer) != "" {
		return o.ObjectGiversLayer
	}
	return ObjectGiversLayer
}

// ObjectGiversAttribution returns the object_givers attribution (honest default).
func (o *ObjectStarterQuestsForObject) ObjectGiversAttribution() string {
	if o != nil && strings.TrimSpace(o.ObjectGiversAttrib) != "" {
		return o.ObjectGiversAttrib
	}
	return ForeverFraddonsAttribution
}

// ObjectGiversBuildString returns the object_givers target build (honest default).
func (o *ObjectStarterQuestsForObject) ObjectGiversBuildString() string {
	if o != nil && strings.TrimSpace(o.ObjectGiversBuild) != "" {
		return o.ObjectGiversBuild
	}
	return ObjectGiversBuild
}

// ObjectGiversSourceString returns the object_givers source (honest default).
func (o *ObjectStarterQuestsForObject) ObjectGiversSourceString() string {
	if o != nil && strings.TrimSpace(o.ObjectGiversSource) != "" {
		return o.ObjectGiversSource
	}
	return ObjectGiversSource
}

// LayerNames returns the contributing link-source layers in deterministic order.
func (o *ObjectStarterQuestsForObject) LayerNames() []string {
	if o == nil {
		return nil
	}
	out := make([]string, 0, 2)
	if o.QuestIDsTotal > 0 && strings.TrimSpace(o.QuestIDLayer) != "" {
		out = append(out, o.QuestIDLayer)
	}
	if o.ObjectGiversTotal > 0 {
		name := o.ObjectGiversLayerName()
		if len(out) == 0 || out[0] != name {
			out = append(out, name)
		}
	}
	return out
}

// NetNew returns the net-new delta rows: in_object_givers && !in_quest_ids,
// sorted by quest_id (inherits the union order).
func (o *ObjectStarterQuestsForObject) NetNew() []ObjectStarterQuestLink {
	if o == nil || len(o.Rows) == 0 {
		return []ObjectStarterQuestLink{}
	}
	out := make([]ObjectStarterQuestLink, 0, o.NetNewTotal)
	for _, r := range o.Rows {
		if r.InObjectGivers && !r.InQuestIDs {
			out = append(out, r)
		}
	}
	return out
}

// NetNewAPIRows returns the canonical net-new delta row maps sorted by
// quest_id (empty slice when no delta).
func (o *ObjectStarterQuestsForObject) NetNewAPIRows() []map[string]any {
	net := o.NetNew()
	out := make([]map[string]any, 0, len(net))
	for _, r := range net {
		out = append(out, r.APIRow())
	}
	return out
}

// UnionAPIRows returns the canonical union row maps sorted by quest_id.
func (o *ObjectStarterQuestsForObject) UnionAPIRows() []map[string]any {
	out := make([]map[string]any, 0, len(o.Rows))
	if o != nil {
		for _, r := range o.Rows {
			out = append(out, r.UnionAPIRow())
		}
	}
	return out
}

// decodeObjectQuestIDList decodes an object.quest_ids JSON array of integers.
// Empty arrays and malformed values yield no ids (never guessed).
func decodeObjectQuestIDList(raw string) []int64 {
	var arr []int64
	if !decodeStatementJSON(raw, &arr) {
		return nil
	}
	out := make([]int64, 0, len(arr))
	seen := map[int64]bool{}
	for _, id := range arr {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// ObjectStartersForObjectFromStatements computes the sorted, deduped union of
// an object's existing quest_ids links and the reverse quest.object_givers
// index for objectID. Every id is compared numerically, never by substring.
// questNames, when non-nil, supplies resolved quest titles; missing names fall
// back to "Quest <id>".
func ObjectStartersForObjectFromStatements(objectID int64, objectStmts, giverStmts []StatementRow, questNames map[int64]string) *ObjectStarterQuestsForObject {
	out := &ObjectStarterQuestsForObject{ObjectID: objectID}
	inQIDs := map[int64]bool{}
	inGivers := map[int64]bool{}

	ostr := strconv.FormatInt(objectID, 10)
	for i := range objectStmts {
		st := objectStmts[i]
		if st.Kind != "object" || st.Property != "quest_ids" || strings.TrimSpace(st.EntityID) != ostr {
			continue
		}
		ids := decodeObjectQuestIDList(st.ValueJSON)
		if len(ids) == 0 {
			continue
		}
		if !out.HasQuestIDs {
			out.HasQuestIDs = true
			out.QuestIDLayer = st.Layer
			out.QuestIDSource = st.Source
			out.QuestIDBuild = st.TargetBuild
		}
		for _, qid := range ids {
			inQIDs[qid] = true
		}
	}

	for i := range giverStmts {
		st := giverStmts[i]
		if st.Kind != "quest" || st.Property != "object_givers" {
			continue
		}
		qid, err := strconv.ParseInt(strings.TrimSpace(st.EntityID), 10, 64)
		if err != nil || qid <= 0 {
			continue
		}
		parsed, ok := ParseObjectGiversValue(st.ValueJSON)
		if !ok {
			continue
		}
		found := false
		for _, oid := range parsed.ObjectIDs {
			if oid == objectID {
				found = true
				break
			}
		}
		if !found {
			continue
		}
		inGivers[qid] = true
		if !out.HasObjectGivers {
			out.HasObjectGivers = true
			out.ObjectGiversLayer = st.Layer
			out.ObjectGiversSource = st.Source
			if strings.TrimSpace(out.ObjectGiversSource) == "" {
				out.ObjectGiversSource = parsed.Source
			}
			out.ObjectGiversBuild = st.TargetBuild
			if strings.TrimSpace(out.ObjectGiversBuild) == "" {
				out.ObjectGiversBuild = parsed.TargetBuild
			}
			out.ObjectGiversAttrib = parsed.Attribution
			out.ObjectGiversSlice = parsed.SliceBuild
			out.ObjectGiversCommit = parsed.SourceCommit
		}
	}

	all := map[int64]bool{}
	for qid := range inQIDs {
		all[qid] = true
	}
	for qid := range inGivers {
		all[qid] = true
	}
	ids := make([]int64, 0, len(all))
	for qid := range all {
		ids = append(ids, qid)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	rows := make([]ObjectStarterQuestLink, 0, len(ids))
	for _, qid := range ids {
		row := ObjectStarterQuestLink{
			QuestID:        qid,
			InQuestIDs:     inQIDs[qid],
			InObjectGivers: inGivers[qid],
		}
		if name := strings.TrimSpace(questNames[qid]); name != "" {
			row.Name = name
		}
		rows = append(rows, row)
		if row.InQuestIDs {
			out.QuestIDsTotal++
		}
		if row.InObjectGivers {
			out.ObjectGiversTotal++
		}
		if row.InQuestIDs && row.InObjectGivers {
			out.OverlapTotal++
		}
		if row.InObjectGivers && !row.InQuestIDs {
			out.NetNewTotal++
		}
	}
	out.Rows = rows
	return out
}

func objectQuestIDsStatements(ctx context.Context, pool *pgxpool.Pool, objectID int64) ([]StatementRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements
 WHERE kind = 'object' AND property = 'quest_ids' AND entity_id = $1
 ORDER BY guid ASC`, strconv.FormatInt(objectID, 10))
	if err != nil {
		return nil, fmt.Errorf("query object quest_ids for object: %w", err)
	}
	defer rows.Close()
	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan object quest_ids for object: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func objectGiversReverseStatements(ctx context.Context, pool *pgxpool.Pool, objectID int64) ([]StatementRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT s.guid, s.kind, s.entity_id, s.property, s.value_json::text, s.rank, s.layer,
       COALESCE(s.source, ''), COALESCE(s.target_build, ''), COALESCE(s.retrieved_at, '')
  FROM public.statements s
 WHERE s.kind = 'quest' AND s.property = 'object_givers'
   AND jsonb_typeof(s.value_json->'object_ids') = 'array'
   AND EXISTS (
        SELECT 1 FROM jsonb_array_elements_text(s.value_json->'object_ids') AS oid
         WHERE oid = $1::text
   )
 ORDER BY (CASE WHEN s.entity_id ~ '^[0-9]+$' THEN s.entity_id::bigint ELSE 0 END) ASC, s.guid ASC`, strconv.FormatInt(objectID, 10))
	if err != nil {
		return nil, fmt.Errorf("query reverse quest object_givers for object: %w", err)
	}
	defer rows.Close()
	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan reverse quest object_givers for object: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// heldQuestTitles resolves quest titles (property "title" via
// v_field_provenance) for the given quest ids; missing titles stay absent.
func heldQuestTitles(ctx context.Context, pool *pgxpool.Pool, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if pool == nil || len(ids) == 0 {
		return out, nil
	}
	idStrs := make([]string, 0, len(ids))
	for _, id := range ids {
		idStrs = append(idStrs, strconv.FormatInt(id, 10))
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json::text
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = 'title' AND entity_id = ANY($1::text[])
 ORDER BY entity_id`, idStrs)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var eid, raw string
		if err := rows.Scan(&eid, &raw); err != nil {
			return out, err
		}
		id, perr := strconv.ParseInt(eid, 10, 64)
		if perr != nil || out[id] != "" {
			continue
		}
		if s, ok := DecodeJSONString(raw); ok && strings.TrimSpace(s) != "" {
			out[id] = strings.TrimSpace(s)
		}
	}
	return out, rows.Err()
}

// QueryObjectStartersForObject is the DB-backed entry point for the shared
// object quest-starter union for one object.
func QueryObjectStartersForObject(ctx context.Context, pool *pgxpool.Pool, objectID int64) (*ObjectStarterQuestsForObject, error) {
	if pool == nil || objectID <= 0 {
		return ObjectStartersForObjectFromStatements(objectID, nil, nil, nil), nil
	}
	oStmts, err := objectQuestIDsStatements(ctx, pool, objectID)
	if err != nil {
		return nil, err
	}
	gStmts, err := objectGiversReverseStatements(ctx, pool, objectID)
	if err != nil {
		return nil, err
	}
	res := ObjectStartersForObjectFromStatements(objectID, oStmts, gStmts, nil)
	if len(res.Rows) > 0 {
		ids := make([]int64, 0, len(res.Rows))
		for _, r := range res.Rows {
			ids = append(ids, r.QuestID)
		}
		if names, nerr := heldQuestTitles(ctx, pool, ids); nerr == nil {
			res = ObjectStartersForObjectFromStatements(objectID, oStmts, gStmts, names)
		}
	}
	return res, nil
}
