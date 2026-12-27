package racepetimport

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func buildFixtureSQLite(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "client.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatalf("open fixture sqlite: %v", err)
	}
	defer db.Close()

	stmts := []string{
		`CREATE TABLE ChrRaces (
			ID INTEGER PRIMARY KEY, Name_lang TEXT, Short_name_lang TEXT, Lore_name_lang TEXT,
			LoreDescription_lang TEXT, Flags INTEGER, FactionID INTEGER, Alliance INTEGER,
			CreatureType INTEGER, UiDisplayOrder INTEGER, PlayableRaceBit INTEGER,
			BaseLanguage INTEGER, DefaultClassID INTEGER, CreateScreenFileDataID INTEGER,
			SelectScreenFileDataID INTEGER);`,
		`CREATE TABLE CreatureType (ID INTEGER PRIMARY KEY, Name_lang TEXT);`,
		`CREATE TABLE CharBaseInfo (ID INTEGER PRIMARY KEY, RaceID INTEGER, ClassID INTEGER);`,
		`CREATE TABLE SkillLine (ID INTEGER PRIMARY KEY, DisplayName_lang TEXT, CategoryID INTEGER, Flags INTEGER);`,
		`CREATE TABLE SkillLineAbility (ID INTEGER PRIMARY KEY, SkillLine INTEGER, Spell INTEGER,
			RaceMasks_0 INTEGER, RaceMasks_1 INTEGER, ClassMask INTEGER);`,
		`CREATE TABLE ChrRaceRacialAbility (ID INTEGER PRIMARY KEY, ChrRacesID INTEGER, Name_lang TEXT,
			Description_lang TEXT, DescriptionShort_lang TEXT, Icon INTEGER, "Order" INTEGER);`,
		`CREATE TABLE CreatureFamily (ID INTEGER PRIMARY KEY, Name_lang TEXT, PetFoodMask INTEGER,
			PetTalentType INTEGER, IconFileID INTEGER, SkillLine_0 INTEGER, SkillLine_1 INTEGER);`,
		`INSERT INTO CreatureType VALUES (7, 'Humanoid'), (2, 'Dragonkin');`,
		// Race 1: bit 0 (mask 1), Alliance 0, all text populated, 2 classes.
		// Race 2: bit 1 (mask 2), Alliance 1, empty short_name + lore_description, NULL Name_lang.
		// Race 9: non-playable (bit -1), CreateScreen=0, no classes/spells.
		`INSERT INTO ChrRaces VALUES
			(1, 'Human', 'Hu', 'Human', 'Humans are versatile.', 6291468, 1, 0, 7, 1, 0, 7, 1, 131948, 131949),
			(2, 'Orc', '', 'Orc', '', 6291468, 2, 1, 7, 5, 1, 1, 1, 132003, 0),
			(9, NULL, NULL, NULL, NULL, 1, 1, 1, 7, 0, -1, 7, 4, 0, 0);`,
		`INSERT INTO CharBaseInfo (ID, RaceID, ClassID) VALUES
			(1, 1, 1), (2, 1, 3), (3, 2, 1);`,
		// Racial SkillLine (CategoryID 9, Flags 146) vs non-racial SkillLine (CategoryID 9, Flags 128)
		// and non-racial category 6 with Flags 146 (must be excluded).
		`INSERT INTO SkillLine VALUES
			(754, 'Racial - Human', 9, 146),
			(129, 'First Aid', 9, 128),
			(118, 'Dual Wield', 6, 146);`,
		// SkillLineAbility: (3) duplicate spell deduped; (4) -2 clears only bit 0;
		// (5) non-racial skill line ignored; (6) category 6 ignored; (7) bit 32 via RaceMasks_1=1.
		`INSERT INTO SkillLineAbility (ID, SkillLine, Spell, RaceMasks_0, RaceMasks_1, ClassMask) VALUES
			(1, 754, 20597, 1, 0, 0),
			(2, 754, 20598, 1, 0, 0),
			(3, 754, 20597, 1, 0, 4),
			(4, 754, 20599, -2, 0, 0),
			(5, 129, 991, 1, 0, 0),
			(6, 118, 992, 1, 0, 0),
			(7, 754, 1259416, 0, 1, 0);`,
		// Race 95 tests PlayableRaceBit=32 via RaceMasks_1.
		`INSERT INTO ChrRaces (ID, Name_lang, Short_name_lang, Lore_name_lang, LoreDescription_lang, Flags,
			FactionID, Alliance, CreatureType, UiDisplayOrder, PlayableRaceBit, BaseLanguage,
			DefaultClassID, CreateScreenFileDataID, SelectScreenFileDataID)
			VALUES (95, 'Skyborne', '', 'Skyborne', 'Sky lore', 1, 3629, 0, 7, 0, 32, 7, 8, 0, 0);`,
		`INSERT INTO ChrRaceRacialAbility (ID, ChrRacesID, Name_lang, Description_lang, DescriptionShort_lang, Icon, "Order") VALUES
			(10, 1, 'Human - Passive - B', 'Second desc', 'Second', 222, 1),
			(11, 1, 'Human - Active - A', 'First desc', 'First', 111, 0);`,
		`INSERT INTO CreatureFamily VALUES
			(1, 'Wolf', 1, 0, 132203, 208, 270),
			(28, 'Remote Control', 0, 0, 0, 758, 0);`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	return p
}

