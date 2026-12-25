// Package zone synthesizes canonical zone entities and statements from the
// pinned client export (AreaTable, QuestSort, UiMapAssignment, UiMap, Map) and
// held oracle_zone_levels.
package zone

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "modernc.org/sqlite"
)

const (
	DefaultClientDB  = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	DefaultOracleV14 = "/home/ian/notthott-data/oracle-v1.4-2026-12-23.sqlite"
	DefaultBuild     = "1.60.1.71619"
	TestDungeonMapID = 13
	LayerClient      = "client"
	LayerZoneLevels  = "oracle:zone_levels"
)

var instanceTypeWords = map[int64]string{
	0: "none",
	1: "dungeon",
	2: "raid",
	3: "pvp",
}

// Options configures zone statement synthesis.
type Options struct {
	ClientDB    string
	OracleV14DB string
	TargetBuild string
}

// DungeonRef is a dungeon linked to a zone via Map.AreaTableID.
type DungeonRef struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	InstanceType string `json:"instance_type"`
}

// LevelRange is the derived level range from oracle_zone_levels.
type LevelRange struct {
	Min          int64  `json:"min"`
	Max          int64  `json:"max"`
	Method       string `json:"method"`
	Derivation   string `json:"derivation"`
	Label        string `json:"label"`
	Tier         string `json:"tier"`
	Formula      string `json:"formula"`
	SampleN      int64  `json:"sample_n"`
	Attribution  string `json:"attribution"`
	SourceBuild  string `json:"source_build"`
	RulesVersion string `json:"rules_version"`
}

type areaRow struct {
	ID               int64
	Name             string
	HasName          bool
	ZoneName         string
	HasZoneName      bool
	ParentAreaID     int64
	ContinentID      int64
	AreaBit          int64
	FactionGroupMask int64
	Flags1           int64
}

