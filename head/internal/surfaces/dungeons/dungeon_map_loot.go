package dungeons

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

const lootRowCap = 30

// SourceQuerier is the optional extension of Querier for cross-entity community
// item-source rows and item display metadata. poolQuerier implements it; tests
// inject fakes without needing PostgreSQL.
type SourceQuerier interface {
	ItemSourceRows(ctx context.Context, npcIDs []int64) ([]oracle2.StatementRow, error)
	ItemMetaRows(ctx context.Context, itemIDs []string) ([]oracle2.StatementRow, error)
}

func (q poolQuerier) ItemSourceRows(ctx context.Context, npcIDs []int64) ([]oracle2.StatementRow, error) {
	if len(npcIDs) == 0 {
		return nil, nil
	}
	idStrs := make([]string, 0, len(npcIDs))
	for _, id := range npcIDs {
		idStrs = append(idStrs, strconv.FormatInt(id, 10))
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
	rows, err := q.pool.Query(ctx, sqlText, idStrs)
	if err != nil {
		return nil, fmt.Errorf("query item_source statements: %w", err)
	}
	defer rows.Close()
	var out []oracle2.StatementRow
	for rows.Next() {
		var r oracle2.StatementRow
		if err := rows.Scan(&r.EntityID, &r.Property, &r.ValueJSON, &r.Layer, &r.TargetBuild); err != nil {
			return nil, fmt.Errorf("scan item_source statement: %w", err)
		}
		r.Kind = "item_source"
		out = append(out, r)
	}
	return out, rows.Err()
}

func (q poolQuerier) ItemMetaRows(ctx context.Context, itemIDs []string) ([]oracle2.StatementRow, error) {
	if len(itemIDs) == 0 {
		return nil, nil
	}
	const sqlText = `
SELECT s.entity_id, s.property, s.value_json::text
  FROM public.statements s
 WHERE s.kind = 'item' AND s.property IN ('name', 'icon_id', 'quality') AND s.entity_id = ANY($1::text[])
 ORDER BY s.property, s.entity_id, s.rank DESC, s.guid`
	rows, err := q.pool.Query(ctx, sqlText, itemIDs)
	if err != nil {
		return nil, fmt.Errorf("query item metadata statements: %w", err)
	}
	defer rows.Close()
	var out []oracle2.StatementRow
	for rows.Next() {
		var r oracle2.StatementRow
		if err := rows.Scan(&r.EntityID, &r.Property, &r.ValueJSON); err != nil {
			return nil, fmt.Errorf("scan item metadata statement: %w", err)
		}
		r.Kind = "item"
		out = append(out, r)
	}
	return out, rows.Err()
}

// EntranceMapVM models the entrance map block without inventing coordinates.
type EntranceMapVM struct {
	HasCoords     bool
	UIMap         int64
	HasArt        bool
	ArtURL        string
	ArtW          int
	ArtH          int
	CX            string
	CY            string
	XPct          string
	YPct          string
	PinR          string
	PinTitle      string
	Layer         string
	Build         string
	ZoneGap       bool
	IsSchematic   bool
	CaptionPrefix string
}

func mapArtSidecarDir() string {
	if d := strings.TrimSpace(os.Getenv("NOTTHOTT_MAP_ART_DIR")); d != "" {
		return d
	}
	return "/home/ian/notthott-maps/zone/art"
}

// findSidecarArtPNG locates a PNG served under /map-art/<uimap>.png and decodes
// its pixel dimensions. Candidate paths match both a sidecar root pointing at
// zone/art and a sidecar root pointing at the maps tree.
func findSidecarArtPNG(dir string, uimap int64) (int, int, bool) {
	if dir == "" || uimap <= 0 {
		return 0, 0, false
	}
	id := strconv.FormatInt(uimap, 10) + ".png"
	for _, cand := range []string{
		filepath.Join(dir, id),
		filepath.Join(dir, "zone", "art", id),
		filepath.Join(dir, "zone", id),
	} {
		f, err := os.Open(cand)
		if err != nil {
			continue
		}
		cfg, _, decErr := image.DecodeConfig(f)
		_ = f.Close()
		if decErr == nil && cfg.Width > 0 && cfg.Height > 0 {
			return cfg.Width, cfg.Height, true
		}
	}
	return 0, 0, false
}

func normalizeMapFraction(v float64) (float64, bool) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	if v >= 0 && v <= 1 {
		return v, true
	}
	if v > 1 && v <= 100 {
		return v / 100, true
	}
	return 0, false
}

