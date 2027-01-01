package pgsidecar

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Origin key constants (full strings).
const (
	OriginSpellClassOptions = "client-db2-spell-class-options"
	OriginSpellLevels       = "client-db2-spell-levels"
	OriginItemSparseFaction = "client-db2-item-sparse-faction"
	OriginSpellRankForever  = "client-db2-spell-rank-forever"
	OriginSpellRankClassic  = "client-db2-spell-rank-classic"
	ParserVersionWave2      = "wave2-dict-v1"
	ClientBuildForever      = "1.60.1.71619"
	ClientBuildClassic      = "1.15.9.71313"
)

// SidecarSpec is a declarative projection from Vault records to one table.
type SidecarSpec struct {
	RecipeKey       string
	Name            string // table name (without schema)
	OriginKeys      []string
	VaultRecordKind string
	Columns         []string // columns after origin_key, snapshot_id
	SortColumn      string
}

// Specs lists the five Wave 2 projections in deterministic order.
var Specs = []SidecarSpec{
	{
		RecipeKey: "spell_class_options", Name: "pg_spell_class_options",
		OriginKeys: []string{OriginSpellClassOptions}, VaultRecordKind: "db2_spell_class_options",
		Columns:    []string{"row_id", "spell_id", "spell_class_set", "mask_0", "mask_1", "mask_2", "mask_3"},
		SortColumn: "row_id",
	},
	{
		RecipeKey: "spell_level", Name: "pg_spell_level",
		OriginKeys: []string{OriginSpellLevels}, VaultRecordKind: "db2_spell_level",
		Columns:    []string{"row_id", "spell_id", "spell_level", "base_level", "max_level", "difficulty_id"},
		SortColumn: "row_id",
	},
	{
		RecipeKey: "item_sparse_faction", Name: "pg_item_sparse_faction",
		OriginKeys: []string{OriginItemSparseFaction}, VaultRecordKind: "db2_item_sparse_faction",
		Columns:    []string{"item_id", "min_faction_id", "min_reputation"},
		SortColumn: "item_id",
	},
	{
		RecipeKey: "spell_rank_base", Name: "pg_spell_rank_base",
		OriginKeys: []string{OriginSpellRankForever, OriginSpellRankClassic}, VaultRecordKind: "db2_spell_rank_base",
		Columns:    []string{"spell_id", "name", "subtext", "spell_level"},
		SortColumn: "spell_id",
	},
	{
		RecipeKey: "spell_rank_effect", Name: "pg_spell_rank_effect",
		OriginKeys: []string{OriginSpellRankForever, OriginSpellRankClassic}, VaultRecordKind: "db2_spell_rank_effect",
		Columns:    []string{"source_pk", "spell_id", "effect", "effect_index", "base_val", "second_val", "die_sides", "coef"},
		SortColumn: "source_pk",
	},
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case float64:
		return int64(n), true
	case float32:
		return int64(n), true
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case string:
		i, err := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return i, err == nil
	default:
		return 0, false
	}
}

