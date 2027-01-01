package oracle2

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Shared read-side dungeon loot builder used by BOTH the HTML dungeon page and
// the /api/v1 dungeon record fields so merged rows, sort order, and uncapped
// totals come from one implementation. Pure functions never mutate caller
// slices/maps; SQL helpers are read-only.

// DungeonItemSourceEntry is one normalized item_source element across array,
// single-object, and dropped_by {npcs:[...]} payload shapes.
type DungeonItemSourceEntry struct {
	Chance         *float64        `json:"chance"`
	ChancePer10000 *float64        `json:"chance_per_10000"`
	SourceID       json.RawMessage `json:"source_id"`
	NPCID          json.RawMessage `json:"npc_id"`
	SourceKind     string          `json:"source_kind"`
}

// SourceIDInt parses source_id (JSON number or numeric string) as int64.
func (e DungeonItemSourceEntry) SourceIDInt() (int64, bool) {
	raw := bytes.TrimSpace(e.SourceID)
	if len(raw) == 0 {
		return 0, false
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err == nil {
		return n, true
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		v, perr := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return v, perr == nil
	}
	return 0, false
}

// ParseDungeonItemSourceValue parses item_source statement values. A
// chance_per_10000 of 0 (or null) stays nil Chance so it never renders "0%".
func ParseDungeonItemSourceValue(valueJSON string) []DungeonItemSourceEntry {
	trimmed := strings.TrimSpace(valueJSON)
	if trimmed == "" {
		return nil
	}
	var raws []json.RawMessage
	npcsObject := false
	switch trimmed[0] {
	case '[':
		if err := json.Unmarshal([]byte(trimmed), &raws); err != nil {
			return nil
		}
	case '{':
		var wrapper struct {
			NPCs []json.RawMessage `json:"npcs"`
		}
		if err := json.Unmarshal([]byte(trimmed), &wrapper); err == nil && len(wrapper.NPCs) > 0 {
			raws = wrapper.NPCs
			npcsObject = true
		} else {
			raws = []json.RawMessage{json.RawMessage(trimmed)}
		}
	default:
		return nil
	}
	out := make([]DungeonItemSourceEntry, 0, len(raws))
	for _, r := range raws {
		var e DungeonItemSourceEntry
		if err := json.Unmarshal(r, &e); err != nil {
			continue
		}
		if len(bytes.TrimSpace(e.NPCID)) > 0 {
			if len(bytes.TrimSpace(e.SourceID)) == 0 {
				e.SourceID = e.NPCID
			}
			if e.SourceKind == "" {
				e.SourceKind = "npc"
			}
		}
		if npcsObject {
			e.SourceKind = "npc"
		}
		if e.Chance == nil && e.ChancePer10000 != nil && *e.ChancePer10000 > 0 {
			v := *e.ChancePer10000 / 100
			e.Chance = &v
		}
		out = append(out, e)
	}
	return out
}

// DungeonLootCandidate is one pre-dedup or deduped (item, boss) loot candidate.
type DungeonLootCandidate struct {
	ItemID      string
	ItemInt     int64
	NPCID       int64
	Chance      *float64
	Property    string
	Layer       string
	TargetBuild string
	AltBasis    string
}

// Basis returns the provenance basis/layer label (including displaced base
// provenance when a measured rate wins over a designed/recorded base row).
func (c DungeonLootCandidate) Basis() string {
	basis := c.Property
	if c.Layer != "" {
		basis += " · " + c.Layer
	}
	if c.AltBasis != "" {
		basis += " + " + c.AltBasis
	}
	return basis
}

// DungeonLootChanceText formats a loot chance cell without ever returning "0%".
func DungeonLootChanceText(c *float64) string {
	if c == nil || *c <= 0 {
		return "not recorded"
	}
	return strconv.FormatFloat(*c, 'f', -1, 64) + "%"
}

// DungeonLootItem is one rendered dungeon loot row shared by HTML and API VMs.
type DungeonLootItem struct {
	ItemID     string
	ItemInt    int64
	ItemName   string
	IconID     int64
	Quality    *int64
	BossNPCID  int64
	Chance     *float64
	ChanceText string
	Basis      string
	Property   string
	Layer      string
}

// DungeonLootCandidatePriority ranks competing sources for one (item, boss)
// pair; lower wins. Known measured dropped_by / Ledger drop_rate rates beat
// recorded/chance rates, which beat designed chances; unknown rates rank last.
func DungeonLootCandidatePriority(c DungeonLootCandidate) int {
	hasChance := c.Chance != nil && *c.Chance > 0
	switch c.Property {
	case "dropped_by":
		if hasChance {
			switch c.Layer {
			case "annot:dondata-quest-rates":
				return 0
			case "annot:whatitdrops":
				return 1
			case "annot:foreverfraddons":
				return 2
			default:
				return 3
			}
		}
		return 20
	case "recorded":
		if hasChance {
			return 10
		}
	case "chance":
		if hasChance {
			return 11
		}
	case "designed":
		if hasChance {
			return 12
		}
	case "drop_rate":
		if hasChance {
			switch c.Layer {
			case "annot:dondata-quest-rates":
				return 0
			case "annot:whatitdrops":
				return 1
			case "community:foreverdb":
				return 2
			default:
				return 3
			}
		}
	}
	if hasChance {
		return 13
	}
	return 30
}

func dedupeDungeonLootCandidates(in []DungeonLootCandidate) []DungeonLootCandidate {
	type pair struct {
		itemID string
		npcID  int64
	}
	best := map[pair]DungeonLootCandidate{}
	bestBase := map[pair]DungeonLootCandidate{}
	hasBase := map[pair]bool{}
	order := make([]pair, 0, len(in))
	for _, c := range in {
		p := pair{itemID: c.ItemID, npcID: c.NPCID}
		if c.Property != "dropped_by" {
			hasBase[p] = true
			if cur, ok := bestBase[p]; !ok || DungeonLootCandidatePriority(c) < DungeonLootCandidatePriority(cur) {
				bestBase[p] = c
			}
		}
		cur, ok := best[p]
		if !ok {
			best[p] = c
			order = append(order, p)
			continue
		}
		if DungeonLootCandidatePriority(c) < DungeonLootCandidatePriority(cur) {
			best[p] = c
		}
	}
	out := make([]DungeonLootCandidate, 0, len(order))
	for _, p := range order {
		if !hasBase[p] {
			continue // dropped_by-only override pairs never create rows on their own
		}
		c := best[p]
		if base, ok := bestBase[p]; ok && (c.Property != base.Property || c.Layer != base.Layer) {
			c.AltBasis = base.Basis()
		}
		out = append(out, c)
	}
	return out
}

// LedgerDropRateDungeonStatements converts Ledger drop_rate edges for matched
// bosses into item_source StatementRows (property "drop_rate") for one batched
// statement merge path. Unknown-rate edges carry JSON null chance (never 0%).
func LedgerDropRateDungeonStatements(drops []LedgerDropRate, bossIDs map[int64]bool) []StatementRow {
	dedup := DedupeLedgerDropRates(drops)
	out := make([]StatementRow, 0, len(dedup))
	for _, d := range dedup {
		if !LedgerDropRateHasEntry(d) {
			continue
		}
		if !bossIDs[d.NPCID] {
			continue
		}
		chanceJSON := "null"
		if d.ChancePer10000 > 0 {
			pct := float64(d.ChancePer10000) / 100.0
			chanceJSON = strconv.FormatFloat(pct, 'f', -1, 64)
		}
		payload := fmt.Sprintf(`[{"chance":%s,"source_id":%d,"source_kind":"npc"}]`, chanceJSON, d.NPCID)
		out = append(out, StatementRow{
			Kind:        "item_source",
			EntityID:    strconv.FormatInt(d.ItemID, 10),
			Property:    "drop_rate",
			Layer:       d.Layer,
			TargetBuild: d.TargetBuild,
			ValueJSON:   payload,
		})
	}
	return out
}

// CollectMergedDungeonLootCandidates merges canonical item_source statements
// and Ledger drop_rate edges for matched boss IDs, dedupes per (item, boss)
// pair, and returns the full UNCAPPED merged set (never mutates inputs).
func CollectMergedDungeonLootCandidates(stmts []StatementRow, drops []LedgerDropRate, bossIDs []int64) []DungeonLootCandidate {
	bossSet := make(map[int64]bool, len(bossIDs))
	for _, id := range bossIDs {
		if id > 0 {
			bossSet[id] = true
		}
	}
	lRows := LedgerDropRateDungeonStatements(drops, bossSet)
	combined := make([]StatementRow, 0, len(stmts)+len(lRows))
	combined = append(combined, stmts...)
	combined = append(combined, lRows...)

	var raw []DungeonLootCandidate
	for _, st := range combined {
		if st.Kind != "item_source" || st.EntityID == "" {
			continue
		}
		itemInt, err := strconv.ParseInt(st.EntityID, 10, 64)
		if err != nil || itemInt <= 0 {
			continue
		}
		for _, e := range ParseDungeonItemSourceValue(st.ValueJSON) {
			if e.SourceKind != "npc" {
				continue
			}
			sid, ok := e.SourceIDInt()
			if !ok || !bossSet[sid] {
				continue
			}
			raw = append(raw, DungeonLootCandidate{
				ItemID:      st.EntityID,
				ItemInt:     itemInt,
				NPCID:       sid,
				Chance:      e.Chance,
				Property:    st.Property,
				Layer:       st.Layer,
				TargetBuild: st.TargetBuild,
			})
		}
	}
	return dedupeDungeonLootCandidates(raw)
}

// DungeonLootCandidateItemIDs returns sorted unique item ID strings for a
// batched ItemMetaRows lookup over all uncapped candidates.
func DungeonLootCandidateItemIDs(cands []DungeonLootCandidate) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(cands))
	for _, c := range cands {
		if c.ItemID == "" || seen[c.ItemID] {
			continue
		}
		seen[c.ItemID] = true
		out = append(out, c.ItemID)
	}
	sort.Strings(out)
	return out
}

