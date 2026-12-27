// Package breadthimport synthesizes canonical mount, title and holiday entities
// and statements from the pinned client export (Mount, SpellName, CharTitles,
// Holidays, HolidayNames) read read-only.
package breadthimport

import (
	"database/sql"
	"fmt"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	_ "modernc.org/sqlite"
)

const (
	DefaultClientDB = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	DefaultBuild    = "1.60.1.71619"
	LayerClient     = "client"
	KindMount       = "mount"
	KindTitle       = "title"
	KindHoliday     = "holiday"
	rankNormal      = "normal"
)

// Options configures breadth statement synthesis.
type Options struct {
	ClientDB    string
	TargetBuild string
}

func defaultOpts(opts Options) (string, string) {
	clientPath := opts.ClientDB
	if clientPath == "" {
		clientPath = DefaultClientDB
	}
	targetBuild := opts.TargetBuild
	if targetBuild == "" {
		targetBuild = DefaultBuild
	}
	return clientPath, targetBuild
}

func openClient(clientPath string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", clientPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client db: %w", err)
	}
	return db, nil
}

func strPtr(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	s := n.String
	return &s
}

func intPtr(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

func addStmt(stmts *[]oracle2.StatementInput, kind string, id int64, prop string, val any, src, targetBuild string) error {
	if val == nil {
		return nil
	}
	vj, err := pipeline.CanonJSON(val)
	if err != nil {
		return err
	}
	eid := strconv.FormatInt(id, 10)
	*stmts = append(*stmts, oracle2.StatementInput{
		GUID:        fmt.Sprintf("%s:%s:%s:1", kind, eid, prop),
		Kind:        kind,
		EntityID:    eid,
		Property:    prop,
		ValueJSON:   vj,
		Rank:        rankNormal,
		Layer:       LayerClient,
		Source:      src,
		TargetBuild: targetBuild,
	})
	return nil
}

func loadSpellNames(db *sql.DB) (map[int64]string, error) {
	rows, err := db.Query(`SELECT ID, Name_lang FROM SpellName`)
	if err != nil {
		return nil, fmt.Errorf("query SpellName: %w", err)
	}
	defer rows.Close()
	names := map[int64]string{}
	for rows.Next() {
		var id int64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan SpellName: %w", err)
		}
		if name.Valid {
			names[id] = name.String
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate SpellName: %w", err)
	}
	return names, nil
}

func loadHolidayNames(db *sql.DB) (map[int64]string, error) {
	rows, err := db.Query(`SELECT ID, Name_lang FROM HolidayNames`)
	if err != nil {
		return nil, fmt.Errorf("query HolidayNames: %w", err)
	}
	defer rows.Close()
	names := map[int64]string{}
	for rows.Next() {
		var id int64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan HolidayNames: %w", err)
		}
		if name.Valid {
			names[id] = name.String
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate HolidayNames: %w", err)
	}
	return names, nil
}

// BuildMountStatements reads Mount and SpellName from the pinned client export
// and returns canonical statements for kind='mount' (one entity per Mount.ID).
//
// Rules (house empty-vs-missing convention):
//   - name = SpellName.Name_lang of SourceSpellID; emitted for every mount with
//     the honest empty string "" where SpellName has no row for that spell
//     (never invented, never borrowed from Mount.Name_lang);
//   - name_lang = raw Mount.Name_lang (present on every row of this build);
//   - source_text / description = raw SourceText_lang / Description_lang,
//     emitted for every row including the explicit empty string "" (the client
//     holds no acquisition/source text in this build);
//   - source_spell_id, mount_type_id, flags emitted for every row;
//   - source_type_enum, player_condition_id, ui_model_scene_id,
//     mount_special_rider_anim_kit_id emitted only where non-zero;
//   - MountFlyRideHeight and MountSpecialSpellVisualKitID are 0 on every row
//     and are not emitted.
func BuildMountStatements(opts Options) ([]oracle2.StatementInput, error) {
	clientPath, targetBuild := defaultOpts(opts)
	db, err := openClient(clientPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	names, err := loadSpellNames(db)
	if err != nil {
		return nil, err
	}

	rows, err := db.Query(`SELECT ID, Name_lang, SourceText_lang, Description_lang, MountTypeID, Flags,
		SourceTypeEnum, SourceSpellID, PlayerConditionID, UiModelSceneID, MountSpecialRiderAnimKitID
		FROM Mount ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query Mount: %w", err)
	}
	defer rows.Close()

	var stmts []oracle2.StatementInput
	for rows.Next() {
		var (
			id                                                    int64
			nameLang, sourceText, desc                            sql.NullString
			mountType, flags, sourceType, sourceSpell, playerCond sql.NullInt64
			uiScene, riderAnim                                    sql.NullInt64
		)
		if err := rows.Scan(&id, &nameLang, &sourceText, &desc, &mountType, &flags,
			&sourceType, &sourceSpell, &playerCond, &uiScene, &riderAnim); err != nil {
			return nil, fmt.Errorf("scan Mount: %w", err)
		}

		add := func(prop string, val any, src string) error {
			return addStmt(&stmts, KindMount, id, prop, val, src, targetBuild)
		}

		// Display name: SpellName of SourceSpellID; honest empty when missing.
		spellName := ""
		if v := intPtr(sourceSpell); v != nil && *v != 0 {
			spellName = names[*v]
		}
		if err := add("name", spellName, "client:SpellName.Name_lang"); err != nil {
			return nil, err
		}
		if v := strPtr(nameLang); v != nil {
			if err := add("name_lang", *v, "client:Mount.Name_lang"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(sourceSpell); v != nil {
			if err := add("source_spell_id", *v, "client:Mount.SourceSpellID"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(mountType); v != nil {
			if err := add("mount_type_id", *v, "client:Mount.MountTypeID"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(flags); v != nil {
			if err := add("flags", *v, "client:Mount.Flags"); err != nil {
				return nil, err
			}
		}
		if v := strPtr(sourceText); v != nil {
			if err := add("source_text", *v, "client:Mount.SourceText_lang"); err != nil {
				return nil, err
			}
		}
		if v := strPtr(desc); v != nil {
			if err := add("description", *v, "client:Mount.Description_lang"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(sourceType); v != nil && *v != 0 {
			if err := add("source_type_enum", *v, "client:Mount.SourceTypeEnum"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(playerCond); v != nil && *v != 0 {
			if err := add("player_condition_id", *v, "client:Mount.PlayerConditionID"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(uiScene); v != nil && *v != 0 {
			if err := add("ui_model_scene_id", *v, "client:Mount.UiModelSceneID"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(riderAnim); v != nil && *v != 0 {
			if err := add("mount_special_rider_anim_kit_id", *v, "client:Mount.MountSpecialRiderAnimKitID"); err != nil {
				return nil, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate Mount: %w", err)
	}
	return stmts, nil
}

// BuildTitleStatements reads CharTitles from the pinned client export and
// returns canonical statements for kind='title' (one entity per CharTitles.ID).
//
// Rules:
//   - name = raw CharTitles.Name_lang (the "%s" character-name placeholder and
//     any client escapes are preserved verbatim, never decoded or substituted);
//   - name_alt = raw CharTitles.Name1_lang, emitted only where it differs from
//     Name_lang (one row in build 1.60.1.71619);
//   - mask_id and flags emitted only where non-zero.
func BuildTitleStatements(opts Options) ([]oracle2.StatementInput, error) {
	clientPath, targetBuild := defaultOpts(opts)
	db, err := openClient(clientPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`SELECT ID, Name_lang, Name1_lang, Mask_ID, Flags FROM CharTitles ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query CharTitles: %w", err)
	}
	defer rows.Close()

	var stmts []oracle2.StatementInput
	for rows.Next() {
		var (
			id              int64
			nameLang, name1 sql.NullString
			maskID, flags   sql.NullInt64
		)
		if err := rows.Scan(&id, &nameLang, &name1, &maskID, &flags); err != nil {
			return nil, fmt.Errorf("scan CharTitles: %w", err)
		}
		add := func(prop string, val any, src string) error {
			return addStmt(&stmts, KindTitle, id, prop, val, src, targetBuild)
		}
		if v := strPtr(nameLang); v != nil {
			if err := add("name", *v, "client:CharTitles.Name_lang"); err != nil {
				return nil, err
			}
		}
		if v := strPtr(name1); v != nil && (!nameLang.Valid || *v != nameLang.String) {
			if err := add("name_alt", *v, "client:CharTitles.Name1_lang"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(maskID); v != nil && *v != 0 {
			if err := add("mask_id", *v, "client:CharTitles.Mask_ID"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(flags); v != nil && *v != 0 {
			if err := add("flags", *v, "client:CharTitles.Flags"); err != nil {
				return nil, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate CharTitles: %w", err)
	}
	return stmts, nil
}

// BuildHolidayStatements reads Holidays and HolidayNames from the pinned client
// export and returns canonical statements for kind='holiday' (one entity per
// Holidays.ID).
//
// Rules:
//   - name = HolidayNames.Name_lang of HolidayNameID; emitted for every holiday
//     with the honest empty string "" where HolidayNameID is 0 or has no
//     HolidayNames row (source client:Holidays.HolidayNameID when unresolved);
//   - duration = Duration_0 and flags = Flags, emitted for every row (explicit
//     0 included);
//   - region, looping, holiday_name_id, holiday_description_id, priority,
//     calendar_filter_type emitted only where non-zero;
//   - duration_1..duration_9 emitted only where non-zero;
//   - dates = JSON array of the non-zero Date_0..25 in index order, emitted
//     when any Date_N is non-zero (entries are contiguous from index 0 in this
//     build);
//   - calendar_flags = JSON array of the non-zero CalendarFlags_0..9 in index
//     order, emitted when any is non-zero;
//   - texture_file_data_ids = JSON array of the non-zero TextureFileDataID_0..2
//     in index order, emitted when any is non-zero.
func BuildHolidayStatements(opts Options) ([]oracle2.StatementInput, error) {
	clientPath, targetBuild := defaultOpts(opts)
	db, err := openClient(clientPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	names, err := loadHolidayNames(db)
	if err != nil {
		return nil, err
	}

	rows, err := db.Query(`SELECT ID, Region, Looping, HolidayNameID, HolidayDescriptionID, Priority, CalendarFilterType, Flags,
		Duration_0, Duration_1, Duration_2, Duration_3, Duration_4, Duration_5, Duration_6, Duration_7, Duration_8, Duration_9,
		Date_0, Date_1, Date_2, Date_3, Date_4, Date_5, Date_6, Date_7, Date_8, Date_9,
		Date_10, Date_11, Date_12, Date_13, Date_14, Date_15, Date_16, Date_17, Date_18, Date_19,
		Date_20, Date_21, Date_22, Date_23, Date_24, Date_25,
		CalendarFlags_0, CalendarFlags_1, CalendarFlags_2, CalendarFlags_3, CalendarFlags_4,
		CalendarFlags_5, CalendarFlags_6, CalendarFlags_7, CalendarFlags_8, CalendarFlags_9,
		TextureFileDataID_0, TextureFileDataID_1, TextureFileDataID_2
		FROM Holidays ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query Holidays: %w", err)
	}
	defer rows.Close()

	var stmts []oracle2.StatementInput
	for rows.Next() {
		var (
			id                                                           int64
			region, looping, nameID, descID, priority, filterType, flags sql.NullInt64
			durations                                                    [10]sql.NullInt64
			dates                                                        [26]sql.NullInt64
			calFlags                                                     [10]sql.NullInt64
			textures                                                     [3]sql.NullInt64
		)
		args := []any{&id, &region, &looping, &nameID, &descID, &priority, &filterType, &flags}
		for i := range durations {
			args = append(args, &durations[i])
		}
		for i := range dates {
			args = append(args, &dates[i])
		}
		for i := range calFlags {
			args = append(args, &calFlags[i])
		}
		for i := range textures {
			args = append(args, &textures[i])
		}
		if err := rows.Scan(args...); err != nil {
			return nil, fmt.Errorf("scan Holidays: %w", err)
		}

		add := func(prop string, val any, src string) error {
			return addStmt(&stmts, KindHoliday, id, prop, val, src, targetBuild)
		}

		name, resolved := "", false
		if v := intPtr(nameID); v != nil && *v != 0 {
			name, resolved = names[*v]
		}
		nameSource := "client:Holidays.HolidayNameID"
		if resolved {
			nameSource = "client:HolidayNames.Name_lang"
		}
		if err := add("name", name, nameSource); err != nil {
			return nil, err
		}
		if v := intPtr(durations[0]); v != nil {
			if err := add("duration", *v, "client:Holidays.Duration_0"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(flags); v != nil {
			if err := add("flags", *v, "client:Holidays.Flags"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(region); v != nil && *v != 0 {
			if err := add("region", *v, "client:Holidays.Region"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(looping); v != nil && *v != 0 {
			if err := add("looping", *v, "client:Holidays.Looping"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(nameID); v != nil && *v != 0 {
			if err := add("holiday_name_id", *v, "client:Holidays.HolidayNameID"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(descID); v != nil && *v != 0 {
			if err := add("holiday_description_id", *v, "client:Holidays.HolidayDescriptionID"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(priority); v != nil && *v != 0 {
			if err := add("priority", *v, "client:Holidays.Priority"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(filterType); v != nil && *v != 0 {
			if err := add("calendar_filter_type", *v, "client:Holidays.CalendarFilterType"); err != nil {
				return nil, err
			}
		}
		for i := 1; i < len(durations); i++ {
			if v := intPtr(durations[i]); v != nil && *v != 0 {
				if err := add(fmt.Sprintf("duration_%d", i), *v, fmt.Sprintf("client:Holidays.Duration_%d", i)); err != nil {
					return nil, err
				}
			}
		}
		if vals := nonZeroInts(dates[:]); len(vals) > 0 {
			if err := add("dates", vals, "client:Holidays.Date_0..25"); err != nil {
				return nil, err
			}
		}
		if vals := nonZeroInts(calFlags[:]); len(vals) > 0 {
			if err := add("calendar_flags", vals, "client:Holidays.CalendarFlags_0..9"); err != nil {
				return nil, err
			}
		}
		if vals := nonZeroInts(textures[:]); len(vals) > 0 {
			if err := add("texture_file_data_ids", vals, "client:Holidays.TextureFileDataID_0..2"); err != nil {
				return nil, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate Holidays: %w", err)
	}
	return stmts, nil
}

func nonZeroInts(cols []sql.NullInt64) []int64 {
	var out []int64
	for _, c := range cols {
		if c.Valid && c.Int64 != 0 {
			out = append(out, c.Int64)
		}
	}
	return out
}
