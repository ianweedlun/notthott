package oracle

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
)

// Wave-2 foreverfraddons qg object-starter layer (additive-only, no
// rules_version bump).
//
// Source: the same sha256-pinned foreverfraddons/forever-db slice sqlite
// (commit 4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381, slice_build 2026-12-29,
// target_client_build 1.60.1.71542). Table `kv`, tbl='qg' rows are keyed by
// the quest ID (decimal string) and carry a JSON array of string refs:
// `'c<npc>'` = creature/NPC quest giver (NOT touched or imported in this
// slice), `'o<object>'` = gameobject quest starter (books, posters, chests).
//
// Emits ONE additive `quest` statement per held quest entity with property
// `object_givers`: {"object_ids": [sorted unique object ids], "count": n,
// derivation/attribution/source/target_build/slice_build/source_commit}.
// Pairs are join-gated to held `quest` AND `object` entities; skipped pairs are
// counted so raw distinct pairs = emitted pairs + skipped_missing_quest +
// skipped_missing_object. Existing statements (including quest.givers) are
// never modified.
const (
	foreverQGSource     = trainerExactProvenanceTemplate + " / qg object refs"
	foreverQGLayer      = foreverFillsLayer
	foreverQGDerivation = "server_qg_object_refs"
)

// foreverObjectGiverValue is the quest.object_givers value_json envelope.
type foreverObjectGiverValue struct {
	ObjectIDs    []int64 `json:"object_ids"`
	Count        int     `json:"count"`
	Derivation   string  `json:"derivation"`
	Attribution  string  `json:"attribution"`
	Source       string  `json:"source"`
	TargetBuild  string  `json:"target_build"`
	SliceBuild   string  `json:"slice_build"`
	SourceCommit string  `json:"source_commit"`
}

// foreverObjectGiverPair is one distinct (quest_id, object_id) starter pair.
type foreverObjectGiverPair struct {
	QuestID  int64
	ObjectID int64
}

// foreverQGDecoded is the decoded `qg` table. Only `o` refs are kept as pairs;
// `c` refs are counted for the reconciliation log and never emitted.
type foreverQGDecoded struct {
	TotalRows        int
	SkippedBadKey    int
	SkippedBadValue  int
	NonStringRefs    int
	RawCRefs         int
	RawORefs         int
	MalformedORefs   int
	DuplicateOPairs  int
	DistinctRawPairs int
	Pairs            []foreverObjectGiverPair
}

// foreverQGAccounting carries the join-gate reconciliation counts for the
// build log and tests. On the pinned slice:
//
//	raw_o_refs (477) = distinct_raw_o_pairs (477) + malformed/duplicate
//	distinct_raw_o_pairs = emitted_object_pairs + skipped_missing_quest +
//	                       skipped_missing_object
//	emitted_quest_statements = distinct quests with >= 1 valid object pair
type foreverQGAccounting struct {
	RawQGRows               int     `json:"raw_qg_rows"`
	RawCRefs                int     `json:"raw_c_refs"`
	RawORefs                int     `json:"raw_o_refs"`
	MalformedORefs          int     `json:"malformed_o_refs"`
	DistinctRawPairs        int     `json:"distinct_raw_o_pairs"`
	DuplicateOPairs         int     `json:"duplicate_o_pairs"`
	EmittedObjectPairs      int     `json:"emitted_object_pairs"`
	SkippedMissingQuest     int     `json:"skipped_missing_quest"`
	SkippedMissingObject    int     `json:"skipped_missing_object"`
	SkippedEmptyQuests      int     `json:"skipped_empty_quests"`
	EmittedQuestStatements  int     `json:"emitted_quest_statements"`
	DistinctQuests          int     `json:"distinct_quests"`
	DistinctObjects         int     `json:"distinct_objects"`
	SkippedMissingQuestIDs  []int64 `json:"skipped_missing_quest_ids,omitempty"`
	SkippedMissingObjectIDs []int64 `json:"skipped_missing_object_ids,omitempty"`
}

