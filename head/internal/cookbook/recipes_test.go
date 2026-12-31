package cookbook

import (
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func testSnap() SnapshotMeta {
	return SnapshotMeta{SnapshotID: 2, OriginKey: "client-db2-item-pet-food", ClientBuild: "1.60.1.71619", FileSHA256: "deadbeef"}
}

func labelRow(kind string, id int64, name string) VaultRow {
	return VaultRow{
		RecordKind: kind, RecordKey: strconv.FormatInt(id, 10),
		Payload: map[string]any{"id": float64(id), "name": name},
	}
}

func decodeLabel(t *testing.T, raw []byte) string {
	t.Helper()
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("value_json %q is not a JSON string scalar: %v", raw, err)
	}
	return s
}

func TestPetFoodLabels(t *testing.T) {
	rows := []VaultRow{
		labelRow("db2_item_pet_food", 1, "Meat"),
		labelRow("db2_item_pet_food", 2, "Fish"),
		labelRow("db2_item_pet_food", 3, "Cheese"),
		labelRow("db2_item_pet_food", 4, "Bread"),
		labelRow("db2_item_pet_food", 5, "Fungus"),
		labelRow("db2_item_pet_food", 6, "Fruit"),
		labelRow("db2_item_pet_food", 7, "Raw Meat"),
		labelRow("db2_item_pet_food", 8, "Raw Fish"),
	}
	out := SortAssertions(PetFoodLabels(rows, testSnap()))
	if len(out) != 8 {
		t.Fatalf("got %d assertions, want 8", len(out))
	}
	want := []string{"Meat", "Fish", "Cheese", "Bread", "Fungus", "Fruit", "Raw Meat", "Raw Fish"}
	for i, a := range out {
		if a.Kind != "item_pet_food" || a.Property != "name" || a.Rank != "preferred" ||
			a.OriginKey != "client-db2-item-pet-food" || a.Layer != "client" ||
			a.Source != "client:ItemPetFood" || a.TargetBuild != "1.60.1.71619" {
			t.Errorf("assertion %d metadata = %+v", i, a)
		}
		if a.EntityID != strconv.Itoa(i+1) {
			t.Errorf("assertion %d entity_id = %q, want %d", i, a.EntityID, i+1)
		}
		if got := decodeLabel(t, a.ValueJSON); got != want[i] {
			t.Errorf("assertion %d label = %q, want %q", i, got, want[i])
		}
	}
}

func TestMapNamesSkipsEmpty(t *testing.T) {
	rows := []VaultRow{
		labelRow("db2_map", 0, "Eastern Kingdoms"),
		labelRow("db2_map", 1, "Kalimdor"),
		labelRow("db2_map", 99, ""),
		labelRow("db2_map", 100, "   "),
	}
	out := SortAssertions(MapNames(rows, testSnap()))
	if len(out) != 2 {
		t.Fatalf("got %d assertions, want 2 (empty/whitespace skipped)", len(out))
	}
	if out[0].Kind != "map" || out[0].OriginKey != "client-db2-map" || out[0].Source != "client:Map" {
		t.Errorf("metadata = %+v", out[0])
	}
	if got := decodeLabel(t, out[1].ValueJSON); got != "Kalimdor" {
		t.Errorf("second label = %q", got)
	}
}

func TestSkillLineNamesSkipsEmpty(t *testing.T) {
	rows := []VaultRow{
		labelRow("db2_skill_line", 171, "Alchemy"),
		labelRow("db2_skill_line", 164, "Blacksmithing"),
		labelRow("db2_skill_line", 129, "First Aid"),
		labelRow("db2_skill_line", 165, "Leatherworking"),
		labelRow("db2_skill_line", 999, ""),
		labelRow("db2_skill_line", 998, "  "),
	}
	out := SortAssertions(SkillLineNames(rows, testSnap()))
	if len(out) != 4 {
		t.Fatalf("got %d assertions, want 4", len(out))
	}
	byID := map[string]string{}
	for _, a := range out {
		if a.Kind != "skill_line" || a.OriginKey != "client-db2-skill-line" || a.Source != "client:SkillLine" {
			t.Errorf("metadata = %+v", a)
		}
		byID[a.EntityID] = decodeLabel(t, a.ValueJSON)
	}
	want := map[string]string{"129": "First Aid", "164": "Blacksmithing", "165": "Leatherworking", "171": "Alchemy"}
	if !reflect.DeepEqual(byID, want) {
		t.Errorf("byID = %v, want %v", byID, want)
	}
}

