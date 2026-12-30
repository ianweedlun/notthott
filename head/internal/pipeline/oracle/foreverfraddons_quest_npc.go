package oracle

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// Wave-2 foreverfraddons qg/qe NPC quest-giver and finisher fill (additive
// properties, no rules_version bump).
//
// Source: the same sha256-pinned foreverfraddons/forever-db slice sqlite
// (commit 4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381, slice_build 2026-12-29,
// target_client_build 1.60.1.71542). Table `kv`, tbl='qg' (quest givers) and
// tbl='qe' (quest finishers) rows are keyed by the quest ID (decimal string)
// and carry a JSON array of string refs: `'c<npc>'` = creature/NPC,
// `'o<object>'` = gameobject. Only `'c'` refs are read here; object refs are
// handled by the Slice 12 object_givers layer.
//
// Emits additive statements on layer annot:foreverfraddons:
//
//   - quest.ffdb_giver_npcs: held quest with >= 1 net-new NPC giver (qg 'c'
//     valid held NPC not already in that quest's held givers kind=="npc").
//   - quest.ffdb_finisher_npcs: held quest with >= 1 net-new NPC finisher (qe
//     'c' valid held NPC not already in that quest's held finishers
//     kind=="npc").
//
// Each statement carries {"npc_ids": [sorted unique ids], "count": n,
// derivation/attribution/source/target_build/slice_build/source_commit}.
// Existing statements (including quest.givers / quest.finishers) are never
// modified. Skipped pairs are counted so raw distinct pairs = emitted pairs +
// overlap_existing_npc + skipped_missing_quest + skipped_missing_npc.
const (
	foreverQGNPCSource      = trainerExactProvenanceTemplate + " / qg NPC giver fill"
	foreverQENPCSource      = trainerExactProvenanceTemplate + " / qe NPC finisher fill"
	foreverQGNPCLayer       = foreverFillsLayer
	foreverQGNPCDerivation  = "server_qg_npc_giver_fill"
	foreverQENPCDerivation  = "server_qe_npc_finisher_fill"
	foreverQGNPCTable       = "qg"
	foreverQENPCTable       = "qe"
	foreverGiverProperty    = "ffdb_giver_npcs"
	foreverFinisherProperty = "ffdb_finisher_npcs"
)

// foreverQuestNPCFillValue is the quest.ffdb_*_npcs value_json envelope,
// mirroring foreverObjectGiverValue (object_givers) field for field.
type foreverQuestNPCFillValue struct {
	NPCIDs       []int64 `json:"npc_ids"`
	Count        int     `json:"count"`
	Derivation   string  `json:"derivation"`
	Attribution  string  `json:"attribution"`
	Source       string  `json:"source"`
	TargetBuild  string  `json:"target_build"`
	SliceBuild   string  `json:"slice_build"`
	SourceCommit string  `json:"source_commit"`
}

// foreverQuestNPCRefPair is one distinct (quest_id, npc_id) ref pair.
type foreverQuestNPCRefPair struct {
	QuestID int64
	NPCID   int64
}

// foreverQuestNPCFillTable is the decoded qg or qe table.
type foreverQuestNPCFillTable struct {
	Table            string
	TotalRows        int
	SkippedBadKey    int
	SkippedBadValue  int
	NonStringRefs    int
	RawCRefs         int
	MalformedCRefs   int
	DuplicateCPairs  int
	OtherRefs        int
	DistinctRawPairs int
	Pairs            []foreverQuestNPCRefPair
}

// foreverQuestNPCFillDoc is the decoded qg + qe NPC ref tables.
type foreverQuestNPCFillDoc struct {
	Givers    foreverQuestNPCFillTable
	Finishers foreverQuestNPCFillTable
}

