package pgoraclecheck

import (
	"bytes"
	"encoding/json"
	"math/big"
	"strings"
)

// winnerCandidate mirrors one candidate row of public.statements used by
// runMatParityCheck's expected-winner selection. Weights are computed once per
// candidate from the decoded JSON type (never float64-collapsed) and follow
// migration 001's row_number() ORDER BY keys in exact order:
//  1. blank-string weight ASC (JSON string with btrim == ” -> 1, else 0);
//  2. malformed/inverted npc.level weight ASC (1 for non-array, length != 2,
//     non-number elements, or min > max; otherwise 0);
//  3. rank DESC (text comparison: 'preferred' > 'normal' > 'deprecated');
//  4. guid ASC.
type winnerCandidate struct {
	guid, rank, valText, layer string
	blankWeight                int
	npcLevelWeight             int
}

func decodeWinnerValueJSON(valText string) (any, bool) {
	dec := json.NewDecoder(bytes.NewReader([]byte(valText)))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	return v, true
}

// winnerBlankStringWeight matches SQL:
// CASE WHEN jsonb_typeof(value_json) = 'string' AND btrim(value_json #>> '{}') = ” THEN 1 ELSE 0 END
// PostgreSQL btrim(text) trims only ASCII space characters by default.
func winnerBlankStringWeight(v any) int {
	if s, ok := v.(string); ok && strings.Trim(s, " ") == "" {
		return 1
	}
	return 0
}

// winnerNPCLevelWeight mirrors 001's short-circuiting npc.level validity CASE.
func winnerNPCLevelWeight(kind, property string, v any) int {
	if kind != "npc" || property != "level" {
		return 0
	}
	arr, ok := v.([]any)
	if !ok || len(arr) != 2 {
		return 1
	}
	n0, ok0 := arr[0].(json.Number)
	n1, ok1 := arr[1].(json.Number)
	if !ok0 || !ok1 {
		return 1
	}
	r0, ok0 := new(big.Rat).SetString(n0.String())
	r1, ok1 := new(big.Rat).SetString(n1.String())
	if !ok0 || !ok1 {
		return 1
	}
	if r0.Cmp(r1) > 0 {
		return 1
	}
	return 0
}

func newWinnerCandidate(kind, property, guid, rank, valText, layer string) winnerCandidate {
	v, ok := decodeWinnerValueJSON(valText)
	c := winnerCandidate{guid: guid, rank: rank, valText: valText, layer: layer}
	if ok {
		c.blankWeight = winnerBlankStringWeight(v)
		c.npcLevelWeight = winnerNPCLevelWeight(kind, property, v)
	}
	return c
}

// materializeWinnerValueText mirrors 001's outer post-selection value projection:
// for property == "name" and a JSON string value, emit to_jsonb(btrim(value_json #>> '{}')).
// PostgreSQL btrim(text) trims ASCII space (' ') ONLY by default, so use
// strings.Trim(s, " ") — NEVER strings.TrimSpace, which would also strip tabs,
// newlines and non-ASCII unicode whitespace unlike PG btrim. All other properties
// and non-string JSON values (null, numbers, arrays, objects) are returned unchanged.
func materializeWinnerValueText(property, valText string) string {
	if property != "name" {
		return valText
	}
	v, ok := decodeWinnerValueJSON(valText)
	if !ok {
		return valText
	}
	s, ok := v.(string)
	if !ok {
		return valText
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(strings.Trim(s, " ")); err != nil {
		return valText
	}
	return strings.TrimSuffix(buf.String(), "\n")
}

// winnerMatValueMatches reports whether a materialized value_json::text equals the
// expected post-winner value. JSON strings compare by decoded string value so
// jsonb::text escaping/spacing differences never cause false mismatches.
func winnerMatValueMatches(property, expectedValText, matValText string) bool {
	if expectedValText == matValText {
		return true
	}
	if property != "name" {
		return false
	}
	ev, eok := decodeWinnerValueJSON(expectedValText)
	mv, mok := decodeWinnerValueJSON(matValText)
	es, esok := ev.(string)
	ms, msok := mv.(string)
	return eok && mok && esok && msok && es == ms
}

// winnerCandidateExcluded mirrors 001's negative quest.money source filter:
// kind='quest' AND property='money' AND JSON number < 0.
func winnerCandidateExcluded(kind, property, valText string) bool {
	if kind != "quest" || property != "money" {
		return false
	}
	v, ok := decodeWinnerValueJSON(valText)
	if !ok {
		return false
	}
	n, ok := v.(json.Number)
	if !ok {
		return false
	}
	r, ok := new(big.Rat).SetString(n.String())
	return ok && r.Sign() < 0
}

func winnerCandidateLess(a, b winnerCandidate) bool {
	if a.blankWeight != b.blankWeight {
		return a.blankWeight < b.blankWeight
	}
	if a.npcLevelWeight != b.npcLevelWeight {
		return a.npcLevelWeight < b.npcLevelWeight
	}
	if a.rank != b.rank {
		return a.rank > b.rank
	}
	return strings.Compare(a.guid, b.guid) < 0
}
