package pgclientspellbase

import (
	"os"
	"strings"
	"testing"
)

func findAssertions(out []AssertionOut, prop, entity string) []AssertionOut {
	var r []AssertionOut
	for _, a := range out {
		if a.Property == prop && a.EntityID == entity {
			r = append(r, a)
		}
	}
	return r
}

func fixtureRows() []VaultRow {
	return []VaultRow{
		{RecordKind: "Spell", RecordKey: "100", Payload: map[string]any{"ID": float64(100), "NameSubtext_lang": "", "Description_lang": "desc", "AuraDescription_lang": nil}},
		{RecordKind: "SpellName", RecordKey: "100", Payload: map[string]any{"ID": int64(100), "Name_lang": "Fireball"}},
		{RecordKind: "SpellName", RecordKey: "200", Payload: map[string]any{"ID": 200, "Name_lang": "OnlyName"}},
		{RecordKind: "SpellMisc", RecordKey: "1", Payload: map[string]any{"ID": int64(1), "SpellID": int64(100), "DifficultyID": int64(0), "SpellIconFileDataID": int64(10), "CastingTimeIndex": int64(5), "DurationIndex": int64(7), "RangeIndex": int64(9)}},
		{RecordKind: "SpellMisc", RecordKey: "2", Payload: map[string]any{"ID": int64(2), "SpellID": int64(100), "DifficultyID": int64(0), "SpellIconFileDataID": int64(20), "CastingTimeIndex": int64(6), "DurationIndex": int64(8), "RangeIndex": int64(10)}},
		{RecordKind: "SpellMisc", RecordKey: "3", Payload: map[string]any{"ID": int64(3), "SpellID": int64(100), "DifficultyID": int64(1), "SpellIconFileDataID": int64(99)}},
		{RecordKind: "SpellCastTimes", RecordKey: "5", Payload: map[string]any{"ID": int64(5), "Base": int64(1500)}},
		{RecordKind: "SpellCastTimes", RecordKey: "6", Payload: map[string]any{"ID": int64(6), "Base": int64(9999)}},
		{RecordKind: "SpellDuration", RecordKey: "7", Payload: map[string]any{"ID": int64(7), "Duration": int64(0)}},
		{RecordKind: "SpellDuration", RecordKey: "8", Payload: map[string]any{"ID": int64(8), "Duration": int64(6000)}},
		{RecordKind: "SpellRange", RecordKey: "9", Payload: map[string]any{"ID": int64(9), "RangeMin_0": float64(0), "RangeMax_0": float64(30.5)}},
		{RecordKind: "SpellRange", RecordKey: "10", Payload: map[string]any{"ID": int64(10), "RangeMin_0": float64(5), "RangeMax_0": float64(40)}},
		{RecordKind: "SpellCooldowns", RecordKey: "1", Payload: map[string]any{"ID": int64(1), "SpellID": int64(100), "DifficultyID": int64(0), "RecoveryTime": int64(8000), "StartRecoveryTime": int64(1500)}},
		{RecordKind: "SpellCooldowns", RecordKey: "2", Payload: map[string]any{"ID": int64(2), "SpellID": int64(100), "DifficultyID": int64(0), "RecoveryTime": int64(1), "StartRecoveryTime": int64(1)}},
		{RecordKind: "SpellCooldowns", RecordKey: "3", Payload: map[string]any{"ID": int64(3), "SpellID": int64(200), "DifficultyID": int64(1), "RecoveryTime": int64(5), "StartRecoveryTime": int64(5)}},
	}
}

