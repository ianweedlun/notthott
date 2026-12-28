package records

import (
	"context"
	"database/sql"
	"math"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	_ "modernc.org/sqlite"

	"github.com/ianweedlun/notthott/head/internal/render"
)

// Pinned client build for SpellEffect base values (owner ruling 1A, 2026-12-28).
const (
	SpellBaseEffectLabel   = "Base effect value (unscaled) (build 1.60.1.71619)"
	spellBaseOwnerLabel    = "Base effect value (build 1.60.1.71619, unscaled by gear)"
	defaultSpellBaseDBPath = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
)

// EffectBaseValue is one SpellEffect row's unscaled base input for pure token
// computation. $sN maps 1-based to SpellEffect.EffectIndex = N-1.
type EffectBaseValue struct {
	EffectIndex  int
	BasePoints   float64
	ScalingClass int
	HasValue     bool // false when the EffectBasePointsF cell is NULL/missing
}

// ComputedSpellToken records one distinct computed $sN token.
type ComputedSpellToken struct {
	Token       string  `json:"token"`
	EffectIndex int     `json:"effect_index"`
	BasePoints  float64 `json:"base_points"` // raw signed EffectBasePointsF
	Value       float64 `json:"value"`       // abs base points displayed
	Text        string  `json:"text"`        // exact formatted number in Text
}

// SpellBaseResult holds formatted display text plus provenance metadata.
type SpellBaseResult struct {
	Text             string               `json:"text"`
	Label            string               `json:"label,omitempty"`
	Note             string               `json:"note,omitempty"`
	RawTemplate      string               `json:"raw_template"`
	Computed         []ComputedSpellToken `json:"computed,omitempty"`
	Mixed            bool                 `json:"mixed"`
	UncomputedTokens []string             `json:"uncomputed_tokens,omitempty"`
}

var reDirectS1Token = regexp.MustCompile(`\$s([1-9][0-9]*)`)

// ComputeSpellBaseTokens computes unambiguous same-spell $sN base values from
// SpellEffect.EffectBasePointsF (difficulty 0, ScalingClass 0, abs base points)
// and leaves every other formula token on the exact house placeholder pipeline.
// Pure function: no DB or network access.
func ComputeSpellBaseTokens(template string, effects []EffectBaseValue) SpellBaseResult {
	res := SpellBaseResult{RawTemplate: template}
	clean := strings.Join(render.DecodeClientText(template), " ")
	clean = strings.Join(strings.Fields(clean), " ")
	if strings.Contains(template, "$?") || strings.Contains(template, "$[") || strings.Contains(template, "$]") ||
		strings.Contains(clean, "$?") || strings.Contains(clean, "$[") || strings.Contains(clean, "$]") {
		res.Text = "Client tooltip template with conditional expressions (variable values not computed; full template in provenance)"
		return res
	}

	clean = reSpellBraceExpr.ReplaceAllString(clean, "[value]")

	byIndex := make(map[int][]EffectBaseValue, len(effects))
	for _, e := range effects {
		if e.ScalingClass == 0 && e.HasValue && !math.IsNaN(e.BasePoints) && !math.IsInf(e.BasePoints, 0) {
			byIndex[e.EffectIndex] = append(byIndex[e.EffectIndex], e)
		}
	}

	matches := reDirectS1Token.FindAllStringSubmatchIndex(clean, -1)
	type span struct {
		start, end int
		text       string
	}
	var spans []span
	computedByToken := make(map[string]ComputedSpellToken)
	var computedOrder []string
	for _, m := range matches {
		start, end := m[0], m[1]
		if end < len(clean) && isASCIILetterOrDigit(clean[end]) {
			continue
		}
		if isCompoundSContext(clean, start, end) {
			continue
		}
		n, err := strconv.Atoi(clean[m[2]:m[3]])
		if err != nil || n < 1 {
			continue
		}
		val, ok := agreedBaseValue(byIndex[n-1])
		if !ok {
			continue
		}
		tok := clean[start:end]
		if _, seen := computedByToken[tok]; !seen {
			computedByToken[tok] = ComputedSpellToken{
				Token:       tok,
				EffectIndex: n - 1,
				BasePoints:  val.base,
				Value:       val.abs,
				Text:        val.text,
			}
			computedOrder = append(computedOrder, tok)
		}
		spans = append(spans, span{start: start, end: end, text: val.text})
	}

	var stage1 strings.Builder
	last := 0
	for _, s := range spans {
		stage1.WriteString(clean[last:s.start])
		stage1.WriteString(s.text)
		last = s.end
	}
	stage1.WriteString(clean[last:])
	out := stage1.String()

	// Track uncomputed tokens left in stage1 for the mixed-token note.
	if len(spans) > 0 {
		leftover := collectLeftoverTokens(out)
		// Apply the exact existing placeholder pipeline to stage1.
		out = reSpellDurPct.ReplaceAllString(out, "[duration]")
		out = reSpellDuration.ReplaceAllString(out, "[duration]")
		out = reSpellVarPct.ReplaceAllString(out, "[value]")
		out = reSpellVar.ReplaceAllString(out, "[value]")
		out = reSpellAngleRef.ReplaceAllString(out, "[value]")
		if strings.Contains(out, "$") {
			// Unhandled formula syntax falls back to the house clean label — do
			// not claim computed numbers that are not visibly rendered.
			res.Text = "Client tooltip template (raw formula tokens in provenance)"
			res.Computed = nil
			res.Mixed = false
			return res
		}
		res.Text = finishSpellDisplayClean(out)
		res.UncomputedTokens = leftover
		res.Mixed = len(leftover) > 0 || strings.Contains(res.Text, "[value]") || strings.Contains(res.Text, "[duration]")
		for _, tok := range computedOrder {
			res.Computed = append(res.Computed, computedByToken[tok])
		}
		if len(res.Computed) > 0 {
			res.Label = SpellBaseEffectLabel
			res.Note = buildSpellBaseNote(res)
		}
		return res
	}

	// No $sN computed: byte-identical to formatSpellDescriptionDisplay(s).
	out = reSpellDurPct.ReplaceAllString(out, "[duration]")
	out = reSpellDuration.ReplaceAllString(out, "[duration]")
	out = reSpellVarPct.ReplaceAllString(out, "[value]")
	out = reSpellVar.ReplaceAllString(out, "[value]")
	out = reSpellAngleRef.ReplaceAllString(out, "[value]")
	if strings.Contains(out, "$") {
		res.Text = "Client tooltip template (raw formula tokens in provenance)"
		return res
	}
	res.Text = finishSpellDisplayClean(out)
	return res
}

