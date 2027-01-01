package pgworldannvault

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

const (
	ParserVersion            = "world-ann-vault-v1"
	EGLinkOriginKey          = "eglink-world"
	DefaultEGLinkSQLite      = "/home/ian/notthott-data/world-eglink-36695d33.sqlite"
	PinnedEGLinkSHA256       = "86714c7971699f729e9b8528fc17bcf10ab2c9de1748b8c49f488e016acdaf87"
	EGLinkCommit             = "36695d3301cdd49d4787ae2cca20547ae95e7a7e"
	EGLinkBuild              = "1.60.1.71542"
	EGLinkManifestSHA256     = "b839a1336833f99dbce9d8a3f11b662d22509cb0eafc8b9fd30af9c8716956dc"
	EGLinkAttribution        = "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0."
	FFOriginKey              = "foreverfraddons-db"
	DefaultFFSQLite          = "/home/ian/notthott-data/foreverfraddons-4d1999f.sqlite"
	PinnedFFSHA256           = "03146a90c9259b1ea8988f79e495963dd3d54538bfc51bc0df2fc24d09b909dd"
	FFCommit                 = "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"
	FFBuild                  = "1.60.1.71542"
	FFSliceBuild             = "2026-12-29"
	FFManifestDataHash       = "6917e7d13e4248ed"
	FFAttribution            = "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)"
	FFProvBase               = "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29"
	DefaultFFSourceDir       = "/home/ian/notthott-external/foreverfraddons-4d1999f"
	FFLicenseDataSHA256      = "586a9081a494deb4704af4505fba1adcb0222c9b89bd4246915919fcb719ee5b"
	FFReadmeSourceSHA256     = "fe89f881f8b54d077e6360b225e59c3f83853cce5d1706b62f7d117a1f54b43d"
	FFManifestSHA256         = "87665f0442c8df211ebe2f5c1e0a53302376ad87d8497b876da98162072d8dff"
	ProdDBName               = "oracle_v3_gqfill_f882c777"
	ExpectedEGLinkVault      = 17988
	ExpectedFFVault          = 15937
	ExpectedPGWorldAnnVault  = 33925
	ExpectedEGLinkAssertions = 63174
	ExpectedFFAssertions     = 7502
	ExpectedAssertionTotal   = 70676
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
		if float64(int64(x)) == x {
			return int64(x), true
		}
		return 0, false
	case float32:
		f := float64(x)
		if float64(int64(f)) == f {
			return int64(f), true
		}
		return 0, false
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n, true
		}
		f, err := x.Float64()
		if err != nil {
			return 0, false
		}
		if float64(int64(f)) == f {
			return int64(f), true
		}
		return 0, false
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

func decodeEGText(s string) string {
	s = strings.ReplaceAll(s, "$B", "\n")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return rstrip(s)
}

