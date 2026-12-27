package breadthimport

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func holidayCols() []string {
	cols := []string{"ID", "Region", "Looping", "HolidayNameID", "HolidayDescriptionID", "Priority", "CalendarFilterType", "Flags"}
	for i := 0; i < 10; i++ {
		cols = append(cols, fmt.Sprintf("Duration_%d", i))
	}
	for i := 0; i < 26; i++ {
		cols = append(cols, fmt.Sprintf("Date_%d", i))
	}
	for i := 0; i < 10; i++ {
		cols = append(cols, fmt.Sprintf("CalendarFlags_%d", i))
	}
	for i := 0; i < 3; i++ {
		cols = append(cols, fmt.Sprintf("TextureFileDataID_%d", i))
	}
	return cols
}

func insertHoliday(t *testing.T, db *sql.DB, vals map[string]int64) {
	t.Helper()
	cols := holidayCols()
	ph := make([]string, len(cols))
	args := make([]any, len(cols))
	for i, c := range cols {
		ph[i] = "?"
		args[i] = vals[c]
	}
	if _, err := db.Exec("INSERT INTO Holidays ("+strings.Join(cols, ",")+") VALUES ("+strings.Join(ph, ",")+")", args...); err != nil {
		t.Fatalf("insert holiday %v: %v", vals["ID"], err)
	}
}

// buildFixtureSQLite stages a tiny client export with the tables the importer
// reads (SpellName, Mount, CharTitles, Holidays, HolidayNames) mirroring the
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
		`CREATE TABLE SpellName (ID INTEGER PRIMARY KEY, Name_lang TEXT);`,
		`CREATE TABLE Mount (
			Name_lang TEXT, SourceText_lang TEXT, Description_lang TEXT, ID INTEGER PRIMARY KEY,
			MountTypeID INTEGER, Flags INTEGER, SourceTypeEnum INTEGER, SourceSpellID INTEGER,
			PlayerConditionID INTEGER, MountFlyRideHeight REAL, UiModelSceneID INTEGER,
			MountSpecialRiderAnimKitID INTEGER, MountSpecialSpellVisualKitID INTEGER);`,
		`CREATE TABLE CharTitles (
			ID INTEGER PRIMARY KEY, Name_lang TEXT, Name1_lang TEXT, Mask_ID INTEGER, Flags INTEGER);`,
		`CREATE TABLE HolidayNames (ID INTEGER PRIMARY KEY, Name_lang TEXT);`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	hcols := holidayCols()
	defs := make([]string, len(hcols))
	for i, c := range hcols {
		if c == "ID" {
			defs[i] = "ID INTEGER PRIMARY KEY"
		} else {
			defs[i] = c + " INTEGER"
		}
	}
	if _, err := db.Exec("CREATE TABLE Holidays (" + strings.Join(defs, ", ") + ");"); err != nil {
		t.Fatalf("create Holidays: %v", err)
	}

	inserts := []string{
		`INSERT INTO SpellName VALUES (458, 'Brown Horse'), (459, 'Gray Wolf');`,
		`INSERT INTO Mount VALUES
			('Brown Horse raw', '', '', 6, 469, 0, -1, 458, 0, 0.0, 4, 0, 0),
			('Gray Wolf', 'Source raw', 'Desc raw', 7, 455, 64, 2, 459, 151684, 0.0, 44, 37708, 0),
			('Translocation', '', '', 8, 475, 0, 0, 1290805, 0, 0.0, 4, 0, 0);`,
		`INSERT INTO CharTitles VALUES
			(1, 'Bloodsail Admiral %s', 'Bloodsail Admiral %s', 111, 0),
			(2, 'Private %s', 'Private %s', 1, 4),
			(3, 'Test %s', 'Test', 2, 4);`,
		`INSERT INTO HolidayNames VALUES
			(12, 'Fireworks Spectacular'), (462, 'Call to Arms: Darkspear Islands');`,
	}
	for _, s := range inserts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	insertHoliday(t, db, map[string]int64{"ID": 1, "HolidayNameID": 999, "CalendarFilterType": 3, "Date_0": 527546368})
	insertHoliday(t, db, map[string]int64{"ID": 2, "Date_0": 111})
	insertHoliday(t, db, map[string]int64{
		"ID": 62, "Region": 1, "HolidayNameID": 12, "HolidayDescriptionID": 11,
		"Priority": 4, "CalendarFilterType": 3, "Flags": 1, "Duration_0": 18,
		"Date_0": 526449024, "Date_1": 526500000, "CalendarFlags_0": 3, "TextureFileDataID_0": 235457,
	})
	insertHoliday(t, db, map[string]int64{
		"ID": 1840, "Looping": 1, "HolidayNameID": 462, "HolidayDescriptionID": 512,
		"Flags": 3, "Duration_1": 336, "Date_0": 390084608, "Date_1": 406000000, "Date_2": 410000000,
		"TextureFileDataID_0": 235485, "TextureFileDataID_1": 235484, "TextureFileDataID_2": 235482,
	})
	return p
}