func toFloat64(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	case int32:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

func reqInt(payload map[string]any, key string) (int64, error) {
	v, ok := payload[key]
	if !ok || v == nil {
		return 0, fmt.Errorf("missing required key %q", key)
	}
	n, ok := toInt64(v)
	if !ok {
		return 0, fmt.Errorf("key %q is not an integer: %v", key, v)
	}
	return n, nil
}

func optInt(payload map[string]any, key string, fallback int64) int64 {
	v, ok := payload[key]
	if !ok || v == nil {
		return fallback
	}
	n, ok := toInt64(v)
	if !ok {
		return fallback
	}
	return n
}

func optString(payload map[string]any, key string) string {
	v, ok := payload[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func nullableFloat(payload map[string]any, key string) any {
	v, ok := payload[key]
	if !ok || v == nil {
		return nil
	}
	f, ok := toFloat64(v)
	if !ok {
		return nil
	}
	return f
}

func nullableInt(payload map[string]any, key string) any {
	v, ok := payload[key]
	if !ok || v == nil {
		return nil
	}
	n, ok := toInt64(v)
	if !ok {
		return nil
	}
	return n
}

func parseKeyInt(recordKey string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(recordKey), 10, 64)
	return n
}

// ExtractRow converts one Vault payload into sidecar column values aligned
// with spec.Columns (excluding origin_key and snapshot_id).
func ExtractRow(spec SidecarSpec, recordKey string, payload map[string]any) ([]any, error) {
	if payload == nil {
		payload = map[string]any{}
	}
	switch spec.Name {
	case "pg_spell_class_options":
		rowID := optInt(payload, "id", parseKeyInt(recordKey))
		vals := make([]any, 0, len(spec.Columns))
		vals = append(vals, rowID)
		for _, k := range []string{"spell_id", "spell_class_set", "mask_0", "mask_1", "mask_2", "mask_3"} {
			n, err := reqInt(payload, k)
			if err != nil {
				// Masks coalesce to 0; other required fields do not.
				if strings.HasPrefix(k, "mask_") {
					vals = append(vals, int64(0))
					continue
				}
				return nil, fmt.Errorf("%s %s: %w", spec.Name, recordKey, err)
			}
			vals = append(vals, n)
		}
		return vals, nil
	case "pg_spell_level":
		rowID := optInt(payload, "id", parseKeyInt(recordKey))
		vals := []any{rowID}
		for _, k := range []string{"spell_id", "spell_level", "base_level", "max_level", "difficulty_id"} {
			n, err := reqInt(payload, k)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", spec.Name, recordKey, err)
			}
			vals = append(vals, n)
		}
		return vals, nil
	case "pg_item_sparse_faction":
		itemID := optInt(payload, "id", parseKeyInt(recordKey))
		vals := []any{itemID}
		for _, k := range []string{"min_faction_id", "min_reputation"} {
			n, err := reqInt(payload, k)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", spec.Name, recordKey, err)
			}
			vals = append(vals, n)
		}
		return vals, nil
	case "pg_spell_rank_base":
		spellID := optInt(payload, "spell_id", parseKeyInt(recordKey))
		return []any{spellID, optString(payload, "name"), optString(payload, "subtext"), optInt(payload, "spell_level", 0)}, nil
	case "pg_spell_rank_effect":
		sourcePK := optInt(payload, "row_id", 0)
		if sourcePK == 0 {
			if _, n, ok := strings.Cut(recordKey, ":"); ok {
				// record_key is spellID:effectIndex:rowID; take last part.
				parts := strings.Split(recordKey, ":")
				_ = n
				if len(parts) == 3 {
					sourcePK = parseKeyInt(parts[2])
				}
			}
		}
		spellID, err := reqInt(payload, "spell_id")
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", spec.Name, recordKey, err)
		}
		effect, err := reqInt(payload, "effect")
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", spec.Name, recordKey, err)
		}
		effectIndex, err := reqInt(payload, "effect_index")
		if err != nil {
			return nil, fmt.Errorf("%s %s: %w", spec.Name, recordKey, err)
		}
		return []any{sourcePK, spellID, effect, effectIndex,
			nullableFloat(payload, "base_val"), nullableFloat(payload, "second_val"),
			nullableInt(payload, "die_sides"), nullableFloat(payload, "coef")}, nil
	default:
		return nil, fmt.Errorf("unknown sidecar spec %q", spec.Name)
	}
}

func sortIndex(spec SidecarSpec) int {
	for i, c := range spec.Columns {
		if c == spec.SortColumn {
			return i
		}
	}
	return 0
}

// SortRows sorts extracted rows numerically by the spec sort column, with
// full JSON as a deterministic tie-breaker.
func SortRows(spec SidecarSpec, rows [][]any) {
	idx := sortIndex(spec)
	sort.SliceStable(rows, func(i, j int) bool {
		ai, aok := toInt64(rows[i][idx])
		bi, bok := toInt64(rows[j][idx])
		if aok && bok {
			if ai != bi {
				return ai < bi
			}
		} else {
			af, _ := toFloat64(rows[i][idx])
			bf, _ := toFloat64(rows[j][idx])
			if af != bf {
				return af < bf
			}
		}
		biBytes, _ := json.Marshal(rows[i])
		bjBytes, _ := json.Marshal(rows[j])
		return string(biBytes) < string(bjBytes)
	})
}

// ContentDigest is SHA-256 hex over newline-joined JSON rows in given order.
func ContentDigest(rows [][]any) string {
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		b, err := json.Marshal(r)
		if err != nil {
			continue
		}
		lines = append(lines, string(b))
	}
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// DigestForSpec sorts a copy-equivalent slice in place and digests it.
func DigestForSpec(spec SidecarSpec, rows [][]any) string {
	SortRows(spec, rows)
	return ContentDigest(rows)
}
