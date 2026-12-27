package talentimport

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// buildFixtureSQLite stages a tiny client export with the tables the importer
// reads (TalentTab, Talent, SpellName, ChrClasses, SpellMisc) mirroring the
// pinned export's column layout.
func buildFixtureSQLite(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "client.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatalf("open fixture sqlite: %v", err)
	}
	defer db.Close()

	stmts := []string{
		`CREATE TABLE TalentTab (
			ID INTEGER PRIMARY KEY, Name_lang TEXT, BackgroundFile TEXT, Description_lang TEXT,
			OrderIndex INTEGER, ClassMask INTEGER, SpellIconID INTEGER);`,
		`CREATE TABLE Talent (
			ID INTEGER PRIMARY KEY, Description_lang TEXT, TierID INTEGER, Flags INTEGER,
			ColumnIndex INTEGER, TabID INTEGER, ClassID INTEGER, SpecID INTEGER, SpellID INTEGER,
			OverridesSpellID INTEGER, RequiredSpellID INTEGER, CategoryMask_0 INTEGER, CategoryMask_1 INTEGER,
			SpellRank_0 INTEGER, SpellRank_1 INTEGER, SpellRank_2 INTEGER, SpellRank_3 INTEGER, SpellRank_4 INTEGER,
			SpellRank_5 INTEGER, SpellRank_6 INTEGER, SpellRank_7 INTEGER, SpellRank_8 INTEGER,
			PrereqTalent_0 INTEGER, PrereqTalent_1 INTEGER, PrereqTalent_2 INTEGER,
			PrereqRank_0 INTEGER, PrereqRank_1 INTEGER, PrereqRank_2 INTEGER);`,
		`CREATE TABLE SpellName (ID INTEGER PRIMARY KEY, Name_lang TEXT);`,
		`CREATE TABLE ChrClasses (ID INTEGER PRIMARY KEY, Name_lang TEXT, Filename TEXT);`,
		`CREATE TABLE SpellMisc (ID INTEGER PRIMARY KEY, Attributes_0 INTEGER, DifficultyID INTEGER,
			SpellIconFileDataID INTEGER, ActiveIconFileDataID INTEGER, SpellID INTEGER);`,
		`INSERT INTO ChrClasses VALUES (1, 'Warrior', 'WARRIOR'), (8, 'Mage', 'MAGE');`,
		`INSERT INTO TalentTab VALUES
			(41, 'Fire', 'MageFire', '', 1, 128, 135810),
			(61, 'Frost', 'MageFrost', '', 2, 128, 135846),
			(81, 'Arcane', 'MageArcane', 'Harness raw magic.', 0, 128, 135932);`,
		`INSERT INTO SpellName VALUES
			(11083, 'Burning Soul'), (12351, 'Burning Soul'), (11129, 'Combustion');`,
		// SpellMisc: keyed by its own ID; the spell link is SpellID. Spell 11083
		// has one row; spell 11129 has two rows (DifficultyID 0 populated icon,
		// DifficultyID 186 zero icon — must not clobber); spell 77777 has no row.
		`INSERT INTO SpellMisc VALUES
			(700, 0, 0, 135810, 0, 11083),
			(701, 0, 0, 135846, 0, 11129),
			(702, 0, 186, 0, 0, 11129),
			(703, 0, 0, 135999, 0, 0);`,
		`INSERT INTO Talent (ID, Description_lang, TierID, Flags, ColumnIndex, TabID, ClassID, SpecID, SpellID,
			OverridesSpellID, RequiredSpellID, CategoryMask_0, CategoryMask_1,
			SpellRank_0, SpellRank_1, SpellRank_2, SpellRank_3, SpellRank_4,
			SpellRank_5, SpellRank_6, SpellRank_7, SpellRank_8,
			PrereqTalent_0, PrereqTalent_1, PrereqTalent_2, PrereqRank_0, PrereqRank_1, PrereqRank_2)
			VALUES
			(23, 'Gives your Fire spells a $s1% chance.', 2, 0, 3, 41, 0, 0, 0, 0, 0, 0, 0, 11083, 12351, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0),
			(36, '', 6, 1, 1, 41, 0, 0, 0, 0, 0, 0, 0, 11129, 0, 0, 0, 0, 0, 0, 0, 0, 33, 0, 0, 2, 0, 0),
			(99, NULL, 0, 0, 0, 61, 0, 0, 0, 4444, 555, 7, 8, 77777, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0);`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	return p
}

