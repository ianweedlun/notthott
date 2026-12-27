// Package talentimport synthesizes canonical talent_tab and talent entities and
// statements from the pinned client export (TalentTab, Talent, SpellName,
// ChrClasses, SpellMisc) read read-only.
package talentimport

import (
	"database/sql"
	"fmt"
	"math/bits"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	_ "modernc.org/sqlite"
)

const (
	DefaultClientDB = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	DefaultBuild    = "1.60.1.71619"
	LayerClient     = "client"
	KindTalentTab   = "talent_tab"
	KindTalent      = "talent"
	rankNormal      = "normal"
)

// Options configures talent statement synthesis.
type Options struct {
	ClientDB    string
	TargetBuild string
}

// tabRow is one TalentTab row (27 in build 1.60.1.71619: 9 classes x 3 trees).
type tabRow struct {
	ID             int64
	Name           *string
	BackgroundFile *string
	Description    *string
	OrderIndex     *int64
	ClassMask      *int64
	SpellIconID    *int64
}

// prereq is one prerequisite edge: the talent that must be learned and the
// rank it must be learned to (0 = learned at any rank, as authored by the
// client's PrereqRank_N = 0).
type prereq struct {
	TalentID int64 `json:"talent_id"`
	Rank     int64 `json:"rank"`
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

func loadTabs(db *sql.DB) ([]tabRow, error) {
	rows, err := db.Query(`SELECT ID, Name_lang, BackgroundFile, Description_lang, OrderIndex, ClassMask, SpellIconID FROM TalentTab ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query TalentTab: %w", err)
	}
	defer rows.Close()
	var tabs []tabRow
	for rows.Next() {
		var t tabRow
		var name, bg, desc sql.NullString
		var orderIdx, classMask, iconID sql.NullInt64
		if err := rows.Scan(&t.ID, &name, &bg, &desc, &orderIdx, &classMask, &iconID); err != nil {
			return nil, fmt.Errorf("scan TalentTab: %w", err)
		}
		t.Name = strPtr(name)
		t.BackgroundFile = strPtr(bg)
		t.Description = strPtr(desc)
		t.OrderIndex = intPtr(orderIdx)
		t.ClassMask = intPtr(classMask)
		t.SpellIconID = intPtr(iconID)
		tabs = append(tabs, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate TalentTab: %w", err)
	}
	return tabs, nil
}

func loadClasses(db *sql.DB) (map[int64]string, error) {
	rows, err := db.Query(`SELECT ID, Name_lang FROM ChrClasses ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query ChrClasses: %w", err)
	}
	defer rows.Close()
	classes := map[int64]string{}
	for rows.Next() {
		var id int64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan ChrClasses: %w", err)
		}
		if name.Valid {
			classes[id] = name.String
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ChrClasses: %w", err)
	}
	return classes, nil
}

// resolveClassName maps a TalentTab.ClassMask to its ChrClasses.Name_lang via
// the house mask rule mask = 1 << (ChrClasses.ID - 1). Only a mask with
// exactly one set bit that resolves to a named ChrClasses row yields a name;
// a zero-bit, multi-bit or unresolvable mask reports resolved=false so the
// caller emits an honest empty string.
func resolveClassName(mask *int64, classes map[int64]string) (string, bool) {
	if mask == nil || *mask <= 0 {
		return "", false
	}
	m := uint64(*mask)
	if m&(m-1) != 0 {
		return "", false
	}
	id := int64(bits.TrailingZeros64(m)) + 1
	name, ok := classes[id]
	if !ok {
		return "", false
	}
	return name, true
}

// loadSpellIcons maps SpellMisc.SpellID -> SpellMisc.SpellIconFileDataID for
// every non-zero icon in the pinned export. SpellMisc rows are keyed by their
// own ID and reference a spell through the SpellID column; where a spell has
// several SpellMisc rows (one per DifficultyID; 111 such spells in build
// 1.60.1.71619, none differing in icon), the first non-zero icon in
// SpellMisc.ID order wins.
func loadSpellIcons(db *sql.DB) (map[int64]int64, error) {
	rows, err := db.Query(`SELECT SpellID, SpellIconFileDataID FROM SpellMisc
		WHERE SpellIconFileDataID IS NOT NULL AND SpellIconFileDataID <> 0
		ORDER BY SpellID ASC, ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query SpellMisc: %w", err)
	}
	defer rows.Close()
	icons := map[int64]int64{}
	for rows.Next() {
		var spellID, icon sql.NullInt64
		if err := rows.Scan(&spellID, &icon); err != nil {
			return nil, fmt.Errorf("scan SpellMisc: %w", err)
		}
		if !spellID.Valid || spellID.Int64 == 0 || !icon.Valid {
			continue
		}
		if _, seen := icons[spellID.Int64]; !seen {
			icons[spellID.Int64] = icon.Int64
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate SpellMisc: %w", err)
	}
	return icons, nil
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

// BuildTabStatements reads TalentTab from the pinned client export and returns
// canonical statements for kind='talent_tab' (one entity per TalentTab.ID).
//
// Statement rules (house empty-vs-missing convention):
//   - NULL client value -> property absent (missing);
//   - present text (including empty string) -> value is the raw client text
//     (empty string = explicit no-text);
//   - description is emitted only where non-empty;
//   - class_name = ChrClasses.Name_lang resolved from ClassMask via
//     1 << (ChrClasses.ID - 1), emitted for every tab (27). A mask that does
//     not have exactly one set bit or does not resolve yields the honest
//     empty string "" (source client:TalentTab.ClassMask); a resolved name is
//     sourced client:ChrClasses.Name_lang.
func BuildTabStatements(opts Options) ([]oracle2.StatementInput, error) {
	clientPath, targetBuild := defaultOpts(opts)
	db, err := openClient(clientPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	tabs, err := loadTabs(db)
	if err != nil {
		return nil, err
	}
	classes, err := loadClasses(db)
	if err != nil {
		return nil, err
	}

	var stmts []oracle2.StatementInput
	for _, t := range tabs {
		if t.Name != nil {
			if err := addStmt(&stmts, KindTalentTab, t.ID, "name", *t.Name, "client:TalentTab.Name_lang", targetBuild); err != nil {
				return nil, err
			}
		}
		if t.ClassMask != nil {
			if err := addStmt(&stmts, KindTalentTab, t.ID, "class_mask", *t.ClassMask, "client:TalentTab.ClassMask", targetBuild); err != nil {
				return nil, err
			}
		}
		if t.OrderIndex != nil {
			if err := addStmt(&stmts, KindTalentTab, t.ID, "order_index", *t.OrderIndex, "client:TalentTab.OrderIndex", targetBuild); err != nil {
				return nil, err
			}
		}
		if t.SpellIconID != nil {
			if err := addStmt(&stmts, KindTalentTab, t.ID, "spell_icon_id", *t.SpellIconID, "client:TalentTab.SpellIconID", targetBuild); err != nil {
				return nil, err
			}
		}
		if t.BackgroundFile != nil {
			if err := addStmt(&stmts, KindTalentTab, t.ID, "background_file", *t.BackgroundFile, "client:TalentTab.BackgroundFile", targetBuild); err != nil {
				return nil, err
			}
		}
		if t.Description != nil && *t.Description != "" {
			if err := addStmt(&stmts, KindTalentTab, t.ID, "description", *t.Description, "client:TalentTab.Description_lang", targetBuild); err != nil {
				return nil, err
			}
		}
		className, resolved := resolveClassName(t.ClassMask, classes)
		classNameSource := "client:ChrClasses.Name_lang"
		if !resolved {
			classNameSource = "client:TalentTab.ClassMask"
		}
		if err := addStmt(&stmts, KindTalentTab, t.ID, "class_name", className, classNameSource, targetBuild); err != nil {
			return nil, err
		}
	}
	return stmts, nil
}

// BuildStatements reads Talent, TalentTab (class-mask resolution) and SpellName
// (display-name resolution) from the pinned client export and returns canonical
// statements for kind='talent' (one entity per Talent.ID).
//
// Rules:
//   - tier = Talent.TierID, column_index = Talent.ColumnIndex,
//     flags = Talent.Flags, tab_id = Talent.TabID,
//     class_id = Talent.ClassID (0 on every row in build 1.60.1.71619 — emitted
//     as authored, never resolved in place);
//   - class_mask_resolved = TalentTab.ClassMask of the talent's TabID (the client
//     resolves class membership through the tab mask + ChrClasses);
//   - spell_ranks = JSON array of the non-zero SpellRank_0..8 in rank order;
//   - spell_id = base rank spell = first non-zero SpellRank_N (SpellRank_0 in
//     every row of this build; the raw Talent.SpellID column is 0 on all 432
//     rows and is not a usable base-spell pin);
//   - name = SpellName.Name_lang of the base rank spell (first non-zero
//     SpellRank_N). Missing spell name -> explicit empty string "" (never
//     invented, never borrowed from a higher rank);
//   - description = raw Talent.Description_lang, same convention as name: NULL
//     -> property absent (missing), present text (including the empty string)
//     -> emitted raw ("" = explicit no-text). In build 1.60.1.71619 the column
//     is present but empty on all 432 rows, so every talent emits "";
//   - icon_fdid = SpellMisc.SpellIconFileDataID of the base rank spell, joined
//     through SpellMisc.SpellID = base rank spell (SpellMisc.ID is the
//     SpellMisc row id, NOT the spell id: joining on it yields icon 0 on every
//     talent). Emitted only where the base rank spell has a SpellMisc row with
//     a non-zero icon; otherwise property absent (missing), never borrowed
//     from a higher rank;
//   - prereq_talents = JSON array of {"talent_id","rank"} for each non-zero
//     PrereqTalent_N with its PrereqRank_N, in N=0..2 order; emitted only when
//     at least one PrereqTalent_N is non-zero (a PrereqRank_N without a
//     PrereqTalent_N is ignored);
//   - required_spell_id, category_mask_0/1, overrides_spell_id emitted only
//     where non-zero.
func BuildStatements(opts Options) ([]oracle2.StatementInput, error) {
	clientPath, targetBuild := defaultOpts(opts)
	db, err := openClient(clientPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	tabs, err := loadTabs(db)
	if err != nil {
		return nil, err
	}
	tabByID := make(map[int64]tabRow, len(tabs))
	for _, t := range tabs {
		tabByID[t.ID] = t
	}

	// Spell names for the base-rank spell lookup.
	names := make(map[int64]string)
	nameRows, err := db.Query(`SELECT ID, Name_lang FROM SpellName`)
	if err != nil {
		return nil, fmt.Errorf("query SpellName: %w", err)
	}
	for nameRows.Next() {
		var id int64
		var name sql.NullString
		if err := nameRows.Scan(&id, &name); err != nil {
			nameRows.Close()
			return nil, fmt.Errorf("scan SpellName: %w", err)
		}
		if name.Valid {
			names[id] = name.String
		}
	}
	if err := nameRows.Err(); err != nil {
		nameRows.Close()
		return nil, fmt.Errorf("iterate SpellName: %w", err)
	}
	nameRows.Close()

	icons, err := loadSpellIcons(db)
	if err != nil {
		return nil, err
	}

	rows, err := db.Query(`SELECT ID, Description_lang, TierID, Flags, ColumnIndex, TabID, ClassID, OverridesSpellID, RequiredSpellID,
		CategoryMask_0, CategoryMask_1,
		SpellRank_0, SpellRank_1, SpellRank_2, SpellRank_3, SpellRank_4, SpellRank_5, SpellRank_6, SpellRank_7, SpellRank_8,
		PrereqTalent_0, PrereqTalent_1, PrereqTalent_2, PrereqRank_0, PrereqRank_1, PrereqRank_2
		FROM Talent ORDER BY ID ASC`)
	if err != nil {
		return nil, fmt.Errorf("query Talent: %w", err)
	}
	defer rows.Close()

	var stmts []oracle2.StatementInput
	for rows.Next() {
		var (
			id                                                  int64
			desc                                                sql.NullString
			tier, flags, colIdx, tabID, classID, overrides, req sql.NullInt64
			cat0, cat1                                          sql.NullInt64
			sr                                                  [9]sql.NullInt64
			pt, pr                                              [3]sql.NullInt64
		)
		if err := rows.Scan(&id, &desc, &tier, &flags, &colIdx, &tabID, &classID, &overrides, &req,
			&cat0, &cat1,
			&sr[0], &sr[1], &sr[2], &sr[3], &sr[4], &sr[5], &sr[6], &sr[7], &sr[8],
			&pt[0], &pt[1], &pt[2], &pr[0], &pr[1], &pr[2]); err != nil {
			return nil, fmt.Errorf("scan Talent: %w", err)
		}

		add := func(prop string, val any, src string) error {
			return addStmt(&stmts, KindTalent, id, prop, val, src, targetBuild)
		}

		if v := intPtr(tabID); v != nil {
			if err := add("tab_id", *v, "client:Talent.TabID"); err != nil {
				return nil, err
			}
			if tab, ok := tabByID[*v]; ok && tab.ClassMask != nil {
				if err := add("class_mask_resolved", *tab.ClassMask, "client:TalentTab.ClassMask"); err != nil {
					return nil, err
				}
			}
		}
		if v := intPtr(tier); v != nil {
			if err := add("tier", *v, "client:Talent.TierID"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(colIdx); v != nil {
			if err := add("column_index", *v, "client:Talent.ColumnIndex"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(flags); v != nil {
			if err := add("flags", *v, "client:Talent.Flags"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(classID); v != nil {
			if err := add("class_id", *v, "client:Talent.ClassID"); err != nil {
				return nil, err
			}
		}

		var ranks []int64
		var baseSID int64
		for _, r := range sr {
			if r.Valid && r.Int64 != 0 {
				ranks = append(ranks, r.Int64)
				if baseSID == 0 {
					baseSID = r.Int64
				}
			}
		}
		if len(ranks) > 0 {
			if err := add("spell_ranks", ranks, "client:Talent.SpellRank_0..8"); err != nil {
				return nil, err
			}
			if err := add("spell_id", baseSID, "client:Talent.SpellRank_0"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(req); v != nil && *v != 0 {
			if err := add("required_spell_id", *v, "client:Talent.RequiredSpellID"); err != nil {
				return nil, err
			}
		}
		var prereqs []prereq
		for i := 0; i < 3; i++ {
			if pt[i].Valid && pt[i].Int64 != 0 {
				var rk int64
				if pr[i].Valid {
					rk = pr[i].Int64
				}
				prereqs = append(prereqs, prereq{TalentID: pt[i].Int64, Rank: rk})
			}
		}
		if len(prereqs) > 0 {
			if err := add("prereq_talents", prereqs, "client:Talent.PrereqTalent_0..2+PrereqRank_0..2"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(cat0); v != nil && *v != 0 {
			if err := add("category_mask_0", *v, "client:Talent.CategoryMask_0"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(cat1); v != nil && *v != 0 {
			if err := add("category_mask_1", *v, "client:Talent.CategoryMask_1"); err != nil {
				return nil, err
			}
		}
		if v := intPtr(overrides); v != nil && *v != 0 {
			if err := add("overrides_spell_id", *v, "client:Talent.OverridesSpellID"); err != nil {
				return nil, err
			}
		}

		// Display name: SpellName of the base rank spell; honest empty string
		// when the spell has no name row (preserved, never invented).
		name := ""
		if baseSID != 0 {
			name = names[baseSID]
		}
		if err := add("name", name, "client:SpellName.Name_lang"); err != nil {
			return nil, err
		}

		// Description: raw Talent.Description_lang. NULL column value leaves
		// the property absent (missing); a present value (including the empty
		// string) is emitted raw, mirroring the talent name convention.
		if d := strPtr(desc); d != nil {
			if err := add("description", *d, "client:Talent.Description_lang"); err != nil {
				return nil, err
			}
		}

		// Icon FDID of the base rank spell. SpellMisc links to the spell via
		// SpellMisc.SpellID; absent (missing) when the base rank spell has no
		// SpellMisc row with a non-zero icon — never borrowed from a higher
		// rank.
		if baseSID != 0 {
			if icon, ok := icons[baseSID]; ok {
				if err := add("icon_fdid", icon, "client:SpellMisc.SpellIconFileDataID"); err != nil {
					return nil, err
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate Talent: %w", err)
	}
	return stmts, nil
}
