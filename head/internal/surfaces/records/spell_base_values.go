package records

import (
	"context"
	"database/sql"
	"fmt"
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
// computation. $sN maps 1-based to SpellEffect.EffectIndex = N-1; $mN/$MN use
// the same 1-based slot mapping plus EffectBasePointsF and Variance.
type EffectBaseValue struct {
	EffectIndex  int
	BasePoints   float64
	Variance     float64
	HasVariance  bool // false when Variance is NULL/absent (never defaulted to 0)
	ScalingClass int
	HasValue     bool // false when the EffectBasePointsF cell is NULL/missing
}

// SpellTokenContext carries the extra pin-file inputs beyond SpellEffect rows:
// the spell's own SpellDuration (ms, via SpellMisc.DurationIndex) and the raw
// SpellDescriptionVariables.Variables text (default/no-buff condition).
type SpellTokenContext struct {
	DurationMS   *int64 // nil when no positive duration is held
	VariablesRaw string // raw SpellDescriptionVariables.Variables text
}

// SpellTokenInput bundles a spell's effect rows with its token context; the
// once-per-process SQLite cache returns one of these per spell ID.
type SpellTokenInput struct {
	Effects      []EffectBaseValue
	DurationMS   *int64
	VariablesRaw string
}

func (in SpellTokenInput) tokenContext() SpellTokenContext {
	return SpellTokenContext{DurationMS: in.DurationMS, VariablesRaw: in.VariablesRaw}
}

// ComputedSpellToken records one distinct computed $sN token.
type ComputedSpellToken struct {
	Token       string  `json:"token"`
	EffectIndex int     `json:"effect_index"`
	BasePoints  float64 `json:"base_points"` // raw signed EffectBasePointsF
	Value       float64 `json:"value"`       // abs base points displayed
	Text        string  `json:"text"`        // exact formatted number in Text
}

// ComputedSpellRangeToken records one distinct computed $mN/$MN token.
type ComputedSpellRangeToken struct {
	Token       string  `json:"token"`
	EffectIndex int     `json:"effect_index"`
	Min         float64 `json:"min"`
	Max         float64 `json:"max"`
	MinText     string  `json:"min_text"`
	MaxText     string  `json:"max_text"`
}

// SpellVariableResolution records one SpellDescriptionVariables value that was
// resolved for the tooltip (always under the default no-buff/talent condition).
type SpellVariableResolution struct {
	Name          string  `json:"name"`
	Value         float64 `json:"value"`
	Text          string  `json:"text"`
	DefaultBranch bool    `json:"default_branch"`
}

// SpellBaseResult holds formatted display text plus provenance metadata.
type SpellBaseResult struct {
	Text                   string                    `json:"text"`
	Label                  string                    `json:"label,omitempty"`
	Note                   string                    `json:"note,omitempty"`
	RawTemplate            string                    `json:"raw_template"`
	Computed               []ComputedSpellToken      `json:"computed,omitempty"`
	Ranges                 []ComputedSpellRangeToken `json:"ranges,omitempty"`
	DurationToken          string                    `json:"duration_token,omitempty"`
	DurationText           string                    `json:"duration_text,omitempty"`
	Variables              []SpellVariableResolution `json:"variables,omitempty"`
	UnresolvedConditionals []string                  `json:"unresolved_conditionals,omitempty"`
	Mixed                  bool                      `json:"mixed"`
	UncomputedTokens       []string                  `json:"uncomputed_tokens,omitempty"`
}

var (
	reDirectS1Token    = regexp.MustCompile(`\$s([1-9][0-9]*)`)
	reDirectWToken     = regexp.MustCompile(`\$([wW])([1-9][0-9]*)`)
	reDirectRangeToken = regexp.MustCompile(`\$([mM])([1-9][0-9]*)`)
	reDirectDurToken   = regexp.MustCompile(`\$d([1-9][0-9]*)?`)
)

// ComputeSpellBaseTokens is the legacy two-argument entry point: it computes
// only unambiguous same-spell $sN base values from SpellEffect.EffectBasePointsF
// and leaves every other formula token on the exact house placeholder pipeline.
// Pure function: no DB or network access. (No Variance/duration/variable context
// is supplied here, so $mN/$MN and $d stay placeholders; callers with the pinned
// context use ComputeSpellTokens.)
func ComputeSpellBaseTokens(template string, effects []EffectBaseValue) SpellBaseResult {
	return ComputeSpellTokens(template, effects, SpellTokenContext{})
}

// ComputeSpellTokens computes the deterministic default-condition tooltip text
// for one spell from its pinned client inputs:
//   - $sN  = abs(SpellEffect.EffectBasePointsF) for effect slot N (1-based,
//     DifficultyID=0, ScalingClass=0, agreeing duplicates only) — owner ruling 1A.
//   - $wN  = abs(SpellEffect.EffectBasePointsF) for effect slot N (1-based),
//     the aura/periodic-value token. Verified against pinned 71619 SpellEffect
//     rows: 116 effect 1 = -40.0 → "Movement slowed by 40%."; 702 effect 1 =
//     -4.0 → "Physical damage done reduced by 4."; 17 effect 1 = 57.0 →
//     "Absorbs 57 damage."; 772 effect 1 = 5.0 → "Bleeding for 5 damage ...".
//   - $mN  = floor(|EffectBasePointsF| * (1 - Variance/2))
//     $MN  = floor(|EffectBasePointsF| * (1 + Variance/2))
//     Formula verified against client SpellEffect rows for Frostbolt ranks 1-3
//     (spells 116/205/837) and ForeverDB's baseline render: 116 base=19.0,
//     Variance=0.10526315867900848 → min floor(19*0.94736842)=17 (the float32
//     Variance puts the product at 17.99999999, which floors to 17, matching the
//     client tooltip "17 to 20"), max floor(19*1.05263158)=20. No level or
//     spell-power scaling is applied (base spell level, unbuffed).
//   - $d / $dN = the spell's SpellDuration.Duration (via SpellMisc.DurationIndex)
//     rendered with the house millisecond formatting (5000 → "5 sec",
//     60000 → "1 min"); only resolved when a positive duration is held.
//   - ${...} arithmetic expressions are evaluated in float64 (with $* and *
//     both accepted as multiplication) when every input resolves: effect tokens,
//     numeric literals, parentheses, + - * /, and $<name> SpellDescriptionVariables.
//     SpellDescriptionVariables chains resolve under the DEFAULT/no-buff
//     condition: `$?sSPELL[...][...]` and `$?aAURA[...][...]` take the FALSE
//     branch (player does not know the talent / has no active aura). Anything
//     else ($PL player-level expressions, other conditional forms, cross-spell
//     tokens) stays unresolved and falls back to the house [value] placeholder;
//     never a buffed value. Integral results render as integers; other results
//     round to 6 decimal places.
//
// Every other token stays on the exact house placeholder pipeline. Pure function:
// no DB or network access.
func ComputeSpellTokens(template string, effects []EffectBaseValue, tc SpellTokenContext) SpellBaseResult {
	res := SpellBaseResult{RawTemplate: template}
	clean := strings.Join(render.DecodeClientText(template), " ")
	clean = strings.Join(strings.Fields(clean), " ")
	if strings.Contains(template, "$?") || strings.Contains(template, "$[") || strings.Contains(template, "$]") ||
		strings.Contains(clean, "$?") || strings.Contains(clean, "$[") || strings.Contains(clean, "$]") {
		res.Text = "Client tooltip template with conditional expressions (variable values not computed; full template in provenance)"
		return res
	}

	byIndex := make(map[int][]EffectBaseValue, len(effects))
	for _, e := range effects {
		if e.ScalingClass == 0 && e.HasValue && !math.IsNaN(e.BasePoints) && !math.IsInf(e.BasePoints, 0) {
			byIndex[e.EffectIndex] = append(byIndex[e.EffectIndex], e)
		}
	}

	// 1. Evaluate ${...} expressions (ranges, variables, arithmetic) where the
	// full input chain resolves; every unresolved expression keeps the house
	// [value] placeholder.
	env := newSpellExprEnv(byIndex, tc.VariablesRaw)
	clean, unresolved := replaceSpellBraceExprs(clean, env)
	res.UnresolvedConditionals = unresolved
	res.Computed = append(res.Computed, env.computedTokens()...)
	res.Ranges = append(res.Ranges, env.rangeTokens()...)
	if len(env.usedVars) > 0 {
		names := make([]string, 0, len(env.usedVars))
		for n := range env.usedVars {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			v := env.usedVars[n]
			res.Variables = append(res.Variables, SpellVariableResolution{
				Name:          n,
				Value:         v.value,
				Text:          formatSpellTokenNumber(v.value),
				DefaultBranch: true,
			})
		}
	}

	// 2. Direct token spans: $sN (abs base), bare $mN/$MN (range), $d/$dN
	// (duration). Arithmetic compounds stay uncomputed.
	type span struct {
		start, end int
		text       string
	}
	var spans []span
	computedByToken := make(map[string]ComputedSpellToken)
	var computedOrder []string
	rangeByToken := make(map[string]ComputedSpellRangeToken)
	var rangeOrder []string
	// Tokens used inside ${...} expressions are reported in the same computed
	// provenance lists (deduped by token text). Preload the dedupe maps; the
	// order slices only collect NEW tokens found by the direct scan below.
	for _, c := range res.Computed {
		computedByToken[c.Token] = c
	}
	for _, r := range res.Ranges {
		rangeByToken[r.Token] = r
	}

	overlaps := func(start, end int) bool {
		for _, s := range spans {
			if start < s.end && s.start < end {
				return true
			}
		}
		return false
	}

	for _, m := range reDirectS1Token.FindAllStringSubmatchIndex(clean, -1) {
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

	for _, m := range reDirectWToken.FindAllStringSubmatchIndex(clean, -1) {
		start, end := m[0], m[1]
		if end < len(clean) && isASCIILetterOrDigit(clean[end]) {
			continue
		}
		if isCompoundSContext(clean, start, end) || overlaps(start, end) {
			continue
		}
		n, err := strconv.Atoi(clean[m[4]:m[5]])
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

	for _, m := range reDirectRangeToken.FindAllStringSubmatchIndex(clean, -1) {
		start, end := m[0], m[1]
		if end < len(clean) && isASCIILetterOrDigit(clean[end]) {
			continue
		}
		if isCompoundSContext(clean, start, end) || overlaps(start, end) {
			continue
		}
		n, err := strconv.Atoi(clean[m[4]:m[5]])
		if err != nil || n < 1 {
			continue
		}
		rng, ok := agreedBaseRange(byIndex[n-1])
		if !ok {
			continue
		}
		tok := clean[start:end]
		if _, seen := rangeByToken[tok]; !seen {
			rangeByToken[tok] = ComputedSpellRangeToken{
				Token:       tok,
				EffectIndex: n - 1,
				Min:         rng.min,
				Max:         rng.max,
				MinText:     formatSpellTokenNumber(rng.min),
				MaxText:     formatSpellTokenNumber(rng.max),
			}
			rangeOrder = append(rangeOrder, tok)
		}
		text := rng.minText
		if clean[m[2]:m[3]] == "M" {
			text = rng.maxText
		}
		spans = append(spans, span{start: start, end: end, text: text})
	}

	if tc.DurationMS != nil && *tc.DurationMS > 0 {
		durText := formatSpellTokenDuration(*tc.DurationMS)
		for _, m := range reDirectDurToken.FindAllStringSubmatchIndex(clean, -1) {
			start, end := m[0], m[1]
			if end < len(clean) && (clean[end] == '%' || isASCIILetterOrDigit(clean[end])) {
				continue
			}
			if overlaps(start, end) {
				continue
			}
			spans = append(spans, span{start: start, end: end, text: durText})
			if res.DurationToken == "" {
				res.DurationToken = clean[start:end]
				res.DurationText = durText
			}
		}
	}

	sort.SliceStable(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	var stage1 strings.Builder
	last := 0
	for _, s := range spans {
		if s.start < last {
			continue
		}
		stage1.WriteString(clean[last:s.start])
		stage1.WriteString(s.text)
		last = s.end
	}
	stage1.WriteString(clean[last:])
	out := stage1.String()

	for _, tok := range computedOrder {
		res.Computed = append(res.Computed, computedByToken[tok])
	}
	for _, tok := range rangeOrder {
		res.Ranges = append(res.Ranges, rangeByToken[tok])
	}

	// 3. Apply the exact existing placeholder pipeline to leftovers.
	leftover := collectLeftoverTokens(out)
	out = reSpellDurPct.ReplaceAllString(out, "[duration]")
	out = reSpellDuration.ReplaceAllString(out, "[duration]")
	out = reSpellVarPct.ReplaceAllString(out, "[value]")
	out = reSpellVar.ReplaceAllString(out, "[value]")
	out = reSpellAngleRef.ReplaceAllString(out, "[value]")
	if strings.Contains(out, "$") {
		if len(spans) > 0 {
			// Unhandled formula syntax falls back to the house clean label — do
			// not claim computed numbers that are not visibly rendered.
			res.Text = "Client tooltip template (raw formula tokens in provenance)"
			res.Computed, res.Ranges = nil, nil
			res.DurationToken, res.DurationText, res.Variables = "", "", nil
			res.Mixed = false
			return res
		}
		res.Text = "Client tooltip template (raw formula tokens in provenance)"
		return res
	}
	res.Text = finishSpellDisplayClean(out)
	if len(spans) > 0 || len(res.Variables) > 0 || len(res.Ranges) > 0 || res.DurationToken != "" || len(res.UnresolvedConditionals) > 0 {
		res.UncomputedTokens = leftover
		res.Mixed = len(leftover) > 0 || strings.Contains(res.Text, "[value]") || strings.Contains(res.Text, "[duration]") || len(res.UnresolvedConditionals) > 0
		res.Label = SpellBaseEffectLabel
		res.Note = buildSpellBaseNote(res)
	}
	return res
}

func finishSpellDisplayClean(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "[value] .", "[value]."))
	s = strings.TrimSpace(strings.ReplaceAll(s, "[duration] .", "[duration]."))
	return strings.Join(strings.Fields(s), " ")
}

// formatSpellTokenDuration mirrors askengine.formatMSDuration (house duration
// formatting): 1500 -> "1.5 sec", 5000 -> "5 sec", 60000 -> "1 min".
func formatSpellTokenDuration(ms int64) string {
	if ms >= 60000 && ms%60000 == 0 {
		return fmt.Sprintf("%d min", ms/60000)
	}
	return strconv.FormatFloat(float64(ms)/1000.0, 'f', -1, 64) + " sec"
}

// formatSpellTokenNumber renders an evaluated tooltip number: integral values
// render as integers, others round to 6 decimal places.
func formatSpellTokenNumber(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return ""
	}
	if math.Abs(v-math.Round(v)) < 1e-6 {
		if r := math.Round(v); r == 0 {
			return "0"
		} else {
			return strconv.FormatInt(int64(r), 10)
		}
	}
	r := math.Round(v*1e6) / 1e6
	return strconv.FormatFloat(r, 'f', -1, 64)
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

type agreedRangeVal struct {
	min, max         float64
	minText, maxText string
}

// agreedBaseRange computes $mN/$MN from EffectBasePointsF and Variance (see
// ComputeSpellTokens doc comment for the verified formula and floor rule).
func agreedBaseRange(rows []EffectBaseValue) (agreedRangeVal, bool) {
	if len(rows) == 0 {
		return agreedRangeVal{}, false
	}
	base := math.Abs(rows[0].BasePoints)
	variance := rows[0].Variance
	if !rows[0].HasVariance {
		return agreedRangeVal{}, false
	}
	for _, r := range rows[1:] {
		if !r.HasVariance || math.Abs(r.BasePoints) != base || r.Variance != variance {
			return agreedRangeVal{}, false
		}
	}
	if math.IsNaN(variance) || math.IsInf(variance, 0) {
		return agreedRangeVal{}, false
	}
	mn := math.Floor(base * (1 - variance/2))
	mx := math.Floor(base * (1 + variance/2))
	return agreedRangeVal{min: mn, max: mx, minText: formatSpellTokenNumber(mn), maxText: formatSpellTokenNumber(mx)}, true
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

// isCompoundSContext conservatively leaves $sN/$mN/$MN inside arithmetic
// compounds ($s1*$s2, $s1/$s2, $s1+5, min($s1,$s2), $s2-$s1) uncomputed. A
// trailing % after $sN is a percent unit, not modulo, so it stays supported.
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
	if strings.Contains(s, "$") {
		// Any bare $m/$M/$d token left after the computed-span pass is an
		// uncomputed placeholder too.
		for _, m := range regexp.MustCompile(`\$[mM]d?\d*`).FindAllString(s, -1) {
			seen[m] = true
		}
	}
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
	parts := make([]string, 0, len(res.Computed)+len(res.Ranges)+2)
	for _, c := range res.Computed {
		parts = append(parts, c.Token+"="+c.Text)
	}
	for _, r := range res.Ranges {
		parts = append(parts, r.Token+"="+r.MinText+".."+r.MaxText)
	}
	if res.DurationToken != "" {
		parts = append(parts, res.DurationToken+"="+res.DurationText)
	}
	for _, v := range res.Variables {
		parts = append(parts, "$<"+v.Name+">="+v.Text+" (default condition)")
	}
	var b strings.Builder
	b.WriteString(SpellBaseEffectLabel)
	b.WriteString(" (also stated in ruling 1A as \"")
	b.WriteString(spellBaseOwnerLabel)
	b.WriteString("\"). Unscaled client SpellEffect.EffectBasePointsF base values (difficulty 0, ScalingClass 0); no gear, spell power, talent, or coefficient scaling. ")
	b.WriteString("Formulas: $sN = |EffectBasePointsF|; $wN = |EffectBasePointsF| of effect slot N (aura/periodic token, same base as $sN); $mN = floor(|EffectBasePointsF| * (1 - Variance/2)); $MN = floor(|EffectBasePointsF| * (1 + Variance/2)) at base spell level (float32 inputs, floor rounding); $d = SpellDuration.Duration via SpellMisc.DurationIndex (house ms formatting). ")
	b.WriteString("SpellDescriptionVariables $<name> chains resolve under the default no-buff/no-known-talent condition ($?s.../$?a... false branch); unresolved $PL/other conditionals stay [value]. Computed tokens: ")
	b.WriteString(strings.Join(parts, ", "))
	b.WriteString(".")
	if len(res.UnresolvedConditionals) > 0 {
		b.WriteString(" Kept as [value] (unresolved conditionals/expressions): ")
		b.WriteString(strings.Join(res.UnresolvedConditionals, ", "))
		b.WriteString(".")
	}
	if res.Mixed {
		b.WriteString(" Mixed base-computed/uncomputed tokens: only the listed tokens are computed; remaining tokens (")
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

// ------------------------------------------------------- description variables

type spellVarUse struct {
	value         float64
	defaultBranch bool
}

type spellExprEnv struct {
	effects       map[int][]EffectBaseValue
	defs          map[string]string
	resolving     map[string]bool
	resolved      map[string]float64
	usedVars      map[string]spellVarUse
	usedComputed  map[string]ComputedSpellToken
	computedOrder []string
	usedRanges    map[string]ComputedSpellRangeToken
	rangeOrder    []string
}

func newSpellExprEnv(effects map[int][]EffectBaseValue, variablesRaw string) *spellExprEnv {
	return &spellExprEnv{
		effects:      effects,
		defs:         parseSpellDescriptionVariables(variablesRaw),
		resolving:    map[string]bool{},
		resolved:     map[string]float64{},
		usedVars:     map[string]spellVarUse{},
		usedComputed: map[string]ComputedSpellToken{},
		usedRanges:   map[string]ComputedSpellRangeToken{},
	}
}

func (e *spellExprEnv) recordS(tok string, idx int, val agreedVal) {
	if _, seen := e.usedComputed[tok]; seen {
		return
	}
	e.usedComputed[tok] = ComputedSpellToken{Token: tok, EffectIndex: idx, BasePoints: val.base, Value: val.abs, Text: val.text}
	e.computedOrder = append(e.computedOrder, tok)
}

func (e *spellExprEnv) recordRange(tok string, idx int, rng agreedRangeVal) {
	if _, seen := e.usedRanges[tok]; seen {
		return
	}
	e.usedRanges[tok] = ComputedSpellRangeToken{Token: tok, EffectIndex: idx, Min: rng.min, Max: rng.max, MinText: rng.minText, MaxText: rng.maxText}
	e.rangeOrder = append(e.rangeOrder, tok)
}

func (e *spellExprEnv) computedTokens() []ComputedSpellToken {
	out := make([]ComputedSpellToken, 0, len(e.computedOrder))
	for _, tok := range e.computedOrder {
		out = append(out, e.usedComputed[tok])
	}
	return out
}

func (e *spellExprEnv) rangeTokens() []ComputedSpellRangeToken {
	out := make([]ComputedSpellRangeToken, 0, len(e.rangeOrder))
	for _, tok := range e.rangeOrder {
		out = append(out, e.usedRanges[tok])
	}
	return out
}

// parseSpellDescriptionVariables parses the pinned SpellDescriptionVariables
// text: one `$name=expression` assignment per CRLF/LF line.
func parseSpellDescriptionVariables(raw string) map[string]string {
	out := map[string]string{}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, "$") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 1 {
			continue
		}
		name := strings.TrimSpace(line[1:eq])
		if !isSpellVarName(name) {
			continue
		}
		out[name] = strings.TrimSpace(line[eq+1:])
	}
	return out
}

func isSpellVarName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if i == 0 && !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '_') {
			return false
		}
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return false
		}
	}
	return true
}

