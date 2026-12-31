// Package cookbook holds pure Vault-to-Ledger recipes: each recipe turns
// decoded Vault source_records rows (plus snapshot metadata) into Ledger
// statement_assertions outputs. Recipes are pure functions of their inputs
// (no database, filesystem, or network access) so they are unit-testable
// hermetically and produce byte-identical digests on every run.
package cookbook

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// VaultRow is one decoded source_records row.
type VaultRow struct {
	RecordKind string
	RecordKey  string
	Payload    map[string]any
	SHA256     string
}

// SnapshotMeta carries the source_snapshots row a recipe reads from.
type SnapshotMeta struct {
	SnapshotID   int64
	OriginKey    string
	SourceCommit string
	ClientBuild  string
	FileSHA256   string
	FilePath     string
}

// AssertionOut is one Ledger statement_assertions row a recipe emits.
// ValueJSON is the raw JSONB payload: a JSON string scalar for label rows
// (so SQL value_json #>> '{}' returns the plain label text) or a JSON
// object for mount speeds. The runner stores one assertion_references row
// per assertion with ref_hash = SHA-256 hex of ValueJSON.
type AssertionOut struct {
	Kind         string `json:"kind"`
	EntityID     string `json:"entity_id"`
	Property     string `json:"property"`
	ValueJSON    []byte `json:"value_json"`
	Rank         string `json:"rank"`
	OriginKey    string `json:"origin_key"`
	Layer        string `json:"layer"`
	Source       string `json:"source"`
	SourceCommit string `json:"source_commit"`
	TargetBuild  string `json:"target_build"`
	RefNote      string `json:"ref_note"`
}

// RecipeDef describes one cookbook recipe.
type RecipeDef struct {
	Key         string // recipe_key recorded in cookbook_runs
	Version     string // recipe_version recorded in cookbook_runs
	Alias       string // short CLI name accepted by --recipes
	OriginKey   string
	Kind        string
	Property    string
	RecordKinds []string
	Run         func(rows []VaultRow, snap SnapshotMeta) []AssertionOut
}

// Recipes is the Wave 1 registry, in CLI default order.
var Recipes = []RecipeDef{
	{
		Key: "client/item-pet-food", Version: "v1", Alias: "item-pet-food",
		OriginKey: "client-db2-item-pet-food", Kind: "item_pet_food", Property: "name",
		RecordKinds: []string{"db2_item_pet_food"},
		Run:         PetFoodLabels,
	},
	{
		Key: "client/map-names", Version: "v1", Alias: "map-names",
		OriginKey: "client-db2-map", Kind: "map", Property: "name",
		RecordKinds: []string{"db2_map"},
		Run:         MapNames,
	},
	{
		Key: "client/skill-line-names", Version: "v1", Alias: "skill-line-names",
		OriginKey: "client-db2-skill-line", Kind: "skill_line", Property: "name",
		RecordKinds: []string{"db2_skill_line"},
		Run:         SkillLineNames,
	},
	{
		Key: "client/mount-speeds", Version: "v1", Alias: "mount-speeds",
		OriginKey: "client-db2-mount-speed", Kind: "mount_type", Property: "speed",
		RecordKinds: []string{"db2_mount_type", "db2_mount_capability", "db2_mount_speed_spell_effect"},
		Run:         MountSpeeds,
	},
}

// DefaultRecipeList is the --recipes default (comma-joined aliases).
func DefaultRecipeList() string {
	aliases := make([]string, 0, len(Recipes))
	for _, r := range Recipes {
		aliases = append(aliases, r.Alias)
	}
	return strings.Join(aliases, ",")
}

// FindRecipe resolves a recipe by alias, recipe_key, or "key@version".
func FindRecipe(name string) (RecipeDef, bool) {
	name = strings.TrimSpace(name)
	if at := strings.Index(name, "@"); at >= 0 {
		name = name[:at]
	}
	for _, r := range Recipes {
		if name == r.Alias || name == r.Key {
			return r, true
		}
	}
	return RecipeDef{}, false
}

// --- payload decoding helpers (Vault JSONB numbers decode as float64) ---

