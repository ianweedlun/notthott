package pgquestiepolestarvault

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const (
	ParserVersion             = "questie-polestar-vault-v1"
	QuestieOriginKey          = "questiedb"
	PolestarOriginKey         = "polestar"
	QuestieSQLiteDefault      = "/home/ian/notthott-data/world-questie-5a68449a377a-v2.sqlite"
	PolestarSQLiteDefault     = "/home/ian/notthott-data/world-polestar-2026.12.1.sqlite"
	QuestieSQLiteSHA256       = "83b2e2972a6b231718542bae6362798f1c469d9825b068b60a2b2eabfc2a52ed"
	PolestarSQLiteSHA256      = "e7492d5f92326ca402b9d6214ca2dd2562bc3f2f1d2f50bcf0d46a619c798ce8"
	QuestieCommit             = "5a68449a377a079b5266ded5ce8bcc132586de17"
	PolestarCommit            = "ca47a79499df17026c035db02f5f7e173740856e"
	QuestieTargetBuild        = "1.60.1.69893"
	PolestarTargetBuild       = "1.60.1.71346"
	QuestieLayer              = "world:questie"
	PolestarLayer             = "world:polestar"
	QuestieLicenseDefault     = "/home/ian/notthott-data/questiedb-clean-5a68449a377a/LICENSE.md"
	PolestarPackageDirDefault = "/home/ian/notthott-external/polestar-2026.12.1/forever-db"
	QuestieLicenseSHA256      = "d9937e385c401d234ef416b91f00290f8ea8e517f39ed4359aed99115770d8c9"
	PolestarLicenseSHA256     = "3972dc9744f6499f0f9b2dbf76696f2ae7ad8af9b23dde66d6af86c9dfb36986"
	PolestarLicenseCCSHA256   = "9ba9550ad48438d0836ddab3da480b3b69ffa0aac7b7878b5a0039e7ab429411"
	PolestarDatapackageSHA256 = "4e9d0c4ddc533133b449765781412bdaabfec31319636b959de6d9fab2fd08e6"
	ProdDBName                = "oracle_v3_gqfill_f882c777"

	ExpectedQuestieVault       = 35897
	ExpectedPolestarVault      = 58331
	ExpectedVaultTotal         = 94228
	ExpectedQuestieAssertions  = 85105
	ExpectedPolestarAssertions = 124995
	ExpectedAssertionTotal     = 210100
)

// VaultRow is one source_records payload.
type VaultRow struct {
	OriginKey  string
	RecordKind string
	RecordKey  string
	Payload    map[string]any
}

// AssertionOut is one desired statement_assertions row.
type AssertionOut struct {
	Kind         string
	EntityID     string
	Property     string
	ValueJSON    []byte
	Rank         string
	OriginKey    string
	Layer        string
	Source       string
	SourceCommit string
	TargetBuild  string
}

