package pgforeverdbloot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

const (
	ParserVersion = "foreverdb-loot-vault-v1"

	// OriginKey is deliberately distinct from foreverdb-core: source_snapshots has
	// UNIQUE (origin_key, file_path, file_sha256) and pgforeverdbcore.IngestOrigin
	// looks up by that triple, so reusing foreverdb-core with the same file path and
	// sha256 would overwrite snapshot 37's core source_records. A separate origin
	// keeps an independent snapshot + Ledger slice; origin_family stays 'foreverdb'
	// so v_fact_conflicts / v_source_corroboration never count mirrors as independent.
	OriginKey       = "foreverdb-loot-quests"
	DefaultArtifact = "/home/ian/notthott-external/forever.json.gz"
	PinnedSHA256    = "939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee"
	SourceCommit    = "c739c0abd6a98f0e31c386e0c980b3390ca6abd8"
	ClientBuild     = "1.60.1.71619"

	ExpectedDataHash  = "0c26da723291724e"
	ExpectedMetaBuild = "2026-12-22"

	ExpectedDropRows  = 11334
	ExpectedOdropRows = 3788
	ExpectedIdropRows = 2766
	ExpectedQrwRows   = 4236
	ExpectedQgRows    = 5734
	ExpectedQeRows    = 6105
	ExpectedTotalRecs = 33963

	Layer       = "community:foreverdb"
	SourceLabel = "community:foreverdb loot-quests"

	LicenseSPDX     = "GPL-3.0"
	AttributionText = "Data from ForeverDB.net (https://foreverdb.net)"
	RepoURL         = "https://foreverdb.net"
	OriginFamily    = "foreverdb"
	TrustTier       = "community_measured"
	RegistryName    = "ForeverDB measured loot, quest rewards, and quest givers"
	// DropTablesAttribution is verbatim from LICENSE-DATA.txt per THIRD_PARTY-NOTICES.md.
	DropTablesAttribution = "Drop Tables contributors, https://github.com/valcheffnet/DropTables"
	RegistryNotes         = "ForeverDB merged export build 2026-12-22 tables drop (11,334), odrop (3,788), idrop (2,766), qrw (4,236), qg (5,734), qe (6,105) from pinned forever.json.gz sha256 939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee source commit c739c0abd6a98f0e31c386e0c980b3390ca6abd8. Vault stores all six tables verbatim; Ledger stores atomic per-edge drop_rate (positive chance only), item_reward (singular inner element of canonical item_rewards; kind=choice for qrw[2], item for qrw[3]), money (copper int > 0), giver (qg 'c' creature refs only; 'o' object refs skipped for Ledger, kept in Vault), and xp (qrw[1] > 0). Canonical has no quest XP property (verified on prod v_field_provenance/statements), so 'xp' is Ledger-only and never written to statements. qe finishers and odrop/idrop are Vault-only in Wave 1A. origin_family=foreverdb (mirror family, never independent of ForeverDB)."

	ProdDBName = "oracle_v3_gqfill_f882c777"

	RecordKindDrop  = "loot:drop"
	RecordKindOdrop = "loot:odrop"
	RecordKindIdrop = "loot:idrop"
	RecordKindQrw   = "quest:qrw"
	RecordKindQg    = "quest:qg"
	RecordKindQe    = "quest:qe"

	PropertyDropRate   = "drop_rate"
	PropertyItemReward = "item_reward"
	PropertyMoney      = "money"
	// PropertyXP is Ledger-only: live canonical has no quest XP/experience property.
	PropertyXP    = "xp"
	PropertyGiver = "giver"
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

func nonNegInt(v any) (int64, bool) {
	n, ok := intStrict(v)
	return n, ok && n >= 0
}

func canonicalPositiveKey(k string) (int64, bool) {
	id, err := strconv.ParseInt(k, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != k {
		return 0, false
	}
	return id, true
}

// creatureNPCID strips the 'c' creature prefix (e.g. "c288" -> 288). Non-creature
// refs such as "o123" (object givers) return false.
func creatureNPCID(s string) (int64, bool) {
	if len(s) < 2 || s[0] != 'c' {
		return 0, false
	}
	return canonicalPositiveKey(s[1:])
}

// rewardEntry parses a bare item id (count defaults to 1) or an [id, count] tuple.
func rewardEntry(v any) (id int64, count int64, ok bool) {
	if arr, isArr := v.([]any); isArr {
		if len(arr) < 2 {
			return 0, 0, false
		}
		i, ok1 := intStrict(arr[0])
		c, ok2 := intStrict(arr[1])
		if !ok1 || !ok2 || i <= 0 || c < 1 {
			return 0, 0, false
		}
		return i, c, true
	}
	i, okInt := intStrict(v)
	if !okInt || i <= 0 {
		return 0, 0, false
	}
	return i, 1, true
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
		if a.EntityID != b.EntityID {
			return a.EntityID < b.EntityID
		}
		return string(a.ValueJSON) < string(b.ValueJSON)
	})
}

