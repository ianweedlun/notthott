package client

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestLoadAreaMapInstanceType(t *testing.T) {
	p := filepath.Join(t.TempDir(), "client.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatalf("open fixture sqlite: %v", err)
	}
	defer db.Close()

	stmts := []string{
		`CREATE TABLE ItemSparse (ID INTEGER PRIMARY KEY, Display_lang TEXT, Description_lang TEXT, OverallQualityID INTEGER, ItemLevel INTEGER, RequiredLevel INTEGER, InventoryType INTEGER, SellPrice INTEGER, BuyPrice INTEGER);`,
		`CREATE TABLE Item (ID INTEGER PRIMARY KEY, IconFileDataID INTEGER, ClassID INTEGER, SubclassID INTEGER);`,
		`CREATE TABLE AreaTable (ID INTEGER PRIMARY KEY, AreaName_lang TEXT, ZoneName TEXT, ParentAreaID INTEGER, ExplorationLevel INTEGER, ContinentID INTEGER);`,
		`CREATE TABLE Map (ID INTEGER PRIMARY KEY, InstanceType INTEGER);`,
		`CREATE TABLE QuestSort (ID INTEGER PRIMARY KEY, SortName_lang TEXT);`,
		`CREATE TABLE Creature (ID INTEGER PRIMARY KEY, Name_lang TEXT);`,
		`INSERT INTO Map (ID, InstanceType) VALUES (0, 0), (1, 1), (2832, 2), (8, 3), (99, NULL);`,
		`INSERT INTO AreaTable (ID, AreaName_lang, ParentAreaID, ExplorationLevel, ContinentID) VALUES
			(40, 'Westfall', 0, 10, 0),
			(16018, 'Raid Area', 0, 37, 2832),
			(501, 'Dungeon Area', 0, 20, 1),
			(502, 'Missing Map Area', 0, 15, 7777),
			(503, 'Null InstanceType Area', 0, 12, 99);`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}

	d, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := map[int64]int{
		40:    0,
		16018: 2,
		501:   1,
		502:   -1,
		503:   -1,
	}
	if len(d.AreaMapInstanceType) != len(want) {
		t.Errorf("len(AreaMapInstanceType) = %d, want %d", len(d.AreaMapInstanceType), len(want))
	}
	for aid, wit := range want {
		if got, ok := d.AreaMapInstanceType[aid]; !ok || got != wit {
			t.Errorf("AreaMapInstanceType[%d] = %d (ok=%v), want %d", aid, got, ok, wit)
		}
	}
}