func mountRows() []VaultRow {
	mt := func(id, c0, c1 int64) VaultRow {
		return VaultRow{RecordKind: "db2_mount_type", RecordKey: strconv.FormatInt(id, 10),
			Payload: map[string]any{"id": float64(id), "cap0": float64(c0), "cap1": float64(c1)}}
	}
	mc := func(id, mod, req int64) VaultRow {
		return VaultRow{RecordKind: "db2_mount_capability", RecordKey: strconv.FormatInt(id, 10),
			Payload: map[string]any{"id": float64(id), "mod_spell_aura_id": float64(mod), "req_spell_aura_id": float64(req)}}
	}
	se := func(spell, idx, aura int64, pts float64) VaultRow {
		return VaultRow{RecordKind: "db2_mount_speed_spell_effect",
			RecordKey: strconv.FormatInt(spell, 10) + ":" + strconv.FormatInt(idx, 10),
			Payload:   map[string]any{"spell_id": float64(spell), "effect_index": float64(idx), "effect_aura": float64(aura), "effect_base_points_f": pts}}
	}
	return []VaultRow{
		mt(1, 10, 10), // same cap1 -> no alt
		mt(2, 10, 20), // distinct cap1 -> alt
		mt(3, 30, 0),  // ModSpellAuraID=0 falls back to ReqSpellAuraID
		mt(4, 40, 0),  // capability with no speed spell -> skipped
		mc(10, 1000, 0),
		mc(20, 2000, 0),
		mc(30, 0, 3000),
		mc(40, 0, 0),
		se(1000, 0, 32, 100.0),
		se(2000, 0, 32, 60.0),
		se(3000, 1, 99, 999.0), // non-32 aura must be ignored...
		se(3000, 0, 32, 60.0),  // ...in favour of the aura-32 row
	}
}

