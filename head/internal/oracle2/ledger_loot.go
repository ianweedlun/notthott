package oracle2

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Read-side PG Ledger (statement_assertions) loot/reward queries and pure
// merge helpers. These NEVER write canonical tables and never mutate caller
// maps/slices; every query has its own 3s timeout and callers fail open to
// canonical data on error.

const (
	LedgerForeverDBLayer         = "community:foreverdb"
	LedgerWhatItDropsLayer       = "annot:whatitdrops"
	LedgerDonDataRatesLayer      = "annot:dondata-quest-rates"
	LedgerForeverDBAttribution   = "ForeverDB loot & quest rewards (GPL-3.0; CC BY-SA 4.0 parts; Forever Drop Tables contributors, https://github.com/valcheffnet/DropTables)"
	LedgerWhatItDropsAttribution = "WhatItDrops (GPL-3.0; CC BY-SA 4.0 parts)"
	LedgerDonDataAttribution     = "dondata-quest-rates (GPL-3.0; CC BY-SA 4.0 parts)"
)

const ledgerQueryTimeout = 3 * time.Second

// LedgerDropRate is one item_source.drop_rate assertion from the Ledger.
// RateUnknown marks an assertion whose chance_per_10000 is NULL (or non-positive)
// in PG: unknown rates are real drop rows and are rendered as an honest unknown
// label, never "0%". Callers building LedgerDropRate values directly with
// ChancePer10000 <= 0 must set RateUnknown to include the row as rate-unknown.
type LedgerDropRate struct {
	ItemID         int64
	NPCID          int64
	ChancePer10000 int64
	RateUnknown    bool
	Layer          string
	OriginKey      string
	TargetBuild    string
}

// LedgerDropRateHasEntry reports whether a Ledger drop_rate edge is a valid
// non-negative (or unknown-rate) NPC item drop eligible for read-side merging.
func LedgerDropRateHasEntry(d LedgerDropRate) bool {
	if d.NPCID <= 0 || d.ItemID <= 0 || d.ChancePer10000 < 0 {
		return false
	}
	return d.ChancePer10000 > 0 || d.RateUnknown
}

// LedgerItemReward is one quest.item_reward assertion from the Ledger.
type LedgerItemReward struct {
	QuestID   string
	ItemID    int64
	Kind      string
	Count     int64
	Layer     string
	OriginKey string
}

// LedgerLayerAttribution returns the GPL/CC-BY-SA attribution string for a
// Ledger source layer ("" when the layer has no known attribution line).
func LedgerLayerAttribution(layer string) string {
	switch layer {
	case LedgerForeverDBLayer:
		return LedgerForeverDBAttribution
	case LedgerWhatItDropsLayer:
		return LedgerWhatItDropsAttribution
	case LedgerDonDataRatesLayer:
		return LedgerDonDataAttribution
	}
	return ""
}

func ledgerLayerRank(layer string) int {
	switch layer {
	case LedgerDonDataRatesLayer:
		return 0
	case LedgerWhatItDropsLayer:
		return 1
	case LedgerForeverDBLayer:
		return 2
	default:
		return 3
	}
}

type ledgerDropValue struct {
	NPCID          int64  `json:"npc_id"`
	ChancePer10000 *int64 `json:"chance_per_10000"`
}

// parseLedgerDropValue decodes one drop_rate value_json object. Unknown (JSON
// null, missing, or non-positive) chance maps to (0, true); positive measured
// rates map to (chance, false). ok is false for malformed JSON or invalid npc_id.
func parseLedgerDropValue(raw string) (npcID, chance int64, unknown, ok bool) {
	var v ledgerDropValue
	if err := json.Unmarshal([]byte(raw), &v); err != nil || v.NPCID <= 0 {
		return 0, 0, false, false
	}
	if v.ChancePer10000 == nil || *v.ChancePer10000 <= 0 {
		return v.NPCID, 0, true, true
	}
	return v.NPCID, *v.ChancePer10000, false, true
}

type ledgerRewardValue struct {
	ID    int64  `json:"id"`
	Kind  string `json:"kind"`
	Count int64  `json:"count"`
}