// decodeForeverFraddonsQG reads tbl='qg'. Malformed rows/refs are counted and
// skipped, never guessed. 'c' refs are counted and ignored.
func decodeForeverFraddonsQG(db *sql.DB) (*foreverQGDecoded, error) {
	if db == nil {
		return nil, fmt.Errorf("foreverfraddons qg: nil db handle")
	}
	doc := &foreverQGDecoded{}
	rows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl = 'qg' ORDER BY CAST(entity_key AS INTEGER), entity_key`)
	if err != nil {
		return nil, fmt.Errorf("query foreverfraddons qg: %w", err)
	}
	defer rows.Close()
	pairSeen := map[foreverObjectGiverPair]bool{}
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		doc.TotalRows++
		questID, perr := strconv.ParseInt(strings.TrimSpace(key), 10, 64)
		if perr != nil || questID <= 0 {
			doc.SkippedBadKey++
			continue
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || trimmed == "null" {
			doc.SkippedBadValue++
			continue
		}
		var refs []json.RawMessage
		if err := json.Unmarshal([]byte(trimmed), &refs); err != nil {
			doc.SkippedBadValue++
			continue
		}
		for _, rr := range refs {
			var ref string
			if err := json.Unmarshal(rr, &ref); err != nil {
				doc.NonStringRefs++
				continue
			}
			ref = strings.TrimSpace(ref)
			if strings.HasPrefix(ref, "c") {
				doc.RawCRefs++
				continue
			}
			if !strings.HasPrefix(ref, "o") {
				continue
			}
			doc.RawORefs++
			objectID, oerr := strconv.ParseInt(strings.TrimSpace(ref[1:]), 10, 64)
			if oerr != nil || objectID <= 0 {
				doc.MalformedORefs++
				continue
			}
			pair := foreverObjectGiverPair{QuestID: questID, ObjectID: objectID}
			if pairSeen[pair] {
				doc.DuplicateOPairs++
				continue
			}
			pairSeen[pair] = true
			doc.Pairs = append(doc.Pairs, pair)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(doc.Pairs, func(i, j int) bool {
		if doc.Pairs[i].QuestID != doc.Pairs[j].QuestID {
			return doc.Pairs[i].QuestID < doc.Pairs[j].QuestID
		}
		return doc.Pairs[i].ObjectID < doc.Pairs[j].ObjectID
	})
	doc.DistinctRawPairs = len(doc.Pairs)
	return doc, nil
}

// addForeverFraddonsObjectGivers emits the additive quest.object_givers
// statements from the decoded qg rows, join-gated to held quest and object
// entities. Existing statements are never modified.
func addForeverFraddonsObjectGivers(b *builder, doc *foreverQGDecoded) (foreverQGAccounting, error) {
	acct := foreverQGAccounting{}
	if doc == nil {
		return acct, nil
	}
	heldQuests := heldEntityIDSet(b.stmts, "quest")
	heldObjects := heldEntityIDSet(b.stmts, "object")
	acct.RawQGRows = doc.TotalRows
	acct.RawCRefs = doc.RawCRefs
	acct.RawORefs = doc.RawORefs
	acct.MalformedORefs = doc.MalformedORefs
	acct.DistinctRawPairs = doc.DistinctRawPairs
	acct.DuplicateOPairs = doc.DuplicateOPairs

	byQuest := map[int64]map[int64]bool{}
	skippedQuestSet := map[int64]bool{}
	skippedObjectSet := map[int64]bool{}
	for _, p := range doc.Pairs {
		// Classify missing entity: a pair whose quest is missing counts only
		// under skipped_missing_quest (even when the object is also missing) so
		// distinct_raw_o_pairs = emitted + skipped_missing_quest +
		// skipped_missing_object closes arithmetically.
		if !heldQuests[p.QuestID] {
			acct.SkippedMissingQuest++
			if !skippedQuestSet[p.QuestID] {
				skippedQuestSet[p.QuestID] = true
				acct.SkippedMissingQuestIDs = append(acct.SkippedMissingQuestIDs, p.QuestID)
			}
			continue
		}
		if !heldObjects[p.ObjectID] {
			acct.SkippedMissingObject++
			if !skippedObjectSet[p.ObjectID] {
				skippedObjectSet[p.ObjectID] = true
				acct.SkippedMissingObjectIDs = append(acct.SkippedMissingObjectIDs, p.ObjectID)
			}
			continue
		}
		acct.EmittedObjectPairs++
		if byQuest[p.QuestID] == nil {
			byQuest[p.QuestID] = map[int64]bool{}
		}
		byQuest[p.QuestID][p.ObjectID] = true
	}

	questIDs := make([]int64, 0, len(byQuest))
	for qid := range byQuest {
		questIDs = append(questIDs, qid)
	}
	sort.Slice(questIDs, func(i, j int) bool { return questIDs[i] < questIDs[j] })
	distinctObjects := map[int64]bool{}
	for _, qid := range questIDs {
		ids := make([]int64, 0, len(byQuest[qid]))
		for oid := range byQuest[qid] {
			ids = append(ids, oid)
			distinctObjects[oid] = true
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		if len(ids) == 0 {
			acct.SkippedEmptyQuests++
			continue
		}
		val := foreverObjectGiverValue{
			ObjectIDs:    ids,
			Count:        len(ids),
			Derivation:   foreverQGDerivation,
			Attribution:  foreverFillsAttribution,
			Source:       foreverQGSource,
			TargetBuild:  foreverFillsTargetBuild,
			SliceBuild:   foreverFillsSliceBuild,
			SourceCommit: foreverFillsSourceCommit,
		}
		if err := b.addBaseLayer("quest", qid, "object_givers", val, foreverQGLayer, foreverQGSource); err != nil {
			return acct, err
		}
		acct.EmittedQuestStatements++
	}
	acct.DistinctQuests = acct.EmittedQuestStatements
	acct.DistinctObjects = len(distinctObjects)
	sort.Slice(acct.SkippedMissingQuestIDs, func(i, j int) bool { return acct.SkippedMissingQuestIDs[i] < acct.SkippedMissingQuestIDs[j] })
	sort.Slice(acct.SkippedMissingObjectIDs, func(i, j int) bool { return acct.SkippedMissingObjectIDs[i] < acct.SkippedMissingObjectIDs[j] })
	fmt.Fprintf(os.Stderr,
		"foreverfraddons quest.object_givers layer: raw_qg_rows=%d raw_o_refs=%d malformed_o_refs=%d distinct_raw_o_pairs=%d duplicate_o_pairs=%d emitted_object_pairs=%d skipped_missing_quest=%d skipped_missing_object=%d emitted_quest_statements=%d distinct_objects=%d (raw c refs ignored=%d)\n",
		acct.RawQGRows, acct.RawORefs, acct.MalformedORefs, acct.DistinctRawPairs, acct.DuplicateOPairs,
		acct.EmittedObjectPairs, acct.SkippedMissingQuest, acct.SkippedMissingObject,
		acct.EmittedQuestStatements, acct.DistinctObjects, acct.RawCRefs)
	return acct, nil
}