// BuildStatements reads the pinned client and oracle_zone_levels SQLite sources
// and returns canonical Wikibase statements for kind='zone'.
func BuildStatements(opts Options) ([]oracle2.StatementInput, error) {
	clientPath := opts.ClientDB
	if clientPath == "" {
		clientPath = DefaultClientDB
	}
	oraclePath := opts.OracleV14DB
	if oraclePath == "" {
		oraclePath = DefaultOracleV14
	}
	targetBuild := opts.TargetBuild
	if targetBuild == "" {
		targetBuild = DefaultBuild
	}

	cdb, err := sql.Open("sqlite", clientPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client db: %w", err)
	}
	defer cdb.Close()

	// 1. AreaTable
	areas := make(map[int64]areaRow)
	var areaIDs []int64
	rows, err := cdb.Query(`SELECT ID, AreaName_lang, ZoneName, ParentAreaID, ContinentID, AreaBit, FactionGroupMask, Flags_1 FROM AreaTable ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query AreaTable: %w", err)
	}
	for rows.Next() {
		var r areaRow
		var name, zoneName sql.NullString
		var parent, cont, bit, fmask, flags1 sql.NullInt64
		if err := rows.Scan(&r.ID, &name, &zoneName, &parent, &cont, &bit, &fmask, &flags1); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan AreaTable: %w", err)
		}
		if name.Valid && name.String != "" {
			r.Name = name.String
			r.HasName = true
		}
		if zoneName.Valid && zoneName.String != "" {
			r.ZoneName = zoneName.String
			r.HasZoneName = true
		}
		if parent.Valid {
			r.ParentAreaID = parent.Int64
		}
		if cont.Valid {
			r.ContinentID = cont.Int64
		}
		if bit.Valid {
			r.AreaBit = bit.Int64
		}
		if fmask.Valid {
			r.FactionGroupMask = fmask.Int64
		}
		if flags1.Valid {
			r.Flags1 = flags1.Int64
		}
		areas[r.ID] = r
		areaIDs = append(areaIDs, r.ID)
	}
	rows.Close()

	// 2. UiMapAssignment: first UiMapID per AreaID ordered by ID ASC, with the
	// rotated-frame region box (Region_0..4 = minX, minY, maxX, maxY) the ask
	// map/route views project world coordinates through.
	type uiAssignment struct {
		uiMapID        int64
		r0, r1, r3, r4 float64
	}
	areaToUIMap := make(map[int64]uiAssignment)
	if uRows, err := cdb.Query(`SELECT AreaID, UiMapID, Region_0, Region_1, Region_3, Region_4 FROM UiMapAssignment ORDER BY ID ASC`); err == nil {
		for uRows.Next() {
			var aid int64
			var a uiAssignment
			if err := uRows.Scan(&aid, &a.uiMapID, &a.r0, &a.r1, &a.r3, &a.r4); err == nil {
				if _, exists := areaToUIMap[aid]; !exists {
					areaToUIMap[aid] = a
				}
			}
		}
		uRows.Close()
	}

	// 3. UiMap names and parent ids
	uiMapNames := make(map[int64]string)
	uiMapParents := make(map[int64]int64)
	if mRows, err := cdb.Query(`SELECT ID, Name_lang, ParentUiMapID FROM UiMap`); err == nil {
		for mRows.Next() {
			var uid int64
			var name sql.NullString
			var parent sql.NullInt64
			if err := mRows.Scan(&uid, &name, &parent); err == nil {
				if name.Valid {
					uiMapNames[uid] = name.String
				}
				if parent.Valid {
					uiMapParents[uid] = parent.Int64
				}
			}
		}
		mRows.Close()
	}

	// 3b. Continent UiMap assignment (AreaID 0): the continent frame a flight
	// route is projected onto. Prefer the Azeroth-parented continent map.
	type continentAssignment struct {
		uiMapID int64
		r0, r1  float64
		r3, r4  float64
	}
	continentMaps := make(map[int64]continentAssignment)
	loadContinentMaps := func(query string) {
		if cRows, err := cdb.Query(query); err == nil {
			for cRows.Next() {
				var mapID int64
				var a continentAssignment
				if err := cRows.Scan(&mapID, &a.uiMapID, &a.r0, &a.r1, &a.r3, &a.r4); err == nil {
					if _, exists := continentMaps[mapID]; !exists {
						continentMaps[mapID] = a
					}
				}
			}
			cRows.Close()
		}
	}
	loadContinentMaps(`SELECT a.MapID, a.UiMapID, a.Region_0, a.Region_1, a.Region_3, a.Region_4
		FROM UiMapAssignment a JOIN UiMap u ON u.ID = a.UiMapID
		WHERE a.AreaID = 0 AND u.ParentUiMapID = 947
		ORDER BY a.MapID, a.UiMapID`)
	loadContinentMaps(`SELECT MapID, UiMapID, Region_0, Region_1, Region_3, Region_4
		FROM UiMapAssignment WHERE AreaID = 0
		ORDER BY MapID, UiMapID`)

	// 4. Dungeons per zone (Map.AreaTableID joined with DungeonEncounter)
	dungeonsByZone := make(map[int64][]DungeonRef)
	if dRows, err := cdb.Query(`
		SELECT m.ID, m.MapName_lang, m.InstanceType, m.AreaTableID
		FROM Map m
		WHERE m.InstanceType IN (1, 2)
		  AND m.ID != ?
		  AND m.AreaTableID > 0
		  AND EXISTS (SELECT 1 FROM DungeonEncounter e WHERE e.MapID = m.ID)
		ORDER BY m.MapName_lang, m.ID`, TestDungeonMapID); err == nil {
		for dRows.Next() {
			var id, itype, areaID int64
			var name sql.NullString
			if err := dRows.Scan(&id, &name, &itype, &areaID); err == nil {
				tw := instanceTypeWords[itype]
				if tw == "" {
					tw = "unknown"
				}
				dungeonsByZone[areaID] = append(dungeonsByZone[areaID], DungeonRef{
					ID:           id,
					Name:         name.String,
					InstanceType: tw,
				})
			}
		}
		dRows.Close()
	}

	// 5. QuestSort (negative zone IDs)
	type questSortRow struct {
		ID   int64
		Name string
	}
	var questSorts []questSortRow
	if qRows, err := cdb.Query(`SELECT ID, SortName_lang FROM QuestSort WHERE SortName_lang IS NOT NULL AND SortName_lang != '' ORDER BY ID ASC`); err == nil {
		for qRows.Next() {
			var id int64
			var name string
			if err := qRows.Scan(&id, &name); err == nil {
				questSorts = append(questSorts, questSortRow{ID: id, Name: name})
			}
		}
		qRows.Close()
	}

	// 6. oracle_zone_levels from held oracle v1.4 SQLite (if present)
	zoneLevels := make(map[int64]LevelRange)
	if _, statErr := os.Stat(oraclePath); statErr == nil {
		if odb, err := sql.Open("sqlite", oraclePath+"?mode=ro"); err == nil {
			if lRows, err := odb.Query(`
				SELECT area_id, min_level, max_level, method, derivation, label,
				       tier, formula, sample_n, attribution, source_build, rules_version
				FROM oracle_zone_levels`); err == nil {
				for lRows.Next() {
					var aid int64
					var lr LevelRange
					if err := lRows.Scan(&aid, &lr.Min, &lr.Max, &lr.Method, &lr.Derivation,
						&lr.Label, &lr.Tier, &lr.Formula, &lr.SampleN, &lr.Attribution,
						&lr.SourceBuild, &lr.RulesVersion); err == nil {
						zoneLevels[aid] = lr
					}
				}
				lRows.Close()
			}
			odb.Close()
		}
	}

	var stmts []oracle2.StatementInput
	addStmt := func(id int64, prop string, val any, layer, src string) error {
		if val == nil {
			return nil
		}
		vj, err := pipeline.CanonJSON(val)
		if err != nil {
			return err
		}
		eid := strconv.FormatInt(id, 10)
		var srcArg any
		if src != "" {
			srcArg = src
		}
		stmts = append(stmts, oracle2.StatementInput{
			GUID:        fmt.Sprintf("zone:%s:%s:1", eid, prop),
			Kind:        "zone",
			EntityID:    eid,
			Property:    prop,
			ValueJSON:   vj,
			Rank:        "normal",
			Layer:       layer,
			Source:      srcArg,
			TargetBuild: targetBuild,
		})
		return nil
	}

	sort.Slice(areaIDs, func(i, j int) bool { return areaIDs[i] < areaIDs[j] })
	for _, aid := range areaIDs {
		a := areas[aid]
		if a.HasName {
			if err := addStmt(aid, "name", a.Name, LayerClient, "client:AreaTable.AreaName_lang"); err != nil {
				return nil, err
			}
		}
		if a.HasZoneName {
			if err := addStmt(aid, "zone_name", a.ZoneName, LayerClient, "client:AreaTable.ZoneName"); err != nil {
				return nil, err
			}
		}
		_ = addStmt(aid, "parent_area_id", a.ParentAreaID, LayerClient, "client:AreaTable.ParentAreaID")
		_ = addStmt(aid, "continent_id", a.ContinentID, LayerClient, "client:AreaTable.ContinentID")
		_ = addStmt(aid, "area_bit", a.AreaBit, LayerClient, "client:AreaTable.AreaBit")
		_ = addStmt(aid, "faction_group_mask", a.FactionGroupMask, LayerClient, "client:AreaTable.FactionGroupMask")
		_ = addStmt(aid, "flags_1", a.Flags1, LayerClient, "client:AreaTable.Flags_1")

		// Resolve UiMapAssignment directly or via ParentAreaID chain
		var uiMapID, assignAreaID int64
		var assign uiAssignment
		foundUIMap := false
		seen := map[int64]bool{aid: true}
		cur := aid
		for {
			if found, ok := areaToUIMap[cur]; ok {
				uiMapID = found.uiMapID
				assign = found
				assignAreaID = cur
				foundUIMap = true
				break
			}
			p := areas[cur].ParentAreaID
			if p == 0 || seen[p] {
				break
			}
			seen[p] = true
			cur = p
		}

		if foundUIMap {
			_ = addStmt(aid, "state", "ok", LayerClient, "client:UiMapAssignment.UiMapID")
			_ = addStmt(aid, "uimap_id", uiMapID, LayerClient, "client:UiMapAssignment.UiMapID")
			uName := uiMapNames[uiMapID]
			if uName == "" {
				uName = a.Name
			}
			if uName != "" {
				_ = addStmt(aid, "uimap_name", uName, LayerClient, "client:UiMap.Name_lang")
			}
			_ = addStmt(aid, "assignment_area_id", assignAreaID, LayerClient, "client:UiMapAssignment.AreaID")
			_ = addStmt(aid, "region_0", assign.r0, LayerClient, "client:UiMapAssignment.Region_0")
			_ = addStmt(aid, "region_1", assign.r1, LayerClient, "client:UiMapAssignment.Region_1")
			_ = addStmt(aid, "region_3", assign.r3, LayerClient, "client:UiMapAssignment.Region_3")
			_ = addStmt(aid, "region_4", assign.r4, LayerClient, "client:UiMapAssignment.Region_4")
			if parentUI, ok := uiMapParents[uiMapID]; ok && parentUI > 0 {
				_ = addStmt(aid, "parent_uimap_id", parentUI, LayerClient, "client:UiMap.ParentUiMapID")
			}
			// Top-level zones also carry their continent's UiMap frame so the
			// flight-route view can project TaxiPathNode coordinates without a
			// separate continent kind.
			if a.ParentAreaID == 0 {
				if cm, ok := continentMaps[a.ContinentID]; ok {
					_ = addStmt(aid, "continent_uimap_id", cm.uiMapID, LayerClient, "client:UiMapAssignment.AreaID=0")
					if cmName := uiMapNames[cm.uiMapID]; cmName != "" {
						_ = addStmt(aid, "continent_uimap_name", cmName, LayerClient, "client:UiMap.Name_lang")
					}
					_ = addStmt(aid, "continent_region_0", cm.r0, LayerClient, "client:UiMapAssignment.Region_0")
					_ = addStmt(aid, "continent_region_1", cm.r1, LayerClient, "client:UiMapAssignment.Region_1")
					_ = addStmt(aid, "continent_region_3", cm.r3, LayerClient, "client:UiMapAssignment.Region_3")
					_ = addStmt(aid, "continent_region_4", cm.r4, LayerClient, "client:UiMapAssignment.Region_4")
				}
			}
		} else {
			_ = addStmt(aid, "state", "no_uimap", LayerClient, "client:UiMapAssignment.UiMapID")
		}

		if dList := dungeonsByZone[aid]; len(dList) > 0 {
			_ = addStmt(aid, "dungeons", dList, LayerClient, "client:Map.AreaTableID")
		}

		if lr, ok := zoneLevels[aid]; ok {
			_ = addStmt(aid, "level_range", lr, LayerZoneLevels, "oracle:zone_levels."+lr.Method)
		}
	}

	// Negative QuestSort IDs
	for _, qs := range questSorts {
		negID := -qs.ID
		_ = addStmt(negID, "name", qs.Name, LayerClient, "client:QuestSort.SortName_lang")
		_ = addStmt(negID, "state", "quest_sort", LayerClient, "client:QuestSort.SortName_lang")
	}

	return stmts, nil
}

// ImportPG builds zone statements and upserts them directly into PostgreSQL.
func ImportPG(ctx context.Context, pool *pgxpool.Pool, opts Options) (int64, error) {
	stmts, err := BuildStatements(opts)
	if err != nil {
		return 0, err
	}
	return oracle2.UpsertLayerStatements(ctx, pool, LayerZoneLevels, stmts)
}
