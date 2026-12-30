package oracle

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Wave-2 foreverfraddons profession-rank trainer-list layer (additive-only, no
// rules_version bump).
//
// Source: a sha256-pinned JSON slice extracted from the pinned
// foreverfraddons/forever-db Lua corpus (commit
// 4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381, slice_build 2026-12-29,
// target_client_build 1.60.1.71542). The `prank` table is
// {skill line: {step: {npc, ...}}}: which trainers teach each profession rank
// (server trainer-list data plus recorded Forever player trainer lists; steps
// 1 Apprentice, 2 Journeyman, 3 Expert, 4 Artisan).
//
// Emits ONE additive `skill_line` statement per held skill line with property
// `rank_trainers`. Skill lines absent from the client SkillLine table (no
// DisplayName_lang on the pinned client build) are excluded completely and
// counted; NPC ids not held as `npc` entities are skipped defensively and
// counted. Existing statements are never modified.
const (
	DefaultForeverFraddonsPrank = "/home/ian/notthott-data/foreverfraddons-prank-4d1999f.json"

	ForeverFraddonsPrankSHA256 = "959778efa66843d15131d0f6b59a3f94704638f97f7d5248d63fc6e935b5e8ba"

	foreverPrankSource     = trainerExactProvenanceTemplate + " / prank"
	foreverPrankLayer      = foreverFillsLayer
	foreverPrankDerivation = oracle2.ProfessionRankTrainersDerivation
)

// foreverPrankStep is one decoded rank step for a skill line.
type foreverPrankStep struct {
	Step   int
	NPCIDs []int64 // sorted ascending, deduped
}

// foreverPrankSkillLine is one decoded skill-line entry (possibly with no
// held steps: the raw slice keys exist with empty step tables).
type foreverPrankSkillLine struct {
	SkillLine int64
	Steps     []foreverPrankStep // sorted by Step ascending
}

func (sl foreverPrankSkillLine) tripleCount() int {
	n := 0
	for _, st := range sl.Steps {
		n += len(st.NPCIDs)
	}
	return n
}

// foreverPrankDecoded is the decoded `prank` table.
type foreverPrankDecoded struct {
	Present          bool
	SkillLines       []foreverPrankSkillLine // sorted by SkillLine ascending
	RawTriples       int                     // raw NPC entries across all steps
	DuplicateTriples int
	SkippedBadKey    int
	SkippedBadValue  int
	SkippedBadStep   int
}

// foreverRankTrainersValue is the skill_line.rank_trainers value_json envelope.
type foreverRankTrainersValue struct {
	SkillLine     int64                        `json:"skill_line"`
	SkillLineName string                       `json:"skill_line_name"`
	Ranks         []oracle2.HeldProfessionRank `json:"ranks"`
	Count         int                          `json:"count"`
	Attribution   string                       `json:"attribution"`
	Source        string                       `json:"source"`
	Derivation    string                       `json:"derivation"`
	TargetBuild   string                       `json:"target_build"`
	SliceBuild    string                       `json:"slice_build"`
	SourceCommit  string                       `json:"source_commit"`
}

// foreverPrankAccounting carries the reconciliation counts for the build log
// and tests. On the pinned slice:
//
//	raw_prank_triples = skipped_no_client_skill_line_triples +
//	                    skipped_unknown_npc + emitted_triples
type foreverPrankAccounting struct {
	RawSkillLines                   int         `json:"raw_skill_lines"`
	RawPrankTriples                 int         `json:"raw_prank_triples"`
	DuplicateTriples                int         `json:"duplicate_triples"`
	SkippedNoClientSkillLineTriples int         `json:"skipped_no_client_skill_line_triples"`
	SkippedNoClientSkillLineIDs     []int64     `json:"skipped_no_client_skill_line_ids,omitempty"`
	SkippedUnknownNPC               int         `json:"skipped_unknown_npc"`
	SkippedUnknownNPCIDs            []int64     `json:"skipped_unknown_npc_ids,omitempty"`
	EmittedTriples                  int         `json:"emitted_triples"`
	EmittedSkillLines               int         `json:"emitted_skill_lines"`
	DistinctTrainerNPCs             int         `json:"distinct_trainer_npcs"`
	EmptyRankSkillLines             int         `json:"empty_rank_skill_lines"`
	StepTripleTotals                map[int]int `json:"step_triple_totals,omitempty"`
}

// decodeForeverPrankNPCList decodes one step's NPC id array. Empty/absent
// entries (null, {}, empty array) yield no ids; non-array values and
// non-integer entries are counted and skipped, never guessed.
func decodeForeverPrankNPCList(raw json.RawMessage, doc *foreverPrankDecoded) []int64 {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" || trimmed == "{}" {
		return nil
	}
	if !strings.HasPrefix(trimmed, "[") {
		doc.SkippedBadValue++
		return nil
	}
	var elems []json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &elems); err != nil {
		doc.SkippedBadValue++
		return nil
	}
	ids := make([]int64, 0, len(elems))
	for _, el := range elems {
		id, ok := decodeForeverJSONInt64(el)
		if !ok || id <= 0 {
			doc.SkippedBadValue++
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

func normalizePrankStep(doc *foreverPrankDecoded, step int, rawIDs []int64) (foreverPrankStep, bool) {
	if len(rawIDs) == 0 {
		return foreverPrankStep{}, false
	}
	doc.RawTriples += len(rawIDs)
	seen := map[int64]bool{}
	ids := make([]int64, 0, len(rawIDs))
	for _, id := range rawIDs {
		if seen[id] {
			doc.DuplicateTriples++
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return foreverPrankStep{Step: step, NPCIDs: ids}, true
}

// decodeForeverFraddonsPrank decodes the raw prank JSON slice. Both value
// shapes are supported: a JSON array indexed by step (element i = step i+1,
// with null/{} holes) and a JSON object keyed by step-number strings (sparse
// steps keep their exact step numbers).
func decodeForeverFraddonsPrank(raw []byte) (*foreverPrankDecoded, error) {
	doc := &foreverPrankDecoded{}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return doc, nil
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(trimmed), &top); err != nil {
		return nil, fmt.Errorf("decode foreverfraddons prank json: %w", err)
	}
	keys := make([]string, 0, len(top))
	for k := range top {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ai, aerr := strconv.ParseInt(strings.TrimSpace(keys[i]), 10, 64)
		bi, berr := strconv.ParseInt(strings.TrimSpace(keys[j]), 10, 64)
		if aerr == nil && berr == nil {
			return ai < bi
		}
		return keys[i] < keys[j]
	})
	for _, key := range keys {
		skillLineID, perr := strconv.ParseInt(strings.TrimSpace(key), 10, 64)
		if perr != nil || skillLineID <= 0 {
			doc.SkippedBadKey++
			continue
		}
		val := strings.TrimSpace(string(top[key]))
		if val == "" || val == "null" {
			doc.SkillLines = append(doc.SkillLines, foreverPrankSkillLine{SkillLine: skillLineID})
			continue
		}
		steps := map[int]foreverPrankStep{}
		switch {
		case strings.HasPrefix(val, "["):
			var arr []json.RawMessage
			if err := json.Unmarshal([]byte(val), &arr); err != nil {
				doc.SkippedBadValue++
				continue
			}
			for i, el := range arr {
				rawIDs := decodeForeverPrankNPCList(el, doc)
				if step, ok := normalizePrankStep(doc, i+1, rawIDs); ok {
					steps[step.Step] = step
				}
			}
		case strings.HasPrefix(val, "{"):
			var obj map[string]json.RawMessage
			if err := json.Unmarshal([]byte(val), &obj); err != nil {
				doc.SkippedBadValue++
				continue
			}
			stepKeys := make([]string, 0, len(obj))
			for sk := range obj {
				stepKeys = append(stepKeys, sk)
			}
			sort.Strings(stepKeys)
			for _, sk := range stepKeys {
				stepNum, sperr := strconv.Atoi(strings.TrimSpace(sk))
				if sperr != nil || oracle2.ProfessionRankLabel(stepNum) == "" {
					doc.SkippedBadStep++
					continue
				}
				rawIDs := decodeForeverPrankNPCList(obj[sk], doc)
				if step, ok := normalizePrankStep(doc, stepNum, rawIDs); ok {
					steps[step.Step] = step
				}
			}
		default:
			doc.SkippedBadValue++
			continue
		}
		stepsOut := make([]foreverPrankStep, 0, len(steps))
		for _, st := range steps {
			stepsOut = append(stepsOut, st)
		}
		sort.Slice(stepsOut, func(i, j int) bool { return stepsOut[i].Step < stepsOut[j].Step })
		doc.SkillLines = append(doc.SkillLines, foreverPrankSkillLine{SkillLine: skillLineID, Steps: stepsOut})
	}
	sort.Slice(doc.SkillLines, func(i, j int) bool { return doc.SkillLines[i].SkillLine < doc.SkillLines[j].SkillLine })
	return doc, nil
}

// loadPinnedForeverFraddonsPrank reads and sha256-verifies the pinned prank
// JSON slice. A missing file at the default path yields an empty document (no
// statements), matching the optional sidecar convention; a present file whose
// sha256 differs from the pin fails closed.
func loadPinnedForeverFraddonsPrank(path string) (*foreverPrankDecoded, error) {
	if path == "" {
		path = DefaultForeverFraddonsPrank
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "foreverfraddons prank layer: %s not present, skipping\n", path)
		return &foreverPrankDecoded{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("stat foreverfraddons prank json %s: %w", path, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("foreverfraddons prank json %s is a directory", path)
	}
	sha, err := fileSHA256Hex(path)
	if err != nil {
		return nil, fmt.Errorf("hash foreverfraddons prank json %s: %w", path, err)
	}
	if sha != ForeverFraddonsPrankSHA256 {
		return nil, fmt.Errorf("foreverfraddons prank json %s sha256 = %s, want pinned %s", path, sha, ForeverFraddonsPrankSHA256)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read foreverfraddons prank json %s: %w", path, err)
	}
	doc, err := decodeForeverFraddonsPrank(data)
	if err != nil {
		return nil, err
	}
	doc.Present = true
	return doc, nil
}

// addForeverFraddonsPrank emits the additive skill_line.rank_trainers
// statements from the decoded prank slice, gated on client SkillLine names and
// held npc entities. Existing statements are never modified.
func addForeverFraddonsPrank(b *builder, doc *foreverPrankDecoded, skillLineNames map[int64]string) (foreverPrankAccounting, error) {
	acct := foreverPrankAccounting{StepTripleTotals: map[int]int{}}
	if doc == nil {
		return acct, nil
	}
	heldNPCs := heldEntityIDSet(b.stmts, "npc")
	distinctNPCs := map[int64]bool{}
	acct.RawSkillLines = len(doc.SkillLines)
	acct.RawPrankTriples = doc.RawTriples
	acct.DuplicateTriples = doc.DuplicateTriples
	for _, sl := range doc.SkillLines {
		name := strings.TrimSpace(skillLineNames[sl.SkillLine])
		if name == "" {
			acct.SkippedNoClientSkillLineTriples += sl.tripleCount()
			acct.SkippedNoClientSkillLineIDs = append(acct.SkippedNoClientSkillLineIDs, sl.SkillLine)
			continue
		}
		ranks := make([]oracle2.HeldProfessionRank, 0, len(sl.Steps))
		count := 0
		for _, st := range sl.Steps {
			ids := make([]int64, 0, len(st.NPCIDs))
			for _, npcID := range st.NPCIDs {
				if !heldNPCs[npcID] {
					acct.SkippedUnknownNPC++
					acct.SkippedUnknownNPCIDs = append(acct.SkippedUnknownNPCIDs, npcID)
					continue
				}
				ids = append(ids, npcID)
				distinctNPCs[npcID] = true
				acct.StepTripleTotals[st.Step]++
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			if len(ids) == 0 {
				continue
			}
			ranks = append(ranks, oracle2.HeldProfessionRank{
				Step:      st.Step,
				RankLabel: oracle2.ProfessionRankLabel(st.Step),
				NPCIDs:    ids,
			})
			count += len(ids)
			acct.EmittedTriples += len(ids)
		}
		val := foreverRankTrainersValue{
			SkillLine:     sl.SkillLine,
			SkillLineName: name,
			Ranks:         ranks,
			Count:         count,
			Attribution:   oracle2.ForeverFraddonsAttribution,
			Source:        foreverPrankSource,
			Derivation:    foreverPrankDerivation,
			TargetBuild:   trainerExactBuild,
			SliceBuild:    trainerExactSliceBuild,
			SourceCommit:  trainerExactSourceCommit,
		}
		if err := b.addBaseLayer("skill_line", sl.SkillLine, "rank_trainers", val, foreverPrankLayer, foreverPrankSource); err != nil {
			return acct, err
		}
		acct.EmittedSkillLines++
		if len(ranks) == 0 {
			acct.EmptyRankSkillLines++
		}
	}
	acct.DistinctTrainerNPCs = len(distinctNPCs)
	fmt.Fprintf(os.Stderr,
		"foreverfraddons skill_line.rank_trainers layer: raw_skill_lines=%d raw_prank_triples=%d skipped_no_client_skill_line_triples=%d skipped_no_client_skill_line_ids=%v skipped_unknown_npc=%d emitted_triples=%d emitted_skill_lines=%d empty_rank_skill_lines=%d distinct_trainer_npcs=%d step_totals=%v\n",
		acct.RawSkillLines, acct.RawPrankTriples, acct.SkippedNoClientSkillLineTriples, acct.SkippedNoClientSkillLineIDs,
		acct.SkippedUnknownNPC, acct.EmittedTriples, acct.EmittedSkillLines, acct.EmptyRankSkillLines,
		acct.DistinctTrainerNPCs, acct.StepTripleTotals)
	return acct, nil
}

// SkillLinesCount returns the number of decoded top-level skill-line keys.
func (d *foreverPrankDecoded) SkillLinesCount() int {
	if d == nil {
		return 0
	}
	return len(d.SkillLines)
}
