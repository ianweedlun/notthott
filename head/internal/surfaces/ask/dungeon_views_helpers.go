package ask

import (
	"fmt"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/askengine"
)

// Plain-text view-model helpers for the typed Ask dungeon components
// (dungeon_views.templ). They NEVER build HTML markup; templ owns all element
// structure and escaping.

type dungeonBossRowItem struct {
	Name    string
	Href    string
	HasLink bool
	Label   string
}

type dungeonBossesDataModel struct {
	Rows        []dungeonBossRowItem
	Provenance  string
	GapsText    string
	DetailsText string
}

// dungeonPositiveNPCHref accepts only a well-formed /npcs/<positive int> path.
// Anything else (empty, other paths, non-numeric, zero) is never linked.
func dungeonPositiveNPCHref(href string) (int64, bool) {
	const prefix = "/npcs/"
	if !strings.HasPrefix(href, prefix) {
		return 0, false
	}
	rest := href[len(prefix):]
	if rest == "" {
		return 0, false
	}
	var id int64
	for _, ch := range rest {
		if ch < '0' || ch > '9' {
			return 0, false
		}
		id = id*10 + int64(ch-'0')
		if id > 1<<62 {
			return 0, false
		}
	}
	if id <= 0 {
		return 0, false
	}
	return id, true
}

// dungeonBossHref mirrors renderDungeonBossesView's href source (row npc_href)
// while only emitting a link for a positive integer NPC id.
func dungeonBossHref(r map[string]any) string {
	href := strings.TrimSpace(strOf(r["npc_href"]))
	if _, ok := dungeonPositiveNPCHref(href); ok {
		return href
	}
	if id, _ := intOf(r["boss_npc_id"]); id > 0 {
		return fmt.Sprintf("/npcs/%d", id)
	}
	return ""
}

func dungeonBossesData(v *askengine.ViewPayload) dungeonBossesDataModel {
	if v == nil {
		return dungeonBossesDataModel{}
	}
	d := dungeonBossesDataModel{
		Provenance: strings.Join(v.Provenance, " · "),
		GapsText:   areaGapsText(v.Gaps),
	}
	if len(v.Rows) == 0 {
		return d
	}
	d.Rows = make([]dungeonBossRowItem, 0, len(v.Rows))
	seenDetail := map[string]bool{}
	var details []string
	for _, r := range v.Rows {
		derived, _ := r["derived"].(bool)
		label := "No NPC match recorded"
		raw := "client DungeonEncounter name; no NPC match recorded"
		if derived {
			label = "Derived name match"
			raw = "derived_name_match (client DungeonEncounter name)"
		}
		if !seenDetail[raw] {
			seenDetail[raw] = true
			details = append(details, raw)
		}
		href := dungeonBossHref(r)
		d.Rows = append(d.Rows, dungeonBossRowItem{
			Name:    strOf(r["name"]),
			Href:    href,
			HasLink: derived && href != "",
			Label:   label,
		})
	}
	d.DetailsText = strings.Join(details, " · ")
	return d
}

type dungeonSVGLine struct {
	X1 string
	Y1 string
	X2 string
	Y2 string
}

// dungeonSchematicGridLines mirrors svgGrid(100, 100): vertical then horizontal
// grid lines at 0/25/50/75/100, formatted with one decimal (legacy %0.1f).
func dungeonSchematicGridLines() []dungeonSVGLine {
	var out []dungeonSVGLine
	for tick := 0; tick <= 100; tick += 25 {
		v := fmt.Sprintf("%.1f", float64(tick))
		out = append(out, dungeonSVGLine{X1: v, Y1: "0", X2: v, Y2: "100"})
		out = append(out, dungeonSVGLine{X1: "0", Y1: v, X2: "100", Y2: v})
	}
	return out
}

type dungeonEntranceMapModel struct {
	HasMap    bool
	HasArt    bool
	AriaLabel string
	ImageAlt  string
	ImageSrc  string
	ArtWidth  int
	ArtHeight int
	PinCX     string
	PinCY     string
	PinR      string
	PinStroke string
	Caption   string
	GridLines []dungeonSVGLine
}

type dungeonEntranceRowItem struct {
	UIMap     string
	X         string
	Y         string
	XPercent  string
	YPercent  string
	ZoneLabel string
}

type dungeonEntranceDataModel struct {
	Map         dungeonEntranceMapModel
	Rows        []dungeonEntranceRowItem
	Provenance  string
	GapsText    string
	CoordsLine  string
	ZoneLine    string
	DetailsText string
}

// dungeonCellText mirrors legacy esc(v): fmt.Sprintf("%v", v) then HTML-escaped
// (templ performs the escaping for the typed component).
func dungeonCellText(v any) string {
	return fmt.Sprintf("%v", v)
}

func dungeonArtViewBox(m dungeonEntranceMapModel) string {
	return fmt.Sprintf("0 0 %d %d", m.ArtWidth, m.ArtHeight)
}

