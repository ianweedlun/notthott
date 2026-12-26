// Package client reads the pinned client export SQLite (wowf-<build>.sqlite) read-only.
package client

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

const DefaultClientDB = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"

// ItemSparseRow holds client ItemSparse fields.
type ItemSparseRow struct {
	ID               int64
	DisplayLang      *string
	DescriptionLang  *string
	OverallQualityID *int64
	ItemLevel        *int64
	RequiredLevel    *int64
	InventoryType    *int64
	SellPrice        *int64
	BuyPrice         *int64
}

// TaxiNodeRow holds one client TaxiNodes row.
type TaxiNodeRow struct {
	ID          int64
	Name        *string
	X           *float64
	Y           *float64
	ContinentID *int64
}

// TaxiPathRow holds one client TaxiPath row.
type TaxiPathRow struct {
	ID   int64
	From int64
	To   int64
	Cost *int64
}

// TaxiPathPoint holds one client TaxiPathNode row.
type TaxiPathPoint struct {
	NodeIndex int64   `json:"node_index"`
	Map       int64   `json:"map"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Z         float64 `json:"z"`
}

// Data holds all client tables needed by oracle synthesis.
type Data struct {
	Build         string
	ItemSparse    map[int64]ItemSparseRow
	ItemIcons     map[int64]int64    // Item.ID -> IconFileDataID (non-null)
	ItemClass     map[int64][2]int64 // Item.ID -> [ClassID, SubclassID]
	AreaIDs       map[int64]bool
	AreaNames     map[int64]string
	AreaZoneNames map[int64]string
	AreaParents   map[int64]int64
	AreaExplLvl   map[int64]int64
	// AreaMapInstanceType maps AreaTable.ID -> Map.InstanceType of its ContinentID
	// (-1 when ContinentID has no Map row or NULL InstanceType; 0 = open-world).
	AreaMapInstanceType map[int64]int
	UIMapToArea         map[int64]int64
	QuestSorts          map[int64]string
	Creatures           map[int64]string
	CreatureDiff        map[int64][2]int64
	GameObjects         map[int64]string
	TaxiNodes           map[int64]TaxiNodeRow
	TaxiPaths           []TaxiPathRow
	TaxiPathPoints      map[int64][]TaxiPathPoint
	TaxiZoneByHead      map[string]int64
	ItemAllowableClass  map[int64]int64 // ItemSparse.ID -> raw signed AllowableClass mask (-1 = unrestricted)
}

// Load reads the pinned client export SQLite read-only.
func Load(dbPath string) (*Data, error) {
	if dbPath == "" {
		dbPath = DefaultClientDB
	}
	db, err := sql.Open("sqlite", dbPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client db: %w", err)
	}
	defer db.Close()

	d := &Data{
		ItemSparse:          make(map[int64]ItemSparseRow),
		ItemIcons:           make(map[int64]int64),
		ItemClass:           make(map[int64][2]int64),
		AreaIDs:             make(map[int64]bool),
		AreaNames:           make(map[int64]string),
		AreaZoneNames:       make(map[int64]string),
		AreaParents:         make(map[int64]int64),
		AreaExplLvl:         make(map[int64]int64),
		AreaMapInstanceType: make(map[int64]int),
		UIMapToArea:         make(map[int64]int64),
		QuestSorts:          make(map[int64]string),
		Creatures:           make(map[int64]string),
		CreatureDiff:        make(map[int64][2]int64),
		GameObjects:         make(map[int64]string),
		TaxiNodes:           make(map[int64]TaxiNodeRow),
		TaxiPathPoints:      make(map[int64][]TaxiPathPoint),
		TaxiZoneByHead:      make(map[string]int64),
	}

	var build sql.NullString
	if err := db.QueryRow(`SELECT value FROM _meta WHERE key = 'build_version'`).Scan(&build); err == nil && build.Valid {
		d.Build = build.String
	}

	// ItemSparse
	rows, err := db.Query(`SELECT ID, Display_lang, Description_lang, OverallQualityID, ItemLevel, RequiredLevel, InventoryType, SellPrice, BuyPrice FROM ItemSparse`)
	if err != nil {
		return nil, fmt.Errorf("query ItemSparse: %w", err)
	}
	for rows.Next() {
		var r ItemSparseRow
		var disp, desc sql.NullString
		var qual, ilvl, rlvl, inv, sell, buy sql.NullInt64
		if err := rows.Scan(&r.ID, &disp, &desc, &qual, &ilvl, &rlvl, &inv, &sell, &buy); err != nil {
			rows.Close()
			return nil, err
		}
		if disp.Valid {
			s := disp.String
			r.DisplayLang = &s
		}
		if desc.Valid {
			s := desc.String
			r.DescriptionLang = &s
		}
		if qual.Valid {
			v := qual.Int64
			r.OverallQualityID = &v
		}
		if ilvl.Valid {
			v := ilvl.Int64
			r.ItemLevel = &v
		}
		if rlvl.Valid {
			v := rlvl.Int64
			r.RequiredLevel = &v
		}
		if inv.Valid {
			v := inv.Int64
			r.InventoryType = &v
		}
		if sell.Valid {
			v := sell.Int64
			r.SellPrice = &v
		}
		if buy.Valid {
			v := buy.Int64
			r.BuyPrice = &v
		}
		d.ItemSparse[r.ID] = r
	}
	rows.Close()

	// Item (IconFileDataID, ClassID, SubclassID)
	rows, err = db.Query(`SELECT ID, IconFileDataID, ClassID, SubclassID FROM Item`)
	if err != nil {
		return nil, fmt.Errorf("query Item: %w", err)
	}
	for rows.Next() {
		var id int64
		var icon, classID, subClassID sql.NullInt64
		if err := rows.Scan(&id, &icon, &classID, &subClassID); err != nil {
			rows.Close()
			return nil, err
		}
		if icon.Valid {
			d.ItemIcons[id] = icon.Int64
		}
		if classID.Valid && subClassID.Valid {
			d.ItemClass[id] = [2]int64{classID.Int64, subClassID.Int64}
		}
	}
	rows.Close()

	// AreaTable
	rows, err = db.Query(`SELECT ID, AreaName_lang, ZoneName, ParentAreaID, ExplorationLevel FROM AreaTable`)
	if err != nil {
		return nil, fmt.Errorf("query AreaTable: %w", err)
	}
	for rows.Next() {
		var id int64
		var name, zoneName sql.NullString
		var parent, expl sql.NullInt64
		if err := rows.Scan(&id, &name, &zoneName, &parent, &expl); err != nil {
			rows.Close()
			return nil, err
		}
		d.AreaIDs[id] = true
		if name.Valid {
			d.AreaNames[id] = name.String
		}
		if zoneName.Valid && zoneName.String != "" {
			d.AreaZoneNames[id] = zoneName.String
		}
		if parent.Valid && parent.Int64 != 0 {
			d.AreaParents[id] = parent.Int64
		}
		if expl.Valid && expl.Int64 > 0 {
			d.AreaExplLvl[id] = expl.Int64
		}
	}
	rows.Close()

	// AreaMapInstanceType (AreaTable.ContinentID -> Map.InstanceType; -1 = missing map)
	mrows, err := db.Query(`SELECT a.ID, COALESCE(m.InstanceType, -1) FROM AreaTable a LEFT JOIN Map m ON m.ID = a.ContinentID ORDER BY a.ID`)
	if err != nil {
		return nil, fmt.Errorf("query AreaTable/Map InstanceType: %w", err)
	}
	for mrows.Next() {
		var aid int64
		var itype int
		if err := mrows.Scan(&aid, &itype); err != nil {
			mrows.Close()
			return nil, err
		}
		d.AreaMapInstanceType[aid] = itype
	}
	mrows.Close()

	// TaxiNodes, TaxiPath, TaxiPathNode (client flight geometry)
	if rows, err = db.Query(`SELECT ID, Name_lang, Pos_0, Pos_1, ContinentID FROM TaxiNodes ORDER BY ID`); err == nil {
		for rows.Next() {
			var n TaxiNodeRow
			var name sql.NullString
			var x, y sql.NullFloat64
			var contInt sql.NullInt64
			if err := rows.Scan(&n.ID, &name, &x, &y, &contInt); err != nil {
				continue
			}
			if name.Valid {
				s := name.String
				n.Name = &s
			}
			if x.Valid {
				v := x.Float64
				n.X = &v
			}
			if y.Valid {
				v := y.Float64
				n.Y = &v
			}
			if contInt.Valid {
				v := contInt.Int64
				n.ContinentID = &v
			}
			d.TaxiNodes[n.ID] = n
		}
		rows.Close()
	}
	if rows, err = db.Query(`SELECT ID, FromTaxiNode, ToTaxiNode, Cost FROM TaxiPath ORDER BY ID`); err == nil {
		for rows.Next() {
			var p TaxiPathRow
			var from, to, cost sql.NullInt64
			if err := rows.Scan(&p.ID, &from, &to, &cost); err != nil {
				continue
			}
			if !from.Valid || !to.Valid {
				continue
			}
			p.From, p.To = from.Int64, to.Int64
			if cost.Valid {
				v := cost.Int64
				p.Cost = &v
			}
			d.TaxiPaths = append(d.TaxiPaths, p)
		}
		rows.Close()
	}
	if rows, err = db.Query(`SELECT PathID, NodeIndex, ContinentID, Loc_0, Loc_1, Loc_2 FROM TaxiPathNode ORDER BY PathID, NodeIndex, ID`); err == nil {
		for rows.Next() {
			var pathID, nodeIndex, continent sql.NullInt64
			var x, y, z sql.NullFloat64
			if err := rows.Scan(&pathID, &nodeIndex, &continent, &x, &y, &z); err != nil {
				continue
			}
			if !pathID.Valid {
				continue
			}
			pt := TaxiPathPoint{NodeIndex: nodeIndex.Int64, Map: continent.Int64, X: x.Float64, Y: y.Float64, Z: z.Float64}
			d.TaxiPathPoints[pathID.Int64] = append(d.TaxiPathPoints[pathID.Int64], pt)
		}
		rows.Close()
	}

	// UiMapAssignment (first AreaID > 0 per UiMapID ordered by OrderIndex, ID)
	if rows, err = db.Query(`SELECT UiMapID, AreaID FROM UiMapAssignment WHERE AreaID > 0 ORDER BY OrderIndex, ID`); err == nil {
		for rows.Next() {
			var uiMapID, areaID int64
			if err := rows.Scan(&uiMapID, &areaID); err == nil {
				if _, exists := d.UIMapToArea[uiMapID]; !exists {
					d.UIMapToArea[uiMapID] = areaID
				}
			}
		}
		rows.Close()
	}

	// Taxi head-name attribution: the held query joins UiMapAssignment a to
	// AreaTable z ON z.ID = a.UiMapID WHERE z.ZoneName = head LIMIT 1.
	if rows, err = db.Query(`SELECT UiMapID FROM UiMapAssignment ORDER BY ID`); err == nil {
		for rows.Next() {
			var uiMapID int64
			if err := rows.Scan(&uiMapID); err == nil {
				if zn, ok := d.AreaZoneNames[uiMapID]; ok && zn != "" {
					if _, exists := d.TaxiZoneByHead[zn]; !exists {
						d.TaxiZoneByHead[zn] = uiMapID
					}
				}
			}
		}
		rows.Close()
	}

	// QuestSort
	rows, err = db.Query(`SELECT ID, SortName_lang FROM QuestSort WHERE SortName_lang IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("query QuestSort: %w", err)
	}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return nil, err
		}
		d.QuestSorts[id] = name
	}
	rows.Close()

	// Creature
	rows, err = db.Query(`SELECT ID, Name_lang FROM Creature WHERE Name_lang IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("query Creature: %w", err)
	}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return nil, err
		}
		d.Creatures[id] = name
	}
	rows.Close()

	// CreatureDifficulty (optional)
	if rows, err = db.Query(`SELECT CreatureID, MinLevel, MaxLevel FROM CreatureDifficulty ORDER BY ID`); err == nil {
		for rows.Next() {
			var id int64
			var minL, maxL sql.NullInt64
			if err := rows.Scan(&id, &minL, &maxL); err == nil && minL.Valid && maxL.Valid && minL.Int64 != 0 && maxL.Int64 != 0 {
				d.CreatureDiff[id] = [2]int64{minL.Int64, maxL.Int64}
			}
		}
		rows.Close()
	}

	// GameObjects
	if rows, err = db.Query(`SELECT ID, Name_lang FROM GameObjects WHERE Name_lang IS NOT NULL`); err == nil {
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err == nil {
				d.GameObjects[id] = name
			}
		}
		rows.Close()
	}

	if d.ItemAllowableClass, err = loadAllowableClass(db); err != nil {
		return nil, err
	}

	return d, nil
}
