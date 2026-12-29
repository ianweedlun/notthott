// Package spell imports client Spell, SpellName, SpellMisc, and SpellPower tables
// and synthesizes canonical Wikibase statements for the spell entity kind.
package spell

import (
	"database/sql"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/ianweedlun/notthott/head/internal/pipeline/oracle"
	_ "modernc.org/sqlite"
)

const DefaultClientDB = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"

func init() {
	oracle.RegisterKind("spell", func(ctx *oracle.SynthContext) error {
		dbPath := os.Getenv("NOTTHOTT_CLIENT_DB")
		if dbPath == "" {
			dbPath = DefaultClientDB
		}
		data, err := Load(dbPath)
		if err != nil {
			return err
		}
		return Synthesize(ctx, data)
	})
}

// SpellRow holds the pinned client fields for a single spell entity.
type SpellRow struct {
	ID              int64
	Name            *string
	Subtext         *string
	Description     *string
	AuraDescription *string
	PowerCost       *string
	IconID          *int64
	CastTimeMS      *int64
	RangeMinYards   *float64
	RangeMaxYards   *float64
	DurationMS      *int64
	CooldownMS      *int64
	GCDMS           *int64
}

// LearnedFromItem is one tier-0 client item→teach-spell edge derived by rule
// from ItemXItemEffect → ItemEffect with TriggerType=6 ("learn spell"). The
// item name is resolved from the item entity at render time; required level and
// icon come from the same pinned client export.
type LearnedFromItem struct {
	ItemID        int64 `json:"item_id"`
	RequiredLevel int64 `json:"required_level"`
	IconID        int64 `json:"icon_id,omitempty"`
	ItemEffectID  int64 `json:"item_effect_id"`
}

// itemEffectTriggerLearnSpell is the client ItemEffect.TriggerType value for an
// effect that teaches the item holder a spell (verified against the pinned
// 71619 export: all 3,335 TriggerType=6 rows teach their SpellID — e.g. item
// 3090 Tome of Frostbolt → 116, 986 → 205, 1554 → 837, 4151 → 7322; 94
// "Libram/Memory/Rune" learn-ability items carry no "Teaches" prose but still
// teach a spell, while 10 "Teaches you how to summon" companion items use
// TriggerType=0 OnUse and are not spell-teach rows).
const itemEffectTriggerLearnSpell = 6

// Data holds all loaded spell records from a client export SQLite.
type Data struct {
	Build string
	Rows  []SpellRow
	// LearnedFromItems maps learned spell ID -> sorted client item teach sources
	// (spell IDs outside the pinned spell universe are dropped).
	LearnedFromItems map[int64][]LearnedFromItem
}

type powerTypeInfo struct {
	Name string
	Mod  int64
}

var defaultPowerTypes = map[int64]powerTypeInfo{
	-2: {Name: "Health", Mod: 1},
	0:  {Name: "Mana", Mod: 1},
	1:  {Name: "Rage", Mod: 10},
	2:  {Name: "Focus", Mod: 1},
	3:  {Name: "Energy", Mod: 1},
	4:  {Name: "Combo Points", Mod: 1},
	27: {Name: "Happiness", Mod: 1000},
}

func titleWords(s string) string {
	s = strings.ReplaceAll(s, "_", " ")
	words := strings.Fields(s)
	for i, w := range words {
		runes := []rune(strings.ToLower(w))
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
		}
		words[i] = string(runes)
	}
	return strings.Join(words, " ")
}

