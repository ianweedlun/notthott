package client

import (
	"database/sql"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/pipeline/recipes"
	_ "modernc.org/sqlite"
)

var foreverClassesByID = map[int]string{
	1: "Warrior", 2: "Paladin", 3: "Hunter", 4: "Rogue", 5: "Priest",
	7: "Shaman", 8: "Mage", 9: "Warlock", 11: "Druid",
}

func TestLoadAllowableClassRawSignedAndDecode(t *testing.T) {
	p := filepath.Join(t.TempDir(), "client.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	stmts := []string{
		`CREATE TABLE ItemSparse (ID INTEGER PRIMARY KEY, Display_lang TEXT, Description_lang TEXT, OverallQualityID INTEGER, ItemLevel INTEGER, RequiredLevel INTEGER, InventoryType INTEGER, SellPrice INTEGER, BuyPrice INTEGER, AllowableClass INTEGER);`,
		`INSERT INTO ItemSparse (ID, Display_lang, AllowableClass) VALUES (22011, 'Beastmaster''s Bindings', -1), (2589, 'Linen Cloth', 32767), (25, 'Worn Shortsword', -1), (9001, 'Druid Only', 1024), (9002, 'Warrior Hunter', 5), (9003, 'Absent Bit6', 32);`,
		`CREATE TABLE Item (ID INTEGER PRIMARY KEY, IconFileDataID INTEGER, ClassID INTEGER, SubclassID INTEGER);`,
		`CREATE TABLE AreaTable (ID INTEGER PRIMARY KEY, AreaName_lang TEXT, ZoneName TEXT, ParentAreaID INTEGER, ExplorationLevel INTEGER, ContinentID INTEGER);`,
		`CREATE TABLE Map (ID INTEGER PRIMARY KEY, InstanceType INTEGER);`,
		`CREATE TABLE QuestSort (ID INTEGER PRIMARY KEY, SortName_lang TEXT);`,
		`CREATE TABLE Creature (ID INTEGER PRIMARY KEY, Name_lang TEXT);`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	db.Close()

	d, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := map[int64]int64{22011: -1, 2589: 32767, 25: -1, 9001: 1024, 9002: 5, 9003: 32}
	if !reflect.DeepEqual(d.ItemAllowableClass, want) {
		t.Fatalf("ItemAllowableClass = %#v, want %#v", d.ItemAllowableClass, want)
	}
	if d.ItemAllowableClass[22011] != -1 {
		t.Fatalf("AllowableClass -1 must stay signed -1, got %d", d.ItemAllowableClass[22011])
	}

	if got := recipes.DecodeClassMask(uint32(int32(d.ItemAllowableClass[22011])), foreverClassesByID); !reflect.DeepEqual(got, []string{"Warrior", "Paladin", "Hunter", "Rogue", "Priest", "Shaman", "Mage", "Warlock", "Druid"}) {
		t.Errorf("mask -1 decode = %v", got)
	}
	if got := recipes.DecodeClassMask(uint32(int32(d.ItemAllowableClass[2589])), foreverClassesByID); !reflect.DeepEqual(got, []string{"Warrior", "Paladin", "Hunter", "Rogue", "Priest", "Shaman", "Mage", "Warlock", "Druid"}) {
		t.Errorf("mask 32767 decode = %v", got)
	}
	if got := recipes.DecodeClassMask(uint32(int32(d.ItemAllowableClass[9001])), foreverClassesByID); !reflect.DeepEqual(got, []string{"Druid"}) {
		t.Errorf("mask 1024 decode = %v, want [Druid]", got)
	}
	if got := recipes.DecodeClassMask(uint32(int32(d.ItemAllowableClass[9002])), foreverClassesByID); !reflect.DeepEqual(got, []string{"Warrior", "Hunter"}) {
		t.Errorf("mask 5 decode = %v, want [Warrior Hunter]", got)
	}
	// Bit 5 (value 32) is class ID 6, which has no ChrClasses row in Forever.
	if got := recipes.DecodeClassMask(uint32(int32(d.ItemAllowableClass[9003])), foreverClassesByID); len(got) != 0 {
		t.Errorf("mask 32 decode = %v, want empty (class ID 6 absent)", got)
	}
}

func TestLoadAllowableClassOptionalColumn(t *testing.T) {
	p := filepath.Join(t.TempDir(), "client.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE ItemSparse (ID INTEGER PRIMARY KEY, Display_lang TEXT, Description_lang TEXT, OverallQualityID INTEGER, ItemLevel INTEGER, RequiredLevel INTEGER, InventoryType INTEGER, SellPrice INTEGER, BuyPrice INTEGER);`); err != nil {
		t.Fatalf("create ItemSparse: %v", err)
	}
	for _, s := range []string{
		`CREATE TABLE Item (ID INTEGER PRIMARY KEY, IconFileDataID INTEGER, ClassID INTEGER, SubclassID INTEGER);`,
		`CREATE TABLE AreaTable (ID INTEGER PRIMARY KEY, AreaName_lang TEXT, ZoneName TEXT, ParentAreaID INTEGER, ExplorationLevel INTEGER, ContinentID INTEGER);`,
		`CREATE TABLE Map (ID INTEGER PRIMARY KEY, InstanceType INTEGER);`,
		`CREATE TABLE QuestSort (ID INTEGER PRIMARY KEY, SortName_lang TEXT);`,
		`CREATE TABLE Creature (ID INTEGER PRIMARY KEY, Name_lang TEXT);`,
	} {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	db.Close()

	d, err := Load(p)
	if err != nil {
		t.Fatalf("Load on ItemSparse without AllowableClass must not fail: %v", err)
	}
	if len(d.ItemAllowableClass) != 0 {
		t.Fatalf("ItemAllowableClass = %v, want empty", d.ItemAllowableClass)
	}
}