func finishSpellDisplayClean(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "[value] .", "[value]."))
	s = strings.TrimSpace(strings.ReplaceAll(s, "[duration] .", "[duration]."))
	return strings.Join(strings.Fields(s), " ")
}

type agreedVal struct {
	base, abs float64
	text      string
}

func agreedBaseValue(rows []EffectBaseValue) (agreedVal, bool) {
	if len(rows) == 0 {
		return agreedVal{}, false
	}
	absVal := math.Abs(rows[0].BasePoints)
	for _, r := range rows[1:] {
		if math.Abs(r.BasePoints) != absVal {
			return agreedVal{}, false
		}
	}
	return agreedVal{base: rows[0].BasePoints, abs: absVal, text: formatSpellBaseNumber(absVal)}, true
}

func formatSpellBaseNumber(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatFloat(v, 'f', 0, 64)
	}
	// Client DB2 EffectBasePointsF originates as float32: format the shortest
	// exact float32 decimal so 47.5 stays 47.5 and float32 noise stays clean.
	return strconv.FormatFloat(v, 'f', -1, 32)
}

func isASCIILetterOrDigit(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func prevNonSpace(s string, pos int) byte {
	for i := pos - 1; i >= 0; i-- {
		if s[i] != ' ' && s[i] != '\t' {
			return s[i]
		}
	}
	return 0
}

func nextNonSpace(s string, pos int) byte {
	for i := pos; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' {
			return s[i]
		}
	}
	return 0
}

// isCompoundSContext conservatively leaves $sN inside arithmetic compounds
// ($s1*$s2, $s1/$s2, $s1+5, min($s1,$s2), $s2-$s1) uncomputed. A trailing %
// after $sN is a percent unit, not modulo, so it stays supported.
func isCompoundSContext(clean string, start, end int) bool {
	next := nextNonSpace(clean, end)
	if next == '*' || next == '/' || next == '+' || next == '-' {
		return true
	}
	prev := prevNonSpace(clean, start)
	if prev == '*' || prev == '/' || prev == '+' || prev == '-' {
		return true
	}
	if prev == '(' || prev == ',' {
		open := strings.LastIndexByte(clean[:start], '(')
		if open >= 0 {
			j := open - 1
			for j >= 0 && ((clean[j] >= 'a' && clean[j] <= 'z') || (clean[j] >= 'A' && clean[j] <= 'Z')) {
				j--
			}
			switch strings.ToLower(clean[j+1 : open]) {
			case "min", "max", "floor", "ceil", "round", "abs", "clamp":
				return true
			}
		}
	}
	return false
}

