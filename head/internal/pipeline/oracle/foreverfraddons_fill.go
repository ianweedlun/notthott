package oracle

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline/foreverdb"
)

// Wave-2 foreverfraddons fill layer (additive-only, no rules_version bump).
//
// Source: the same sha256-pinned foreverfraddons/forever-db slice sqlite
// (commit 4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381, slice_build 2026-12-29,
// target_client_build 1.60.1.71542) already opened for the v1.6.1 trainer
// layer. Three additive properties only:
//
//   - `vend`: item id -> vendor NPC id array. Emits ONE `item_source`
//     statement per item with property `sold_by`, join-gated to held `item`
//     and `npc` entities. Empty arrays emit nothing. Never touches existing
//     `item_source` designed/recorded/recorded_base_sources/chance rows and
//     never overrides client `ItemSparse.BuyPrice`.
//   - `start`: item id -> quest id scalar. Emits ONE `quest` statement per
//     quest with property `starter_items` (sorted item links, mirroring the
//     `givers` typed-link envelope), join-gated to held `item` and `quest`
//     entities. Never folded into `quest.givers` / `giver_npcs`.
//   - `drop`: NPC id -> flat array of alternating item id and chance
//     (per-10,000 integer; 0 = known drop, rate unknown). Emits ONE
//     `item_source` statement per held item with property `dropped_by`
//     (entries `{npc_id, chance_per_10000}` sorted by npc_id), join-gated to
//     held `item` and `npc` entities. Never touches existing `item_source`
//     properties.
const (
	foreverFillsLayer        = trainerExactLayer
	foreverFillsTargetBuild  = trainerExactBuild
	foreverFillsSliceBuild   = trainerExactSliceBuild
	foreverFillsSourceCommit = trainerExactSourceCommit
	foreverVendSource        = trainerExactProvenanceTemplate + " / vend"
	foreverStartSource       = trainerExactProvenanceTemplate + " / start"
	foreverDropSource        = trainerExactProvenanceTemplate + " / drop"
)

// foreverSoldByValue is the item_source.sold_by value_json envelope.
type foreverSoldByValue struct {
	NPCIDs       []int64 `json:"npc_ids"`
	Count        int     `json:"count"`
	Attribution  string  `json:"attribution"`
	Source       string  `json:"source"`
	TargetBuild  string  `json:"target_build"`
	SliceBuild   string  `json:"slice_build"`
	SourceCommit string  `json:"source_commit"`
}

// foreverStarterLink mirrors the quest.givers typed-link envelope.
type foreverStarterLink struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
}

// foreverDropValueEntry is one NPC drop source in the item_source.dropped_by
// value_json envelope. ChancePer10000 is the raw per-10,000 integer from the
// slice; 0 means known drop with unknown/unmeasured rate (never displayed 0%).
type foreverDropValueEntry struct {
	NPCID          int64 `json:"npc_id"`
	ChancePer10000 int64 `json:"chance_per_10000"`
}

// foreverDroppedByValue is the item_source.dropped_by value_json envelope.
type foreverDroppedByValue struct {
	NPCs         []foreverDropValueEntry `json:"npcs"`
	Count        int                     `json:"count"`
	Attribution  string                  `json:"attribution"`
	Source       string                  `json:"source"`
	TargetBuild  string                  `json:"target_build"`
	SliceBuild   string                  `json:"slice_build"`
	SourceCommit string                  `json:"source_commit"`
}

// foreverDropPair is one decoded (npc, item, chance) triple from tbl='drop'.
type foreverDropPair struct {
	NPCID          int64
	ItemID         int64
	ChancePer10000 int64
}

// foreverDropDecoded is the decoded `drop` table.
type foreverDropDecoded struct {
	TotalRows         int
	SkippedBadKey     int
	SkippedBadValue   int
	SkippedOddLenRows int
	RawPairCount      int
	BadPairs          int
	DuplicatePairs    int
	Pairs             []foreverDropPair
}

