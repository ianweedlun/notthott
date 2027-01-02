package pgsidecarspell

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func makePeriodTestSQLite(t *testing.T, rows [][5]int64) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "client.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open temp sqlite: %v", err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE SpellEffect (
		ID INTEGER PRIMARY KEY,
		SpellID INTEGER,
		EffectIndex INTEGER,
		EffectAuraPeriod INTEGER,
		DifficultyID INTEGER
	)`); err != nil {
		t.Fatalf("create SpellEffect: %v", err)
	}
	for _, r := range rows {
		if _, err := db.Exec(`INSERT INTO SpellEffect (ID, SpellID, EffectIndex, EffectAuraPeriod, DifficultyID) VALUES (?, ?, ?, ?, ?)`,
			r[0], r[1], r[2], r[3], r[4]); err != nil {
			t.Fatalf("insert SpellEffect row: %v", err)
		}
	}
	return path
}

func TestEffectAuraPeriodSQLiteConflictFailsClosed(t *testing.T) {
	// Two DifficultyID=0 rows share (SpellID=100, EffectIndex=1) with differing
	// EffectAuraPeriod (2000 vs 3000) across different row IDs.
	path := makePeriodTestSQLite(t, [][5]int64{
		{1, 100, 1, 2000, 0},
		{2, 100, 1, 3000, 0},
		{3, 100, 0, 0, 0},
		{4, 100, 1, 9999, 1}, // other difficulty must be ignored
	})

	if _, err := readClientEffectAuraPeriods(context.Background(), path); err == nil {
		t.Fatal("expected conflicting duplicate period error, got nil")
	} else if !strings.Contains(err.Error(), "conflicting EffectAuraPeriod") {
		t.Fatalf("unexpected error: %v", err)
	}

	// PopulateEffectAuraPeriod must fail before touching PG even with Apply=true
	// and a nil pool (proves conflict check precedes any PG access/write).
	for _, apply := range []bool{false, true} {
		res, err := PopulateEffectAuraPeriod(context.Background(), nil, PeriodOptions{ClientPath: path, Apply: apply})
		if err == nil || !strings.Contains(err.Error(), "conflicting EffectAuraPeriod") {
			t.Fatalf("PopulateEffectAuraPeriod(apply=%v) = (%+v, %v), want conflict error", apply, res, err)
		}
	}
}

func TestEffectAuraPeriodIdenticalDuplicatesAndDifficultyFilter(t *testing.T) {
	// Identical duplicate (SpellID=133, EffectIndex=1, period=2000) under two row
	// IDs dedupes cleanly; DifficultyID!=0 row for same pair with a different
	// period is ignored.
	path := makePeriodTestSQLite(t, [][5]int64{
		{10, 133, 0, 0, 0},
		{11, 133, 1, 2000, 0},
		{12, 133, 1, 2000, 0},
		{13, 133, 1, 9999, 1},
		{14, 4102, 1, 3000, 0},
	})

	m, err := readClientEffectAuraPeriods(context.Background(), path)
	if err != nil {
		t.Fatalf("readClientEffectAuraPeriods: %v", err)
	}
	if len(m) != 3 {
		t.Fatalf("len(period map) = %d, want 3 distinct DifficultyID=0 pairs", len(m))
	}
	if got := m[periodPair{spellID: 133, effectIndex: 1}]; got != 2000 {
		t.Errorf("133 slot 1 period = %d, want 2000", got)
	}
	if got := m[periodPair{spellID: 4102, effectIndex: 1}]; got != 3000 {
		t.Errorf("4102 slot 1 period = %d, want 3000", got)
	}

	// Duplicate pair count reported via SQL cross-check (1 duplicate pair in fixture).
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var dupPairs int
	if err := db.QueryRow(`SELECT COUNT(*) FROM (
		SELECT SpellID, EffectIndex FROM SpellEffect WHERE DifficultyID = 0
		GROUP BY SpellID, EffectIndex HAVING COUNT(*) > 1)`).Scan(&dupPairs); err != nil {
		t.Fatal(err)
	}
	if dupPairs != 1 {
		t.Errorf("duplicate pairs in fixture = %d, want 1", dupPairs)
	}
}

func TestPeriodMatchSummaryAndResultJSON(t *testing.T) {
	periods := map[periodPair]int64{
		{spellID: 133, effectIndex: 1}: 2000,
		{spellID: 589, effectIndex: 0}: 3000,
		{spellID: 777, effectIndex: 0}: 0,
	}
	sidecar := []periodPair{
		{spellID: 133, effectIndex: 1},
		{spellID: 777, effectIndex: 0},
		{spellID: 999999, effectIndex: 0}, // unmatched sidecar row
	}
	matched, unmatched, nonzero := summarizePeriodMatches(periods, sidecar)
	if matched != 2 || unmatched != 1 || nonzero != 1 {
		t.Fatalf("summarizePeriodMatches = (%d, %d, %d), want (2, 1, 1)", matched, unmatched, nonzero)
	}

	res := PeriodResult{Applied: false, SidecarRows: 3, MatchedRows: matched, UnmatchedRows: unmatched, NonzeroPeriodRows: nonzero}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(b, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"applied", "sidecar_rows", "matched_rows", "unmatched_rows", "nonzero_period_rows"} {
		if _, ok := decoded[key]; !ok {
			t.Errorf("PeriodResult JSON missing key %q: %s", key, b)
		}
	}
	if decoded["applied"] != false {
		t.Errorf("dry-run PeriodResult applied = %v, want false", decoded["applied"])
	}
}

func TestPeriodSchemaAndRunPreserveColumn(t *testing.T) {
	if !strings.Contains(DDL, "effect_aura_period_ms BIGINT NOT NULL DEFAULT 0") {
		t.Fatalf("DDL missing effect_aura_period_ms BIGINT NOT NULL DEFAULT 0:\n%s", DDL)
	}
	if strings.Contains(effectSelectSQL, "effect_aura_period_ms") || strings.Contains(effectSelectSQL, "EffectAuraPeriod") {
		t.Fatalf("effectSelectSQL must not project effect_aura_period_ms: %s", effectSelectSQL)
	}
	for _, p := range projections {
		if strings.Contains(p.Columns, "effect_aura_period_ms") || strings.Contains(p.DigestQuery, "effect_aura_period_ms") {
			t.Errorf("projection %s column/digest list must stay unchanged: columns=%q digest=%q", p.Table, p.Columns, p.DigestQuery)
		}
	}
	if OriginKey != "client-db2-spell-tokens" || ParserVersion != "pgsidecarspell-v1" || ExpectedCounts["pg_spell_effect_base"] != 44371 {
		t.Fatalf("origin/parser/expected counts changed: %q %q %v", OriginKey, ParserVersion, ExpectedCounts)
	}
}
