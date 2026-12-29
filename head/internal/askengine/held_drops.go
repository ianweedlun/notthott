package askengine

import (
	"fmt"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// heldDropCounts is the item source rollup the held oracle export used to
// serve (oracle_item_sources): designed = the world:polestar design layer,
// recorded = the world:eglink player-recorded entries. The Go cookbook now
// emits this rollup into the statement model (kind item_source), so the counts
// come from PG. DroppedBy is the annot:foreverfraddons community loot table
// (item_source.dropped_by) and SoldByVendors is the shared held vendor union
// count (same reader as the item API/page).
type heldDropCounts struct {
	Designed                 []dropSource
	Recorded                 []dropSource
	DesignedWithChance       int
	RecordedBaseSources      int
	RecordedItemsWithSamples int
	Availability             string

	DroppedBy              []heldDropNPC
	DroppedByDeclaredCount int
	DroppedByAttribution   string
	DroppedBySource        string
	DroppedByBuild         string
	DroppedBySliceBuild    string
	DroppedBySourceCommit  string

	SoldByVendors int

	// CraftedBy is the annot:foreverfraddons recipe payload (item_source
	// crafted_by). CraftedByRows is the resolved-name field projection shared by
	// the answer fields and the craft answer body.
	CraftedBy                    *oracle2.HeldCraftedBy
	CraftedByRows                []map[string]any
	CraftedByLayer               string
	CraftedBySource              string
	CraftedByBuild               string
	CraftedByAttribution         string
	CraftedBySkillLineNameSource string
}

// heldDropNPC is one loot-drop NPC entry from item_source.dropped_by.
type heldDropNPC struct {
	NPCID          int64
	Name           string
	ChancePer10000 int64
}

type dropSource struct {
	SourceKind string   `json:"source_kind"`
	SourceID   int64    `json:"source_id"`
	Chance     *float64 `json:"chance,omitempty"`
	Layer      string   `json:"layer"`
	Context    string   `json:"context,omitempty"`
	Windows    *int64   `json:"windows,omitempty"`
}

const (
	heldDropCap            = 100
	droppedBySampleCap     = 10
	droppedByBodySampleCap = 5
)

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
	craftedRows := counts.CraftedByRows
	if craftedRows == nil {
		craftedRows = []map[string]any{}
	}
	fields := map[string]any{
		"name":                      item.Name,
		"availability":              counts.Availability,
		"designed_count":            len(counts.Designed),
		"recorded_rows":             len(counts.Recorded),
		"recorded_base_sources":     counts.RecordedBaseSources,
		"designed_with_chance":      counts.DesignedWithChance,
		"total_rows":                len(counts.Designed) + len(counts.Recorded),
		"dropped_by_count":          len(counts.DroppedBy),
		"dropped_by_declared_count": counts.DroppedByDeclaredCount,
		"sold_by_count":             counts.SoldByVendors,
		"crafted_by_total":          len(craftedRows),
		"crafted_by":                craftedRows,
	}
	if len(craftedRows) > 0 {
		attr := counts.CraftedByAttribution
		if attr == "" {
			attr = oracle2.ForeverFraddonsAttribution
		}
		fields["crafted_by_attribution"] = attr
		if counts.CraftedBySource != "" {
			fields["crafted_by_source"] = counts.CraftedBySource
		}
		if counts.CraftedByBuild != "" {
			fields["crafted_by_build"] = counts.CraftedByBuild
		}
		if counts.CraftedByLayer != "" {
			fields["crafted_by_layer"] = counts.CraftedByLayer
		}
		if counts.CraftedBySkillLineNameSource != "" {
			fields["crafted_by_skill_line_name_source"] = counts.CraftedBySkillLineNameSource
		}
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

	// dropped_by sample rows: deterministic NPC-id order, capped for display
	// with the full count carried in dropped_by_total.
	droppedByRows := make([]map[string]any, 0, len(counts.DroppedBy))
	for i, e := range counts.DroppedBy {
		if i >= droppedBySampleCap {
			break
		}
		name := e.Name
		if name == "" {
			name = fmt.Sprintf("NPC %d", e.NPCID)
		}
		droppedByRows = append(droppedByRows, map[string]any{
			"npc_id":           e.NPCID,
			"name":             name,
			"href":             fmt.Sprintf("/npcs/%d", e.NPCID),
			"chance_per_10000": e.ChancePer10000,
			"chance_text":      oracle2.DropChanceText(e.ChancePer10000),
		})
	}
	droppedByAttr := ""
	if len(counts.DroppedBy) > 0 {
		droppedByAttr = counts.DroppedByAttribution
		if droppedByAttr == "" {
			droppedByAttr = oracle2.ForeverFraddonsAttribution
		}
	}

	total := len(counts.Designed) + len(counts.Recorded)
	truncated := len(counts.Designed) > heldDropCap || len(counts.Recorded) > heldDropCap
	alt := fmt.Sprintf("%s: %d drop NPCs, %d designed, %d recorded drop sources",
		item.Name, len(counts.DroppedBy), len(counts.Designed), len(counts.Recorded))
	if counts.Availability == "empty" {
		alt = fmt.Sprintf("No drop source recorded for %s; this is not a claim that the item does not drop.", item.Name)
	}
	if len(alt) > 240 {
		alt = alt[:240]
	}
	view := &ViewPayload{
		Kind:                 "item_sources",
		Cap:                  heldDropCap,
		Alt:                  alt,
		Item:                 &ViewItemRef{ID: item.ID, Name: item.Name},
		Availability:         counts.Availability,
		Designed:             designedRows,
		Recorded:             recordedRows,
		DroppedBy:            droppedByRows,
		DroppedByTotal:       intPtr(len(counts.DroppedBy)),
		DroppedByAttribution: droppedByAttr,
		SoldByTotal:          intPtr(counts.SoldByVendors),
		Rows:                 combined,
		TotalMatch:           intPtr(total),
		Truncated:            truncated,
		Gaps:                 gaps,
		Provenance:           []string{},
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