func TestBuildStatementsFixture(t *testing.T) {
	p := buildFixtureSQLite(t)

	tabStmts, err := BuildTabStatements(Options{ClientDB: p})
	if err != nil {
		t.Fatalf("BuildTabStatements: %v", err)
	}
	if len(tabStmts) != 19 {
		t.Fatalf("talent_tab statements = %d, want 19 (15 unconditional + 1 description + 3 class_name)", len(tabStmts))
	}
	tabGUIDs := map[string]string{}
	for _, s := range tabStmts {
		if s.Kind != KindTalentTab {
			t.Fatalf("unexpected kind %q", s.Kind)
		}
		if s.Layer != LayerClient || s.Rank != "normal" || s.TargetBuild != DefaultBuild {
			t.Fatalf("provenance mismatch on %s: layer=%q rank=%q build=%q", s.GUID, s.Layer, s.Rank, s.TargetBuild)
		}
		if s.Source == nil || s.Source == "" {
			t.Fatalf("missing source on %s", s.GUID)
		}
		tabGUIDs[s.GUID] = s.ValueJSON
	}
	wantTabs := map[string]string{
		"talent_tab:41:name:1":            `"Fire"`,
		"talent_tab:41:class_mask:1":      `128`,
		"talent_tab:41:order_index:1":     `1`,
		"talent_tab:41:spell_icon_id:1":   `135810`,
		"talent_tab:41:background_file:1": `"MageFire"`,
		"talent_tab:41:class_name:1":      `"Mage"`,
		"talent_tab:61:class_name:1":      `"Mage"`,
		"talent_tab:81:class_name:1":      `"Mage"`,
		"talent_tab:81:description:1":     `"Harness raw magic."`,
	}
	for guid, want := range wantTabs {
		if got, ok := tabGUIDs[guid]; !ok || got != want {
			t.Fatalf("%s = %q (present=%v), want %q", guid, got, ok, want)
		}
	}
	if _, ok := tabGUIDs["talent_tab:41:description:1"]; ok {
		t.Fatal("empty TalentTab description must not emit a statement")
	}

	talStmts, err := BuildStatements(Options{ClientDB: p})
	if err != nil {
		t.Fatalf("BuildStatements: %v", err)
	}
	// talent 23: 11 unconditional (incl. description + icon_fdid);
	// talent 36: 11 + prereq_talents 1 = 12;
	// talent 99: 9 + description absent (NULL) + icon_fdid absent (no SpellMisc
	// row for spell 77777) + required_spell_id 1 + category_mask_0/1 2 +
	// overrides_spell_id 1 = 13; total 11 + 12 + 13 = 36.
	if len(talStmts) != 36 {
		t.Fatalf("talent statements = %d, want 36", len(talStmts))
	}
	got := map[string]string{}
	for _, s := range talStmts {
		if s.Kind != KindTalent {
			t.Fatalf("unexpected kind %q", s.Kind)
		}
		if s.Layer != LayerClient || s.Rank != "normal" || s.TargetBuild != DefaultBuild {
			t.Fatalf("provenance mismatch on %s: layer=%q rank=%q build=%q", s.GUID, s.Layer, s.Rank, s.TargetBuild)
		}
		got[s.GUID] = s.ValueJSON
	}
	want := map[string]string{
		"talent:23:tab_id:1":              `41`,
		"talent:23:tier:1":                `2`,
		"talent:23:column_index:1":        `3`,
		"talent:23:flags:1":               `0`,
		"talent:23:class_id:1":            `0`,
		"talent:23:class_mask_resolved:1": `128`,
		"talent:23:spell_ranks:1":         `[11083,12351]`,
		"talent:23:spell_id:1":            `11083`,
		"talent:23:name:1":                `"Burning Soul"`,
		"talent:36:prereq_talents:1":      `[{"talent_id":33,"rank":2}]`,
		"talent:36:flags:1":               `1`,
		"talent:99:required_spell_id:1":   `555`,
		"talent:99:category_mask_0:1":     `7`,
		"talent:99:category_mask_1:1":     `8`,
		"talent:99:overrides_spell_id:1":  `4444`,
		"talent:99:name:1":                `""`, // spell missing from SpellName: honest empty, never invented
		"talent:99:class_mask_resolved:1": `128`,
		"talent:23:description:1":         `"Gives your Fire spells a $s1% chance."`,
		"talent:36:description:1":         `""`, // present empty text: explicit no-text
		"talent:23:icon_fdid:1":           `135810`,
		"talent:36:icon_fdid:1":           `135846`, // non-zero icon survives the zero-icon difficulty row
	}
	for guid, w := range want {
		if g, ok := got[guid]; !ok || g != w {
			t.Fatalf("%s = %q (present=%v), want %q", guid, g, ok, w)
		}
	}
	for _, absent := range []string{"talent:23:prereq_talents:1", "talent:23:required_spell_id:1", "talent:36:required_spell_id:1", "talent:23:overrides_spell_id:1", "talent:99:description:1", "talent:99:icon_fdid:1"} {
		if _, ok := got[absent]; ok {
			t.Fatalf("%s must be absent", absent)
		}
	}
}