func payloadString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	switch v := m[key].(type) {
	case string:
		return v
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func payloadInt(m map[string]any, key string) (int64, bool) {
	if m == nil {
		return 0, false
	}
	switch v := m[key].(type) {
	case int:
		return int64(v), true
	case int64:
		return v, true
	case float64:
		return int64(v), true
	case json.Number:
		n, err := v.Int64()
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func payloadFloat(m map[string]any, key string) (float64, bool) {
	if m == nil {
		return 0, false
	}
	switch v := m[key].(type) {
	case float64:
		return v, true
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case json.Number:
		f, err := v.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}

// entityID prefers the payload "id", falling back to the Vault record_key.
func entityID(row VaultRow) string {
	if id, ok := payloadInt(row.Payload, "id"); ok {
		return strconv.FormatInt(id, 10)
	}
	return row.RecordKey
}

func labelAssertions(rows []VaultRow, snap SnapshotMeta, originKey, kind, source, table string) []AssertionOut {
	out := make([]AssertionOut, 0, len(rows))
	for _, row := range rows {
		name := payloadString(row.Payload, "name")
		if strings.TrimSpace(name) == "" {
			continue
		}
		raw, err := json.Marshal(name)
		if err != nil {
			continue
		}
		out = append(out, AssertionOut{
			Kind: kind, EntityID: entityID(row), Property: "name",
			ValueJSON: raw, Rank: "preferred", OriginKey: originKey,
			Layer: "client", Source: source,
			SourceCommit: snap.SourceCommit, TargetBuild: snap.ClientBuild,
			RefNote: fmt.Sprintf("client DB2 %s row %s from snapshot %d", table, entityID(row), snap.SnapshotID),
		})
	}
	return out
}

// PetFoodLabels emits item_pet_food.name assertions from
// db2_item_pet_food Vault rows: entity_id "1".."8", value the JSON string
// of the pet food name ("Meat" .. "Raw Fish").
func PetFoodLabels(rows []VaultRow, snap SnapshotMeta) []AssertionOut {
	return labelAssertions(rows, snap, "client-db2-item-pet-food", "item_pet_food", "client:ItemPetFood", "ItemPetFood")
}

// MapNames emits map.name assertions from db2_map Vault rows, skipping
// rows whose MapName_lang is empty or whitespace.
func MapNames(rows []VaultRow, snap SnapshotMeta) []AssertionOut {
	return labelAssertions(rows, snap, "client-db2-map", "map", "client:Map", "Map")
}

// SkillLineNames emits skill_line.name assertions from db2_skill_line
// Vault rows (SkillLine.DisplayName_lang), skipping empty names.
func SkillLineNames(rows []VaultRow, snap SnapshotMeta) []AssertionOut {
	return labelAssertions(rows, snap, "client-db2-skill-line", "skill_line", "client:SkillLine", "SkillLine")
}

type mountSpeedValue struct {
	Primary int `json:"primary"`
	Alt     int `json:"alt,omitempty"`
}

type spellEffectRow struct {
	SpellID     int64
	EffectIndex int64
	Aura        int64
	Points      float64
	HasAura     bool
}

// MountSpeeds derives mount_type.speed assertions from the three mount
// Vault record kinds. For each MountType row: primary is the speed of
// Capability_0 and alt the speed of Capability_1 (only when Capability_1
// is nonzero and distinct), where a capability's speed spell is its
// ModSpellAuraID when nonzero else its ReqSpellAuraID, and the speed is
// int(math.Round(EffectBasePointsF)) of the first SpellEffect row for
// that spell with EffectAura 32 ordered by EffectIndex. MountTypes with
// no positive primary speed emit no assertion.
func MountSpeeds(rows []VaultRow, snap SnapshotMeta) []AssertionOut {
	type capability struct{ modSpell, reqSpell int64 }
	caps := make(map[int64]capability)
	effects := make(map[int64][]spellEffectRow)
	type mountType struct{ id, cap0, cap1 int64 }
	var types []mountType

	for _, row := range rows {
		switch row.RecordKind {
		case "db2_mount_type":
			id, okID := payloadInt(row.Payload, "id")
			c0, _ := payloadInt(row.Payload, "cap0")
			c1, _ := payloadInt(row.Payload, "cap1")
			if okID {
				types = append(types, mountType{id, c0, c1})
			}
		case "db2_mount_capability":
			id, okID := payloadInt(row.Payload, "id")
			mod, _ := payloadInt(row.Payload, "mod_spell_aura_id")
			req, _ := payloadInt(row.Payload, "req_spell_aura_id")
			if okID {
				caps[id] = capability{mod, req}
			}
		case "db2_mount_speed_spell_effect":
			spellID, okSpell := payloadInt(row.Payload, "spell_id")
			idx, _ := payloadInt(row.Payload, "effect_index")
			aura, hasAura := payloadInt(row.Payload, "effect_aura")
			points, _ := payloadFloat(row.Payload, "effect_base_points_f")
			if okSpell {
				effects[spellID] = append(effects[spellID], spellEffectRow{
					SpellID: spellID, EffectIndex: idx, Aura: aura, Points: points, HasAura: hasAura,
				})
			}
		}
	}

	speedOf := func(capID int64) int {
		capRow, ok := caps[capID]
		if !ok {
			return 0
		}
		spellID := capRow.modSpell
		if spellID == 0 {
			spellID = capRow.reqSpell
		}
		if spellID == 0 {
			return 0
		}
		candidates := append([]spellEffectRow(nil), effects[spellID]...)
		sort.SliceStable(candidates, func(i, j int) bool {
			return candidates[i].EffectIndex < candidates[j].EffectIndex
		})
		for _, eff := range candidates {
			if eff.HasAura && eff.Aura != 32 {
				continue
			}
			return int(math.Round(eff.Points))
		}
		return 0
	}

	out := make([]AssertionOut, 0, len(types))
	for _, mt := range types {
		primary := speedOf(mt.cap0)
		if primary <= 0 {
			continue
		}
		value := mountSpeedValue{Primary: primary}
		if mt.cap1 != 0 && mt.cap1 != mt.cap0 {
			value.Alt = speedOf(mt.cap1)
		}
		raw, err := json.Marshal(value)
		if err != nil {
			continue
		}
		entity := strconv.FormatInt(mt.id, 10)
		out = append(out, AssertionOut{
			Kind: "mount_type", EntityID: entity, Property: "speed",
			ValueJSON: raw, Rank: "preferred", OriginKey: "client-db2-mount-speed",
			Layer: "client", Source: "client:MountType+MountCapability+SpellEffect",
			SourceCommit: snap.SourceCommit, TargetBuild: snap.ClientBuild,
			RefNote: fmt.Sprintf("client DB2 MountType row %s via capabilities %d/%d from snapshot %d", entity, mt.cap0, mt.cap1, snap.SnapshotID),
		})
	}
	return out
}

// SortAssertions orders assertions deterministically: by kind, then by
// entity_id (numeric when both sides parse as integers, else lexical),
// then by property, then by string(ValueJSON).
func SortAssertions(in []AssertionOut) []AssertionOut {
	out := append([]AssertionOut(nil), in...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.EntityID != b.EntityID {
			ai, aErr := strconv.ParseInt(a.EntityID, 10, 64)
			bi, bErr := strconv.ParseInt(b.EntityID, 10, 64)
			if aErr == nil && bErr == nil {
				return ai < bi
			}
			return a.EntityID < b.EntityID
		}
		if a.Property != b.Property {
			return a.Property < b.Property
		}
		return string(a.ValueJSON) < string(b.ValueJSON)
	})
	return out
}

// AssertionDigest is the lowercase hex SHA-256 of the newline-joined
// lines fmt.Sprintf("%s|%s|%s|%s|%s", kind, entity_id, property, rank,
// string(ValueJSON)) for assertions in SortAssertions order. Origin is
// constant within a single recipe run, so it is not part of the line.
// Recompute with this function to verify a recorded cookbook_runs digest.
func AssertionDigest(assertions []AssertionOut) string {
	sorted := SortAssertions(assertions)
	lines := make([]string, 0, len(sorted))
	for _, a := range sorted {
		lines = append(lines, fmt.Sprintf("%s|%s|%s|%s|%s", a.Kind, a.EntityID, a.Property, a.Rank, string(a.ValueJSON)))
	}
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// ValueHash is the hex SHA-256 of raw value bytes, used as the
// assertion_references ref_hash for one assertion.
func ValueHash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
