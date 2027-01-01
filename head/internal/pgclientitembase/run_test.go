package pgclientitembase

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

func findAssertion(out []AssertionOut, kind, property, id string) *AssertionOut {
	for i := range out {
		if out[i].Kind == kind && out[i].Property == property && out[i].EntityID == id {
			return &out[i]
		}
	}
	return nil
}

func sparseRow(id int64, display, desc any) VaultRow {
	return VaultRow{RecordKind: "ItemSparse", RecordKey: strconv.FormatInt(id, 10), Payload: map[string]any{
		"ID": id, "Display_lang": display, "Description_lang": desc,
		"OverallQualityID": int64(2), "ItemLevel": int64(10), "RequiredLevel": int64(1),
		"InventoryType": int64(0), "SellPrice": int64(5), "BuyPrice": int64(7), "AllowableClass": int64(-1),
	}}
}
func itemRow(id int64, icon, classID, subID any) VaultRow {
	return VaultRow{RecordKind: "Item", RecordKey: strconv.FormatInt(id, 10), Payload: map[string]any{
		"ID": id, "IconFileDataID": icon, "ClassID": classID, "SubclassID": subID,
	}}
}

func TestBuildAssertionsRules(t *testing.T) {
	rows := []VaultRow{
		sparseRow(1, "Name \t\r\n", "Desc \n "),
		itemRow(1, int64(99), int64(4), int64(2)),
		// icon without sparse
		itemRow(2, int64(100), int64(0), int64(0)),
		// sparse missing -> class skipped, but icon present (id 3 has no sparse)
		itemRow(3, int64(101), int64(5), int64(1)),
		// class present subclass null
		sparseRow(4, "Four", "d4"),
		itemRow(4, int64(102), int64(7), nil),
		// empty display
		sparseRow(5, "", "d5"),
		itemRow(5, int64(103), int64(0), int64(0)),
		// json.Number allowable -1 via sparse 6
		{RecordKind: "ItemSparse", RecordKey: "6", Payload: map[string]any{"ID": json.Number("6"), "Display_lang": "Six", "Description_lang": "d6", "AllowableClass": json.Number("-1")}},
		itemRow(6, int64(104), int64(1), int64(1)),
	}
	es := map[string]bool{"item:1": true, "item_detail:1": true, "item:2": true, "item:3": true, "item:4": true, "item_detail:4": true, "item:5": true, "item_detail:5": true, "item:6": true, "item_detail:6": true}
	// note item_detail:2,3 intentionally absent
	out, err := BuildAssertions(rows, es)
	if err != nil {
		t.Fatal(err)
	}
	// name rstrip, description raw
	if a := findAssertion(out, "item", "name", "1"); a == nil || string(a.ValueJSON) != `"Name"` {
		t.Errorf("name 1 = %v", a)
	}
	if a := findAssertion(out, "item_detail", "description", "1"); a == nil || string(a.ValueJSON) != `"Desc \n "` {
		t.Errorf("description 1 = %v", a)
	}
	// allowable -1
	if a := findAssertion(out, "item", "allowable_class", "1"); a == nil || string(a.ValueJSON) != `-1` {
		t.Errorf("allowable 1 = %v", a)
	}
	if a := findAssertion(out, "item", "allowable_class", "6"); a == nil || string(a.ValueJSON) != `-1` {
		t.Errorf("allowable json.Number = %v", a)
	}
	// icon without sparse
	if a := findAssertion(out, "item", "icon_id", "2"); a == nil || string(a.ValueJSON) != `100` {
		t.Errorf("icon 2 = %v", a)
	}
	// class skipped when sparse missing (id3) and no item_detail entity anyway; also name absent
	if a := findAssertion(out, "item_detail", "class_id", "3"); a != nil {
		t.Errorf("class 3 should be skipped, got %v", a)
	}
	// class skipped when subclass null (id4)
	if a := findAssertion(out, "item_detail", "class_id", "4"); a != nil {
		t.Errorf("class 4 should be skipped (subclass null), got %v", a)
	}
	// empty display emits ""
	if a := findAssertion(out, "item", "name", "5"); a == nil || string(a.ValueJSON) != `""` {
		t.Errorf("empty name 5 = %v", a)
	}
	// ClassID=0 emits 0 for id5
	if a := findAssertion(out, "item_detail", "class_id", "5"); a == nil || string(a.ValueJSON) != `0` {
		t.Errorf("class 5 = %v", a)
	}
	// source checks
	if a := findAssertion(out, "item", "allowable_class", "1"); a.Source != "client:ItemSparse.AllowableClass" {
		t.Errorf("allowable source %q", a.Source)
	}
	if a := findAssertion(out, "item_detail", "description", "1"); a.Source != "client:ItemSparse.Description_lang" {
		t.Errorf("desc source %q", a.Source)
	}
	if a := findAssertion(out, "item_detail", "class_id", "1"); a == nil || a.Source != "client:Item.ClassID" {
		t.Errorf("class source %v", a)
	}
}

func TestIconSkippedWithoutEntity(t *testing.T) {
	rows := []VaultRow{itemRow(9, int64(55), int64(1), int64(1))}
	out, _ := BuildAssertions(rows, map[string]bool{})
	if findAssertion(out, "item", "icon_id", "9") != nil {
		t.Fatal("icon should be skipped without entity")
	}
	out, _ = BuildAssertions(rows, map[string]bool{"item:9": true})
	if findAssertion(out, "item", "icon_id", "9") == nil {
		t.Fatal("icon should emit with entity")
	}
}

func TestClassSkippedWithoutSparseEvenWithDetailEntity(t *testing.T) {
	rows := []VaultRow{itemRow(10, int64(1), int64(3), int64(4))}
	es := map[string]bool{"item:10": true, "item_detail:10": true}
	out, _ := BuildAssertions(rows, es)
	if findAssertion(out, "item_detail", "class_id", "10") != nil {
		t.Fatal("class should be skipped without sparse")
	}
}

func TestRunGoPureImportsAST(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "run.go", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	banned := map[string]bool{"os": true, "database/sql": true, "github.com/jackc/pgx/v5": true, "github.com/jackc/pgx/v5/pgxpool": true, "modernc.org/sqlite": true, "io/ioutil": true, "os/exec": true}
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		if banned[p] {
			t.Errorf("run.go imports banned %q", p)
		}
	}
}

func TestDigestAndCountsDeterministic(t *testing.T) {
	rows := []VaultRow{sparseRow(1, "A", "d"), itemRow(1, int64(2), int64(3), int64(4))}
	es := map[string]bool{"item:1": true, "item_detail:1": true}
	out, _ := BuildAssertions(rows, es)
	d1 := AssertionDigest(out)
	// reversed input order should give same sorted digest
	rev := append([]AssertionOut(nil), out...)
	for i, j := 0, len(rev)-1; i < j; i, j = i+1, j-1 {
		rev[i], rev[j] = rev[j], rev[i]
	}
	if AssertionDigest(rev) != d1 {
		t.Error("digest not order-independent")
	}
	c := CountsByKey(out)
	if c["item.name"] != 1 || c["item.icon_id"] != 1 || c["item_detail.description"] != 1 {
		t.Errorf("counts %v", c)
	}
	// sorted by Kind, Property, numeric id
	for i := 1; i < len(out); i++ {
		a, b := out[i-1], out[i]
		if a.Kind == b.Kind && a.Property == b.Property {
			ai, _ := strconv.ParseInt(a.EntityID, 10, 64)
			bi, _ := strconv.ParseInt(b.EntityID, 10, 64)
			if ai > bi {
				t.Error("not sorted numeric")
			}
		}
	}
}
