// Package vendor imports EG Link vendor observations (vendors.json) and synthesizes
// canonical Wikibase statements for kind="vendor".
package vendor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
)

const (
	Layer  = eglink.Layer
	Source = "eglink/vendors.json"
)

// StockEntry is one item sold by a vendor.
type StockEntry struct {
	ItemID         int64            `json:"item_id"`
	Name           string           `json:"name,omitempty"`
	Stack          *int64           `json:"stack,omitempty"`
	Costs          map[string]int64 `json:"costs,omitempty"`
	EntrySources   *int64           `json:"entry_sources,omitempty"`
	ClientBuyPrice *int64           `json:"client_buy_price,omitempty"`
	PriceKey5Match *bool            `json:"price_key5_match,omitempty"`
}

// Position is an observed vendor world/UI-map coordinate.
type Position struct {
	UIMap  *int64   `json:"ui_map,omitempty"`
	MapX   *float64 `json:"map_x,omitempty"`
	MapY   *float64 `json:"map_y,omitempty"`
	WorldX *float64 `json:"world_x,omitempty"`
	WorldY *float64 `json:"world_y,omitempty"`
	ZoneID *int64   `json:"zone_id,omitempty"`
}

// VendorRow is one parsed vendor from eglink/vendors.json.
type VendorRow struct {
	NPCID         int64
	Name          string
	EntriesCount  int
	DistinctItems int
	Visits        *int64
	Sources       *int64
	LastSeen      string
	Repairs       bool
	Positions     []Position
	Stock         []StockEntry
}

