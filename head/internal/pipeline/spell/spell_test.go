package spell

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
		`CREATE TABLE Spell (ID INTEGER PRIMARY KEY, NameSubtext_lang TEXT, Description_lang TEXT, AuraDescription_lang TEXT);`,
		`CREATE TABLE SpellName (ID INTEGER PRIMARY KEY, Name_lang TEXT);`,
		`CREATE TABLE SpellMisc (ID INTEGER PRIMARY KEY, SpellID INTEGER, SpellIconFileDataID INTEGER);`,
		`CREATE TABLE SpellPower (ID INTEGER PRIMARY KEY, SpellID INTEGER, OrderIndex INTEGER, PowerType INTEGER, ManaCost INTEGER, ManaPerSecond INTEGER, PowerCostPct REAL, PowerPctPerSecond REAL);`,
		`CREATE TABLE PowerType (ID INTEGER PRIMARY KEY, PowerTypeEnum INTEGER, NameGlobalStringTag TEXT, DisplayModifier INTEGER);`,
		`INSERT INTO PowerType VALUES (1, 0, 'MANA', 1), (2, 1, 'RAGE', 10);`,
		`INSERT INTO Spell VALUES (56, '', 'Stuns target for $d.', 'Stunned.'), (3, '', '', ''), (116, 'Rank 1', 'Frostbolt desc', 'Slowed');`,
		`INSERT INTO SpellName VALUES (56, 'Stun'), (3, 'Word of Mass Recall (OLD)'), (116, 'Frostbolt');`,
		`INSERT INTO SpellMisc VALUES (1, 56, 133477), (2, 116, 135846);`,
		`INSERT INTO SpellPower VALUES (1, 116, 0, 0, 25, 0, 0, 0);`,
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
	d, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if d.Build != "1.60.1.71619" {
		t.Fatalf("build = %q, want 1.60.1.71619", d.Build)
	}
	if len(d.Rows) != 3 {
		t.Fatalf("len(Rows) = %d, want 3", len(d.Rows))
	}
	// Sorted by ID: 3, 56, 116
	if d.Rows[0].ID != 3 || d.Rows[0].Description == nil || *d.Rows[0].Description != "" {
		t.Fatalf("row 0 unexpected: %+v", d.Rows[0])
	}
	if d.Rows[1].ID != 56 || d.Rows[1].IconID == nil || *d.Rows[1].IconID != 133477 {
		t.Fatalf("row 1 unexpected: %+v", d.Rows[1])
	}
	if d.Rows[2].ID != 116 || d.Rows[2].PowerCost == nil || *d.Rows[2].PowerCost != "25 Mana" {
		t.Fatalf("row 2 unexpected: %+v", d.Rows[2])
	}
}