// QueryLedgerDropRatesForItem returns non-negative-rate and unknown-rate (NULL)
// Ledger drop_rate rows for one item id (indexed by idx_assertions_ent_prop).
func QueryLedgerDropRatesForItem(ctx context.Context, pool *pgxpool.Pool, itemID string) ([]LedgerDropRate, error) {
	itemID = strings.TrimSpace(itemID)
	if pool == nil || itemID == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, ledgerQueryTimeout)
	defer cancel()
	const q = `
SELECT entity_id, value_json, layer, origin_key, COALESCE(target_build, '')
  FROM public.statement_assertions
 WHERE kind = 'item_source' AND entity_id = $1 AND property = 'drop_rate' AND rank = 'preferred'
   AND (value_json->>'chance_per_10000' IS NULL OR (value_json->>'chance_per_10000')::int >= 0)
 ORDER BY origin_key, assertion_id
 LIMIT 2000`
	rows, err := pool.Query(ctx, q, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LedgerDropRate
	for rows.Next() {
		var eid, raw, layer, originKey, build string
		if err := rows.Scan(&eid, &raw, &layer, &originKey, &build); err != nil {
			return nil, err
		}
		iid, err := strconv.ParseInt(eid, 10, 64)
		if err != nil || iid <= 0 {
			continue
		}
		npcID, chance, unknown, ok := parseLedgerDropValue(raw)
		if !ok {
			continue
		}
		out = append(out, LedgerDropRate{ItemID: iid, NPCID: npcID, ChancePer10000: chance, RateUnknown: unknown, Layer: layer, OriginKey: originKey, TargetBuild: build})
	}
	return out, rows.Err()
}

// QueryLedgerDropRatesForNPCs returns non-negative-rate and unknown-rate (NULL)
// Ledger drop_rate rows for a batch of NPC ids. The WHERE predicate matches
// partial index idx_sa_drop_rate_npc (verified via EXPLAIN ANALYZE).
func QueryLedgerDropRatesForNPCs(ctx context.Context, pool *pgxpool.Pool, npcIDs []int64) ([]LedgerDropRate, error) {
	if pool == nil || len(npcIDs) == 0 {
		return nil, nil
	}
	ids := make([]int32, 0, len(npcIDs))
	seen := map[int64]bool{}
	for _, id := range npcIDs {
		if id <= 0 || id > 2147483647 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, int32(id))
	}
	if len(ids) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, ledgerQueryTimeout)
	defer cancel()
	const q = `
SELECT entity_id, value_json, layer, origin_key, COALESCE(target_build, '')
  FROM public.statement_assertions
 WHERE kind = 'item_source' AND property = 'drop_rate' AND (value_json->>'npc_id')::int = ANY($1::int[]) AND rank = 'preferred'
   AND (value_json->>'chance_per_10000' IS NULL OR (value_json->>'chance_per_10000')::int >= 0)
 ORDER BY entity_id, origin_key, assertion_id
 LIMIT 20000`
	rows, err := pool.Query(ctx, q, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LedgerDropRate
	for rows.Next() {
		var eid, raw, layer, originKey, build string
		if err := rows.Scan(&eid, &raw, &layer, &originKey, &build); err != nil {
			return nil, err
		}
		iid, err := strconv.ParseInt(eid, 10, 64)
		if err != nil || iid <= 0 {
			continue
		}
		npcID, chance, unknown, ok := parseLedgerDropValue(raw)
		if !ok {
			continue
		}
		out = append(out, LedgerDropRate{ItemID: iid, NPCID: npcID, ChancePer10000: chance, RateUnknown: unknown, Layer: layer, OriginKey: originKey, TargetBuild: build})
	}
	return out, rows.Err()
}

// QueryLedgerItemRewardsForItem returns quest item_reward Ledger rows rewarding
// the given item id via partial index idx_sa_item_reward_item_id.
func QueryLedgerItemRewardsForItem(ctx context.Context, pool *pgxpool.Pool, itemID string) ([]LedgerItemReward, error) {
	itemID = strings.TrimSpace(itemID)
	if pool == nil || itemID == "" {
		return nil, nil
	}
	if v, err := strconv.ParseInt(itemID, 10, 64); err != nil || v <= 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, ledgerQueryTimeout)
	defer cancel()
	const q = `
SELECT entity_id, value_json, layer, origin_key
  FROM public.statement_assertions
 WHERE kind = 'quest' AND property = 'item_reward' AND value_json->>'id' = $1 AND rank = 'preferred'
 ORDER BY entity_id, origin_key, assertion_id
 LIMIT 1000`
	rows, err := pool.Query(ctx, q, itemID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanLedgerItemRewards(rows, itemID)
}

type ledgerRowScanner interface {
	Next() bool
	Scan(dest ...any) error
	Err() error
	Close()
}

