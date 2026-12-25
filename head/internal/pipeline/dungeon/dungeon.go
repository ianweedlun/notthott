// Package dungeon imports client Map/DungeonEncounter/GroupFinderActivity/AreaTable
// and CJBEr DungeonEntrances/DungeonZones annotations for kind="dungeon".
package dungeon

import (
	"database/sql"
	"fmt"
	"sort"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	"github.com/ianweedlun/notthott/head/internal/pipeline/cjber"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
	_ "modernc.org/sqlite"
)

const testDungeonMapID = 13

// dungeonBuildForLayer pins annot:cjber statements to the annotation source
// build; client statements use the model target build.
func dungeonBuildForLayer(layer, fallback string) string {
	if layer == cjber.Layer {
		return cjber.SourceBuild
	}
	return fallback
}

// BossNPC is a derived exact-name match against world NPCs.
type BossNPC struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Encounter is one DungeonEncounter row on a dungeon map.
type Encounter struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name,omitempty"`
	BossNPC *BossNPC `json:"boss_npc,omitempty"`
	Match   string   `json:"match,omitempty"`
}

// Activity is one GroupFinderActivity row on a dungeon map.
type Activity struct {
	ID                 int64  `json:"id"`
	DifficultyID       *int64 `json:"difficulty_id,omitempty"`
	DifficultyName     string `json:"difficulty_name,omitempty"`
	MinLevel           *int64 `json:"min_level,omitempty"`
	MaxLevelSuggestion *int64 `json:"max_level_suggestion,omitempty"`
	MaxPlayers         *int64 `json:"max_players,omitempty"`
}