// foreverQuestNPCFillAccounting carries the reconciliation counts per
// property for the build log and tests. Closure:
//
//	distinct_raw_c_pairs = emitted_npc_pairs + overlap_existing_npc +
//	    skipped_missing_quest + skipped_missing_npc
//	emitted_quest_statements = distinct quests with >= 1 net-new pair
type foreverQuestNPCFillAccounting struct {
	Table                  string  `json:"table"`
	Property               string  `json:"property"`
	RawRows                int     `json:"raw_rows"`
	RawCRefs               int     `json:"raw_c_refs"`
	MalformedCRefs         int     `json:"malformed_c_refs"`
	DuplicateCPairs        int     `json:"duplicate_c_pairs"`
	OtherRefs              int     `json:"other_refs"`
	DistinctRawPairs       int     `json:"distinct_raw_c_pairs"`
	OverlapExistingNPC     int     `json:"overlap_existing_npc"`
	EmittedNPCPairs        int     `json:"emitted_npc_pairs"`
	SkippedMissingQuest    int     `json:"skipped_missing_quest"`
	SkippedMissingNPC      int     `json:"skipped_missing_npc"`
	EmittedQuestStatements int     `json:"emitted_quest_statements"`
	DistinctNPCs           int     `json:"distinct_npcs"`
	SkippedMissingQuestIDs []int64 `json:"skipped_missing_quest_ids,omitempty"`
	SkippedMissingNPCIDs   []int64 `json:"skipped_missing_npc_ids,omitempty"`
}