func marshalVal(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func entityIDOf(r VaultRow) (int64, bool) {
	if r.Payload != nil {
		for _, k := range []string{"id", "object_id", "creature_id", "quest_id"} {
			if v, ok := r.Payload[k]; ok {
				if n, ok2 := intFromAny(v); ok2 {
					return n, true
				}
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
	if r.OriginKey == EGLinkOriginKey || r.OriginKey == FFOriginKey {
		return r.OriginKey
	}
	if strings.HasPrefix(r.RecordKind, "eglink:") {
		return EGLinkOriginKey
	}
	if strings.HasPrefix(r.RecordKind, "ffdb:") {
		return FFOriginKey
	}
	return r.OriginKey
}

func appendOut(out []AssertionOut, origin, kind string, iid int64, property, source string, val any) []AssertionOut {
	var layer, commit, build string
	if origin == EGLinkOriginKey {
		layer, commit, build = "world:eglink", EGLinkCommit, EGLinkBuild
	} else {
		layer, commit, build = "annot:foreverfraddons", FFCommit, FFBuild
	}
	return append(out, AssertionOut{
		Kind: kind, EntityID: strconv.FormatInt(iid, 10), Property: property,
		ValueJSON: marshalVal(val), Rank: "preferred", OriginKey: origin,
		Layer: layer, Source: source, SourceCommit: commit, TargetBuild: build,
	})
}

type soldByEnvelope struct {
	NPCIDs       []int64 `json:"npc_ids"`
	Count        int     `json:"count"`
	Attribution  string  `json:"attribution"`
	Source       string  `json:"source"`
	TargetBuild  string  `json:"target_build"`
	SliceBuild   string  `json:"slice_build"`
	SourceCommit string  `json:"source_commit"`
}

type starterLink struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
}

type dropEntry struct {
	NPCID          int64 `json:"npc_id"`
	ChancePer10000 int64 `json:"chance_per_10000"`
}

type droppedByEnvelope struct {
	NPCs         []dropEntry `json:"npcs"`
	Count        int         `json:"count"`
	Attribution  string      `json:"attribution"`
	Source       string      `json:"source"`
	TargetBuild  string      `json:"target_build"`
	SliceBuild   string      `json:"slice_build"`
	SourceCommit string      `json:"source_commit"`
}

// BuildAssertions is the pure Vault -> Ledger projection. It does not read
// canonical rows and does not hardcode full-snapshot totals.
func BuildAssertions(rows []VaultRow, entitySet map[string]bool) ([]AssertionOut, error) {
	if entitySet == nil {
		entitySet = map[string]bool{}
	}
	sorted := append([]VaultRow(nil), rows...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.OriginKey != b.OriginKey {
			return a.OriginKey < b.OriginKey
		}
		if a.RecordKind != b.RecordKind {
			return a.RecordKind < b.RecordKind
		}
		ai, aerr := strconv.ParseInt(a.RecordKey, 10, 64)
		bi, berr := strconv.ParseInt(b.RecordKey, 10, 64)
		an, bn := int64(math.MaxInt64), int64(math.MaxInt64)
		if aerr == nil {
			an = ai
		}
		if berr == nil {
			bn = bi
		}
		if an != bn {
			return an < bn
		}
		return a.RecordKey < b.RecordKey
	})
	var out []AssertionOut
	has := func(kind string, iid int64) bool {
		return entitySet[kind+":"+strconv.FormatInt(iid, 10)]
	}
	// ForeverFrAddons grouped projections.
	starterByQuest := map[int64]map[int64]bool{}
	type npcItemPair struct{ npcID, itemID int64 }
	seenPair := map[npcItemPair]bool{}
	dropByItem := map[int64]map[int64]dropEntry{}

	for _, r := range sorted {
		origin := originOf(r)
		if r.Payload == nil {
			continue
		}
		p := r.Payload
		switch {
		case origin == EGLinkOriginKey && r.RecordKind == "eglink:creature_details":
			iid, ok := entityIDOf(r)
			if !ok || !has("npc", iid) {
				continue
			}
			if s, ok := strFromAny(p["name"]); ok {
				out = appendOut(out, origin, "npc", iid, "name", "world:eglink", rstrip(s))
			}
			if s, ok := strFromAny(p["title"]); ok && strings.TrimSpace(s) != "" {
				out = appendOut(out, origin, "npc", iid, "subname", "world:eglink", rstrip(s))
			}
		case origin == EGLinkOriginKey && r.RecordKind == "eglink:object_details":
			iid, ok := entityIDOf(r)
			if !ok || !has("object", iid) {
				continue
			}
			if s, ok := strFromAny(p["name"]); ok {
				out = appendOut(out, origin, "object", iid, "name", "world:eglink", rstrip(s))
			}
			if v, ok := intFromAny(p["type"]); ok {
				out = appendOut(out, origin, "object", iid, "type", "world:eglink", v)
			}
		case origin == EGLinkOriginKey && r.RecordKind == "eglink:quests":
			iid, ok := entityIDOf(r)
			if !ok || !has("quest", iid) {
				continue
			}
			if s, ok := strFromAny(p["title"]); ok {
				out = appendOut(out, origin, "quest", iid, "title", "world:eglink", rstrip(s))
			}
			if v, ok := intFromAny(p["level"]); ok {
				out = appendOut(out, origin, "quest", iid, "level", "world:eglink", v)
			}
			if v, ok := intFromAny(p["min_level"]); ok {
				out = appendOut(out, origin, "quest", iid, "min_level", "world:eglink", v)
			}
			if v, ok := intFromAny(p["money"]); ok {
				out = appendOut(out, origin, "quest", iid, "money", "world:eglink", v)
			}
			if v, ok := intFromAny(p["quest_type"]); ok {
				out = appendOut(out, origin, "quest", iid, "type", "world:eglink", v)
			}
			if s, ok := strFromAny(p["race_mask"]); ok && strings.TrimSpace(s) != "" {
				if u, err := strconv.ParseUint(strings.TrimSpace(s), 16, 64); err == nil {
					out = appendOut(out, origin, "quest", iid, "races", "world:eglink", strconv.FormatUint(u, 10))
				}
			}
			if v, ok := intFromAny(p["zone_area_id"]); ok && v > 0 {
				out = appendOut(out, origin, "quest", iid, "zone", "world:eglink", v)
			}
			if s, ok := strFromAny(p["description"]); ok {
				out = appendOut(out, origin, "quest", iid, "description", "world:eglink", decodeEGText(s))
			}
			if s, ok := strFromAny(p["objectives_text"]); ok {
				out = appendOut(out, origin, "quest", iid, "objective_text", "world:eglink", decodeEGText(s))
			}
		case origin == FFOriginKey && r.RecordKind == "ffdb:vend":
			itemID, err := strconv.ParseInt(r.RecordKey, 10, 64)
			if err != nil || itemID <= 0 {
				continue
			}
			ids, ok := idsFromAny(p["value"])
			if !ok {
				continue
			}
			seen := map[int64]bool{}
			var npcIDs []int64
			for _, nid := range ids {
				if nid > 0 && !seen[nid] {
					seen[nid] = true
					npcIDs = append(npcIDs, nid)
				}
			}
			sort.Slice(npcIDs, func(i, j int) bool { return npcIDs[i] < npcIDs[j] })
			if len(npcIDs) == 0 || !has("item", itemID) {
				continue
			}
			var good []int64
			for _, nid := range npcIDs {
				if has("npc", nid) {
					good = append(good, nid)
				}
			}
			if len(good) == 0 {
				continue
			}
			src := FFProvBase + " / vend"
			env := soldByEnvelope{NPCIDs: good, Count: len(good), Attribution: FFAttribution, Source: src, TargetBuild: FFBuild, SliceBuild: FFSliceBuild, SourceCommit: FFCommit}
			out = appendOut(out, origin, "item_source", itemID, "sold_by", src, env)
		case origin == FFOriginKey && r.RecordKind == "ffdb:start":
			itemID, err1 := strconv.ParseInt(r.RecordKey, 10, 64)
			questID, ok2 := intFromAny(p["value"])
			if err1 != nil || !ok2 || itemID <= 0 || questID <= 0 {
				continue
			}
			if !has("item", itemID) || !has("quest", questID) {
				continue
			}
			if starterByQuest[questID] == nil {
				starterByQuest[questID] = map[int64]bool{}
			}
			starterByQuest[questID][itemID] = true
		case origin == FFOriginKey && r.RecordKind == "ffdb:drop":
			npcID, err := strconv.ParseInt(r.RecordKey, 10, 64)
			if err != nil || npcID <= 0 {
				continue
			}
			arr, ok := p["value"].([]any)
			if !ok || len(arr)%2 != 0 {
				continue
			}
			for i := 0; i < len(arr); i += 2 {
				itemID, ok1 := intFromAny(arr[i])
				chance, ok2 := intFromAny(arr[i+1])
				if !ok1 || !ok2 || itemID <= 0 || chance < 0 || chance > 10000 {
					continue
				}
				pr := npcItemPair{npcID: npcID, itemID: itemID}
				if seenPair[pr] {
					continue
				}
				seenPair[pr] = true
				if !has("item", itemID) || !has("npc", npcID) {
					continue
				}
				if dropByItem[itemID] == nil {
					dropByItem[itemID] = map[int64]dropEntry{}
				}
				if _, exists := dropByItem[itemID][npcID]; !exists {
					dropByItem[itemID][npcID] = dropEntry{NPCID: npcID, ChancePer10000: chance}
				}
			}
		}
	}
	// starter_items grouped emission (sorted questIDs, sorted itemIDs).
	questIDs := make([]int64, 0, len(starterByQuest))
	for q := range starterByQuest {
		questIDs = append(questIDs, q)
	}
	sort.Slice(questIDs, func(i, j int) bool { return questIDs[i] < questIDs[j] })
	for _, qid := range questIDs {
		items := make([]int64, 0, len(starterByQuest[qid]))
		for id := range starterByQuest[qid] {
			items = append(items, id)
		}
		sort.Slice(items, func(i, j int) bool { return items[i] < items[j] })
		links := make([]starterLink, 0, len(items))
		for _, id := range items {
			links = append(links, starterLink{ID: id, Kind: "item"})
		}
		out = appendOut(out, FFOriginKey, "quest", qid, "starter_items", FFProvBase+" / start", links)
	}
	// dropped_by grouped emission (sorted by npcID within each item).
	itemIDs := make([]int64, 0, len(dropByItem))
	for id := range dropByItem {
		itemIDs = append(itemIDs, id)
	}
	sort.Slice(itemIDs, func(i, j int) bool { return itemIDs[i] < itemIDs[j] })
	for _, iid := range itemIDs {
		byNPC := dropByItem[iid]
		npcIDs := make([]int64, 0, len(byNPC))
		for n := range byNPC {
			npcIDs = append(npcIDs, n)
		}
		sort.Slice(npcIDs, func(i, j int) bool { return npcIDs[i] < npcIDs[j] })
		entries := make([]dropEntry, 0, len(npcIDs))
		for _, n := range npcIDs {
			entries = append(entries, byNPC[n])
		}
		src := FFProvBase + " / drop"
		env := droppedByEnvelope{NPCs: entries, Count: len(entries), Attribution: FFAttribution, Source: src, TargetBuild: FFBuild, SliceBuild: FFSliceBuild, SourceCommit: FFCommit}
		out = appendOut(out, FFOriginKey, "item_source", iid, "dropped_by", src, env)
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

// ExpectedCountsByKey is the full pinned-snapshot expectation (16 groups).
func ExpectedCountsByKey() map[string]int64 {
	return map[string]int64{
		"eglink-world|npc|name":                     6398,
		"eglink-world|npc|subname":                  1681,
		"eglink-world|object|name":                  6201,
		"eglink-world|object|type":                  6212,
		"eglink-world|quest|title":                  5378,
		"eglink-world|quest|level":                  5378,
		"eglink-world|quest|min_level":              5378,
		"eglink-world|quest|money":                  1702,
		"eglink-world|quest|type":                   5378,
		"eglink-world|quest|races":                  5378,
		"eglink-world|quest|zone":                   4197,
		"eglink-world|quest|description":            4948,
		"eglink-world|quest|objective_text":         4945,
		"foreverfraddons-db|item_source|sold_by":    3576,
		"foreverfraddons-db|quest|starter_items":    457,
		"foreverfraddons-db|item_source|dropped_by": 3469,
	}
}

// ValidateFullRun checks full-snapshot Vault and assertion counts (CLI dry-run only).
func ValidateFullRun(vaultEGLink, vaultFF int, assertions []AssertionOut) error {
	if vaultEGLink != ExpectedEGLinkVault || vaultFF != ExpectedFFVault {
		return fmt.Errorf("vault rows eglink-world=%d foreverfraddons-db=%d, want %d/%d", vaultEGLink, vaultFF, ExpectedEGLinkVault, ExpectedFFVault)
	}
	if len(assertions) != ExpectedAssertionTotal {
		return fmt.Errorf("assertions = %d, want %d", len(assertions), ExpectedAssertionTotal)
	}
	byOrigin := CountsByOrigin(assertions)
	if byOrigin[EGLinkOriginKey] != ExpectedEGLinkAssertions || byOrigin[FFOriginKey] != ExpectedFFAssertions {
		return fmt.Errorf("assertions by origin = %v, want eglink-world=%d foreverfraddons-db=%d", byOrigin, ExpectedEGLinkAssertions, ExpectedFFAssertions)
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