func scanLedgerItemRewards(rows ledgerRowScanner, wantItemID string) ([]LedgerItemReward, error) {
	defer rows.Close()
	var out []LedgerItemReward
	for rows.Next() {
		var qid, raw, layer, originKey string
		if err := rows.Scan(&qid, &raw, &layer, &originKey); err != nil {
			return nil, err
		}
		var v ledgerRewardValue
		if err := json.Unmarshal([]byte(raw), &v); err != nil || v.ID <= 0 {
			continue
		}
		if wantItemID != "" && strconv.FormatInt(v.ID, 10) != wantItemID {
			continue
		}
		kind := v.Kind
		if kind != "choice" {
			kind = "item"
		}
		count := v.Count
		if count <= 0 {
			count = 1
		}
		out = append(out, LedgerItemReward{QuestID: qid, ItemID: v.ID, Kind: kind, Count: count, Layer: layer, OriginKey: originKey})
	}
	return out, rows.Err()
}

// QueryLedgerQuestRewards returns Ledger item_reward rows and positive money
// (copper) for one quest id via idx_assertions_ent_prop.
func QueryLedgerQuestRewards(ctx context.Context, pool *pgxpool.Pool, questID string) (rewards []LedgerItemReward, moneyCopper *int64, err error) {
	questID = strings.TrimSpace(questID)
	if pool == nil || questID == "" {
		return nil, nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, ledgerQueryTimeout)
	defer cancel()
	const q = `
SELECT entity_id, property, value_json, layer, origin_key
  FROM public.statement_assertions
 WHERE kind = 'quest' AND entity_id = $1 AND property IN ('item_reward', 'money') AND rank = 'preferred'
 ORDER BY origin_key, assertion_id
 LIMIT 200`
	rows, err := pool.Query(ctx, q, questID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var money *int64
	for rows.Next() {
		var qid, prop, raw, layer, originKey string
		if err := rows.Scan(&qid, &prop, &raw, &layer, &originKey); err != nil {
			return nil, nil, err
		}
		switch prop {
		case "item_reward":
			var v ledgerRewardValue
			if jerr := json.Unmarshal([]byte(raw), &v); jerr != nil || v.ID <= 0 {
				continue
			}
			kind := v.Kind
			if kind != "choice" {
				kind = "item"
			}
			count := v.Count
			if count <= 0 {
				count = 1
			}
			rewards = append(rewards, LedgerItemReward{QuestID: qid, ItemID: v.ID, Kind: kind, Count: count, Layer: layer, OriginKey: originKey})
		case "money":
			s, ok := DecodeJSONString(strings.TrimSpace(raw))
			if !ok {
				continue
			}
			if m, perr := strconv.ParseInt(strings.TrimSpace(s), 10, 64); perr == nil && m > 0 && money == nil {
				mv := m
				money = &mv
			}
		}
	}
	return rewards, money, rows.Err()
}

// DedupeLedgerDropRates collapses Ledger drop_rate rows to one per (NPCID, ItemID).
// A known positive measured chance never loses to an unknown rate; otherwise
// deterministic layer precedence wins, then higher chance, then origin_key.
func DedupeLedgerDropRates(drops []LedgerDropRate) []LedgerDropRate {
	type key struct{ npcID, itemID int64 }
	best := map[key]LedgerDropRate{}
	keys := make([]key, 0, len(drops))
	for _, d := range drops {
		if !LedgerDropRateHasEntry(d) {
			continue
		}
		k := key{d.NPCID, d.ItemID}
		cur, ok := best[k]
		if !ok {
			keys = append(keys, k)
			best[k] = d
			continue
		}
		better := false
		dPos, cPos := d.ChancePer10000 > 0, cur.ChancePer10000 > 0
		switch {
		case dPos != cPos:
			better = dPos
		case ledgerLayerRank(d.Layer) != ledgerLayerRank(cur.Layer):
			better = ledgerLayerRank(d.Layer) < ledgerLayerRank(cur.Layer)
		case d.ChancePer10000 != cur.ChancePer10000:
			better = d.ChancePer10000 > cur.ChancePer10000
		default:
			better = d.OriginKey < cur.OriginKey
		}
		if better {
			best[k] = d
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].npcID != keys[j].npcID {
			return keys[i].npcID < keys[j].npcID
		}
		return keys[i].itemID < keys[j].itemID
	})
	out := make([]LedgerDropRate, 0, len(keys))
	for _, k := range keys {
		out = append(out, best[k])
	}
	return out
}