// replaceSpellBraceExprs evaluates every top-level ${...} expression it can and
// replaces unresolved ones with the house [value] placeholder.
func replaceSpellBraceExprs(s string, env *spellExprEnv) (string, []string) {
	var out strings.Builder
	var unresolved []string
	i := 0
	for i < len(s) {
		idx := strings.Index(s[i:], "${")
		if idx < 0 {
			out.WriteString(s[i:])
			break
		}
		start := i + idx
		out.WriteString(s[i:start])
		// Find the matching '}' for "${" (balanced).
		j := start + 2
		depth := 1
		for j < len(s) && depth > 0 {
			if j+1 < len(s) && s[j] == '$' && s[j+1] == '{' {
				depth++
				j += 2
				continue
			}
			if s[j] == '}' {
				depth--
				if depth == 0 {
					break
				}
			}
			j++
		}
		if j >= len(s) || depth != 0 {
			// Unterminated: leave for the placeholder pipeline.
			out.WriteString(s[start:])
			break
		}
		inner := s[start+2 : j]
		tok := s[start : j+1]
		pending := map[string]spellVarUse{}
		v, ok := env.evalExprWithUse(inner, pending)
		if ok {
			for n, u := range pending {
				env.usedVars[n] = u
			}
			out.WriteString(formatSpellTokenNumber(v))
		} else {
			unresolved = append(unresolved, tok)
			out.WriteString("[value]")
		}
		i = j + 1
	}
	return out.String(), unresolved
}