// Entrance is a CJBEr dungeon entrance pin.
type Entrance struct {
	UIMap int64   `json:"ui_map"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

// DungeonRow is one synthesized dungeon entity.
type DungeonRow struct {
	MapID                 int64
	Name                  string
	InstanceType          string
	InstanceTypeID        *int64
	ZoneID                *int64
	ZoneName              string
	Encounters            []Encounter
	GroupFinderActivities []Activity
	MinLevel              *int64
	MaxLevelSuggestion    *int64
	MaxPlayers            *int64
	Entrance              *Entrance
	DungeonZones          []int64
}

func instanceTypeWord(raw int64) string {
	switch raw {
	case 0:
		return "world"
	case 1:
		return "dungeon"
	case 2:
		return "raid"
	case 3:
		return "pvp"
	case 4:
		return "arena"
	case 5:
		return "scenario"
	default:
		return "unknown"
	}
}

func agreedInt64(vals []*int64) *int64 {
	var seen *int64
	for _, v := range vals {
		if v == nil || *v <= 0 {
			continue
		}
		if seen == nil {
			c := *v
			seen = &c
		} else if *seen != *v {
			return nil
		}
	}
	return seen
}

// Load reads dungeon tables from client SQLite and merges CJBEr entrance/zone annotations.
func Load(clientDBPath string, cj *cjber.Data, npcByName map[string][]int64) ([]DungeonRow, error) {
	if clientDBPath == "" {
		clientDBPath = client.DefaultClientDB
	}
	db, err := sql.Open("sqlite", clientDBPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client db: %w", err)
	}
	defer db.Close()

	// AreaTable names
	areaNames := make(map[int64]string)
	if rows, err := db.Query(`SELECT ID, AreaName_lang FROM AreaTable WHERE AreaName_lang IS NOT NULL`); err == nil {
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err == nil {
				areaNames[id] = name
			}
		}
		rows.Close()
	}

	// Difficulty names
	diffNames := make(map[int64]string)
	if rows, err := db.Query(`SELECT ID, Name_lang FROM Difficulty WHERE Name_lang IS NOT NULL`); err == nil {
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err == nil {
				diffNames[id] = name
			}
		}
		rows.Close()
	}

	// Encounters grouped by MapID
	encByMap := make(map[int64][]Encounter)
	rows, err := db.Query(`SELECT ID, MapID, COALESCE(Name_lang, '') FROM DungeonEncounter ORDER BY OrderIndex, ID`)
	if err != nil {
		return nil, fmt.Errorf("query DungeonEncounter: %w", err)
	}
	for rows.Next() {
		var id, mapID int64
		var name string
		if err := rows.Scan(&id, &mapID, &name); err != nil {
			rows.Close()
			return nil, err
		}
		enc := Encounter{ID: id, Name: name}
		if name != "" && npcByName != nil {
			if ids := npcByName[name]; len(ids) == 1 {
				enc.BossNPC = &BossNPC{ID: ids[0], Name: name}
				enc.Match = "derived_name_match"
			}
		}
		encByMap[mapID] = append(encByMap[mapID], enc)
	}
	rows.Close()

	// GroupFinderActivity grouped by MapID
	gfaByMap := make(map[int64][]Activity)
	if gRows, err := db.Query(`SELECT ID, MapID, DifficultyID, MinLevel, MaxLevelSuggestion, MaxPlayers FROM GroupFinderActivity ORDER BY OrderIndex, ID`); err == nil {
		for gRows.Next() {
			var id, mapID int64
			var diffID, minL, maxL, maxP sql.NullInt64
			if err := gRows.Scan(&id, &mapID, &diffID, &minL, &maxL, &maxP); err != nil {
				gRows.Close()
				return nil, err
			}
			act := Activity{ID: id}
			if diffID.Valid {
				v := diffID.Int64
				act.DifficultyID = &v
				act.DifficultyName = diffNames[v]
			}
			if minL.Valid && minL.Int64 > 0 {
				v := minL.Int64
				act.MinLevel = &v
			}
			if maxL.Valid && maxL.Int64 > 0 {
				v := maxL.Int64
				act.MaxLevelSuggestion = &v
			}
			if maxP.Valid && maxP.Int64 > 0 {
				v := maxP.Int64
				act.MaxPlayers = &v
			}
			gfaByMap[mapID] = append(gfaByMap[mapID], act)
		}
		gRows.Close()
	}

	// Maps
	type mapInfo struct {
		id     int64
		name   string
		itype  int64
		areaID int64
	}
	maps := make(map[int64]mapInfo)
	mRows, err := db.Query(`SELECT ID, COALESCE(MapName_lang, ''), InstanceType, COALESCE(AreaTableID, 0) FROM Map`)
	if err != nil {
		return nil, fmt.Errorf("query Map: %w", err)
	}
	for mRows.Next() {
		var mi mapInfo
		if err := mRows.Scan(&mi.id, &mi.name, &mi.itype, &mi.areaID); err != nil {
			mRows.Close()
			return nil, err
		}
		maps[mi.id] = mi
	}
	mRows.Close()

	// CJBEr DungeonEntrances.lua
	entrances := make(map[int64]Entrance)
	dzones := make(map[int64][]int64)
	if cj != nil {
		if ns, ok := cj.Namespaces["tweaks-forever/Data/DungeonEntrances.lua"]; ok {
			if ie, ok := ns["InstanceEntrances"].(map[string]any); ok {
				for k, v := range ie {
					mid, err := strconv.ParseInt(k, 10, 64)
					if err != nil {
						continue
					}
					if m, ok := v.(map[string]any); ok {
						um, _ := m["map"].(int64)
						x, _ := m["x"].(float64)
						y, _ := m["y"].(float64)
						if um > 0 {
							entrances[mid] = Entrance{UIMap: um, X: x, Y: y}
						}
					}
				}
			}
			if dz, ok := ns["DungeonZones"].(map[string]any); ok {
				for k, v := range dz {
					mid, err := strconv.ParseInt(k, 10, 64)
					if err != nil {
						continue
					}
					if arr, ok := v.([]any); ok {
						var zids []int64
						for _, item := range arr {
							if zid, ok := item.(int64); ok {
								zids = append(zids, zid)
							}
						}
						if len(zids) > 0 {
							dzones[mid] = zids
						}
					}
				}
			}
		}
	}

	// Scope: Map with InstanceType in (1, 2) and ID != 13 and len(encounters) > 0,
	// plus encounter-only MapIDs not in Map.
	seen := make(map[int64]bool)
	var scopeIDs []int64
	for mid, mi := range maps {
		if mid == testDungeonMapID {
			continue
		}
		if (mi.itype == 1 || mi.itype == 2) && len(encByMap[mid]) > 0 {
			seen[mid] = true
			scopeIDs = append(scopeIDs, mid)
		}
	}
	for mid := range encByMap {
		if _, inMap := maps[mid]; !inMap && !seen[mid] {
			seen[mid] = true
			scopeIDs = append(scopeIDs, mid)
		}
	}
	sort.Slice(scopeIDs, func(i, j int) bool { return scopeIDs[i] < scopeIDs[j] })

	out := make([]DungeonRow, 0, len(scopeIDs))
	for _, mid := range scopeIDs {
		mi, hasMap := maps[mid]
		acts := gfaByMap[mid]
		var mins, maxs, players []*int64
		for _, a := range acts {
			mins = append(mins, a.MinLevel)
			maxs = append(maxs, a.MaxLevelSuggestion)
			players = append(players, a.MaxPlayers)
		}

		dr := DungeonRow{
			MapID:                 mid,
			Encounters:            encByMap[mid],
			GroupFinderActivities: acts,
			MinLevel:              agreedInt64(mins),
			MaxLevelSuggestion:    agreedInt64(maxs),
			MaxPlayers:            agreedInt64(players),
			DungeonZones:          dzones[mid],
		}
		if ent, ok := entrances[mid]; ok {
			e := ent
			dr.Entrance = &e
		}
		if hasMap {
			dr.Name = mi.name
			it := mi.itype
			dr.InstanceTypeID = &it
			dr.InstanceType = instanceTypeWord(it)
			if mi.areaID > 0 {
				zid := mi.areaID
				dr.ZoneID = &zid
				dr.ZoneName = areaNames[zid]
			}
		}
		out = append(out, dr)
	}
	return out, nil
}

// ToStatements converts dungeon rows into canonical Wikibase statements.
func ToStatements(rows []DungeonRow, targetBuild string) ([]oracle2.StatementInput, error) {
	stmts := make([]oracle2.StatementInput, 0, len(rows)*10)
	add := func(eid, prop string, val any, layer, src, commit string) error {
		if val == nil {
			return nil
		}
		vj, err := pipeline.CanonJSON(val)
		if err != nil {
			return err
		}
		stmts = append(stmts, oracle2.StatementInput{
			GUID:         fmt.Sprintf("dungeon:%s:%s:1", eid, prop),
			Kind:         "dungeon",
			EntityID:     eid,
			Property:     prop,
			ValueJSON:    vj,
			Rank:         "normal",
			Layer:        layer,
			Source:       src,
			SourceCommit: commit,
			TargetBuild:  dungeonBuildForLayer(layer, targetBuild),
		})
		return nil
	}

	for _, d := range rows {
		eid := strconv.FormatInt(d.MapID, 10)
		if d.Name != "" {
			if err := add(eid, "name", d.Name, "client", "client:Map.MapName_lang", ""); err != nil {
				return nil, err
			}
		}
		if d.InstanceType != "" {
			if err := add(eid, "instance_type", d.InstanceType, "client", "client:Map.InstanceType", ""); err != nil {
				return nil, err
			}
		}
		if d.InstanceTypeID != nil {
			if err := add(eid, "instance_type_id", *d.InstanceTypeID, "client", "client:Map.InstanceType", ""); err != nil {
				return nil, err
			}
		}
		if d.ZoneID != nil {
			if err := add(eid, "zone_id", *d.ZoneID, "client", "client:Map.AreaTableID", ""); err != nil {
				return nil, err
			}
		}
		if d.ZoneName != "" {
			if err := add(eid, "zone_name", d.ZoneName, "client", "client:AreaTable.AreaName_lang", ""); err != nil {
				return nil, err
			}
		}
		if len(d.Encounters) > 0 {
			if err := add(eid, "encounters", d.Encounters, "client", "client:DungeonEncounter", ""); err != nil {
				return nil, err
			}
			if err := add(eid, "encounter_count", len(d.Encounters), "client", "client:DungeonEncounter", ""); err != nil {
				return nil, err
			}
		}
		if len(d.GroupFinderActivities) > 0 {
			if err := add(eid, "group_finder_activities", d.GroupFinderActivities, "client", "client:GroupFinderActivity", ""); err != nil {
				return nil, err
			}
		}
		if d.MinLevel != nil {
			if err := add(eid, "min_level", *d.MinLevel, "client", "client:GroupFinderActivity.MinLevel", ""); err != nil {
				return nil, err
			}
		}
		if d.MaxLevelSuggestion != nil {
			if err := add(eid, "max_level_suggestion", *d.MaxLevelSuggestion, "client", "client:GroupFinderActivity.MaxLevelSuggestion", ""); err != nil {
				return nil, err
			}
		}
		if d.MaxPlayers != nil {
			if err := add(eid, "max_players", *d.MaxPlayers, "client", "client:GroupFinderActivity.MaxPlayers", ""); err != nil {
				return nil, err
			}
		}
		if d.Entrance != nil {
			if err := add(eid, "entrance", d.Entrance, cjber.Layer, "cjber/tweaks-forever", cjber.TweaksCommit); err != nil {
				return nil, err
			}
		}
		if len(d.DungeonZones) > 0 {
			if err := add(eid, "dungeon_zones", d.DungeonZones, cjber.Layer, "cjber/tweaks-forever", cjber.TweaksCommit); err != nil {
				return nil, err
			}
		}
	}
	return stmts, nil
}
