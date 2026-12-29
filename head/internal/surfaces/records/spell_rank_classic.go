package records

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"

	_ "modernc.org/sqlite"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// All-ranks vs Classic Era comparison table (blueprint audit S3 + S11).
//
// Membership rule (client data, no hardcoded rank list): a rank family is every
// LEVELLED spell (a SpellLevels row exists) in the pinned client export whose
// SpellName.Name_lang equals the requested spell's name AND whose
// Spell.NameSubtext_lang is exactly "Rank N" (1-based integer). The SpellLevels
// row requirement excludes NPC/trigger spells that share a class spell's name
// and "Rank N" subtext (measured on Classic Era 1.15.9.71313: Frostbolt also
// has level-less 478/494/838/1142/... rows that must not join the family).
// Frostbolt resolves 11 ranks (116, 205, 837, 7322, 8406, 8407, 8408, 10179,
// 10180, 10181, 25304) from 1.60.1.71619.
//
// Classic Era values come from the pinned Classic Era export
// (1.15.9.71313) matched by (name, rank number) — NEVER by assuming the Classic
// rank spell IDs equal the Forever IDs (the lookup is name+rank by rule).
//
// Value ranges:
//   - Forever: SpellEffect (DifficultyID=0, lowest EffectIndex with Effect=2
//     school damage) |EffectBasePointsF| and Variance, same verified formula as
//     the shipped $mN/$MN tokens: min=floor(|base|*(1-Var/2)),
//     max=floor(|base|*(1+Var/2)); Variance 0/NULL → min=max=floor(|base|).
//   - Classic Era: SpellEffect EffectBasePoints+1 .. EffectBasePoints+DieSides.
//   - Spell power coefficient: SpellEffect.EffectBonusCoefficient on the school
//     damage effect when > 0, else "—" (null in JSON) — never fabricated.
//
// Everything here is read-only against the pinned client SQLite exports and is
// cached once per (path pair) per process.
//
// Duplicate (name, rank) groups & determinism:
//
// The membership rule above is not unique per (name, rank): the pinned Forever
// export has 591 duplicate (name, rank) groups among leveled spells (e.g.
// Aimed Shot Rank 6 = 20904 / 27632 / 1236188; the Classic Era export has 559).
// Two hard requirements follow, and both are enforced here:
//
//  1. Own-row identity: a queried spell's own rank row is ALWAYS that spell's
//     own row (looked up by spell ID in byID), never a different spell that
//     happens to share its (name, rank). /spells/20904 must never display
//     1236188's damage.
//  2. Deterministic representative: when a rank needs one representative row
//     for the family summary/comparison (other ranks, or a Classic Era
//     counterpart), the winner is chosen by an explicit comparator
//     (spellRankRepresentativePreferred: positive SpellLevels.SpellLevel
//     first, then lowest Spell.ID ascending) over sorted IDs — never Go map
//     iteration order or slice-encounter order. Index construction is
//     order-independent (buildSpellRankIndex sorts its inputs), so any
//     permutation of the same rows produces identical output.

const (
	SpellRankForeverBuild = "1.60.1.71619"
	SpellRankClassicBuild = "1.15.9.71313"
	SpellRankClassicProd  = "wow_classic_era"

	// DefaultClassicSpellClientDB is the pinned Classic Era client export used
	// for comparison values; NOTTHOTT_CLASSIC_CLIENT_DB overrides it.
	DefaultClassicSpellClientDB = "/home/ian/notthott-data/classicera-1.15.9.71313.sqlite"

	SpellRankChangeDamageRange = "damage_range"
	SpellRankChangeCoefficient = "spell_power_coefficient"
	SpellRankChangeLevel       = "level"
)

// ClassicSpellDBPath resolves the pinned Classic Era client SQLite export path.
func ClassicSpellDBPath() string {
	if p := strings.TrimSpace(os.Getenv("NOTTHOTT_CLASSIC_CLIENT_DB")); p != "" {
		return p
	}
	return DefaultClassicSpellClientDB
}