func (e *spellExprEnv) evalExprWithUse(src string, pending map[string]spellVarUse) (float64, bool) {
	p := &spellExprParser{src: src, env: e, pending: pending}
	v, ok := p.parse()
	if !ok || p.pos != len(p.src) {
		return 0, false
	}
	return v, true
}

func (e *spellExprEnv) resolveVar(name string) (float64, bool) {
	if v, ok := e.resolved[name]; ok {
		return v, true
	}
	if e.resolving[name] {
		return 0, false
	}
	raw, ok := e.defs[name]
	if !ok {
		return 0, false
	}
	e.resolving[name] = true
	defer delete(e.resolving, name)
	pending := map[string]spellVarUse{}
	p := &spellExprParser{src: raw, env: e, pending: pending}
	v, ok := p.parse()
	if !ok || p.pos != len(p.src) {
		return 0, false
	}
	e.resolved[name] = v
	// Mark referenced variables as used with the same default-condition note.
	e.usedVars[name] = spellVarUse{value: v, defaultBranch: true}
	for n, u := range pending {
		e.usedVars[n] = u
	}
	return v, true
}

// spellExprParser is a tiny recursive-descent arithmetic evaluator for the
// WoW client tooltip expression subset: numbers, + - * /, parentheses,
// $mN/$MN, $sN, $<name>, and $?cond[true][false] conditionals (default
// false branch for sNNNNN knows-spell and aNNNNN active-aura conditions).
type spellExprParser struct {
	src              string
	pos              int
	env              *spellExprEnv
	pending          map[string]spellVarUse
	sawDefaultBranch bool
}

