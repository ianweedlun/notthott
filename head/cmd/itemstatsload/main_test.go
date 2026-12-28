package main

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestItemStatsMigrationSQLSidecarOnly(t *testing.T) {
	up := strings.ToUpper(itemStatsMigrationSQL)
	for _, forbidden := range []string{"STATEMENTS", "FIELD_PROVENANCE_MAT", "ENTITIES", "QUALIFIERS", "ALTER TABLE", "DROP TABLE", "INSERT INTO"} {
		if strings.Contains(up, forbidden) {
			t.Errorf("migration SQL contains forbidden %q", forbidden)
		}
	}
	for _, want := range []string{
		"CREATE TABLE IF NOT EXISTS PUBLIC.ITEM_STATS",
		"PRIMARY KEY (ITEM_ID, STAT_TYPE_ID)",
		"CREATE INDEX IF NOT EXISTS IDX_ITEM_STATS_TYPE_VAL",
		"VALUE_UNROUNDED REAL NOT NULL",
	} {
		if !strings.Contains(up, want) {
			t.Errorf("migration SQL missing %q", want)
		}
	}
}

func TestComputeItemStatRowsTempSQLite(t *testing.T) {
	path := t.TempDir() + "/mini.sqlite"
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var cols []string
	cols = append(cols, "ID INTEGER PRIMARY KEY", "ItemLevel INTEGER", "OverallQualityID INTEGER", "InventoryType INTEGER",
		"ItemSquishEraID INTEGER DEFAULT 0", "PlayerLevelToItemLevelCurveID INTEGER DEFAULT 0", "ItemLevelOffsetCurveID INTEGER DEFAULT 0")
	for i := 0; i < 10; i++ {
		cols = append(cols, fmt.Sprintf("StatModifier_bonusStat_%d INTEGER DEFAULT -1", i), fmt.Sprintf("StatPercentEditor_%d INTEGER DEFAULT 0", i), fmt.Sprintf("StatPercentageOfSocket_%d REAL DEFAULT 0", i))
	}
	mustExec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("exec %q: %v", q, err)
		}
	}
	mustExec("CREATE TABLE ItemSparse (" + strings.Join(cols, ", ") + ")")
	mustExec("CREATE TABLE Item (ID INTEGER PRIMARY KEY, SubclassID INTEGER)")

	randCols := []string{"ID INTEGER PRIMARY KEY"}
	for _, p := range []string{"GoodF_", "SuperiorF_", "EpicF_"} {
		for i := 0; i < 5; i++ {
			randCols = append(randCols, fmt.Sprintf("%s%d REAL", p, i))
		}
	}
	mustExec("CREATE TABLE RandPropPoints (" + strings.Join(randCols, ", ") + ")")
	// ilvl 80 EpicF_3 = 23.0; ilvl 13 GoodF_0 = 3.0.
	mustExec("INSERT INTO RandPropPoints (ID, GoodF_0, EpicF_3) VALUES (80, 10, 23.0), (13, 3.0, 30)")

	insertItem := func(id, ilvl, q, inv, sub, b0 int, spe0 int64) {
		t.Helper()
		mustExec(fmt.Sprintf("INSERT INTO Item (ID, SubclassID) VALUES (%d, %d)", id, sub))
		mustExec(fmt.Sprintf("INSERT INTO ItemSparse (ID, ItemLevel, OverallQualityID, InventoryType, StatModifier_bonusStat_0, StatPercentEditor_0) VALUES (%d, %d, %d, %d, %d, %d)",
			id, ilvl, q, inv, b0, spe0))
	}
	// 19019 Thunderfury: EpicF_3=23, slot0 bonusStat 3 spe 2174; add slots 1..3 via UPDATE.
	insertItem(19019, 80, 5, 13, 7, 3, 2174)
	mustExec(`UPDATE ItemSparse SET StatModifier_bonusStat_1=7, StatPercentEditor_1=3478, StatModifier_bonusStat_2=51, StatPercentEditor_2=3478, StatModifier_bonusStat_3=55, StatPercentEditor_3=3913 WHERE ID=19019`)
	// 821 Riverpaw: chest GoodF_0=3, b=[7,3] spe=[6667,3333].
	insertItem(821, 13, 2, 5, 0, 7, 6667)
	mustExec(`UPDATE ItemSparse SET StatModifier_bonusStat_1=3, StatPercentEditor_1=3333 WHERE ID=821`)
	// Curve-skipped item.
	insertItem(999001, 80, 5, 13, 7, 3, 2174)
	mustExec(`UPDATE ItemSparse SET ItemSquishEraID=4 WHERE ID=999001`)
	// Quality-0 Mana item (unscored quality -> skipped_unscored increments by 1).
	insertItem(6674, 1, 0, 11, 0, 0, 25000000)

	rows, itemsWithStats, skippedUnscored, err := computeItemStatRows(db)
	if err != nil {
		t.Fatalf("computeItemStatRows: %v", err)
	}
	// 2 skipped_unscored: the curve-scaled item and the poor-quality Mana item both carry nonzero stat pairs with 0 decoded rows.
	if itemsWithStats != 2 || skippedUnscored != 2 {
		t.Fatalf("itemsWithStats=%d skippedUnscored=%d, want 2 and 2", itemsWithStats, skippedUnscored)
	}
	got := map[[2]int]int{}
	for _, r := range rows {
		got[[2]int{int(r.itemID), r.statTypeID}] = r.valueInt
		if r.itemID == 19019 && r.statTypeID == 3 && r.sourceField != "ItemSparse.StatPercentEditor_0" {
			t.Errorf("source_field = %q", r.sourceField)
		}
	}
	want := map[[2]int]int{
		{19019, 3}: 5, {19019, 7}: 8, {19019, 51}: 8, {19019, 55}: 9,
		{821, 7}: 2, {821, 3}: 1,
	}
	if len(got) != len(want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("row %v = %d, want %d", k, got[k], v)
		}
	}
}