// SpellRankValue is one side's displayed damage/value range.
type SpellRankValue struct {
	Min  float64 `json:"min"`
	Max  float64 `json:"max"`
	Text string  `json:"text"`
}

// SpellRankRow is one rank row of the All-ranks vs Classic table. It is shared
// by the HTML table and the /api/v1/spells/{id} JSON payload so page and API
// cannot disagree.
type SpellRankRow struct {
	Rank                   int             `json:"rank"`
	RankText               string          `json:"rank_text"`
	SpellID                int64           `json:"spell_id"`
	Href                   string          `json:"href"`
	Level                  int             `json:"level"`
	LevelText              string          `json:"level_text"`
	Forever                *SpellRankValue `json:"forever"`
	Classic                *SpellRankValue `json:"classic"`
	ClassicSpellID         int64           `json:"classic_spell_id,omitempty"`
	Coefficient            *float64        `json:"spell_power_coefficient"`
	CoefficientText        string          `json:"spell_power_coefficient_text"`
	ClassicCoefficient     *float64        `json:"classic_spell_power_coefficient"`
	ClassicCoefficientText string          `json:"classic_spell_power_coefficient_text"`
	Verdict                string          `json:"verdict"`   // changed | unchanged | not_compared
	Direction              string          `json:"direction"` // less | more | equal | not_compared
	ChangedFields          []string        `json:"changed_fields"`
	ChangedFieldsText      string          `json:"changed_fields_text"`
}

// SpellRankFamily is the complete "All ranks vs Classic" comparison for one
// spell: every rank row plus the derived per-rank verdict / Classic summary.
type SpellRankFamily struct {
	SpellID        int64          `json:"spell_id"`
	Name           string         `json:"name"`
	Total          int            `json:"total"`
	Compared       int            `json:"compared_ranks"`
	Changed        int            `json:"changed_ranks"`
	Less           int            `json:"less_ranks"`
	More           int            `json:"more_ranks"`
	Verdict        string         `json:"verdict"` // changed | unchanged | not_compared
	Summary        string         `json:"summary"`
	ChangedFields  []string       `json:"changed_fields"`
	ForeverBuild   string         `json:"forever_build"`
	ClassicBuild   string         `json:"classic_build"`
	ClassicProduct string         `json:"classic_product"`
	ClassicNote    string         `json:"note"`
	Rows           []SpellRankRow `json:"ranks"`
}

// SpellRankInput is one raw rank row loaded from a pinned client SQLite export
// (exported so hermetic tests can build families without the client files).
type SpellRankInput struct {
	SpellID     int64
	Name        string
	RankNum     int
	Level       int
	HasLevel    bool
	HasDamage   bool
	Base        float64 // Forever EffectBasePointsF or Classic EffectBasePoints
	Variance    float64
	HasVariance bool
	DieSides    int
	Coefficient float64
	HasCoef     bool
}

// spellRankRepresentativePreferred reports whether a is the preferred
// representative over b for a duplicate (SpellName, rank) group.
//
// Deterministic tie-break rule (documented, reads only row fields — never map
// iteration order, slice order, or any other nondeterministic input):
//  1. a row with a positive SpellLevels.SpellLevel (a levelled class rank)
//     beats a level-0 row (measured: First Aid Rank 1 = 746:0 / 7162:40,
//     Shadow Protection Rank 2 = 7241:0 / 10957:42 in 1.60.1.71619);
//  2. otherwise the lowest Spell.ID ascending wins (the original class-spell
//     row predates re-added/duplicate IDs in every measured group, e.g. Aimed
//     Shot Rank 6 = 20904:60 / 27632:60 / 1236188:0 → 20904).
func spellRankRepresentativePreferred(a, b SpellRankInput) bool {
	aPos := a.HasLevel && a.Level > 0
	bPos := b.HasLevel && b.Level > 0
	if aPos != bPos {
		return aPos
	}
	return a.SpellID < b.SpellID
}