func (p *spellExprParser) skipSpace() {
	for p.pos < len(p.src) && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t' || p.src[p.pos] == '\n' || p.src[p.pos] == '\r') {
		p.pos++
	}
}

func (p *spellExprParser) parse() (float64, bool) {
	return p.parseAdd()
}

func (p *spellExprParser) parseAdd() (float64, bool) {
	v, ok := p.parseMul()
	if !ok {
		return 0, false
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.src) {
			return v, true
		}
		op := p.src[p.pos]
		if op == '$' && p.pos+1 < len(p.src) && (p.src[p.pos+1] == '+' || p.src[p.pos+1] == '-') {
			op = p.src[p.pos+1]
			p.pos++
		}
		if op != '+' && op != '-' {
			return v, true
		}
		p.pos++
		rhs, ok := p.parseMul()
		if !ok {
			return 0, false
		}
		if op == '+' {
			v += rhs
		} else {
			v -= rhs
		}
	}
}

func (p *spellExprParser) parseMul() (float64, bool) {
	v, ok := p.parseFactor()
	if !ok {
		return 0, false
	}
	for {
		p.skipSpace()
		if p.pos >= len(p.src) {
			return v, true
		}
		op := p.src[p.pos]
		if op == '$' && p.pos+1 < len(p.src) && (p.src[p.pos+1] == '*' || p.src[p.pos+1] == '/') {
			op = p.src[p.pos+1]
			p.pos++
		}
		if op != '*' && op != '/' {
			return v, true
		}
		p.pos++
		rhs, ok := p.parseFactor()
		if !ok || (op == '/' && rhs == 0) {
			return 0, false
		}
		if op == '*' {
			v *= rhs
		} else {
			v /= rhs
		}
	}
}

