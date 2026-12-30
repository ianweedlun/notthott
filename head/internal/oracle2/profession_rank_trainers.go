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
// annot:foreverfraddons skill_line.rank_trainers payload (profession-rank
// trainer lists from the `prank` table of the pinned foreverfraddons/forever-db
// slice).
//
// The payload stores one statement per held skill line carrying the rank steps
// (1 Apprentice, 2 Journeyman, 3 Expert, 4 Artisan) and the recorded trainer
// NPC ids for each step. The data is held profession-rank trainer lists
// (server trainer-list data plus recorded Forever trainer lists) — never a
// complete player-observed census in Forever.

const (
	// ProfessionRankTrainersKind is the statement/entity kind carrying the
	// additive profession-rank trainer lists.
	ProfessionRankTrainersKind = "skill_line"
	// ProfessionRankTrainersProperty is the statement property name.
	ProfessionRankTrainersProperty = "rank_trainers"
	// ProfessionRankTrainersLayer is the source layer of the payload.
	ProfessionRankTrainersLayer = "annot:foreverfraddons"
	// ProfessionRankTrainersNote is the honest provenance note shared by the
	// NPC record API, the NPC HTML section and Ask answers.
	ProfessionRankTrainersNote = "Held profession-rank trainer lists (server and recorded list data — not a complete player-observed census)."
	// ProfessionRankTrainersDerivation is the payload derivation tag.
	ProfessionRankTrainersDerivation = "trainer_list_and_recorded_lists"
)

// ProfessionRankLabel returns the human rank label for a prank step
// (1 Apprentice, 2 Journeyman, 3 Expert, 4 Artisan) or "" for an unknown step.
func ProfessionRankLabel(step int) string {
	switch step {
	case 1:
		return "Apprentice"
	case 2:
		return "Journeyman"
	case 3:
		return "Expert"
	case 4:
		return "Artisan"
	default:
		return ""
	}
}

// ProfessionRankStep maps a rank word onto its prank step number. ok is false
// for an unrecognized word (never guessed).
func ProfessionRankStep(word string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(word)) {
	case "apprentice":
		return 1, true
	case "journeyman":
		return 2, true
	case "expert":
		return 3, true
	case "artisan":
		return 4, true
	}
	return 0, false
}

// HeldProfessionRank is one rank step in the skill_line.rank_trainers payload.
type HeldProfessionRank struct {
	Step      int     `json:"step"`
	RankLabel string  `json:"rank_label"`
	NPCIDs    []int64 `json:"npc_ids"`
}

// HeldSkillLineRankTrainers is the parsed skill_line.rank_trainers payload for
// one held skill line. Ranks are sorted by step ascending and each NPCIDs list
// is sorted ascending and deduped. Count always equals the sum of len(NPCIDs).
type HeldSkillLineRankTrainers struct {
	SkillLine     int64                `json:"skill_line"`
	SkillLineName string               `json:"skill_line_name"`
	Ranks         []HeldProfessionRank `json:"ranks"`
	Count         int                  `json:"count"`
	Attribution   string               `json:"attribution"`
	Source        string               `json:"source"`
	Derivation    string               `json:"derivation"`
	TargetBuild   string               `json:"target_build"`
	SliceBuild    string               `json:"slice_build"`
	SourceCommit  string               `json:"source_commit"`
	Layer         string               `json:"-"`
}

// NPCProfessionRankTaught is one reverse-index entry: a profession rank one NPC
// can teach according to the held lists.
type NPCProfessionRankTaught struct {
	SkillLine     int64  `json:"skill_line"`
	SkillLineName string `json:"skill_line_name"`
	Step          int    `json:"step"`
	RankLabel     string `json:"rank_label"`
}

// ProfessionRankTrainerIndex is the shared in-memory view over the held
// skill_line.rank_trainers statements: per-skill-line list payload plus the
// NPC reverse index used by the NPC record API/HTML and Ask.
type ProfessionRankTrainerIndex struct {
	BySkillLine  map[int64]*HeldSkillLineRankTrainers
	ByNPC        map[int64][]NPCProfessionRankTaught
	SkillLineIDs []int64
}