func TestBuildMountStatementsFixture(t *testing.T) {
	p := buildFixtureSQLite(t)
	stmts, err := BuildMountStatements(Options{ClientDB: p})
	if err != nil {
		t.Fatalf("BuildMountStatements: %v", err)
	}
	if len(stmts) != 28 {
		t.Fatalf("mount statements = %d, want 28", len(stmts))
	}
	got := map[string]string{}
	srcs := map[string]any{}
	for _, s := range stmts {
		if s.Kind != KindMount {
			t.Fatalf("unexpected kind %q", s.Kind)
		}
		if s.Layer != LayerClient || s.Rank != "normal" || s.TargetBuild != DefaultBuild {
			t.Fatalf("provenance mismatch on %s: layer=%q rank=%q build=%q", s.GUID, s.Layer, s.Rank, s.TargetBuild)
		}
		if s.Source == nil || s.Source == "" {
			t.Fatalf("missing source on %s", s.GUID)
		}
		got[s.GUID] = s.ValueJSON
		srcs[s.GUID] = s.Source
	}
	want := map[string]string{
		"mount:6:name:1":                            `"Brown Horse"`,
		"mount:6:name_lang:1":                       `"Brown Horse raw"`,
		"mount:6:source_spell_id:1":                 `458`,
		"mount:6:mount_type_id:1":                   `469`,
		"mount:6:flags:1":                           `0`,
		"mount:6:source_text:1":                     `""`,
		"mount:6:description:1":                     `""`,
		"mount:6:source_type_enum:1":                `-1`,
		"mount:6:ui_model_scene_id:1":               `4`,
		"mount:7:name:1":                            `"Gray Wolf"`,
		"mount:7:player_condition_id:1":             `151684`,
		"mount:7:flags:1":                           `64`,
		"mount:7:source_text:1":                     `"Source raw"`,
		"mount:7:description:1":                     `"Desc raw"`,
		"mount:7:mount_special_rider_anim_kit_id:1": `37708`,
		"mount:8:name:1":                            `""`, // SourceSpellID 1290805 absent from SpellName: honest empty
		"mount:8:name_lang:1":                       `"Translocation"`,
		"mount:8:flags:1":                           `0`,
	}
	for guid, w := range want {
		if g, ok := got[guid]; !ok || g != w {
			t.Fatalf("%s = %q (present=%v), want %q", guid, g, ok, w)
		}
	}
	for _, absent := range []string{
		"mount:6:player_condition_id:1", "mount:6:mount_special_rider_anim_kit_id:1",
		"mount:8:source_type_enum:1", "mount:8:player_condition_id:1",
	} {
		if _, ok := got[absent]; ok {
			t.Fatalf("%s must be absent", absent)
		}
	}
	if srcs["mount:6:name:1"] != "client:SpellName.Name_lang" {
		t.Fatalf("mount name source = %q, want client:SpellName.Name_lang", srcs["mount:6:name:1"])
	}
	if srcs["mount:8:name:1"] != "client:SpellName.Name_lang" {
		t.Fatalf("unresolved mount name source = %q, want client:SpellName.Name_lang", srcs["mount:8:name:1"])
	}
}