func TestBuildRaceStatementsFixture(t *testing.T) {
	p := buildFixtureSQLite(t)
	stmts, err := BuildRaceStatements(Options{ClientDB: p, TargetBuild: "1.60.1.71619"})
	if err != nil {
		t.Fatalf("BuildRaceStatements: %v", err)
	}
	type kv struct{ val string }
	byKey := map[string]kv{}
	guids := map[string]bool{}
	for _, s := range stmts {
		if s.Kind != KindRace {
			t.Fatalf("kind = %q, want race", s.Kind)
		}
		if s.Layer != LayerClient || s.Rank != rankNormal || s.TargetBuild != "1.60.1.71619" {
			t.Fatalf("provenance mismatch on %s: %+v", s.GUID, s)
		}
		if guids[s.GUID] {
			t.Fatalf("duplicate GUID %s", s.GUID)
		}
		guids[s.GUID] = true
		byKey[s.EntityID+"|"+s.Property] = kv{s.ValueJSON}
	}

	mustStr := func(key, want string) {
		t.Helper()
		got, ok := byKey[key]
		if !ok || got.val != want {
			t.Fatalf("%s = %s (present=%v), want %s", key, got.val, ok, want)
		}
	}
	mustAbsent := func(key string) {
		t.Helper()
		if v, ok := byKey[key]; ok {
			t.Fatalf("%s present (%s), want absent", key, v.val)
		}
	}

	mustStr("1|name", `"Human"`)
	mustStr("2|short_name", `""`)       // explicit empty string preserved
	mustStr("2|lore_description", `""`) // explicit empty string preserved
	mustStr("2|name", `"Orc"`)
	mustAbsent("9|name") // NULL -> absent (missing)
	mustStr("9|creature_type_name", `"Humanoid"`)
	mustStr("1|classes", `[1,3]`) // sorted ascending JSON
	mustStr("2|classes", `[1]`)
	mustAbsent("9|classes")
	mustStr("2|create_screen_fdid", "132003")
	mustAbsent("2|select_screen_fdid") // 0 -> omitted
	mustAbsent("9|create_screen_fdid") // 0 -> omitted
	mustStr("1|create_screen_fdid", "131948")

	// Racial spells: race 1 gets 20597, 20598 (deduped, excludes SL 129 and SL 118);
	// race 2 gets 20599 (from mask -2 which clears only bit 0); race 95 (bit 32) gets 1259416.
	mustStr("1|racial_spells", `[20597,20598]`)
	mustStr("2|racial_spells", `[20599]`)
	mustStr("95|racial_spells", `[1259416]`)
	mustAbsent("9|racial_spells")

	// Racial abilities ordered by Order (0 then 1), raw names preserved.
	var ra []map[string]any
	if err := json.Unmarshal([]byte(byKey["1|racial_abilities"].val), &ra); err != nil {
		t.Fatalf("unmarshal racial_abilities: %v", err)
	}
	if len(ra) != 2 || ra[0]["name"] != "Human - Active - A" || ra[1]["name"] != "Human - Passive - B" {
		t.Fatalf("racial_abilities order/content wrong: %+v", ra)
	}
	mustAbsent("2|racial_abilities")
}

