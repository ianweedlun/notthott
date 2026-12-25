// Package client reads the pinned client export SQLite (wowf-<build>.sqlite) read-only.
package client

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

const DefaultClientDB = "/home/ian/notthott-data/wowf-1.60.1.71542.sqlite"

// ItemSparseRow holds client ItemSparse fields.
type ItemSparseRow struct {
	ID               int64
	DisplayLang      *string
	OverallQualityID *int64
	ItemLevel        *int64
	RequiredLevel    *int64
	InventoryType    *int64
	SellPrice        *int64
	BuyPrice         *int64
}

// Data holds all client tables needed by oracle synthesis.
type Data struct {
	Build        string
	ItemSparse   map[int64]ItemSparseRow
	ItemIcons    map[int64]int64 // Item.ID -> IconFileDataID (non-null)
	AreaIDs      map[int64]bool
	AreaNames    map[int64]string
	AreaParents  map[int64]int64
	AreaExplLvl  map[int64]int64
	UIMapToArea  map[int64]int64
	QuestSorts   map[int64]string
	Creatures    map[int64]string
	CreatureDiff map[int64][2]int64
	GameObjects  map[int64]string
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
		ItemSparse:   make(map[int64]ItemSparseRow),
		ItemIcons:    make(map[int64]int64),
		AreaIDs:      make(map[int64]bool),
		AreaNames:    make(map[int64]string),
		AreaParents:  make(map[int64]int64),
		AreaExplLvl:  make(map[int64]int64),
		UIMapToArea:  make(map[int64]int64),
		QuestSorts:   make(map[int64]string),
		Creatures:    make(map[int64]string),
		CreatureDiff: make(map[int64][2]int64),
		GameObjects:  make(map[int64]string),
	}

	var build sql.NullString
	if err := db.QueryRow(`SELECT value FROM _meta WHERE key = 'build_version'`).Scan(&build); err == nil && build.Valid {
		d.Build = build.String
	}

	// ItemSparse
	rows, err := db.Query(`SELECT ID, Display_lang, OverallQualityID, ItemLevel, RequiredLevel, InventoryType, SellPrice, BuyPrice FROM ItemSparse`)
	if err != nil {
		return nil, fmt.Errorf("query ItemSparse: %w", err)
	}
	for rows.Next() {
		var r ItemSparseRow
		var disp sql.NullString
		var qual, ilvl, rlvl, inv, sell, buy sql.NullInt64
		if err := rows.Scan(&r.ID, &disp, &qual, &ilvl, &rlvl, &inv, &sell, &buy); err != nil {
			rows.Close()
			return nil, err
		}
		if disp.Valid {
			s := disp.String
			r.DisplayLang = &s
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

	// Item (IconFileDataID)
	rows, err = db.Query(`SELECT ID, IconFileDataID FROM Item WHERE IconFileDataID IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("query Item: %w", err)
	}
	for rows.Next() {
		var id, icon int64
		if err := rows.Scan(&id, &icon); err != nil {
			rows.Close()
			return nil, err
		}
		d.ItemIcons[id] = icon
	}
	rows.Close()

	// AreaTable
	rows, err = db.Query(`SELECT ID, AreaName_lang, ParentAreaID, ExplorationLevel FROM AreaTable`)
	if err != nil {
		return nil, fmt.Errorf("query AreaTable: %w", err)
	}
	for rows.Next() {
		var id int64
		var name sql.NullString
		var parent, expl sql.NullInt64
		if err := rows.Scan(&id, &name, &parent, &expl); err != nil {
			rows.Close()
			return nil, err
		}
		d.AreaIDs[id] = true
		if name.Valid {
			d.AreaNames[id] = name.String
		}
		if parent.Valid && parent.Int64 != 0 {
			d.AreaParents[id] = parent.Int64
		}
		if expl.Valid && expl.Int64 > 0 {
			d.AreaExplLvl[id] = expl.Int64
		}
	}
	rows.Close()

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
	if rows, err = db.Query(`SELECT ID, MinLevel, MaxLevel FROM CreatureDifficulty`); err == nil {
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

	return d, nil
}
