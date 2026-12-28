package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// SpellExtraClientBuild is the pinned client export build supplying SpellLevels
// and SpellClassOptions (same file and pin convention as standing_items.go).
const SpellExtraClientBuild = "1.60.1.71619"

// spellClassNames maps verified player-class SpellClassOptions.SpellClassSet
// values (3..11) to class labels. Cross-checked against SpellName examples:
// 3 Frostbolt/Fireball, 4 Heroic Strike/Battle Shout, 5 Shadow Bolt/Corruption,
// 6 Shadow Word: Pain/Lesser Heal, 7 Healing Touch/Wrath, 8 Backstab/Sinister
// Strike, 9 Aimed Shot/Serpent Sting, 10 Blessing of Might/Holy Light,
// 11 Lightning Bolt/Healing Wave. Sets 0, 1, 13 are NON-class generic sets.
var spellClassNames = map[int]string{
	3:  "Mage",
	4:  "Warrior",
	5:  "Warlock",
	6:  "Priest",
	7:  "Druid",
	8:  "Rogue",
	9:  "Hunter",
	10: "Paladin",
	11: "Shaman",
}

// SpellClassSetName returns the verified player class label for 3..11, or "".
func SpellClassSetName(classSet int) string {
	return spellClassNames[classSet]
}

// SpellClassSetDisplay returns the class name for 3..11 and neutral
// "Class set N" for non-class sets (never labels generic sets as a class).
func SpellClassSetDisplay(classSet int) string {
	if name, ok := spellClassNames[classSet]; ok {
		return name
	}
	return fmt.Sprintf("Class set %d", classSet)
}

// SpellClassSelectOptions returns the 9 verified classes in class_set order.
func SpellClassSelectOptions() []oracle2.SelectOption {
	out := make([]oracle2.SelectOption, 0, len(spellClassNames))
	for cs := 3; cs <= 11; cs++ {
		out = append(out, oracle2.SelectOption{Value: strconv.Itoa(cs), Label: spellClassNames[cs]})
	}
	return out
}

// ParseSpellClassSetParam parses one class_set or class parameter value.
// Numeric strings are accepted only for player class sets 3..11. When
// allowName is true (for the `class` alias), case-insensitive class names
// ("Mage", "mage", ...) are also accepted and normalized to the set string.
func ParseSpellClassSetParam(raw string, allowName bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	if v, err := strconv.Atoi(raw); err == nil {
		if v >= 3 && v <= 11 {
			return strconv.Itoa(v), nil
		}
		return "", fmt.Errorf("invalid spell class_set %q: must be a player class set 3..11", raw)
	}
	if allowName {
		lower := strings.ToLower(raw)
		for cs := 3; cs <= 11; cs++ {
			if strings.ToLower(spellClassNames[cs]) == lower {
				return strconv.Itoa(cs), nil
			}
		}
	}
	return "", fmt.Errorf("invalid spell class %q: must be a class name (Mage..Shaman) or class_set 3..11", raw)
}

// ParseSpellClassFilterValues combines optional `class_set` and `class` query
// parameters into the canonical class_set string ("" when neither supplied).
func ParseSpellClassFilterValues(q url.Values) (string, error) {
	cs, err := ParseSpellClassSetParam(q.Get("class_set"), false)
	if err != nil {
		return "", err
	}
	byName, err := ParseSpellClassSetParam(q.Get("class"), true)
	if err != nil {
		return "", err
	}
	if cs != "" && byName != "" && cs != byName {
		return "", fmt.Errorf("conflicting class_set %q and class %q", q.Get("class_set"), q.Get("class"))
	}
	if cs != "" {
		return cs, nil
	}
	return byName, nil
}

// SpellLevelInfo holds the chosen SpellLevels row columns for one spell.
type SpellLevelInfo struct {
	SpellLevel   int
	BaseLevel    int
	MaxLevel     int
	DifficultyID int
}

// SpellClassInfo holds the chosen SpellClassOptions row columns for one spell.
type SpellClassInfo struct {
	ClassSet int
	Masks    [4]int64
}

// SpellClientExtra is the read-only client SQLite spell detail lookup result.
// Nil Levels / Class pointers mean that table has NO row for the spell — callers
// omit fields/rows rather than fabricating 0. Available is false when the client
// DB itself could not be opened read-only (e.g. hermetic CI without client files).
type SpellClientExtra struct {
	Levels    *SpellLevelInfo
	Class     *SpellClassInfo
	Available bool
}

// LookupSpellClientExtra opens the pinned client SQLite export read-only once
// and fetches the SpellLevels (preferring DifficultyID=0 deterministically) and
// SpellClassOptions rows for one spell ID by primary index. No caches (D1).
func LookupSpellClientExtra(ctx context.Context, spellIDStr string) SpellClientExtra {
	var out SpellClientExtra
	id, err := strconv.ParseInt(strings.TrimSpace(spellIDStr), 10, 64)
	if err != nil || id <= 0 {
		return out
	}
	abs, err := filepath.Abs(oracle2.ClientSpellDBPath())
	if err != nil {
		return out
	}
	u := url.URL{Scheme: "file", Path: abs}
	db, err := sql.Open("sqlite", u.String()+"?mode=ro")
	if err != nil {
		return out
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := db.PingContext(qctx); err != nil {
		return out
	}
	out.Available = true

	var lv SpellLevelInfo
	err = db.QueryRowContext(qctx, `
SELECT SpellLevel, BaseLevel, MaxLevel, DifficultyID
  FROM SpellLevels
 WHERE SpellID = ?
 ORDER BY CASE WHEN DifficultyID = 0 THEN 0 ELSE 1 END, ID
 LIMIT 1`, id).Scan(&lv.SpellLevel, &lv.BaseLevel, &lv.MaxLevel, &lv.DifficultyID)
	if err == nil {
		out.Levels = &lv
	} else if !errors.Is(err, sql.ErrNoRows) {
		out.Available = false
		return out
	}

	var cl SpellClassInfo
	err = db.QueryRowContext(qctx, `
SELECT SpellClassSet, SpellClassMask_0, SpellClassMask_1, SpellClassMask_2, SpellClassMask_3
  FROM SpellClassOptions
 WHERE SpellID = ?
 ORDER BY ID
 LIMIT 1`, id).Scan(&cl.ClassSet, &cl.Masks[0], &cl.Masks[1], &cl.Masks[2], &cl.Masks[3])
	if err == nil {
		out.Class = &cl
	} else if !errors.Is(err, sql.ErrNoRows) {
		out.Available = false
		return out
	}
	return out
}