func TestBuildTitleStatementsFixture(t *testing.T) {
	p := buildFixtureSQLite(t)
	stmts, err := BuildTitleStatements(Options{ClientDB: p})
	if err != nil {
		t.Fatalf("BuildTitleStatements: %v", err)
	}
	if len(stmts) != 9 {
		t.Fatalf("title statements = %d, want 9", len(stmts))
	}
	got := map[string]string{}
	for _, s := range stmts {
		if s.Kind != KindTitle {
			t.Fatalf("unexpected kind %q", s.Kind)
		}
		if s.Layer != LayerClient || s.Rank != "normal" || s.TargetBuild != DefaultBuild {
			t.Fatalf("provenance mismatch on %s: layer=%q rank=%q build=%q", s.GUID, s.Layer, s.Rank, s.TargetBuild)
		}
		got[s.EntityID+":"+s.Property] = s.ValueJSON
	}
	want := map[string]string{
		"1:name":     `"Bloodsail Admiral %s"`,
		"1:mask_id":  `111`,
		"2:name":     `"Private %s"`,
		"2:mask_id":  `1`,
		"2:flags":    `4`,
		"3:name":     `"Test %s"`,
		"3:name_alt": `"Test"`,
		"3:mask_id":  `2`,
		"3:flags":    `4`,
	}
	for k, w := range want {
		if g, ok := got[k]; !ok || g != w {
			t.Fatalf("%s = %q (present=%v), want %q", k, g, ok, w)
		}
	}
	for _, absent := range []string{"1:flags", "1:name_alt", "2:name_alt"} {
		if _, ok := got[absent]; ok {
			t.Fatalf("%s must be absent", absent)
		}
	}
}

func TestBuildHolidayStatementsFixture(t *testing.T) {
	p := buildFixtureSQLite(t)
	stmts, err := BuildHolidayStatements(Options{ClientDB: p})
	if err != nil {
		t.Fatalf("BuildHolidayStatements: %v", err)
	}
	if len(stmts) != 30 {
		t.Fatalf("holiday statements = %d, want 30", len(stmts))
	}
	got := map[string]string{}
	srcs := map[string]any{}
	for _, s := range stmts {
		if s.Kind != KindHoliday {
			t.Fatalf("unexpected kind %q", s.Kind)
		}
		if s.Layer != LayerClient || s.Rank != "normal" || s.TargetBuild != DefaultBuild {
			t.Fatalf("provenance mismatch on %s: layer=%q rank=%q build=%q", s.GUID, s.Layer, s.Rank, s.TargetBuild)
		}
		got[s.EntityID+":"+s.Property] = s.ValueJSON
		srcs[s.EntityID+":"+s.Property] = s.Source
	}
	want := map[string]string{
		"1:name":                     `""`, // HolidayNameID 999 has no HolidayNames row: honest empty
		"1:duration":                 `0`,
		"1:flags":                    `0`,
		"1:holiday_name_id":          `999`,
		"1:calendar_filter_type":     `3`,
		"1:dates":                    `[527546368]`,
		"2:name":                     `""`, // HolidayNameID 0
		"2:dates":                    `[111]`,
		"62:name":                    `"Fireworks Spectacular"`,
		"62:duration":                `18`,
		"62:flags":                   `1`,
		"62:region":                  `1`,
		"62:holiday_name_id":         `12`,
		"62:holiday_description_id":  `11`,
		"62:priority":                `4`,
		"62:dates":                   `[526449024,526500000]`,
		"62:calendar_flags":          `[3]`,
		"62:texture_file_data_ids":   `[235457]`,
		"1840:name":                  `"Call to Arms: Darkspear Islands"`,
		"1840:duration":              `0`,
		"1840:flags":                 `3`,
		"1840:looping":               `1`,
		"1840:duration_1":            `336`,
		"1840:dates":                 `[390084608,406000000,410000000]`,
		"1840:texture_file_data_ids": `[235485,235484,235482]`,
	}
	for k, w := range want {
		if g, ok := got[k]; !ok || g != w {
			t.Fatalf("%s = %q (present=%v), want %q", k, g, ok, w)
		}
	}
	for _, absent := range []string{
		"2:holiday_name_id", "2:calendar_filter_type", "2:calendar_flags", "2:texture_file_data_ids",
		"1840:region", "1840:priority", "1840:calendar_filter_type", "1840:calendar_flags",
	} {
		if _, ok := got[absent]; ok {
			t.Fatalf("%s must be absent", absent)
		}
	}
	if srcs["1:name"] != "client:Holidays.HolidayNameID" {
		t.Fatalf("unresolved holiday name source = %q, want client:Holidays.HolidayNameID", srcs["1:name"])
	}
	if srcs["62:name"] != "client:HolidayNames.Name_lang" {
		t.Fatalf("resolved holiday name source = %q, want client:HolidayNames.Name_lang", srcs["62:name"])
	}
}

