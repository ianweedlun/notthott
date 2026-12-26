package client

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestLoadCreatureDifficultyKeyedByCreatureID(t *testing.T) {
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
		`CREATE TABLE CreatureDifficulty (ID INTEGER PRIMARY KEY, MinLevel INTEGER, MaxLevel INTEGER, CreatureID INTEGER);`,
		`INSERT INTO CreatureDifficulty (ID, MinLevel, MaxLevel, CreatureID) VALUES
			(95520, 1, 90, 95216),
			(10, 5, 5, 20),
			(30, 0, 50, 30),
			(40, NULL, 50, 40),
			(50, 20, 0, 50);`,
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
	if got := d.CreatureDiff[95216]; got != [2]int64{1, 90} {
		t.Errorf("CreatureDiff[95216] = %v, want [1 90]", got)
	}
	if got := d.CreatureDiff[20]; got != [2]int64{5, 5} {
		t.Errorf("CreatureDiff[20] = %v, want [5 5]", got)
	}
	for _, wrongKey := range []int64{95520, 10} {
		if v, ok := d.CreatureDiff[wrongKey]; ok {
			t.Errorf("CreatureDiff must not be keyed by row ID %d (got %v)", wrongKey, v)
		}
	}
	for _, skipped := range []int64{30, 40, 50} {
		if v, ok := d.CreatureDiff[skipped]; ok {
			t.Errorf("zero/NULL level guard should skip CreatureID %d (got %v)", skipped, v)
		}
	}
	if len(d.CreatureDiff) != 2 {
		t.Errorf("len(CreatureDiff) = %d, want 2 (%v)", len(d.CreatureDiff), d.CreatureDiff)
	}
}
