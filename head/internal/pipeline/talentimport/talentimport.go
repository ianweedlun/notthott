// Package talentimport synthesizes canonical talent_tab and talent entities and
// statements from the pinned client export (the modern Trait* tree tables, the
// 27 legacy TalentTab rows they map to, SpellName/Spell/SpellMisc and
// ChrClasses) read read-only.
//
// Provenance: the 467 Forever class talents live in the modern Trait* tables of
// the pinned 1.60.1.71619 export, not in the residual Classic-Era Talent/
// TalentTab tables (both hold the same 432 rows in every export; the raw
// DBCache carries Trait records and no Talent records). See provenance brief
// talent-provenance-2026-12-29.md §1/§3.1/§7 (verdict A: ALREADY HELD).
//
// Statement contract (downstream surfaces read these property names):
//   - talent_tab: one entity per legacy TalentTab.ID (27, stable deep-link IDs),
//     properties name/class_mask/order_index/spell_icon_id/background_file/
//     description/class_name. name now comes from SkillLine.DisplayName_lang
//     (OD-3 default A: the client tab label, e.g. "Shadow Magic" / "Elemental
//     Combat"); the other properties stay the legacy tab's own values because
//     the 1:1 display-group→TalentTab map is the identity for them.
//   - talent: one entity per TraitNode.ID (467), properties tab_id (mapped
//     legacy tab ID)/class_mask_resolved/tier/column_index/flags/class_id/
//     spell_ranks/spell_id/name/description/icon_fdid/prereq_talents.
//     required_spell_id/category_mask_0/1/overrides_spell_id are legacy
//     Talent-only columns with no Trait* counterpart, so they are not emitted
//     (missing, never invented).
package talentimport

