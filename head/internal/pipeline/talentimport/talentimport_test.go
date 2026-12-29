package talentimport

import (
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

// buildFixtureSQLite stages a small client export with the modern Trait* tree
// tables plus the 27 legacy TalentTab rows the display groups map to. The
// fixture is complete (9 trees x 3 tabs, 27/27) so buildTabMap's strict coverage
// holds, and carries:
//   - 6 class talents across 4 trees (Mage, Druid, Priest, Warlock), including
//     the brief's flagged priest node 105846 (PosY 3330 → tier 3) and the
//     off-grid Warlock node 105921 (PosY 2120 → tier 1);
//   - one class-tree node with no display group (105808) that the display join
//     must exclude;
//   - 4 non-class nodes in Legacy perks 1187–1189 and leftover tree 1058 that
//     must be excluded (they carry full chains, so a missing tree filter would
//     emit them);
//   - one talent whose spell has no Spell row / SpellMisc icon (105807) to pin
//     the honest-empty paths (name "", no description, no icon);
//   - one prereq edge 105950 → 105947.
func buildFixtureSQLite(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "client.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatalf("open fixture sqlite: %v", err)
	}
	defer db.Close()

	stmts := []string{
		`CREATE TABLE ChrClasses (ID INTEGER PRIMARY KEY, Name_lang TEXT, Filename TEXT);`,
		`CREATE TABLE TalentTab (ID INTEGER PRIMARY KEY, Name_lang TEXT, BackgroundFile TEXT, Description_lang TEXT,
			OrderIndex INTEGER, ClassMask INTEGER, SpellIconID INTEGER);`,
		`CREATE TABLE SkillLine (ID INTEGER PRIMARY KEY, DisplayName_lang TEXT, SpellIconFileID INTEGER);`,
		`CREATE TABLE TraitTree (ID INTEGER PRIMARY KEY, TraitSystemID INTEGER, Name_lang TEXT);`,
		`CREATE TABLE TraitNodeGroupDisplayInfo (ID INTEGER PRIMARY KEY, TraitNodeGroupID INTEGER, SkillLineID INTEGER,
			OrderIndex INTEGER, TraitTreeID INTEGER);`,
		`CREATE TABLE TraitNode (ID INTEGER PRIMARY KEY, TraitTreeID INTEGER, PosX INTEGER, PosY INTEGER, Flags INTEGER);`,
		`CREATE TABLE TraitNodeGroupXTraitNode (TraitNodeID INTEGER, TraitNodeGroupID INTEGER);`,
		`CREATE TABLE TraitNodeXTraitNodeEntry (TraitNodeID INTEGER, TraitNodeEntryID INTEGER);`,
		`CREATE TABLE TraitNodeEntry (ID INTEGER PRIMARY KEY, TraitDefinitionID INTEGER, MaxRanks INTEGER, NodeEntryType INTEGER);`,
		`CREATE TABLE TraitDefinition (ID INTEGER PRIMARY KEY, SpellID INTEGER, OverrideName_lang TEXT, OverrideDescription_lang TEXT);`,
		`CREATE TABLE SpellName (ID INTEGER PRIMARY KEY, Name_lang TEXT);`,
		`CREATE TABLE Spell (ID INTEGER PRIMARY KEY, Description_lang TEXT);`,
		`CREATE TABLE SpellMisc (ID INTEGER PRIMARY KEY, SpellID INTEGER, SpellIconFileDataID INTEGER);`,
		`CREATE TABLE TraitEdge (ID INTEGER PRIMARY KEY, LeftTraitNodeID INTEGER, RightTraitNodeID INTEGER, Type INTEGER);`,
		`INSERT INTO ChrClasses VALUES (1,'Warrior','WARRIOR'),(2,'Paladin','PALADIN'),(3,'Hunter','HUNTER'),
			(4,'Rogue','ROGUE'),(5,'Priest','PRIEST'),(7,'Shaman','SHAMAN'),(8,'Mage','MAGE'),
			(9,'Warlock','WARLOCK'),(11,'Druid','DRUID');`,
		// The 27 legacy tabs (IDs/names/masks/orders/backgrounds/icons as in the
		// pinned export). SkillLine IDs/names mirror the export's tab labels.
		`INSERT INTO TalentTab VALUES
			(41,'Fire','MageFire','',1,128,135810),(61,'Frost','MageFrost','',2,128,135846),(81,'Arcane','MageArcane','',0,128,135932),
			(161,'Arms','WarriorArms','',0,1,132292),(163,'Protection','WarriorProtection','',2,1,134952),(164,'Fury','WarriorFury','',1,1,132347),
			(181,'Combat','RogueCombat','',1,8,132090),(182,'Assassination','RogueAssassination','',0,8,132292),(183,'Subtlety','RogueSubtlety','',2,8,132320),
			(201,'Discipline','PriestDiscipline','',0,16,135987),(202,'Holy','PriestHoly','',1,16,237542),(203,'Shadow','PriestShadow','',2,16,136207),
			(261,'Elemental','ShamanElementalCombat','',0,64,136048),(262,'Restoration','ShamanRestoration','',2,64,136052),(263,'Enhancement','ShamanEnhancement','',1,64,136051),
			(281,'Feral Combat','DruidFeralCombat','',1,1024,132276),(282,'Restoration','DruidRestoration','',2,1024,136041),(283,'Balance','DruidBalance','',0,1024,136096),
			(301,'Destruction','WarlockDestruction','',2,256,136186),(302,'Affliction','WarlockCurses','',0,256,136145),(303,'Demonology','WarlockSummoning','',1,256,136172),
			(361,'Beast Mastery','HunterBeastMastery','',0,4,132164),(362,'Survival','HunterSurvival','',2,4,132215),(363,'Marksmanship','HunterMarksmanship','',1,4,132222),
			(381,'Retribution','PaladinCombat','',2,2,135873),(382,'Holy','PaladinHoly','',0,2,135920),(383,'Protection','PaladinProtection','',1,2,135893);`,
		`INSERT INTO SkillLine VALUES
			(237,'Arcane',135932),(8,'Fire',135810),(6,'Frost',135846),(26,'Arms',132292),(256,'Fury',132347),(257,'Protection',134952),
			(38,'Combat',132090),(253,'Assassination',132292),(39,'Subtlety',132320),
			(613,'Discipline',135987),(56,'Holy',237542),(78,'Shadow Magic',136207),
			(375,'Elemental Combat',136048),(373,'Enhancement',136051),(374,'Restoration',136052),
			(574,'Balance',136096),(134,'Feral Combat',132276),(573,'Restoration',136041),
			(355,'Affliction',136145),(354,'Demonology',136172),(593,'Destruction',136186),
			(50,'Beast Mastery',132164),(163,'Marksmanship',132222),(51,'Survival',132215),
			(594,'Holy',135920),(267,'Protection',135893),(184,'Retribution',135873);`,
		`INSERT INTO TraitTree VALUES (1082,0,'Shaman'),(1089,0,'Druid'),(1091,0,'Hunter'),(1100,0,'Paladin'),
			(1111,0,'Rogue'),(1112,0,'Mage'),(1114,0,'Priest'),(1116,0,'Warlock'),(1117,0,'Warrior'),
			(1187,45,'Legacy 1'),(1188,45,'Legacy 2'),(1189,45,'Legacy 3'),(1058,0,'Leftover');`,
		// 27 display groups: the 9 class trees x 3 tabs, as in the export's
		// TraitNodeGroupDisplayInfo/SkillLine rows.
		`INSERT INTO TraitNodeGroupDisplayInfo VALUES
			(1,11326,375,0,1082),(2,11363,373,1,1082),(3,11362,374,2,1082),
			(4,11328,574,0,1089),(5,11347,134,1,1089),(6,11340,573,2,1089),
			(7,11372,50,0,1091),(8,11371,163,1,1091),(9,11370,51,2,1091),
			(10,11486,594,0,1100),(11,11541,267,1,1100),(12,11559,184,2,1100),
			(13,11580,253,0,1111),(14,11573,38,1,1111),(15,11572,39,2,1111),
			(16,11582,237,0,1112),(17,11594,8,1,1112),(18,11601,6,2,1112),
			(19,11608,613,0,1114),(20,11615,56,1,1114),(21,11622,78,2,1114),
			(22,11629,355,0,1116),(23,11636,354,1,1116),(24,11637,593,2,1116),
			(25,11650,26,0,1117),(26,11657,256,1,1117),(27,11670,257,2,1117);`,
		// Class talents: (node, tree, group, posX, posY, flags) and the
		// entry/definition/spell rows below.
		`INSERT INTO TraitNode VALUES
			(105806,1112,1020,2130,0),(105950,1089,1020,2130,0),(105947,1089,1020,2130,8),
			(105846,1114,2220,3330,0),(105921,1116,1020,2120,0),(105807,1112,1620,2730,0),
			(105809,1112,1020,2130,0),(105847,1114,1020,2730,0),(105848,1114,1620,3330,0),
			(105808,1112,2220,2730,0),
			(20001,1187,1020,2130,0),(20002,1188,1020,2130,0),(20003,1189,1020,2130,0),(20004,1058,1020,2130,0);`,
		`INSERT INTO TraitNodeGroupXTraitNode VALUES
			(105806,11582),(105950,11347),(105947,11347),(105846,11608),(105921,11629),(105807,11594),
			(105809,11594),(105847,11608),(105848,11608),
			(20001,1),(20002,1),(20003,1),(20004,1);`,
		`INSERT INTO TraitNodeEntry VALUES
			(1,400574,1,1),(2,2002,1,1),(3,2001,1,1),(4,3001,3,1),(5,3002,2,1),(6,2999,1,1),(7,3003,1,1),
			(8,3004,1,1),(9,3005,1,1),(10,3006,1,1),(11,3007,1,1),(12,3008,1,1),
			(13,3012,1,1),(14,3010,1,1),(15,3011,1,1);`,
		`INSERT INTO TraitNodeXTraitNodeEntry VALUES
			(105806,1),(105950,2),(105947,3),(105846,4),(105921,5),(105807,6),(105808,7),
			(105809,13),(105847,14),(105848,15),
			(20001,8),(20002,9),(20003,10),(20004,11);`,
		`INSERT INTO TraitDefinition VALUES
			(400574,400574,'',''),(2002,2002,'',''),(2001,2001,'',''),(3001,3001,'',''),(3002,3002,'',''),(2999,2999,'',''),
			(3003,3003,'',''),(3004,3004,'',''),(3005,3005,'',''),(3006,3006,'',''),(3007,3007,'',''),(3008,3008,'',''),
			(3012,3012,'',''),(3010,3010,'',''),(3011,3011,'','');`,
		`INSERT INTO SpellName VALUES
			(400574,'Arcane Blast'),(2002,'Deep Wounds'),(2001,'Impale'),(3001,'Improved Power Word: Shield'),
			(3002,'Amplify Curse'),(2999,''),(3003,'Perks One'),(3004,'Perks Two'),(3005,'Perks Three'),(3006,'Leftover One'),(3007,'Leftover Two'),(3008,'Leftover Three'),
			(3012,'Fire Rune'),(3010,'Discipline Rune'),(3011,'Discipline Rune Two');`,
		`INSERT INTO Spell VALUES
			(400574,'Arcane Blast desc'),(2002,'Deep Wounds desc'),(2001,'Impale desc'),(3001,'IPWS desc'),
			(3002,'Amplify desc'),(3003,'Perks One desc'),(3004,'Perks Two desc'),(3005,'Perks Three desc'),
			(3006,'Leftover One desc'),(3007,'Leftover Two desc'),(3008,'Leftover Three desc'),
			(3012,'Fire Rune desc'),(3010,'Discipline Rune desc'),(3011,'Discipline Rune Two desc');`,
		`INSERT INTO SpellMisc VALUES
			(1,400574,135735),(2,2002,4002),(3,2001,4001),(4,3001,4003),(5,3002,4004),(6,3003,4005),
			(7,3004,4006),(8,3005,4007),(9,3006,4008),(10,3007,4009),(11,3008,4010),
			(12,3012,4012),(13,3010,4013),(14,3011,4014);`,
		`INSERT INTO TraitEdge VALUES (1,105950,105947,2);`,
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
	stmts, err := BuildStatements(Options{ClientDB: p})
	if err != nil {
		t.Fatalf("BuildStatements: %v", err)
	}
	ids := map[string]bool{}
	props := map[string]int{}
	vals := map[string]string{}
	for _, s := range stmts {
		ids[s.EntityID] = true
		props[s.Property]++
		vals[s.GUID] = s.ValueJSON
	}
	// 9 class talents (105808 has no display group; 20001–20004 are non-class)
	// x 11 base properties = 99, minus 105807's missing description/icon (2) =
	// 97, plus 1 prereq_talents = 98.
	if len(ids) != 9 {
		t.Fatalf("talent entities = %d, want 9 (got %v)", len(ids), ids)
	}
	if len(stmts) != 98 {
		t.Fatalf("talent statements = %d, want 98", len(stmts))
	}
	for _, prop := range []string{"tab_id", "class_mask_resolved", "tier", "column_index", "flags", "class_id", "spell_ranks", "spell_id", "name", "description", "icon_fdid", "prereq_talents"} {
		if props[prop] == 0 {
			t.Errorf("property %q absent", prop)
		}
	}
	// Legacy-only columns must not be emitted (no Trait* counterpart).
	for _, prop := range []string{"required_spell_id", "category_mask_0", "category_mask_1", "overrides_spell_id"} {
		if props[prop] != 0 {
			t.Errorf("legacy-only property %q emitted (%d), want 0", prop, props[prop])
		}
	}
	// Non-class nodes (Legacy perks 1187–1189, leftover 1058) and the
	// display-less class node must not be emitted.
	for _, id := range []string{"20001", "20002", "20003", "20004", "105808"} {
		if ids[id] {
			t.Errorf("non-class/display-less talent %s emitted", id)
		}
	}

	want := map[string]string{
		// 105947 Impale: Druid Feral tab 281, class_id 11, mask 1024, tier 1,
		// column 0, flags 0x8, one rank, prereq Deep Wounds (105950) at rank 1.
		"talent:105947:tab_id:1":              `281`,
		"talent:105947:class_id:1":            `11`,
		"talent:105947:class_mask_resolved:1": `1024`,
		"talent:105947:tier:1":                `1`,
		"talent:105947:column_index:1":        `0`,
		"talent:105947:flags:1":               `8`,
		"talent:105947:spell_ranks:1":         `[2001]`,
		"talent:105947:spell_id:1":            `2001`,
		"talent:105947:name:1":                `"Impale"`,
		"talent:105947:description:1":         `"Impale desc"`,
		"talent:105947:icon_fdid:1":           `4001`,
		"talent:105947:prereq_talents:1":      `[{"talent_id":105950,"rank":1}]`,
		// 105846: priest Discipline tab 201, class_id 5, PosY 3330 → tier 3,
		// PosX 2220 → column 2, MaxRanks 3 → three copies of the spell.
		"talent:105846:tab_id":       `201`,
		"talent:105846:class_id":     `5`,
		"talent:105846:tier":         `3`,
		"talent:105846:column_index": `2`,
		"talent:105846:spell_ranks":  `[3001,3001,3001]`,
		"talent:105846:icon_fdid":    `4003`,
		// 105921: off-grid PosY 2120 → tier 1, Warlock Affliction tab 302,
		// class_id 9, MaxRanks 2.
		"talent:105921:tier":        `1`,
		"talent:105921:tab_id":      `302`,
		"talent:105921:class_id":    `9`,
		"talent:105921:spell_ranks": `[3002,3002]`,
		// 105807: spell 2999 has no Spell row/icon → honest empty name, no
		// description, no icon statement.
		"talent:105807:name":         `""`,
		"talent:105807:tab_id":       `41`,
		"talent:105807:column_index": `1`,
		// Column math: 105846 is the third distinct PosX in Discipline (2220
		// after 1020/1620); 105807 is the second in Fire (1620 after 1020);
		// 105847 is the first in Discipline (1020).
		"talent:105847:column_index": `0`,
		"talent:105848:column_index": `1`,
		"talent:105809:column_index": `0`,
		"talent:105809:tier":         `1`,
		"talent:105847:tier":         `2`,
		"talent:105848:tier":         `3`,
	}
	for guid, w := range want {
		if prop := strings.TrimSuffix(guid, ":1"); true {
			full := prop + ":1"
			if g, ok := vals[full]; !ok || g != w {
				t.Errorf("%s = %q (present=%v), want %q", full, vals[full], ok, w)
			}
		}
	}
	for _, absent := range []string{
		"talent:105807:description:1",
		"talent:105807:icon_fdid:1",
		"talent:105808:tab_id:1",
		"talent:20001:tab_id:1",
		"talent:105950:prereq_talents:1", // prerequisite, not dependent
	} {
		if _, ok := vals[absent]; ok {
			t.Errorf("%s must be absent", absent)
		}
	}
	// Provenance on every statement.
	for _, s := range stmts {
		if s.Kind != KindTalent {
			t.Errorf("unexpected kind %q on %s", s.Kind, s.GUID)
		}
		if s.Layer != LayerClient || s.Rank != rankNormal || s.TargetBuild != DefaultBuild {
			t.Errorf("provenance mismatch on %s: layer=%q rank=%q build=%q", s.GUID, s.Layer, s.Rank, s.TargetBuild)
		}
		if s.Source == nil || s.Source == "" {
			t.Errorf("missing source on %s", s.GUID)
		}
	}
}

func TestBuildTabStatementsFixture(t *testing.T) {
	p := buildFixtureSQLite(t)
	stmts, err := BuildTabStatements(Options{ClientDB: p})
	if err != nil {
		t.Fatalf("BuildTabStatements: %v", err)
	}
	ids := map[string]bool{}
	props := map[string]int{}
	vals := map[string]string{}
	for _, s := range stmts {
		ids[s.EntityID] = true
		props[s.Property]++
		vals[s.GUID] = s.ValueJSON
	}
	if len(ids) != 27 {
		t.Fatalf("talent_tab entities = %d, want 27", len(ids))
	}
	if len(stmts) != 162 {
		t.Fatalf("talent_tab statements = %d, want 162 (27 x 6; all descriptions empty)", len(stmts))
	}
	for _, prop := range []string{"name", "class_mask", "order_index", "spell_icon_id", "background_file", "class_name"} {
		if props[prop] != 27 {
			t.Errorf("talent_tab.%s = %d, want 27", prop, props[prop])
		}
	}
	// OD-3: the emitted tab label is the client SkillLine name, not the legacy
	// TalentTab label, for the two renamed tabs; the rest keeps the legacy
	// tab's art/mask/order.
	want := map[string]string{
		"talent_tab:261:name:1":            `"Elemental Combat"`,
		"talent_tab:261:class_name:1":      `"Shaman"`,
		"talent_tab:261:background_file:1": `"ShamanElementalCombat"`,
		"talent_tab:203:name:1":            `"Shadow Magic"`,
		"talent_tab:203:class_name:1":      `"Priest"`,
		"talent_tab:281:name:1":            `"Feral Combat"`,
		"talent_tab:283:class_name:1":      `"Druid"`,
		"talent_tab:41:name:1":             `"Fire"`,
		"talent_tab:41:class_mask:1":       `128`,
		"talent_tab:41:order_index:1":      `1`,
		"talent_tab:41:spell_icon_id:1":    `135810`,
		"talent_tab:41:background_file:1":  `"MageFire"`,
		"talent_tab:41:class_name:1":       `"Mage"`,
	}
	for guid, w := range want {
		if g, ok := vals[guid]; !ok || g != w {
			t.Errorf("%s = %q (present=%v), want %q", guid, vals[guid], ok, w)
		}
	}
	// Every tab mask resolves to exactly one class name in this fixture: 27/27
	// non-empty class_name statements, 3 tabs per class.
	empty := 0
	byClass := map[string]int{}
	for guid, val := range vals {
		if !strings.HasSuffix(guid, ":class_name:1") {
			continue
		}
		if val == `""` {
			empty++
			continue
		}
		byClass[val]++
	}
	if empty != 0 {
		t.Errorf("empty class_name statements = %d, want 0", empty)
	}
	if len(byClass) != 9 {
		t.Errorf("distinct classes = %d, want 9 (%v)", len(byClass), byClass)
	}
	for cls, n := range byClass {
		if n != 3 {
			t.Errorf("class %s has %d tabs, want 3", cls, n)
		}
	}
}

// TestResolveClassNameEdges pins the house mask rule's honest-empty behavior:
// only a single-bit mask resolving to a named ChrClasses row yields a name.
func TestResolveClassNameEdges(t *testing.T) {
	classes := map[int64]string{1: "Warrior", 2: "Paladin", 11: "Druid"}
	i64 := func(v int64) *int64 { return &v }
	cases := []struct {
		name   string
		mask   *int64
		want   string
		wantOK bool
	}{
		{"one bit resolved", i64(1), "Warrior", true},
		{"one bit druid", i64(1024), "Druid", true},
		{"multi bit", i64(3), "", false},
		{"zero bit", i64(0), "", false},
		{"negative", i64(-1), "", false},
		{"nil", nil, "", false},
		{"single bit without ChrClasses row", i64(2048), "", false}, // 1<<11 → ID 12, not present
	}
	for _, tc := range cases {
		got, ok := resolveClassName(tc.mask, classes)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("%s: resolveClassName(%v) = %q/%v, want %q/%v", tc.name, tc.mask, got, ok, tc.want, tc.wantOK)
		}
		id := classIDForMask(tc.mask, classes)
		if tc.wantOK && id == 0 {
			t.Errorf("%s: classIDForMask = 0, want resolved ID", tc.name)
		}
		if !tc.wantOK && id != 0 {
			t.Errorf("%s: classIDForMask = %d, want 0", tc.name, id)
		}
	}
}

