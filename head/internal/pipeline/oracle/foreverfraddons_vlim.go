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

// Wave-2 foreverfraddons limited-stock vendor restock layer (additive-only, no
// rules_version bump).
//
// Source: the same sha256-pinned foreverfraddons/forever-db slice sqlite
// (commit 4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381, slice_build 2026-12-29,
// target_client_build 1.60.1.71542). Table `kv`, tbl='vlim' rows are keyed by
// the NPC ID (decimal string) and carry a JSON object mapping item_id string ->
// [max_count, restock_seconds], decoded from the server DB `npc_vendor`
// maxcount / incrtime columns.
//
// Emits ONE additive `npc` statement per held NPC entity with property
// `limited_stock`. max_count is the BASE STOCK CAPACITY and restock_seconds is
// the BASE RESTOCK INTERVAL FROM SERVER CONFIG — never live remaining stock,
// never a live countdown timer, never player-observed in Forever. Rows whose
// NPC is not a held npc entity are skipped and counted; item entries whose
// item_id is not a held item entity are filtered and counted. Existing
// statements are never modified.
const (
	foreverVlimSource      = trainerExactProvenanceTemplate + " / vlim"
	foreverVlimLayer       = foreverFillsLayer
	foreverVlimDerivation  = "server_npc_vendor"
	foreverVlimExactLength = 2
)

// foreverLimitedStockEntry is one (item_id, max_count, restock_seconds) entry
// in the npc.limited_stock value_json envelope. Index 0 of the raw slice is
// max_count ("how many the vendor has") and index 1 is restock_seconds
// ("seconds until one more comes back").
type foreverLimitedStockEntry struct {
	ItemID         int64 `json:"item_id"`
	MaxCount       int64 `json:"max_count"`
	RestockSeconds int64 `json:"restock_seconds"`
}

// foreverLimitedStockValue is the npc.limited_stock value_json envelope.
type foreverLimitedStockValue struct {
	Entries      []foreverLimitedStockEntry `json:"entries"`
	Count        int                        `json:"count"`
	Derivation   string                     `json:"derivation"`
	Attribution  string                     `json:"attribution"`
	Source       string                     `json:"source"`
	TargetBuild  string                     `json:"target_build"`
	SliceBuild   string                     `json:"slice_build"`
	SourceCommit string                     `json:"source_commit"`
}

// foreverLimitedStockRow is one decoded vlim row (entries sorted by item_id).
type foreverLimitedStockRow struct {
	NPCID   int64
	Entries []foreverLimitedStockEntry
}

// foreverVlimDecoded is the decoded `vlim` table.
type foreverVlimDecoded struct {
	TotalRows     int
	SkippedBadKey int
	SkippedBadVal int
	EmptyValues   int
	BadEntries    int
	Rows          []foreverLimitedStockRow
}

// foreverVlimAccounting carries the join-gate reconciliation counts for the
// build log and tests. On the pinned slice:
//
//	raw_vlim_npc_rows = emitted_npc_rows + skipped_unknown_npc_rows +
//	                    skipped_empty_entry_rows
//	limited_item_pairs = emitted_entries + skipped_unknown_item
type foreverVlimAccounting struct {
	RawVlimNPCRows       int           `json:"raw_vlim_npc_rows"`
	EmittedNPCRows       int           `json:"emitted_npc_rows"`
	SkippedUnknownNPC    int           `json:"skipped_unknown_npc_rows"`
	SkippedEmptyEntries  int           `json:"skipped_empty_entry_rows"`
	LimitedItemPairs     int           `json:"limited_item_pairs"`
	EmittedEntries       int           `json:"emitted_entries"`
	SkippedUnknownItem   int           `json:"skipped_unknown_item"`
	SkippedUnknownNPCIDs []int64       `json:"skipped_unknown_npc_ids,omitempty"`
	SkippedUnknownItems  []int64       `json:"skipped_unknown_item_ids,omitempty"`
	RestockTotals        map[int64]int `json:"restock_totals,omitempty"`
}

