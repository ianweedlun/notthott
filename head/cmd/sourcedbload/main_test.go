package main

import (
	"reflect"
	"testing"
)

func TestLuaParserTables(t *testing.T) {
	src := `FLT.X = {
  {profession="Alchemy", items={
    {name="Mana Well", id=279956, skill=20, effect="Regen; x", reagents="Peacebloom x1, Empty Vial x1"},
    {name="Lone", icon="Interface\\Icons\\Spell_Fire_Fire", skill=1, effect="Cook.", reagents="Simple Wood x2"},
  }},
  {profession="Cooking", items={
    {name="Iron Oven", id=279982, skill=300, effect="Oven.", reagents="Simple Flour x10"},
  }},
}`
	v, err := parseLuaAssignment(src, "FLT.X")
	if err != nil {
		t.Fatal(err)
	}
	top, ok := v.(*luaTable)
	if !ok || len(top.Arr) != 2 {
		t.Fatalf("top = %T %v", v, v)
	}
	first := top.Arr[0].(*luaTable)
	if p, _ := first.getStr("profession"); p != "Alchemy" {
		t.Errorf("profession=%q", p)
	}
	items, _ := first.getTable("items")
	if len(items.Arr) != 2 {
		t.Fatalf("items=%d", len(items.Arr))
	}
	mw := items.Arr[0].(*luaTable)
	if name, _ := mw.getStr("name"); name != "Mana Well" {
		t.Errorf("name=%q", name)
	}
	if idf, _ := mw.getNum("id"); idf != 279956 {
		t.Errorf("id=%v", idf)
	}
	lone := items.Arr[1].(*luaTable)
	if _, hasID := lone.getNum("id"); hasID {
		t.Errorf("icon-only entry unexpectedly has id")
	}
	regs := parseReagentString("Peacebloom x1, Empty Vial x12, Mystery")
	want := []reagent{{Name: "Peacebloom", Count: 1}, {Name: "Empty Vial", Count: 12}, {Name: "Mystery", Count: 1}}
	if !reflect.DeepEqual(regs, want) {
		t.Errorf("reagents=%+v want %+v", regs, want)
	}
}

func TestLuaParserStationMapAndScalars(t *testing.T) {
	src := "FLT.RECIPE_STATION = {\n [3449] = \"Fermenter\", -- comment\n [3778] = \"Tanning Rack\",\n}"
	v, err := parseLuaAssignment(src, "FLT.RECIPE_STATION")
	if err != nil {
		t.Fatal(err)
	}
	st := v.(*luaTable)
	if len(st.Int) != 2 || st.Int[3449] != "Fermenter" || st.Int[3778] != "Tanning Rack" {
		t.Errorf("station=%v", st.Int)
	}
	// positional numbers, booleans, nested empty table
	v2, err := parseLuaAssignment("FLT.Y = {7, 80, 0.24, true, false, {}}", "FLT.Y")
	if err != nil {
		t.Fatal(err)
	}
	tb := v2.(*luaTable)
	if len(tb.Arr) != 6 || tb.Arr[0] != float64(7) || tb.Arr[2] != 0.24 || tb.Arr[3] != true || tb.Arr[4] != false {
		t.Errorf("arr=%v", tb.Arr)
	}
	if _, ok := tb.Arr[5].(*luaTable); !ok {
		t.Errorf("empty table type %T", tb.Arr[5])
	}
	if _, err := parseLuaAssignment("nothing here", "FLT.Y"); err == nil {
		t.Errorf("missing assignment accepted")
	}
}

func TestAllowWriteToDatabaseInterlock(t *testing.T) {
	cases := []struct {
		name         string
		db           string
		apply, allow bool
		confirm      string
		want         bool
	}{
		{"dry-run scratch", "orch_test_x", false, false, "", false},
		{"apply scratch", "orch_test_x", true, false, "", true},
		{"apply prod no flags", prodDBName, true, false, "", false},
		{"apply prod allow only", prodDBName, true, true, "", false},
		{"apply prod confirm only", prodDBName, true, false, prodDBName, false},
		{"apply prod wrong confirm", prodDBName, true, true, "oracle_v3", false},
		{"apply prod both flags", prodDBName, true, true, prodDBName, true},
		{"dry-run prod both flags still false", prodDBName, false, true, prodDBName, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := allowWriteToDatabase(tc.db, tc.apply, tc.allow, tc.confirm); got != tc.want {
				t.Errorf("allowWriteToDatabase(%q,%v,%v,%q)=%v want %v", tc.db, tc.apply, tc.allow, tc.confirm, got, tc.want)
			}
		})
	}
}

func TestParseOnly(t *testing.T) {
	all, err := parseOnly("all")
	if err != nil || len(all) != 6 {
		t.Errorf("all=%v err=%v", all, err)
	}
	one, err := parseOnly("client,dondata")
	if err != nil || len(one) != 2 || !one["client"] || !one["dondata"] {
		t.Errorf("one=%v err=%v", one, err)
	}
	if _, err := parseOnly("bogus"); err == nil {
		t.Errorf("bogus --only accepted")
	}
}

func TestInteriorPointFor(t *testing.T) {
	f := dungeonFloor{MapID: 33, AreaID: 209, FloorIndex: 1, xMin: -315, xMax: -61, yMin: 2055, yMax: 2436}
	zmin := 126.49
	f.ZMin = &zmin
	pt, ok := interiorPointFor(f, -188, 2245.5, 130)
	if !ok {
		t.Fatal("expected in-bounds point")
	}
	// u = 100*(2436-2245.5)/(2436-2055)=50.0 ; v=100*(-61+188)/(-61+315)=50.0
	if pt.UPct != 50 || pt.VPct != 50 {
		t.Errorf("pct u=%v v=%v want 50/50", pt.UPct, pt.VPct)
	}
	if _, ok := interiorPointFor(f, -188, 2245.5, 100); ok {
		t.Errorf("below z_min accepted")
	}
	if _, ok := interiorPointFor(f, -500, 2245.5, 130); ok {
		t.Errorf("out of bounds x accepted")
	}
}

func TestWhatItDropsSpecificCountSemantics(t *testing.T) {
	// d values: {specificCount=2, item1,pct1, item2,pct2, tailItem,tailPct}
	vals, err := parseFloatList("2,2590,35.4,1476,0,1210,0.02")
	if err != nil {
		t.Fatal(err)
	}
	specific := int(vals[0])
	var pairs [][2]float64
	for k := 0; k < specific; k++ {
		pairs = append(pairs, [2]float64{vals[1+2*k], vals[2+2*k]})
	}
	if len(pairs) != 2 || pairs[0] != [2]float64{2590, 35.4} || pairs[1] != [2]float64{1476, 0} {
		t.Errorf("pairs=%v (world-drop tail must be excluded)", pairs)
	}
}
