package oracle

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
	"github.com/ianweedlun/notthott/head/internal/pipeline/polestar"
	"github.com/ianweedlun/notthott/head/internal/pipeline/questie"
)

// spawnPointOut is the canonical spawn payload used by the ask/map layers:
// one point per spawn, z null for questie zone-percent points.
type spawnPointOut struct {
	Map int64    `json:"map"`
	X   float64  `json:"x"`
	Y   float64  `json:"y"`
	Z   *float64 `json:"z"`
}

// questieSpawnsToPoints converts QuestieDB zone-percent spawns
// ({map: [[x,y],...]}) into the canonical point list, sorted by (map,x,y).
func questieSpawnsToPoints(m map[string][][]float64) []spawnPointOut {
	if len(m) == 0 {
		return nil
	}
	var out []spawnPointOut
	for mapKey, pts := range m {
		mid, err := strconv.ParseInt(strings.TrimSpace(mapKey), 10, 64)
		if err != nil {
			continue
		}
		for _, pt := range pts {
			if len(pt) < 2 {
				continue
			}
			out = append(out, spawnPointOut{Map: mid, X: pt[0], Y: pt[1]})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Map != out[j].Map {
			return out[i].Map < out[j].Map
		}
		if out[i].X != out[j].X {
			return out[i].X < out[j].X
		}
		return out[i].Y < out[j].Y
	})
	return out
}

// chooseNPCLevel picks the NPC level range (rules v1.5): targeted point-vs-span
// demotion first (prefer a non-point Polestar span over a degenerate Questie
// point [a,a]); otherwise Questie -> Polestar -> client CreatureDifficulty
// (keyed by CreatureID) -> EG Link levels.
func chooseNPCLevel(qRange, pRange []int64, cdiff map[int64][2]int64, nid int64, eRange []int64) ([]int64, string) {
	if len(pRange) == 2 && pRange[0] < pRange[1] && len(qRange) == 2 && qRange[0] == qRange[1] {
		return pRange, polestar.Layer
	}
	if len(qRange) == 2 {
		return qRange, questie.Layer
	}
	if len(pRange) == 2 {
		return pRange, polestar.Layer
	}
	if cr, ok := cdiff[nid]; ok {
		return []int64{cr[0], cr[1]}, "client"
	}
	if len(eRange) == 2 {
		return eRange, eglink.Layer
	}
	return nil, ""
}

// spawnPayload mirrors toolkit/notthott/oracle.py::_spawn_payload: Questie
// spawns are primary; Polestar spawn rows fill only where Questie has none.
func spawnPayload(qSpawns map[string][][]float64, pSpawns []spawnPointOut) (any, string) {
	if q := questieSpawnsToPoints(qSpawns); len(q) > 0 {
		return q, questie.Layer
	}
	if len(pSpawns) > 0 {
		sorted := append([]spawnPointOut(nil), pSpawns...)
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].Map != sorted[j].Map {
				return sorted[i].Map < sorted[j].Map
			}
			if sorted[i].X != sorted[j].X {
				return sorted[i].X < sorted[j].X
			}
			return sorted[i].Y < sorted[j].Y
		})
		return sorted, polestar.Layer
	}
	return nil, ""
}

// polestarSpawnPoints groups polestar spawn rows by (kind, id).
func polestarSpawnPoints(rows []polestar.SpawnRow) (npcs map[int64][]spawnPointOut, objects map[int64][]spawnPointOut) {
	npcs = make(map[int64][]spawnPointOut)
	objects = make(map[int64][]spawnPointOut)
	for _, r := range rows {
		pt := spawnPointOut{Map: r.Map, X: r.X, Y: r.Y}
		if r.Z != nil {
			v := *r.Z
			pt.Z = &v
		}
		switch r.Kind {
		case "npc":
			npcs[r.ID] = append(npcs[r.ID], pt)
		case "object":
			objects[r.ID] = append(objects[r.ID], pt)
		}
	}
	return npcs, objects
}

// questRelationOut is one edge of a quest's static relation list.
type questRelationOut struct {
	RelatedQuestID int64  `json:"related_quest_id"`
	RelationType   string `json:"relation_type"`
}