func (p *spellExprParser) parseFactor() (float64, bool) {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return 0, false
	}
	if p.src[p.pos] == '-' {
		p.pos++
		v, ok := p.parseFactor()
		if !ok {
			return 0, false
		}
		return -v, true
	}
	if p.src[p.pos] == '+' {
		p.pos++
		return p.parseFactor()
	}
	return p.parsePrimary()
}

func (p *spellExprParser) parsePrimary() (float64, bool) {
	p.skipSpace()
	if p.pos >= len(p.src) {
		return 0, false
	}
	ch := p.src[p.pos]
	if ch == '(' {
		p.pos++
		v, ok := p.parseAdd()
		if !ok {
			return 0, false
		}
		p.skipSpace()
		if p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return 0, false
		}
		p.pos++
		return v, true
	}
	if ch == '$' {
		return p.parseDollar()
	}
	if (ch >= '0' && ch <= '9') || ch == '.' {
		start := p.pos
		for p.pos < len(p.src) && ((p.src[p.pos] >= '0' && p.src[p.pos] <= '9') || p.src[p.pos] == '.') {
			p.pos++
		}
		v, err := strconv.ParseFloat(p.src[start:p.pos], 64)
		if err != nil {
			return 0, false
		}
		return v, true
	}
	return 0, false
}

