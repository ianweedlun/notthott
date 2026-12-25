package askengine

import "fmt"

// heldDropCounts is the item drop-source rollup the held oracle export used to
// serve (oracle_item_sources): designed = the world:polestar design layer,
// recorded = the world:eglink player-recorded entries. The Go cookbook now
// emits this rollup into the statement model (kind item_source), so the counts
// come from PG.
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

const heldDropCap = 100

func (d *heldDropCounts) hasIncompleteDesigned() bool {
	for _, ds := range d.Designed {
		if ds.Chance == nil {
			return true
		}
	}
	return false
}

func dropSourceRow(ds dropSource, tier string) map[string]any {
	row := map[string]any{
		"tier": tier, "source_kind": ds.SourceKind, "source_id": ds.SourceID,
		"layer": ds.Layer,
	}
	if ds.Chance != nil {
		row["chance"] = *ds.Chance
	} else {
		row["chance"] = nil
	}
	if ds.Context != "" {
		row["context"] = ds.Context
	}
	if ds.Windows != nil {
		row["windows"] = *ds.Windows
	}
	return row
}

// itemSourcesResponse builds the ask response from the PG rollup. The counts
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
	gaps := []GapEntry{}
	switch counts.Availability {
	case "empty":
		status = "partial"
		reason = "drop_sources_not_recorded"
	case "partial":
		status = "partial"
		reason = ""
		noChance := len(counts.Designed) - counts.DesignedWithChance
		if noChance > 0 {
			gaps = append(gaps, GapEntry{Code: "chance_not_recorded", Count: intPtr(noChance)})
		}
	}
	designedRows := make([]map[string]any, 0, len(counts.Designed))
	for i, ds := range counts.Designed {
		if i >= heldDropCap {
			break
		}
		designedRows = append(designedRows, dropSourceRow(ds, "designed"))
	}
	recordedRows := make([]map[string]any, 0, len(counts.Recorded))
	for i, ds := range counts.Recorded {
		if i >= heldDropCap {
			break
		}
		recordedRows = append(recordedRows, dropSourceRow(ds, "recorded"))
	}
	combined := make([]map[string]any, 0, len(designedRows)+len(recordedRows))
	combined = append(combined, designedRows...)
	for _, r := range recordedRows {
		if len(combined) >= heldDropCap {
			break
		}
		combined = append(combined, r)
	}
	total := len(counts.Designed) + len(counts.Recorded)
	truncated := len(counts.Designed) > heldDropCap || len(counts.Recorded) > heldDropCap
	alt := fmt.Sprintf("%s: %d designed, %d recorded drop sources", item.Name, len(counts.Designed), len(counts.Recorded))
	if counts.Availability == "empty" {
		alt = fmt.Sprintf("No drop source recorded for %s; this is not a claim that the item does not drop.", item.Name)
	}
	if len(alt) > 240 {
		alt = alt[:240]
	}
	view := &ViewPayload{
		Kind:         "item_sources",
		Cap:          heldDropCap,
		Alt:          alt,
		Item:         &ViewItemRef{ID: item.ID, Name: item.Name},
		Availability: counts.Availability,
		Designed:     designedRows,
		Recorded:     recordedRows,
		Rows:         combined,
		TotalMatch:   intPtr(total),
		Truncated:    truncated,
		Gaps:         gaps,
		Provenance:   []string{},
	}
	normalizeView(view)
	view.Zone = nil
	view.ZoneCandidates = []ViewZone{}
	view.Filters = nil
	view.ByLevelBand = []ViewAreaBand{}
	view.Suggestions = []ViewAreaSuggestion{}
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
