// Package itemset imports client ItemSet and ItemSetSpell tables (with member
// names from client ItemSparse / world layers and derived icon_id from Item)
// and synthesizes canonical Wikibase statements for the item_set entity kind.
package itemset

import (
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/pipeline/oracle"
	_ "modernc.org/sqlite"
)

const (
	DefaultClientDB = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"

	MembersSource = "derived: client:ItemSet.ItemID_* slots with member names from client:ItemSparse.Display_lang or world:items.name"
	BonusesSource = "derived: client:ItemSetSpell rows (threshold, SpellID) with spell names from client:SpellName.Name_lang"
	IconSource    = "derived: client:ItemSet.ItemID_* → client:Item.IconFileDataID"
)

func init() {
	oracle.RegisterKind("item_set", func(ctx *oracle.SynthContext) error {
		dbPath := os.Getenv("NOTTHOTT_CLIENT_DB")
		if dbPath == "" {
			dbPath = DefaultClientDB
		}
		worldNames := make(map[int64]string)
		if ctx != nil && ctx.Polestar != nil {
			for _, it := range ctx.Polestar.Items {
				if it.Name != nil && *it.Name != "" {
					worldNames[it.ID] = *it.Name
				}
			}
		}
		if ctx != nil && ctx.Questie != nil {
			for _, it := range ctx.Questie.Items {
				if it.Name != "" {
					worldNames[it.ID] = it.Name
				}
			}
		}
		data, err := Load(dbPath, worldNames)
		if err != nil {
			return err
		}
		return Synthesize(ctx, data)
	})
}

// Member represents a member item slot in an item set.
type Member struct {
	ID         int64   `json:"id"`
	Name       *string `json:"name"`
	NameSource *string `json:"name_source"`
}

// BonusSpell represents a spell granted at a set bonus threshold.
type BonusSpell struct {
	ID         int64   `json:"id"`
	Name       *string `json:"name"`
	NameSource *string `json:"name_source"`
}

// BonusGroup groups set-bonus spells by required piece threshold.
type BonusGroup struct {
	Threshold int64        `json:"threshold"`
	Spells    []BonusSpell `json:"spells"`
}

// ItemSetRow holds all fields for a single item_set entity.
type ItemSetRow struct {
	ID                int64
	Name              *string
	RequiredSkill     *int64
	RequiredSkillRank *int64
	Members           []Member
	Bonuses           []BonusGroup
	IconID            *int64
}

// Data holds all loaded item_set records.
type Data struct {
	Build string
	Rows  []ItemSetRow
}