func TestBuildStatementsPinnedExport(t *testing.T) {
	if _, err := os.Stat(DefaultClientDB); err != nil {
		t.Skipf("pinned client export not present: %v", err)
	}

	tabStmts, err := BuildTabStatements(Options{})
	if err != nil {
		t.Fatalf("BuildTabStatements: %v", err)
	}
	tabIDs := map[string]bool{}
	tabProps := map[string]int{}
	tabVals := map[string]string{}
	for _, s := range tabStmts {
		tabIDs[s.EntityID] = true
		tabProps[s.Property]++
		tabVals[s.GUID] = s.ValueJSON
	}
	if len(tabIDs) != 27 {
		t.Fatalf("talent_tab entities = %d, want 27", len(tabIDs))
	}
	if len(tabStmts) != 162 {
		t.Fatalf("talent_tab statements = %d, want 162 (27 tabs x 6 properties)", len(tabStmts))
	}
	for _, prop := range []string{"name", "class_mask", "order_index", "spell_icon_id", "background_file", "class_name"} {
		if tabProps[prop] != 27 {
			t.Fatalf("talent_tab.%s statements = %d, want 27", prop, tabProps[prop])
		}
	}
	if tabProps["description"] != 0 {
		t.Fatalf("talent_tab.description statements = %d, want 0 (all Description_lang empty in this build)", tabProps["description"])
	}
	for guid, want := range map[string]string{
		"talent_tab:41:name:1":            `"Fire"`,
		"talent_tab:41:class_mask:1":      `128`,
		"talent_tab:41:order_index:1":     `1`,
		"talent_tab:41:spell_icon_id:1":   `135810`,
		"talent_tab:41:background_file:1": `"MageFire"`,
		"talent_tab:41:class_name:1":      `"Mage"`,
		"talent_tab:161:class_name:1":     `"Warrior"`,
		"talent_tab:381:class_name:1":     `"Paladin"`,
		"talent_tab:361:class_name:1":     `"Hunter"`,
		"talent_tab:181:class_name:1":     `"Rogue"`,
		"talent_tab:201:class_name:1":     `"Priest"`,
		"talent_tab:261:class_name:1":     `"Shaman"`,
		"talent_tab:301:class_name:1":     `"Warlock"`,
		"talent_tab:281:class_name:1":     `"Druid"`,
	} {
		if tabVals[guid] != want {
			t.Fatalf("%s = %q, want %q", guid, tabVals[guid], want)
		}
	}
	// Every tab mask resolves to exactly one class name in this build: 27/27
	// non-empty class_name statements, 3 trees per class.
	classNameEmpty := 0
	classNameByClass := map[string]int{}
	for guid, val := range tabVals {
		if !strings.HasSuffix(guid, ":class_name:1") {
			continue
		}
		if val == `""` {
			classNameEmpty++
			continue
		}
		classNameByClass[val]++
	}
	if classNameEmpty != 0 {
		t.Fatalf("empty talent_tab.class_name statements = %d, want 0", classNameEmpty)
	}
	if len(classNameByClass) != 9 {
		t.Fatalf("distinct classes = %d, want 9 (%v)", len(classNameByClass), classNameByClass)
	}
	for cls, n := range classNameByClass {
		if n != 3 {
			t.Fatalf("talent_tab.class_name %s count = %d, want 3", cls, n)
		}
	}

	stmts, err := BuildStatements(Options{})
	if err != nil {
		t.Fatalf("BuildStatements: %v", err)
	}
	ids := map[string]bool{}
	props := map[string]int{}
	vals := map[string]string{}
	emptyNames := 0
	for _, s := range stmts {
		ids[s.EntityID] = true
		props[s.Property]++
		vals[s.GUID] = s.ValueJSON
		if s.Property == "name" && s.ValueJSON == `""` {
			emptyNames++
		}
		if s.Layer != LayerClient || s.Rank != "normal" || s.TargetBuild != DefaultBuild {
			t.Fatalf("provenance mismatch on %s: layer=%q rank=%q build=%q", s.GUID, s.Layer, s.Rank, s.TargetBuild)
		}
	}
	if len(ids) != 432 {
		t.Fatalf("talent entities = %d, want 432", len(ids))
	}
	// 432 x 9 unconditional properties (tab_id, class_mask_resolved, tier,
	// column_index, flags, class_id, spell_ranks, spell_id, name) = 3888
	// + 432 description (present-but-empty raw text on all 432 rows)
	// + 416 icon_fdid (base rank spell resolvable through SpellMisc.SpellID)
	// + 65 prereq_talents + 1 required_spell_id = 4802.
	if len(stmts) != 4802 {
		t.Fatalf("talent statements = %d, want 4802", len(stmts))
	}
	if props["prereq_talents"] != 65 {
		t.Fatalf("prereq_talents = %d, want 65", props["prereq_talents"])
	}
	if props["required_spell_id"] != 1 {
		t.Fatalf("required_spell_id = %d, want 1", props["required_spell_id"])
	}
	if props["description"] != 432 {
		t.Fatalf("description = %d, want 432 (Talent.Description_lang present and empty on all 432 rows)", props["description"])
	}
	if props["icon_fdid"] != 416 {
		t.Fatalf("icon_fdid = %d, want 416 (SpellMisc.SpellID join resolves 416/432 base rank spells)", props["icon_fdid"])
	}
	emptyDescriptions := 0
	for _, s := range stmts {
		if s.Property == "description" && s.ValueJSON == `""` {
			emptyDescriptions++
		}
	}
	if emptyDescriptions != 432 {
		t.Fatalf("empty-description statements = %d, want 432 (raw empty string preserved, never invented)", emptyDescriptions)
	}
	if props["category_mask_0"] != 0 || props["category_mask_1"] != 0 || props["overrides_spell_id"] != 0 {
		t.Fatalf("unexpected optional statements: cat0=%d cat1=%d override=%d",
			props["category_mask_0"], props["category_mask_1"], props["overrides_spell_id"])
	}
	if emptyNames != 16 {
		t.Fatalf("empty-name talents = %d, want 16 (SpellRank_0 has no SpellName row)", emptyNames)
	}
	for guid, want := range map[string]string{
		"talent:23:tab_id:1":              `41`,
		"talent:23:tier:1":                `2`,
		"talent:23:column_index:1":        `3`,
		"talent:23:flags:1":               `0`,
		"talent:23:class_id:1":            `0`,
		"talent:23:class_mask_resolved:1": `128`,
		"talent:23:spell_ranks:1":         `[11083,12351]`,
		"talent:23:spell_id:1":            `11083`,
		"talent:23:name:1":                `"Burning Soul"`,
		"talent:23:description:1":         `""`,
		"talent:23:icon_fdid:1":           `135805`,
		"talent:32:prereq_talents:1":      `[{"talent_id":29,"rank":0}]`,
		"talent:36:prereq_talents:1":      `[{"talent_id":33,"rank":2}]`,
		"talent:36:icon_fdid:1":           `135824`,
		"talent:761:required_spell_id:1":  `339`,
		"talent:761:name:1":               `"Nature's Grasp"`,
		"talent:1022:name:1":              `""`,
		"talent:1022:description:1":       `""`,
		"talent:1022:spell_ranks:1":       `[18220]`,
	} {
		if g, ok := vals[guid]; !ok || g != want {
			t.Fatalf("%s = %q (present=%v), want %q", guid, g, ok, want)
		}
	}
	// Talent 1022's base rank spell (18220) has no SpellMisc row, so icon_fdid
	// is absent (missing), not an invented value.
	if _, ok := vals["talent:1022:icon_fdid:1"]; ok {
		t.Fatal("talent:1022:icon_fdid:1 must be absent (spell 18220 has no SpellMisc row)")
	}
}