func dungeonEntranceData(v *askengine.ViewPayload) dungeonEntranceDataModel {
	if v == nil {
		return dungeonEntranceDataModel{}
	}
	d := dungeonEntranceDataModel{
		Provenance: strings.Join(v.Provenance, " · "),
		GapsText:   areaGapsText(v.Gaps),
	}
	d.Rows = make([]dungeonEntranceRowItem, 0, len(v.Rows))
	seenDetail := map[string]bool{}
	var details []string
	for _, r := range v.Rows {
		zoneLabel := "not recorded"
		if z := strOf(r["zone_name"]); z != "" {
			zoneLabel = z
		} else {
			raw := strings.TrimSpace(strOf(r["zone_status"]))
			if raw == "" {
				raw = "zone_not_recorded"
			}
			if !seenDetail[raw] {
				seenDetail[raw] = true
				details = append(details, raw)
			}
		}
		d.Rows = append(d.Rows, dungeonEntranceRowItem{
			UIMap:     dungeonCellText(r["ui_map"]),
			X:         dungeonCellText(r["x"]),
			Y:         dungeonCellText(r["y"]),
			XPercent:  dungeonCellText(r["x_percent"]),
			YPercent:  dungeonCellText(r["y_percent"]),
			ZoneLabel: zoneLabel,
		})
	}
	if len(v.Rows) > 0 {
		r := v.Rows[0]
		if xp, ok := floatOf(r["x_percent"]); ok {
			if yp, ok2 := floatOf(r["y_percent"]); ok2 {
				d.CoordsLine = fmt.Sprintf("%.1f, %.1f", xp, yp)
			}
		}
		if zn := strings.TrimSpace(strOf(r["zone_name"])); zn != "" {
			d.ZoneLine = zn
		} else {
			d.ZoneLine = "Zone not recorded in our data."
		}
		if uimap, ok := intOf(r["ui_map"]); ok {
			xp, _ := floatOf(r["x_percent"])
			yp, _ := floatOf(r["y_percent"])
			if inZonePct(xp, yp) {
				zoneName := strings.TrimSpace(strOf(r["zone_name"]))
				imageAlt := "Dungeon entrance map"
				if zoneName != "" {
					imageAlt = "Map of " + zoneName
				}
				m := dungeonEntranceMapModel{
					HasMap:    true,
					AriaLabel: v.Alt,
					ImageAlt:  imageAlt,
					ImageSrc:  fmt.Sprintf("/map-art/%d.png", uimap),
				}
				if art, hasArt := findSidecarArt(uimap); hasArt {
					u := float64(art.Width) / 100.0
					m.HasArt = true
					m.ArtWidth = art.Width
					m.ArtHeight = art.Height
					m.PinCX = fmt.Sprintf("%.2f", art.px(xp))
					m.PinCY = fmt.Sprintf("%.2f", art.py(yp))
					m.PinR = fmt.Sprintf("%.2f", 0.7*u)
					m.PinStroke = fmt.Sprintf("%.2f", 0.2*u)
					m.Caption = fmt.Sprintf("Client sidecar map art, UiMap %d (build %s); entrance in UiMap percent.", uimap, clientMapBuild)
				} else {
					m.PinCX = fmt.Sprintf("%.2f", xp)
					m.PinCY = fmt.Sprintf("%.2f", yp)
					m.Caption = fmt.Sprintf("Map art unavailable for UiMap %d — schematic grid, not client art.", uimap)
					m.GridLines = dungeonSchematicGridLines()
				}
				d.Map = m
			}
		}
	}
	d.DetailsText = strings.Join(details, " · ")
	return d
}

type dungeonOverviewRowItem struct {
	Name          string
	TypeText      string
	LevelText     string
	EncounterText string
	BossText      string
	PlayersText   string
	ZoneText      string
	EntranceText  string
}

type dungeonOverviewDataModel struct {
	Rows        []dungeonOverviewRowItem
	GapsText    string
	DetailsText string
}

func dungeonOverviewRow(r map[string]any) dungeonOverviewRowItem {
	out := dungeonOverviewRowItem{
		Name: strOf(r["name"]),
	}
	if t := strOf(r["instance_type"]); t != "" {
		out.TypeText = t
	}
	mn, okMin := intOf(r["min_level"])
	mx, okMax := intOf(r["max_level_suggestion"])
	switch {
	case okMin && okMax:
		out.LevelText = fmt.Sprintf("Levels %d–%d", mn, mx)
	case okMin:
		out.LevelText = fmt.Sprintf("Min level %d", mn)
	case okMax:
		out.LevelText = fmt.Sprintf("Max level %d", mx)
	}
	if n, ok := intOf(r["encounter_count"]); ok {
		out.EncounterText = fmt.Sprintf("%d encounters", n)
	}
	derived, okDerived := intOf(r["derived_match_count"])
	noMatch, okNoMatch := intOf(r["no_npc_match_count"])
	if okDerived && okNoMatch {
		out.BossText = fmt.Sprintf("%d derived boss matches, %d without NPC match", derived, noMatch)
	}
	if p, ok := intOf(r["max_players"]); ok {
		out.PlayersText = fmt.Sprintf("%d players", p)
	}
	zone := "not recorded"
	if z := strOf(r["zone_name"]); z != "" {
		zone = z
	}
	out.ZoneText = "Zone: " + zone
	if _, ok := intOf(r["entrance_ui_map"]); ok {
		ex, _ := floatOf(r["entrance_x"])
		ey, _ := floatOf(r["entrance_y"])
		out.EntranceText = fmt.Sprintf("Entrance: %.1f, %.1f", ex*100, ey*100)
	}
	return out
}

func dungeonOverviewData(v *askengine.ViewPayload) dungeonOverviewDataModel {
	if v == nil {
		return dungeonOverviewDataModel{}
	}
	d := dungeonOverviewDataModel{
		GapsText: areaGapsText(v.Gaps),
	}
	d.Rows = make([]dungeonOverviewRowItem, 0, len(v.Rows))
	seenDetail := map[string]bool{}
	var details []string
	for _, r := range v.Rows {
		d.Rows = append(d.Rows, dungeonOverviewRow(r))
		if strings.TrimSpace(strOf(r["zone_name"])) == "" {
			raw := strings.TrimSpace(strOf(r["zone_status"]))
			if raw == "" {
				raw = "zone_not_recorded"
			}
			if !seenDetail[raw] {
				seenDetail[raw] = true
				details = append(details, raw)
			}
		}
	}
	d.DetailsText = strings.Join(details, " · ")
	return d
}