func TestMountSpeedsFormula(t *testing.T) {
	out := SortAssertions(MountSpeeds(mountRows(), testSnap()))
	if len(out) != 3 {
		t.Fatalf("got %d assertions, want 3 (id 4 skipped): %+v", len(out), out)
	}
	got := map[string]string{}
	for _, a := range out {
		if a.Kind != "mount_type" || a.Property != "speed" || a.OriginKey != "client-db2-mount-speed" ||
			a.Source != "client:MountType+MountCapability+SpellEffect" {
			t.Errorf("metadata = %+v", a)
		}
		got[a.EntityID] = string(a.ValueJSON)
	}
	want := map[string]string{
		"1": `{"primary":100}`,
		"2": `{"primary":100,"alt":60}`,
		"3": `{"primary":60}`,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestMountSpeedsLegacy28 replays the pinned client DB2 mount rows
// (30 MountTypes, 27 MountCapabilities, the two speed spells) and
// compares the result against the legacy hand-maintained mountSpeeds
// table of 28 (primary, alt) pairs.
func TestMountSpeedsLegacy28(t *testing.T) {
	mt := [][3]int64{
		{241, 258, 0}, {283, 315, 0}, {453, 553, 0}, {454, 554, 0}, {455, 539, 0},
		{456, 540, 0}, {457, 541, 0}, {458, 542, 0}, {459, 543, 0}, {460, 544, 0},
		{461, 545, 0}, {462, 546, 0}, {463, 547, 0}, {464, 548, 0}, {465, 549, 0},
		{466, 550, 0}, {467, 551, 0}, {468, 552, 0}, {469, 537, 0}, {470, 538, 0},
		{471, 555, 0}, {472, 556, 0}, {473, 557, 0}, {474, 558, 0}, {475, 555, 0},
		{476, 554, 0}, {479, 563, 0}, {485, 554, 553}, {487, 570, 0}, {488, 571, 0},
	}
	mc := [][3]int64{
		{258, 86458, 0}, {315, 0, 0}, {537, 86457, 0}, {538, 86458, 0}, {539, 86457, 0},
		{540, 86458, 0}, {541, 86457, 0}, {542, 86458, 0}, {543, 86457, 0}, {544, 86458, 0},
		{545, 86457, 0}, {546, 86458, 0}, {547, 86457, 0}, {548, 86458, 0}, {549, 86457, 0},
		{550, 86458, 0}, {551, 86457, 0}, {552, 86458, 0}, {553, 86457, 0}, {554, 86458, 0},
		{555, 86457, 0}, {556, 86458, 0}, {557, 86458, 0}, {558, 86457, 0}, {563, 0, 0},
		{570, 86458, 0}, {571, 86458, 0},
	}
	var rows []VaultRow
	for _, m := range mt {
		rows = append(rows, VaultRow{RecordKind: "db2_mount_type", RecordKey: strconv.FormatInt(m[0], 10),
			Payload: map[string]any{"id": float64(m[0]), "cap0": float64(m[1]), "cap1": float64(m[2])}})
	}
	for _, c := range mc {
		rows = append(rows, VaultRow{RecordKind: "db2_mount_capability", RecordKey: strconv.FormatInt(c[0], 10),
			Payload: map[string]any{"id": float64(c[0]), "mod_spell_aura_id": float64(c[1]), "req_spell_aura_id": float64(c[2])}})
	}
	for _, se := range []struct {
		spell int64
		pts   float64
	}{{86457, 60.0}, {86458, 100.0}} {
		rows = append(rows, VaultRow{RecordKind: "db2_mount_speed_spell_effect",
			RecordKey: strconv.FormatInt(se.spell, 10) + ":0",
			Payload:   map[string]any{"spell_id": float64(se.spell), "effect_index": float64(0), "effect_aura": float64(32), "effect_base_points_f": se.pts}})
	}

	type speed struct{ primary, alt int }
	want := map[string]speed{
		"241": {100, 0}, "453": {60, 0}, "454": {100, 0}, "455": {60, 0},
		"456": {100, 0}, "457": {60, 0}, "458": {100, 0}, "459": {60, 0},
		"460": {100, 0}, "461": {60, 0}, "462": {100, 0}, "463": {60, 0},
		"464": {100, 0}, "465": {60, 0}, "466": {100, 0}, "467": {60, 0},
		"468": {100, 0}, "469": {60, 0}, "470": {100, 0}, "471": {60, 0},
		"472": {100, 0}, "473": {100, 0}, "474": {60, 0}, "475": {60, 0},
		"476": {100, 0}, "485": {100, 60}, "487": {100, 0}, "488": {100, 0},
	}
	out := MountSpeeds(rows, testSnap())
	if len(out) != len(want) {
		t.Fatalf("got %d mount speed assertions, want %d", len(out), len(want))
	}
	for _, a := range out {
		var v struct {
			Primary int `json:"primary"`
			Alt     int `json:"alt"`
		}
		if err := json.Unmarshal(a.ValueJSON, &v); err != nil {
			t.Fatalf("entity %s value %q: %v", a.EntityID, a.ValueJSON, err)
		}
		w, ok := want[a.EntityID]
		if !ok {
			t.Errorf("unexpected mount type %s", a.EntityID)
			continue
		}
		if v.Primary != w.primary || v.Alt != w.alt {
			t.Errorf("mount %s = %+v, want %+v", a.EntityID, v, w)
		}
	}
}

func TestDigestDeterministicUnderShuffle(t *testing.T) {
	rows := mountRows()
	reversed := make([]VaultRow, len(rows))
	for i, r := range rows {
		reversed[len(rows)-1-i] = r
	}
	d1 := AssertionDigest(MountSpeeds(rows, testSnap()))
	d2 := AssertionDigest(MountSpeeds(reversed, testSnap()))
	if d1 != d2 {
		t.Errorf("digest differs under input shuffle: %s vs %s", d1, d2)
	}
	if len(d1) != 64 {
		t.Errorf("digest %q is not 64-hex", d1)
	}
	// Label recipe digest is likewise order-independent.
	pf := []VaultRow{
		labelRow("db2_item_pet_food", 2, "Fish"),
		labelRow("db2_item_pet_food", 1, "Meat"),
		labelRow("db2_item_pet_food", 8, "Raw Fish"),
	}
	pfRev := []VaultRow{pf[2], pf[1], pf[0]}
	if AssertionDigest(PetFoodLabels(pf, testSnap())) != AssertionDigest(PetFoodLabels(pfRev, testSnap())) {
		t.Error("pet food digest differs under shuffle")
	}
}

func TestRecipeFilesContainNoSQLite(t *testing.T) {
	for _, name := range []string{"recipes.go", "runner.go", "schema.go"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if strings.Contains(strings.ToLower(string(data)), "sqlite") {
			t.Errorf("%s must not reference sqlite: recipes run pure PG-to-PG from the Vault", name)
		}
	}
}

func TestFindRecipeAliases(t *testing.T) {
	for name, wantKey := range map[string]string{
		"item-pet-food":           "client/item-pet-food",
		"map-names":               "client/map-names",
		"skill-line-names":        "client/skill-line-names",
		"mount-speeds":            "client/mount-speeds",
		"client/item-pet-food@v1": "client/item-pet-food",
		"client/mount-speeds":     "client/mount-speeds",
		"client/skill-line-names": "client/skill-line-names",
		"client/map-names":        "client/map-names",
	} {
		def, ok := FindRecipe(name)
		if !ok || def.Key != wantKey || def.Version != "v1" {
			t.Errorf("FindRecipe(%q) = %+v, %v; want key %q", name, def, ok, wantKey)
		}
	}
	if _, ok := FindRecipe("nope"); ok {
		t.Error("unknown recipe resolved")
	}
}