// BuildSortedDungeonLootItems sorts uncapped merged candidates by item Quality
// descending (better rarity first, nil quality last), then measured chance/rate
// descending (nil last), then item_id ascending, then boss npc_id ascending,
// and caps to capRows (<=0 means uncapped). Returns capped rows and uncapped total.
func BuildSortedDungeonLootItems(cands []DungeonLootCandidate, meta []StatementRow, capRows int) ([]DungeonLootItem, int) {
	itemNames := map[string]string{}
	itemIcons := map[string]int64{}
	itemQuality := map[string]int64{}
	for _, m := range meta {
		switch m.Property {
		case "name":
			if s, ok := DecodeJSONString(m.ValueJSON); ok && strings.TrimSpace(s) != "" {
				if _, exists := itemNames[m.EntityID]; !exists {
					itemNames[m.EntityID] = strings.TrimSpace(s)
				}
			}
		case "icon_id":
			if s, ok := DecodeJSONString(m.ValueJSON); ok {
				if n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil && n > 0 {
					if _, exists := itemIcons[m.EntityID]; !exists {
						itemIcons[m.EntityID] = n
					}
				}
			}
		case "quality":
			raw := strings.TrimSpace(m.ValueJSON)
			if s, ok := DecodeJSONString(m.ValueJSON); ok {
				raw = strings.TrimSpace(s)
			}
			if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n >= 0 {
				if _, exists := itemQuality[m.EntityID]; !exists {
					itemQuality[m.EntityID] = n
				}
			}
		}
	}

	sorted := append([]DungeonLootCandidate(nil), cands...)
	sort.Slice(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		qa, oka := itemQuality[a.ItemID]
		qb, okb := itemQuality[b.ItemID]
		if oka != okb {
			return oka // known quality (incl. 0 grey) before nil/missing quality
		}
		if oka && qa != qb {
			return qa > qb
		}
		ca, cok := a.Chance != nil && *a.Chance > 0, b.Chance != nil && *b.Chance > 0
		if ca != cok {
			return ca
		}
		if ca && *a.Chance != *b.Chance {
			return *a.Chance > *b.Chance
		}
		if a.ItemInt != b.ItemInt {
			return a.ItemInt < b.ItemInt
		}
		if a.NPCID != b.NPCID {
			return a.NPCID < b.NPCID
		}
		if a.Property != b.Property {
			return a.Property < b.Property
		}
		return a.Layer < b.Layer
	})

	total := len(sorted)
	if capRows > 0 && len(sorted) > capRows {
		sorted = sorted[:capRows]
	}
	items := make([]DungeonLootItem, 0, len(sorted))
	for _, c := range sorted {
		name := itemNames[c.ItemID]
		if name == "" {
			name = "Item #" + c.ItemID
		}
		var qptr *int64
		if q, ok := itemQuality[c.ItemID]; ok {
			qv := q
			qptr = &qv
		}
		items = append(items, DungeonLootItem{
			ItemID:     c.ItemID,
			ItemInt:    c.ItemInt,
			ItemName:   name,
			IconID:     itemIcons[c.ItemID],
			Quality:    qptr,
			BossNPCID:  c.NPCID,
			Chance:     c.Chance,
			ChanceText: DungeonLootChanceText(c.Chance),
			Basis:      c.Basis(),
			Property:   c.Property,
			Layer:      c.Layer,
		})
	}
	return items, total
}