func cmpSpellRankFloat(a, b float64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	case a == b:
		return 0
	case math.IsNaN(a) && !math.IsNaN(b):
		return -1
	case !math.IsNaN(a) && math.IsNaN(b):
		return 1
	default:
		return 0
	}
}

// spellRankInputLess is a total ordering over SpellRankInput fields so index
// construction is independent of input slice order (even for malformed
// duplicate spell IDs with differing payloads).
func spellRankInputLess(a, b SpellRankInput) bool {
	if a.SpellID != b.SpellID {
		return a.SpellID < b.SpellID
	}
	if a.Name != b.Name {
		return a.Name < b.Name
	}
	if a.RankNum != b.RankNum {
		return a.RankNum < b.RankNum
	}
	if a.HasLevel != b.HasLevel {
		return !a.HasLevel
	}
	if a.Level != b.Level {
		return a.Level < b.Level
	}
	if a.HasDamage != b.HasDamage {
		return !a.HasDamage
	}
	if c := cmpSpellRankFloat(a.Base, b.Base); c != 0 {
		return c < 0
	}
	if a.HasVariance != b.HasVariance {
		return !a.HasVariance
	}
	if c := cmpSpellRankFloat(a.Variance, b.Variance); c != 0 {
		return c < 0
	}
	if a.DieSides != b.DieSides {
		return a.DieSides < b.DieSides
	}
	if a.HasCoef != b.HasCoef {
		return !a.HasCoef
	}
	return cmpSpellRankFloat(a.Coefficient, b.Coefficient) < 0
}

// normalizeSpellRankRows collapses duplicate rank rows deterministically and
// returns them sorted by rank ascending. When ownSpellID > 0 and a row with that
// SpellID is present at a rank, it ALWAYS represents its own rank (own-row
// identity). Any other duplicate rank picks the deterministic comparator winner
// (spellRankRepresentativePreferred) rather than slice-encounter order.
func normalizeSpellRankRows(rows []SpellRankInput, ownSpellID int64) []SpellRankInput {
	byRank := make(map[int]SpellRankInput, len(rows))
	for _, r := range rows {
		if r.RankNum <= 0 {
			continue
		}
		cur, exists := byRank[r.RankNum]
		if !exists {
			byRank[r.RankNum] = r
			continue
		}
		if ownSpellID > 0 && r.SpellID == ownSpellID {
			byRank[r.RankNum] = r
			continue
		}
		if ownSpellID > 0 && cur.SpellID == ownSpellID {
			continue
		}
		if spellRankRepresentativePreferred(r, cur) {
			byRank[r.RankNum] = r
		}
	}
	ranks := make([]int, 0, len(byRank))
	for r := range byRank {
		ranks = append(ranks, r)
	}
	sort.Ints(ranks)
	out := make([]SpellRankInput, 0, len(ranks))
	for _, r := range ranks {
		out = append(out, byRank[r])
	}
	return out
}

// buildSpellRankIndex constructs a deterministic rank index from raw input
// rows. Input order is irrelevant: rows are sorted by a total field ordering
// (spellRankInputLess) and each duplicate (Name, rank) group picks its
// representative with spellRankRepresentativePreferred, so every permutation of
// the same input slice yields identical families/byID maps.
func buildSpellRankIndex(inputs []SpellRankInput) *spellRankIndex {
	idx := &spellRankIndex{
		families: map[string]map[int]SpellRankInput{},
		byID:     map[int64]SpellRankInput{},
	}
	sorted := make([]SpellRankInput, len(inputs))
	copy(sorted, inputs)
	sort.Slice(sorted, func(i, j int) bool { return spellRankInputLess(sorted[i], sorted[j]) })
	for _, in := range sorted {
		if in.SpellID <= 0 || in.RankNum <= 0 || strings.TrimSpace(in.Name) == "" {
			continue
		}
		idx.byID[in.SpellID] = in
		fam := idx.families[in.Name]
		if fam == nil {
			fam = map[int]SpellRankInput{}
			idx.families[in.Name] = fam
		}
		if cur, exists := fam[in.RankNum]; !exists || spellRankRepresentativePreferred(in, cur) {
			fam[in.RankNum] = in
		}
	}
	return idx
}

