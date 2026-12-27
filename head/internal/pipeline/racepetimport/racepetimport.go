// Package racepetimport synthesizes canonical race and creature_family
// entities and statements from the pinned client export (ChrRaces,
// CreatureType, CharBaseInfo, SkillLine, SkillLineAbility, ChrRaceRacialAbility,
// CreatureFamily) read read-only.
package racepetimport

import (
	"database/sql"
	"fmt"
	"sort"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	_ "modernc.org/sqlite"
)

const (
	DefaultClientDB = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	DefaultBuild    = "1.60.1.71619"
	LayerClient     = "client"
	KindRace        = "race"
	KindFamily      = "creature_family"
	rankNormal      = "normal"
)

// Options configures race / creature_family statement synthesis.
type Options struct {
	ClientDB    string
	TargetBuild string
}

// racialAbility is one ChrRaceRacialAbility row as carried on race.racial_abilities.
type racialAbility struct {
	Name             string `json:"name"`
	Description      string `json:"description"`
	ShortDescription string `json:"short_description"`
	IconFDID         int64  `json:"icon_fdid"`
	Order            int64  `json:"order"`
}

type raceRow struct {
	ID               int64
	Name             *string
	ShortName        *string
	LoreName         *string
	LoreDescription  *string
	Flags            *int64
	FactionID        *int64
	Alliance         *int64
	CreatureType     *int64
	UIDisplayOrder   *int64
	PlayableRaceBit  *int64
	BaseLanguage     *int64
	DefaultClassID   *int64
	CreateScreenFDID *int64
	SelectScreenFDID *int64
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

func loadRaces(db *sql.DB) ([]raceRow, error) {
	rows, err := db.Query(`SELECT ID, Name_lang, Short_name_lang, Lore_name_lang, LoreDescription_lang,
		Flags, FactionID, Alliance, CreatureType, UiDisplayOrder, PlayableRaceBit, BaseLanguage,
		DefaultClassID, CreateScreenFileDataID, SelectScreenFileDataID
		FROM ChrRaces ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query ChrRaces: %w", err)
	}
	defer rows.Close()
	var out []raceRow
	for rows.Next() {
		var r raceRow
		var name, shortName, loreName, loreDesc sql.NullString
		var flags, facID, alliance, ctype, uiOrder, bit, lang, defCls, createFDID, selectFDID sql.NullInt64
		if err := rows.Scan(&r.ID, &name, &shortName, &loreName, &loreDesc,
			&flags, &facID, &alliance, &ctype, &uiOrder, &bit, &lang, &defCls, &createFDID, &selectFDID); err != nil {
			return nil, fmt.Errorf("scan ChrRaces: %w", err)
		}
		r.Name = strPtr(name)
		r.ShortName = strPtr(shortName)
		r.LoreName = strPtr(loreName)
		r.LoreDescription = strPtr(loreDesc)
		r.Flags = intPtr(flags)
		r.FactionID = intPtr(facID)
		r.Alliance = intPtr(alliance)
		r.CreatureType = intPtr(ctype)
		r.UIDisplayOrder = intPtr(uiOrder)
		r.PlayableRaceBit = intPtr(bit)
		r.BaseLanguage = intPtr(lang)
		r.DefaultClassID = intPtr(defCls)
		r.CreateScreenFDID = intPtr(createFDID)
		r.SelectScreenFDID = intPtr(selectFDID)
		out = append(out, r)
	}
	return out, rows.Err()
}

// loadRaceClasses reads CharBaseInfo (explicit RaceID, ClassID pairs — the
// client export's race/class availability table; SkillRaceClassInfo is a skill
// line availability table keyed by SkillID + ClassMask, not race_id/class_id).
func loadRaceClasses(db *sql.DB) (map[int64][]int64, error) {
	rows, err := db.Query(`SELECT RaceID, ClassID FROM CharBaseInfo ORDER BY RaceID ASC, ClassID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query CharBaseInfo: %w", err)
	}
	defer rows.Close()
	seen := map[int64]map[int64]bool{}
	for rows.Next() {
		var rid, cid int64
		if err := rows.Scan(&rid, &cid); err != nil {
			return nil, fmt.Errorf("scan CharBaseInfo: %w", err)
		}
		if seen[rid] == nil {
			seen[rid] = map[int64]bool{}
		}
		seen[rid][cid] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := map[int64][]int64{}
	for rid, set := range seen {
		for cid := range set {
			out[rid] = append(out[rid], cid)
		}
		sort.Slice(out[rid], func(i, j int) bool { return out[rid][i] < out[rid][j] })
	}
	return out, nil
}

// loadRaceSpells resolves racial spells deterministically from the racial
// SkillLine rows (CategoryID = 9, Flags = 146 — the 9 racial skill lines in
// build 1.60.1.71619) through SkillLineAbility's 64-bit race mask
// (uint32(RaceMasks_0) | uint64(uint32(RaceMasks_1)) << 32) tested at
// ChrRaces.PlayableRaceBit. Returns sorted distinct spell IDs per ChrRaces.ID.
func loadRaceSpells(db *sql.DB, races []raceRow) (map[int64][]int64, error) {
	slRows, err := db.Query(`SELECT ID FROM SkillLine WHERE CategoryID = 9 AND Flags = 146 ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query racial SkillLine: %w", err)
	}
	var slIDs []int64
	for slRows.Next() {
		var id int64
		if err := slRows.Scan(&id); err != nil {
			slRows.Close()
			return nil, err
		}
		slIDs = append(slIDs, id)
	}
	slRows.Close()

	byRace := map[int64]map[int64]bool{}
	if len(slIDs) > 0 {
		args := make([]any, len(slIDs))
		placeholders := ""
		for i, id := range slIDs {
			args[i] = id
			if i > 0 {
				placeholders += ","
			}
			placeholders += "?"
		}
		rows, err := db.Query(`SELECT Spell, RaceMasks_0, RaceMasks_1 FROM SkillLineAbility
			WHERE SkillLine IN (`+placeholders+`) ORDER BY Spell ASC`, args...)
		if err != nil {
			return nil, fmt.Errorf("query racial SkillLineAbility: %w", err)
		}
		type abRow struct{ spell, rm0, rm1 int64 }
		var abs []abRow
		for rows.Next() {
			var a abRow
			if err := rows.Scan(&a.spell, &a.rm0, &a.rm1); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan racial SkillLineAbility: %w", err)
			}
			abs = append(abs, a)
		}
		rows.Close()

		for _, r := range races {
			if r.PlayableRaceBit == nil || *r.PlayableRaceBit < 0 || *r.PlayableRaceBit >= 64 {
				continue
			}
			shift := uint(*r.PlayableRaceBit)
			bitMask := uint64(1) << shift
			for _, a := range abs {
				m := uint64(uint32(a.rm0)) | (uint64(uint32(a.rm1)) << 32)
				if m&bitMask == 0 {
					continue
				}
				if byRace[r.ID] == nil {
					byRace[r.ID] = map[int64]bool{}
				}
				byRace[r.ID][a.spell] = true
			}
		}
	}
	out := map[int64][]int64{}
	for rid, set := range byRace {
		for sp := range set {
			out[rid] = append(out[rid], sp)
		}
		sort.Slice(out[rid], func(i, j int) bool { return out[rid][i] < out[rid][j] })
	}
	return out, nil
}

func loadRacialAbilities(db *sql.DB) (map[int64][]racialAbility, error) {
	rows, err := db.Query(`SELECT ChrRacesID, Name_lang, Description_lang, DescriptionShort_lang, Icon, "Order"
		FROM ChrRaceRacialAbility ORDER BY ChrRacesID ASC, "Order" ASC, ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query ChrRaceRacialAbility: %w", err)
	}
	defer rows.Close()
	out := map[int64][]racialAbility{}
	for rows.Next() {
		var rid int64
		var name, desc, sdesc sql.NullString
		var icon, ord sql.NullInt64
		if err := rows.Scan(&rid, &name, &desc, &sdesc, &icon, &ord); err != nil {
			return nil, fmt.Errorf("scan ChrRaceRacialAbility: %w", err)
		}
		ra := racialAbility{
			Name:             name.String,
			Description:      desc.String,
			ShortDescription: sdesc.String,
			IconFDID:         icon.Int64,
			Order:            ord.Int64,
		}
		out[rid] = append(out[rid], ra)
	}
	return out, rows.Err()
}

func loadCreatureTypeNames(db *sql.DB) (map[int64]string, error) {
	rows, err := db.Query(`SELECT ID, Name_lang FROM CreatureType ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query CreatureType: %w", err)
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan CreatureType: %w", err)
		}
		if name.Valid {
			out[id] = name.String
		}
	}
	return out, rows.Err()
}

// BuildRaceStatements reads ChrRaces and its held reference tables from the
// pinned client export and returns canonical statements for kind='race' (one
// entity per ChrRaces.ID — all 58 rows, never filtered to playable races).
//
// Conventions (house #377/#391):
//   - layer=client, rank=normal, target_build=<TargetBuild>, source=client:<Table>.<Col>;
//   - NULL column -> property absent (missing); present text (including "")
//     -> emitted raw (short_name, lore_description carry explicit "" where empty);
//   - create_screen_fdid / select_screen_fdid emitted only where non-zero
//     (art FDIDs imported as numbers only; art extraction is a separate card);
//   - classes = sorted JSON array of CharBaseInfo.ClassID for RaceID (10 races),
//     absent where no CharBaseInfo rows are held;
//   - racial_spells = sorted distinct SkillLineAbility.Spell IDs on the racial
//     SkillLines whose 64-bit RaceMasks pair has the race's PlayableRaceBit set
//     (10 races; absent on all others, never guessed from stream footage);
//   - racial_abilities = JSON array of {name, description, short_description,
//     icon_fdid, order} from ChrRaceRacialAbility ordered by Order, ID
//     (10 races; raw client text incl. any |c color codes, never decoded here).
func BuildRaceStatements(opts Options) ([]oracle2.StatementInput, error) {
	clientPath, targetBuild := defaultOpts(opts)
	db, err := openClient(clientPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	races, err := loadRaces(db)
	if err != nil {
		return nil, err
	}
	ctNames, err := loadCreatureTypeNames(db)
	if err != nil {
		return nil, err
	}
	classes, err := loadRaceClasses(db)
	if err != nil {
		return nil, err
	}
	spells, err := loadRaceSpells(db, races)
	if err != nil {
		return nil, err
	}
	rab, err := loadRacialAbilities(db)
	if err != nil {
		return nil, err
	}

	var stmts []oracle2.StatementInput
	for _, r := range races {
		add := func(prop string, val any, src string) error {
			return addStmt(&stmts, KindRace, r.ID, prop, val, src, targetBuild)
		}
		if v := r.Name; v != nil {
			if err := add("name", *v, "client:ChrRaces.Name_lang"); err != nil {
				return nil, err
			}
		}
		if v := r.ShortName; v != nil {
			if err := add("short_name", *v, "client:ChrRaces.Short_name_lang"); err != nil {
				return nil, err
			}
		}
		if v := r.LoreName; v != nil {
			if err := add("lore_name", *v, "client:ChrRaces.Lore_name_lang"); err != nil {
				return nil, err
			}
		}
		if v := r.LoreDescription; v != nil {
			if err := add("lore_description", *v, "client:ChrRaces.LoreDescription_lang"); err != nil {
				return nil, err
			}
		}
		if v := r.Flags; v != nil {
			if err := add("flags", *v, "client:ChrRaces.Flags"); err != nil {
				return nil, err
			}
		}
		if v := r.FactionID; v != nil {
			if err := add("faction_id", *v, "client:ChrRaces.FactionID"); err != nil {
				return nil, err
			}
		}
		if v := r.Alliance; v != nil {
			if err := add("alliance", *v, "client:ChrRaces.Alliance"); err != nil {
				return nil, err
			}
		}
		if v := r.CreatureType; v != nil {
			if err := add("creature_type", *v, "client:ChrRaces.CreatureType"); err != nil {
				return nil, err
			}
			ctName, ok := ctNames[*v]
			src := "client:CreatureType.Name_lang"
			if !ok {
				ctName = ""
				src = "client:ChrRaces.CreatureType"
			}
			if err := add("creature_type_name", ctName, src); err != nil {
				return nil, err
			}
		}
		if v := r.UIDisplayOrder; v != nil {
			if err := add("ui_display_order", *v, "client:ChrRaces.UiDisplayOrder"); err != nil {
				return nil, err
			}
		}
		if v := r.PlayableRaceBit; v != nil {
			if err := add("playable_race_bit", *v, "client:ChrRaces.PlayableRaceBit"); err != nil {
				return nil, err
			}
		}
		if v := r.BaseLanguage; v != nil {
			if err := add("base_language", *v, "client:ChrRaces.BaseLanguage"); err != nil {
				return nil, err
			}
		}
		if v := r.DefaultClassID; v != nil {
			if err := add("default_class_id", *v, "client:ChrRaces.DefaultClassID"); err != nil {
				return nil, err
			}
		}
		if v := r.CreateScreenFDID; v != nil && *v != 0 {
			if err := add("create_screen_fdid", *v, "client:ChrRaces.CreateScreenFileDataID"); err != nil {
				return nil, err
			}
		}
		if v := r.SelectScreenFDID; v != nil && *v != 0 {
			if err := add("select_screen_fdid", *v, "client:ChrRaces.SelectScreenFileDataID"); err != nil {
				return nil, err
			}
		}
		if cls := classes[r.ID]; len(cls) > 0 {
			if err := add("classes", cls, "client:CharBaseInfo.ClassID"); err != nil {
				return nil, err
			}
		}
		if sp := spells[r.ID]; len(sp) > 0 {
			if err := add("racial_spells", sp, "client:SkillLineAbility.Spell"); err != nil {
				return nil, err
			}
		}
		if ab := rab[r.ID]; len(ab) > 0 {
			if err := add("racial_abilities", ab, "client:ChrRaceRacialAbility"); err != nil {
				return nil, err
			}
		}
	}
	return stmts, nil
}

// BuildCreatureFamilyStatements reads CreatureFamily from the pinned client
// export and returns canonical statements for kind='creature_family' (one
// entity per CreatureFamily.ID — all 27 rows, hunter and non-hunter families
// alike, never silently filtered).
//
// Rules:
//   - name = Name_lang (NULL -> absent, present text raw);
//   - pet_food_mask = PetFoodMask (diet bitmask, as authored incl. 0; no food
//     label table is held in the export so bit labels are never invented);
//   - pet_talent_type = PetTalentType (as authored);
//   - skill_line_0 = SkillLine_0 (as authored);
//   - icon_fdid = IconFileID only where non-zero (missing when 0);
//   - skill_line_1 emitted only where non-zero.
func BuildCreatureFamilyStatements(opts Options) ([]oracle2.StatementInput, error) {
	clientPath, targetBuild := defaultOpts(opts)
	db, err := openClient(clientPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`SELECT ID, Name_lang, PetFoodMask, PetTalentType, SkillLine_0, IconFileID, SkillLine_1
		FROM CreatureFamily ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query CreatureFamily: %w", err)
	}
	defer rows.Close()

	var stmts []oracle2.StatementInput
	for rows.Next() {
		var id int64
		var name sql.NullString
		var foodMask, talentType, sl0, icon, sl1 sql.NullInt64
		if err := rows.Scan(&id, &name, &foodMask, &talentType, &sl0, &icon, &sl1); err != nil {
			return nil, fmt.Errorf("scan CreatureFamily: %w", err)
		}
		add := func(prop string, val any, src string) error {
			return addStmt(&stmts, KindFamily, id, prop, val, src, targetBuild)
		}
		if v := strPtr(name); v != nil {
			if err := add("name", *v, "client:CreatureFamily.Name_lang"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(foodMask); v != nil {
			if err := add("pet_food_mask", *v, "client:CreatureFamily.PetFoodMask"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(talentType); v != nil {
			if err := add("pet_talent_type", *v, "client:CreatureFamily.PetTalentType"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(sl0); v != nil {
			if err := add("skill_line_0", *v, "client:CreatureFamily.SkillLine_0"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(icon); v != nil && *v != 0 {
			if err := add("icon_fdid", *v, "client:CreatureFamily.IconFileID"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(sl1); v != nil && *v != 0 {
			if err := add("skill_line_1", *v, "client:CreatureFamily.SkillLine_1"); err != nil {
				return nil, err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate CreatureFamily: %w", err)
	}
	return stmts, nil
}