// QueryNPCLootForNPCMerged returns the canonical NPC loot union merged with
// Ledger drop_rate rows (fail-open to canonical on any Ledger read error).
func QueryNPCLootForNPCMerged(ctx context.Context, pool *pgxpool.Pool, npcID int64) (*NPCLootForNPC, error) {
	base, err := QueryNPCLootForNPC(ctx, pool, npcID)
	if err != nil || base == nil || pool == nil || npcID <= 0 {
		return base, err
	}
	drops, lerr := QueryLedgerDropRatesForNPCs(ctx, pool, []int64{npcID})
	if lerr != nil || len(drops) == 0 {
		return base, nil
	}
	merged := MergeNPCLootWithLedgerDrops(base, drops, nil)
	ids := make([]int64, 0, len(merged.Rows))
	for _, r := range merged.Rows {
		if r.ItemID > 0 {
			ids = append(ids, r.ItemID)
		}
	}
	if names, nerr := heldItemNames(ctx, pool, ids); nerr == nil {
		for i := range merged.Rows {
			if n := strings.TrimSpace(names[merged.Rows[i].ItemID]); n != "" {
				merged.Rows[i].Name = n
			}
		}
	}
	return merged, nil
}

// MergeNPCLootWithLedgerDrops merges Ledger drop_rate rows into a copy of the
// canonical NPC loot union. Existing canonical rows and rates are preserved
// (only missing/unknown rates are filled from Ledger); new item ids are added
// with InDroppedBy=true and measured RateText. Inputs are never mutated.
func MergeNPCLootWithLedgerDrops(base *NPCLootForNPC, drops []LedgerDropRate, itemNames map[int64]string) *NPCLootForNPC {
	if base == nil {
		res := NPCLootForNPC{}
		base = &res
	}
	out := *base
	out.Rows = append([]NPCLootRow(nil), base.Rows...)
	out.ExtraLayers = append([]string(nil), base.ExtraLayers...)

	// Scope drops to this NPC (when NPCID is known) and dedup per item id.
	scoped := make([]LedgerDropRate, 0, len(drops))
	for _, d := range drops {
		if base.NPCID > 0 && d.NPCID != base.NPCID {
			continue
		}
		scoped = append(scoped, d)
	}
	dedup := DedupeLedgerDropRates(scoped)
	if len(dedup) == 0 {
		return &out
	}

	idxByItem := map[int64]int{}
	for i := range out.Rows {
		idxByItem[out.Rows[i].ItemID] = i
	}
	layerSet := map[string]bool{}
	for _, l := range out.ExtraLayers {
		layerSet[l] = true
	}
	for _, d := range dedup {
		hasMeasured := d.ChancePer10000 > 0 && !d.RateUnknown
		cv := d.ChancePer10000
		if i, ok := idxByItem[d.ItemID]; ok {
			r := &out.Rows[i]
			if hasMeasured {
				if r.ChancePer10000 == nil || *r.ChancePer10000 <= 0 || !r.InDroppedBy {
					r.InDroppedBy = true
					c := cv
					r.ChancePer10000 = &c
					r.RateText = DropChanceText(c)
					if strings.TrimSpace(d.Layer) != "" {
						r.Layer = d.Layer
					}
					if strings.TrimSpace(d.TargetBuild) != "" {
						r.Build = d.TargetBuild
					}
					r.Source = d.OriginKey
				}
			} else if r.ChancePer10000 == nil || *r.ChancePer10000 <= 0 {
				// Unknown Ledger rate: real drop row, rate unknown, never "0%".
				// Never displaces an already-known measured canonical rate above.
				r.InDroppedBy = true
				r.ChancePer10000 = nil
				r.RateText = DropChanceText(0)
				if !r.Designed && strings.TrimSpace(d.Layer) != "" {
					r.Layer = d.Layer
					r.Build = d.TargetBuild
					r.Source = d.OriginKey
				}
			} else {
				r.InDroppedBy = true
			}
		} else {
			name := strings.TrimSpace(itemNames[d.ItemID])
			if name == "" {
				name = "Item " + strconv.FormatInt(d.ItemID, 10)
			}
			var cptr *int64
			if hasMeasured {
				c := cv
				cptr = &c
			}
			out.Rows = append(out.Rows, NPCLootRow{
				ItemID:         d.ItemID,
				Name:           name,
				InDroppedBy:    true,
				ChancePer10000: cptr,
				RateText:       DropChanceText(cv), // cv<=0 -> "rate unknown", never "0%"
				Layer:          d.Layer,
				Build:          d.TargetBuild,
				Source:         d.OriginKey,
			})
			idxByItem[d.ItemID] = len(out.Rows) - 1
		}
		if strings.TrimSpace(d.Layer) != "" && !layerSet[d.Layer] {
			layerSet[d.Layer] = true
			out.ExtraLayers = append(out.ExtraLayers, d.Layer)
		}
	}

	// Apply resolved names where available (never bare #id when a name exists).
	for i := range out.Rows {
		if name := strings.TrimSpace(itemNames[out.Rows[i].ItemID]); name != "" {
			out.Rows[i].Name = name
		}
		if out.Rows[i].Name == "" {
			out.Rows[i].Name = "Item " + strconv.FormatInt(out.Rows[i].ItemID, 10)
		}
	}

	sort.Slice(out.Rows, func(i, j int) bool { return out.Rows[i].ItemID < out.Rows[j].ItemID })
	sort.Strings(out.ExtraLayers)
	out.LedgerMerged = true
	out.DroppedByTotal, out.DesignedTotal, out.DesignedOnlyTotal, out.BothTotal = 0, 0, 0, 0
	for _, r := range out.Rows {
		if r.InDroppedBy {
			out.DroppedByTotal++
		}
		if r.Designed {
			out.DesignedTotal++
		}
		if r.InDroppedBy && r.Designed {
			out.BothTotal++
		}
		if r.Designed && !r.InDroppedBy {
			out.DesignedOnlyTotal++
		}
	}
	return &out
}