// ParseProfessionRankTrainersValue parses a skill_line.rank_trainers JSON
// value. ok is false when the value cannot be decoded, has no positive
// skill_line id, or carries no skill_line_name. Rank steps with an unknown step
// number are dropped; duplicate steps are merged; NPC ids are deduped and
// sorted; Count is recomputed from the kept NPC ids (never trusted blindly).
func ParseProfessionRankTrainersValue(raw string) (*HeldSkillLineRankTrainers, bool) {
	var v struct {
		SkillLine     int64                `json:"skill_line"`
		SkillLineName string               `json:"skill_line_name"`
		Ranks         []HeldProfessionRank `json:"ranks"`
		Count         int                  `json:"count"`
		Attribution   string               `json:"attribution"`
		Source        string               `json:"source"`
		Derivation    string               `json:"derivation"`
		TargetBuild   string               `json:"target_build"`
		SliceBuild    string               `json:"slice_build"`
		SourceCommit  string               `json:"source_commit"`
	}
	if !decodeStatementJSON(raw, &v) {
		return nil, false
	}
	name := strings.TrimSpace(v.SkillLineName)
	if v.SkillLine <= 0 || name == "" {
		return nil, false
	}
	stepSeen := map[int]bool{}
	stepSets := map[int]map[int64]bool{}
	for _, r := range v.Ranks {
		if ProfessionRankLabel(r.Step) == "" {
			continue
		}
		if stepSets[r.Step] == nil {
			stepSets[r.Step] = map[int64]bool{}
		}
		stepSeen[r.Step] = true
		for _, id := range r.NPCIDs {
			if id > 0 {
				stepSets[r.Step][id] = true
			}
		}
	}
	steps := make([]int, 0, len(stepSeen))
	for step := range stepSeen {
		steps = append(steps, step)
	}
	sort.Ints(steps)
	ranks := make([]HeldProfessionRank, 0, len(steps))
	total := 0
	for _, step := range steps {
		ids := make([]int64, 0, len(stepSets[step]))
		for id := range stepSets[step] {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		ranks = append(ranks, HeldProfessionRank{
			Step:      step,
			RankLabel: ProfessionRankLabel(step),
			NPCIDs:    ids,
		})
		total += len(ids)
	}
	return &HeldSkillLineRankTrainers{
		SkillLine:     v.SkillLine,
		SkillLineName: name,
		Ranks:         ranks,
		Count:         total,
		Attribution:   v.Attribution,
		Source:        v.Source,
		Derivation:    v.Derivation,
		TargetBuild:   v.TargetBuild,
		SliceBuild:    v.SliceBuild,
		SourceCommit:  v.SourceCommit,
	}, true
}

// SelectProfessionRankTrainersStatement picks the skill_line.rank_trainers
// statement for one skill line entity (preferring the annot:foreverfraddons
// layer, then GUID order) and parses it.
func SelectProfessionRankTrainersStatement(stmts []StatementRow) (StatementRow, *HeldSkillLineRankTrainers, bool) {
	var cands []StatementRow
	for _, st := range stmts {
		if st.Kind == ProfessionRankTrainersKind && st.Property == ProfessionRankTrainersProperty {
			cands = append(cands, st)
		}
	}
	if len(cands) == 0 {
		return StatementRow{}, nil, false
	}
	sort.SliceStable(cands, func(i, j int) bool {
		li := cands[i].Layer == ProfessionRankTrainersLayer
		lj := cands[j].Layer == ProfessionRankTrainersLayer
		if li != lj {
			return li
		}
		return cands[i].GUID < cands[j].GUID
	})
	for _, st := range cands {
		if parsed, ok := ParseProfessionRankTrainersValue(st.ValueJSON); ok {
			parsed.Layer = st.Layer
			return st, parsed, true
		}
	}
	return StatementRow{}, nil, false
}

func professionEntityIDLess(a, b string) bool {
	ai, aerr := strconv.ParseInt(strings.TrimSpace(a), 10, 64)
	bi, berr := strconv.ParseInt(strings.TrimSpace(b), 10, 64)
	if aerr == nil && berr == nil {
		return ai < bi
	}
	return a < b
}

// BuildProfessionRankTrainerIndex builds the shared skill-line + NPC reverse
// index from statement rows (any ordering). Only statements with kind
// skill_line and property rank_trainers participate; malformed payloads are
// dropped, never guessed. NPC reverse entries are sorted by (skill_line, step).
func BuildProfessionRankTrainerIndex(stmts []StatementRow) *ProfessionRankTrainerIndex {
	idx := &ProfessionRankTrainerIndex{
		BySkillLine: map[int64]*HeldSkillLineRankTrainers{},
		ByNPC:       map[int64][]NPCProfessionRankTaught{},
	}
	byEntity := map[string][]StatementRow{}
	var order []string
	for _, st := range stmts {
		if st.Kind != ProfessionRankTrainersKind || st.Property != ProfessionRankTrainersProperty {
			continue
		}
		eid := strings.TrimSpace(st.EntityID)
		if eid == "" {
			continue
		}
		if _, ok := byEntity[eid]; !ok {
			order = append(order, eid)
		}
		byEntity[eid] = append(byEntity[eid], st)
	}
	sort.Slice(order, func(i, j int) bool { return professionEntityIDLess(order[i], order[j]) })
	for _, eid := range order {
		_, held, ok := SelectProfessionRankTrainersStatement(byEntity[eid])
		if !ok {
			continue
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		if held.SkillLine <= 0 {
			held.SkillLine = id
		}
		if _, dup := idx.BySkillLine[id]; dup {
			continue
		}
		idx.BySkillLine[id] = held
		idx.SkillLineIDs = append(idx.SkillLineIDs, id)
		for _, r := range held.Ranks {
			for _, npcID := range r.NPCIDs {
				if npcID <= 0 {
					continue
				}
				idx.ByNPC[npcID] = append(idx.ByNPC[npcID], NPCProfessionRankTaught{
					SkillLine:     id,
					SkillLineName: held.SkillLineName,
					Step:          r.Step,
					RankLabel:     r.RankLabel,
				})
			}
		}
	}
	sort.Slice(idx.SkillLineIDs, func(i, j int) bool { return idx.SkillLineIDs[i] < idx.SkillLineIDs[j] })
	for npcID, entries := range idx.ByNPC {
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].SkillLine != entries[j].SkillLine {
				return entries[i].SkillLine < entries[j].SkillLine
			}
			return entries[i].Step < entries[j].Step
		})
		deduped := entries[:0]
		for _, e := range entries {
			if len(deduped) > 0 {
				last := deduped[len(deduped)-1]
				if last.SkillLine == e.SkillLine && last.Step == e.Step {
					continue
				}
			}
			deduped = append(deduped, e)
		}
		idx.ByNPC[npcID] = deduped
	}
	return idx
}