func intFromAny(v any) (int64, bool) {
	if v == nil {
		return 0, false
	}
	switch x := v.(type) {
	case int64:
		return x, true
	case int:
		return int64(x), true
	case int32:
		return int64(x), true
	case float64:
		return int64(x), true
	case float32:
		return int64(x), true
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n, true
		}
		f, err := x.Float64()
		if err != nil {
			return 0, false
		}
		return int64(f), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

func strFromAny(v any) (string, bool) {
	if v == nil {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func idsFromAny(v any) ([]int64, bool) {
	if v == nil {
		return nil, false
	}
	switch x := v.(type) {
	case []int64:
		out := make([]int64, len(x))
		copy(out, x)
		return out, true
	case []any:
		out := []int64{}
		for _, e := range x {
			n, ok := intFromAny(e)
			if !ok {
				return nil, false
			}
			out = append(out, n)
		}
		return out, true
	default:
		return nil, false
	}
}

func rstrip(s string) string { return strings.TrimRight(s, " \t\r\n") }

func marshalVal(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func entityIDOf(r VaultRow) (int64, bool) {
	if r.Payload != nil {
		if v, ok := r.Payload["id"]; ok {
			if n, ok2 := intFromAny(v); ok2 {
				return n, true
			}
		}
	}
	n, err := strconv.ParseInt(r.RecordKey, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func originOf(r VaultRow) string {
	if r.OriginKey == "questiedb" || r.OriginKey == "polestar" {
		return r.OriginKey
	}
	if strings.HasPrefix(r.RecordKind, "questie:") {
		return "questiedb"
	}
	if strings.HasPrefix(r.RecordKind, "polestar:") {
		return "polestar"
	}
	return r.OriginKey
}

func appendOut(out []AssertionOut, origin, kind string, iid int64, property string, val any) []AssertionOut {
	var layer, source, commit, build string
	if origin == "questiedb" {
		layer, source, commit, build = "world:questie", "world:questie", "5a68449a377a079b5266ded5ce8bcc132586de17", "1.60.1.69893"
	} else {
		layer, source, commit, build = "world:polestar", "world:polestar", "ca47a79499df17026c035db02f5f7e173740856e", "1.60.1.71346"
	}
	return append(out, AssertionOut{
		Kind: kind, EntityID: strconv.FormatInt(iid, 10), Property: property,
		ValueJSON: marshalVal(val), Rank: "preferred", OriginKey: origin,
		Layer: layer, Source: source, SourceCommit: commit, TargetBuild: build,
	})
}

func parseLevelString(s string) ([]int64, bool) {
	t := strings.TrimSpace(s)
	if t == "" {
		return nil, false
	}
	if i := strings.Index(t, "-"); i >= 0 {
		a, err1 := strconv.ParseInt(strings.TrimSpace(t[:i]), 10, 64)
		b, err2 := strconv.ParseInt(strings.TrimSpace(t[i+1:]), 10, 64)
		if err1 != nil || err2 != nil {
			return nil, false
		}
		return []int64{a, b}, true
	}
	n, err := strconv.ParseInt(t, 10, 64)
	if err != nil {
		return nil, false
	}
	return []int64{n, n}, true
}

// BuildAssertions is the pure Vault -> Ledger projection. It does not read
// canonical statements and does not hardcode full-snapshot totals.
func BuildAssertions(rows []VaultRow, entitySet map[string]bool) ([]AssertionOut, error) {
	if entitySet == nil {
		entitySet = map[string]bool{}
	}
	var out []AssertionOut
	has := func(kind string, iid int64) bool {
		return entitySet[kind+":"+strconv.FormatInt(iid, 10)]
	}
	for _, r := range rows {
		origin := originOf(r)
		if r.Payload == nil {
			continue
		}
		iid, ok := entityIDOf(r)
		if !ok {
			continue
		}
		p := r.Payload
		switch {
		case origin == "questiedb" && r.RecordKind == "questie:items":
			if !has("item", iid) {
				continue
			}
			if s, ok := strFromAny(p["name"]); ok {
				out = appendOut(out, origin, "item", iid, "name", s)
			}
		case origin == "questiedb" && r.RecordKind == "questie:npcs":
			if !has("npc", iid) {
				continue
			}
			if s, ok := strFromAny(p["name"]); ok {
				out = appendOut(out, origin, "npc", iid, "name", s)
			}
			if v, ok := intFromAny(p["zone"]); ok {
				out = appendOut(out, origin, "npc", iid, "zone", v)
			}
			if s, ok := strFromAny(p["level"]); ok {
				if lv, ok2 := parseLevelString(s); ok2 {
					out = appendOut(out, origin, "npc", iid, "level", lv)
				}
			}
		case origin == "questiedb" && r.RecordKind == "questie:objects":
			if !has("object", iid) {
				continue
			}
			if s, ok := strFromAny(p["name"]); ok {
				out = appendOut(out, origin, "object", iid, "name", s)
			}
			if v, ok := intFromAny(p["zone"]); ok {
				out = appendOut(out, origin, "object", iid, "zone", v)
			}
			if ids, ok := idsFromAny(p["quest_ids"]); ok {
				if ids == nil {
					ids = []int64{}
				}
				out = appendOut(out, origin, "object", iid, "quest_ids", ids)
			}
		case origin == "questiedb" && r.RecordKind == "questie:quests":
			if !has("quest", iid) {
				continue
			}
			if s, ok := strFromAny(p["title"]); ok {
				out = appendOut(out, origin, "quest", iid, "title", rstrip(s))
			}
			if v, ok := intFromAny(p["zone"]); ok {
				out = appendOut(out, origin, "quest", iid, "zone", v)
			}
			if v, ok := intFromAny(p["level"]); ok {
				out = appendOut(out, origin, "quest", iid, "level", v)
			}
			if s, ok := strFromAny(p["objective_text"]); ok {
				out = appendOut(out, origin, "quest", iid, "objective_text", rstrip(s))
			}
			if s, ok := strFromAny(p["description"]); ok {
				out = appendOut(out, origin, "quest", iid, "description", rstrip(s))
			}
		case origin == "polestar" && r.RecordKind == "polestar:item":
			if !has("item", iid) {
				continue
			}
			if s, ok := strFromAny(p["name"]); ok {
				out = appendOut(out, origin, "item", iid, "name", s)
			}
		case origin == "polestar" && r.RecordKind == "polestar:npc":
			if !has("npc", iid) {
				continue
			}
			if s, ok := strFromAny(p["name"]); ok {
				out = appendOut(out, origin, "npc", iid, "name", s)
			}
			if s, ok := strFromAny(p["subname"]); ok {
				out = appendOut(out, origin, "npc", iid, "subname", rstrip(s))
			}
			lo, ok1 := intFromAny(p["level_min"])
			hi, ok2 := intFromAny(p["level_max"])
			if ok1 && ok2 {
				out = appendOut(out, origin, "npc", iid, "level", []int64{lo, hi})
			}
		case origin == "polestar" && r.RecordKind == "polestar:object":
			if !has("object", iid) {
				continue
			}
			if s, ok := strFromAny(p["name"]); ok {
				out = appendOut(out, origin, "object", iid, "name", s)
			}
			if v, ok := intFromAny(p["type"]); ok {
				out = appendOut(out, origin, "object", iid, "type", v)
			}
		case origin == "polestar" && r.RecordKind == "polestar:quest":
			if !has("quest", iid) {
				continue
			}
			if s, ok := strFromAny(p["title"]); ok {
				out = appendOut(out, origin, "quest", iid, "title", s)
			}
			if v, ok := intFromAny(p["level"]); ok {
				out = appendOut(out, origin, "quest", iid, "level", v)
			}
			if v, ok := intFromAny(p["min_level"]); ok {
				out = appendOut(out, origin, "quest", iid, "min_level", v)
			}
			if v, ok := intFromAny(p["money_copper"]); ok {
				out = appendOut(out, origin, "quest", iid, "money", v)
			}
			if v, ok := intFromAny(p["side"]); ok {
				out = appendOut(out, origin, "quest", iid, "side", v)
			}
			if v, ok := intFromAny(p["type"]); ok {
				out = appendOut(out, origin, "quest", iid, "type", v)
			}
			if v, ok := intFromAny(p["zone_area"]); ok {
				out = appendOut(out, origin, "quest", iid, "zone", v)
			}
			if v, ok := intFromAny(p["classes"]); ok {
				out = appendOut(out, origin, "quest", iid, "classes", v)
			}
			if v, ok := intFromAny(p["races"]); ok {
				out = appendOut(out, origin, "quest", iid, "races", strconv.FormatInt(v, 10))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.OriginKey != b.OriginKey {
			return a.OriginKey < b.OriginKey
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Property != b.Property {
			return a.Property < b.Property
		}
		ai, _ := strconv.ParseInt(a.EntityID, 10, 64)
		bi, _ := strconv.ParseInt(b.EntityID, 10, 64)
		if ai != bi {
			return ai < bi
		}
		return a.EntityID < b.EntityID
	})
	if out == nil {
		out = []AssertionOut{}
	}
	return out, nil
}

// AssertionDigest hashes sorted assertions by (origin_key, kind, property, entity_id, value).
func AssertionDigest(in []AssertionOut) string {
	out := append([]AssertionOut(nil), in...)
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.OriginKey != b.OriginKey {
			return a.OriginKey < b.OriginKey
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Property != b.Property {
			return a.Property < b.Property
		}
		ai, _ := strconv.ParseInt(a.EntityID, 10, 64)
		bi, _ := strconv.ParseInt(b.EntityID, 10, 64)
		if ai != bi {
			return ai < bi
		}
		return a.EntityID < b.EntityID
	})
	h := sha256.New()
	for _, a := range out {
		fmt.Fprintf(h, "%s\x1f%s\x1f%s\x1f%s\x1f%s\n", a.OriginKey, a.Kind, a.Property, a.EntityID, string(a.ValueJSON))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// CountsByKey returns "origin|kind|property" counts.
func CountsByKey(in []AssertionOut) map[string]int64 {
	m := map[string]int64{}
	for _, a := range in {
		m[a.OriginKey+"|"+a.Kind+"|"+a.Property]++
	}
	return m
}

// CountsByOrigin returns per-origin assertion counts.
func CountsByOrigin(in []AssertionOut) map[string]int64 {
	m := map[string]int64{}
	for _, a := range in {
		m[a.OriginKey]++
	}
	return m
}

// ExpectedCountsByKey is the full pinned-snapshot expectation (27 groups).
func ExpectedCountsByKey() map[string]int64 {
	return map[string]int64{
		"questiedb|item|name":            14889,
		"questiedb|npc|name":             10119,
		"questiedb|npc|zone":             10119,
		"questiedb|npc|level":            10119,
		"questiedb|object|name":          6645,
		"questiedb|object|zone":          6645,
		"questiedb|object|quest_ids":     6645,
		"questiedb|quest|title":          4244,
		"questiedb|quest|zone":           4244,
		"questiedb|quest|level":          4244,
		"questiedb|quest|objective_text": 3596,
		"questiedb|quest|description":    3596,
		"polestar|npc|name":              15302,
		"polestar|npc|subname":           3392,
		"polestar|npc|level":             12961,
		"polestar|object|name":           10834,
		"polestar|object|type":           10263,
		"polestar|item|name":             26039,
		"polestar|quest|title":           6051,
		"polestar|quest|level":           6044,
		"polestar|quest|min_level":       5945,
		"polestar|quest|money":           815,
		"polestar|quest|side":            6065,
		"polestar|quest|type":            4527,
		"polestar|quest|zone":            4631,
		"polestar|quest|classes":         6063,
		"polestar|quest|races":           6063,
	}
}

// ValidateFullRun checks full-snapshot Vault and assertion counts (CLI dry-run only).
func ValidateFullRun(vaultQuestie, vaultPolestar int, assertions []AssertionOut) error {
	if vaultQuestie != ExpectedQuestieVault || vaultPolestar != ExpectedPolestarVault {
		return fmt.Errorf("vault rows questie=%d polestar=%d, want %d/%d", vaultQuestie, vaultPolestar, ExpectedQuestieVault, ExpectedPolestarVault)
	}
	if len(assertions) != ExpectedAssertionTotal {
		return fmt.Errorf("assertions = %d, want %d", len(assertions), ExpectedAssertionTotal)
	}
	byOrigin := CountsByOrigin(assertions)
	if byOrigin["questiedb"] != ExpectedQuestieAssertions || byOrigin["polestar"] != ExpectedPolestarAssertions {
		return fmt.Errorf("assertions by origin = %v, want questiedb=%d polestar=%d", byOrigin, ExpectedQuestieAssertions, ExpectedPolestarAssertions)
	}
	got := CountsByKey(assertions)
	want := ExpectedCountsByKey()
	if len(got) != len(want) {
		return fmt.Errorf("counts_by_key has %d keys, want %d: %v", len(got), len(want), got)
	}
	for k, w := range want {
		if got[k] != w {
			return fmt.Errorf("counts_by_key[%q] = %d, want %d", k, got[k], w)
		}
	}
	return nil
}
