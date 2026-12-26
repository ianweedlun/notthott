package spell

import (
	"database/sql"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestLoadPowerCostsSkipsAllZeroRows(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open :memory:: %v", err)
	}
	defer db.Close()

	if _, err := db.Exec(`
CREATE TABLE SpellPower (
  ID INTEGER PRIMARY KEY,
  SpellID INTEGER,
  OrderIndex INTEGER,
  PowerType INTEGER,
  ManaCost INTEGER,
  ManaPerSecond INTEGER,
  PowerCostPct REAL,
  PowerPctPerSecond REAL
);
INSERT INTO SpellPower (ID, SpellID, OrderIndex, PowerType, ManaCost, ManaPerSecond, PowerCostPct, PowerPctPerSecond) VALUES
  (1, 101, 0, 1, 0, 0, 0, 0),
  (2, 102, 0, 0, 100, 0, 0, 0),
  (3, 103, 0, 1, 0, 0, 0, 0),
  (4, 103, 1, 0, 50, 0, 0, 0),
  (5, 104, 0, 1, 0, 0, 0, 0),
  (6, 104, 1, 1, 0, 0, 0, 0);
`); err != nil {
		t.Fatalf("seed SpellPower: %v", err)
	}

	ptInfo := map[int64]powerTypeInfo{
		0: {Name: "Mana", Mod: 2},
		1: {Name: "Rage", Mod: 1},
	}
	out, err := loadPowerCosts(db, ptInfo)
	if err != nil {
		t.Fatalf("loadPowerCosts: %v", err)
	}
	for _, zeroOnly := range []int64{101, 104} {
		if v, ok := out[zeroOnly]; ok {
			t.Errorf("zero-only spell %d must be absent from map, got %q", zeroOnly, v)
		}
	}
	if got := out[102]; got != "50 Mana" {
		t.Errorf("out[102] = %q, want %q", got, "50 Mana")
	}
	if got := out[103]; got != "25 Mana" || strings.Contains(got, "0 Rage") {
		t.Errorf("out[103] = %q, want exactly %q (no zero-cost part)", got, "25 Mana")
	}
	for sid, v := range out {
		if v == "" {
			t.Errorf("out[%d] is empty string; empty power_cost must never be emitted", sid)
		}
	}
}
