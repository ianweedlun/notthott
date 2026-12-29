package spell

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// buildTeachFixtureSQLite creates a hermetic client-export fixture with the
// ItemXItemEffect/ItemEffect teach-spell tables. Item names are synthetic except
// for the client-source Tome of Frostbolt label in the real pin test.
func buildTeachFixtureSQLite(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "client.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatalf("open fixture sqlite: %v", err)
	}
	defer db.Close()
	stmts := []string{
		`CREATE TABLE _meta (key TEXT PRIMARY KEY, value TEXT);`,
		`INSERT INTO _meta (key, value) VALUES ('build_version', '1.60.1.71619');`,
		`CREATE TABLE Spell (ID INTEGER PRIMARY KEY, NameSubtext_lang TEXT, Description_lang TEXT, AuraDescription_lang TEXT);`,
		`CREATE TABLE SpellName (ID INTEGER PRIMARY KEY, Name_lang TEXT);`,
		`CREATE TABLE SpellMisc (ID INTEGER PRIMARY KEY, SpellID INTEGER, SpellIconFileDataID INTEGER);`,
		`CREATE TABLE ItemXItemEffect (ID INTEGER PRIMARY KEY, ItemEffectID INTEGER, ItemID INTEGER);`,
		`CREATE TABLE ItemEffect (ID INTEGER PRIMARY KEY, LegacySlotIndex INTEGER, TriggerType INTEGER, Charges INTEGER, CoolDownMSec INTEGER, CategoryCoolDownMSec INTEGER, SpellCategoryID INTEGER, SpellID INTEGER, ChrSpecializationID INTEGER, PlayerConditionID INTEGER);`,
		`CREATE TABLE Item (ID INTEGER PRIMARY KEY, IconFileDataID INTEGER, ClassID INTEGER, SubclassID INTEGER);`,
		`CREATE TABLE ItemSparse (ID INTEGER PRIMARY KEY, Display_lang TEXT, Description_lang TEXT, OverallQualityID INTEGER, ItemLevel INTEGER, RequiredLevel INTEGER, InventoryType INTEGER, SellPrice INTEGER, BuyPrice INTEGER);`,
		`INSERT INTO Spell VALUES (116, 'Rank 1', 'Teaches test', ''), (205, 'Rank 2', 'Teaches test', '');`,
		`INSERT INTO SpellName VALUES (116, 'Frostbolt'), (205, 'Frostbolt');`,
		// Item 9001 teaches 205 via TriggerType=6 slot 1; item 9002 teaches 116
		// via TriggerType=6 slot 0; item 9003 has TriggerType=0 OnUse (NOT teach);
		// item 9004 teaches an unknown spell 999999 (dropped: not in spell universe).
		`INSERT INTO Item VALUES (9001, 133739, 15, 0), (9002, 133740, 15, 0), (9003, 133741, 15, 0), (9004, 133742, 15, 0);`,
		`INSERT INTO ItemSparse VALUES (9001, 'Tome Test A', '', 1, 4, 4, 0, 10, 40), (9002, 'Tome Test B', '', 1, 8, 8, 0, 50, 200), (9003, 'OnUse Test', '', 1, 1, 1, 0, 1, 1), (9004, 'Unknown Spell Tome', '', 1, 1, 1, 0, 1, 1);`,
		`INSERT INTO ItemEffect VALUES (1, 1, 6, 0, 0, 0, 0, 205, 0, 0), (2, 0, 6, 0, 0, 0, 0, 116, 0, 0), (3, 0, 0, 0, 0, 0, 0, 116, 0, 0), (4, 0, 6, 0, 0, 0, 0, 999999, 0, 0);`,
		`INSERT INTO ItemXItemEffect VALUES (1, 1, 9001), (2, 2, 9002), (3, 3, 9003), (4, 4, 9004);`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	return p
}

func TestLoadLearnedFromItemsByRule(t *testing.T) {
	p := buildTeachFixtureSQLite(t)
	d, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got116 := d.LearnedFromItems[116]
	if len(got116) != 1 || got116[0].ItemID != 9002 || got116[0].RequiredLevel != 8 || got116[0].IconID != 133740 || got116[0].ItemEffectID != 2 {
		t.Fatalf("116 items = %+v, want item 9002 (req 8, icon 133740, effect 2)", got116)
	}
	got205 := d.LearnedFromItems[205]
	if len(got205) != 1 || got205[0].ItemID != 9001 || got205[0].RequiredLevel != 4 || got205[0].IconID != 133739 {
		t.Fatalf("205 items = %+v, want item 9001", got205)
	}
	if len(d.LearnedFromItems[999999]) != 0 {
		t.Fatalf("unknown spell id 999999 must be dropped, got %+v", d.LearnedFromItems[999999])
	}
	// TriggerType=0 OnUse item 9003 must never appear as a teach source.
	for sid, items := range d.LearnedFromItems {
		for _, it := range items {
			if it.ItemID == 9003 {
				t.Fatalf("spell %d picked up OnUse item 9003", sid)
			}
		}
	}
}

func TestLoadLearnedFromItemsDedupesSameItemPerSpell(t *testing.T) {
	p := buildTeachFixtureSQLite(t)
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Add a second TriggerType=6 effect on the same item teaching the same spell.
	if _, err := db.Exec(`INSERT INTO ItemEffect VALUES (5, 1, 6, 0, 0, 0, 0, 116, 0, 0)`); err != nil {
		t.Fatalf("seed dup effect: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO ItemXItemEffect VALUES (6, 5, 9002)`); err != nil {
		t.Fatalf("seed dup link: %v", err)
	}
	d, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(d.LearnedFromItems[116]) != 1 {
		t.Fatalf("expected dedupe (item_id) per spell, got %+v", d.LearnedFromItems[116])
	}
}