// addItemSourceRollup emits the full item-source rollup per item (kind
// item_source, entity = item id):
//   - designed (layer world:polestar): every polestar item_source row
//   - recorded (layer world:eglink): every eglink loot entry, expanded per
//     source key and sorted by (-windows, source_key)
//   - recorded_base_sources (layer world:eglink): distinct base source keys
//
// Mirrors toolkit/notthott/oracle.py::_build_item_sources so the ask item.sources
// intent answers from the statement model with per-layer provenance.
func addItemSourceRollup(b *builder, pSources []polestar.ItemSourceRow, eLoot []eglink.LootSourceRow) error {
	type key struct {
		item int64
		kind string
		sid  int64
	}
	pPresent := make(map[key]bool)
	pChance := make(map[key]*float64)
	for _, ps := range pSources {
		k := key{item: ps.Item, kind: ps.Kind, sid: ps.ID}
		pPresent[k] = true
		if ps.Chance != nil {
			v := *ps.Chance
			pChance[k] = &v
		} else {
			pChance[k] = nil
		}
	}

	type egEntry struct {
		SourceKey string   `json:"source_key"`
		Context   *string  `json:"context,omitempty"`
		Windows   *int64   `json:"windows,omitempty"`
		Drops     *int64   `json:"drops,omitempty"`
		Chance    *float64 `json:"chance,omitempty"`
		Quantity  *int64   `json:"quantity,omitempty"`
		Sources   *int64   `json:"sources,omitempty"`
	}
	ePairs := make(map[key][]egEntry)
	for _, ls := range eLoot {
		var ctx *string
		if i := strings.Index(ls.SourceKey, "|"); i >= 0 && i+1 < len(ls.SourceKey) {
			c := ls.SourceKey[i+1:]
			if c != "" {
				ctx = &c
			}
		}
		for itemIDStr, li := range ls.Items {
			iid, err := strconv.ParseInt(itemIDStr, 10, 64)
			if err != nil {
				continue
			}
			k := key{item: iid, kind: ls.Kind, sid: ls.SourceID}
			win := ls.Windows
			drops := li.Drops
			qty := li.Quantity
			srcs := ls.Sources
			ch := math.Round(li.Chance*100*1e6) / 1e6
			ePairs[k] = append(ePairs[k], egEntry{
				SourceKey: ls.SourceKey,
				Context:   ctx,
				Windows:   &win,
				Drops:     &drops,
				Chance:    &ch,
				Quantity:  &qty,
				Sources:   &srcs,
			})
		}
	}

	allKeys := make(map[key]bool)
	for k := range pPresent {
		allKeys[k] = true
	}
	for k := range ePairs {
		allKeys[k] = true
	}
	keys := make([]key, 0, len(allKeys))
	for k := range allKeys {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].item != keys[j].item {
			return keys[i].item < keys[j].item
		}
		if keys[i].kind != keys[j].kind {
			return keys[i].kind < keys[j].kind
		}
		return keys[i].sid < keys[j].sid
	})

	type designedOut struct {
		SourceKind string   `json:"source_kind"`
		SourceID   int64    `json:"source_id"`
		Chance     *float64 `json:"chance"`
	}
	type recordedOut struct {
		SourceKind string   `json:"source_kind"`
		SourceID   int64    `json:"source_id"`
		Chance     *float64 `json:"chance"`
		Windows    *int64   `json:"windows,omitempty"`
		Context    *string  `json:"context,omitempty"`
	}
	designed := make(map[int64][]designedOut)
	recorded := make(map[int64][]recordedOut)
	baseSources := make(map[int64]int64)

	for _, k := range keys {
		if pPresent[k] {
			designed[k.item] = append(designed[k.item], designedOut{
				SourceKind: k.kind, SourceID: k.sid, Chance: pChance[k],
			})
		}
		if entries := ePairs[k]; len(entries) > 0 {
			baseSources[k.item]++
			sort.Slice(entries, func(i, j int) bool {
				wi, wj := int64(0), int64(0)
				if entries[i].Windows != nil {
					wi = *entries[i].Windows
				}
				if entries[j].Windows != nil {
					wj = *entries[j].Windows
				}
				if wi != wj {
					return wi > wj
				}
				return entries[i].SourceKey < entries[j].SourceKey
			})
			for _, e := range entries {
				recorded[k.item] = append(recorded[k.item], recordedOut{
					SourceKind: k.kind, SourceID: k.sid, Chance: e.Chance, Windows: e.Windows, Context: e.Context,
				})
			}
		}
	}

	var items []int64
	seen := make(map[int64]bool)
	for _, k := range keys {
		if !seen[k.item] {
			seen[k.item] = true
			items = append(items, k.item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i] < items[j] })
	for _, itemID := range items {
		if arr := designed[itemID]; len(arr) > 0 {
			if err := b.addBase("item_source", itemID, "designed", arr, polestar.Layer+" item_source"); err != nil {
				return err
			}
		}
		if arr := recorded[itemID]; len(arr) > 0 {
			if err := b.addBase("item_source", itemID, "recorded", arr, eglink.Layer+" loot"); err != nil {
				return err
			}
		}
		if n := baseSources[itemID]; n > 0 {
			if err := b.addBase("item_source", itemID, "recorded_base_sources", n, eglink.Layer+" loot"); err != nil {
				return err
			}
		}
	}
	return nil
}