func hasTable(db *sql.DB, name string) bool {
	var one int
	err := db.QueryRow(`SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&one)
	return err == nil && one == 1
}

// Load reads ItemSet, ItemSetSpell, SpellName, ItemSparse, and Item from a client SQLite export.
func Load(dbPath string, worldItemNames map[int64]string) (*Data, error) {
	if dbPath == "" {
		dbPath = DefaultClientDB
	}
	db, err := sql.Open("sqlite", dbPath+"?mode=ro")
	if err != nil {
		return nil, fmt.Errorf("open client db: %w", err)
	}
	defer db.Close()

	d := &Data{}
	var build sql.NullString
	if err := db.QueryRow(`SELECT value FROM _meta WHERE key = 'build_version'`).Scan(&build); err == nil && build.Valid {
		d.Build = build.String
	}

	if !hasTable(db, "ItemSet") {
		return d, nil
	}

	// Discover ItemID_N columns in numeric order
	colRows, err := db.Query(`PRAGMA table_info(ItemSet)`)
	if err != nil {
		return nil, fmt.Errorf("pragma ItemSet: %w", err)
	}
	var slotCols []string
	var hasName, hasReqSkill, hasReqRank bool
	for colRows.Next() {
		var cid int
		var name, typ string
		var notnull, pk int
		var dflt sql.NullString
		if err := colRows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			colRows.Close()
			return nil, err
		}
		switch name {
		case "Name_lang":
			hasName = true
		case "RequiredSkill":
			hasReqSkill = true
		case "RequiredSkillRank":
			hasReqRank = true
		default:
			if strings.HasPrefix(name, "ItemID_") {
				if _, err := strconv.Atoi(strings.TrimPrefix(name, "ItemID_")); err == nil {
					slotCols = append(slotCols, name)
				}
			}
		}
	}
	colRows.Close()
	sort.Slice(slotCols, func(i, j int) bool {
		ni, _ := strconv.Atoi(strings.TrimPrefix(slotCols[i], "ItemID_"))
		nj, _ := strconv.Atoi(strings.TrimPrefix(slotCols[j], "ItemID_"))
		return ni < nj
	})

	// Load ItemSparse names
	itemNames := make(map[int64]string)
	if hasTable(db, "ItemSparse") {
		rows, err := db.Query(`SELECT ID, Display_lang FROM ItemSparse WHERE Display_lang IS NOT NULL AND Display_lang <> ''`)
		if err != nil {
			return nil, fmt.Errorf("query ItemSparse: %w", err)
		}
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return nil, err
			}
			itemNames[id] = name
		}
		rows.Close()
	}

	// Load Item icons
	itemIcons := make(map[int64]int64)
	if hasTable(db, "Item") {
		rows, err := db.Query(`SELECT ID, IconFileDataID FROM Item WHERE IconFileDataID IS NOT NULL AND IconFileDataID > 0`)
		if err != nil {
			return nil, fmt.Errorf("query Item: %w", err)
		}
		for rows.Next() {
			var id, icon int64
			if err := rows.Scan(&id, &icon); err != nil {
				rows.Close()
				return nil, err
			}
			itemIcons[id] = icon
		}
		rows.Close()
	}

	// Load SpellName for bonus spells
	spellNames := make(map[int64]string)
	if hasTable(db, "SpellName") {
		rows, err := db.Query(`SELECT ID, Name_lang FROM SpellName WHERE Name_lang IS NOT NULL AND Name_lang <> ''`)
		if err != nil {
			return nil, fmt.Errorf("query SpellName: %w", err)
		}
		for rows.Next() {
			var id int64
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return nil, err
			}
			spellNames[id] = name
		}
		rows.Close()
	}

	// Load ItemSetSpell grouped by ItemSetID -> Threshold
	bonusesBySet := make(map[int64][]BonusGroup)
	if hasTable(db, "ItemSetSpell") {
		rows, err := db.Query(`SELECT ItemSetID, Threshold, SpellID FROM ItemSetSpell WHERE Threshold IS NOT NULL AND SpellID IS NOT NULL ORDER BY ItemSetID, Threshold, SpellID`)
		if err != nil {
			return nil, fmt.Errorf("query ItemSetSpell: %w", err)
		}
		grouped := make(map[int64]map[int64][]BonusSpell)
		for rows.Next() {
			var setID, thresh, spellID int64
			if err := rows.Scan(&setID, &thresh, &spellID); err != nil {
				rows.Close()
				return nil, err
			}
			var spName, spSrc *string
			if n, ok := spellNames[spellID]; ok {
				nc := n
				sc := "client:SpellName.Name_lang"
				spName = &nc
				spSrc = &sc
			}
			if grouped[setID] == nil {
				grouped[setID] = make(map[int64][]BonusSpell)
			}
			grouped[setID][thresh] = append(grouped[setID][thresh], BonusSpell{
				ID:         spellID,
				Name:       spName,
				NameSource: spSrc,
			})
		}
		rows.Close()
		for setID, byThresh := range grouped {
			thresholds := make([]int64, 0, len(byThresh))
			for t := range byThresh {
				thresholds = append(thresholds, t)
			}
			sort.Slice(thresholds, func(i, j int) bool { return thresholds[i] < thresholds[j] })
			groups := make([]BonusGroup, 0, len(thresholds))
			for _, t := range thresholds {
				groups = append(groups, BonusGroup{
					Threshold: t,
					Spells:    byThresh[t],
				})
			}
			bonusesBySet[setID] = groups
		}
	}

	// Query ItemSet
	cols := []string{"ID"}
	if hasName {
		cols = append(cols, "Name_lang")
	} else {
		cols = append(cols, "NULL AS Name_lang")
	}
	if hasReqSkill {
		cols = append(cols, "RequiredSkill")
	} else {
		cols = append(cols, "NULL AS RequiredSkill")
	}
	if hasReqRank {
		cols = append(cols, "RequiredSkillRank")
	} else {
		cols = append(cols, "NULL AS RequiredSkillRank")
	}
	cols = append(cols, slotCols...)

	q := fmt.Sprintf("SELECT %s FROM ItemSet ORDER BY ID", strings.Join(cols, ", "))
	rows, err := db.Query(q)
	if err != nil {
		return nil, fmt.Errorf("query ItemSet: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		var nameNull sql.NullString
		var reqSkillNull, reqRankNull sql.NullInt64
		slotPtrs := make([]sql.NullInt64, len(slotCols))
		scanArgs := make([]any, 4+len(slotCols))
		scanArgs[0] = &id
		scanArgs[1] = &nameNull
		scanArgs[2] = &reqSkillNull
		scanArgs[3] = &reqRankNull
		for i := range slotCols {
			scanArgs[4+i] = &slotPtrs[i]
		}
		if err := rows.Scan(scanArgs...); err != nil {
			return nil, fmt.Errorf("scan ItemSet: %w", err)
		}

		r := ItemSetRow{
			ID:      id,
			Bonuses: bonusesBySet[id],
		}
		if nameNull.Valid {
			s := nameNull.String
			r.Name = &s
		}
		if reqSkillNull.Valid {
			v := reqSkillNull.Int64
			r.RequiredSkill = &v
		}
		if reqRankNull.Valid {
			v := reqRankNull.Int64
			r.RequiredSkillRank = &v
		}

		for _, sp := range slotPtrs {
			if !sp.Valid || sp.Int64 == 0 {
				continue
			}
			mid := sp.Int64
			var mName, mSrc *string
			if n, ok := itemNames[mid]; ok {
				nc := n
				sc := "client:ItemSparse.Display_lang"
				mName = &nc
				mSrc = &sc
			} else if wn, ok := worldItemNames[mid]; ok && wn != "" {
				nc := wn
				sc := "world:items.name"
				mName = &nc
				mSrc = &sc
			}
			r.Members = append(r.Members, Member{
				ID:         mid,
				Name:       mName,
				NameSource: mSrc,
			})
			if r.IconID == nil {
				if ic, ok := itemIcons[mid]; ok && ic > 0 {
					icCopy := ic
					r.IconID = &icCopy
				}
			}
		}

		d.Rows = append(d.Rows, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate ItemSet: %w", err)
	}
	return d, nil
}

// Synthesize emits canonical statements for all loaded item sets into ctx.
func Synthesize(ctx *oracle.SynthContext, data *Data) error {
	for _, r := range data.Rows {
		if r.Name != nil {
			if err := ctx.AddBase("item_set", r.ID, "name", *r.Name, "client:ItemSet.Name_lang"); err != nil {
				return err
			}
		}
		if r.RequiredSkill != nil {
			if err := ctx.AddBase("item_set", r.ID, "required_skill", *r.RequiredSkill, "client:ItemSet.RequiredSkill"); err != nil {
				return err
			}
		}
		if r.RequiredSkillRank != nil {
			if err := ctx.AddBase("item_set", r.ID, "required_skill_rank", *r.RequiredSkillRank, "client:ItemSet.RequiredSkillRank"); err != nil {
				return err
			}
		}
		if len(r.Members) > 0 {
			if err := ctx.AddBase("item_set", r.ID, "members", r.Members, MembersSource); err != nil {
				return err
			}
		}
		if len(r.Bonuses) > 0 {
			if err := ctx.AddBase("item_set", r.ID, "bonuses", r.Bonuses, BonusesSource); err != nil {
				return err
			}
		}
		if r.IconID != nil && *r.IconID > 0 {
			if err := ctx.AddBase("item_set", r.ID, "icon_id", *r.IconID, IconSource); err != nil {
				return err
			}
		}
	}
	return nil
}
