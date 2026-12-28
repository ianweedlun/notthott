package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// newFixtureSQLite creates a tiny synthetic ItemSet / ItemSetSpell pair of files
// with ItemID_0..ItemID_12 columns (covering numeric suffix order > 10) and a
// ChrSpecID column, all uncommitted to any export and free of Blizzard text.
func newFixtureSQLite(t *testing.T, dir, name string) (*sql.DB, string) {
	t.Helper()
	path := filepath.Join(dir, name)
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatalf("open fixture sqlite: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	_, err = db.Exec(`
CREATE TABLE ItemSet (
  ID INTEGER PRIMARY KEY,
  Name_lang TEXT,
  ItemID_0 INTEGER, ItemID_1 INTEGER, ItemID_2 INTEGER, ItemID_3 INTEGER,
  ItemID_4 INTEGER, ItemID_5 INTEGER, ItemID_6 INTEGER, ItemID_7 INTEGER,
  ItemID_8 INTEGER, ItemID_9 INTEGER, ItemID_10 INTEGER, ItemID_11 INTEGER, ItemID_12 INTEGER
);
CREATE TABLE ItemSetSpell (
  ID INTEGER PRIMARY KEY,
  ChrSpecID INTEGER,
  SpellID INTEGER,
  TraitSubTreeID INTEGER,
  Threshold INTEGER,
  ItemSetID INTEGER
);`)
	if err != nil {
		t.Fatalf("create fixture schema: %v", err)
	}
	return db, path
}

func seedBase(t *testing.T, live, era *sql.DB) {
	t.Helper()
	exec := func(db *sql.DB, q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("seed %q: %v", q, err)
		}
	}
	// 101: unchanged by multiset (slot order differs across builds) and bonus row order.
	exec(live, `INSERT INTO ItemSet (ID, Name_lang, ItemID_0, ItemID_2, ItemID_10) VALUES (101, 'alpha', 50, 10, 20)`)
	exec(era, `INSERT INTO ItemSet (ID, Name_lang, ItemID_0, ItemID_1, ItemID_2) VALUES (101, 'alpha', 20, 50, 10)`)
	exec(live, `INSERT INTO ItemSetSpell (ID, ItemSetID, Threshold, SpellID, ChrSpecID) VALUES (1, 101, 4, 900, 0), (2, 101, 2, 800, 0)`)
	exec(era, `INSERT INTO ItemSetSpell (ID, ItemSetID, Threshold, SpellID, ChrSpecID) VALUES (99, 101, 2, 800, 0), (98, 101, 4, 900, 0)`)

	// 102: live-only -> new_in_forever.
	exec(live, `INSERT INTO ItemSet (ID, Name_lang, ItemID_0) VALUES (102, 'beta', 77)`)

	// 103: identical baseline (will be sabotaged in tests).
	exec(live, `INSERT INTO ItemSet (ID, Name_lang, ItemID_0) VALUES (103, 'gamma', 88)`)
	exec(era, `INSERT INTO ItemSet (ID, Name_lang, ItemID_0) VALUES (103, 'gamma', 88)`)
	exec(live, `INSERT INTO ItemSetSpell (ID, ItemSetID, Threshold, SpellID, ChrSpecID) VALUES (3, 103, 2, 700, 0)`)
	exec(era, `INSERT INTO ItemSetSpell (ID, ItemSetID, Threshold, SpellID, ChrSpecID) VALUES (4, 103, 2, 700, 0)`)

	// 104: name changed only.
	exec(live, `INSERT INTO ItemSet (ID, Name_lang, ItemID_0) VALUES (104, 'delta-new', 99)`)
	exec(era, `INSERT INTO ItemSet (ID, Name_lang, ItemID_0) VALUES (104, 'delta-old', 99)`)
}

func runGen(t *testing.T, livePath, eraPath string) artifact {
	t.Helper()
	out := filepath.Join(t.TempDir(), "diff.json")
	if err := run(livePath, eraPath, out, "1.60.1.71619", "1.15.9.71313"); err != nil {
		t.Fatalf("run generator: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read out: %v", err)
	}
	var art artifact
	if err := json.Unmarshal(raw, &art); err != nil {
		t.Fatalf("unmarshal artifact: %v", err)
	}
	return art
}

func findSet(t *testing.T, art artifact, id int64) setEntry {
	t.Helper()
	for _, s := range art.Sets {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("set %d missing from artifact", id)
	return setEntry{}
}

func TestClassifyPartitionAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	liveDB, livePath := newFixtureSQLite(t, dir, "live.sqlite")
	eraDB, eraPath := newFixtureSQLite(t, dir, "era.sqlite")
	seedBase(t, liveDB, eraDB)

	art := runGen(t, livePath, eraPath)
	if art.Counts.Total != 4 || art.Counts.NewInForever != 1 || art.Counts.ChangedVsClassic != 1 || art.Counts.Unchanged != 2 {
		t.Fatalf("counts = %+v, want {new:1 changed:1 unchanged:2 total:4}", art.Counts)
	}
	if art.LiveSQLiteSHA256 == "" || art.EraSQLiteSHA256 == "" || art.LiveSQLiteSHA256 == art.EraSQLiteSHA256 {
		t.Fatalf("sqlite sha256 pins missing or equal: %+v", art)
	}
	if s := findSet(t, art, 101); s.Status != statusUnchanged || s.NameChanged || s.MembersChanged || s.BonusIDsChanged {
		t.Errorf("101 multiset/slot-order invariance failed: %+v", s)
	}
	if s := findSet(t, art, 102); s.Status != statusNewInForever {
		t.Errorf("102 status = %s, want new_in_forever", s.Status)
	}
	if s := findSet(t, art, 104); s.Status != statusChangedClassic || !s.NameChanged || s.MembersChanged || s.BonusIDsChanged {
		t.Errorf("104 name-only flags wrong: %+v", s)
	}

	// No Blizzard name text may appear anywhere in the serialized JSON.
	out1 := filepath.Join(dir, "out1.json")
	out2 := filepath.Join(dir, "out2.json")
	if err := run(livePath, eraPath, out1, "1.60.1.71619", "1.15.9.71313"); err != nil {
		t.Fatal(err)
	}
	if err := run(livePath, eraPath, out2, "1.60.1.71619", "1.15.9.71313"); err != nil {
		t.Fatal(err)
	}
	b1, _ := os.ReadFile(out1)
	b2, _ := os.ReadFile(out2)
	if !bytes.Equal(b1, b2) {
		t.Error("two generator runs produced non-identical bytes")
	}
	for _, forbidden := range [][]byte{[]byte("alpha"), []byte("beta"), []byte("delta"), []byte("Name_lang")} {
		if bytes.Contains(b1, forbidden) {
			t.Errorf("artifact leaked client text %q", forbidden)
		}
	}
}

func TestSabotageBonusSpellFlipsStatus(t *testing.T) {
	dir := t.TempDir()
	liveDB, livePath := newFixtureSQLite(t, dir, "live.sqlite")
	eraDB, eraPath := newFixtureSQLite(t, dir, "era.sqlite")
	seedBase(t, liveDB, eraDB)

	before := runGen(t, livePath, eraPath)
	if s := findSet(t, before, 103); s.Status != statusUnchanged {
		t.Fatalf("pre-sabotage 103 = %+v, want unchanged", s)
	}

	// Sabotage: change one bonus SpellID in Era. Status must flip to changed.
	if _, err := eraDB.Exec(`UPDATE ItemSetSpell SET SpellID = 701 WHERE ItemSetID = 103`); err != nil {
		t.Fatal(err)
	}
	after := runGen(t, livePath, eraPath)
	s := findSet(t, after, 103)
	if s.Status != statusChangedClassic || !s.BonusIDsChanged || s.MembersChanged || s.NameChanged {
		t.Fatalf("post-sabotage 103 = %+v, want changed_vs_classic bonus_ids_changed=true only", s)
	}
	if after.Counts.Unchanged != 1 || after.Counts.ChangedVsClassic != 2 {
		t.Fatalf("post-sabotage counts = %+v", after.Counts)
	}

	// Sabotage restore proves exact state transition.
	if _, err := eraDB.Exec(`UPDATE ItemSetSpell SET SpellID = 700 WHERE ItemSetID = 103`); err != nil {
		t.Fatal(err)
	}
	restored := runGen(t, livePath, eraPath)
	if got := findSet(t, restored, 103); got.Status != statusUnchanged || got.BonusIDsChanged {
		t.Fatalf("restored 103 = %+v, want unchanged", got)
	}
}

func TestChrSpecAndOnlyEraReported(t *testing.T) {
	dir := t.TempDir()
	liveDB, livePath := newFixtureSQLite(t, dir, "live.sqlite")
	eraDB, eraPath := newFixtureSQLite(t, dir, "era.sqlite")
	seedBase(t, liveDB, eraDB)
	// Nonzero ChrSpecID differs between builds -> bonus_ids_changed must be true.
	if _, err := liveDB.Exec(`INSERT INTO ItemSetSpell (ID, ItemSetID, Threshold, SpellID, ChrSpecID) VALUES (50, 103, 2, 700, 4)`); err != nil {
		t.Fatal(err)
	}
	// Era-only row -> only_era = 1, must not enter live partition.
	if _, err := eraDB.Exec(`INSERT INTO ItemSet (ID, Name_lang, ItemID_0) VALUES (999, 'era-only', 1)`); err != nil {
		t.Fatal(err)
	}
	art, onlyEra, nonzeroChr, err := buildArtifact(livePath, eraPath, "1.60.1.71619", "1.15.9.71313")
	if err != nil {
		t.Fatal(err)
	}
	if onlyEra != 1 || nonzeroChr != 1 {
		t.Errorf("onlyEra=%d nonzeroChr=%d, want 1, 1", onlyEra, nonzeroChr)
	}
	if s := findSet(t, art, 103); s.Status != statusChangedClassic || !s.BonusIDsChanged {
		t.Errorf("ChrSpecID diff missed: %+v", s)
	}
	if art.Counts.Total != 4 {
		t.Errorf("era-only row leaked into total: %+v", art.Counts)
	}
}