// addTrainerServices emits one statement per spell taught: kind trainer_service,
// entity = spell id, property trainers, value = the sorted service list from the
// pinned EG Link trainers.json (the same table the held oracle built as
// oracle_trainer_services).
func addTrainerServices(b *builder, trainers []eglink.TrainerRow) error {
	bySpell := make(map[int64][]eglink.TrainerService)
	for _, tr := range trainers {
		for _, svc := range tr.Services {
			bySpell[svc.SpellID] = append(bySpell[svc.SpellID], eglink.TrainerService{
				NPCID:        tr.NPCID,
				SpellID:      svc.SpellID,
				RankText:     svc.RankText,
				Level:        svc.Level,
				Skill:        svc.Skill,
				SkillRank:    svc.SkillRank,
				Costs:        svc.Costs,
				EntrySources: svc.EntrySources,
			})
		}
	}
	spells := make([]int64, 0, len(bySpell))
	for sp := range bySpell {
		spells = append(spells, sp)
	}
	sort.Slice(spells, func(i, j int) bool { return spells[i] < spells[j] })
	for _, sp := range spells {
		arr := bySpell[sp]
		sort.Slice(arr, func(i, j int) bool { return arr[i].NPCID < arr[j].NPCID })
		if err := b.addBase("trainer_service", sp, "trainers", arr, eglink.Layer+" trainers.json"); err != nil {
			return err
		}
	}
	return nil
}

// addTaxiGraph emits the client taxi geometry into the statement model:
// kind taxi_node (node_name, x, y, continent_id, attributed_zone_id) and kind
// taxi_path (from_node, to_node, cost, points). The attributed zone replicates
// the held UiMapAssignment/AreaTable join used for flight-master locates.
func addTaxiGraph(b *builder, cl *client.Data) error {
	nodeIDs := make([]int64, 0, len(cl.TaxiNodes))
	for id := range cl.TaxiNodes {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Slice(nodeIDs, func(i, j int) bool { return nodeIDs[i] < nodeIDs[j] })
	for _, id := range nodeIDs {
		n := cl.TaxiNodes[id]
		if n.Name != nil {
			if err := b.addBase("taxi_node", id, "node_name", *n.Name, "client:TaxiNodes.Name_lang"); err != nil {
				return err
			}
			head := *n.Name
			if i := strings.Index(head, ","); i >= 0 {
				head = head[:i]
			}
			if zid, ok := cl.TaxiZoneByHead[head]; ok {
				if err := b.addBase("taxi_node", id, "attributed_zone_id", zid, "client:UiMapAssignment+AreaTable.ZoneName"); err != nil {
					return err
				}
			}
		}
		if n.X != nil {
			if err := b.addBase("taxi_node", id, "x", *n.X, "client:TaxiNodes.Pos_0"); err != nil {
				return err
			}
		}
		if n.Y != nil {
			if err := b.addBase("taxi_node", id, "y", *n.Y, "client:TaxiNodes.Pos_1"); err != nil {
				return err
			}
		}
		if n.ContinentID != nil {
			if err := b.addBase("taxi_node", id, "continent_id", *n.ContinentID, "client:TaxiNodes.ContinentID"); err != nil {
				return err
			}
		}
	}
	paths := append([]client.TaxiPathRow(nil), cl.TaxiPaths...)
	sort.Slice(paths, func(i, j int) bool { return paths[i].ID < paths[j].ID })
	for _, p := range paths {
		if err := b.addBase("taxi_path", p.ID, "from_node", p.From, "client:TaxiPath.FromTaxiNode"); err != nil {
			return err
		}
		if err := b.addBase("taxi_path", p.ID, "to_node", p.To, "client:TaxiPath.ToTaxiNode"); err != nil {
			return err
		}
		if p.Cost != nil {
			if err := b.addBase("taxi_path", p.ID, "cost", *p.Cost, "client:TaxiPath.Cost"); err != nil {
				return err
			}
		}
		pts := cl.TaxiPathPoints[p.ID]
		if len(pts) > 0 {
			if err := b.addBase("taxi_path", p.ID, "points", pts, "client:TaxiPathNode"); err != nil {
				return err
			}
			if err := b.addBase("taxi_path", p.ID, "path_points", len(pts), "client:TaxiPathNode"); err != nil {
				return err
			}
		}
	}
	return nil
}

// addRareStatus emits the community:foreverdb rare annotation status for every
// NPC (listed / not_listed) with the pinned artifact commit on every row.
func addRareStatus(b *builder, npcIDs []int64, rare *rareSource) error {
	for _, nid := range npcIDs {
		status := "not_listed"
		if rare.IDs[nid] {
			status = "listed"
		}
		if err := b.addBase("npc_rare", nid, "status", status, rare.Layer+" rarenpc"); err != nil {
			return err
		}
	}
	return nil
}