// buildSpellRankFamily assembles the comparison from raw Forever and Classic
// inputs. Both slices are normalized deterministically first (own-row identity
// for spellID on the Forever side; deterministic comparator for duplicate
// ranks on both sides), so the result never depends on slice order.
func buildSpellRankFamily(spellID int64, name string, forever, classic []SpellRankInput) *SpellRankFamily {
	forever = normalizeSpellRankRows(forever, spellID)
	if len(forever) < 2 {
		return nil
	}
	classic = normalizeSpellRankRows(classic, 0)
	classicByRank := make(map[int]SpellRankInput, len(classic))
	for _, c := range classic {
		classicByRank[c.RankNum] = c
	}
	fam := &SpellRankFamily{
		SpellID:        spellID,
		Name:           name,
		Total:          len(forever),
		ForeverBuild:   SpellRankForeverBuild,
		ClassicBuild:   SpellRankClassicBuild,
		ClassicProduct: SpellRankClassicProd,
		ClassicNote:    "Classic Era comparison data (wow_classic_era 1.15.9.71313) against Forever 1.60.1.71619; Classic Era values are not Forever values.",
	}
	changedFieldSet := map[string]bool{}
	for _, f := range forever {
		row := SpellRankRow{
			Rank:                   f.RankNum,
			RankText:               fmt.Sprintf("Rank %d", f.RankNum),
			SpellID:                f.SpellID,
			Href:                   "/spells/" + strconv.FormatInt(f.SpellID, 10),
			Level:                  f.Level,
			LevelText:              "—",
			Verdict:                "not_compared",
			Direction:              "not_compared",
			ChangedFields:          []string{},
			CoefficientText:        "—",
			ClassicCoefficientText: "—",
		}
		if f.HasLevel {
			row.LevelText = strconv.Itoa(f.Level)
		}
		if mn, mx, ok := foreverSpellRange(f); ok {
			row.Forever = &SpellRankValue{Min: mn, Max: mx, Text: spellRangeText(mn, mx)}
		}
		if f.HasCoef && f.Coefficient > 0 {
			v := roundRankCoefficient(f.Coefficient)
			row.Coefficient = &v
			row.CoefficientText = formatRankCoefficient(f.Coefficient)
		}
		c, hasClassic := classicByRank[f.RankNum]
		if !hasClassic {
			fam.Rows = append(fam.Rows, row)
			continue
		}
		fam.Compared++
		row.ClassicSpellID = c.SpellID
		if mn, mx, ok := classicSpellRange(c); ok {
			row.Classic = &SpellRankValue{Min: mn, Max: mx, Text: spellRangeText(mn, mx)}
		}
		if c.HasCoef && c.Coefficient > 0 {
			v := roundRankCoefficient(c.Coefficient)
			row.ClassicCoefficient = &v
			row.ClassicCoefficientText = formatRankCoefficient(c.Coefficient)
		}
		var fields []string
		if row.Forever != nil && row.Classic != nil && (row.Forever.Min != row.Classic.Min || row.Forever.Max != row.Classic.Max) {
			fields = append(fields, SpellRankChangeDamageRange)
			switch {
			case row.Forever.Max < row.Classic.Max || (row.Forever.Max == row.Classic.Max && row.Forever.Min < row.Classic.Min):
				row.Direction = "less"
				fam.Less++
			case row.Forever.Min > row.Classic.Min || (row.Forever.Min == row.Classic.Min && row.Forever.Max > row.Classic.Max):
				row.Direction = "more"
				fam.More++
			default:
				row.Direction = "equal"
			}
		} else if row.Forever != nil && row.Classic != nil {
			row.Direction = "equal"
		}
		if rankCoefficientDiffers(row.CoefficientText, row.ClassicCoefficientText) {
			fields = append(fields, SpellRankChangeCoefficient)
		}
		if f.HasLevel && c.HasLevel && f.Level != c.Level {
			fields = append(fields, SpellRankChangeLevel)
		}
		sort.Strings(fields)
		row.ChangedFields = append(row.ChangedFields, fields...)
		if len(fields) > 0 {
			row.Verdict = "changed"
			fam.Changed++
			for _, fld := range fields {
				changedFieldSet[fld] = true
			}
		} else {
			row.Verdict = "unchanged"
		}
		row.ChangedFieldsText = strings.Join(row.ChangedFields, ", ")
		fam.Rows = append(fam.Rows, row)
	}
	switch {
	case fam.Compared == 0:
		fam.Verdict = "not_compared"
		fam.Summary = "Not compared — no Classic Era counterpart held for these ranks"
	case fam.Changed > 0:
		fam.Verdict = "changed"
	default:
		fam.Verdict = "unchanged"
	}
	fam.ChangedFields = make([]string, 0, len(changedFieldSet))
	for k := range changedFieldSet {
		fam.ChangedFields = append(fam.ChangedFields, k)
	}
	sort.Strings(fam.ChangedFields)
	fam.Summary = buildSpellRankSummary(fam)
	return fam
}

