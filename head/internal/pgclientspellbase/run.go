// Package pgclientspellbase holds the offline Vault ingest and pure
// Ledger derivation for client spell base facts. The projection in this
// file is pure Go over Vault rows: it performs no file or database I/O.
package pgclientspellbase

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Origin and pin constants for the client spell base Vault origin.
const (
	OriginKey          = "client-db2-spell-base"
	DefaultSQLitePath  = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	PinnedSQLiteSHA256 = "88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad"
	TargetBuild        = "1.60.1.71619"
	ParserVersion      = "spell-base-v1"
	ProdDBName         = "oracle_v3_gqfill_f882c777"
)

// RecordKinds is the exact set of Vault record kinds for this origin.
var RecordKinds = []string{
	"Spell",
	"SpellName",
	"SpellMisc",
	"SpellCastTimes",
	"SpellRange",
	"SpellDuration",
	"SpellCooldowns",
}

// VaultRow is one decoded source_records row.
type VaultRow struct {
	RecordKind string
	RecordKey  string
	Payload    map[string]any
}

// AssertionOut is one derived Ledger statement_assertion (without origin,
// snapshot, or serial identity, which the apply step supplies).
type AssertionOut struct {
	Kind         string
	EntityID     string
	Property     string
	ValueJSON    []byte
	Rank         string
	Layer        string
	Source       string
	SourceCommit *string
	TargetBuild  string
}

func intField(m map[string]any, key string) (int64, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return 0, false
	}
	switch t := v.(type) {
	case int64:
		return t, true
	case int:
		return int64(t), true
	case int32:
		return int64(t), true
	case float64:
		return int64(t), true
	case float32:
		return int64(t), true
	case json.Number:
		n, err := t.Int64()
		if err != nil {
			f, ferr := t.Float64()
			if ferr != nil {
				return 0, false
			}
			return int64(f), true
		}
		return n, true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

func floatField(m map[string]any, key string) (float64, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return 0, false
	}
	switch t := v.(type) {
	case float64:
		return t, true
	case float32:
		return float64(t), true
	case int64:
		return float64(t), true
	case int:
		return float64(t), true
	case int32:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return 0, false
		}
		return f, true
	default:
		return 0, false
	}
}

func strField(m map[string]any, key string) (string, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return "", false
	}
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	return s, true
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		// Strings, int64s, and float64s used here never fail to marshal.
		panic(err)
	}
	return b
}

func emit(out []AssertionOut, spellID int64, property string, value any, source string) []AssertionOut {
	return append(out, AssertionOut{
		Kind:        "spell",
		EntityID:    strconv.FormatInt(spellID, 10),
		Property:    property,
		ValueJSON:   mustJSON(value),
		Rank:        "preferred",
		Layer:       "client",
		Source:      source,
		TargetBuild: TargetBuild,
	})
}

type miscRow struct {
	id           int64
	spellID      int64
	hasSpellID   bool
	castingIndex int64
	hasCasting   bool
	durationIdx  int64
	hasDuration  bool
	rangeIdx     int64
	hasRange     bool
}

type cooldownRow struct {
	id            int64
	spellID       int64
	hasSpellID    bool
	recovery      int64
	hasRecovery   bool
	startRecovery int64
	hasStart      bool
}