func formatPowerNumber(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-9 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

func hasTable(db *sql.DB, name string) bool {
	var one int
	err := db.QueryRow(`SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = ?`, name).Scan(&one)
	return err == nil && one == 1
}

func loadPowerTypes(db *sql.DB) map[int64]powerTypeInfo {
	info := make(map[int64]powerTypeInfo, len(defaultPowerTypes))
	for k, v := range defaultPowerTypes {
		info[k] = v
	}
	if !hasTable(db, "PowerType") {
		return info
	}
	rows, err := db.Query(`SELECT PowerTypeEnum, NameGlobalStringTag, DisplayModifier FROM PowerType`)
	if err != nil {
		return info
	}
	defer rows.Close()
	for rows.Next() {
		var enumVal sql.NullInt64
		var tag sql.NullString
		var mod sql.NullInt64
		if err := rows.Scan(&enumVal, &tag, &mod); err != nil || !enumVal.Valid {
			continue
		}
		name := fmt.Sprintf("Power %d", enumVal.Int64)
		if existing, ok := info[enumVal.Int64]; ok {
			name = existing.Name
		}
		if tag.Valid && tag.String != "" {
			name = titleWords(tag.String)
		}
		modifier := int64(1)
		if mod.Valid && mod.Int64 > 0 {
			modifier = mod.Int64
		}
		info[enumVal.Int64] = powerTypeInfo{Name: name, Mod: modifier}
	}
	return info
}

func loadPowerCosts(db *sql.DB, ptInfo map[int64]powerTypeInfo) (map[int64]string, error) {
	out := make(map[int64]string)
	if !hasTable(db, "SpellPower") {
		return out, nil
	}
	rows, err := db.Query(`
SELECT SpellID, PowerType, ManaCost, ManaPerSecond, PowerCostPct, PowerPctPerSecond
  FROM SpellPower
 ORDER BY SpellID, OrderIndex, ID`)
	if err != nil {
		return nil, fmt.Errorf("query SpellPower: %w", err)
	}
	defer rows.Close()

	partsBySpell := make(map[int64][]string)
	for rows.Next() {
		var spellID int64
		var ptNull, manaNull, mpsNull sql.NullInt64
		var pctNull, pctSecNull sql.NullFloat64
		if err := rows.Scan(&spellID, &ptNull, &manaNull, &mpsNull, &pctNull, &pctSecNull); err != nil {
			return nil, fmt.Errorf("scan SpellPower: %w", err)
		}
		var pt int64
		if ptNull.Valid {
			pt = ptNull.Int64
		}
		info, ok := ptInfo[pt]
		if !ok {
			info = powerTypeInfo{Name: fmt.Sprintf("Power %d", pt), Mod: 1}
		}
		manaCost := manaNull.Int64
		manaPerSec := mpsNull.Int64
		pct := pctNull.Float64
		pctPerSec := pctSecNull.Float64

		var rowParts []string
		if manaCost > 0 {
			val := float64(manaCost) / float64(info.Mod)
			unit := info.Name
			if info.Name == "Combo Points" && val == 1 {
				unit = "Combo Point"
			}
			rowParts = append(rowParts, fmt.Sprintf("%s %s", formatPowerNumber(val), unit))
		}
		if pct > 0 {
			rowParts = append(rowParts, fmt.Sprintf("%s%% %s", formatPowerNumber(pct), info.Name))
		}
		if manaPerSec > 0 {
			mps := float64(manaPerSec) / float64(info.Mod)
			rowParts = append(rowParts, fmt.Sprintf("%s %s/sec", formatPowerNumber(mps), info.Name))
		}
		if pctPerSec > 0 {
			rowParts = append(rowParts, fmt.Sprintf("%s%% %s/sec", formatPowerNumber(pctPerSec), info.Name))
		}
		partsBySpell[spellID] = append(partsBySpell[spellID], rowParts...)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate SpellPower: %w", err)
	}
	for sid, parts := range partsBySpell {
		if len(parts) > 0 {
			out[sid] = strings.Join(parts, ", ")
		}
	}
	return out, nil
}

// Load reads Spell, SpellName, SpellMisc, SpellPower, and PowerType from a client SQLite export.
func Load(dbPath string) (*Data, error) {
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

	byID := make(map[int64]*SpellRow)
	ensure := func(id int64) *SpellRow {
		if r, ok := byID[id]; ok {
			return r
		}
		r := &SpellRow{ID: id}
		byID[id] = r
		return r
	}

	if hasTable(db, "Spell") {
		rows, err := db.Query(`SELECT ID, NameSubtext_lang, Description_lang, AuraDescription_lang FROM Spell`)
		if err != nil {
			return nil, fmt.Errorf("query Spell: %w", err)
		}
		for rows.Next() {
			var id int64
			var sub, desc, aura sql.NullString
			if err := rows.Scan(&id, &sub, &desc, &aura); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan Spell: %w", err)
			}
			r := ensure(id)
			if sub.Valid {
				s := sub.String
				r.Subtext = &s
			}
			if desc.Valid {
				s := desc.String
				r.Description = &s
			}
			if aura.Valid {
				s := aura.String
				r.AuraDescription = &s
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("iterate Spell: %w", err)
		}
		rows.Close()
	}

	if hasTable(db, "SpellName") {
		rows, err := db.Query(`SELECT ID, Name_lang FROM SpellName`)
		if err != nil {
			return nil, fmt.Errorf("query SpellName: %w", err)
		}
		for rows.Next() {
			var id int64
			var name sql.NullString
			if err := rows.Scan(&id, &name); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan SpellName: %w", err)
			}
			r := ensure(id)
			if name.Valid {
				s := name.String
				r.Name = &s
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("iterate SpellName: %w", err)
		}
		rows.Close()
	}

	if hasTable(db, "SpellMisc") {
		rows, err := db.Query(`SELECT SpellID, MAX(SpellIconFileDataID) FROM SpellMisc WHERE SpellIconFileDataID IS NOT NULL GROUP BY SpellID`)
		if err != nil {
			return nil, fmt.Errorf("query SpellMisc: %w", err)
		}
		for rows.Next() {
			var spellID, iconID int64
			if err := rows.Scan(&spellID, &iconID); err != nil {
				rows.Close()
				return nil, fmt.Errorf("scan SpellMisc: %w", err)
			}
			if r, ok := byID[spellID]; ok {
				v := iconID
				r.IconID = &v
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("iterate SpellMisc: %w", err)
		}
		rows.Close()
	}

	ptInfo := loadPowerTypes(db)
	powerCosts, err := loadPowerCosts(db, ptInfo)
	if err != nil {
		return nil, err
	}
	for sid, cost := range powerCosts {
		if r, ok := byID[sid]; ok {
			c := cost
			r.PowerCost = &c
		}
	}

	baseFacts, err := loadBaseFacts(db)
	if err != nil {
		return nil, err
	}
	for sid, bf := range baseFacts {
		if r, ok := byID[sid]; ok {
			r.CastTimeMS = bf.castTimeMS
			r.RangeMinYards = bf.rangeMinYards
			r.RangeMaxYards = bf.rangeMaxYards
			r.DurationMS = bf.durationMS
			r.CooldownMS = bf.cooldownMS
			r.GCDMS = bf.gcdMS
		}
	}

	ids := make([]int64, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	d.Rows = make([]SpellRow, len(ids))
	for i, id := range ids {
		d.Rows[i] = *byID[id]
	}

	d.LearnedFromItems = loadLearnedFromItems(db, byID)
	return d, nil
}

// loadLearnedFromItems computes the full client item→teach-spell set by rule
// from ItemXItemEffect → ItemEffect (TriggerType=6, any LegacySlotIndex),
// joined to ItemSparse.RequiredLevel and Item.IconFileDataID. Only spells in
// the pinned spell universe (byID) are kept; every other spell ID has no spell
// entity to attach to. Items are sorted by item_id and deduped per spell.
func loadLearnedFromItems(db *sql.DB, spellIDs map[int64]*SpellRow) map[int64][]LearnedFromItem {
	out := map[int64][]LearnedFromItem{}
	if !hasTable(db, "ItemXItemEffect") || !hasTable(db, "ItemEffect") {
		return out
	}
	reqExpr := "0"
	joins := ""
	if hasTable(db, "ItemSparse") && hasColumn(db, "ItemSparse", "RequiredLevel") {
		reqExpr = "COALESCE(isp.RequiredLevel, 0)"
		joins += " LEFT JOIN ItemSparse isp ON isp.ID = ix.ItemID"
	}
	iconExpr := "0"
	if hasTable(db, "Item") && hasColumn(db, "Item", "IconFileDataID") {
		iconExpr = "COALESCE(it.IconFileDataID, 0)"
		joins += " LEFT JOIN Item it ON it.ID = ix.ItemID"
	}
	q := `SELECT ie.SpellID, ix.ItemID, ie.ID, ` + reqExpr + `, ` + iconExpr + `
		FROM ItemXItemEffect ix
		JOIN ItemEffect ie ON ie.ID = ix.ItemEffectID` + joins + `
		WHERE ie.TriggerType = ` + fmt.Sprintf("%d", itemEffectTriggerLearnSpell) + ` AND ie.SpellID > 0
		ORDER BY ie.SpellID, ix.ItemID, ie.ID`
	rows, err := db.Query(q)
	if err != nil {
		return out
	}
	defer rows.Close()
	seen := map[int64]map[int64]bool{}
	for rows.Next() {
		var spellID, itemID, effectID, req, icon int64
		if err := rows.Scan(&spellID, &itemID, &effectID, &req, &icon); err != nil {
			return out
		}
		if _, ok := spellIDs[spellID]; !ok {
			continue
		}
		if seen[spellID] == nil {
			seen[spellID] = map[int64]bool{}
		}
		if seen[spellID][itemID] {
			continue
		}
		seen[spellID][itemID] = true
		out[spellID] = append(out[spellID], LearnedFromItem{
			ItemID:        itemID,
			RequiredLevel: req,
			IconID:        icon,
			ItemEffectID:  effectID,
		})
	}
	if rows.Err() != nil {
		return map[int64][]LearnedFromItem{}
	}
	return out
}

// Synthesize emits canonical statements for all loaded spells into ctx.
func Synthesize(ctx *oracle.SynthContext, data *Data) error {
	for _, r := range data.Rows {
		if r.Name != nil {
			if err := ctx.AddBase("spell", r.ID, "name", *r.Name, "client:SpellName.Name_lang"); err != nil {
				return err
			}
		}
		if r.Subtext != nil {
			if err := ctx.AddBase("spell", r.ID, "subtext", *r.Subtext, "client:Spell.NameSubtext_lang"); err != nil {
				return err
			}
		}
		if r.Description != nil {
			if err := ctx.AddBase("spell", r.ID, "description", *r.Description, "client:Spell.Description_lang"); err != nil {
				return err
			}
		}
		if r.AuraDescription != nil {
			if err := ctx.AddBase("spell", r.ID, "aura_description", *r.AuraDescription, "client:Spell.AuraDescription_lang"); err != nil {
				return err
			}
		}
		if r.PowerCost != nil {
			if err := ctx.AddBase("spell", r.ID, "power_cost", *r.PowerCost, "client:SpellPower"); err != nil {
				return err
			}
		}
		if r.IconID != nil {
			if err := ctx.AddBase("spell", r.ID, "icon_id", *r.IconID, "client:SpellMisc.SpellIconFileDataID"); err != nil {
				return err
			}
		}
		if r.CastTimeMS != nil {
			if err := ctx.AddBase("spell", r.ID, "cast_time_ms", *r.CastTimeMS, "client:SpellCastTimes.Base"); err != nil {
				return err
			}
		}
		if r.RangeMinYards != nil {
			if err := ctx.AddBase("spell", r.ID, "range_min_yards", *r.RangeMinYards, "client:SpellRange.RangeMin_0"); err != nil {
				return err
			}
		}
		if r.RangeMaxYards != nil {
			if err := ctx.AddBase("spell", r.ID, "range_max_yards", *r.RangeMaxYards, "client:SpellRange.RangeMax_0"); err != nil {
				return err
			}
		}
		if r.DurationMS != nil {
			if err := ctx.AddBase("spell", r.ID, "duration_ms", *r.DurationMS, "client:SpellDuration.Duration"); err != nil {
				return err
			}
		}
		if r.CooldownMS != nil {
			if err := ctx.AddBase("spell", r.ID, "cooldown_ms", *r.CooldownMS, "client:SpellCooldowns.RecoveryTime"); err != nil {
				return err
			}
		}
		if r.GCDMS != nil {
			if err := ctx.AddBase("spell", r.ID, "gcd_ms", *r.GCDMS, "client:SpellCooldowns.StartRecoveryTime"); err != nil {
				return err
			}
		}
		if items := data.LearnedFromItems[r.ID]; len(items) > 0 {
			if err := ctx.AddBase("spell", r.ID, "learned_from_items", items, "client:ItemXItemEffect+ItemEffect.TriggerType=6"); err != nil {
				return err
			}
		}
	}
	return nil
}