func buildSpellRankSummary(fam *SpellRankFamily) string {
	if fam.Compared == 0 {
		return fam.Summary
	}
	var parts []string
	switch {
	case fam.Less > 0 && fam.More == 0:
		parts = append(parts, fmt.Sprintf("Less damage (%d of %d ranks)", fam.Less, fam.Total))
	case fam.More > 0 && fam.Less == 0:
		parts = append(parts, fmt.Sprintf("More damage (%d of %d ranks)", fam.More, fam.Total))
	case fam.Less > 0 && fam.More > 0:
		parts = append(parts, fmt.Sprintf("Mixed damage changes (%d less, %d more of %d ranks)", fam.Less, fam.More, fam.Total))
	default:
		parts = append(parts, fmt.Sprintf("Damage range unchanged (%d ranks compared)", fam.Compared))
	}
	coefChanged := 0
	for _, r := range fam.Rows {
		if rankCoefficientDiffers(r.CoefficientText, r.ClassicCoefficientText) {
			coefChanged++
		}
	}
	if coefChanged > 0 {
		parts = append(parts, fmt.Sprintf("spell power coefficient differs on %d of %d ranks", coefChanged, fam.Total))
	}
	if fam.Compared < fam.Total {
		parts = append(parts, fmt.Sprintf("%d of %d ranks have no Classic Era counterpart", fam.Total-fam.Compared, fam.Total))
	}
	return strings.Join(parts, " · ")
}

func rankCoefficientDiffers(a, b string) bool {
	if a == b {
		return false
	}
	// Both "—" already covered by a == b; a real coefficient vs "—" differs.
	return true
}

func foreverSpellRange(r SpellRankInput) (float64, float64, bool) {
	if !r.HasDamage || math.IsNaN(r.Base) || math.IsInf(r.Base, 0) {
		return 0, 0, false
	}
	b := math.Abs(r.Base)
	if !r.HasVariance || r.Variance == 0 || math.IsNaN(r.Variance) || math.IsInf(r.Variance, 0) {
		v := math.Floor(b)
		return v, v, true
	}
	return math.Floor(b * (1 - r.Variance/2)), math.Floor(b * (1 + r.Variance/2)), true
}