func collectLeftoverTokens(s string) []string {
	seen := map[string]bool{}
	addRe := func(re interface{ FindAllString(string, int) []string }) {
		for _, tok := range re.FindAllString(s, -1) {
			if strings.HasPrefix(tok, "$") {
				seen[tok] = true
			}
		}
	}
	addRe(reSpellDurPct)
	addRe(reSpellDuration)
	addRe(reSpellVarPct)
	addRe(reSpellVar)
	addRe(reSpellAngleRef)
	if strings.Contains(s, "${") {
		seen["${...}"] = true
	}
	out := make([]string, 0, len(seen))
	for t := range seen {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

func buildSpellBaseNote(res SpellBaseResult) string {
	parts := make([]string, 0, len(res.Computed))
	for _, c := range res.Computed {
		parts = append(parts, c.Token+"="+c.Text)
	}
	var b strings.Builder
	b.WriteString(SpellBaseEffectLabel)
	b.WriteString(" (also stated in ruling 1A as \"")
	b.WriteString(spellBaseOwnerLabel)
	b.WriteString("\"). Unscaled client SpellEffect.EffectBasePointsF base values (difficulty 0, ScalingClass 0, |base points|); no gear, spell power, talent, or coefficient scaling. Computed tokens: ")
	b.WriteString(strings.Join(parts, ", "))
	b.WriteString(".")
	if res.Mixed {
		b.WriteString(" Mixed base-computed/uncomputed tokens: only the listed $sN values are computed; remaining tokens (")
		if len(res.UncomputedTokens) > 0 {
			b.WriteString(strings.Join(res.UncomputedTokens, ", "))
		} else {
			b.WriteString("[value]/[duration] placeholders")
		}
		b.WriteString(") stay clean non-computed placeholders.")
	}
	b.WriteString(" Verbatim raw formula template: ")
	b.WriteString(res.RawTemplate)
	return b.String()
}

// --- One-time in-memory SpellEffect base cache (no per-render SQL) ---

var (
	spellBaseCacheOnce sync.Once
	spellBaseCache     map[string][]EffectBaseValue
)

type spellBaseEffectsCtxKey struct{}

// WithSpellBaseEffectsForTest injects per-spell effect rows for hermetic tests.
func WithSpellBaseEffectsForTest(ctx context.Context, byID map[string][]EffectBaseValue) context.Context {
	return context.WithValue(ctx, spellBaseEffectsCtxKey{}, byID)
}

// SpellBaseEffectsForID returns preloaded difficulty-0 EffectBaseValue rows for
// a spell ID (keyed by decimal entity id). Rows are loaded once per process from
// the pinned client export read-only and cached in memory; the sqlite handle is
// closed immediately after the single bulk read. Missing/unreadable DB returns nil
// so the formatter degrades to honest house placeholders.
func SpellBaseEffectsForID(id string) []EffectBaseValue {
	spellBaseCacheOnce.Do(func() {
		path := strings.TrimSpace(os.Getenv("NOTTHOTT_SPELL_BASE_SQLITE"))
		if path == "" {
			path = defaultSpellBaseDBPath
		}
		spellBaseCache = loadSpellBaseEffectsFromSQLite(path)
	})
	return spellBaseCache[id]
}

func loadSpellBaseEffectsFromSQLite(path string) map[string][]EffectBaseValue {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.Query(`SELECT SpellID, EffectIndex, EffectBasePointsF, COALESCE(ScalingClass, 0)
		FROM SpellEffect WHERE DifficultyID = 0`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := make(map[string][]EffectBaseValue)
	for rows.Next() {
		var sid, idx, scaling int64
		var base sql.NullFloat64
		if err := rows.Scan(&sid, &idx, &base, &scaling); err != nil {
			return nil
		}
		key := strconv.FormatInt(sid, 10)
		out[key] = append(out[key], EffectBaseValue{
			EffectIndex:  int(idx),
			BasePoints:   base.Float64,
			ScalingClass: int(scaling),
			HasValue:     base.Valid,
		})
	}
	if rows.Err() != nil {
		return nil
	}
	return out
}

// spellBaseEffectsForDetail resolves effects for handleDetail without letting
// hermetic WithQuerier unit tests accidentally read host sqlite data.
func spellBaseEffectsForDetail(ctx context.Context, rawID string) []EffectBaseValue {
	if byID, ok := ctx.Value(spellBaseEffectsCtxKey{}).(map[string][]EffectBaseValue); ok {
		return byID[rawID]
	}
	if _, custom := getQuerier(ctx); custom {
		return nil
	}
	return SpellBaseEffectsForID(rawID)
}
