package spell

import (
	"database/sql"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func buildBaseFactsFixture(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "client.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer db.Close()

	stmts := []string{
		`CREATE TABLE _meta (key TEXT PRIMARY KEY, value TEXT);`,
		`INSERT INTO _meta (key, value) VALUES ('build_version', '1.60.1.71619');`,
		`CREATE TABLE Spell (ID INTEGER PRIMARY KEY, NameSubtext_lang TEXT, Description_lang TEXT, AuraDescription_lang TEXT);`,
		`CREATE TABLE SpellName (ID INTEGER PRIMARY KEY, Name_lang TEXT);`,
		`CREATE TABLE SpellMisc (ID INTEGER PRIMARY KEY, SpellID INTEGER, DifficultyID INTEGER, CastingTimeIndex INTEGER, DurationIndex INTEGER, RangeIndex INTEGER, SpellIconFileDataID INTEGER);`,
		`CREATE TABLE SpellCastTimes (ID INTEGER PRIMARY KEY, Base INTEGER, Minimum INTEGER);`,
		`CREATE TABLE SpellRange (ID INTEGER PRIMARY KEY, RangeMin_0 REAL, RangeMax_0 REAL);`,
		`CREATE TABLE SpellDuration (ID INTEGER PRIMARY KEY, Duration INTEGER, MaxDuration INTEGER);`,
		`CREATE TABLE SpellCooldowns (ID INTEGER PRIMARY KEY, SpellID INTEGER, DifficultyID INTEGER, RecoveryTime INTEGER, CategoryRecoveryTime INTEGER, StartRecoveryTime INTEGER);`,

		`INSERT INTO Spell (ID) VALUES (116), (205), (9), (300), (301), (408), (302);`,
		`INSERT INTO SpellName (ID, Name_lang) VALUES (116, 'Frostbolt'), (205, 'Frostbolt'), (9, 'MultiDiff'), (300, 'ZeroIdx'), (301, 'MissingCT'), (408, 'ZeroDurRow'), (302, 'CooldownOnly');`,
		`INSERT INTO SpellCastTimes (ID, Base, Minimum) VALUES (16, 1500, 1500), (23, 1800, 1800), (1, 0, 0);`,
		`INSERT INTO SpellRange (ID, RangeMin_0, RangeMax_0) VALUES (4, 0, 30), (7, 5, 30);`,
		`INSERT INTO SpellDuration (ID, Duration, MaxDuration) VALUES (28, 5000, 5000), (32, 6000, 6000), (187, 0, 5000);`,

		// 116 and 205 exact Frostbolt values.
		`INSERT INTO SpellMisc (ID, SpellID, DifficultyID, CastingTimeIndex, DurationIndex, RangeIndex) VALUES (314147, 116, 0, 16, 28, 4), (314656, 205, 0, 23, 32, 4);`,
		`INSERT INTO SpellCooldowns (ID, SpellID, DifficultyID, RecoveryTime, CategoryRecoveryTime, StartRecoveryTime) VALUES (52937, 116, 0, 0, 0, 1500), (53147, 205, 0, 0, 0, 1500);`,

		// Spell 9 has rows across DifficultyID: DifficultyID=0 MUST win over 186.
		`INSERT INTO SpellMisc (ID, SpellID, DifficultyID, CastingTimeIndex, DurationIndex, RangeIndex) VALUES (901, 9, 186, 23, 32, 7), (900, 9, 0, 16, 28, 4);`,
		`INSERT INTO SpellCooldowns (ID, SpellID, DifficultyID, RecoveryTime, CategoryRecoveryTime, StartRecoveryTime) VALUES (900, 9, 186, 9999, 0, 9999), (901, 9, 0, 2000, 8000, 1500);`,

		// Zero indices -> omit all SpellMisc-derived fields; no SpellCooldowns row -> omit cooldown/gcd.
		`INSERT INTO SpellMisc (ID, SpellID, DifficultyID, CastingTimeIndex, DurationIndex, RangeIndex) VALUES (300, 300, 0, 0, 0, 0);`,
		// Non-zero index pointing at a missing SpellCastTimes row -> omit cast_time_ms.
		`INSERT INTO SpellMisc (ID, SpellID, DifficultyID, CastingTimeIndex, DurationIndex, RangeIndex) VALUES (301, 301, 0, 999, 0, 0);`,
		// DurationIndex non-zero pointing at SpellDuration row with Duration=0 -> emit client 0 verbatim.
		`INSERT INTO SpellMisc (ID, SpellID, DifficultyID, CastingTimeIndex, DurationIndex, RangeIndex) VALUES (408, 408, 0, 1, 187, 7);`,
		// Cooldowns row with RecoveryTime=0 is a real client value even without a SpellMisc diff=0 row.
		`INSERT INTO SpellCooldowns (ID, SpellID, DifficultyID, RecoveryTime, CategoryRecoveryTime, StartRecoveryTime) VALUES (302, 302, 0, 0, 6000, 0);`,
		// Orphan SpellMisc / SpellCooldowns for spell 999 not in Spell or SpellName must not create a row.
		`INSERT INTO SpellMisc (ID, SpellID, DifficultyID, CastingTimeIndex, DurationIndex, RangeIndex) VALUES (999, 999, 0, 16, 28, 4);`,
		`INSERT INTO SpellCooldowns (ID, SpellID, DifficultyID, RecoveryTime, CategoryRecoveryTime, StartRecoveryTime) VALUES (999, 999, 0, 100, 0, 100);`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	return p
}

func TestLoadSpellBaseFacts(t *testing.T) {
	d, err := Load(buildBaseFactsFixture(t))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	byID := make(map[int64]SpellRow)
	for _, r := range d.Rows {
		if _, dup := byID[r.ID]; dup {
			t.Fatalf("duplicate spell row %d", r.ID)
		}
		byID[r.ID] = r
	}
	if len(byID) != 7 {
		t.Fatalf("len(Rows) = %d, want 7 (orphan spell 999 excluded)", len(byID))
	}
	if _, ok := byID[999]; ok {
		t.Fatal("spell 999 absent from Spell/SpellName must not be added")
	}

	check116 := func(id int64, cast int64) {
		r := byID[id]
		if r.CastTimeMS == nil || *r.CastTimeMS != cast {
			t.Errorf("spell %d CastTimeMS = %v, want %d", id, r.CastTimeMS, cast)
		}
		if r.RangeMinYards == nil || *r.RangeMinYards != 0 || r.RangeMaxYards == nil || *r.RangeMaxYards != 30 {
			t.Errorf("spell %d range = %v..%v, want 0..30", id, r.RangeMinYards, r.RangeMaxYards)
		}
		wantDur := int64(5000)
		if id == 205 {
			wantDur = 6000
		}
		if r.DurationMS == nil || *r.DurationMS != wantDur {
			t.Errorf("spell %d DurationMS = %v, want %d", id, r.DurationMS, wantDur)
		}
		if r.CooldownMS == nil || *r.CooldownMS != 0 {
			t.Errorf("spell %d CooldownMS = %v, want 0 (not CategoryRecoveryTime)", id, r.CooldownMS)
		}
		if r.GCDMS == nil || *r.GCDMS != 1500 {
			t.Errorf("spell %d GCDMS = %v, want 1500", id, r.GCDMS)
		}
	}
	check116(116, 1500)
	check116(205, 1800)

	r9 := byID[9]
	if r9.CastTimeMS == nil || *r9.CastTimeMS != 1500 {
		t.Errorf("spell 9 CastTimeMS = %v, want 1500 from DifficultyID=0", r9.CastTimeMS)
	}
	if r9.CooldownMS == nil || *r9.CooldownMS != 2000 || r9.GCDMS == nil || *r9.GCDMS != 1500 {
		t.Errorf("spell 9 cooldown/gcd = %v/%v, want 2000/1500 from DifficultyID=0 (not CategoryRecoveryTime 8000)", r9.CooldownMS, r9.GCDMS)
	}

	r300 := byID[300]
	if r300.CastTimeMS != nil || r300.DurationMS != nil || r300.RangeMinYards != nil || r300.RangeMaxYards != nil || r300.CooldownMS != nil || r300.GCDMS != nil {
		t.Errorf("spell 300 with zero indices and no cooldown row must have all nil fields, got %+v", r300)
	}

	r301 := byID[301]
	if r301.CastTimeMS != nil {
		t.Errorf("spell 301 missing SpellCastTimes row must omit cast_time_ms, got %v", *r301.CastTimeMS)
	}

	r408 := byID[408]
	if r408.DurationMS == nil || *r408.DurationMS != 0 {
		t.Errorf("spell 408 DurationIndex=187 Duration=0 must emit client 0, got %v", r408.DurationMS)
	}
	if r408.RangeMinYards == nil || *r408.RangeMinYards != 5 || r408.RangeMaxYards == nil || *r408.RangeMaxYards != 30 {
		t.Errorf("spell 408 range = %v..%v, want 5..30 (distinct min/max properties)", r408.RangeMinYards, r408.RangeMaxYards)
	}

	r302 := byID[302]
	if r302.CooldownMS == nil || *r302.CooldownMS != 0 || r302.GCDMS == nil || *r302.GCDMS != 0 {
		t.Errorf("spell 302 cooldown/gcd must be 0/0 from SpellCooldowns row, got %v/%v", r302.CooldownMS, r302.GCDMS)
	}
	if r302.CastTimeMS != nil {
		t.Errorf("spell 302 has no SpellMisc diff=0 row; CastTimeMS should be nil, got %v", *r302.CastTimeMS)
	}
}

func TestLoadSpellBaseFactsMinimalFixture(t *testing.T) {
	p := buildFixtureSQLite(t)
	d, err := Load(p)
	if err != nil {
		t.Fatalf("Load on minimal fixture without lookup tables must succeed: %v", err)
	}
	for _, r := range d.Rows {
		if r.CastTimeMS != nil || r.DurationMS != nil || r.CooldownMS != nil || r.GCDMS != nil || r.RangeMinYards != nil || r.RangeMaxYards != nil {
			t.Errorf("minimal fixture row %d expected nil base facts, got %+v", r.ID, r)
		}
	}
}