func TestBuildTabStatementsClassNameResolution(t *testing.T) {
	p := filepath.Join(t.TempDir(), "classes.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatalf("open fixture sqlite: %v", err)
	}
	defer db.Close()
	for _, s := range []string{
		`CREATE TABLE TalentTab (ID INTEGER PRIMARY KEY, Name_lang TEXT, BackgroundFile TEXT, Description_lang TEXT,
			OrderIndex INTEGER, ClassMask INTEGER, SpellIconID INTEGER);`,
		`CREATE TABLE ChrClasses (ID INTEGER PRIMARY KEY, Name_lang TEXT, Filename TEXT);`,
		`INSERT INTO ChrClasses VALUES (1, 'Warrior', 'WARRIOR');`,
		`INSERT INTO TalentTab VALUES
			(1, 'OneBit', 'BG1', '', 0, 1, 10),
			(2, 'MultiBit', 'BG2', '', 1, 3, 11),
			(3, 'ZeroBit', 'BG3', '', 2, 0, 12),
			(4, 'UnresolvedBit', 'BG4', '', 0, 512, 13),
			(5, 'NullMask', 'BG5', '', 1, NULL, 14);`,
	} {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}

	stmts, err := BuildTabStatements(Options{ClientDB: p})
	if err != nil {
		t.Fatalf("BuildTabStatements: %v", err)
	}
	got := map[string]string{}
	srcs := map[string]any{}
	for _, s := range stmts {
		if s.Layer != LayerClient || s.Rank != "normal" || s.TargetBuild != DefaultBuild {
			t.Fatalf("provenance mismatch on %s: layer=%q rank=%q build=%q", s.GUID, s.Layer, s.Rank, s.TargetBuild)
		}
		got[s.GUID] = s.ValueJSON
		srcs[s.GUID] = s.Source
	}
	want := map[string]string{
		// exactly one set bit resolving via 1 << (ID-1) -> ChrClasses.Name_lang
		"talent_tab:1:class_name:1": `"Warrior"`,
		// multi-bit, zero-bit, single-bit-without-ChrClasses-row, NULL mask:
		// honest empty string, never invented
		"talent_tab:2:class_name:1": `""`,
		"talent_tab:3:class_name:1": `""`,
		"talent_tab:4:class_name:1": `""`,
		"talent_tab:5:class_name:1": `""`,
	}
	for guid, w := range want {
		if g, ok := got[guid]; !ok || g != w {
			t.Fatalf("%s = %q (present=%v), want %q", guid, g, ok, w)
		}
	}
	if srcs["talent_tab:1:class_name:1"] != "client:ChrClasses.Name_lang" {
		t.Fatalf("resolved class_name source = %q, want client:ChrClasses.Name_lang", srcs["talent_tab:1:class_name:1"])
	}
	for _, guid := range []string{"talent_tab:2:class_name:1", "talent_tab:3:class_name:1", "talent_tab:4:class_name:1", "talent_tab:5:class_name:1"} {
		if srcs[guid] != "client:TalentTab.ClassMask" {
			t.Fatalf("unresolved class_name source on %s = %q, want client:TalentTab.ClassMask", guid, srcs[guid])
		}
	}
}
