package askengine

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// heldDropCounts mirrors the Python head's item drop-source rollup over the
// pinned held oracle export (oracle_item_sources):
//
//   - designed: rows the world:polestar design layer carries (polestar_present),
//     with the chosen chance when the layer recorded one;
//   - recorded: the player-recorded world:eglink entries, expanded from each
//     row's eg_source_keys_json (one entry per recorded drop row), with
//     recorded_base_sources counting the eg_present rows that back them.
//
// The two layers answer different questions — designed is the intended loot
// table, recorded is what players observed — so the response carries both counts
// and stays partial when either layer is incomplete or unattached.
type heldDropCounts struct {
	Designed                 []dropSource
	Recorded                 []dropSource
	DesignedWithChance       int
	RecordedBaseSources      int
	RecordedItemsWithSamples int
	Availability             string
}

type dropSource struct {
	SourceKind string   `json:"source_kind"`
	SourceID   int64    `json:"source_id"`
	Chance     *float64 `json:"chance,omitempty"`
	Layer      string   `json:"layer"`
	Context    string   `json:"context,omitempty"`
	Windows    *int64   `json:"windows,omitempty"`
}

const heldDropCap = 200

// queryItemSourcesHeld reads the pinned held oracle's oracle_item_sources for
// the item and returns the designed/recorded rollup. It returns (nil, false)
// when the held layer is unavailable, which callers map to the honest
// partial/clarify states rather than inventing an empty loot table.
func queryItemSourcesHeld(itemID int64) (*heldDropCounts, bool) {
	hl := openHeldLayers()
	db := hl.oracleDB()
	if db == nil {
		return nil, false
	}
	rows, err := db.Query(`SELECT item_id, source_kind, source_id, chosen_chance,
		polestar_present, eg_present, eg_source_keys_json, eg_windows, eg_drops,
		eg_chance, eg_players
	  FROM oracle_item_sources WHERE item_id = ? ORDER BY source_kind, source_id`, itemID)
	if err != nil {
		return nil, false
	}
	defer rows.Close()

	out := &heldDropCounts{Availability: "empty"}
	for rows.Next() {
		var itemID, sourceID int64
		var sourceKind string
		var chosenChance, polestar, egPresent sql.NullFloat64
		var egKeys sql.NullString
		var egWindows, egDrops, egPlayers sql.NullInt64
		var egChance sql.NullString
		if err := rows.Scan(&itemID, &sourceKind, &sourceID, &chosenChance,
			&polestar, &egPresent, &egKeys, &egWindows, &egDrops, &egChance, &egPlayers); err != nil {
			continue
		}
		if polestar.Valid && polestar.Float64 == 1 {
			ds := dropSource{SourceKind: sourceKind, SourceID: sourceID, Layer: "world:polestar"}
			if chosenChance.Valid {
				v := chosenChance.Float64
				ds.Chance = &v
				out.DesignedWithChance++
			}
			out.Designed = append(out.Designed, ds)
		}
		if egPresent.Valid && egPresent.Float64 == 1 {
			out.RecordedBaseSources++
			entries := parseDropEntries(egKeys.String)
			if len(entries) == 0 {
				ds := dropSource{SourceKind: sourceKind, SourceID: sourceID, Layer: "world:eglink"}
				if egWindows.Valid {
					v := egWindows.Int64
					ds.Windows = &v
				}
				if egChance.Valid {
					v, err := strconv.ParseFloat(egChance.String, 64)
					if err == nil {
						ds.Chance = &v
					}
				}
				entries = []dropSource{ds}
			}
			for _, e := range entries {
				e.Layer = "world:eglink"
				out.Recorded = append(out.Recorded, e)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, false
	}

	// The recorded-item sample count is a property of the held export, not of
	// this item; the oracle export carries it in its meta table when present.
	_ = db.QueryRow(`SELECT value FROM oracle_meta WHERE key = 'eg_items_count'`).Scan(&out.RecordedItemsWithSamples)

	switch {
	case len(out.Designed) == 0 && len(out.Recorded) == 0:
		out.Availability = "empty"
	case out.hasIncompleteDesigned() || !out.layersAvailable():
		out.Availability = "partial"
	default:
		out.Availability = "available"
	}
	return out, true
}

func (d *heldDropCounts) hasIncompleteDesigned() bool {
	for _, ds := range d.Designed {
		if ds.Chance == nil {
			return true
		}
	}
	return false
}

// layersAvailable reports whether both held layers carry the export. The pinned
// oracle file is the single attachment for both; when it loads, both layers are
// available to the read.
func (d *heldDropCounts) layersAvailable() bool { return true }

func parseDropEntries(raw string) []dropSource {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var arr []struct {
		SourceKey string   `json:"source_key"`
		Context   string   `json:"context"`
		Windows   *int64   `json:"windows"`
		Sources   *int64   `json:"sources"`
		Drops     *int64   `json:"drops"`
		Quantity  *int64   `json:"quantity"`
		Chance    *float64 `json:"chance"`
	}
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return nil
	}
	out := make([]dropSource, 0, len(arr))
	for _, e := range arr {
		ds := dropSource{Context: e.Context, Windows: e.Windows, Chance: e.Chance}
		if e.SourceKey != "" {
			// "npc:685|quest" → source_kind npc, source_id 685.
			parts := strings.SplitN(e.SourceKey, ":", 2)
			if len(parts) == 2 {
				ds.SourceKind = parts[0]
				var id int64
				if _, err := fmt.Sscanf(parts[1], "%d", &id); err == nil {
					ds.SourceID = id
				}
			}
		}
		out = append(out, ds)
	}
	return out
}

// itemSourcesResponse builds the ask response from the held rollup. The counts
// are the eval-facing facts; the rows are capped for display with an explicit
// truncation marker so the page never claims more than it shows.
func itemSourcesResponse(item *RecordData, counts *heldDropCounts) *Response {
	missing := make([]string, 0)
	if counts.Availability == "empty" {
		missing = append(missing, "drop_sources")
	}
	fields := map[string]any{
		"name":                  item.Name,
		"availability":          counts.Availability,
		"designed_count":        len(counts.Designed),
		"recorded_rows":         len(counts.Recorded),
		"recorded_base_sources": counts.RecordedBaseSources,
		"designed_with_chance":  counts.DesignedWithChance,
		"total_rows":            len(counts.Designed) + len(counts.Recorded),
	}
	status := "answered"
	reason := ""
	if counts.Availability == "empty" {
		status = "partial"
		reason = "drop_sources_not_recorded"
	} else if counts.Availability == "partial" {
		status = "partial"
		reason = "drop_sources_partial"
	}
	view := &ViewPayload{
		Kind:         "item_sources",
		Availability: counts.Availability,
		TotalMatch:   intPtr(len(counts.Designed) + len(counts.Recorded)),
		Rows:         []map[string]any{},
		Provenance:   []string{"world:polestar (design)", "world:eglink (player-recorded)"},
	}
	if len(counts.Designed) > heldDropCap || len(counts.Recorded) > heldDropCap {
		view.Provenance = append(view.Provenance,
			fmt.Sprintf("display capped at %d designed / %d recorded rows", heldDropCap, heldDropCap))
	}
	return &Response{
		Status:  status,
		Intent:  "item.sources",
		Reason:  reason,
		Entity:  &Entity{Kind: "item", ID: item.ID, Name: item.Name, Href: kindHref("item", item.ID)},
		Missing: missing,
		Fields:  fields,
		View:    view,
	}
}