func cleanNum(v float64) string {
	return strconv.FormatFloat(math.Round(v*10000)/10000, 'f', -1, 64)
}

func buildEntranceMapVM(rec *oracle2.DungeonRecord, artDir string) EntranceMapVM {
	layer := "annot:cjber"
	var build string
	for _, f := range rec.Fields {
		if f.Property == "entrance" {
			if f.Layer != "" {
				layer = f.Layer
			}
			build = f.TargetBuild
		}
	}
	zoneGap := false
	if rec.ZoneID == nil || rec.ZoneName == "" {
		zoneGap = true
	}
	vm := EntranceMapVM{
		Layer:    layer,
		Build:    build,
		ZoneGap:  zoneGap,
		PinTitle: fmt.Sprintf("Entrance: %s", rec.Name),
	}
	if rec.Entrance == nil || rec.Entrance.UIMap <= 0 {
		return vm
	}
	xFrac, okX := normalizeMapFraction(rec.Entrance.X)
	yFrac, okY := normalizeMapFraction(rec.Entrance.Y)
	if !okX || !okY {
		return vm
	}
	vm.HasCoords = true
	vm.UIMap = rec.Entrance.UIMap
	vm.XPct = formatMapPercent(xFrac)
	vm.YPct = formatMapPercent(yFrac)
	if w, h, ok := findSidecarArtPNG(artDir, rec.Entrance.UIMap); ok {
		vm.HasArt = true
		vm.ArtW, vm.ArtH = w, h
		vm.ArtURL = "/map-art/" + strconv.FormatInt(rec.Entrance.UIMap, 10) + ".png"
		vm.CX = cleanNum(xFrac * float64(w))
		vm.CY = cleanNum(yFrac * float64(h))
		vm.PinR = cleanNum(float64(w) / 55.0)
		vm.CaptionPrefix = "Client sidecar art"
	} else {
		vm.IsSchematic = true
		vm.CX = vm.XPct
		vm.CY = vm.YPct
		vm.PinR = "2.4"
		vm.CaptionPrefix = "Schematic map (sidecar art unavailable)"
	}
	return vm
}

type rawItemSourceEntry struct {
	Chance         *float64        `json:"chance"`
	ChancePer10000 *float64        `json:"chance_per_10000"`
	SourceID       json.RawMessage `json:"source_id"`
	NPCID          json.RawMessage `json:"npc_id"`
	SourceKind     string          `json:"source_kind"`
}

