package itemset

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func buildFixtureSQLite(t *testing.T) string {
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
		`CREATE TABLE ItemSet (ID INTEGER PRIMARY KEY, Name_lang TEXT, RequiredSkill INTEGER, RequiredSkillRank INTEGER, ItemID_0 INTEGER, ItemID_1 INTEGER, ItemID_2 INTEGER);`,
		`CREATE TABLE ItemSetSpell (ID INTEGER PRIMARY KEY, ItemSetID INTEGER, Threshold INTEGER, SpellID INTEGER);`,
		`CREATE TABLE SpellName (ID INTEGER PRIMARY KEY, Name_lang TEXT);`,
		`CREATE TABLE ItemSparse (ID INTEGER PRIMARY KEY, Display_lang TEXT);`,
		`CREATE TABLE Item (ID INTEGER PRIMARY KEY, IconFileDataID INTEGER);`,
		`INSERT INTO ItemSparse VALUES (16802, 'Arcanist Belt'), (16799, 'Arcanist Bindings');`,
		`INSERT INTO Item VALUES (16802, 132512), (16799, 132605);`,
		`INSERT INTO SpellName VALUES (9346, 'Increase Spell Dam 7'), (26175, 'Arcanist 5pc');`,
		`INSERT INTO ItemSet VALUES (201, 'Arcanist Regalia', 0, 0, 16802, 16799, 99999);`,
		`INSERT INTO ItemSetSpell VALUES (1, 201, 3, 9346), (2, 201, 5, 26175);`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	return p
}

func TestLoadFixture(t *testing.T) {
	p := buildFixtureSQLite(t)
	d, err := Load(p, map[int64]string{99999: "World Fallback Item"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(d.Rows) != 1 {
		t.Fatalf("len(Rows) = %d, want 1", len(d.Rows))
	}
	r := d.Rows[0]
	if r.ID != 201 || r.Name == nil || *r.Name != "Arcanist Regalia" {
		t.Fatalf("unexpected row: %+v", r)
	}
	if len(r.Members) != 3 {
		t.Fatalf("len(Members) = %d, want 3", len(r.Members))
	}
	if r.Members[2].Name == nil || *r.Members[2].Name != "World Fallback Item" {
		t.Fatalf("world fallback member name failed: %+v", r.Members[2])
	}
	if r.IconID == nil || *r.IconID != 132512 {
		t.Fatalf("IconID = %v, want 132512", r.IconID)
	}
	if len(r.Bonuses) != 2 || r.Bonuses[0].Threshold != 3 || r.Bonuses[1].Threshold != 5 {
		t.Fatalf("unexpected bonuses: %+v", r.Bonuses)
	}
}