// decodeForeverFraddonsVlim reads tbl='vlim'. Malformed rows/entries are
// counted and skipped, never guessed.
func decodeForeverFraddonsVlim(db *sql.DB) (*foreverVlimDecoded, error) {
	if db == nil {
		return nil, fmt.Errorf("foreverfraddons vlim: nil db handle")
	}
	doc := &foreverVlimDecoded{}
	rows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl = 'vlim' ORDER BY CAST(entity_key AS INTEGER), entity_key`)
	if err != nil {
		return nil, fmt.Errorf("query foreverfraddons vlim: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, raw string
		if err := rows.Scan(&key, &raw); err != nil {
			return nil, err
		}
		doc.TotalRows++
		npcID, perr := strconv.ParseInt(strings.TrimSpace(key), 10, 64)
		if perr != nil || npcID <= 0 {
			doc.SkippedBadKey++
			continue
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || trimmed == "null" || trimmed == "{}" {
			doc.EmptyValues++
			continue
		}
		var val map[string][]int64
		if err := json.Unmarshal([]byte(trimmed), &val); err != nil {
			doc.SkippedBadVal++
			continue
		}
		if len(val) == 0 {
			doc.EmptyValues++
			continue
		}
		byItem := make(map[int64]foreverLimitedStockEntry, len(val))
		for itemKey, pair := range val {
			itemID, ierr := strconv.ParseInt(strings.TrimSpace(itemKey), 10, 64)
			if ierr != nil || itemID <= 0 {
				doc.BadEntries++
				continue
			}
			if len(pair) != foreverVlimExactLength || pair[0] < 0 || pair[1] < 0 {
				doc.BadEntries++
				continue
			}
			byItem[itemID] = foreverLimitedStockEntry{
				ItemID:         itemID,
				MaxCount:       pair[0],
				RestockSeconds: pair[1],
			}
		}
		if len(byItem) == 0 {
			doc.EmptyValues++
			continue
		}
		entries := make([]foreverLimitedStockEntry, 0, len(byItem))
		for _, e := range byItem {
			entries = append(entries, e)
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].ItemID < entries[j].ItemID })
		doc.Rows = append(doc.Rows, foreverLimitedStockRow{NPCID: npcID, Entries: entries})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(doc.Rows, func(i, j int) bool { return doc.Rows[i].NPCID < doc.Rows[j].NPCID })
	return doc, nil
}

// addForeverFraddonsVlim emits the additive npc.limited_stock statements from
// the decoded vlim rows, join-gated to held npc and item entities. Existing
// statements are never modified.
func addForeverFraddonsVlim(b *builder, doc *foreverVlimDecoded) (foreverVlimAccounting, error) {
	acct := foreverVlimAccounting{RestockTotals: map[int64]int{}}
	if doc == nil {
		return acct, nil
	}
	heldNPCs := heldEntityIDSet(b.stmts, "npc")
	heldItems := heldEntityIDSet(b.stmts, "item")
	acct.RawVlimNPCRows = doc.TotalRows
	skippedItemSet := map[int64]bool{}
	for _, row := range doc.Rows {
		if !heldNPCs[row.NPCID] {
			acct.SkippedUnknownNPC++
			acct.SkippedUnknownNPCIDs = append(acct.SkippedUnknownNPCIDs, row.NPCID)
			continue
		}
		kept := make([]foreverLimitedStockEntry, 0, len(row.Entries))
		for _, e := range row.Entries {
			acct.LimitedItemPairs++
			if !heldItems[e.ItemID] {
				acct.SkippedUnknownItem++
				if !skippedItemSet[e.ItemID] {
					skippedItemSet[e.ItemID] = true
					acct.SkippedUnknownItems = append(acct.SkippedUnknownItems, e.ItemID)
				}
				continue
			}
			kept = append(kept, e)
		}
		if len(kept) == 0 {
			acct.SkippedEmptyEntries++
			continue
		}
		sort.Slice(kept, func(i, j int) bool { return kept[i].ItemID < kept[j].ItemID })
		val := foreverLimitedStockValue{
			Entries:      kept,
			Count:        len(kept),
			Derivation:   foreverVlimDerivation,
			Attribution:  foreverFillsAttribution,
			Source:       foreverVlimSource,
			TargetBuild:  foreverFillsTargetBuild,
			SliceBuild:   foreverFillsSliceBuild,
			SourceCommit: foreverFillsSourceCommit,
		}
		if err := b.addBaseLayer("npc", row.NPCID, "limited_stock", val, foreverVlimLayer, foreverVlimSource); err != nil {
			return acct, err
		}
		acct.EmittedNPCRows++
		acct.EmittedEntries += len(kept)
		for _, e := range kept {
			acct.RestockTotals[e.RestockSeconds]++
		}
	}
	sort.Slice(acct.SkippedUnknownNPCIDs, func(i, j int) bool { return acct.SkippedUnknownNPCIDs[i] < acct.SkippedUnknownNPCIDs[j] })
	sort.Slice(acct.SkippedUnknownItems, func(i, j int) bool { return acct.SkippedUnknownItems[i] < acct.SkippedUnknownItems[j] })
	acct.RawVlimNPCRows = acct.EmittedNPCRows + acct.SkippedUnknownNPC + acct.SkippedEmptyEntries + doc.EmptyValues + doc.SkippedBadKey + doc.SkippedBadVal
	fmt.Fprintf(os.Stderr,
		"foreverfraddons npc.limited_stock layer: raw_vlim_npc_rows=%d emitted_npc_rows=%d skipped_unknown_npc_rows=%d skipped_empty_entry_rows=%d bad_key/value/entry=%d/%d/%d limited_item_pairs=%d emitted_entries=%d skipped_unknown_item=%d distinct_restock_intervals=%d\n",
		acct.RawVlimNPCRows, acct.EmittedNPCRows, acct.SkippedUnknownNPC, acct.SkippedEmptyEntries,
		doc.SkippedBadKey, doc.SkippedBadVal, doc.BadEntries,
		acct.LimitedItemPairs, acct.EmittedEntries, acct.SkippedUnknownItem, len(acct.RestockTotals))
	return acct, nil
}