func classicSpellRange(r SpellRankInput) (float64, float64, bool) {
	if !r.HasDamage {
		return 0, 0, false
	}
	// Classic SpellEffect.EffectBasePoints stores base-1; +1 is the minimum
	// roll and DieSides is the number of roll faces (min .. min+DieSides-1).
	mn := r.Base + 1
	span := r.DieSides
	if span < 1 {
		span = 1
	}
	return mn, mn + float64(span) - 1, true
}

func spellRangeText(mn, mx float64) string {
	if mn == mx {
		return formatSpellTokenNumber(mn)
	}
	return formatSpellTokenNumber(mn) + " to " + formatSpellTokenNumber(mx)
}

func roundRankCoefficient(c float64) float64 {
	// Client EffectBonusCoefficient originates as float32; keep clean 3-decimal
	// values (0.40700000524520874 -> 0.407) on the API number too.
	return float64(float32(c))
}

func formatRankCoefficient(c float64) string {
	return strconv.FormatFloat(c, 'f', -1, 32)
}

// ---------------------------------------------------------------- loaders

type spellRankIndex struct {
	// families maps SpellName -> rank -> the DETERMINISTIC representative row
	// for that (name, rank) group (see spellRankRepresentativePreferred). It is
	// a family/summary lookup only: a queried spell's own row is always read
	// from byID, never from this bucket (duplicate groups exist; 591 in the
	// pinned Forever export).
	families map[string]map[int]SpellRankInput
	// byID maps spell ID -> its OWN raw row (identity lookup for own-row
	// rendering and for family construction of the requested spell).
	byID map[int64]SpellRankInput
}

var spellRankIndexCache sync.Map // cache key -> *spellRankIndex