// Load reads and parses eglink/vendors.json.
func Load(eglinkDir string, cl *client.Data) ([]VendorRow, error) {
	if eglinkDir == "" {
		eglinkDir = eglink.DefaultSrcDir
	}
	path := filepath.Join(eglinkDir, "vendors.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	var doc struct {
		Vendors map[string]struct {
			Name      string  `json:"name"`
			Visits    *int64  `json:"visits"`
			Sources   *int64  `json:"sources"`
			LastSeen  string  `json:"lastSeen"`
			Repairs   any     `json:"repairs"`
			Positions []struct {
				UIMap  *int64   `json:"uiMap"`
				MapX   *float64 `json:"mapX"`
				MapY   *float64 `json:"mapY"`
				WorldX *float64 `json:"worldX"`
				WorldY *float64 `json:"worldY"`
			} `json:"positions"`
			Entries map[string]struct {
				ItemID  *int64           `json:"itemId"`
				Name    string           `json:"name"`
				Stack   *int64           `json:"stack"`
				Costs   map[string]int64 `json:"costs"`
				Sources *int64           `json:"sources"`
			} `json:"entries"`
		} `json:"vendors"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}

	ids := make([]int64, 0, len(doc.Vendors))
	byID := make(map[int64]string, len(doc.Vendors))
	for k := range doc.Vendors {
		id, err := strconv.ParseInt(k, 10, 64)
		if err != nil {
			continue
		}
		ids = append(ids, id)
		byID[id] = k
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })

	out := make([]VendorRow, 0, len(ids))
	for _, nid := range ids {
		v := doc.Vendors[byID[nid]]

		// Parse and sort stock entries by item_id ascending.
		type rawItem struct {
			id   int64
			name string
			st   *int64
			co   map[string]int64
			src  *int64
		}
		var items []rawItem
		for k, e := range v.Entries {
			var iid int64
			if e.ItemID != nil {
				iid = *e.ItemID
			} else if len(k) > 5 && k[:5] == "item:" {
				parsed, err := strconv.ParseInt(k[5:], 10, 64)
				if err != nil {
					continue
				}
				iid = parsed
			} else {
				continue
			}
			items = append(items, rawItem{
				id:   iid,
				name: e.Name,
				st:   e.Stack,
				co:   e.Costs,
				src:  e.Sources,
			})
		}
		sort.Slice(items, func(i, j int) bool { return items[i].id < items[j].id })

		seenItem := make(map[int64]bool, len(items))
		stock := make([]StockEntry, 0, len(items))
		for _, it := range items {
			if seenItem[it.id] {
				continue
			}
			seenItem[it.id] = true

			var buyPrice *int64
			itemName := it.name
			if cl != nil {
				if sp, ok := cl.ItemSparse[it.id]; ok {
					buyPrice = sp.BuyPrice
					if sp.DisplayLang != nil && *sp.DisplayLang != "" {
						itemName = *sp.DisplayLang
					}
				}
			}

			var k5Match *bool
			if it.co != nil {
				if k5, ok := it.co["5"]; ok {
					m := buyPrice != nil && k5 == *buyPrice
					k5Match = &m
				}
			}

			stock = append(stock, StockEntry{
				ItemID:         it.id,
				Name:           itemName,
				Stack:          it.st,
				Costs:          it.co,
				EntrySources:   it.src,
				ClientBuyPrice: buyPrice,
				PriceKey5Match: k5Match,
			})
		}

		var positions []Position
		for _, p := range v.Positions {
			pos := Position{
				UIMap:  p.UIMap,
				MapX:   p.MapX,
				MapY:   p.MapY,
				WorldX: p.WorldX,
				WorldY: p.WorldY,
			}
			if cl != nil && p.UIMap != nil {
				if zid, ok := cl.UIMapToArea[*p.UIMap]; ok && zid > 0 {
					z := zid
					pos.ZoneID = &z
				}
			}
			positions = append(positions, pos)
		}

		repairs := false
		switch r := v.Repairs.(type) {
		case bool:
			repairs = r
		case float64:
			repairs = r != 0
		}

		out = append(out, VendorRow{
			NPCID:         nid,
			Name:          v.Name,
			EntriesCount:  len(items),
			DistinctItems: len(stock),
			Visits:        v.Visits,
			Sources:       v.Sources,
			LastSeen:      v.LastSeen,
			Repairs:       repairs,
			Positions:     positions,
			Stock:         stock,
		})
	}
	return out, nil
}

// ToStatements converts loaded vendor rows into canonical Wikibase statements.
func ToStatements(rows []VendorRow, targetBuild string) ([]oracle2.StatementInput, error) {
	stmts := make([]oracle2.StatementInput, 0, len(rows)*8)
	add := func(eid, prop string, val any) error {
		if val == nil {
			return nil
		}
		vj, err := pipeline.CanonJSON(val)
		if err != nil {
			return err
		}
		stmts = append(stmts, oracle2.StatementInput{
			GUID:         fmt.Sprintf("vendor:%s:%s:1", eid, prop),
			Kind:         "vendor",
			EntityID:     eid,
			Property:     prop,
			ValueJSON:    vj,
			Rank:         "normal",
			Layer:        Layer,
			Source:       Source,
			SourceCommit: eglink.SourceCommit,
			TargetBuild:  eglink.TargetBuild,
		})
		return nil
	}

	for _, v := range rows {
		eid := strconv.FormatInt(v.NPCID, 10)
		if v.Name != "" {
			if err := add(eid, "name", v.Name); err != nil {
				return nil, err
			}
		}
		if err := add(eid, "entries_count", v.EntriesCount); err != nil {
			return nil, err
		}
		if err := add(eid, "distinct_items", v.DistinctItems); err != nil {
			return nil, err
		}
		if v.Visits != nil {
			if err := add(eid, "visits", *v.Visits); err != nil {
				return nil, err
			}
		}
		if v.Sources != nil {
			if err := add(eid, "sources", *v.Sources); err != nil {
				return nil, err
			}
		}
		if v.LastSeen != "" {
			if err := add(eid, "last_seen", v.LastSeen); err != nil {
				return nil, err
			}
		}
		if err := add(eid, "repairs", v.Repairs); err != nil {
			return nil, err
		}
		if len(v.Positions) > 0 {
			if err := add(eid, "positions", v.Positions); err != nil {
				return nil, err
			}
		}
		if len(v.Stock) > 0 {
			if err := add(eid, "stock", v.Stock); err != nil {
				return nil, err
			}
		}
	}
	return stmts, nil
}