func (p *spellExprParser) parseDollar() (float64, bool) {
	if p.pos+1 >= len(p.src) {
		return 0, false
	}
	next := p.src[p.pos+1]
	switch {
	case next == '{':
		// ${...} group inside an expression.
		p.pos += 2
		start := p.pos
		depth := 1
		for p.pos < len(p.src) && depth > 0 {
			if p.pos+1 < len(p.src) && p.src[p.pos] == '$' && p.src[p.pos+1] == '{' {
				depth++
				p.pos += 2
				continue
			}
			if p.src[p.pos] == '}' {
				depth--
				if depth == 0 {
					break
				}
			}
			p.pos++
		}
		if depth != 0 {
			return 0, false
		}
		inner := p.src[start:p.pos]
		p.pos++ // consume }
		sub := &spellExprParser{src: inner, env: p.env, pending: p.pending}
		v, ok := sub.parse()
		if !ok || sub.pos != len(sub.src) {
			return 0, false
		}
		if sub.sawDefaultBranch {
			p.sawDefaultBranch = true
		}
		return v, true
	case next == '<':
		end := strings.IndexByte(p.src[p.pos+2:], '>')
		if end < 0 {
			return 0, false
		}
		name := strings.TrimSpace(p.src[p.pos+2 : p.pos+2+end])
		p.pos = p.pos + 2 + end + 1
		if !isSpellVarName(name) {
			return 0, false
		}
		v, ok := p.env.resolveVar(name)
		if !ok {
			return 0, false
		}
		p.pending[name] = spellVarUse{value: v, defaultBranch: true}
		return v, true
	case next == '?':
		return p.parseConditional()
	case next == 'm' || next == 'M' || next == 's' || next == 'w' || next == 'W':
		letter := next
		dollarStart := p.pos
		p.pos += 2
		start := p.pos
		for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
			p.pos++
		}
		if p.pos == start {
			return 0, false
		}
		n, err := strconv.Atoi(p.src[start:p.pos])
		if err != nil || n < 1 {
			return 0, false
		}
		tok := p.src[dollarStart:p.pos]
		rows := p.env.effects[n-1]
		if letter == 's' || letter == 'w' || letter == 'W' {
			val, ok := agreedBaseValue(rows)
			if !ok {
				return 0, false
			}
			p.env.recordS(tok, n-1, val)
			return val.abs, true
		}
		rng, ok := agreedBaseRange(rows)
		if !ok {
			return 0, false
		}
		p.env.recordRange(tok, n-1, rng)
		if letter == 'm' {
			return rng.min, true
		}
		return rng.max, true
	case next == 'd':
		// $d inside arithmetic: not evaluated here.
		return 0, false
	default:
		// $PL, $18769m1 (cross-spell), etc: unresolved.
		return 0, false
	}
}

