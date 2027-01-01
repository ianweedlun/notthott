package pgsidecarbuilddiff

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func createDB(t *testing.T, path string, stmts []string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
}

func tinyPair(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	a := filepath.Join(dir, "wowf-1.60.1.71542.sqlite")
	b := filepath.Join(dir, "wowf-1.60.1.71619.sqlite")
	common := []string{
		`CREATE TABLE _meta (key TEXT, value TEXT)`,
		`CREATE TABLE Item (ID INTEGER PRIMARY KEY, Name_lang TEXT, Value INT)`,
		`CREATE TABLE SpellEffect (ID INTEGER PRIMARY KEY, SpellID INT, Effect INT, EffectAura INT, Name_lang TEXT)`,
		`CREATE TABLE SpellName (ID INTEGER PRIMARY KEY, Name_lang TEXT)`,
		`CREATE TABLE NoPK (Name TEXT)`,
	}
	createDB(t, a, append(append([]string{}, common...),
		`INSERT INTO _meta VALUES ('build_version','1.60.1.71542'),('build_key','aaaa')`,
		`INSERT INTO Item VALUES (1,'Old Sword',10),(2,'Shield',5)`,
		`INSERT INTO SpellEffect VALUES (100, 9000, 1, 4, 'fx')`,
		`INSERT INTO SpellName VALUES (9000,'Fireball')`,
		`INSERT INTO NoPK VALUES ('x')`,
	))
	createDB(t, b, append(append([]string{}, common...),
		`INSERT INTO _meta VALUES ('build_version','1.60.1.71619'),('build_key','bbbb')`,
		`INSERT INTO Item VALUES (2,'Shield',6),(3,'New Bow',9)`,
		`INSERT INTO SpellEffect VALUES (100, 9000, 2, 4, 'fx')`,
		`INSERT INTO SpellName VALUES (9000,'Fireball')`,
		`INSERT INTO NoPK VALUES ('x')`,
	))
	return a, b
}

func findPayload(t *testing.T, res Result, name string) TablePayload {
	t.Helper()
	for _, tp := range res.Tables {
		if tp.Name == name {
			return tp
		}
	}
	t.Fatalf("table %s not found in %+v", name, res.Tables)
	return TablePayload{}
}

func TestNormalizeDBValue(t *testing.T) {
	if got := normalizeDBValue(nil); got != "\x00NULL" {
		t.Fatalf("nil = %q", got)
	}
	if got := normalizeDBValue(int64(42)); got != "42" {
		t.Fatalf("int64 = %q", got)
	}
	if got := normalizeDBValue(float64(1)); got != "1" {
		t.Fatalf("float 1 = %q", got)
	}
	if got := normalizeDBValue(float64(1.5)); got != "1.5" {
		t.Fatalf("float 1.5 = %q", got)
	}
	if got := normalizeDBValue([]byte("x")); got != "x" {
		t.Fatalf("bytes = %q", got)
	}
	if got := normalizeDBValue("y"); got != "y" {
		t.Fatalf("string = %q", got)
	}
	// Numeric equality across int/float representations.
	if normalizeDBValue(int64(7)) != normalizeDBValue(float64(7)) {
		t.Fatal("int/float 7 should normalize equal")
	}
}

func TestBuildLabelAndNum(t *testing.T) {
	if got := buildLabel("/x/wowf-1.60.1.71542.sqlite", map[string]string{"build_version": "1.60.1.71542"}); got != "1.60.1.71542" {
		t.Fatalf("label from meta = %q", got)
	}
	if got := buildLabel("/x/wowf-1.60.1.71619.sqlite", map[string]string{}); got != "1.60.1.71619" {
		t.Fatalf("label from path = %q", got)
	}
	if got := BuildNum("1.60.1.71619"); got != 71619 {
		t.Fatalf("num = %d", got)
	}
	_ = os.Stdout
}

func TestCompareTinySQLite(t *testing.T) {
	a, b := tinyPair(t)
	res, err := Compute(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if res.BuildA != "1.60.1.71542" || res.BuildB != "1.60.1.71619" {
		t.Fatalf("builds %q %q", res.BuildA, res.BuildB)
	}
	if res.BuildKeyA != "aaaa" || res.BuildKeyB != "bbbb" {
		t.Fatalf("build keys %q %q", res.BuildKeyA, res.BuildKeyB)
	}
	if res.SHA256A == "" || res.SHA256A == res.SHA256B {
		t.Fatalf("shas %q %q", res.SHA256A, res.SHA256B)
	}
	item := findPayload(t, res, "Item")
	if item.SkipReason != "" || item.RowsA != 2 || item.RowsB != 2 || item.NetDelta != 0 {
		t.Fatalf("item summary %+v", item)
	}
	if item.Added != 1 || item.Removed != 1 || item.Modified != 1 {
		t.Fatalf("item counts %+v", item)
	}
	if len(item.AddedList) != 1 || item.AddedList[0].ID != 3 || item.AddedList[0].Label != "New Bow" {
		t.Fatalf("added %+v", item.AddedList)
	}
	if len(item.RemovedList) != 1 || item.RemovedList[0].ID != 1 {
		t.Fatalf("removed %+v", item.RemovedList)
	}
	if len(item.ModifiedSample) != 1 || item.ModifiedSample[0].RowID != 2 {
		t.Fatalf("sample %+v", item.ModifiedSample)
	}
	if len(item.ModifiedSample[0].Changes) != 1 || item.ModifiedSample[0].Changes[0].Field != "Value" ||
		item.ModifiedSample[0].Changes[0].From != "5" || item.ModifiedSample[0].Changes[0].To != "6" {
		t.Fatalf("changes %+v", item.ModifiedSample[0].Changes)
	}
	if item.ModifiedAll == nil || len(item.ModifiedAll) != 0 {
		t.Fatalf("non-directional modified_all should be empty non-nil: %+v", item.ModifiedAll)
	}
	se := findPayload(t, res, "SpellEffect")
	if se.Modified != 1 || len(se.ModifiedAll) != 1 {
		t.Fatalf("spelleffect %+v", se)
	}
	m := se.ModifiedAll[0]
	if m.SpellID != 9000 || m.Effect != 1 || m.EffectAura != 4 || m.SpellName != "Fireball" {
		t.Fatalf("directional row %+v", m)
	}
	nopk := findPayload(t, res, "NoPK")
	if nopk.SkipReason != "no integer ID primary key" {
		t.Fatalf("nopk skip %q", nopk.SkipReason)
	}
	if res.TablesChanged != 2 {
		t.Fatalf("changed=%d unchanged=%d tables=%+v", res.TablesChanged, res.TablesUnchanged, res.Tables)
	}
}
