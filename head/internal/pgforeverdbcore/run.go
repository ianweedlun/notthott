package pgforeverdbcore

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

const (
	ParserVersion = "foreverdb-core-vault-v1"

	OriginKey         = "foreverdb-core"
	DefaultArtifact   = "/home/ian/notthott-external/forever.json.gz"
	PinnedSHA256      = "939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee"
	SourceCommit      = "c739c0abd6a98f0e31c386e0c980b3390ca6abd8"
	ClientBuild       = "1.60.1.71619"
	ExpectedDataHash  = "0c26da723291724e"
	ExpectedMetaBuild = "2026-12-22"

	ExpectedQuestRows = 6356
	ExpectedObjRows   = 12563
	ExpectedNPCRows   = 15113

	Layer           = "community:foreverdb"
	SourceLabel     = "community:foreverdb core"
	LicenseSPDX     = "GPL-3.0"
	AttributionText = "Data from ForeverDB.net (https://foreverdb.net)"
	RepoURL         = "https://foreverdb.net"
	OriginFamily    = "foreverdb"
	TrustTier       = "community_measured"
	RegistryName    = "ForeverDB core quest, NPC, and object tables"
	RegistryNotes   = "ForeverDB merged export build 2026-12-22 tables quest (6,356), obj (12,563), and npc (15,113) from pinned forever.json.gz sha256 939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee source commit c739c0abd6a98f0e31c386e0c980b3390ca6abd8; meta.sourceList component licences recorded in source_license_evidence. origin_family=foreverdb (mirror family, never independent of ForeverDB). Complements foreverdb-rare-npc, which only covers npc_rare.status."

	ProdDBName = "oracle_v3_gqfill_f882c777"

	RecordKindQuest = "core:quest"
	RecordKindObj   = "core:obj"
	RecordKindNPC   = "core:npc"
)

// VaultRow is one decoded source_records row used by the Ledger projection.
type VaultRow struct {
	OriginKey  string
	RecordKind string
	RecordKey  string
	Payload    map[string]any
}

// AssertionOut is one statement_assertions row to write (Ledger only).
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

// CanonicalState captures canonical tables and their reprohash for invariance checks.
type CanonicalState struct {
	ReproHash        string
	Statements       int64
	Qualifiers       int64
	Entities         int64
	StatementsDigest string
	QualifiersDigest string
}

// CheckCanonicalUnchanged fails if any canonical table digest or count moved.
func CheckCanonicalUnchanged(before, after CanonicalState) error {
	if before != after {
		return fmt.Errorf("canonical state changed: before=%+v after=%+v", before, after)
	}
	return nil
}

// intStrict returns an integer only for genuine integer JSON/Go numbers.
func intStrict(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case int32:
		return int64(x), true
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	default:
		return 0, false
	}
}

func nonEmptyString(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok && s != ""
}

func nonNegInt(v any) (int64, bool) {
	n, ok := intStrict(v)
	return n, ok && n >= 0
}

func positiveLevelPair(v any) ([]int64, bool) {
	arr, ok := v.([]any)
	if !ok || len(arr) != 2 {
		// Stored Go slices in synthetic payloads.
		if s, ok2 := v.([]int64); ok2 && len(s) == 2 && s[0] >= 1 && s[1] >= 1 {
			return []int64{s[0], s[1]}, true
		}
		return nil, false
	}
	lo, ok1 := intStrict(arr[0])
	hi, ok2 := intStrict(arr[1])
	if !ok1 || !ok2 || lo < 1 || hi < 1 {
		return nil, false
	}
	return []int64{lo, hi}, true
}

type projProp struct {
	property string
	value    any
	ok       bool
}

func projectRow(r VaultRow) (string, []projProp) {
	if r.Payload == nil {
		return "", nil
	}
	switch r.RecordKind {
	case RecordKindQuest:
		t, okT := nonEmptyString(r.Payload["title"])
		lv, okL := nonNegInt(r.Payload["level"])
		ml, okM := nonNegInt(r.Payload["min_level"])
		return "quest", []projProp{{"title", t, okT}, {"level", lv, okL}, {"min_level", ml, okM}}
	case RecordKindObj:
		n, okN := nonEmptyString(r.Payload["name"])
		return "object", []projProp{{"name", n, okN}}
	case RecordKindNPC:
		n, okN := nonEmptyString(r.Payload["name"])
		lv, okL := positiveLevelPair(r.Payload["level"])
		return "npc", []projProp{{"name", n, okN}, {"level", lv, okL}}
	default:
		return "", nil
	}
}

func numericEntityID(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func sortAssertions(in []AssertionOut) {
	sort.Slice(in, func(i, j int) bool {
		a, b := in[i], in[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Property != b.Property {
			return a.Property < b.Property
		}
		ai, bi := numericEntityID(a.EntityID), numericEntityID(b.EntityID)
		if ai != bi {
			return ai < bi
		}
		return a.EntityID < b.EntityID
	})
}

// BuildAssertions projects Vault rows into Ledger assertions, filtered to entitySet
// (kind+":"+id). The second return maps "<kind>.<property>" to skipped assertions
// caused by the canonical entity being absent from public.entities.
func BuildAssertions(rows []VaultRow, entitySet map[string]bool) ([]AssertionOut, map[string]int64) {
	out := []AssertionOut{}
	skippedMissing := map[string]int64{}
	for _, r := range rows {
		kind, props := projectRow(r)
		if kind == "" {
			continue
		}
		id, ok := nonNegInt(r.Payload["id"])
		entityID := r.RecordKey
		if ok && id > 0 {
			entityID = strconv.FormatInt(id, 10)
		}
		for _, p := range props {
			if !p.ok {
				continue
			}
			if !entitySet[kind+":"+entityID] {
				skippedMissing[kind+"."+p.property]++
				continue
			}
			vb, err := json.Marshal(p.value)
			if err != nil {
				continue
			}
			out = append(out, AssertionOut{
				Kind: kind, EntityID: entityID, Property: p.property,
				ValueJSON: vb, Rank: "preferred", OriginKey: OriginKey,
				Layer: Layer, Source: SourceLabel, SourceCommit: SourceCommit,
				TargetBuild: ClientBuild,
			})
		}
	}
	sortAssertions(out)
	return out, skippedMissing
}

func AssertionDigest(in []AssertionOut) string {
	copied := append([]AssertionOut(nil), in...)
	sortAssertions(copied)
	h := sha256.New()
	for _, a := range copied {
		fmt.Fprintf(h, "%s\x1f%s\x1f%s\x1f%s\x1f%s\n", a.OriginKey, a.Kind, a.Property, a.EntityID, string(a.ValueJSON))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func CountsByKey(in []AssertionOut) map[string]int64 {
	m := map[string]int64{}
	for _, a := range in {
		m[a.OriginKey+"|"+a.Kind+"|"+a.Property]++
	}
	return m
}

func CountsByProperty(in []AssertionOut) map[string]int64 {
	m := map[string]int64{}
	for _, a := range in {
		m[a.Kind+"."+a.Property]++
	}
	return m
}