// foreverVendDecoded is the decoded `vend` table.
type foreverVendDecoded struct {
	TotalRows     int
	EmptyRows     int
	EmptyItems    map[int64]bool
	Items         map[int64][]int64 // item -> sorted unique NPC ids (non-empty rows only)
	PairCount     int               // raw (item, npc) pairs on non-empty rows
	SkippedBadKey int
	SkippedBadVal int
}

// foreverStartPair is one decoded `start` row (item id -> quest id).
type foreverStartPair struct {
	ItemID  int64
	QuestID int64
}

// foreverFillsDoc is the decoded `vend` + `start` + `drop` content of the
// pinned slice.
type foreverFillsDoc struct {
	Vend                  foreverVendDecoded
	StartRows             []foreverStartPair
	StartTotalRows        int
	StartBadItemKey       int
	StartBadQuestValue    int
	Drop                  foreverDropDecoded
	Attribution           string
	TargetBuild           string
	SliceBuild            string
	SourceCommit          string
	ManifestDataHash      string
	PinnedCommit          string
	SourceRepository      string
	VendSourceProvenance  string
	StartSourceProvenance string
	DropSourceProvenance  string
}

// foreverFillAccounting carries the join-gate reconciliation counts for the
// build log and tests.
type foreverFillAccounting struct {
	VendTotal                    int `json:"vend_total"`
	VendEmpty                    int `json:"vend_empty"`
	SoldByEmittedItems           int `json:"sold_by_emitted_items"`
	SoldBySkippedUnknownItem     int `json:"sold_by_skipped_unknown_item"`
	SoldBySkippedUnknownNPCIDs   int `json:"skipped_unknown_npc_ids"`
	SoldBySkippedUnknownNPCPairs int `json:"skipped_unknown_npc_pairs"`
	SoldBySkippedNoValidNPC      int `json:"sold_by_skipped_no_valid_npc"`
	SoldByHeldNPCPairs           int `json:"sold_by_held_npc_pairs"`
	StartTotal                   int `json:"start_total"`
	StartUnknownItem             int `json:"start_unknown_item"`
	StartUnknownQuest            int `json:"start_unknown_quest"`
	StartValidPairs              int `json:"start_valid_pairs"`
	StarterItemsQuestsEmitted    int `json:"starter_items_quests_emitted"`
	StarterItemsEmittedItems     int `json:"starter_items_emitted_items"`
	DropTotalRows                int `json:"drop_total_rows"`
	DropSkippedBadKey            int `json:"drop_skipped_bad_key"`
	DropSkippedBadValue          int `json:"drop_skipped_bad_value"`
	DropSkippedOddLenRows        int `json:"drop_skipped_odd_len_rows"`
	DropRawPairs                 int `json:"drop_raw_pairs"`
	DropBadPairs                 int `json:"drop_bad_pairs"`
	DropDuplicatePairs           int `json:"drop_duplicate_pairs"`
	DroppedByEmittedItems        int `json:"dropped_by_items"`
	DroppedByEmittedPairs        int `json:"dropped_by_pairs"`
	ChanceZeroPairs              int `json:"chance_zero_pairs"`
	ChancePositivePairs          int `json:"chance_positive_pairs"`
	DroppedBySkippedUnknownItems int `json:"dropped_by_skipped_unknown_item_pairs"`
	DroppedBySkippedUnknownNPCs  int `json:"dropped_by_skipped_unknown_npc_pairs"`
	DroppedByUnknownItemIDs      int `json:"dropped_by_skipped_unknown_item_ids"`
	DroppedByUnknownNPCIDs       int `json:"dropped_by_skipped_unknown_npc_ids"`
	DroppedByContributingNPCs    int `json:"dropped_by_contributing_npcs"`
}

func decodeForeverJSONInt64(raw json.RawMessage) (int64, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return 0, false
	}
	var n int64
	if err := json.Unmarshal([]byte(trimmed), &n); err == nil {
		return n, true
	}
	var f float64
	if err := json.Unmarshal([]byte(trimmed), &f); err == nil {
		if f == math.Trunc(f) {
			return int64(f), true
		}
	}
	var s string
	if err := json.Unmarshal([]byte(trimmed), &s); err == nil {
		if v, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
			return v, true
		}
	}
	return 0, false
}

