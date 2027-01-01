package pgrarecjberprov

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
	ParserVersion = "rare-cjber-vault-v1"

	RareOriginKey        = "foreverdb-rare-npc"
	DefaultRareGz        = "/home/ian/notthott-external/forever.json.gz"
	PinnedRareGzSHA256   = "939f51a1ed5f7631f6b1d846d6a086f279ff295ff356447a597c4ba79632efee"
	RareSourceCommit     = "c739c0abd6a98f0e31c386e0c980b3390ca6abd8"
	RareDataHash         = "0c26da723291724e"
	RareMetaBuild        = "2026-12-22"
	RareArtifactBuild    = "1.60.1.71542"
	RareLayerTargetBuild = "1.60.1.71619"
	RareEntryCount       = 414
	RareLayer            = "community:foreverdb"
	RareSourceLabel      = "community:foreverdb rarenpc"
	RareLicenseSPDX      = "GPL-3.0"
	RareAttribution      = "Data from ForeverDB.net (https://foreverdb.net)"
	RareRepoURL          = "https://foreverdb.net"

	CJOriginKey         = "cjber-tweaks-dungeons"
	DefaultCJSqlite     = "/home/ian/notthott-data/annot-cjber-2026-12-22.sqlite"
	PinnedCJSHA256      = "7dba40fe4ea4c9365ecaceeb736e90db81977a46d74edff258d4be63c3004e32"
	CJCommit            = "109698d4c5ecee59986edc5d12827778ea29ffdb"
	CJBuild             = "1.60.1.71542"
	CJLayer             = "annot:cjber"
	CJSourceLabel       = "cjber/tweaks-forever"
	DefaultTweaksDir    = "/home/ian/notthott-external/cjber/tweaks-forever"
	TweaksLicenseSHA256 = "3972dc9744f6499f0f9b2dbf76696f2ae7ad8af9b23dde66d6af86c9dfb36986"
	TweaksTocSHA256     = "e8cec4ad695424d2d8aa2550d0e032d3e44cc700b8e6b7897d7954a2a25483c9"
	CJLicenseSPDX       = "GPL-3.0-or-later"

	ProdDBName = "oracle_v3_gqfill_f882c777"

	ExpectedRareVault      = 415
	ExpectedCJVault        = 63
	ExpectedVaultTotal     = 478
	ExpectedRareAssertions = 15829
	ExpectedCJAssertions   = 60
	ExpectedAssertionTotal = 15889
)

type VaultRow struct {
	OriginKey  string
	RecordKind string
	RecordKey  string
	Payload    map[string]any
}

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
		if err == nil {
			return int64(f), true
		}
		return 0, false
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		if err == nil {
			return n, true
		}
		return 0, false
	default:
		return 0, false
	}
}

func floatFromAny(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	default:
		return 0, false
	}
}