func TestBuildAssertionsRules(t *testing.T) {
	out, err := BuildAssertions(fixtureRows())
	if err != nil {
		t.Fatal(err)
	}
	// Empty-string subtext must be emitted.
	if got := findAssertions(out, "subtext", "100"); len(got) != 1 || string(got[0].ValueJSON) != `""` {
		t.Errorf("subtext empty-string emission: %+v", got)
	}
	// Null aura must not be emitted.
	if got := findAssertions(out, "aura_description", "100"); len(got) != 0 {
		t.Errorf("aura null emitted: %+v", got)
	}
	if got := findAssertions(out, "name", "100"); len(got) != 1 || string(got[0].ValueJSON) != `"Fireball"` {
		t.Errorf("name: %+v", got)
	}
	if got := findAssertions(out, "name", "200"); len(got) != 1 {
		t.Errorf("name 200 (SpellName-only universe): %+v", got)
	}
	// icon_id is MAX across all difficulties (10,20,99 -> 99).
	if got := findAssertions(out, "icon_id", "100"); len(got) != 1 || string(got[0].ValueJSON) != "99" {
		t.Errorf("icon max: %+v", got)
	}
	// Base facts come from first DifficultyID==0 SpellMisc row per SpellID.
	if got := findAssertions(out, "cast_time_ms", "100"); len(got) != 1 || string(got[0].ValueJSON) != "1500" {
		t.Errorf("cast_time first row: %+v", got)
	}
	if got := findAssertions(out, "duration_ms", "100"); len(got) != 1 || string(got[0].ValueJSON) != "0" {
		t.Errorf("duration 0 must be emitted: %+v", got)
	}
	if got := findAssertions(out, "range_min_yards", "100"); len(got) != 1 || string(got[0].ValueJSON) != "0" {
		t.Errorf("range_min 0: %+v", got)
	}
	if got := findAssertions(out, "range_max_yards", "100"); len(got) != 1 || string(got[0].ValueJSON) != "30.5" {
		t.Errorf("range_max: %+v", got)
	}
	if got := findAssertions(out, "cooldown_ms", "100"); len(got) != 1 || string(got[0].ValueJSON) != "8000" {
		t.Errorf("cooldown first row: %+v", got)
	}
	if got := findAssertions(out, "gcd_ms", "100"); len(got) != 1 || string(got[0].ValueJSON) != "1500" {
		t.Errorf("gcd: %+v", got)
	}
	if got := findAssertions(out, "cooldown_ms", "200"); len(got) != 0 {
		t.Errorf("difficulty!=0 cooldown emitted: %+v", got)
	}
	// Shared fields.
	for _, a := range out {
		if a.Kind != "spell" || a.Rank != "preferred" || a.Layer != "client" || a.TargetBuild != "1.60.1.71619" || a.SourceCommit != nil {
			t.Errorf("assertion fields: %+v", a)
		}
	}
	// Sorted by (Property, numeric entity).
	for i := 1; i < len(out); i++ {
		if out[i-1].Property > out[i].Property {
			t.Errorf("not sorted by property at %d", i)
		}
	}
	counts := CountsByProperty(out)
	if counts["name"] != 2 || counts["icon_id"] != 1 {
		t.Errorf("counts: %v", counts)
	}
	d1 := AssertionDigest(out)
	out2, _ := BuildAssertions(fixtureRows())
	if AssertionDigest(out2) != d1 {
		t.Error("digest not deterministic")
	}
}

func TestBuildAssertionsMalformedID(t *testing.T) {
	rows := []VaultRow{{RecordKind: "SpellName", RecordKey: "x", Payload: map[string]any{"ID": nil, "Name_lang": "x"}}}
	if _, err := BuildAssertions(rows); err == nil {
		t.Fatal("malformed ID accepted")
	}
	rows2 := []VaultRow{{RecordKind: "Spell", RecordKey: "x", Payload: map[string]any{"NameSubtext_lang": "x"}}}
	if _, err := BuildAssertions(rows2); err == nil {
		t.Fatal("missing ID accepted")
	}
}

func TestAllowGuards(t *testing.T) {
	for _, fn := range []func(string, bool, bool, string) error{AllowIngestWrite, AllowRunWrite} {
		if err := fn(ProdDBName, false, false, ""); err != nil {
			t.Errorf("dry-run prod refused: %v", err)
		}
		if err := fn("localdb", true, false, ""); err != nil {
			t.Errorf("local apply refused: %v", err)
		}
		if err := fn(ProdDBName, true, false, ""); err == nil {
			t.Error("prod apply without allow accepted")
		}
		if err := fn(ProdDBName, true, true, ""); err == nil {
			t.Error("prod apply without confirm accepted")
		}
		if err := fn(ProdDBName, true, true, "wrong"); err == nil {
			t.Error("prod apply wrong confirm accepted")
		}
		if err := fn(ProdDBName, true, true, ProdDBName); err != nil {
			t.Errorf("prod apply with both refused: %v", err)
		}
	}
}

func TestRunGoPurityScan(t *testing.T) {
	b, err := os.ReadFile("run.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, bad := range []string{"database/sql", "modernc.org", "pgx", "os.Getenv", "\"os\"", "sql.Open"} {
		if strings.Contains(s, bad) {
			t.Errorf("run.go contains forbidden %q", bad)
		}
	}
}

func TestReadSQLiteHashMismatch(t *testing.T) {
	p := t.TempDir() + "/fake.sqlite"
	if err := os.WriteFile(p, []byte("not the pinned file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := ReadSQLite(p); err == nil {
		t.Fatal("hash mismatch accepted")
	}
}
