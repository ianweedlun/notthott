package main

import (
	"bufio"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

// Pinned source locations and commits (lifted-wikidata-spec.md). Asserted at
// parse time; format drift fails loudly instead of loading wrong data.
const (
	targetBuild = "1.60.1.71619"

	clientSQLitePath = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	cmangosSQLite    = "/home/ian/notthott-backups/research-dungeon-maps/creature_1_12_1.sqlite"
	dungeonSpecPath  = "/home/ian/notthott-backups/dungeon-art-poc/dungeon_floor_spec.json"
	dungeonSpecSHA   = "91056b5041d6403642460ddedf87ff4c8f9a116e5fdcf9ea65f95ed3e8d057bd"

	cmangosCommit   = "c68b2b7a3a97381fc28310549fcd1949fffc32a9"
	whatitdropsRepo = "/home/ian/notthott-backups/addon-discovery-github/WhatItDrops"
	whatitdropsHead = "c57f44bf9a47983972a80bf13f4d543580f7940d"
	dondataRepo     = "/home/ian/notthott-backups/addon-discovery-github/dondata"
	dondataHead     = "a80770af74df65d792ba428e3476adfd2f9839db"
	oneforallRepo   = "/home/ian/notthott-backups/research-oneforall/repo"
	oneforallHead   = "6d12ea17559a5cc282dda002a30846e5e505c62a"
)

func assertRepoHead(repo, want string) error {
	out, err := exec.Command("git", "-C", repo, "rev-parse", "HEAD").Output()
	if err != nil {
		return fmt.Errorf("git rev-parse HEAD in %s: %w", repo, err)
	}
	got := strings.TrimSpace(string(out))
	if got != want {
		return fmt.Errorf("repo %s HEAD = %s, want pinned %s", repo, got, want)
	}
	return nil
}

func sha256Hex(b []byte) string { sum := sha256.Sum256(b); return hex.EncodeToString(sum[:]) }

func round(dp float64, places int) float64 {
	f := math.Pow(10, float64(places))
	return math.Round(dp*f) / f
}

// ---------- client DB2 spell triggers ----------

type spellTrigger struct {
	ItemID   int64
	SpellID  int64
	Trigger  int64
	Label    string
	Cooldown int64
	Charges  int64
}

var triggerLabels = map[int64]string{0: "Use", 1: "Equip", 2: "Chance on hit"}

type clientData struct {
	Triggers []spellTrigger
	PetFood  []petFoodRow
	// raw join rows before dedupe (for summary)
	JoinRows int
}

type petFoodRow struct {
	ID   int64
	Name string
}

func parseClient() (*clientData, error) {
	db, err := sql.Open("sqlite", "file:"+clientSQLitePath+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(`SELECT x.ItemID, e.SpellID, e.TriggerType, e.CoolDownMSec, e.Charges
		FROM ItemXItemEffect x JOIN ItemEffect e ON e.ID = x.ItemEffectID
		WHERE e.TriggerType IN (0,1,2) AND e.SpellID > 0`)
	if err != nil {
		return nil, fmt.Errorf("client join query: %w", err)
	}
	defer rows.Close()
	type key struct{ item, spell, trig int64 }
	best := map[key]spellTrigger{}
	out := &clientData{}
	for rows.Next() {
		var itemID, spellID, trig, cd, charges int64
		if err := rows.Scan(&itemID, &spellID, &trig, &cd, &charges); err != nil {
			return nil, err
		}
		out.JoinRows++
		k := key{itemID, spellID, trig}
		// Dedupe: min non-negative cooldown wins (negative cooldown can never
		// beat a usable one); tie-break lowest charges, then first seen.
		cur, ok := best[k]
		better := !ok ||
			(cd >= 0 && cur.Cooldown < 0) ||
			(cd >= 0 && cur.Cooldown >= 0 && cd < cur.Cooldown) ||
			(cd == cur.Cooldown && charges < cur.Charges)
		if better {
			best[k] = spellTrigger{ItemID: itemID, SpellID: spellID, Trigger: trig,
				Label: triggerLabels[trig], Cooldown: cd, Charges: charges}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, v := range best {
		if v.Cooldown < 0 {
			v.Cooldown = 0
		}
		out.Triggers = append(out.Triggers, v)
	}
	sort.Slice(out.Triggers, func(i, j int) bool {
		a, b := out.Triggers[i], out.Triggers[j]
		if a.ItemID != b.ItemID {
			return a.ItemID < b.ItemID
		}
		if a.SpellID != b.SpellID {
			return a.SpellID < b.SpellID
		}
		return a.Trigger < b.Trigger
	})
	pf, err := db.Query(`SELECT ID, Name_lang FROM ItemPetFood ORDER BY ID`)
	if err != nil {
		return nil, fmt.Errorf("ItemPetFood query: %w", err)
	}
	defer pf.Close()
	for pf.Next() {
		var r petFoodRow
		if err := pf.Scan(&r.ID, &r.Name); err != nil {
			return nil, err
		}
		out.PetFood = append(out.PetFood, r)
	}
	return out, pf.Err()
}

// ---------- CMaNGOS interior spawns ----------

type dungeonFloor struct {
	MapID       int64
	AreaID      int64
	FloorIndex  int64
	ImageFile   string
	URL         string
	ZMin, ZMax  *float64
	StitchedSHA string
	xMin, xMax  float64
	yMin, yMax  float64
}

type interiorPoint struct {
	MapID      int64   `json:"map_id"`
	AreaID     int64   `json:"area_id"`
	FloorIndex int64   `json:"floor_index"`
	UPct       float64 `json:"u_pct"`
	VPct       float64 `json:"v_pct"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Z          float64 `json:"z"`
}

type cmangosData struct {
	Floors []dungeonFloor
	// per (npcID, mapID) sorted points
	PointsByNPCMap map[string][]interiorPoint
	TotalPoints    int
}

func parseDungeonSpec() ([]dungeonFloor, error) {
	b, err := os.ReadFile(dungeonSpecPath)
	if err != nil {
		return nil, err
	}
	if sha256Hex(b) != dungeonSpecSHA {
		return nil, fmt.Errorf("dungeon_floor_spec.json sha256 mismatch: got %s want %s", sha256Hex(b), dungeonSpecSHA)
	}
	var doc struct {
		Floors []json.RawMessage `json:"floors"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	if len(doc.Floors) != 24 {
		return nil, fmt.Errorf("dungeon spec floors = %d, want 24", len(doc.Floors))
	}
	floors := make([]dungeonFloor, 0, 24)
	for _, raw := range doc.Floors {
		var f dungeonFloor
		var probe struct {
			MapID      int64    `json:"map_id"`
			AreaID     int64    `json:"area_id"`
			FloorIndex int64    `json:"floor_index"`
			ImageFile  string   `json:"image_file"`
			URL        string   `json:"url"`
			XMin       float64  `json:"x_min"`
			XMax       float64  `json:"x_max"`
			YMin       float64  `json:"y_min"`
			YMax       float64  `json:"y_max"`
			ZMin       *float64 `json:"z_min"`
			ZMax       *float64 `json:"z_max"`
			Sha        string   `json:"stitched_sha256"`
		}
		if err := json.Unmarshal(raw, &probe); err != nil {
			return nil, err
		}
		f.MapID, f.AreaID, f.FloorIndex = probe.MapID, probe.AreaID, probe.FloorIndex
		f.ImageFile, f.URL = probe.ImageFile, probe.URL
		f.xMin, f.xMax, f.yMin, f.yMax = probe.XMin, probe.XMax, probe.YMin, probe.YMax
		f.ZMin, f.ZMax = probe.ZMin, probe.ZMax
		f.StitchedSHA = probe.Sha
		floors = append(floors, f)
	}
	sort.Slice(floors, func(i, j int) bool {
		if floors[i].MapID != floors[j].MapID {
			return floors[i].MapID < floors[j].MapID
		}
		return floors[i].FloorIndex < floors[j].FloorIndex
	})
	return floors, nil
}

// interiorPointFor applies spec §2 projection math for one creature row.
func interiorPointFor(f dungeonFloor, x, y, z float64) (interiorPoint, bool) {
	if f.ZMin != nil && z < *f.ZMin {
		return interiorPoint{}, false
	}
	if f.ZMax != nil && z >= *f.ZMax {
		return interiorPoint{}, false
	}
	if f.xMax == f.xMin || f.yMax == f.yMin {
		return interiorPoint{}, false
	}
	u := 100 * (f.yMax - y) / (f.yMax - f.yMin)
	v := 100 * (f.xMax - x) / (f.xMax - f.xMin)
	uR, vR := round(u, 2), round(v, 2)
	if uR < 0 || uR > 100 || vR < 0 || vR > 100 {
		return interiorPoint{}, false
	}
	return interiorPoint{
		MapID: f.MapID, AreaID: f.AreaID, FloorIndex: f.FloorIndex,
		UPct: uR, VPct: vR,
		X: round(x, 4), Y: round(y, 4), Z: round(z, 4),
	}, true
}

func parseCMaNGOS() (*cmangosData, error) {
	floors, err := parseDungeonSpec()
	if err != nil {
		return nil, err
	}
	out := &cmangosData{Floors: floors, PointsByNPCMap: map[string][]interiorPoint{}}
	db, err := sql.Open("sqlite", "file:"+cmangosSQLite+"?mode=ro")
	if err != nil {
		return nil, err
	}
	defer db.Close()
	byMap := map[int64][]dungeonFloor{}
	for _, f := range floors {
		byMap[f.MapID] = append(byMap[f.MapID], f)
	}
	seen := map[string]struct{}{}
	for mapID, fl := range byMap {
		rows, err := db.Query(`SELECT id, x, y, z FROM creature WHERE map = ?`, mapID)
		if err != nil {
			return nil, fmt.Errorf("creature map %d: %w", mapID, err)
		}
		for rows.Next() {
			var npc int64
			var x, y, z float64
			if err := rows.Scan(&npc, &x, &y, &z); err != nil {
				rows.Close()
				return nil, err
			}
			for _, f := range fl {
				pt, ok := interiorPointFor(f, x, y, z)
				if !ok {
					continue
				}
				key := fmt.Sprintf("%d|%d|%d|%.2f|%.2f", npc, mapID, f.FloorIndex, pt.UPct, pt.VPct)
				if _, dup := seen[key]; dup {
					continue
				}
				seen[key] = struct{}{}
				k := fmt.Sprintf("%d|%d", npc, mapID)
				out.PointsByNPCMap[k] = append(out.PointsByNPCMap[k], pt)
				out.TotalPoints++
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, err
		}
	}
	for k := range out.PointsByNPCMap {
		pts := out.PointsByNPCMap[k]
		sort.Slice(pts, func(i, j int) bool {
			if pts[i].FloorIndex != pts[j].FloorIndex {
				return pts[i].FloorIndex < pts[j].FloorIndex
			}
			if pts[i].UPct != pts[j].UPct {
				return pts[i].UPct < pts[j].UPct
			}
			return pts[i].VPct < pts[j].VPct
		})
		out.PointsByNPCMap[k] = pts
	}
	return out, nil
}

// ---------- WhatItDrops ----------

type dropEdge struct {
	ItemID  int64
	NPCID   int64
	Chance  int64  // chance_per_10000; 0 = rate unknown (whatitdrops pct==0)
	Basis   string // drop_tables_measured | libforeverloot_early | cmangos_baseline | foreverdb_quest_rates
	Sample  *int64 // corpses sampled (measured/early) or corpses (dondata)
	Unknown bool   // chance is unknown: ledger value null, canonical 0
}

type whatitdropsData struct {
	Edges      []dropEdge // canonical-filtered later; here: deduped raw edges
	RawRecords []rawRecord
	Files      int
	DLines     int
	ParsedD    int
}

type rawRecord struct {
	Kind    string
	Key     string
	Payload any
}

var (
	reWIDD = regexp.MustCompile(`^d\[(\d+)\]=\{(.*)\}\s*$`)
	reWIDM = regexp.MustCompile(`^m\[(\d+)\]=(\d+)\s*$`)
	reWIDE = regexp.MustCompile(`^e\[(\d+)\]=\{(.*)\}\s*$`)
)

var whatitdropsFiles = []string{
	"WhatItDrops_EasternKingdoms/WhatItDrops_EasternKingdoms_Vanilla.lua",
	"WhatItDrops_Instances/WhatItDrops_Instances_Vanilla.lua",
	"WhatItDrops_Kalimdor/WhatItDrops_Kalimdor_Vanilla.lua",
	"WhatItDrops_Misc/WhatItDrops_Misc_Vanilla.lua",
	"WhatItDrops_Outland/WhatItDrops_Outland_Vanilla.lua",
}

func parseFloatList(s string) ([]float64, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	out := make([]float64, 0, len(parts))
	for _, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func parseWhatItDrops() (*whatitdropsData, error) {
	if err := assertRepoHead(whatitdropsRepo, whatitdropsHead); err != nil {
		return nil, err
	}
	out := &whatitdropsData{}
	// best edge per (item,npc): max non-zero chance, priority measured>early>baseline.
	type ik struct{ item, npc int64 }
	best := map[ik]dropEdge{}
	prio := func(basis string) int {
		switch basis {
		case "drop_tables_measured":
			return 0
		case "libforeverloot_early":
			return 1
		default:
			return 2
		}
	}
	better := func(a, b dropEdge) bool {
		if a.Unknown != b.Unknown {
			return !a.Unknown
		}
		if !a.Unknown && a.Chance != b.Chance {
			return a.Chance > b.Chance
		}
		return prio(a.Basis) < prio(b.Basis)
	}
	for _, rel := range whatitdropsFiles {
		path := whatitdropsRepo + "/" + rel
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		out.Files++
		measured := map[int64]int64{}
		earlySample := map[int64]int64{}
		earlyItems := map[int64]map[int64]bool{}
		type dentry struct {
			npc  int64
			vals []float64
		}
		var dents []dentry
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 1<<20), 1<<22)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "d[") {
				out.DLines++
				m := reWIDD.FindStringSubmatch(line)
				if m == nil {
					continue
				}
				npc, _ := strconv.ParseInt(m[1], 10, 64)
				vals, err := parseFloatList(m[2])
				if err != nil {
					continue
				}
				dents = append(dents, dentry{npc, vals})
				out.ParsedD++
			} else if strings.HasPrefix(line, "m[") {
				if m := reWIDM.FindStringSubmatch(line); m != nil {
					npc, _ := strconv.ParseInt(m[1], 10, 64)
					n, _ := strconv.ParseInt(m[2], 10, 64)
					measured[npc] = n
				}
			} else if strings.HasPrefix(line, "e[") {
				if m := reWIDE.FindStringSubmatch(line); m != nil {
					npc, _ := strconv.ParseInt(m[1], 10, 64)
					vals, err := parseFloatList(m[2])
					if err != nil || len(vals) == 0 {
						continue
					}
					earlySample[npc] = int64(vals[0])
					earlyItems[npc] = map[int64]bool{}
					for _, v := range vals[1:] {
						earlyItems[npc][int64(v)] = true
					}
				}
			}
		}
		f.Close()
		if err := sc.Err(); err != nil {
			return nil, err
		}
		for _, de := range dents {
			out.RawRecords = append(out.RawRecords, rawRecord{
				Kind: "whatitdrops_npc_drops",
				Key:  fmt.Sprintf("%d:%s", de.npc, rel),
				Payload: map[string]any{
					"npc_id": de.npc, "file": rel, "values": de.vals,
					"measured_corpses": measured[de.npc],
				},
			})
			if len(de.vals) == 0 {
				continue
			}
			specific := int(de.vals[0])
			for k := 0; k < specific; k++ {
				ii, pi := 1+2*k, 2+2*k
				if pi >= len(de.vals) {
					break
				}
				itemID := int64(de.vals[ii])
				pct := de.vals[pi]
				e := dropEdge{ItemID: itemID, NPCID: de.npc, Chance: int64(math.Round(pct * 100))}
				if pct == 0 {
					e.Unknown = true
					e.Chance = 0
				}
				if sample, ok := measured[de.npc]; ok {
					e.Basis = "drop_tables_measured"
					s := sample
					e.Sample = &s
				} else if set, ok := earlyItems[de.npc]; ok && set[itemID] {
					e.Basis = "libforeverloot_early"
					s := earlySample[de.npc]
					e.Sample = &s
				} else {
					e.Basis = "cmangos_baseline"
				}
				key := ik{itemID, de.npc}
				if cur, ok := best[key]; !ok || better(e, cur) {
					best[key] = e
				}
			}
		}
	}
	if out.DLines > 0 && float64(out.ParsedD) < 0.95*float64(out.DLines) {
		return nil, fmt.Errorf("whatitdrops: parsed %d/%d d[] lines (<95%%), format drift?", out.ParsedD, out.DLines)
	}
	for _, e := range best {
		out.Edges = append(out.Edges, e)
	}
	sort.Slice(out.Edges, func(i, j int) bool {
		if out.Edges[i].ItemID != out.Edges[j].ItemID {
			return out.Edges[i].ItemID < out.Edges[j].ItemID
		}
		return out.Edges[i].NPCID < out.Edges[j].NPCID
	})
	return out, nil
}

// ---------- dondata Quest_Rates ----------

type dondataData struct {
	Edges []dropEdge
	Raw   []rawRecord
	Items int
}

var reDon = regexp.MustCompile(`^\s*\[(\d+)\]="([^"]*)",?\s*$`)

func parseDondata() (*dondataData, error) {
	if err := assertRepoHead(dondataRepo, dondataHead); err != nil {
		return nil, err
	}
	path := dondataRepo + "/Data/Quest_Rates.lua"
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := &dondataData{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 1<<22)
	for sc.Scan() {
		m := reDon.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		itemID, _ := strconv.ParseInt(m[1], 10, 64)
		out.Items++
		type ent struct {
			NPC     int64 `json:"npc_id"`
			Chance  int64 `json:"chance_per_10000"`
			Corpses int64 `json:"corpses"`
		}
		var ents []ent
		for _, part := range strings.Split(m[2], ";") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			part = strings.TrimPrefix(part, "n")
			f3 := strings.Split(part, ":")
			if len(f3) != 3 {
				return nil, fmt.Errorf("dondata: malformed entry %q for item %d", part, itemID)
			}
			npc, e1 := strconv.ParseInt(f3[0], 10, 64)
			chance, e2 := strconv.ParseInt(f3[1], 10, 64)
			corpses, e3 := strconv.ParseInt(f3[2], 10, 64)
			if e1 != nil || e2 != nil || e3 != nil {
				return nil, fmt.Errorf("dondata: malformed ints in %q for item %d", part, itemID)
			}
			ents = append(ents, ent{npc, chance, corpses})
			s := corpses
			out.Edges = append(out.Edges, dropEdge{
				ItemID: itemID, NPCID: npc, Chance: chance,
				Basis: "foreverdb_quest_rates", Sample: &s,
			})
		}
		out.Raw = append(out.Raw, rawRecord{
			Kind: "dondata_quest_rate",
			Key:  strconv.FormatInt(itemID, 10),
			Payload: map[string]any{
				"item_id": itemID, "raw": m[2], "entries": ents,
			},
		})
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	sort.Slice(out.Edges, func(i, j int) bool {
		if out.Edges[i].ItemID != out.Edges[j].ItemID {
			return out.Edges[i].ItemID < out.Edges[j].ItemID
		}
		return out.Edges[i].NPCID < out.Edges[j].NPCID
	})
	return out, nil
}

// ---------- OneForAll camping + stations ----------

type reagent struct {
	ItemID *int64 `json:"item_id"`
	Name   string `json:"name"`
	Count  int64  `json:"count"`
}

type campingObject struct {
	ItemID      *int64 // nil for id-less campfire entries (source_records only)
	Name        string
	Profession  string
	Skill       *int64
	Effect      string
	ReagentsRaw string
	Reagents    []reagent // canonical ids filled at load time when DB available
	Raw         any
}

type stationLink struct {
	RecipeSpellID int64
	StationName   string
}

type campingData struct {
	Objects     []campingObject // all source objects (38 expected)
	Stations    []stationLink   // all source links (374 expected)
	Professions int
}

var reReagent = regexp.MustCompile(`^(.+?)\s+x(\d+)$`)

func parseReagentString(s string) []reagent {
	if strings.TrimSpace(s) == "" {
		return []reagent{}
	}
	var out []reagent
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if m := reReagent.FindStringSubmatch(part); m != nil {
			n, _ := strconv.ParseInt(m[2], 10, 64)
			out = append(out, reagent{Name: m[1], Count: n})
		} else {
			out = append(out, reagent{Name: part, Count: 1})
		}
	}
	return out
}

func parseOneForAll() (*campingData, error) {
	if err := assertRepoHead(oneforallRepo, oneforallHead); err != nil {
		return nil, err
	}
	extraPath := oneforallRepo + "/OneForAll/ExtraData.lua"
	toolsPath := oneforallRepo + "/OneForAll/Data/ProfessionTools.lua"
	extraBytes, err := os.ReadFile(extraPath)
	if err != nil {
		return nil, err
	}
	v, err := parseLuaAssignment(string(extraBytes), "FLT.CAMPING_PROFESSIONS")
	if err != nil {
		return nil, fmt.Errorf("parse CAMPING_PROFESSIONS: %w", err)
	}
	profTable, ok := v.(*luaTable)
	if !ok {
		return nil, fmt.Errorf("CAMPING_PROFESSIONS is %T, want table", v)
	}
	out := &campingData{}
	for _, pv := range profTable.Arr {
		pt, ok := pv.(*luaTable)
		if !ok {
			continue
		}
		prof, _ := pt.getStr("profession")
		items, ok := pt.getTable("items")
		if !ok {
			continue
		}
		out.Professions++
		for _, iv := range items.Arr {
			it, ok := iv.(*luaTable)
			if !ok {
				continue
			}
			name, _ := it.getStr("name")
			effect, _ := it.getStr("effect")
			reagentsRaw, _ := it.getStr("reagents")
			obj := campingObject{
				Name: name, Profession: prof, Effect: effect,
				ReagentsRaw: reagentsRaw, Reagents: parseReagentString(reagentsRaw),
				Raw: luaToPlain(it),
			}
			if idf, ok2 := it.getNum("id"); ok2 {
				id := int64(idf)
				obj.ItemID = &id
			}
			if sk, ok2 := it.getNum("skill"); ok2 {
				s := int64(sk)
				obj.Skill = &s
			}
			out.Objects = append(out.Objects, obj)
		}
	}
	if len(out.Objects) != 38 || out.Professions != 12 {
		return nil, fmt.Errorf("camping parse = %d objects / %d professions, want 38/12 (format drift?)", len(out.Objects), out.Professions)
	}
	toolsBytes, err := os.ReadFile(toolsPath)
	if err != nil {
		return nil, err
	}
	sv, err := parseLuaAssignment(string(toolsBytes), "FLT.RECIPE_STATION")
	if err != nil {
		return nil, fmt.Errorf("parse RECIPE_STATION: %w", err)
	}
	st, ok := sv.(*luaTable)
	if !ok {
		return nil, fmt.Errorf("RECIPE_STATION is %T, want table", sv)
	}
	for spellID, station := range st.Int {
		name, _ := station.(string)
		out.Stations = append(out.Stations, stationLink{RecipeSpellID: spellID, StationName: name})
	}
	sort.Slice(out.Stations, func(i, j int) bool {
		return out.Stations[i].RecipeSpellID < out.Stations[j].RecipeSpellID
	})
	if len(out.Stations) != 374 {
		return nil, fmt.Errorf("station parse = %d links, want 374 (format drift?)", len(out.Stations))
	}
	return out, nil
}

// fileDigest concatenates files in order and returns sha256 hex.
func fileDigest(paths []string) (string, error) {
	h := sha256.New()
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return "", err
		}
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func jsonString(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
