package records

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5"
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

// SpellClientExtraFromRows assembles a SpellClientExtra from already-fetched
// sidecar rows (nil pointers mean that table has no row for the spell). It is
// the pure mapping LookupSpellClientExtra ends with; exported so the
// hermetic records_test suite can pin the mapping without a database.
func SpellClientExtraFromRows(levels *SpellLevelInfo, class *SpellClassInfo) SpellClientExtra {
	return SpellClientExtra{Levels: levels, Class: class, Available: true}
}

type spellClientExtraCtxKey struct{}

// WithSpellClientExtraForTest injects pre-built client-extra values keyed by
// spell ID for hermetic tests (mirrors WithSpellRankFamilyForTest).
func WithSpellClientExtraForTest(ctx context.Context, byID map[string]SpellClientExtra) context.Context {
	return context.WithValue(ctx, spellClientExtraCtxKey{}, byID)
}

// LookupSpellClientExtra fetches the SpellLevels (preferring DifficultyID=0
// deterministically) and SpellClassOptions rows for one spell ID from the PG
// sidecar tables via the pool carried on ctx (platform middleware). No caches
// (D1). When ctx carries no pool it returns Available=false, as when the
// client DB could not be opened before.
func LookupSpellClientExtra(ctx context.Context, spellIDStr string) SpellClientExtra {
	var out SpellClientExtra
	if byID, ok := ctx.Value(spellClientExtraCtxKey{}).(map[string]SpellClientExtra); ok && byID != nil {
		return byID[strings.TrimSpace(spellIDStr)]
	}
	id, err := strconv.ParseInt(strings.TrimSpace(spellIDStr), 10, 64)
	if err != nil || id <= 0 {
		return out
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		return out
	}

	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := pool.Ping(qctx); err != nil {
		return out
	}
	out.Available = true

	var lvSpellLevel, lvBaseLevel, lvMaxLevel, lvDifficultyID int64
	err = pool.QueryRow(qctx, `
SELECT spell_level, base_level, max_level, difficulty_id
  FROM public.pg_spell_level
 WHERE origin_key = 'client-db2-spell-levels' AND spell_id = $1
 ORDER BY CASE WHEN difficulty_id = 0 THEN 0 ELSE 1 END, row_id
 LIMIT 1`, id).Scan(&lvSpellLevel, &lvBaseLevel, &lvMaxLevel, &lvDifficultyID)
	if err == nil {
		lv := SpellLevelInfo{
			SpellLevel:   int(lvSpellLevel),
			BaseLevel:    int(lvBaseLevel),
			MaxLevel:     int(lvMaxLevel),
			DifficultyID: int(lvDifficultyID),
		}
		out.Levels = &lv
	} else if !errors.Is(err, pgx.ErrNoRows) {
		out.Available = false
		return out
	}

	var cl SpellClassInfo
	var masks [4]int64
	err = pool.QueryRow(qctx, `
SELECT spell_class_set, mask_0, mask_1, mask_2, mask_3
  FROM public.pg_spell_class_options
 WHERE origin_key = 'client-db2-spell-class-options' AND spell_id = $1
 ORDER BY row_id
 LIMIT 1`, id).Scan(&cl.ClassSet, &masks[0], &masks[1], &masks[2], &masks[3])
	if err == nil {
		cl.Masks = masks
		out.Class = &cl
	} else if !errors.Is(err, pgx.ErrNoRows) {
		out.Available = false
		return out
	}
	return SpellClientExtraFromRows(out.Levels, out.Class)
}