// QueryProfessionRankTrainerStatements reads the held skill_line.rank_trainers
// statements from PostgreSQL (only the held rows; read-only).
func QueryProfessionRankTrainerStatements(ctx context.Context, pool *pgxpool.Pool) ([]StatementRow, error) {
	if pool == nil {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(source_commit, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements
 WHERE kind = 'skill_line' AND property = 'rank_trainers'
 ORDER BY kind, entity_id, property, rank DESC, guid ASC`)
	if err != nil {
		return nil, fmt.Errorf("query profession rank_trainers statements: %w", err)
	}
	defer rows.Close()
	out := make([]StatementRow, 0)
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.GUID, &r.Kind, &r.EntityID, &r.Property, &r.ValueJSON,
			&r.Rank, &r.Layer, &r.Source, &r.SourceCommit, &r.TargetBuild, &r.RetrievedAt); err != nil {
			return nil, fmt.Errorf("scan profession rank_trainers statement: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// LoadProfessionRankTrainerIndex loads and indexes the held profession-rank
// trainer statements from PostgreSQL.
func LoadProfessionRankTrainerIndex(ctx context.Context, pool *pgxpool.Pool) (*ProfessionRankTrainerIndex, error) {
	stmts, err := QueryProfessionRankTrainerStatements(ctx, pool)
	if err != nil {
		return nil, err
	}
	return BuildProfessionRankTrainerIndex(stmts), nil
}

// SkillLineRankStep returns the sorted NPC ids for one (skill line, step), or
// nil when the step is not held.
func (idx *ProfessionRankTrainerIndex) SkillLineRankStep(skillLine int64, step int) []int64 {
	if idx == nil {
		return nil
	}
	held := idx.BySkillLine[skillLine]
	if held == nil {
		return nil
	}
	for _, r := range held.Ranks {
		if r.Step == step {
			return append([]int64(nil), r.NPCIDs...)
		}
	}
	return nil
}

// HeldRankLabels returns the rank labels present for a skill line in step
// order (empty slice when none).
func (idx *ProfessionRankTrainerIndex) HeldRankLabels(skillLine int64) []string {
	if idx == nil {
		return nil
	}
	held := idx.BySkillLine[skillLine]
	if held == nil {
		return nil
	}
	out := make([]string, 0, len(held.Ranks))
	for _, r := range held.Ranks {
		out = append(out, r.RankLabel)
	}
	return out
}