// QueryDungeonItemSourceRows reads canonical item_source statements naming any
// of npcIDs as NPC sources (shared by HTML dungeons and apiv1 dungeon fields).
func QueryDungeonItemSourceRows(ctx context.Context, pool *pgxpool.Pool, npcIDs []int64) ([]StatementRow, error) {
	if pool == nil || len(npcIDs) == 0 {
		return nil, nil
	}
	idStrs := make([]string, 0, len(npcIDs))
	for _, id := range npcIDs {
		if id > 0 {
			idStrs = append(idStrs, strconv.FormatInt(id, 10))
		}
	}
	if len(idStrs) == 0 {
		return nil, nil
	}
	const sqlText = `
SELECT s.entity_id, s.property, s.value_json::text, s.layer, COALESCE(s.target_build, '')
  FROM public.statements s
 WHERE s.kind = 'item_source'
   AND s.property IN ('designed', 'recorded', 'chance', 'dropped_by')
   AND (
        (jsonb_typeof(s.value_json) = 'array' AND EXISTS (
            SELECT 1 FROM jsonb_array_elements(s.value_json) e
            WHERE e->>'source_kind' = 'npc' AND e->>'source_id' = ANY($1::text[])
        ))
        OR
        (jsonb_typeof(s.value_json) = 'object' AND s.value_json->>'source_kind' = 'npc'
         AND s.value_json->>'source_id' = ANY($1::text[]))
        OR
        (s.property = 'dropped_by'
         AND s.layer IN ('annot:dondata-quest-rates', 'annot:whatitdrops')
         AND jsonb_typeof(s.value_json->'npcs') = 'array'
         AND EXISTS (
            SELECT 1 FROM jsonb_array_elements(s.value_json->'npcs') e
            WHERE e->>'npc_id' = ANY($1::text[])
        ))
   )
 ORDER BY s.property, s.entity_id, s.guid`
	rows, err := pool.Query(ctx, sqlText, idStrs)
	if err != nil {
		return nil, fmt.Errorf("query item_source statements: %w", err)
	}
	defer rows.Close()
	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.EntityID, &r.Property, &r.ValueJSON, &r.Layer, &r.TargetBuild); err != nil {
			return nil, fmt.Errorf("scan item_source statement: %w", err)
		}
		r.Kind = "item_source"
		out = append(out, r)
	}
	return out, rows.Err()
}

// QueryDungeonItemMetaRows reads item name/icon_id/quality statements in one
// batched query for the candidate item IDs (shared by HTML and API).
func QueryDungeonItemMetaRows(ctx context.Context, pool *pgxpool.Pool, itemIDs []string) ([]StatementRow, error) {
	if pool == nil || len(itemIDs) == 0 {
		return nil, nil
	}
	const sqlText = `
SELECT s.entity_id, s.property, s.value_json::text
  FROM public.statements s
 WHERE s.kind = 'item' AND s.property IN ('name', 'icon_id', 'quality') AND s.entity_id = ANY($1::text[])
 ORDER BY s.property, s.entity_id, s.rank DESC, s.guid`
	rows, err := pool.Query(ctx, sqlText, itemIDs)
	if err != nil {
		return nil, fmt.Errorf("query item metadata statements: %w", err)
	}
	defer rows.Close()
	var out []StatementRow
	for rows.Next() {
		var r StatementRow
		if err := rows.Scan(&r.EntityID, &r.Property, &r.ValueJSON); err != nil {
			return nil, fmt.Errorf("scan item metadata statement: %w", err)
		}
		r.Kind = "item"
		out = append(out, r)
	}
	return out, rows.Err()
}
