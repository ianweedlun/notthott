package ask

import (
	"fmt"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

type rowsViewRow struct {
	NPCIDText      string
	NameText       string
	NameLink       viewLinkItem
	HasLink        bool
	StackText      string
	ChanceText     string
	HrefText       string
	ZoneText       string
	ZoneLink       viewLinkItem
	HasZoneLink    bool
	CoordsText     string
	ProvenanceText string
}

// rowsViewNameLink mirrors renderRowsTable's name cell: use the row's href
// when present, otherwise build /npcs/<id> only from a positive integer id.
// When neither exists the name renders as plain text (never an empty href).
func rowsViewNameLink(r map[string]any) (viewLinkItem, bool, string) {
	name := strOf(r["name"])
	npcID, _ := intOf(r["npc_id"])
	href := strings.TrimSpace(strOf(r["href"]))
	if href == "" && npcID > 0 {
		href = fmt.Sprintf("/npcs/%d", npcID)
	}
	if href == "" {
		return viewLinkItem{}, false, name
	}
	return viewLinkItem{
		Href: href,
		Spec: tooltipSpecFromHref(href),
		Name: name,
	}, true, name
}

func vendorsSoldByRows(v *askengine.ViewPayload) []rowsViewRow {
	if v == nil || len(v.Rows) == 0 {
		return nil
	}
	out := make([]rowsViewRow, 0, len(v.Rows))
	for _, r := range v.Rows {
		link, hasLink, name := rowsViewNameLink(r)
		out = append(out, rowsViewRow{
			NPCIDText: formatFieldVal(r["npc_id"]),
			NameText:  name,
			NameLink:  link,
			HasLink:   hasLink,
			StackText: formatFieldVal(r["stack"]),
			HrefText:  formatFieldVal(r["href"]),
		})
	}
	return out
}

func trainersTaughtByRows(v *askengine.ViewPayload) []rowsViewRow {
	if v == nil || len(v.Rows) == 0 {
		return nil
	}
	out := make([]rowsViewRow, 0, len(v.Rows))
	for _, r := range v.Rows {
		link, hasLink, name := rowsViewNameLink(r)
		row := rowsViewRow{
			NPCIDText:  formatFieldVal(r["npc_id"]),
			NameText:   name,
			NameLink:   link,
			HasLink:    hasLink,
			ZoneText:   strOf(r["zone_name"]),
			CoordsText: strOf(r["coords_text"]),
		}
		if zh := strings.TrimSpace(strOf(r["zone_href"])); zh != "" {
			row.ZoneLink = viewLinkItem{Href: zh, Spec: tooltipSpecFromHref(zh), Name: row.ZoneText}
			row.HasZoneLink = true
		}
		// Layer/build provenance label when held (never shown empty), plus the
		// synthesized trainer-service derivation (rules v1.6).
		layer := strings.TrimSpace(strOf(r["source_layer"]))
		build := strings.TrimSpace(strOf(r["source_build"]))
		switch {
		case layer != "" && build != "":
			row.ProvenanceText = layer + " · build " + build
		case layer != "":
			row.ProvenanceText = layer
		case build != "":
			row.ProvenanceText = "build " + build
		default:
			row.ProvenanceText = strings.TrimSpace(strOf(r["provenance"]))
		}
		if deriv := strings.TrimSpace(strOf(r["derivation"])); deriv != "" {
			if row.ProvenanceText != "" {
				row.ProvenanceText += " · " + deriv
			} else {
				row.ProvenanceText = deriv
			}
		}
		if eg, ok := r["eg_observed"].(bool); ok && eg {
			row.ProvenanceText += " · EG observed"
		}
		out = append(out, row)
	}
	return out
}

type itemSourceRowItem struct {
	Link        viewLinkItem
	HasLink     bool
	Label       string
	KindText    string
	ChanceText  string
	WindowsText string
}

type itemSourcesDataModel struct {
	ItemName             string
	ItemID               int64
	ItemAPIHref          string
	AvailabilityEmpty    bool
	Designed             []itemSourceRowItem
	Recorded             []itemSourceRowItem
	DroppedBy            []rowsViewRow
	DroppedByNote        string
	DroppedByAttribution string
	Truncated            bool
	Cap                  int
	Total                int
	GapsText             string
}

// itemSourceHref builds /npcs/<id> or /objects/<id> only from a positive
// integer id; unknown kinds or non-positive ids return "" (never a link).
func itemSourceHref(kind string, sid int64) string {
	if sid <= 0 {
		return ""
	}
	switch kind {
	case "npc":
		return fmt.Sprintf("/npcs/%d", sid)
	case "object":
		return fmt.Sprintf("/objects/%d", sid)
	}
	return ""
}

func itemSourceItems(rows []map[string]any, recorded bool) []itemSourceRowItem {
	if len(rows) == 0 {
		return nil
	}
	out := make([]itemSourceRowItem, 0, len(rows))
	for _, r := range rows {
		sk := strOf(r["source_kind"])
		sid, _ := intOf(r["source_id"])
		href := itemSourceHref(sk, sid)
		label := fmt.Sprintf("%s %d", sk, sid)
		chanceText := "chance not recorded"
		if recorded {
			chanceText = "—"
		}
		if c, ok := floatOf(r["chance"]); ok {
			chanceText = fmt.Sprintf("%g%%", c)
		}
		out = append(out, itemSourceRowItem{
			Link: viewLinkItem{
				Href: href,
				Spec: tooltipSpecFromHref(href),
				Name: label,
			},
			HasLink:     href != "",
			Label:       label,
			KindText:    sk,
			ChanceText:  chanceText,
			WindowsText: strOf(r["windows"]),
		})
	}
	return out
}

func itemSourcesViewData(v *askengine.ViewPayload) itemSourcesDataModel {
	if v == nil {
		return itemSourcesDataModel{ItemName: "item"}
	}
	itemName := "item"
	var itemID int64
	if v.Item != nil {
		itemName = v.Item.Name
		itemID = v.Item.ID
	}
	total := 0
	if v.TotalMatch != nil {
		total = *v.TotalMatch
	}
	apiHref := ""
	if itemID > 0 {
		apiHref = fmt.Sprintf("/api/v1/items/%d", itemID)
	}
	droppedBy := droppedByRows(v)
	droppedByTotal := len(droppedBy)
	if v.DroppedByTotal != nil {
		droppedByTotal = *v.DroppedByTotal
	}
	droppedByNote := ""
	if len(droppedBy) > 0 {
		droppedByNote = fmt.Sprintf("%d loot-drop NPC(s) recorded; showing %d. Chance is per 10,000 loot-table entries; rate unknown means unmeasured.",
			droppedByTotal, len(droppedBy))
	}
	return itemSourcesDataModel{
		ItemName:             itemName,
		ItemID:               itemID,
		ItemAPIHref:          apiHref,
		AvailabilityEmpty:    v.Availability == "empty",
		Designed:             itemSourceItems(v.Designed, false),
		Recorded:             itemSourceItems(v.Recorded, true),
		DroppedBy:            droppedBy,
		DroppedByNote:        droppedByNote,
		DroppedByAttribution: strings.TrimSpace(v.DroppedByAttribution),
		Truncated:            v.Truncated,
		Cap:                  v.Cap,
		Total:                total,
		GapsText:             areaGapsText(v.Gaps),
	}
}

// droppedByRows builds the community loot-drop sample rows (annot:foreverfraddons
// item_source.dropped_by) for the item_sources view. Links come from the row
// href (/npcs/<id>) or a positive npc_id; chance text is the per-10,000 label
// already computed by the engine (rate unknown for 0, never 0%).
func droppedByRows(v *askengine.ViewPayload) []rowsViewRow {
	if v == nil || len(v.DroppedBy) == 0 {
		return nil
	}
	out := make([]rowsViewRow, 0, len(v.DroppedBy))
	for _, r := range v.DroppedBy {
		link, hasLink, name := rowsViewNameLink(r)
		out = append(out, rowsViewRow{
			NPCIDText:  formatFieldVal(r["npc_id"]),
			NameText:   name,
			NameLink:   link,
			HasLink:    hasLink,
			ChanceText: strOf(r["chance_text"]),
		})
	}
	return out
}

type rowsTableDataModel struct {
	Rows     []rowsViewRow
	GapsText string
}

func vendorsSoldByData(v *askengine.ViewPayload) rowsTableDataModel {
	if v == nil {
		return rowsTableDataModel{}
	}
	return rowsTableDataModel{
		Rows:     vendorsSoldByRows(v),
		GapsText: areaGapsText(v.Gaps),
	}
}

func trainersTaughtByData(v *askengine.ViewPayload) rowsTableDataModel {
	if v == nil {
		return rowsTableDataModel{}
	}
	return rowsTableDataModel{
		Rows:     trainersTaughtByRows(v),
		GapsText: areaGapsText(v.Gaps),
	}
}