import (
	"database/sql"
	"fmt"
	"math"
	"math/bits"
	"sort"
	"strconv"
	"strings"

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

// classTalentTrees are the 9 crusade class trees in build 1.60.1.71619
// (provenance brief §3.1: 1082 Shaman · 1089 Druid · 1091 Hunter · 1100
// Paladin · 1111 Rogue · 1112 Mage · 1114 Priest · 1116 Warlock · 1117
// Warrior). Every other TraitTree row is non-class — Legacy perks
// 1187–1189 (9 nodes each, currency 4225) and the leftover subset trees
// 1058 (9) / 1066 (1) / 1081 (16) / 1083 (36) — and must not leak into the
// talent kind: 556 TraitNode rows − 467 class rows = 89 excluded.
var classTalentTrees = []int64{1082, 1089, 1091, 1100, 1111, 1112, 1114, 1116, 1117}

// Options configures talent statement synthesis.
type Options struct {
	ClientDB    string
	TargetBuild string
}

// tabRow is one legacy TalentTab row (27 in build 1.60.1.71619: 9 classes x 3
// trees). The row keeps the client's own art/mask/order values; ClassID is the
// ChrClasses.ID the mask resolves to (0 when the mask does not resolve).
type tabRow struct {
	ID             int64
	Name           *string
	BackgroundFile *string
	Description    *string
	OrderIndex     *int64
	ClassMask      *int64
	SpellIconID    *int64
	ClassID        int64
}

// tabDisplay is one class talent tab as the client's modern tree tables carry
// it: a display group (TraitNodeGroupDisplayInfo) bound to a SkillLine label.
type tabDisplay struct {
	TreeID      int64
	GroupID     int64
	SkillLineID int64
	OrderIndex  int64
	Name        string // SkillLine.DisplayName_lang
	// TabID/ClassID/ClassMask are filled by buildTabMap from the 1:1 legacy
	// TalentTab row; 0 until then.
	TabID     int64
	ClassID   int64
	ClassMask int64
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

// loadClasses reads ChrClasses.ID -> Name_lang. The house mask rule is
// mask = 1 << (ChrClasses.ID - 1), so the ID set (1,2,3,4,5,7,8,9,11 in this
// build — 6/10 are unused placeholder rows) is data, not an assumption.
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

// classIDForMask resolves a single-bit TalentTab.ClassMask to its ChrClasses.ID
// via the house rule 1 << (ID-1). A zero-bit, multi-bit or unresolvable mask
// yields 0 so the caller reports an honest empty/unresolved value.
func classIDForMask(mask *int64, classes map[int64]string) int64 {
	if mask == nil || *mask <= 0 {
		return 0
	}
	m := uint64(*mask)
	if m&(m-1) != 0 {
		return 0
	}
	id := int64(bits.TrailingZeros64(m)) + 1
	if _, ok := classes[id]; !ok {
		return 0
	}
	return id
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

// loadTabs reads the 27 legacy TalentTab rows (still the tab identity, art and
// mask source for the Trait* trees) and resolves each row's class ID.
func loadTabs(db *sql.DB, classes map[int64]string) ([]tabRow, error) {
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
		t.ClassID = classIDForMask(t.ClassMask, classes)
		tabs = append(tabs, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate TalentTab: %w", err)
	}
	return tabs, nil
}

// treeArgs builds the []any binder list for the 9 class-tree placeholders.
func treeArgs(trees []int64) []any {
	args := make([]any, len(trees))
	for i, t := range trees {
		args[i] = t
	}
	return args
}

// classTreesArgs returns the bound parameters for classTalentTrees.
func classTreesArgs() []any {
	trees := make([]int64, len(classTalentTrees))
	for i, t := range classTalentTrees {
		trees[i] = t
	}
	return treeArgs(trees)
}

// loadDisplayTabs reads the 27 class talent tabs from the modern tree tables:
// TraitNodeGroupDisplayInfo (TraitNodeGroupID, SkillLineID, OrderIndex,
// TraitTreeID) joined to SkillLine for the client tab label. Non-class trees
// have no display groups, so this is exactly the 27 class tabs.
func loadDisplayTabs(db *sql.DB) ([]tabDisplay, error) {
	placeholders := strings.Repeat("?,", len(classTalentTrees))
	placeholders = strings.TrimSuffix(placeholders, ",")
	rows, err := db.Query(`SELECT g.TraitTreeID, g.TraitNodeGroupID, g.SkillLineID, g.OrderIndex, sl.DisplayName_lang
		FROM TraitNodeGroupDisplayInfo g
		JOIN SkillLine sl ON sl.ID = g.SkillLineID
		WHERE g.TraitTreeID IN (`+placeholders+`)
		ORDER BY g.TraitTreeID, g.OrderIndex`, classTreesArgs()...)
	if err != nil {
		return nil, fmt.Errorf("query TraitNodeGroupDisplayInfo: %w", err)
	}
	defer rows.Close()
	var displays []tabDisplay
	for rows.Next() {
		var d tabDisplay
		if err := rows.Scan(&d.TreeID, &d.GroupID, &d.SkillLineID, &d.OrderIndex, &d.Name); err != nil {
			return nil, fmt.Errorf("scan TraitNodeGroupDisplayInfo: %w", err)
		}
		displays = append(displays, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate TraitNodeGroupDisplayInfo: %w", err)
	}
	return displays, nil
}

// normalizeTabName applies the brief's two label equivalences so the client
// SkillLine label ("Elemental Combat" / "Shadow Magic") matches the legacy
// TalentTab label ("Elemental" / "Shadow").
func normalizeTabName(s string) string {
	switch s {
	case "Elemental Combat":
		return "Elemental"
	case "Shadow Magic":
		return "Shadow"
	}
	return s
}

func sameStringSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// buildTabMap maps every class display group to its 1:1 legacy TalentTab row.
// Matching is per class (each class contributes exactly 3 tabs and each class
// tree exactly 3 display groups) so the repeated "Holy"/"Restoration" labels
// cannot cross-map. The brief measured this 27/27; a mismatch is an error,
// never a silent fallback (a wrong tab id would re-point every deep link).
func buildTabMap(displays []tabDisplay, tabs []tabRow) (map[int64]tabDisplay, error) {
	tabsByClass := map[int64][]tabRow{}
	for _, t := range tabs {
		if t.ClassID == 0 {
			return nil, fmt.Errorf("talentimport: TalentTab %d has an unresolved class mask", t.ID)
		}
		tabsByClass[t.ClassID] = append(tabsByClass[t.ClassID], t)
	}
	displaysByTree := map[int64][]tabDisplay{}
	for _, d := range displays {
		displaysByTree[d.TreeID] = append(displaysByTree[d.TreeID], d)
	}
	mapped := make(map[int64]tabDisplay, len(displays))
	usedTabs := map[int64]bool{}
	for treeID, ds := range displaysByTree {
		if len(ds) != 3 {
			return nil, fmt.Errorf("talentimport: tree %d has %d display groups, want 3", treeID, len(ds))
		}
		treeNames := map[string]bool{}
		for _, d := range ds {
			treeNames[normalizeTabName(d.Name)] = true
		}
		matched := false
		for classID, classTabs := range tabsByClass {
			if len(classTabs) != 3 {
				return nil, fmt.Errorf("talentimport: class %d has %d TalentTab rows, want 3", classID, len(classTabs))
			}
			classNames := map[string]bool{}
			for _, t := range classTabs {
				if t.Name == nil {
					return nil, fmt.Errorf("talentimport: TalentTab %d has no name", t.ID)
				}
				classNames[normalizeTabName(*t.Name)] = true
			}
			if !sameStringSet(treeNames, classNames) {
				continue
			}
			for _, d := range ds {
				for _, t := range classTabs {
					if normalizeTabName(d.Name) != normalizeTabName(*t.Name) {
						continue
					}
					d.TabID = t.ID
					d.ClassID = classID
					if t.ClassMask != nil {
						d.ClassMask = *t.ClassMask
					}
					mapped[d.GroupID] = d
					usedTabs[t.ID] = true
				}
			}
			matched = true
			break
		}
		if !matched {
			return nil, fmt.Errorf("talentimport: tree %d names %v match no class's 3 tabs", treeID, sortedKeys(treeNames))
		}
	}
	if len(mapped) != 27 || len(usedTabs) != 27 {
		return nil, fmt.Errorf("talentimport: tab map covers %d displays / %d tabs, want 27/27", len(mapped), len(usedTabs))
	}
	return mapped, nil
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

// BuildTabStatements reads the 27 class tabs from the modern Trait* display
// groups (SkillLine label) and their 1:1 legacy TalentTab rows (art/mask/
// order), returning canonical statements for kind='talent_tab' (one entity per
// legacy TalentTab.ID, so /talents/{id} deep links and the 27 tab entities are
// unchanged).
//
// Statement rules (house empty-vs-missing convention):
//   - name = SkillLine.DisplayName_lang (client:SkillLine.DisplayName_lang);
//     the 1:1 map normalizes "Elemental Combat"→"Elemental" and
//     "Shadow Magic"→"Shadow" only for matching, the emitted label is the
//     client's (OD-3 default A).
//   - class_mask/order_index/spell_icon_id/background_file come from the mapped
//     legacy TalentTab (client:TalentTab.*), the identity row for that tab.
//   - description is emitted only where non-empty (all 27 are empty in this
//     build, so 0 description statements, same as before).
//   - class_name = ChrClasses.Name_lang resolved from ClassMask via
//     1 << (ChrClasses.ID - 1), emitted for every tab (27). An unresolved
//     mask yields the honest empty string "" sourced client:TalentTab.ClassMask.
func BuildTabStatements(opts Options) ([]oracle2.StatementInput, error) {
	clientPath, targetBuild := defaultOpts(opts)
	db, err := openClient(clientPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	classes, err := loadClasses(db)
	if err != nil {
		return nil, err
	}
	tabs, err := loadTabs(db, classes)
	if err != nil {
		return nil, err
	}
	tabByID := make(map[int64]tabRow, len(tabs))
	for _, t := range tabs {
		tabByID[t.ID] = t
	}
	displays, err := loadDisplayTabs(db)
	if err != nil {
		return nil, err
	}
	mapped, err := buildTabMap(displays, tabs)
	if err != nil {
		return nil, err
	}

	var stmts []oracle2.StatementInput
	for _, d := range displays {
		d = mapped[d.GroupID]
		t, ok := tabByID[d.TabID]
		if !ok {
			return nil, fmt.Errorf("talentimport: display group %d mapped to missing TalentTab %d", d.GroupID, d.TabID)
		}
		add := func(prop string, val any, src string) error {
			return addStmt(&stmts, KindTalentTab, t.ID, prop, val, src, targetBuild)
		}
		if err := add("name", d.Name, "client:SkillLine.DisplayName_lang"); err != nil {
			return nil, err
		}
		if t.ClassMask != nil {
			if err := add("class_mask", *t.ClassMask, "client:TalentTab.ClassMask"); err != nil {
				return nil, err
			}
		}
		if t.OrderIndex != nil {
			if err := add("order_index", *t.OrderIndex, "client:TalentTab.OrderIndex"); err != nil {
				return nil, err
			}
		}
		if t.SpellIconID != nil {
			if err := add("spell_icon_id", *t.SpellIconID, "client:TalentTab.SpellIconID"); err != nil {
				return nil, err
			}
		}
		if t.BackgroundFile != nil {
			if err := add("background_file", *t.BackgroundFile, "client:TalentTab.BackgroundFile"); err != nil {
				return nil, err
			}
		}
		if t.Description != nil && *t.Description != "" {
			if err := add("description", *t.Description, "client:TalentTab.Description_lang"); err != nil {
				return nil, err
			}
		}
		className, resolved := resolveClassName(t.ClassMask, classes)
		classNameSource := "client:ChrClasses.Name_lang"
		if !resolved {
			classNameSource = "client:TalentTab.ClassMask"
		}
		if err := add("class_name", className, classNameSource); err != nil {
			return nil, err
		}
	}
	return stmts, nil
}

// talentCore is one class talent: the TraitNode row plus its entry/definition
// spell facts and the display group that puts it in a tab.
type talentCore struct {
	ID             int64
	TreeID         int64
	PosX           int64
	PosY           int64
	Flags          int64
	SpellID        int64
	Name           string
	HasName        bool
	Description    string
	HasDescription bool
	MaxRanks       int64
	GroupID        int64
	TabName        string
	TabOrder       int64
}

// loadTalentCores reads the 467 class-tree talents from the Trait* tables with
// the brief's §3.1 join (TraitNode → TraitNodeGroupXTraitNode →
// TraitNodeGroupDisplayInfo → SkillLine → TraitNodeXTraitNodeEntry →
// TraitNodeEntry → TraitDefinition → SpellName/Spell). Non-class trees are
// excluded by the TraitTreeID IN list, which also removes the 89 non-class
// nodes (Legacy perks 1187–1189 and leftovers 1058/1066/1081/1083).
//
// A node with two entries/display groups (or two different spell facts) is an
// error: the pinned build is 1:1, and silently picking one would drop a talent
// or invent a rank.
func loadTalentCores(db *sql.DB) (map[int64]*talentCore, error) {
	placeholders := strings.Repeat("?,", len(classTalentTrees))
	placeholders = strings.TrimSuffix(placeholders, ",")
	query := `SELECT n.ID, n.TraitTreeID, n.PosX, n.PosY, n.Flags,
		d.SpellID, COALESCE(NULLIF(d.OverrideName_lang, ''), sn.Name_lang) AS name,
		sp.Description_lang AS description,
		e.MaxRanks,
		g.TraitNodeGroupID, g.OrderIndex, sl.DisplayName_lang
		FROM TraitNode n
		JOIN TraitNodeGroupXTraitNode gn ON gn.TraitNodeID = n.ID
		JOIN TraitNodeGroupDisplayInfo g ON g.TraitNodeGroupID = gn.TraitNodeGroupID AND g.TraitTreeID = n.TraitTreeID
		JOIN SkillLine sl ON sl.ID = g.SkillLineID
		JOIN TraitNodeXTraitNodeEntry x ON x.TraitNodeID = n.ID
		JOIN TraitNodeEntry e ON e.ID = x.TraitNodeEntryID
		JOIN TraitDefinition d ON d.ID = e.TraitDefinitionID
		LEFT JOIN SpellName sn ON sn.ID = d.SpellID
		LEFT JOIN Spell sp ON sp.ID = d.SpellID
		WHERE n.TraitTreeID IN (` + placeholders + `)
		ORDER BY n.ID`
	rows, err := db.Query(query, classTreesArgs()...)
	if err != nil {
		return nil, fmt.Errorf("query Trait* class talents: %w", err)
	}
	defer rows.Close()
	cores := map[int64]*talentCore{}
	for rows.Next() {
		var c talentCore
		var name, description sql.NullString
		if err := rows.Scan(&c.ID, &c.TreeID, &c.PosX, &c.PosY, &c.Flags,
			&c.SpellID, &name, &description, &c.MaxRanks,
			&c.GroupID, &c.TabOrder, &c.TabName); err != nil {
			return nil, fmt.Errorf("scan Trait* class talent %d: %w", c.ID, err)
		}
		c.Name = name.String
		c.HasName = name.Valid
		c.Description = description.String
		c.HasDescription = description.Valid
		if existing, ok := cores[c.ID]; ok {
			if *existing != c {
				return nil, fmt.Errorf("talentimport: TraitNode %d has conflicting entries/display groups", c.ID)
			}
			continue
		}
		cores[c.ID] = &c
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate Trait* class talents: %w", err)
	}
	return cores, nil
}

// loadPrereqEdges returns the class-tree prerequisite edges as
// rightTalent → []leftTalent (TraitEdge.LeftTraitNodeID is the prerequisite,
// RightTraitNodeID the dependent). Every class-tree edge's endpoints are class
// talents in this build (verified: 74 edges, 73 distinct dependents); a
// dangling left would point at an entity the talent kind does not emit, so it
// is an error rather than a dangling prereq.
func loadPrereqEdges(db *sql.DB, cores map[int64]*talentCore) (map[int64][]int64, error) {
	placeholders := strings.Repeat("?,", len(classTalentTrees))
	placeholders = strings.TrimSuffix(placeholders, ",")
	rows, err := db.Query(`SELECT e.RightTraitNodeID, e.LeftTraitNodeID
		FROM TraitEdge e
		WHERE e.RightTraitNodeID IN (SELECT ID FROM TraitNode WHERE TraitTreeID IN (`+placeholders+`))
		ORDER BY e.RightTraitNodeID, e.LeftTraitNodeID`, classTreesArgs()...)
	if err != nil {
		return nil, fmt.Errorf("query TraitEdge: %w", err)
	}
	defer rows.Close()
	out := map[int64][]int64{}
	for rows.Next() {
		var right, left int64
		if err := rows.Scan(&right, &left); err != nil {
			return nil, fmt.Errorf("scan TraitEdge: %w", err)
		}
		if _, ok := cores[right]; !ok {
			return nil, fmt.Errorf("talentimport: TraitEdge right node %d is not a class talent", right)
		}
		if _, ok := cores[left]; !ok {
			return nil, fmt.Errorf("talentimport: TraitEdge left node %d (prereq of %d) is not a class talent", left, right)
		}
		out[right] = append(out[right], left)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate TraitEdge: %w", err)
	}
	for right := range out {
		sort.Slice(out[right], func(i, j int) bool { return out[right][i] < out[right][j] })
	}
	return out, nil
}

// tierFromPosY mirrors the client's talent grid: tier 1 sits at PosY 2130 and
// each tier is 600 units apart, so tier = round((PosY-2100)/600)+1 (1..7).
// The priest node 105846 ("Improved Power Word: Shield", PosY 3330 → tier 3)
// is the brief's flagged gate quirk: its gate-group membership starts at
// SpentAmountRequired=10 (the tier-3 gate) while the brief expected 15. The
// derivation trusts PosY per OD-6 default A (tier 3) and does not reinterpret
// client data; the 10-vs-15 difference does not change this node's tier.
func tierFromPosY(posY int64) int64 {
	return int64(math.Round((float64(posY)-2100)/600)) + 1
}

// BuildStatements reads the 467 class talents from the modern Trait* tables
// (the legacy Talent/TalentTab rows are residual Classic-Era data and are not
// read for this kind) and returns canonical statements for kind='talent'
// (one entity per TraitNode.ID).
//
// Rules:
//   - tab_id = the 1:1-mapped legacy TalentTab.ID (27 stable deep-link IDs);
//     class_mask_resolved = that tab's ClassMask; class_id = the real
//     ChrClasses.ID (1/2/3/4/5/7/8/9/11 in this build — the legacy Talent.ClassID
//     is 0 on every row and is not used);
//   - tier = round((PosY-2100)/600)+1; column_index = the node's PosX rank among
//     its tab's distinct PosX values (0..3);
//   - flags = TraitNode.Flags (0 or 0x8 TEST_GRID_POSITIONED — a grid-placement
//     artifact, not an exclusion criterion);
//   - spell_ranks = [SpellID] × MaxRanks (OD-4 default A: one spell per talent
//     plus MaxRanks, so len(spell_ranks) stays the surface's MaxRank);
//   - spell_id = TraitDefinition.SpellID (the talent spell; the triggered aura
//     such as Missile Barrage 400589 is a different spell row and not used);
//   - name = TraitDefinition.OverrideName_lang when non-empty, else
//     SpellName.Name_lang (467/467 resolve; the single non-empty override in
//     the whole TraitDefinition table is node 104785 in non-class tree 1083,
//     which this filter excludes);
//   - description = Spell.Description_lang (467/467 non-empty; raw, tokenized —
//     the same source the spell pages use as property 'description');
//   - icon_fdid = SpellMisc.SpellIconFileDataID of the talent spell
//     (467/467; first non-zero icon per SpellID in SpellMisc.ID order);
//   - prereq_talents = [{"talent_id": LeftTraitNodeID, "rank": 1}] for every
//     TraitEdge whose Right is this node (74 class-tree edges, 73 distinct
//     dependents). The client stores no per-edge rank and no edge-kind: 71 rows
//     are Type 2, 2 are Type 3 and 1 is Type 0, and 104961↔104964 is a
//     reciprocal pair — the edges are emitted as the client's table states them
//     (OD-4 default A, rank 1), not "fixed".
//   - required_spell_id/category_mask_0/1/overrides_spell_id are not emitted:
//     they are legacy Talent-only columns with no Trait* counterpart (missing,
//     never invented).
func BuildStatements(opts Options) ([]oracle2.StatementInput, error) {
	clientPath, targetBuild := defaultOpts(opts)
	db, err := openClient(clientPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	classes, err := loadClasses(db)
	if err != nil {
		return nil, err
	}
	tabs, err := loadTabs(db, classes)
	if err != nil {
		return nil, err
	}
	tabByID := make(map[int64]tabRow, len(tabs))
	for _, t := range tabs {
		tabByID[t.ID] = t
	}
	displays, err := loadDisplayTabs(db)
	if err != nil {
		return nil, err
	}
	mapped, err := buildTabMap(displays, tabs)
	if err != nil {
		return nil, err
	}
	cores, err := loadTalentCores(db)
	if err != nil {
		return nil, err
	}
	// The pinned 1.60.1.71619 export yields exactly 467; the importer itself
	// stays data-driven (a different pinned build yields its own count) and the
	// pinned-export test asserts the 467 gate.
	prereqs, err := loadPrereqEdges(db, cores)
	if err != nil {
		return nil, err
	}
	icons, err := loadSpellIcons(db)
	if err != nil {
		return nil, err
	}

	// Per-tab PosX groups for column_index (0-based rank among distinct PosX).
	tabPosX := map[int64]map[int64][]int64{} // tabID → posX → member node IDs
	for _, c := range cores {
		d, ok := mapped[c.GroupID]
		if !ok {
			return nil, fmt.Errorf("talentimport: talent %d (group %d) has no display tab", c.ID, c.GroupID)
		}
		if tabPosX[d.TabID] == nil {
			tabPosX[d.TabID] = map[int64][]int64{}
		}
		tabPosX[d.TabID][c.PosX] = append(tabPosX[d.TabID][c.PosX], c.ID)
	}
	colOf := map[int64]int64{} // talentID → column
	for _, posX := range tabPosX {
		xs := make([]int64, 0, len(posX))
		for x := range posX {
			xs = append(xs, x)
		}
		sort.Slice(xs, func(i, j int) bool { return xs[i] < xs[j] })
		for i, x := range xs {
			for _, id := range posX[x] {
				colOf[id] = int64(i)
			}
		}
	}

	ids := make([]int64, 0, len(cores))
	for id := range cores {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	var stmts []oracle2.StatementInput
	for _, id := range ids {
		c := cores[id]
		d, ok := mapped[c.GroupID]
		if !ok {
			return nil, fmt.Errorf("talentimport: talent %d (group %d) has no display tab", c.ID, c.GroupID)
		}
		tab, ok := tabByID[d.TabID]
		if !ok {
			return nil, fmt.Errorf("talentimport: talent %d maps to missing TalentTab %d", c.ID, d.TabID)
		}
		add := func(prop string, val any, src string) error {
			return addStmt(&stmts, KindTalent, id, prop, val, src, targetBuild)
		}
		if err := add("tab_id", tab.ID, "client:TalentTab.ID via TraitNodeGroupDisplayInfo 1:1 map"); err != nil {
			return nil, err
		}
		if err := add("class_mask_resolved", tab.ClassMask, "client:TalentTab.ClassMask"); err != nil {
			return nil, err
		}
		if err := add("tier", tierFromPosY(c.PosY), "client:TraitNode.PosY"); err != nil {
			return nil, err
		}
		if err := add("column_index", colOf[id], "client:TraitNode.PosX (per-tab rank)"); err != nil {
			return nil, err
		}
		if err := add("flags", c.Flags, "client:TraitNode.Flags"); err != nil {
			return nil, err
		}
		if err := add("class_id", tab.ClassID, "client:ChrClasses.ID via TalentTab.ClassMask"); err != nil {
			return nil, err
		}
		ranks := make([]int64, c.MaxRanks)
		for i := range ranks {
			ranks[i] = c.SpellID
		}
		if err := add("spell_ranks", ranks, "client:TraitNodeEntry.MaxRanks x TraitDefinition.SpellID"); err != nil {
			return nil, err
		}
		if err := add("spell_id", c.SpellID, "client:TraitDefinition.SpellID"); err != nil {
			return nil, err
		}
		if err := add("name", c.Name, "client:SpellName.Name_lang (TraitDefinition.OverrideName_lang override)"); err != nil {
			return nil, err
		}
		if c.HasDescription {
			if err := add("description", c.Description, "client:Spell.Description_lang"); err != nil {
				return nil, err
			}
		}
		if icon, ok := icons[c.SpellID]; ok {
			if err := add("icon_fdid", icon, "client:SpellMisc.SpellIconFileDataID"); err != nil {
				return nil, err
			}
		}
		if lefts, ok := prereqs[id]; ok {
			ps := make([]prereq, 0, len(lefts))
			for _, l := range lefts {
				ps = append(ps, prereq{TalentID: l, Rank: 1})
			}
			if err := add("prereq_talents", ps, "client:TraitEdge (Left=prereq, Right=dependent; no per-edge rank)"); err != nil {
				return nil, err
			}
		}
	}
	return stmts, nil
}