// parseConditional handles `$?cond[true][false]`. Only knows-spell (`sNNNNN`)
// and active-aura (`aNNNNN`) conditions are recognized; both evaluate to their
// FALSE branch under the default no-buff/no-known-talent condition. Any other
// condition (e.g. $PL comparisons) is unresolved.
func (p *spellExprParser) parseConditional() (float64, bool) {
	p.pos += 2 // consume $?
	condStart := p.pos
	for p.pos < len(p.src) && p.src[p.pos] != '[' {
		p.pos++
	}
	if p.pos >= len(p.src) {
		return 0, false
	}
	cond := strings.TrimSpace(p.src[condStart:p.pos])
	group1, ok := p.readBracketGroup()
	if !ok {
		return 0, false
	}
	_ = group1
	// Optional second bracket group = false branch.
	if p.pos < len(p.src) && p.src[p.pos] == '[' {
		group2, ok := p.readBracketGroup()
		if !ok {
			return 0, false
		}
		if !isDefaultFalseCondition(cond) {
			return 0, false
		}
		p.sawDefaultBranch = true
		return p.evalGroup(group2)
	}
	// Single-branch conditional has no false-branch value.
	return 0, false
}

func isDefaultFalseCondition(cond string) bool {
	if len(cond) < 2 {
		return false
	}
	if cond[0] != 's' && cond[0] != 'a' {
		return false
	}
	for i := 1; i < len(cond); i++ {
		if cond[i] < '0' || cond[i] > '9' {
			return false
		}
	}
	return true
}

func (p *spellExprParser) readBracketGroup() (string, bool) {
	if p.pos >= len(p.src) || p.src[p.pos] != '[' {
		return "", false
	}
	p.pos++
	start := p.pos
	depth := 1
	for p.pos < len(p.src) && depth > 0 {
		switch p.src[p.pos] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				s := p.src[start:p.pos]
				p.pos++
				return s, true
			}
		}
		p.pos++
	}
	return "", false
}

func (p *spellExprParser) evalGroup(g string) (float64, bool) {
	g = strings.TrimSpace(g)
	if g == "" {
		return 0, false
	}
	sub := &spellExprParser{src: g, env: p.env, pending: p.pending}
	v, ok := sub.parse()
	if !ok || sub.pos != len(sub.src) {
		return 0, false
	}
	if sub.sawDefaultBranch {
		p.sawDefaultBranch = true
	}
	return v, true
}

// --- One-time in-memory spell token cache (no per-render SQL) ---

var (
	spellBaseCacheOnce sync.Once
	spellBaseCache     map[string]SpellTokenInput
)

type spellBaseEffectsCtxKey struct{}
type spellTokenInputCtxKey struct{}

// WithSpellBaseEffectsForTest injects per-spell effect rows for hermetic tests.
// Contexts injected this way carry effect rows only (no duration/variables), so
// legacy placeholder expectations keep holding.
func WithSpellBaseEffectsForTest(ctx context.Context, byID map[string][]EffectBaseValue) context.Context {
	return context.WithValue(ctx, spellBaseEffectsCtxKey{}, byID)
}

// WithSpellTokenInputForTest injects full token inputs (effects + duration +
// SpellDescriptionVariables text) for hermetic tests.
func WithSpellTokenInputForTest(ctx context.Context, byID map[string]SpellTokenInput) context.Context {
	return context.WithValue(ctx, spellTokenInputCtxKey{}, byID)
}

// SpellBaseEffectsForID returns preloaded difficulty-0 EffectBaseValue rows for
// a spell ID (keyed by decimal entity id). Rows are loaded once per process from
// the pinned client export read-only and cached in memory; the sqlite handle is
// closed immediately after the single bulk read. Missing/unreadable DB returns nil
// so the formatter degrades to honest house placeholders.
func SpellBaseEffectsForID(id string) []EffectBaseValue {
	return SpellTokenInputForID(id).Effects
}