func TestBuildCreatureFamilyStatementsFixture(t *testing.T) {
	p := buildFixtureSQLite(t)
	stmts, err := BuildCreatureFamilyStatements(Options{ClientDB: p})
	if err != nil {
		t.Fatalf("BuildCreatureFamilyStatements: %v", err)
	}
	byKey := map[string]string{}
	for _, s := range stmts {
		if s.Kind != KindFamily {
			t.Fatalf("kind = %q, want creature_family", s.Kind)
		}
		byKey[s.EntityID+"|"+s.Property] = s.ValueJSON
	}
	if byKey["1|name"] != `"Wolf"` || byKey["1|pet_food_mask"] != "1" || byKey["1|icon_fdid"] != "132203" {
		t.Fatalf("family 1 unexpected values: %v", byKey)
	}
	// Zero PetFoodMask is emitted as authored (diet mask 0 = explicit); zero IconFileID / SkillLine_1 omitted.
	if byKey["28|pet_food_mask"] != "0" {
		t.Fatalf("family 28 pet_food_mask = %q, want 0", byKey["28|pet_food_mask"])
	}
	if _, ok := byKey["28|icon_fdid"]; ok {
		t.Fatalf("family 28 icon_fdid should be absent when 0")
	}
	if _, ok := byKey["28|skill_line_1"]; ok {
		t.Fatalf("family 28 skill_line_1 should be absent when 0")
	}
}

func TestPinnedExport(t *testing.T) {
	if _, err := os.Stat(DefaultClientDB); err != nil {
		t.Skipf("pinned export absent: %v", err)
	}
	rstmts, err := BuildRaceStatements(Options{ClientDB: DefaultClientDB})
	if err != nil {
		t.Fatalf("BuildRaceStatements pinned: %v", err)
	}
	fstmts, err := BuildCreatureFamilyStatements(Options{ClientDB: DefaultClientDB})
	if err != nil {
		t.Fatalf("BuildCreatureFamilyStatements pinned: %v", err)
	}

	rEnts := map[string]bool{}
	fEnts := map[string]bool{}
	rPropCnt := map[string]int{}
	fPropCnt := map[string]int{}
	var matrixPairs, spellLinks int
	for _, s := range rstmts {
		rEnts[s.EntityID] = true
		rPropCnt[s.Property]++
		if s.Property == "classes" {
			var a []int64
			if err := json.Unmarshal([]byte(s.ValueJSON), &a); err != nil {
				t.Fatal(err)
			}
			matrixPairs += len(a)
		}
		if s.Property == "racial_spells" {
			var a []int64
			if err := json.Unmarshal([]byte(s.ValueJSON), &a); err != nil {
				t.Fatal(err)
			}
			spellLinks += len(a)
		}
		if s.TargetBuild != DefaultBuild || s.Layer != LayerClient || s.Rank != "normal" {
			t.Fatalf("bad provenance: %+v", s)
		}
	}
	for _, s := range fstmts {
		fEnts[s.EntityID] = true
		fPropCnt[s.Property]++
	}
	if len(rEnts) != 58 || len(fEnts) != 27 {
		t.Fatalf("entity counts = %d/%d, want 58/27", len(rEnts), len(fEnts))
	}
	if rPropCnt["classes"] != 10 || matrixPairs != 56 {
		t.Fatalf("classes statements=%d pairs=%d, want 10/56", rPropCnt["classes"], matrixPairs)
	}
	if rPropCnt["racial_spells"] != 10 || spellLinks != 50 {
		t.Fatalf("racial_spells statements=%d links=%d, want 10/50", rPropCnt["racial_spells"], spellLinks)
	}
	if rPropCnt["racial_abilities"] != 10 {
		t.Fatalf("racial_abilities=%d, want 10", rPropCnt["racial_abilities"])
	}
	if rPropCnt["create_screen_fdid"] != 36 || rPropCnt["select_screen_fdid"] != 36 {
		t.Fatalf("fdid counts = %d/%d, want 36/36", rPropCnt["create_screen_fdid"], rPropCnt["select_screen_fdid"])
	}
	if fPropCnt["icon_fdid"] != 25 || fPropCnt["pet_food_mask"] != 27 || fPropCnt["skill_line_1"] != 20 {
		t.Fatalf("family prop counts unexpected: %v", fPropCnt)
	}
	t.Logf("pinned race_stmts=%d family_stmts=%d total=%d matrix_pairs=%d racial_spell_links=%d",
		len(rstmts), len(fstmts), len(rstmts)+len(fstmts), matrixPairs, spellLinks)
}