// BuildAssertions derives Ledger assertions from Vault rows. It mirrors the
// client spell pipeline Load and base-facts rules exactly.
func BuildAssertions(rows []VaultRow) ([]AssertionOut, error) {
	known := make(map[string]bool, len(RecordKinds))
	for _, k := range RecordKinds {
		known[k] = true
	}
	// Universe plus lookup tables, built in one pass.
	byID := make(map[int64]bool)
	castTimes := make(map[int64]int64)
	durations := make(map[int64]int64)
	type rng struct {
		min *float64
		max *float64
	}
	ranges := make(map[int64]rng)
	iconMax := make(map[int64]int64)
	var miscs []miscRow
	var cooldowns []cooldownRow

	parseID := func(r VaultRow) (int64, error) {
		id, ok := intField(r.Payload, "ID")
		if !ok {
			return 0, fmt.Errorf("vault row %s/%s: malformed or missing ID %v", r.RecordKind, r.RecordKey, r.Payload["ID"])
		}
		return id, nil
	}

	for _, r := range rows {
		if !known[r.RecordKind] {
			continue
		}
		id, err := parseID(r)
		if err != nil {
			return nil, err
		}
		switch r.RecordKind {
		case "Spell", "SpellName":
			byID[id] = true
		case "SpellCastTimes":
			if base, ok := intField(r.Payload, "Base"); ok {
				castTimes[id] = base
			}
		case "SpellDuration":
			if dur, ok := intField(r.Payload, "Duration"); ok {
				durations[id] = dur
			}
		case "SpellRange":
			entry := rng{}
			if mn, ok := floatField(r.Payload, "RangeMin_0"); ok {
				v := mn
				entry.min = &v
			}
			if mx, ok := floatField(r.Payload, "RangeMax_0"); ok {
				v := mx
				entry.max = &v
			}
			ranges[id] = entry
		case "SpellMisc":
			spellID, hasSpell := intField(r.Payload, "SpellID")
			mr := miscRow{id: id, spellID: spellID, hasSpellID: hasSpell}
			mr.castingIndex, mr.hasCasting = intField(r.Payload, "CastingTimeIndex")
			mr.durationIdx, mr.hasDuration = intField(r.Payload, "DurationIndex")
			mr.rangeIdx, mr.hasRange = intField(r.Payload, "RangeIndex")
			miscs = append(miscs, mr)
			if icon, ok := intField(r.Payload, "SpellIconFileDataID"); ok && hasSpell {
				if cur, exists := iconMax[spellID]; !exists || icon > cur {
					iconMax[spellID] = icon
				}
			}
		case "SpellCooldowns":
			spellID, hasSpell := intField(r.Payload, "SpellID")
			cr := cooldownRow{id: id, spellID: spellID, hasSpellID: hasSpell}
			cr.recovery, cr.hasRecovery = intField(r.Payload, "RecoveryTime")
			cr.startRecovery, cr.hasStart = intField(r.Payload, "StartRecoveryTime")
			cooldowns = append(cooldowns, cr)
		}
	}

	var out []AssertionOut

	// Text facts from Spell and SpellName.
	for _, r := range rows {
		switch r.RecordKind {
		case "Spell":
			id, err := parseID(r)
			if err != nil {
				return nil, err
			}
			if !byID[id] {
				continue
			}
			if s, ok := strField(r.Payload, "NameSubtext_lang"); ok {
				out = emit(out, id, "subtext", s, "client:Spell.NameSubtext_lang")
			}
			if s, ok := strField(r.Payload, "Description_lang"); ok {
				out = emit(out, id, "description", s, "client:Spell.Description_lang")
			}
			if s, ok := strField(r.Payload, "AuraDescription_lang"); ok {
				out = emit(out, id, "aura_description", s, "client:Spell.AuraDescription_lang")
			}
		case "SpellName":
			id, err := parseID(r)
			if err != nil {
				return nil, err
			}
			if !byID[id] {
				continue
			}
			if s, ok := strField(r.Payload, "Name_lang"); ok {
				out = emit(out, id, "name", s, "client:SpellName.Name_lang")
			}
		}
	}

	// icon_id: numeric MAX per SpellID.
	for spellID, icon := range iconMax {
		if byID[spellID] {
			out = emit(out, spellID, "icon_id", icon, "client:SpellMisc.SpellIconFileDataID")
		}
	}

	// Base facts: DifficultyID == 0 SpellMisc rows, first per SpellID in
	// (SpellID, ID) order. DifficultyID is checked against the payload of
	// each misc row; rows are kept alongside their payload-derived fields.
	diffZeroMisc := make([]miscRow, 0)
	{
		idx := 0
		for _, r := range rows {
			if r.RecordKind != "SpellMisc" {
				continue
			}
			diff, ok := intField(r.Payload, "DifficultyID")
			if ok && diff == 0 {
				diffZeroMisc = append(diffZeroMisc, miscs[idx])
			}
			idx++
		}
	}
	sort.Slice(diffZeroMisc, func(i, j int) bool {
		if diffZeroMisc[i].spellID != diffZeroMisc[j].spellID {
			return diffZeroMisc[i].spellID < diffZeroMisc[j].spellID
		}
		return diffZeroMisc[i].id < diffZeroMisc[j].id
	})
	seenMisc := make(map[int64]bool)
	for _, mr := range diffZeroMisc {
		if !mr.hasSpellID || seenMisc[mr.spellID] {
			continue
		}
		seenMisc[mr.spellID] = true
		if !byID[mr.spellID] {
			continue
		}
		if mr.hasCasting && mr.castingIndex != 0 {
			if base, ok := castTimes[mr.castingIndex]; ok {
				out = emit(out, mr.spellID, "cast_time_ms", base, "client:SpellCastTimes.Base")
			}
		}
		if mr.hasDuration && mr.durationIdx != 0 {
			if dur, ok := durations[mr.durationIdx]; ok {
				out = emit(out, mr.spellID, "duration_ms", dur, "client:SpellDuration.Duration")
			}
		}
		if mr.hasRange && mr.rangeIdx != 0 {
			if entry, ok := ranges[mr.rangeIdx]; ok {
				if entry.min != nil {
					out = emit(out, mr.spellID, "range_min_yards", *entry.min, "client:SpellRange.RangeMin_0")
				}
				if entry.max != nil {
					out = emit(out, mr.spellID, "range_max_yards", *entry.max, "client:SpellRange.RangeMax_0")
				}
			}
		}
	}

	// Cooldown facts: DifficultyID == 0, first per SpellID in (SpellID, ID).
	diffZeroCooldown := make([]cooldownRow, 0)
	{
		idx := 0
		for _, r := range rows {
			if r.RecordKind != "SpellCooldowns" {
				continue
			}
			diff, ok := intField(r.Payload, "DifficultyID")
			if ok && diff == 0 {
				diffZeroCooldown = append(diffZeroCooldown, cooldowns[idx])
			}
			idx++
		}
	}
	sort.Slice(diffZeroCooldown, func(i, j int) bool {
		if diffZeroCooldown[i].spellID != diffZeroCooldown[j].spellID {
			return diffZeroCooldown[i].spellID < diffZeroCooldown[j].spellID
		}
		return diffZeroCooldown[i].id < diffZeroCooldown[j].id
	})
	seenCD := make(map[int64]bool)
	for _, cr := range diffZeroCooldown {
		if !cr.hasSpellID || seenCD[cr.spellID] {
			continue
		}
		seenCD[cr.spellID] = true
		if !byID[cr.spellID] {
			continue
		}
		if cr.hasRecovery {
			out = emit(out, cr.spellID, "cooldown_ms", cr.recovery, "client:SpellCooldowns.RecoveryTime")
		}
		if cr.hasStart {
			out = emit(out, cr.spellID, "gcd_ms", cr.startRecovery, "client:SpellCooldowns.StartRecoveryTime")
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].Property != out[j].Property {
			return out[i].Property < out[j].Property
		}
		ai, _ := strconv.ParseInt(out[i].EntityID, 10, 64)
		aj, _ := strconv.ParseInt(out[j].EntityID, 10, 64)
		if ai != aj {
			return ai < aj
		}
		return out[i].EntityID < out[j].EntityID
	})
	return out, nil
}

// AssertionDigest hashes the assertions in their given (sorted) order.
func AssertionDigest(assertions []AssertionOut) string {
	h := sha256.New()
	for _, a := range assertions {
		fmt.Fprintf(h, "%s\x1f%s\x1f%s\n", a.Property, a.EntityID, string(a.ValueJSON))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// CountsByProperty returns assertion counts keyed by property.
func CountsByProperty(assertions []AssertionOut) map[string]int {
	m := make(map[string]int)
	for _, a := range assertions {
		m[a.Property]++
	}
	return m
}
