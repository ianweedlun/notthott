package pgclientitembase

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
	OriginKey          = "client-db2-item-base"
	DefaultSQLitePath  = "/home/ian/notthott-data/wowf-1.60.1.71619.sqlite"
	PinnedSQLiteSHA256 = "88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad"
	TargetBuild        = "1.60.1.71619"
	ParserVersion      = "item-base-v1"
	ProdDBName         = "oracle_v3_gqfill_f882c777"

	ExpectedItemCount       = 32080
	ExpectedItemSparseCount = 25305
	ExpectedVaultTotal      = 57385
	ExpectedAssertionTotal  = 310435
)

// VaultRow is one source_records payload.
type VaultRow struct {
	RecordKind string
	RecordKey  string
	Payload    map[string]any
}

// AssertionOut is one desired statement_assertions row (source_commit NULL).
type AssertionOut struct {
	Kind        string
	EntityID    string
	Property    string
	ValueJSON   []byte
	Rank        string
	OriginKey   string
	Layer       string
	Source      string
	TargetBuild string
}

func intField(m map[string]any, k string) (int64, bool) {
	v, ok := m[k]
	if !ok || v == nil {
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
		n, err := x.Int64()
		if err != nil {
			// Fall through float parsing for exponent forms.
			f, ferr := x.Float64()
			if ferr != nil {
				return 0, false
			}
			return int64(f), true
		}
		return n, true
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

func strField(m map[string]any, k string) (string, bool) {
	v, ok := m[k]
	if !ok || v == nil {
		return "", false
	}
	s, ok := v.(string)
	if !ok {
		return "", false
	}
	return s, true
}

func marshalVal(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func appendOut(out []AssertionOut, kind string, iid int64, property string, val any, source string) []AssertionOut {
	return append(out, AssertionOut{
		Kind:        kind,
		EntityID:    strconv.FormatInt(iid, 10),
		Property:    property,
		ValueJSON:   marshalVal(val),
		Rank:        "preferred",
		OriginKey:   OriginKey,
		Layer:       "client",
		Source:      source,
		TargetBuild: TargetBuild,
	})
}

// BuildAssertions is the pure Vault -> Ledger projection for Item/ItemSparse.
func BuildAssertions(rows []VaultRow, entitySet map[string]bool) ([]AssertionOut, error) {
	sparse := map[int64]map[string]any{}
	itemIcon := map[int64]int64{}
	itemClass := map[int64][2]int64{}
	for _, r := range rows {
		switch r.RecordKind {
		case "ItemSparse":
			if id, ok := intField(r.Payload, "ID"); ok {
				sparse[id] = r.Payload
			}
		case "Item":
			id, ok := intField(r.Payload, "ID")
			if !ok {
				continue
			}
			if icon, ok := intField(r.Payload, "IconFileDataID"); ok {
				itemIcon[id] = icon
			}
			classID, ok1 := intField(r.Payload, "ClassID")
			subID, ok2 := intField(r.Payload, "SubclassID")
			if ok1 && ok2 {
				itemClass[id] = [2]int64{classID, subID}
			}
		}
	}
	union := map[int64]bool{}
	for id := range sparse {
		union[id] = true
	}
	for id := range itemIcon {
		union[id] = true
	}
	iids := make([]int64, 0, len(union))
	for id := range union {
		iids = append(iids, id)
	}
	sort.Slice(iids, func(i, j int) bool { return iids[i] < iids[j] })

	var out []AssertionOut
	hasItem := func(iid int64) bool {
		return entitySet["item:"+strconv.FormatInt(iid, 10)]
	}
	hasDetail := func(iid int64) bool {
		return entitySet["item_detail:"+strconv.FormatInt(iid, 10)]
	}
	for _, iid := range iids {
		sp, hasSp := sparse[iid]
		// item.name
		if hasSp && hasItem(iid) {
			if s, ok := strField(sp, "Display_lang"); ok {
				out = appendOut(out, "item", iid, "name", strings.TrimRight(s, " \t\r\n"), "client")
			}
		}
		// item.icon_id
		if icon, ok := itemIcon[iid]; ok && hasItem(iid) {
			out = appendOut(out, "item", iid, "icon_id", icon, "client")
		}
		if hasSp && hasItem(iid) {
			if v, ok := intField(sp, "OverallQualityID"); ok {
				out = appendOut(out, "item", iid, "quality", v, "client")
			}
			if v, ok := intField(sp, "ItemLevel"); ok {
				out = appendOut(out, "item", iid, "item_level", v, "client")
			}
			if v, ok := intField(sp, "RequiredLevel"); ok {
				out = appendOut(out, "item", iid, "required_level", v, "client")
			}
			if v, ok := intField(sp, "InventoryType"); ok {
				out = appendOut(out, "item", iid, "inventory_type", v, "client")
			}
			if v, ok := intField(sp, "SellPrice"); ok {
				out = appendOut(out, "item", iid, "sell_price", v, "client")
			}
			if v, ok := intField(sp, "BuyPrice"); ok {
				out = appendOut(out, "item", iid, "buy_price", v, "client")
			}
			if v, ok := intField(sp, "AllowableClass"); ok {
				out = appendOut(out, "item", iid, "allowable_class", v, "client:ItemSparse.AllowableClass")
			}
		}
		if hasSp && hasDetail(iid) {
			if s, ok := strField(sp, "Description_lang"); ok {
				out = appendOut(out, "item_detail", iid, "description", s, "client:ItemSparse.Description_lang")
			}
			if cls, ok := itemClass[iid]; ok {
				out = appendOut(out, "item_detail", iid, "class_id", cls[0], "client:Item.ClassID")
				out = appendOut(out, "item_detail", iid, "subclass_id", cls[1], "client:Item.SubclassID")
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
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
		return a.Source < b.Source
	})
	if out == nil {
		out = []AssertionOut{}
	}
	return out, nil
}

// AssertionDigest hashes sorted assertions.
func AssertionDigest(in []AssertionOut) string {
	out := append([]AssertionOut(nil), in...)
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Property != b.Property {
			return a.Property < b.Property
		}
		ai, _ := strconv.ParseInt(a.EntityID, 10, 64)
		bi, _ := strconv.ParseInt(b.EntityID, 10, 64)
		return ai < bi
	})
	h := sha256.New()
	for _, a := range out {
		fmt.Fprintf(h, "%s\x1f%s\x1f%s\x1f%s\n", a.Kind, a.Property, a.EntityID, string(a.ValueJSON))
	}
	return hex.EncodeToString(h.Sum(nil))
}

// CountsByKey returns "<kind>.<property>" counts.
func CountsByKey(in []AssertionOut) map[string]int64 {
	m := map[string]int64{}
	for _, a := range in {
		m[a.Kind+"."+a.Property]++
	}
	return m
}

// ExpectedCountsByKey is the full pinned-snapshot expectation.
func ExpectedCountsByKey() map[string]int64 {
	return map[string]int64{
		"item.name":               25305,
		"item.icon_id":            32080,
		"item.quality":            25305,
		"item.item_level":         25305,
		"item.required_level":     25305,
		"item.inventory_type":     25305,
		"item.sell_price":         25305,
		"item.buy_price":          25305,
		"item.allowable_class":    25305,
		"item_detail.description": 25305,
		"item_detail.class_id":    25305,
		"item_detail.subclass_id": 25305,
	}
}

// ValidateFullRun checks full-snapshot counts (CLI-level only).
func ValidateFullRun(vaultRows int, assertions []AssertionOut) error {
	if vaultRows != ExpectedVaultTotal {
		return fmt.Errorf("vault rows = %d, want %d", vaultRows, ExpectedVaultTotal)
	}
	if len(assertions) != ExpectedAssertionTotal {
		return fmt.Errorf("assertions = %d, want %d", len(assertions), ExpectedAssertionTotal)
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