// MergeLedgerQuestRewardsByProp returns a shallow copy of byProp with missing
// Ledger item_reward entries merged into item_rewards (canonical items win on
// item id so an item never appears in both Received and Choices) and Ledger
// positive money added when canonical money is absent. byProp and its FieldRow
// values are never mutated.
func MergeLedgerQuestRewardsByProp(byProp map[string]FieldRow, rewards []LedgerItemReward, moneyCopper *int64) map[string]FieldRow {
	out := make(map[string]FieldRow, len(byProp)+2)
	for k, v := range byProp {
		out[k] = v
	}

	type rawReward struct {
		ID    int64  `json:"id"`
		Kind  string `json:"kind"`
		Count int64  `json:"count"`
	}
	mergedItems := make([]rawReward, 0)
	seenID := map[int64]bool{}
	var baseRow FieldRow
	if r, ok := byProp["item_rewards"]; ok {
		baseRow = r
		var rawArr []json.RawMessage
		rawStr := strings.TrimSpace(r.ValueJSON)
		if s, okStr := DecodeJSONString(rawStr); okStr && strings.HasPrefix(strings.TrimSpace(s), "[") {
			rawStr = strings.TrimSpace(s)
		}
		if err := json.Unmarshal([]byte(rawStr), &rawArr); err == nil {
			for _, el := range rawArr {
				var rr rawReward
				if err := json.Unmarshal(el, &rr); err != nil || rr.ID <= 0 {
					continue
				}
				if rr.Count <= 0 {
					rr.Count = 1
				}
				mergedItems = append(mergedItems, rr)
				seenID[rr.ID] = true
			}
		}
	}

	// Sort a copy of Ledger rewards by item id for deterministic append order;
	// dedup Ledger duplicates by item id (first after sort, or highest count? keep
	// first deterministically after sorting by item id, kind, count desc).
	led := make([]LedgerItemReward, 0, len(rewards))
	for _, r := range rewards {
		if r.ItemID > 0 {
			led = append(led, r)
		}
	}
	sort.Slice(led, func(i, j int) bool {
		if led[i].ItemID != led[j].ItemID {
			return led[i].ItemID < led[j].ItemID
		}
		if led[i].Kind != led[j].Kind {
			return led[i].Kind < led[j].Kind
		}
		return led[i].Count > led[j].Count
	})
	added := 0
	for _, r := range led {
		if seenID[r.ItemID] {
			continue
		}
		seenID[r.ItemID] = true
		kind := r.Kind
		if kind != "choice" {
			kind = "item"
		}
		count := r.Count
		if count <= 0 {
			count = 1
		}
		mergedItems = append(mergedItems, rawReward{ID: r.ItemID, Kind: kind, Count: count})
		added++
	}
	if added > 0 {
		if b, err := json.Marshal(mergedItems); err == nil {
			baseRow.Kind = "quest"
			baseRow.Property = "item_rewards"
			baseRow.ValueJSON = string(b)
			if added > 0 {
				baseRow.Layer = LedgerForeverDBLayer
			}
			out["item_rewards"] = baseRow
		}
	}

	if _, ok := out["money"]; !ok && moneyCopper != nil && *moneyCopper > 0 {
		out["money"] = FieldRow{
			Property:  "money",
			ValueJSON: strconv.FormatInt(*moneyCopper, 10),
			Layer:     LedgerForeverDBLayer,
		}
	}
	return out
}