func loadSpellRankIndex(path string, classic bool) *spellRankIndex {
	key := "forever\x00" + path
	if classic {
		key = "classic\x00" + path
	}
	if v, ok := spellRankIndexCache.Load(key); ok {
		return v.(*spellRankIndex)
	}
	idx := &spellRankIndex{
		families: map[string]map[int]SpellRankInput{},
		byID:     map[int64]SpellRankInput{},
	}
	spellRankIndexCache.Store(key, idx)
	if strings.TrimSpace(path) == "" {
		return idx
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return idx
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	// Base rows: Spell + SpellName + lowest-ID DifficultyID=0 SpellLevels row.
	rows, err := db.Query(`SELECT s.ID, COALESCE(n.Name_lang, ''), s.NameSubtext_lang, COALESCE(l.SpellLevel, 0)
		FROM Spell s
		JOIN SpellName n ON n.ID = s.ID
		LEFT JOIN SpellLevels l ON l.ID = (
			SELECT l2.ID FROM SpellLevels l2 WHERE l2.SpellID = s.ID AND l2.DifficultyID = 0 ORDER BY l2.ID LIMIT 1)
		WHERE s.NameSubtext_lang LIKE 'Rank %'
		  AND EXISTS (SELECT 1 FROM SpellLevels sl WHERE sl.SpellID = s.ID)
		ORDER BY s.ID`)
	if err != nil {
		return idx
	}
	inputByID := map[int64]SpellRankInput{}
	for rows.Next() {
		var id int64
		var name, subtext string
		var level int
		if err := rows.Scan(&id, &name, &subtext, &level); err != nil {
			rows.Close()
			return idx
		}
		rankNum := parseSpellRankNumber(subtext)
		if rankNum <= 0 || strings.TrimSpace(name) == "" {
			continue
		}
		in := SpellRankInput{SpellID: id, Name: name, RankNum: rankNum, Level: level, HasLevel: true}
		inputByID[id] = in
	}
	rows.Close()
	if rows.Err() != nil {
		return idx
	}
	if len(inputByID) == 0 {
		return idx
	}

	var effRows *sql.Rows
	if classic {
		effRows, err = db.Query(`SELECT SpellID, Effect, EffectBasePoints, EffectDieSides, EffectBonusCoefficient
			FROM SpellEffect WHERE DifficultyID = 0 ORDER BY SpellID, EffectIndex, ID`)
	} else {
		effRows, err = db.Query(`SELECT SpellID, Effect, EffectBasePointsF, Variance, EffectBonusCoefficient
			FROM SpellEffect WHERE DifficultyID = 0 ORDER BY SpellID, EffectIndex, ID`)
	}
	if err != nil {
		return idx
	}
	damageSeen := map[int64]bool{}
	for effRows.Next() {
		var sid int64
		var effect int64
		var base, second, coef sql.NullFloat64
		if classic {
			var dieSides sql.NullInt64
			if err := effRows.Scan(&sid, &effect, &base, &dieSides, &coef); err != nil {
				effRows.Close()
				return idx
			}
			in, ok := inputByID[sid]
			if !ok || damageSeen[sid] || effect != 2 || !base.Valid {
				continue
			}
			damageSeen[sid] = true
			in.HasDamage = true
			in.Base = base.Float64
			in.DieSides = int(dieSides.Int64)
			if coef.Valid {
				in.Coefficient = coef.Float64
				in.HasCoef = true
			}
			inputByID[sid] = in
		} else {
			if err := effRows.Scan(&sid, &effect, &base, &second, &coef); err != nil {
				effRows.Close()
				return idx
			}
			in, ok := inputByID[sid]
			if !ok || damageSeen[sid] || effect != 2 || !base.Valid {
				continue
			}
			damageSeen[sid] = true
			in.HasDamage = true
			in.Base = base.Float64
			if second.Valid {
				in.Variance = second.Float64
				in.HasVariance = true
			}
			if coef.Valid {
				in.Coefficient = coef.Float64
				in.HasCoef = true
			}
			inputByID[sid] = in
		}
	}
	effRows.Close()
	if effRows.Err() != nil {
		return idx
	}

	// Build the (name, rank) representative maps deterministically. The raw
	// inputByID map iteration order is randomized by Go, so the ordering
	// decision lives inside buildSpellRankIndex (sorted rows + explicit
	// comparator), never in this loop.
	inputs := make([]SpellRankInput, 0, len(inputByID))
	for _, in := range inputByID {
		inputs = append(inputs, in)
	}
	built := buildSpellRankIndex(inputs)
	idx.families = built.families
	idx.byID = built.byID
	return idx
}

func parseSpellRankNumber(subtext string) int {
	s := strings.TrimSpace(subtext)
	if !strings.HasPrefix(s, "Rank ") {
		return 0
	}
	n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(s, "Rank ")))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// LookupSpellRankFamily builds the All-ranks vs Classic family for one spell ID
// from the pinned Forever and Classic Era client exports. Returns nil when the
// spell is not a ranked spell or the family has fewer than 2 ranks.
func LookupSpellRankFamily(id string) *SpellRankFamily {
	spellID, err := strconv.ParseInt(strings.TrimSpace(id), 10, 64)
	if err != nil || spellID <= 0 {
		return nil
	}
	return lookupSpellRankFamilyByID(spellID)
}

func lookupSpellRankFamilyByID(spellID int64) *SpellRankFamily {
	return lookupSpellRankFamilyInIndexes(
		loadSpellRankIndex(oracle2.ClientSpellDBPath(), false),
		loadSpellRankIndex(ClassicSpellDBPath(), true),
		spellID,
	)
}