func numericEntityID(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

func sortAssertions(in []AssertionOut) {
	sort.Slice(in, func(i, j int) bool {
		a, b := in[i], in[j]
		if a.OriginKey != b.OriginKey {
			return a.OriginKey < b.OriginKey
		}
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

// BuildAssertions is a pure function: rare complement over npc_rare entities
// plus CJBEr dungeon_zones/entrance filtered by entitySet.
func BuildAssertions(rows []VaultRow, entitySet map[string]bool) ([]AssertionOut, error) {
	out := []AssertionOut{}
	// Rare branch.
	listed := map[int64]bool{}
	for _, r := range rows {
		if r.RecordKind != "rare:rarenpc" {
			continue
		}
		if r.Payload == nil {
			continue
		}
		if id, ok := intFromAny(r.Payload["id"]); ok {
			listed[id] = true
		}
	}
	var rareIDs []int64
	for k := range entitySet {
		if !strings.HasPrefix(k, "npc_rare:") {
			continue
		}
		id, err := strconv.ParseInt(strings.TrimPrefix(k, "npc_rare:"), 10, 64)
		if err != nil {
			continue
		}
		rareIDs = append(rareIDs, id)
	}
	sort.Slice(rareIDs, func(i, j int) bool { return rareIDs[i] < rareIDs[j] })
	for _, eid := range rareIDs {
		v := "not_listed"
		if listed[eid] {
			v = "listed"
		}
		vb, _ := json.Marshal(v)
		out = append(out, AssertionOut{
			Kind: "npc_rare", EntityID: strconv.FormatInt(eid, 10), Property: "status",
			ValueJSON: vb, Rank: "preferred", OriginKey: RareOriginKey,
			Layer: RareLayer, Source: RareSourceLabel, SourceCommit: RareSourceCommit,
			TargetBuild: RareLayerTargetBuild,
		})
	}
	// CJBEr dungeon_zones.
	zonesByIMap := map[int64]map[int64]bool{}
	for _, r := range rows {
		if r.RecordKind != "cjber:dungeon_zones" || r.Payload == nil {
			continue
		}
		imap, ok1 := intFromAny(r.Payload["instance_map_id"])
		zumap, ok2 := intFromAny(r.Payload["zone_ui_map_id"])
		if !ok1 || !ok2 {
			continue
		}
		if zonesByIMap[imap] == nil {
			zonesByIMap[imap] = map[int64]bool{}
		}
		zonesByIMap[imap][zumap] = true
	}
	var imaps []int64
	for imap := range zonesByIMap {
		imaps = append(imaps, imap)
	}
	sort.Slice(imaps, func(i, j int) bool { return imaps[i] < imaps[j] })
	for _, imap := range imaps {
		set := zonesByIMap[imap]
		if len(set) == 0 {
			continue
		}
		if !entitySet["dungeon:"+strconv.FormatInt(imap, 10)] {
			continue
		}
		zones := make([]int64, 0, len(set))
		for z := range set {
			zones = append(zones, z)
		}
		sort.Slice(zones, func(i, j int) bool { return zones[i] < zones[j] })
		vb, _ := json.Marshal(zones)
		out = append(out, AssertionOut{
			Kind: "dungeon", EntityID: strconv.FormatInt(imap, 10), Property: "dungeon_zones",
			ValueJSON: vb, Rank: "preferred", OriginKey: CJOriginKey,
			Layer: CJLayer, Source: CJSourceLabel, SourceCommit: CJCommit,
			TargetBuild: CJBuild,
		})
	}
	// CJBEr entrance.
	type ent struct {
		imap, uimap int64
		x, y        float64
	}
	var ents []ent
	for _, r := range rows {
		if r.RecordKind != "cjber:dungeon_entrances" || r.Payload == nil {
			continue
		}
		imap, ok1 := intFromAny(r.Payload["instance_map_id"])
		uimap, ok2 := intFromAny(r.Payload["ui_map_id"])
		x, ok3 := floatFromAny(r.Payload["x"])
		y, ok4 := floatFromAny(r.Payload["y"])
		if !ok1 || !ok2 || !ok3 || !ok4 {
			continue
		}
		ents = append(ents, ent{imap, uimap, x, y})
	}
	sort.Slice(ents, func(i, j int) bool { return ents[i].imap < ents[j].imap })
	for _, e := range ents {
		if !entitySet["dungeon:"+strconv.FormatInt(e.imap, 10)] {
			continue
		}
		vb, _ := json.Marshal(struct {
			UIMap int64   `json:"ui_map"`
			X     float64 `json:"x"`
			Y     float64 `json:"y"`
		}{e.uimap, e.x, e.y})
		out = append(out, AssertionOut{
			Kind: "dungeon", EntityID: strconv.FormatInt(e.imap, 10), Property: "entrance",
			ValueJSON: vb, Rank: "preferred", OriginKey: CJOriginKey,
			Layer: CJLayer, Source: CJSourceLabel, SourceCommit: CJCommit,
			TargetBuild: CJBuild,
		})
	}
	sortAssertions(out)
	return out, nil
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

func CountsByOrigin(in []AssertionOut) map[string]int64 {
	m := map[string]int64{}
	for _, a := range in {
		m[a.OriginKey]++
	}
	return m
}

func ExpectedCountsByKey() map[string]int64 {
	return map[string]int64{
		"foreverdb-rare-npc|npc_rare|status":          15829,
		"cjber-tweaks-dungeons|dungeon|dungeon_zones": 35,
		"cjber-tweaks-dungeons|dungeon|entrance":      25,
	}
}

func ValidateFullRun(vaultRare, vaultCJ int, assertions []AssertionOut) error {
	if vaultRare != ExpectedRareVault || vaultCJ != ExpectedCJVault {
		return fmt.Errorf("vault rows rare=%d cjber=%d, want %d/%d", vaultRare, vaultCJ, ExpectedRareVault, ExpectedCJVault)
	}
	if len(assertions) != ExpectedAssertionTotal {
		return fmt.Errorf("assertions = %d, want %d", len(assertions), ExpectedAssertionTotal)
	}
	byOrigin := CountsByOrigin(assertions)
	if byOrigin[RareOriginKey] != ExpectedRareAssertions || byOrigin[CJOriginKey] != ExpectedCJAssertions || len(byOrigin) != 2 {
		return fmt.Errorf("assertions by origin = %v, want %s=%d %s=%d", byOrigin, RareOriginKey, ExpectedRareAssertions, CJOriginKey, ExpectedCJAssertions)
	}
	want := ExpectedCountsByKey()
	got := CountsByKey(assertions)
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