// decodeForeverFraddonsFills reads tbl='vend' and tbl='start' from the already
// verified sqlite handle. Malformed rows are counted and skipped, never guessed.
func decodeForeverFraddonsFills(db *sql.DB) (*foreverFillsDoc, error) {
	if db == nil {
		return nil, fmt.Errorf("foreverfraddons fill: nil db handle")
	}
	doc := &foreverFillsDoc{
		Vend: foreverVendDecoded{
			EmptyItems: map[int64]bool{},
			Items:      map[int64][]int64{},
		},
		Attribution:           foreverdb.SourceAttribution,
		TargetBuild:           foreverFillsTargetBuild,
		SliceBuild:            foreverFillsSliceBuild,
		SourceCommit:          foreverFillsSourceCommit,
		SourceRepository:      foreverdb.SourceRepository,
		ManifestDataHash:      trainerExactManifestDataHash,
		PinnedCommit:          trainerExactSourceCommit,
		VendSourceProvenance:  foreverVendSource,
		StartSourceProvenance: foreverStartSource,
		DropSourceProvenance:  foreverDropSource,
	}

	vrows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl = 'vend' ORDER BY CAST(entity_key AS INTEGER), entity_key`)
	if err != nil {
		return nil, fmt.Errorf("query foreverfraddons vend: %w", err)
	}
	for vrows.Next() {
		var key, raw string
		if err := vrows.Scan(&key, &raw); err != nil {
			vrows.Close()
			return nil, err
		}
		itemID, perr := strconv.ParseInt(strings.TrimSpace(key), 10, 64)
		if perr != nil || itemID <= 0 {
			doc.Vend.TotalRows++
			doc.Vend.SkippedBadKey++
			continue
		}
		doc.Vend.TotalRows++
		var elems []json.RawMessage
		if err := json.Unmarshal([]byte(raw), &elems); err != nil {
			doc.Vend.SkippedBadVal++
			continue
		}
		if len(elems) == 0 {
			doc.Vend.EmptyRows++
			doc.Vend.EmptyItems[itemID] = true
			continue
		}
		doc.Vend.PairCount += len(elems)
		seen := map[int64]bool{}
		var npcIDs []int64
		for _, el := range elems {
			nid, ok := decodeForeverJSONInt64(el)
			if !ok || nid <= 0 {
				doc.Vend.SkippedBadVal++
				continue
			}
			if seen[nid] {
				continue
			}
			seen[nid] = true
			npcIDs = append(npcIDs, nid)
		}
		if len(npcIDs) == 0 {
			doc.Vend.EmptyRows++
			doc.Vend.EmptyItems[itemID] = true
			continue
		}
		sort.Slice(npcIDs, func(i, j int) bool { return npcIDs[i] < npcIDs[j] })
		doc.Vend.Items[itemID] = npcIDs
	}
	if err := vrows.Err(); err != nil {
		vrows.Close()
		return nil, err
	}
	vrows.Close()

	srows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl = 'start' ORDER BY CAST(entity_key AS INTEGER), entity_key`)
	if err != nil {
		return nil, fmt.Errorf("query foreverfraddons start: %w", err)
	}
	for srows.Next() {
		var key, raw string
		if err := srows.Scan(&key, &raw); err != nil {
			srows.Close()
			return nil, err
		}
		doc.StartTotalRows++
		itemID, perr := strconv.ParseInt(strings.TrimSpace(key), 10, 64)
		if perr != nil || itemID <= 0 {
			doc.StartBadItemKey++
			continue
		}
		questID, ok := decodeForeverJSONInt64(json.RawMessage(strings.TrimSpace(raw)))
		if !ok || questID <= 0 {
			doc.StartBadQuestValue++
			continue
		}
		doc.StartRows = append(doc.StartRows, foreverStartPair{ItemID: itemID, QuestID: questID})
	}
	if err := srows.Err(); err != nil {
		srows.Close()
		return nil, err
	}
	srows.Close()
	sort.Slice(doc.StartRows, func(i, j int) bool {
		if doc.StartRows[i].ItemID != doc.StartRows[j].ItemID {
			return doc.StartRows[i].ItemID < doc.StartRows[j].ItemID
		}
		return doc.StartRows[i].QuestID < doc.StartRows[j].QuestID
	})

	// `drop`: NPC id -> flat alternating [item, chance, item, chance, ...].
	// Malformed keys/values, odd-length arrays and invalid pairs are counted and
	// skipped, never guessed. Duplicate (npc, item) pairs keep the first row.
	drows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl = 'drop' ORDER BY CAST(entity_key AS INTEGER), entity_key`)
	if err != nil {
		return nil, fmt.Errorf("query foreverfraddons drop: %w", err)
	}
	seenDropPairs := map[[2]int64]bool{}
	for drows.Next() {
		var key, raw string
		if err := drows.Scan(&key, &raw); err != nil {
			drows.Close()
			return nil, err
		}
		doc.Drop.TotalRows++
		npcID, perr := strconv.ParseInt(strings.TrimSpace(key), 10, 64)
		if perr != nil || npcID <= 0 {
			doc.Drop.SkippedBadKey++
			continue
		}
		var elems []json.RawMessage
		if err := json.Unmarshal([]byte(raw), &elems); err != nil {
			doc.Drop.SkippedBadValue++
			continue
		}
		if len(elems)%2 != 0 {
			doc.Drop.SkippedOddLenRows++
			continue
		}
		for i := 0; i < len(elems); i += 2 {
			itemID, okItem := decodeForeverJSONInt64(elems[i])
			chance, okChance := decodeForeverJSONInt64(elems[i+1])
			doc.Drop.RawPairCount++
			if !okItem || !okChance || itemID <= 0 || chance < 0 || chance > 10000 {
				doc.Drop.BadPairs++
				continue
			}
			pairKey := [2]int64{npcID, itemID}
			if seenDropPairs[pairKey] {
				doc.Drop.DuplicatePairs++
				continue
			}
			seenDropPairs[pairKey] = true
			doc.Drop.Pairs = append(doc.Drop.Pairs, foreverDropPair{
				NPCID:          npcID,
				ItemID:         itemID,
				ChancePer10000: chance,
			})
		}
	}
	if err := drows.Err(); err != nil {
		drows.Close()
		return nil, err
	}
	drows.Close()
	return doc, nil
}

// heldEntityIDSet collects the exact entity ids that will exist in the
// statement model for one kind, read from the already-synthesized statements.
func heldEntityIDSet(stmts []oracle2.StatementInput, kind string) map[int64]bool {
	out := map[int64]bool{}
	for _, st := range stmts {
		if st.Kind != kind {
			continue
		}
		if id, err := strconv.ParseInt(st.EntityID, 10, 64); err == nil && id > 0 {
			out[id] = true
		}
	}
	return out
}

// addForeverFraddonsFills emits the additive item_source.sold_by and
// quest.starter_items statements from the decoded slice, join-gated to held
// item/npc/quest entities. Existing statements are never modified.
func addForeverFraddonsFills(b *builder, doc *foreverFillsDoc) (foreverFillAccounting, error) {
	var acct foreverFillAccounting
	if doc == nil {
		return acct, nil
	}
	heldItems := heldEntityIDSet(b.stmts, "item")
	heldNPCs := heldEntityIDSet(b.stmts, "npc")
	heldQuests := heldEntityIDSet(b.stmts, "quest")

	acct.VendTotal = doc.Vend.TotalRows
	acct.VendEmpty = doc.Vend.EmptyRows

	// 1) item_source.sold_by (one statement per held item with >=1 held NPC).
	itemIDs := make([]int64, 0, len(doc.Vend.Items))
	for iid := range doc.Vend.Items {
		itemIDs = append(itemIDs, iid)
	}
	sort.Slice(itemIDs, func(i, j int) bool { return itemIDs[i] < itemIDs[j] })
	unknownNPCIDs := map[int64]bool{}
	for _, itemID := range itemIDs {
		npcIDs := doc.Vend.Items[itemID]
		if !heldItems[itemID] {
			acct.SoldBySkippedUnknownItem++
			continue
		}
		good := make([]int64, 0, len(npcIDs))
		for _, nid := range npcIDs {
			if heldNPCs[nid] {
				good = append(good, nid)
				continue
			}
			unknownNPCIDs[nid] = true
			acct.SoldBySkippedUnknownNPCPairs++
		}
		if len(good) == 0 {
			acct.SoldBySkippedNoValidNPC++
			continue
		}
		sort.Slice(good, func(i, j int) bool { return good[i] < good[j] })
		val := foreverSoldByValue{
			NPCIDs:       good,
			Count:        len(good),
			Attribution:  doc.Attribution,
			Source:       doc.VendSourceProvenance,
			TargetBuild:  doc.TargetBuild,
			SliceBuild:   doc.SliceBuild,
			SourceCommit: doc.SourceCommit,
		}
		if err := b.addBaseLayer("item_source", itemID, "sold_by", val, foreverFillsLayer, doc.VendSourceProvenance); err != nil {
			return acct, err
		}
		acct.SoldByEmittedItems++
		acct.SoldByHeldNPCPairs += len(good)
	}
	acct.SoldBySkippedUnknownNPCIDs = len(unknownNPCIDs)

	// 2) quest.starter_items (one statement per held quest, sorted item links).
	acct.StartTotal = doc.StartTotalRows
	questItems := map[int64]map[int64]bool{}
	for _, pair := range doc.StartRows {
		if !heldItems[pair.ItemID] {
			acct.StartUnknownItem++
			continue
		}
		if !heldQuests[pair.QuestID] {
			acct.StartUnknownQuest++
			continue
		}
		acct.StartValidPairs++
		if questItems[pair.QuestID] == nil {
			questItems[pair.QuestID] = map[int64]bool{}
		}
		questItems[pair.QuestID][pair.ItemID] = true
	}
	questIDs := make([]int64, 0, len(questItems))
	for qid := range questItems {
		questIDs = append(questIDs, qid)
	}
	sort.Slice(questIDs, func(i, j int) bool { return questIDs[i] < questIDs[j] })
	for _, qid := range questIDs {
		itemSet := questItems[qid]
		itemIDs := make([]int64, 0, len(itemSet))
		for iid := range itemSet {
			itemIDs = append(itemIDs, iid)
		}
		sort.Slice(itemIDs, func(i, j int) bool { return itemIDs[i] < itemIDs[j] })
		links := make([]foreverStarterLink, 0, len(itemIDs))
		for _, iid := range itemIDs {
			links = append(links, foreverStarterLink{ID: iid, Kind: "item"})
		}
		if err := b.addBaseLayer("quest", qid, "starter_items", links, foreverFillsLayer, doc.StartSourceProvenance); err != nil {
			return acct, err
		}
		acct.StarterItemsQuestsEmitted++
		acct.StarterItemsEmittedItems += len(itemIDs)
	}
	acct.StartUnknownQuest += doc.StartBadQuestValue
	acct.StartUnknownItem += doc.StartBadItemKey

	// 3) item_source.dropped_by (one statement per held item with >=1 held NPC).
	// Existing item_source properties (designed/recorded/recorded_base_sources/
	// chance/sold_by) are never modified.
	acct.DropTotalRows = doc.Drop.TotalRows
	acct.DropSkippedBadKey = doc.Drop.SkippedBadKey
	acct.DropSkippedBadValue = doc.Drop.SkippedBadValue
	acct.DropSkippedOddLenRows = doc.Drop.SkippedOddLenRows
	acct.DropRawPairs = doc.Drop.RawPairCount
	acct.DropBadPairs = doc.Drop.BadPairs
	acct.DropDuplicatePairs = doc.Drop.DuplicatePairs
	type dropByItem struct {
		entries []foreverDropValueEntry
		seenNPC map[int64]bool
	}
	perItem := map[int64]*dropByItem{}
	unknownDropItemIDs := map[int64]bool{}
	unknownDropNPCIDs := map[int64]bool{}
	contribNPCs := map[int64]bool{}
	for _, pair := range doc.Drop.Pairs {
		if !heldItems[pair.ItemID] {
			acct.DroppedBySkippedUnknownItems++
			unknownDropItemIDs[pair.ItemID] = true
			continue
		}
		if !heldNPCs[pair.NPCID] {
			acct.DroppedBySkippedUnknownNPCs++
			unknownDropNPCIDs[pair.NPCID] = true
			continue
		}
		acc := perItem[pair.ItemID]
		if acc == nil {
			acc = &dropByItem{seenNPC: map[int64]bool{}}
			perItem[pair.ItemID] = acc
		}
		if acc.seenNPC[pair.NPCID] {
			acct.DropDuplicatePairs++
			continue
		}
		acc.seenNPC[pair.NPCID] = true
		acc.entries = append(acc.entries, foreverDropValueEntry{
			NPCID:          pair.NPCID,
			ChancePer10000: pair.ChancePer10000,
		})
		acct.DroppedByEmittedPairs++
		contribNPCs[pair.NPCID] = true
		if pair.ChancePer10000 == 0 {
			acct.ChanceZeroPairs++
		} else {
			acct.ChancePositivePairs++
		}
	}
	dropItemIDs := make([]int64, 0, len(perItem))
	for iid := range perItem {
		dropItemIDs = append(dropItemIDs, iid)
	}
	sort.Slice(dropItemIDs, func(i, j int) bool { return dropItemIDs[i] < dropItemIDs[j] })
	for _, itemID := range dropItemIDs {
		entries := perItem[itemID].entries
		sort.Slice(entries, func(i, j int) bool { return entries[i].NPCID < entries[j].NPCID })
		val := foreverDroppedByValue{
			NPCs:         entries,
			Count:        len(entries),
			Attribution:  doc.Attribution,
			Source:       doc.DropSourceProvenance,
			TargetBuild:  doc.TargetBuild,
			SliceBuild:   doc.SliceBuild,
			SourceCommit: doc.SourceCommit,
		}
		if err := b.addBaseLayer("item_source", itemID, "dropped_by", val, foreverFillsLayer, doc.DropSourceProvenance); err != nil {
			return acct, err
		}
		acct.DroppedByEmittedItems++
	}
	acct.DroppedByUnknownItemIDs = len(unknownDropItemIDs)
	acct.DroppedByUnknownNPCIDs = len(unknownDropNPCIDs)
	acct.DroppedByContributingNPCs = len(contribNPCs)

	fmt.Fprintf(os.Stderr,
		"foreverfraddons fill layer: vend rows=%d (empty=%d) -> sold_by items=%d (skipped unknown item=%d, unknown npc ids=%d / %d pairs, no valid npc=%d, held npc pairs=%d); start rows=%d -> starter_items quests=%d (valid pairs=%d, skipped unknown item=%d, unknown quest=%d, emitted items=%d); drop rows=%d -> dropped_by items=%d (valid pairs=%d, chance zero=%d, positive=%d, skipped unknown item pairs=%d / %d ids, unknown npc pairs=%d / %d ids, contributing npcs=%d, bad rows=%d, bad pairs=%d, dup pairs=%d)\n",
		acct.VendTotal, acct.VendEmpty, acct.SoldByEmittedItems, acct.SoldBySkippedUnknownItem,
		acct.SoldBySkippedUnknownNPCIDs, acct.SoldBySkippedUnknownNPCPairs, acct.SoldBySkippedNoValidNPC,
		acct.SoldByHeldNPCPairs, acct.StartTotal, acct.StarterItemsQuestsEmitted, acct.StartValidPairs,
		acct.StartUnknownItem, acct.StartUnknownQuest, acct.StarterItemsEmittedItems,
		acct.DropTotalRows, acct.DroppedByEmittedItems, acct.DroppedByEmittedPairs,
		acct.ChanceZeroPairs, acct.ChancePositivePairs, acct.DroppedBySkippedUnknownItems,
		acct.DroppedByUnknownItemIDs, acct.DroppedBySkippedUnknownNPCs, acct.DroppedByUnknownNPCIDs,
		acct.DroppedByContributingNPCs, acct.DropBadPairs, acct.DropSkippedBadKey+acct.DropSkippedBadValue+acct.DropSkippedOddLenRows,
		acct.DropDuplicatePairs)
	return acct, nil
}