func TestBuildStatementsPinnedExport(t *testing.T) {
	if _, err := os.Stat(DefaultClientDB); err != nil {
		t.Skipf("pinned client export not present: %v", err)
	}
	stmts, err := BuildStatements(Options{})
	if err != nil {
		t.Fatalf("BuildStatements: %v", err)
	}
	ids := map[string]bool{}
	props := map[string]int{}
	vals := map[string]string{}
	for _, s := range stmts {
		ids[s.EntityID] = true
		props[s.Property]++
		vals[s.GUID] = s.ValueJSON
	}
	if len(ids) != 467 {
		t.Fatalf("talent entities = %d, want 467 (TraitNode class trees)", len(ids))
	}
	// 467 x 11 unconditional properties (tab_id, class_mask_resolved, tier,
	// column_index, flags, class_id, spell_ranks, spell_id, name, description,
	// icon_fdid) = 5137 + 73 prereq_talents (74 class-tree edges / 73 distinct
	// dependents) = 5210.
	if len(stmts) != 5210 {
		t.Fatalf("talent statements = %d, want 5210", len(stmts))
	}
	for _, prop := range []string{"tab_id", "class_mask_resolved", "tier", "column_index", "flags", "class_id", "spell_ranks", "spell_id", "name", "description", "icon_fdid"} {
		if props[prop] != 467 {
			t.Errorf("talent.%s = %d, want 467", prop, props[prop])
		}
	}
	if props["prereq_talents"] != 73 {
		t.Errorf("prereq_talents = %d, want 73 (74 class-tree edges, 73 distinct dependents)", props["prereq_talents"])
	}
	for _, prop := range []string{"required_spell_id", "category_mask_0", "category_mask_1", "overrides_spell_id"} {
		if props[prop] != 0 {
			t.Errorf("legacy-only talent.%s = %d, want 0 (no Trait* counterpart)", prop, props[prop])
		}
	}
	// Every entity has a non-empty name and description (467/467 per the brief)
	// and an icon (467/467); no empty-string descriptions.
	emptyNames, emptyDesc, noIcon := 0, 0, 0
	for id := range ids {
		if vals["talent:"+id+":name:1"] == `""` {
			emptyNames++
		}
		if vals["talent:"+id+":description:1"] == `""` {
			emptyDesc++
		}
		if _, ok := vals["talent:"+id+":icon_fdid:1"]; !ok {
			noIcon++
		}
	}
	if emptyNames != 0 || emptyDesc != 0 || noIcon != 0 {
		t.Errorf("empty names=%d empty descriptions=%d missing icons=%d, want 0/0/0", emptyNames, emptyDesc, noIcon)
	}
	// Emitted IDs are exactly the TraitNode IDs of the 9 class trees (no
	// non-class node, no legacy Talent.ID).
	db, err := openClient(DefaultClientDB)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT ID FROM TraitNode WHERE TraitTreeID IN (1082,1089,1091,1100,1111,1112,1114,1116,1117) ORDER BY ID`)
	if err != nil {
		t.Fatalf("query TraitNode: %v", err)
	}
	var wantIDs []string
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			t.Fatalf("scan TraitNode: %v", err)
		}
		wantIDs = append(wantIDs, strconv.FormatInt(id, 10))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate TraitNode: %v", err)
	}
	gotIDs := make([]string, 0, len(ids))
	for id := range ids {
		gotIDs = append(gotIDs, id)
	}
	sort.Strings(gotIDs)
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Fatalf("emitted talent IDs != class-tree TraitNode IDs (%d vs %d)", len(gotIDs), len(wantIDs))
	}
	// Per-class oracle (provenance brief §4.1) keyed by the real ChrClasses.ID.
	perClass := map[int64]int{}
	for id := range ids {
		classID, err := strconv.ParseInt(vals["talent:"+id+":class_id:1"], 10, 64)
		if err != nil {
			t.Fatalf("class_id for %s: %v", id, err)
		}
		perClass[classID]++
	}
	wantPerClass := map[int64]int{1: 53, 2: 51, 3: 50, 4: 54, 5: 52, 7: 50, 8: 53, 9: 52, 11: 52}
	if !reflect.DeepEqual(perClass, wantPerClass) {
		t.Errorf("per-class counts = %v, want %v", perClass, wantPerClass)
	}
	// Brief's spot checks: prereq direction, the 105846 tier-3/column-2 quirk,
	// and the absence of legacy talent IDs.
	spot := map[string]string{
		"talent:105947:prereq_talents:1": `[{"talent_id":105950,"rank":1}]`,
		"talent:113627:prereq_talents:1": `[{"talent_id":105806,"rank":1}]`,
		"talent:113563:prereq_talents:1": `[{"talent_id":104951,"rank":1}]`,
		"talent:105846:tier:1":           `3`,
		"talent:105846:column_index:1":   `2`,
		"talent:105846:class_id:1":       `5`,
		"talent:105806:name:1":           `"Arcane Blast"`,
		"talent:105806:spell_id:1":       `400574`,
		"talent:105806:spell_ranks:1":    `[400574]`,
		"talent:105921:tier:1":           `1`,
	}
	for guid, w := range spot {
		if g, ok := vals[guid]; !ok || g != w {
			t.Errorf("%s = %q (present=%v), want %q", guid, vals[guid], ok, w)
		}
	}
	for _, legacyID := range []string{"761", "762", "921", "763", "23", "36", "99"} {
		if _, ok := vals["talent:"+legacyID+":name:1"]; ok {
			t.Errorf("legacy talent ID %s still emitted", legacyID)
		}
	}
	// Every statement carries client provenance and the pinned build.
	for _, s := range stmts {
		if s.Layer != LayerClient || s.Rank != rankNormal || s.TargetBuild != DefaultBuild {
			t.Errorf("provenance mismatch on %s: layer=%q rank=%q build=%q", s.GUID, s.Layer, s.Rank, s.TargetBuild)
		}
		if s.Source == nil || s.Source == "" {
			t.Errorf("missing source on %s", s.GUID)
		}
	}
}

// TestBuildTabStatementsPinnedExport pins the 27-tab contract: legacy IDs,
// client SkillLine labels (OD-3), resolved class names and legacy art/mask.
func TestBuildTabStatementsPinnedExport(t *testing.T) {
	if _, err := os.Stat(DefaultClientDB); err != nil {
		t.Skipf("pinned client export not present: %v", err)
	}
	stmts, err := BuildTabStatements(Options{})
	if err != nil {
		t.Fatalf("BuildTabStatements: %v", err)
	}
	ids := map[string]bool{}
	props := map[string]int{}
	vals := map[string]string{}
	for _, s := range stmts {
		ids[s.EntityID] = true
		props[s.Property]++
		vals[s.GUID] = s.ValueJSON
	}
	if len(ids) != 27 {
		t.Fatalf("talent_tab entities = %d, want 27", len(ids))
	}
	if len(stmts) != 162 {
		t.Fatalf("talent_tab statements = %d, want 162 (27 tabs x 6 properties)", len(stmts))
	}
	for _, prop := range []string{"name", "class_mask", "order_index", "spell_icon_id", "background_file", "class_name"} {
		if props[prop] != 27 {
			t.Errorf("talent_tab.%s = %d, want 27", prop, props[prop])
		}
	}
	if props["description"] != 0 {
		t.Errorf("talent_tab.description = %d, want 0 (all Description_lang empty in this build)", props["description"])
	}
	// The two renamed tabs carry the client SkillLine label; the rest keep the
	// legacy tab's own name.
	want := map[string]string{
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
		"talent_tab:261:name:1":           `"Elemental Combat"`,
		"talent_tab:203:name:1":           `"Shadow Magic"`,
		"talent_tab:281:name:1":           `"Feral Combat"`,
	}
	for guid, w := range want {
		if g, ok := vals[guid]; !ok || g != w {
			t.Errorf("%s = %q (present=%v), want %q", guid, vals[guid], ok, w)
		}
	}
	// 27/27 non-empty class names, 3 tabs per class.
	empty := 0
	byClass := map[string]int{}
	for guid, val := range vals {
		if !strings.HasSuffix(guid, ":class_name:1") {
			continue
		}
		if val == `""` {
			empty++
			continue
		}
		byClass[val]++
	}
	if empty != 0 {
		t.Errorf("empty class_name statements = %d, want 0", empty)
	}
	if len(byClass) != 9 {
		t.Errorf("distinct classes = %d, want 9 (%v)", len(byClass), byClass)
	}
	for cls, n := range byClass {
		if n != 3 {
			t.Errorf("class %s has %d tabs, want 3", cls, n)
		}
	}
}