// lookupSpellRankFamilyInIndexes builds the rank family for spellID from two
// already-built indexes (split out so hermetic tests can exercise the exact
// production lookup path against shuffled synthetic indexes).
//
// Own-row identity: the queried spell's own rank row is ALWAYS the queried
// spell itself (forever.byID[spellID]), never the (name, rank) bucket
// representative, which may be a different spell that shares name+rank (e.g.
// Aimed Shot Rank 6 = 20904 / 27632 / 1236188). Other ranks use the
// deterministic representative from families; Classic Era counterparts are
// matched by (name, rank) with the same deterministic comparator.
func lookupSpellRankFamilyInIndexes(forever, classic *spellRankIndex, spellID int64) *SpellRankFamily {
	if forever == nil {
		return nil
	}
	me, ok := forever.byID[spellID]
	if !ok || me.RankNum <= 0 || me.Name == "" {
		return nil
	}
	famRanks := forever.families[me.Name]
	if len(famRanks) < 2 {
		return nil
	}
	ranks := make([]int, 0, len(famRanks))
	for r := range famRanks {
		ranks = append(ranks, r)
	}
	sort.Ints(ranks)
	foreverRows := make([]SpellRankInput, 0, len(ranks))
	for _, r := range ranks {
		if r == me.RankNum {
			foreverRows = append(foreverRows, me)
			continue
		}
		foreverRows = append(foreverRows, famRanks[r])
	}
	var classicRows []SpellRankInput
	if classic != nil {
		classicRows = classicFamilyByName(classic, me.Name)
	}
	return buildSpellRankFamily(spellID, me.Name, foreverRows, classicRows)
}

func classicFamilyByName(classic *spellRankIndex, name string) []SpellRankInput {
	if classic == nil {
		return nil
	}
	fam := classic.families[name]
	if fam == nil {
		// Fall back to a case-insensitive name match when exact differs. Pick
		// deterministically from sorted matching names — never from map
		// iteration order (measured: "(OLD) Magic Focus" / "(Old) Magic Focus"
		// are case-variant names in the pinned exports).
		matches := make([]string, 0, 1)
		for n := range classic.families {
			if strings.EqualFold(n, name) {
				matches = append(matches, n)
			}
		}
		if len(matches) == 0 {
			return nil
		}
		sort.Strings(matches)
		fam = classic.families[matches[0]]
	}
	if fam == nil {
		return nil
	}
	ranks := make([]int, 0, len(fam))
	for r := range fam {
		ranks = append(ranks, r)
	}
	sort.Ints(ranks)
	out := make([]SpellRankInput, 0, len(ranks))
	for _, r := range ranks {
		out = append(out, fam[r])
	}
	return out
}

type spellRankFamilyCtxKey struct{}

// WithSpellRankFamilyForTest injects pre-built rank families keyed by spell ID
// for hermetic tests (no pinned client files required).
func WithSpellRankFamilyForTest(ctx context.Context, byID map[string]*SpellRankFamily) context.Context {
	return context.WithValue(ctx, spellRankFamilyCtxKey{}, byID)
}

// LookupSpellRankFamilyForDetail resolves the rank family for a detail request:
// injected fixture families win; synthetic custom queriers (hermetic unit
// tests) get nil so host client data never leaks; live requests read the pinned
// client exports.
func LookupSpellRankFamilyForDetail(ctx context.Context, id string) *SpellRankFamily {
	if byID, ok := ctx.Value(spellRankFamilyCtxKey{}).(map[string]*SpellRankFamily); ok {
		return byID[id]
	}
	if _, custom := getQuerier(ctx); custom {
		return nil
	}
	return LookupSpellRankFamily(id)
}

// HasInjectedSpellRankFamily reports whether the context carries test-injected
// rank families (used by the API to allow fixture tests without host sqlite).
func HasInjectedSpellRankFamily(ctx context.Context) bool {
	_, ok := ctx.Value(spellRankFamilyCtxKey{}).(map[string]*SpellRankFamily)
	return ok
}

// SpellRankFamilyForContext resolves the family for the API detail path:
// injected fixture families win; live PG requests read the pinned client
// exports; fixture stores without injection get nil.
func SpellRankFamilyForContext(ctx context.Context, live bool, id string) *SpellRankFamily {
	if byID, ok := ctx.Value(spellRankFamilyCtxKey{}).(map[string]*SpellRankFamily); ok {
		return byID[id]
	}
	if !live {
		return nil
	}
	return LookupSpellRankFamily(id)
}