func (e rawItemSourceEntry) sourceIDInt() (int64, bool) {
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

// parseItemSourceValue handles array values (designed/recorded), single
// object values (chance), and dropped_by objects carrying an "npcs" array
// of {npc_id, chance_per_10000} entries, without panicking on other shapes.
// A dropped_by chance_per_10000 of 0 is rate-unknown and stays nil so it
// never renders as "0%".
func parseItemSourceValue(valueJSON string) []rawItemSourceEntry {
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
	out := make([]rawItemSourceEntry, 0, len(raws))
	for _, r := range raws {
		var e rawItemSourceEntry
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

type LootRowVM struct {
	ItemID     string
	ItemName   string
	IconID     int64
	Quality    int64
	BossNPCID  int64
	BossName   string
	ChanceText string
	Basis      string
}

// lootQualityColor maps an item quality id (client Item.Quality) to the
// display-only name color used on item records. Unknown/absent quality keeps
// the default foreground (empty string means no inline color).
func lootQualityColor(q int64) string {
	switch q {
	case 0:
		return "#9d9d9d"
	case 1:
		return "#ffffff"
	case 2:
		return "#1eff00"
	case 3:
		return "#3d8fe8"
	case 4:
		return "#b06ae8"
	case 5:
		return "#ff8000"
	}
	return ""
}

// matchedBossNPCs returns only encounter bosses with a matched boss_npc link.
func matchedBossNPCs(rec *oracle2.DungeonRecord) (ids []int64, names map[int64]string) {
	seen := map[int64]bool{}
	names = map[int64]string{}
	for _, e := range rec.Encounters {
		if e.BossNPC == nil || e.BossNPC.ID <= 0 || seen[e.BossNPC.ID] {
			continue
		}
		seen[e.BossNPC.ID] = true
		ids = append(ids, e.BossNPC.ID)
		name := e.BossNPC.Name
		if name == "" {
			name = fmt.Sprintf("NPC #%d", e.BossNPC.ID)
		}
		names[e.BossNPC.ID] = name
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, names
}

type collectedLoot struct {
	itemID   string
	npcID    int64
	chance   *float64
	property string
	layer    string
	// altBasis optionally carries the displaced base basis (for example
	// "designed · world:polestar") when a measured dropped_by rate wins
	// for the same pair, so the provenance drawer still documents both
	// contributing sources while the visible label follows the winner.
	altBasis string
}

func collectedBasis(c collectedLoot) string {
	basis := c.property
	if c.layer != "" {
		basis += " · " + c.layer
	}
	if c.altBasis != "" {
		basis += " + " + c.altBasis
	}
	return basis
}

// lootCandidatePriority ranks competing sources for one (item, boss) pair;
// lower wins. A known measured dropped_by rate (chance_per_10000 > 0,
// converted to a percent chance) beats recorded/chance rates, which beat a
// designed (game-data) chance. Rates with no known chance rank last so they
// never displace a known rate. Within known dropped_by rates the held
// measured layers rank dondata-quest-rates, then whatitdrops, then
// foreverfraddons, matching the NPC loot page precedence for pairs such as
// Head of VanCleef (95.69% measured over the 100% game-data chance).
func lootCandidatePriority(c collectedLoot) int {
	hasChance := c.chance != nil && *c.chance > 0
	switch c.property {
	case "dropped_by":
		if hasChance {
			switch c.layer {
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
			switch c.layer {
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

// dedupeCollectedLoot collapses competing sources for the same
// (item, boss) pair to the single highest-precedence row. dropped_by rows
// are an override layer only: they replace the rate of a pair already held
// as designed/recorded/chance but never create a dungeon loot row on their
// own, so the held game-data row set (and its 30-row cap) is not flooded by
// community drop-table-only pairs.
func dedupeCollectedLoot(in []collectedLoot) []collectedLoot {
	type pair struct {
		itemID string
		npcID  int64
	}
	best := map[pair]collectedLoot{}
	bestBase := map[pair]collectedLoot{}
	hasBase := map[pair]bool{}
	order := make([]pair, 0, len(in))
	for _, c := range in {
		p := pair{itemID: c.itemID, npcID: c.npcID}
		if c.property != "dropped_by" {
			hasBase[p] = true
			if cur, ok := bestBase[p]; !ok || lootCandidatePriority(c) < lootCandidatePriority(cur) {
				bestBase[p] = c
			}
		}
		cur, ok := best[p]
		if !ok {
			best[p] = c
			order = append(order, p)
			continue
		}
		if lootCandidatePriority(c) < lootCandidatePriority(cur) {
			best[p] = c
		}
	}
	out := make([]collectedLoot, 0, len(order))
	for _, p := range order {
		if !hasBase[p] {
			continue
		}
		c := best[p]
		if base, ok := bestBase[p]; ok && (c.property != base.property || c.layer != base.layer) {
			c.altBasis = collectedBasis(base)
		}
		out = append(out, c)
	}
	return out
}

func collectMatchedLoot(stmts []oracle2.StatementRow, bossNames map[int64]string) (all []collectedLoot, total int) {
	for _, st := range stmts {
		if st.Kind != "item_source" || st.EntityID == "" {
			continue
		}
		itemID := st.EntityID
		if _, err := strconv.ParseInt(itemID, 10, 64); err != nil {
			continue
		}
		entries := parseItemSourceValue(st.ValueJSON)
		for _, e := range entries {
			if e.SourceKind != "npc" {
				continue
			}
			sid, ok := e.sourceIDInt()
			if !ok {
				continue
			}
			if _, matched := bossNames[sid]; !matched {
				continue // never attach unmatched bosses (e.g. Rhahk'Zor) to items
			}
			all = append(all, collectedLoot{
				itemID:   itemID,
				npcID:    sid,
				chance:   e.Chance,
				property: st.Property,
				layer:    st.Layer,
			})
		}
	}
	all = dedupeCollectedLoot(all)
	sort.SliceStable(all, func(i, j int) bool {
		a, b := all[i], all[j]
		ia, _ := strconv.ParseInt(a.itemID, 10, 64)
		ib, _ := strconv.ParseInt(b.itemID, 10, 64)
		if ia != ib {
			return ia < ib
		}
		if a.property != b.property {
			return a.property < b.property
		}
		if a.npcID != b.npcID {
			return a.npcID < b.npcID
		}
		return a.layer < b.layer
	})
	total = len(all)
	if len(all) > lootRowCap {
		all = all[:lootRowCap]
	}
	return all, total
}

func formatLootChance(c *float64) string {
	if c == nil || *c == 0 {
		return "not recorded"
	}
	return strconv.FormatFloat(*c, 'f', -1, 64) + "%"
}

func buildLootRows(collected []collectedLoot, bossNames map[int64]string, meta []oracle2.StatementRow) []LootRowVM {
	itemNames := map[string]string{}
	itemIcons := map[string]int64{}
	itemQuality := map[string]int64{}
	for _, m := range meta {
		switch m.Property {
		case "name":
			if s, ok := oracle2.DecodeJSONString(m.ValueJSON); ok && strings.TrimSpace(s) != "" {
				if _, exists := itemNames[m.EntityID]; !exists {
					itemNames[m.EntityID] = strings.TrimSpace(s)
				}
			}
		case "icon_id":
			if s, ok := oracle2.DecodeJSONString(m.ValueJSON); ok {
				if n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil && n > 0 {
					if _, exists := itemIcons[m.EntityID]; !exists {
						itemIcons[m.EntityID] = n
					}
				}
			}
		case "quality":
			raw := strings.TrimSpace(m.ValueJSON)
			if s, ok := oracle2.DecodeJSONString(m.ValueJSON); ok {
				raw = strings.TrimSpace(s)
			}
			if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n >= 0 {
				if _, exists := itemQuality[m.EntityID]; !exists {
					itemQuality[m.EntityID] = n
				}
			}
		}
	}
	rows := make([]LootRowVM, 0, len(collected))
	for _, c := range collected {
		name := itemNames[c.itemID]
		if name == "" {
			name = "Item #" + c.itemID
		}
		basis := collectedBasis(c)
		rows = append(rows, LootRowVM{
			ItemID:     c.itemID,
			ItemName:   name,
			IconID:     itemIcons[c.itemID],
			Quality:    itemQuality[c.itemID],
			BossNPCID:  c.npcID,
			BossName:   bossNames[c.npcID],
			ChanceText: formatLootChance(c.chance),
			Basis:      basis,
		})
	}
	return rows
}

// lootBasisShort renders the concise basis word for a loot row cell; the layer
// half of "designed · world:polestar" moves to the section's provenance drawer.
func lootBasisShort(basis string) string {
	if i := strings.Index(basis, " · "); i >= 0 {
		return strings.TrimSpace(basis[:i])
	}
	return strings.TrimSpace(basis)
}

// lootBasisLabel renders the player-facing Source cell text. Game-data
// ("designed") rows read as a game data drop table, recorded eglink rows
// keep the recorded drop table label, and measured dropped_by rows read as
// a drop table; the raw basis/layer strings stay in the provenance drawer.
func lootBasisLabel(basis string) string {
	switch strings.ToLower(lootBasisShort(basis)) {
	case "designed":
		return "Game data drop table"
	case "dropped_by", "drop_rate":
		return "Drop table"
	case "recorded", "chance":
		return "Recorded drop table"
	default:
		return lootBasisShort(basis)
	}
}

// lootBasisCounts aggregates the distinct full basis/layer strings in the
// rendered loot rows (deterministic sorted order) for the provenance drawer.
func lootBasisCounts(rows []LootRowVM) []string {
	counts := map[string]int{}
	for _, r := range rows {
		b := strings.TrimSpace(r.Basis)
		if b == "" {
			continue
		}
		counts[b]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, fmt.Sprintf("%s — %d %s", k, counts[k], pluralNoun(counts[k], "row", "rows")))
	}
	return out
}

type ledgerLootQuerier interface {
	LedgerDropRatesForNPCs(ctx context.Context, npcIDs []int64) ([]oracle2.LedgerDropRate, error)
}

func (q poolQuerier) LedgerDropRatesForNPCs(ctx context.Context, npcIDs []int64) ([]oracle2.LedgerDropRate, error) {
	return oracle2.QueryLedgerDropRatesForNPCs(ctx, q.pool, npcIDs)
}

// ledgerDropRateStatements converts positive Ledger drop_rate edges for matched
// bosses into item_source StatementRows (property "drop_rate") so they flow
// through the same collectMatchedLoot / dedupe / buildLootRows path.
func ledgerDropRateStatements(drops []oracle2.LedgerDropRate, bossNames map[int64]string) []oracle2.StatementRow {
	dedup := oracle2.DedupeLedgerDropRates(drops)
	out := make([]oracle2.StatementRow, 0, len(dedup))
	for _, d := range dedup {
		if d.ChancePer10000 <= 0 {
			continue
		}
		if _, ok := bossNames[d.NPCID]; !ok {
			continue
		}
		pct := float64(d.ChancePer10000) / 100.0
		payload := fmt.Sprintf(`[{"chance":%s,"source_id":%d,"source_kind":"npc"}]`, strconv.FormatFloat(pct, 'f', -1, 64), d.NPCID)
		out = append(out, oracle2.StatementRow{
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

func loadDungeonLoot(ctx context.Context, q Querier, rec *oracle2.DungeonRecord) ([]LootRowVM, int, error) {
	sq, ok := q.(SourceQuerier)
	if !ok {
		return nil, 0, nil
	}
	npcIDs, bossNames := matchedBossNPCs(rec)
	if len(npcIDs) == 0 {
		return nil, 0, nil
	}
	stmts, err := sq.ItemSourceRows(ctx, npcIDs)
	if err != nil {
		return nil, 0, err
	}
	// Read-side Ledger drop_rate merge in one batched query (fail-open on error).
	var drops []oracle2.LedgerDropRate
	if lq, ok := q.(ledgerLootQuerier); ok {
		if d, lerr := lq.LedgerDropRatesForNPCs(ctx, npcIDs); lerr == nil {
			drops = d
		}
	} else if pool := platform.PoolFromContext(ctx); pool != nil {
		if d, lerr := oracle2.QueryLedgerDropRatesForNPCs(ctx, pool, npcIDs); lerr == nil {
			drops = d
		}
	}
	if len(drops) > 0 {
		stmts = append(stmts, ledgerDropRateStatements(drops, bossNames)...)
	}
	collected, total := collectMatchedLoot(stmts, bossNames)
	if len(collected) == 0 {
		return nil, 0, nil
	}
	itemIDs := make([]string, 0, len(collected))
	seenItem := map[string]bool{}
	for _, c := range collected {
		if !seenItem[c.itemID] {
			seenItem[c.itemID] = true
			itemIDs = append(itemIDs, c.itemID)
		}
	}
	meta, err := sq.ItemMetaRows(ctx, itemIDs)
	if err != nil {
		return nil, 0, err
	}
	return buildLootRows(collected, bossNames, meta), total, nil
}