func TestBuildStatementsPinnedExport(t *testing.T) {
	if _, err := os.Stat(DefaultClientDB); err != nil {
		t.Skipf("pinned client export not present: %v", err)
	}

	mountStmts, err := BuildMountStatements(Options{})
	if err != nil {
		t.Fatalf("BuildMountStatements: %v", err)
	}
	mountIDs := map[string]bool{}
	mountProps := map[string]int{}
	mountVals := map[string]string{}
	mountEmptyNames := 0
	for _, s := range mountStmts {
		mountIDs[s.EntityID] = true
		mountProps[s.Property]++
		mountVals[s.GUID] = s.ValueJSON
		if s.Property == "name" && s.ValueJSON == `""` {
			mountEmptyNames++
		}
		if s.Layer != LayerClient || s.Rank != "normal" || s.TargetBuild != DefaultBuild || s.Source == nil || s.Source == "" {
			t.Fatalf("provenance mismatch on %s: layer=%q rank=%q build=%q src=%v", s.GUID, s.Layer, s.Rank, s.TargetBuild, s.Source)
		}
	}
	if len(mountIDs) != 144 {
		t.Fatalf("mount entities = %d, want 144", len(mountIDs))
	}
	if len(mountStmts) != 1303 {
		t.Fatalf("mount statements = %d, want 1303", len(mountStmts))
	}
	for _, prop := range []string{"name", "name_lang", "source_spell_id", "mount_type_id", "flags", "source_text", "description", "source_type_enum", "ui_model_scene_id"} {
		if mountProps[prop] != 144 {
			t.Fatalf("mount.%s statements = %d, want 144", prop, mountProps[prop])
		}
	}
	if mountProps["player_condition_id"] != 6 || mountProps["mount_special_rider_anim_kit_id"] != 1 {
		t.Fatalf("mount optional counts: player_condition_id=%d (want 6) rider_anim=%d (want 1)",
			mountProps["player_condition_id"], mountProps["mount_special_rider_anim_kit_id"])
	}
	if mountEmptyNames != 5 {
		t.Fatalf("empty-name mounts = %d, want 5 (SourceSpellID has no SpellName row)", mountEmptyNames)
	}
	for guid, want := range map[string]string{
		"mount:6:name:1":         `"Brown Horse"`,
		"mount:6:name_lang:1":    `"Brown Horse"`,
		"mount:6:source_text:1":  `""`,
		"mount:6:description:1":  `""`,
		"mount:2971:name:1":      `""`,
		"mount:2971:name_lang:1": `"Translocation"`,
	} {
		if g, ok := mountVals[guid]; !ok || g != want {
			t.Fatalf("%s = %q (present=%v), want %q", guid, g, ok, want)
		}
	}

	titleStmts, err := BuildTitleStatements(Options{})
	if err != nil {
		t.Fatalf("BuildTitleStatements: %v", err)
	}
	titleIDs := map[string]bool{}
	titleProps := map[string]int{}
	titleVals := map[string]string{}
	for _, s := range titleStmts {
		titleIDs[s.EntityID] = true
		titleProps[s.Property]++
		titleVals[s.GUID] = s.ValueJSON
		if s.Layer != LayerClient || s.Rank != "normal" || s.TargetBuild != DefaultBuild || s.Source == nil || s.Source == "" {
			t.Fatalf("provenance mismatch on %s", s.GUID)
		}
	}
	if len(titleIDs) != 41 {
		t.Fatalf("title entities = %d, want 41", len(titleIDs))
	}
	if len(titleStmts) != 111 {
		t.Fatalf("title statements = %d, want 111", len(titleStmts))
	}
	if titleProps["name"] != 41 || titleProps["mask_id"] != 41 || titleProps["flags"] != 28 || titleProps["name_alt"] != 1 {
		t.Fatalf("title property counts: name=%d mask_id=%d flags=%d name_alt=%d (want 41/41/28/1)",
			titleProps["name"], titleProps["mask_id"], titleProps["flags"], titleProps["name_alt"])
	}
	for guid, want := range map[string]string{
		"title:144:name:1":      `"Bloodsail Admiral %s"`,
		"title:1312:name:1":     `"[DNT] Test %s"`,
		"title:1312:name_alt:1": `"DNT Test %s"`,
	} {
		if g, ok := titleVals[guid]; !ok || g != want {
			t.Fatalf("%s = %q (present=%v), want %q", guid, g, ok, want)
		}
	}

	holStmts, err := BuildHolidayStatements(Options{})
	if err != nil {
		t.Fatalf("BuildHolidayStatements: %v", err)
	}
	holIDs := map[string]bool{}
	holProps := map[string]int{}
	holVals := map[string]string{}
	holEmptyNames := 0
	for _, s := range holStmts {
		holIDs[s.EntityID] = true
		holProps[s.Property]++
		holVals[s.GUID] = s.ValueJSON
		if s.Property == "name" && s.ValueJSON == `""` {
			holEmptyNames++
		}
		if s.Layer != LayerClient || s.Rank != "normal" || s.TargetBuild != DefaultBuild || s.Source == nil || s.Source == "" {
			t.Fatalf("provenance mismatch on %s", s.GUID)
		}
	}
	if len(holIDs) != 23 {
		t.Fatalf("holiday entities = %d, want 23", len(holIDs))
	}
	if len(holStmts) != 200 {
		t.Fatalf("holiday statements = %d, want 200", len(holStmts))
	}
	for prop, n := range map[string]int{
		"name": 23, "duration": 23, "flags": 23, "region": 1, "looping": 3,
		"holiday_name_id": 18, "holiday_description_id": 19, "priority": 12,
		"calendar_filter_type": 21, "duration_1": 3, "dates": 23,
		"calendar_flags": 18, "texture_file_data_ids": 13,
	} {
		if holProps[prop] != n {
			t.Fatalf("holiday.%s statements = %d, want %d", prop, holProps[prop], n)
		}
	}
	if holEmptyNames != 5 {
		t.Fatalf("empty-name holidays = %d, want 5 (HolidayNameID 0)", holEmptyNames)
	}
	for guid, want := range map[string]string{
		"holiday:1:name:1":       `""`,
		"holiday:141:name:1":     `"Feast of Winter Veil"`,
		"holiday:141:duration:1": `432`,
		"holiday:1879:flags:1":   `3`,
	} {
		if g, ok := holVals[guid]; !ok || g != want {
			t.Fatalf("%s = %q (present=%v), want %q", guid, g, ok, want)
		}
	}
}