type dropRateValue struct {
	NpcID          int64 `json:"npc_id"`
	ChancePer10000 int64 `json:"chance_per_10000"`
}

type itemRewardValue struct {
	ID    int64  `json:"id"`
	Kind  string `json:"kind"`
	Count int64  `json:"count"`
}

type giverValue struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
}

// BuildAssertions projects Vault rows into atomic per-edge Ledger assertions,
// filtered to entitySet (kind+":"+id). The second return maps "<kind>.<property>"
// to skipped edge counts caused by missing canonical entities. Zero-chance drop
// entries and non-creature ("o...") giver refs are skipped for Ledger (raw arrays
// remain in Vault) and are not counted as missing-entity skips.
func BuildAssertions(rows []VaultRow, entitySet map[string]bool) ([]AssertionOut, map[string]int64) {
	out := []AssertionOut{}
	skippedMissing := map[string]int64{}
	seen := map[string]bool{}

	add := func(kind, entityID, property string, val any) {
		vb, err := json.Marshal(val)
		if err != nil {
			return
		}
		dk := kind + "\x1f" + entityID + "\x1f" + property + "\x1f" + string(vb)
		if seen[dk] {
			return
		}
		seen[dk] = true
		out = append(out, AssertionOut{
			Kind: kind, EntityID: entityID, Property: property,
			ValueJSON: vb, Rank: "preferred", OriginKey: OriginKey,
			Layer: Layer, Source: SourceLabel, SourceCommit: SourceCommit,
			TargetBuild: ClientBuild,
		})
	}

	for _, r := range rows {
		if r.Payload == nil {
			continue
		}
		switch r.RecordKind {
		case RecordKindDrop:
			itemID, ok := intStrict(r.Payload["item_id"])
			if !ok || itemID <= 0 {
				continue
			}
			itemStr := strconv.FormatInt(itemID, 10)
			entries, _ := r.Payload["drops"].([]any)
			for _, e := range entries {
				pair, ok := e.([]any)
				if !ok || len(pair) < 2 {
					continue
				}
				npcID, okN := intStrict(pair[0])
				ch, okC := intStrict(pair[1])
				if !okN || !okC || npcID <= 0 || ch <= 0 || ch > 10000 {
					continue
				}
				if !entitySet["item:"+itemStr] || !entitySet["npc:"+strconv.FormatInt(npcID, 10)] {
					skippedMissing["item_source."+PropertyDropRate]++
					continue
				}
				add("item_source", itemStr, PropertyDropRate, dropRateValue{NpcID: npcID, ChancePer10000: ch})
			}
		case RecordKindQrw:
			qid := r.RecordKey
			money, okM := nonNegInt(r.Payload["money"])
			xp, okX := nonNegInt(r.Payload["xp"])
			type pendingProp struct {
				prop  string
				val   any
				valid bool
			}
			props := []pendingProp{
				{PropertyMoney, money, okM && money > 0},
				{PropertyXP, xp, okX && xp > 0},
			}
			questExists := entitySet["quest:"+qid]
			for _, p := range props {
				if !p.valid {
					continue
				}
				if !questExists {
					skippedMissing["quest."+p.prop]++
					continue
				}
				add("quest", qid, p.prop, p.val)
			}
			for _, group := range []struct {
				key      string
				kindName string
			}{{"choices", "choice"}, {"fixed", "item"}} {
				lst, _ := r.Payload[group.key].([]any)
				for _, rawItem := range lst {
					id, count, okR := rewardEntry(rawItem)
					if !okR {
						continue
					}
					if !questExists || !entitySet["item:"+strconv.FormatInt(id, 10)] {
						skippedMissing["quest."+PropertyItemReward]++
						continue
					}
					add("quest", qid, PropertyItemReward, itemRewardValue{ID: id, Kind: group.kindName, Count: count})
				}
			}
		case RecordKindQg:
			qid := r.RecordKey
			refs, _ := r.Payload["givers"].([]any)
			for _, rv := range refs {
				s, okS := rv.(string)
				if !okS {
					continue
				}
				npcID, okC := creatureNPCID(s)
				if !okC {
					continue
				}
				if !entitySet["quest:"+qid] || !entitySet["npc:"+strconv.FormatInt(npcID, 10)] {
					skippedMissing["quest."+PropertyGiver]++
					continue
				}
				add("quest", qid, PropertyGiver, giverValue{ID: npcID, Kind: "npc"})
			}
		default:
			continue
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

// CountsByProperty maps bare property name (drop_rate, item_reward, money, xp, giver)
// to planned Ledger row count.
func CountsByProperty(in []AssertionOut) map[string]int64 {
	m := map[string]int64{}
	for _, a := range in {
		m[a.Property]++
	}
	return m
}

func VaultCountsFromRecords(recs []EncodedRecord) map[string]int {
	m := map[string]int{
		RecordKindDrop: 0, RecordKindOdrop: 0, RecordKindIdrop: 0,
		RecordKindQrw: 0, RecordKindQg: 0, RecordKindQe: 0,
	}
	for _, r := range recs {
		m[r.RecordKind]++
	}
	return m
}

func VaultCountsFromRows(rows []VaultRow) map[string]int {
	m := map[string]int{
		RecordKindDrop: 0, RecordKindOdrop: 0, RecordKindIdrop: 0,
		RecordKindQrw: 0, RecordKindQg: 0, RecordKindQe: 0,
	}
	for _, r := range rows {
		m[r.RecordKind]++
	}
	return m
}

// OverlapReport compares planned Ledger item_reward edges with canonical item_rewards.
type OverlapReport struct {
	ItemRewardExisting      int64 `json:"item_reward_existing"`
	ItemRewardNew           int64 `json:"item_reward_new"`
	Thunderfury7787Included bool  `json:"thunderfury_7787_included"`
}

func rewardTupleKey(id int64, kind string, count int64) string {
	return strconv.FormatInt(id, 10) + "|" + kind + "|" + strconv.FormatInt(count, 10)
}

// CanonicalRewardIndex converts canonical item_rewards statement rows
// (questID -> raw JSON array value_json) into a lookup of inner element tuples.
func CanonicalRewardIndex(rows map[string][]byte) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for qid, raw := range rows {
		var arr []map[string]any
		if err := json.Unmarshal(raw, &arr); err != nil {
			continue
		}
		set := map[string]bool{}
		for _, el := range arr {
			// Decode via UseNumber-free path: float64 for numbers is exact for int ids here.
			idF, okI := el["id"].(float64)
			cntF := float64(1)
			if cv, hasC := el["count"]; hasC {
				if cf, okC := cv.(float64); okC {
					cntF = cf
				}
			}
			kind, _ := el["kind"].(string)
			if okI && idF > 0 {
				set[rewardTupleKey(int64(idF), kind, int64(cntF))] = true
			}
		}
		out[qid] = set
	}
	return out
}

// HasThunderfuryReward reports whether quest 7787 has the fixed item 19019 edge.
func HasThunderfuryReward(assertions []AssertionOut) bool {
	for _, a := range assertions {
		if a.Kind == "quest" && a.EntityID == "7787" && a.Property == PropertyItemReward {
			var v itemRewardValue
			if err := json.Unmarshal(a.ValueJSON, &v); err == nil && v.ID == 19019 {
				return true
			}
		}
	}
	return false
}

// ComputeOverlap counts how many planned item_reward edges already exist in canonical
// item_rewards (per matching inner element id/kind/count) vs NEW edges.
func ComputeOverlap(assertions []AssertionOut, canonical map[string]map[string]bool) OverlapReport {
	rep := OverlapReport{Thunderfury7787Included: HasThunderfuryReward(assertions)}
	for _, a := range assertions {
		if a.Kind != "quest" || a.Property != PropertyItemReward {
			continue
		}
		var v itemRewardValue
		if err := json.Unmarshal(a.ValueJSON, &v); err != nil {
			continue
		}
		if canonical[a.EntityID][rewardTupleKey(v.ID, v.Kind, v.Count)] {
			rep.ItemRewardExisting++
		} else {
			rep.ItemRewardNew++
		}
	}
	return rep
}

// WhatItDropsComparison summarizes an RO sample comparison against existing
// Ledger drop_rate assertions from origin_key='whatitdrops-drop-tables'.
type WhatItDropsComparison struct {
	SampledItems               int   `json:"sampled_items"`
	CorroboratingPairs         int64 `json:"corroborating_pairs"`
	ConflictingChancePairs     int64 `json:"conflicting_chance_pairs"`
	ForeverDBOnlyPairsOnSample int64 `json:"foreverdb_only_pairs_on_sample"`
	WhatItDropsOnlyPairs       int64 `json:"whatitdrops_only_pairs"`
}

// WhatItDropsPair is one (item_id, npc_id, chance_per_10000) Ledger observation.
type WhatItDropsPair struct {
	ItemID         string
	NpcID          int64
	ChancePer10000 int64
}

// CompareWhatItDrops compares planned drop_rate edges on the sampled item IDs
// against WhatItDrops Ledger drop_rate rows on those same items. Pair identity is
// (item_id, npc_id); equal chance corroborates, differing chance is a conflict.
func CompareWhatItDrops(assertions []AssertionOut, widRows []WhatItDropsPair, sampledItemIDs []string) WhatItDropsComparison {
	inSample := map[string]bool{}
	for _, id := range sampledItemIDs {
		inSample[id] = true
	}
	rep := WhatItDropsComparison{SampledItems: len(sampledItemIDs)}
	planByPair := map[string]int64{}
	for _, a := range assertions {
		if a.Kind != "item_source" || a.Property != PropertyDropRate || !inSample[a.EntityID] {
			continue
		}
		var v dropRateValue
		if err := json.Unmarshal(a.ValueJSON, &v); err != nil {
			continue
		}
		planByPair[a.EntityID+"|"+strconv.FormatInt(v.NpcID, 10)] = v.ChancePer10000
	}
	widByPair := map[string]int64{}
	for _, w := range widRows {
		widByPair[w.ItemID+"|"+strconv.FormatInt(w.NpcID, 10)] = w.ChancePer10000
	}
	for pk, pch := range planByPair {
		if wch, ok := widByPair[pk]; ok {
			if pch == wch {
				rep.CorroboratingPairs++
			} else {
				rep.ConflictingChancePairs++
			}
		} else {
			rep.ForeverDBOnlyPairsOnSample++
		}
	}
	for pk := range widByPair {
		if _, ok := planByPair[pk]; !ok {
			rep.WhatItDropsOnlyPairs++
		}
	}
	return rep
}