// SpellTokenInputForID returns the cached pinned client token inputs for a
// spell ID (SpellEffect rows with Variance, SpellDuration via SpellMisc, and the
// SpellDescriptionVariables text).
func SpellTokenInputForID(id string) SpellTokenInput {
	spellBaseCacheOnce.Do(func() {
		path := strings.TrimSpace(os.Getenv("NOTTHOTT_SPELL_BASE_SQLITE"))
		if path == "" {
			path = defaultSpellBaseDBPath
		}
		spellBaseCache = loadSpellTokenInputsFromSQLite(path)
	})
	if in, ok := spellBaseCache[id]; ok {
		return in
	}
	return SpellTokenInput{}
}

// ComputeSpellDescriptionForID formats one spell description using the cached
// pinned client inputs for that spell ID (used by the API record/compare/ask
// paths so page and API text match).
func ComputeSpellDescriptionForID(id string, raw string) SpellBaseResult {
	in := SpellTokenInputForID(id)
	return ComputeSpellTokens(raw, in.Effects, in.tokenContext())
}

func loadSpellTokenInputsFromSQLite(path string) map[string]SpellTokenInput {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return nil
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.Query(`SELECT SpellID, EffectIndex, EffectBasePointsF, Variance, COALESCE(ScalingClass, 0)
		FROM SpellEffect WHERE DifficultyID = 0`)
	if err != nil {
		return nil
	}
	out := make(map[string]SpellTokenInput)
	for rows.Next() {
		var sid, idx, scaling int64
		var base, variance sql.NullFloat64
		if err := rows.Scan(&sid, &idx, &base, &variance, &scaling); err != nil {
			rows.Close()
			return nil
		}
		key := strconv.FormatInt(sid, 10)
		in := out[key]
		in.Effects = append(in.Effects, EffectBaseValue{
			EffectIndex:  int(idx),
			BasePoints:   base.Float64,
			Variance:     variance.Float64,
			HasVariance:  variance.Valid,
			ScalingClass: int(scaling),
			HasValue:     base.Valid,
		})
		out[key] = in
	}
	rows.Close()
	if rows.Err() != nil {
		return nil
	}

	// SpellDuration via SpellMisc.DurationIndex (DifficultyID=0, first row per
	// spell deterministically). Duration <= 0 is the no-duration sentinel and
	// stays unheld (placeholder), never "0 sec".
	if drows, derr := db.Query(`SELECT sm.SpellID, sd.Duration
		FROM SpellMisc sm JOIN SpellDuration sd ON sd.ID = sm.DurationIndex
		WHERE sm.DifficultyID = 0 AND sm.DurationIndex <> 0
		ORDER BY sm.SpellID, sm.ID`); derr == nil {
		seen := map[int64]bool{}
		for drows.Next() {
			var sid int64
			var dur sql.NullInt64
			if err := drows.Scan(&sid, &dur); err != nil {
				drows.Close()
				return nil
			}
			if seen[sid] {
				continue
			}
			seen[sid] = true
			if dur.Valid && dur.Int64 > 0 {
				v := dur.Int64
				key := strconv.FormatInt(sid, 10)
				in := out[key]
				in.DurationMS = &v
				out[key] = in
			}
		}
		drows.Close()
	}

	// SpellXDescriptionVariables -> SpellDescriptionVariables.Variables (first
	// mapping per spell deterministically).
	if vrows, verr := db.Query(`SELECT x.SpellID, v.Variables
		FROM SpellXDescriptionVariables x
		JOIN SpellDescriptionVariables v ON v.ID = x.SpellDescriptionVariablesID
		ORDER BY x.SpellID, x.ID`); verr == nil {
		seen := map[int64]bool{}
		for vrows.Next() {
			var sid int64
			var vars sql.NullString
			if err := vrows.Scan(&sid, &vars); err != nil {
				vrows.Close()
				return nil
			}
			if seen[sid] {
				continue
			}
			seen[sid] = true
			if vars.Valid && vars.String != "" {
				key := strconv.FormatInt(sid, 10)
				in := out[key]
				in.VariablesRaw = vars.String
				out[key] = in
			}
		}
		vrows.Close()
	}
	return out
}

// spellTokenInputForDetail resolves token inputs for handleDetail without letting
// hermetic WithQuerier unit tests accidentally read host sqlite data.
func spellTokenInputForDetail(ctx context.Context, rawID string) SpellTokenInput {
	if byID, ok := ctx.Value(spellBaseEffectsCtxKey{}).(map[string][]EffectBaseValue); ok {
		return SpellTokenInput{Effects: byID[rawID]}
	}
	if byID, ok := ctx.Value(spellTokenInputCtxKey{}).(map[string]SpellTokenInput); ok {
		return byID[rawID]
	}
	if _, custom := getQuerier(ctx); custom {
		return SpellTokenInput{}
	}
	return SpellTokenInputForID(rawID)
}

// spellBaseEffectsForDetail keeps the legacy helper name used by older tests.
func spellBaseEffectsForDetail(ctx context.Context, rawID string) []EffectBaseValue {
	return spellTokenInputForDetail(ctx, rawID).Effects
}