func decodeForeverQuestNPCTable(db *sql.DB, tbl string) (foreverQuestNPCFillTable, error) {
	out := foreverQuestNPCFillTable{Table: tbl}
	if db == nil {
		return out, fmt.Errorf("foreverfraddons %s: nil db handle", tbl)
	}
	rows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl = ? ORDER BY CAST(entity_key AS INTEGER), entity_key`, tbl)
	if err != nil {
		return out, fmt.Errorf("query foreverfraddons %s: %w", tbl, err)
	}
	defer rows.Close()
	pairSeen := map[foreverQuestNPCRefPair]bool{}
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return out, err
		}
		out.TotalRows++
		questID, perr := strconv.ParseInt(strings.TrimSpace(key), 10, 64)
		if perr != nil || questID <= 0 {
			out.SkippedBadKey++
			continue
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || trimmed == "null" {
			out.SkippedBadValue++
			continue
		}
		var refs []json.RawMessage
		if err := json.Unmarshal([]byte(trimmed), &refs); err != nil {
			out.SkippedBadValue++
			continue
		}
		for _, rr := range refs {
			var ref string
			if err := json.Unmarshal(rr, &ref); err != nil {
				out.NonStringRefs++
				continue
			}
			ref = strings.TrimSpace(ref)
			if !strings.HasPrefix(ref, "c") {
				if ref != "" {
					out.OtherRefs++
				}
				continue
			}
			out.RawCRefs++
			npcID, cerr := strconv.ParseInt(strings.TrimSpace(ref[1:]), 10, 64)
			if cerr != nil || npcID <= 0 {
				out.MalformedCRefs++
				continue
			}
			pair := foreverQuestNPCRefPair{QuestID: questID, NPCID: npcID}
			if pairSeen[pair] {
				out.DuplicateCPairs++
				continue
			}
			pairSeen[pair] = true
			out.Pairs = append(out.Pairs, pair)
		}
	}
	if err := rows.Err(); err != nil {
		return out, err
	}
	sort.Slice(out.Pairs, func(i, j int) bool {
		if out.Pairs[i].QuestID != out.Pairs[j].QuestID {
			return out.Pairs[i].QuestID < out.Pairs[j].QuestID
		}
		return out.Pairs[i].NPCID < out.Pairs[j].NPCID
	})
	out.DistinctRawPairs = len(out.Pairs)
	return out, nil
}

// decodeForeverFraddonsQuestNPCFill reads tbl='qg' and tbl='qe' NPC ('c')
// refs. Malformed rows/refs are counted and skipped, never guessed.
func decodeForeverFraddonsQuestNPCFill(db *sql.DB) (*foreverQuestNPCFillDoc, error) {
	if db == nil {
		return nil, fmt.Errorf("foreverfraddons quest npc fill: nil db handle")
	}
	givers, err := decodeForeverQuestNPCTable(db, foreverQGNPCTable)
	if err != nil {
		return nil, err
	}
	finishers, err := decodeForeverQuestNPCTable(db, foreverQENPCTable)
	if err != nil {
		return nil, err
	}
	return &foreverQuestNPCFillDoc{Givers: givers, Finishers: finishers}, nil
}

// decodeForeverQuestTypedLinks parses a stored givers/finishers statement value
// (direct JSON array or double-encoded JSON string) into typedLinks.
func decodeForeverQuestTypedLinks(raw string) []typedLink {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "null" {
		return nil
	}
	var direct []typedLink
	if err := json.Unmarshal([]byte(trimmed), &direct); err == nil {
		return direct
	}
	var inner string
	if err := json.Unmarshal([]byte(trimmed), &inner); err != nil {
		return nil
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(inner)), &direct); err != nil {
		return nil
	}
	return direct
}

// existingQuestNPCLinkIDs collects the held NPC ids already present in each
// quest's givers and finishers typed-link statements (kind == "npc", an absent
// kind is treated as npc like every display consumer).
func existingQuestNPCLinkIDs(stmts []oracle2.StatementInput) (givers, finishers map[int64]map[int64]bool) {
	givers = map[int64]map[int64]bool{}
	finishers = map[int64]map[int64]bool{}
	for _, st := range stmts {
		if st.Kind != "quest" || (st.Property != "givers" && st.Property != "finishers") {
			continue
		}
		qid, err := strconv.ParseInt(st.EntityID, 10, 64)
		if err != nil || qid <= 0 {
			continue
		}
		dst := givers
		if st.Property == "finishers" {
			dst = finishers
		}
		for _, l := range decodeForeverQuestTypedLinks(st.ValueJSON) {
			if l.ID <= 0 {
				continue
			}
			kind := strings.ToLower(strings.TrimSpace(l.Kind))
			if kind != "" && kind != "npc" {
				continue
			}
			if dst[qid] == nil {
				dst[qid] = map[int64]bool{}
			}
			dst[qid][l.ID] = true
		}
	}
	return givers, finishers
}

// addForeverFraddonsQuestNPCFill emits the additive quest.ffdb_giver_npcs and
// quest.ffdb_finisher_npcs statements, join-gated to held quest/npc entities
// and subtracting NPC links already held in the quest's givers/finishers
// field. Existing statements are never modified.
func addForeverFraddonsQuestNPCFill(b *builder, doc *foreverQuestNPCFillDoc) (foreverQuestNPCFillAccounting, foreverQuestNPCFillAccounting, error) {
	var giverAcct, finisherAcct foreverQuestNPCFillAccounting
	if doc == nil {
		return giverAcct, finisherAcct, nil
	}
	heldQuests := heldEntityIDSet(b.stmts, "quest")
	heldNPCs := heldEntityIDSet(b.stmts, "npc")
	giverExisting, finisherExisting := existingQuestNPCLinkIDs(b.stmts)

	emit := func(tbl foreverQuestNPCFillTable, property, derivation, source string, existing map[int64]map[int64]bool) (foreverQuestNPCFillAccounting, error) {
		acct := foreverQuestNPCFillAccounting{
			Table:            tbl.Table,
			Property:         property,
			RawRows:          tbl.TotalRows,
			RawCRefs:         tbl.RawCRefs,
			MalformedCRefs:   tbl.MalformedCRefs,
			DuplicateCPairs:  tbl.DuplicateCPairs,
			OtherRefs:        tbl.OtherRefs,
			DistinctRawPairs: tbl.DistinctRawPairs,
		}
		byQuest := map[int64]map[int64]bool{}
		skippedQuestSet := map[int64]bool{}
		skippedNPCEst := map[int64]bool{}
		for _, p := range tbl.Pairs {
			if !heldQuests[p.QuestID] {
				acct.SkippedMissingQuest++
				if !skippedQuestSet[p.QuestID] {
					skippedQuestSet[p.QuestID] = true
					acct.SkippedMissingQuestIDs = append(acct.SkippedMissingQuestIDs, p.QuestID)
				}
				continue
			}
			if !heldNPCs[p.NPCID] {
				acct.SkippedMissingNPC++
				if !skippedNPCEst[p.NPCID] {
					skippedNPCEst[p.NPCID] = true
					acct.SkippedMissingNPCIDs = append(acct.SkippedMissingNPCIDs, p.NPCID)
				}
				continue
			}
			if existing[p.QuestID] != nil && existing[p.QuestID][p.NPCID] {
				acct.OverlapExistingNPC++
				continue
			}
			acct.EmittedNPCPairs++
			if byQuest[p.QuestID] == nil {
				byQuest[p.QuestID] = map[int64]bool{}
			}
			byQuest[p.QuestID][p.NPCID] = true
		}
		questIDs := make([]int64, 0, len(byQuest))
		for qid := range byQuest {
			questIDs = append(questIDs, qid)
		}
		sort.Slice(questIDs, func(i, j int) bool { return questIDs[i] < questIDs[j] })
		distinctNPCs := map[int64]bool{}
		for _, qid := range questIDs {
			ids := make([]int64, 0, len(byQuest[qid]))
			for nid := range byQuest[qid] {
				ids = append(ids, nid)
				distinctNPCs[nid] = true
			}
			sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
			if len(ids) == 0 {
				continue
			}
			val := foreverQuestNPCFillValue{
				NPCIDs:       ids,
				Count:        len(ids),
				Derivation:   derivation,
				Attribution:  foreverFillsAttribution,
				Source:       source,
				TargetBuild:  foreverFillsTargetBuild,
				SliceBuild:   foreverFillsSliceBuild,
				SourceCommit: foreverFillsSourceCommit,
			}
			if err := b.addBaseLayer("quest", qid, property, val, foreverQGNPCLayer, source); err != nil {
				return acct, err
			}
			acct.EmittedQuestStatements++
		}
		acct.DistinctNPCs = len(distinctNPCs)
		sort.Slice(acct.SkippedMissingQuestIDs, func(i, j int) bool { return acct.SkippedMissingQuestIDs[i] < acct.SkippedMissingQuestIDs[j] })
		sort.Slice(acct.SkippedMissingNPCIDs, func(i, j int) bool { return acct.SkippedMissingNPCIDs[i] < acct.SkippedMissingNPCIDs[j] })
		fmt.Fprintf(os.Stderr,
			"foreverfraddons quest.%s layer: tbl=%s raw_rows=%d raw_c_refs=%d malformed_c_refs=%d duplicate_c_pairs=%d distinct_raw_c_pairs=%d overlap_existing_npc=%d emitted_npc_pairs=%d skipped_missing_quest=%d skipped_missing_npc=%d emitted_quest_statements=%d distinct_npcs=%d other_refs=%d\n",
			property, tbl.Table, acct.RawRows, acct.RawCRefs, acct.MalformedCRefs, acct.DuplicateCPairs,
			acct.DistinctRawPairs, acct.OverlapExistingNPC, acct.EmittedNPCPairs,
			acct.SkippedMissingQuest, acct.SkippedMissingNPC, acct.EmittedQuestStatements,
			acct.DistinctNPCs, acct.OtherRefs)
		return acct, nil
	}

	var err error
	giverAcct, err = emit(doc.Givers, foreverGiverProperty, foreverQGNPCDerivation, foreverQGNPCSource, giverExisting)
	if err != nil {
		return giverAcct, finisherAcct, err
	}
	finisherAcct, err = emit(doc.Finishers, foreverFinisherProperty, foreverQENPCDerivation, foreverQENPCSource, finisherExisting)
	if err != nil {
		return giverAcct, finisherAcct, err
	}
	return giverAcct, finisherAcct, nil
}
