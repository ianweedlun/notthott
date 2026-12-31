package ask

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/render"
)

func esc(v any) string { return html.EscapeString(fmt.Sprintf("%v", v)) }

// renderComponentHTML renders a typed templ component for legacy string-based
// callers/tests so view markup is authored in .templ rather than string concat.
func renderComponentHTML(ctx context.Context, cmp templ.Component) string {
	var buf bytes.Buffer
	if err := cmp.Render(ctx, &buf); err != nil {
		return ""
	}
	return buf.String()
}

func strOf(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprintf("%v", v)
}

func intOf(v any) (int64, bool) {
	switch x := v.(type) {
	case *int64:
		if x == nil {
			return 0, false
		}
		return *x, true
	case *int:
		if x == nil {
			return 0, false
		}
		return int64(*x), true
	case int64:
		return x, true
	case int:
		return int64(x), true
	case float64:
		return int64(x), true
	case int32:
		return int64(x), true
	}
	return 0, false
}

func floatOf(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case float32:
		return float64(x), true
	case int64:
		return float64(x), true
	case int:
		return float64(x), true
	}
	return 0, false
}

func strListOf(v any) []string {
	switch x := v.(type) {
	case []string:
		return x
	case []any:
		out := make([]string, 0, len(x))
		for _, e := range x {
			out = append(out, strOf(e))
		}
		return out
	}
	return nil
}

func intListOf(v any) []int64 {
	var out []int64
	switch x := v.(type) {
	case []int64:
		return x
	case []any:
		for _, e := range x {
			if n, ok := intOf(e); ok {
				out = append(out, n)
			}
		}
	}
	return out
}

// Supported hover-tooltip kinds mirror embed/tooltips.js KINDS exactly:
// item, spell, quest, npc, object. Never emit data-notthott for other kinds.
var recordHrefRe = regexp.MustCompile(`^/(items|spells|quests|npcs|objects)/(\d+)$`)

var pluralToSingularKind = map[string]string{
	"items":   "item",
	"spells":  "spell",
	"quests":  "quest",
	"npcs":    "npc",
	"objects": "object",
}

// tooltipSpecFromHref returns "<kind>:<id>" only for the five tooltip-enabled
// record paths, and "" for every other href (zones, factions, etc.).
func tooltipSpecFromHref(href string) string {
	path := href
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	m := recordHrefRe.FindStringSubmatch(path)
	if m == nil {
		return ""
	}
	kind := pluralToSingularKind[m[1]]
	if kind == "" {
		return ""
	}
	return kind + ":" + m[2]
}

// recLink renders a house [Name] bracket link, attaching data-notthott only for
// the five supported kinds. All label and href strings are HTML-escaped.
func recLink(href, label string) string {
	if href == "" {
		return esc(label)
	}
	spec := tooltipSpecFromHref(href)
	if spec != "" {
		return fmt.Sprintf(`<a href="%s" data-notthott="%s">[%s]</a>`,
			html.EscapeString(href), html.EscapeString(spec), html.EscapeString(label))
	}
	return fmt.Sprintf(`<a href="%s">[%s]</a>`, html.EscapeString(href), html.EscapeString(label))
}

// plainRecLink is retained ONLY for renderDungeonBossesView, whose pre-existing
// byte-exact contract test pins `<a href="/npcs/643">[Sneed]</a>`.
func plainRecLink(href, label string) string {
	if href == "" {
		return esc(label)
	}
	return fmt.Sprintf(`<a href="%s">[%s]</a>`, html.EscapeString(href), html.EscapeString(label))
}

func gapsHTML(gaps []askengine.GapEntry) string {
	if len(gaps) == 0 {
		return ""
	}
	parts := make([]string, 0, len(gaps))
	for _, g := range gaps {
		label := strings.ReplaceAll(g.Code, "_", " ")
		if g.Count != nil {
			parts = append(parts, fmt.Sprintf("%s (%d)", label, *g.Count))
		} else {
			parts = append(parts, label)
		}
	}
	return `<p class="area-gaps">Gaps: ` + html.EscapeString(strings.Join(parts, "; ")) + `.</p>`
}

func svgGrid(w, h int) string {
	var b strings.Builder
	for tick := 0; tick <= 100; tick += 25 {
		gx := float64(tick) / 100.0 * float64(w)
		gy := float64(tick) / 100.0 * float64(h)
		fmt.Fprintf(&b, `<line x1="%.1f" y1="0" x2="%.1f" y2="%d" stroke="#3a4249"/>`, gx, gx, h)
		fmt.Fprintf(&b, `<line x1="0" y1="%.1f" x2="%d" y2="%.1f" stroke="#3a4249"/>`, gy, w, gy)
	}
	return b.String()
}

func renderAskView(v *askengine.ViewPayload) string {
	if v == nil {
		return ""
	}
	switch v.Mode {
	case "quest_rewards":
		return renderQuestRewardsViewHTML(v)
	case "quest_money":
		return renderQuestMoneyViewHTML(v)
	case "zone_level":
		return renderZoneLevelViewHTML(v)
	case "npc_quests":
		return renderNPCQuestsViewHTML(v)
	case "quest_prereq":
		return renderQuestPrereqViewHTML(v)
	case "zone_npcs":
		return renderZoneNPCsViewHTML(v)
	}
	switch v.Kind {
	case "area":
		return renderAreaView(v)
	case "map":
		return renderMapView(v)
	case "route":
		return renderRouteView(v)
	case "chain":
		return renderChainView(v)
	case "rare":
		return renderRareView(v)
	case "item_sources":
		return renderItemSourcesView(v)
	case "reputation":
		return renderReputationView(v)
	case "vendors_sold_by":
		return renderRowsTable(v, []string{"npc_id", "name", "stack", "href"}, []string{"NPC", "Name", "Stack", "Record"})
	case "trainers_taught_by":
		return renderRowsTable(v, []string{"npc_id", "name"}, []string{"NPC", "Name"})
	case "dungeon_level", "item_set":
		if v.Kind == "dungeon_level" && v.Mode == "" {
			return ""
		}
		return renderGenericView(v)
	case "dungeon_bosses":
		return renderDungeonBossesView(v)
	case "dungeon_entrance":
		return renderDungeonEntranceView(v)
	case "dungeon_overview":
		return renderDungeonOverviewView(v)
	case "trainer_profession_in_zone", "trainers_in_place", "trainer_spells_taught_by", "vendor_stock_by_npc", "npc_drops", "item_price", "compare_records", "holiday_schedule":
		return renderExpandRowsHTML(v)
	case "diff":
		return `<p class="diff-note">Build diff: see <a href="/diff">/diff</a>.</p>`
	case "travel_flight":
		return renderTravelFlightView(v)
	}
	return ""
}

func renderTravelFlightView(v *askengine.ViewPayload) string {
	if v == nil || v.Seconds == nil {
		return ""
	}
	fromHref := ""
	if v.FromNodeID != nil {
		fromHref = fmt.Sprintf("/travel/nodes/%d", *v.FromNodeID)
	}
	toHref := ""
	if v.ToNodeID != nil {
		toHref = fmt.Sprintf("/travel/nodes/%d", *v.ToNodeID)
	}
	return `<div class="travel-flight-view space-y-2" style="min-width:0;">` +
		`<div class="text-sm">Measured flight time (direct, not estimated)</div>` +
		`<div class="text-sm">` + recLink(fromHref, v.FromName) + ` → ` + recLink(toHref, v.ToName) + `</div>` +
		`<details style="margin-top:6px;"><summary class="cursor-pointer text-xs font-medium text-base-content/80" style="cursor:pointer;padding:4px 0;">Flight time source</summary>` +
		`<div class="text-sm" style="margin-top:6px;"><span class="badge badge-sm badge-outline font-mono text-xs">` + esc(v.Layer) + `</span></div>` +
		`<div class="text-xs text-base-content/70">Source: InFlight pin ` + esc(v.SourceCommit) + ` · license ` + esc(v.License) + ` · layer ` + esc(v.Layer) + `</div>` +
		`</details></div>`
}

func renderAreaView(v *askengine.ViewPayload) string {
	var b strings.Builder
	b.WriteString(`<div class="area-view" style="min-width:0;">`)
	if v.Zone != nil {
		fmt.Fprintf(&b, `<div class="text-sm" style="margin-bottom:6px;"><span class="text-base-content/70">Zone: </span>%s</div>`,
			recLink(fmt.Sprintf("/zones/%d", v.Zone.ID), v.Zone.Name))
	}
	if len(v.ZoneCandidates) > 0 {
		links := make([]string, 0, len(v.ZoneCandidates))
		for _, c := range v.ZoneCandidates {
			links = append(links, recLink(fmt.Sprintf("/zones/%d", c.ID), fmt.Sprintf("zone %d — %s", c.ID, c.Name)))
		}
		b.WriteString(`<div class="area-sugg text-xs text-base-content/80">Ambiguous zone name; see zone record: ` + strings.Join(links, ", ") + `</div>`)
	}
	if len(v.Suggestions) > 0 {
		chips := make([]string, 0, len(v.Suggestions))
		for _, s := range v.Suggestions {
			chips = append(chips, fmt.Sprintf("%s (%d)", esc(s.Name), s.CountInBand))
		}
		b.WriteString(`<div class="area-sugg text-xs text-base-content/80">Neighbouring zones with quests at this level: ` + strings.Join(chips, ", ") + `</div>`)
	}
	if len(v.Rows) > 0 {
		total := 0
		if v.TotalMatch != nil {
			total = *v.TotalMatch
		}
		chipSet := map[string]bool{}
		var chipOrder []string
		for _, r := range v.Rows {
			chip := "world:questie"
			if pm, ok := r["provenance"].(map[string]any); ok {
				if s := strOf(pm["source"]); s != "" {
					chip = s
				}
				if tb := strOf(pm["target_build"]); tb != "" {
					chip += " · " + tb
				}
			}
			if !chipSet[chip] {
				chipSet[chip] = true
				chipOrder = append(chipOrder, chip)
			}
		}
		sort.Strings(chipOrder)
		fmt.Fprintf(&b, `<p class="text-xs text-base-content/70" style="margin:0 0 6px;">Quests in this area (showing %d of %d).</p>`, len(v.Rows), total)
		b.WriteString(`<ul class="area-quest-list area-table list-none" style="list-style:none;margin:0;padding:0;">`)
		for _, r := range v.Rows {
			id, _ := intOf(r["id"])
			title := strOf(r["title"])
			if title == "" {
				title = fmt.Sprintf("Quest %d", id)
			}
			level := "Level not recorded"
			if lv, ok := intOf(r["level"]); ok {
				level = fmt.Sprintf("Level %d", lv)
			}
			giverHTML := ""
			if gm, ok := r["giver"].(map[string]any); ok {
				gid, _ := intOf(gm["id"])
				gname := strOf(gm["name"])
				if gname == "" {
					gname = fmt.Sprintf("NPC %d", gid)
				}
				if gid > 0 {
					giverHTML = ` <span class="text-xs text-base-content/70">from </span>` + recLink(fmt.Sprintf("/npcs/%d", gid), gname)
				}
			}
			b.WriteString(`<li style="display:flex;flex-wrap:wrap;align-items:baseline;justify-content:space-between;gap:4px 12px;padding:7px 0;border-bottom:1px solid #23262c;min-width:0;">`)
			b.WriteString(`<span style="min-width:0;overflow-wrap:break-word;">` + recLink(fmt.Sprintf("/quests/%d", id), title) + giverHTML + `</span>`)
			b.WriteString(`<span class="font-mono text-xs text-base-content/80 tabular-nums">` + esc(level) + `</span></li>`)
		}
		b.WriteString(`</ul>`)
		if len(chipOrder) > 0 {
			b.WriteString(`<p class="text-xs font-mono text-base-content/60" style="margin:6px 0 0;overflow-wrap:anywhere;">Sources: ` + esc(strings.Join(chipOrder, ", ")) + `</p>`)
		}
	}
	b.WriteString(gapsHTML(v.Gaps))
	b.WriteString(`</div>`)
	return b.String()
}

func renderMapView(v *askengine.ViewPayload) string {
	if v.Zone == nil || len(v.Layers) == 0 {
		return gapsHTML(v.Gaps) + renderMapNote(v)
	}
	uimap := int64(0)
	if v.Zone.UIMapID != nil {
		uimap = *v.Zone.UIMapID
	}
	art, hasArt := findSidecarArt(uimap)
	var b strings.Builder
	b.WriteString(`<div class="locate-map" style="min-width:0;">`)
	precLabel := "Spawn — client precision"
	if len(v.Layers) > 0 && v.Layers[0].Precision == "approx" {
		precLabel = "Spawn — approximate"
	}
	targetLabel, targetHref := "", ""
	if v.Focus != nil {
		targetLabel = v.Focus.Label
		if v.Focus.Entity.Kind == "npc" {
			targetHref = fmt.Sprintf("/npcs/%d", v.Focus.Entity.ID)
		} else if v.Focus.Entity.Kind == "object" {
			targetHref = fmt.Sprintf("/objects/%d", v.Focus.Entity.ID)
		}
	} else if len(v.Rows) > 0 {
		targetLabel = strOf(v.Rows[0]["label"])
		rk := strOf(v.Rows[0]["kind"])
		rid, _ := intOf(v.Rows[0]["id"])
		if rk == "npc" {
			targetHref = fmt.Sprintf("/npcs/%d", rid)
		} else if rk == "object" {
			targetHref = fmt.Sprintf("/objects/%d", rid)
		}
	}
	legendTarget := ""
	if targetLabel != "" {
		legendTarget = " · Marked target: " + recLink(targetHref, targetLabel)
	}
	fmt.Fprintf(&b, `<p class="text-xs text-base-content/80" style="margin:0 0 8px;">Legend: pin = spawn (%s)%s</p>`, esc(precLabel), legendTarget)
	if hasArt {
		b.WriteString(`<div style="border:1px solid #2e3239;border-radius:8px;padding:8px;background:#0d0e11;">`)
		fmt.Fprintf(&b, `<figure class="locate-map-frame locate-figure" style="position:relative;margin:0"><img src="/map-art/%d.png" alt="Map of %s" style="display:block;width:100%%;height:auto"/>`,
			uimap, html.EscapeString(v.Zone.Name))
		fmt.Fprintf(&b, `<svg class="locate-svg" style="position:absolute;top:0;left:0;width:100%%;height:100%%" viewBox="0 0 %d %d" preserveAspectRatio="xMidYMid meet" role="img" aria-label="%s">`,
			art.Width, art.Height, html.EscapeString(v.Alt))
		for _, lay := range v.Layers {
			for _, pt := range lay.Points {
				if !inZonePct(pt.X, pt.Y) {
					continue
				}
				b.WriteString(renderMapPinGroup(lay, art.px(pt.X), art.py(pt.Y), float64(art.Width)/100.0))
			}
		}
		b.WriteString(`</svg></figure></div>`)
		fmt.Fprintf(&b, `<p class="locate-cap">Client sidecar map art, UiMap %d (build %s); pin sources: %s.</p>`,
			uimap, clientMapBuild, esc(mapCoordinateSources(v.Layers)))
	} else {
		b.WriteString(`<div class="locate-map-frame" style="border:1px solid #2e3239;border-radius:8px;padding:6px;background:#0d0e11;"><svg class="locate-svg" style="position:relative;filter:drop-shadow(0 0 2px rgba(242,193,78,0.9));" viewBox="0 0 100 100" preserveAspectRatio="xMidYMid meet" role="img" aria-label="`)
		b.WriteString(html.EscapeString(v.Alt))
		b.WriteString(`"><rect x="0" y="0" width="100" height="100" fill="#181c20"/>`)
		b.WriteString(svgGrid(100, 100))
		for _, lay := range v.Layers {
			for _, pt := range lay.Points {
				if !inZonePct(pt.X, pt.Y) {
					continue
				}
				b.WriteString(renderMapPinGroup(lay, pt.X, pt.Y, 1.0))
			}
		}
		b.WriteString(`</svg></div>`)
		fmt.Fprintf(&b, `<p class="locate-cap">Map art unavailable for UiMap %d — schematic grid, not client art.</p>`, uimap)
	}
	b.WriteString(`<div class="locate-chips">`)
	for _, lay := range v.Layers {
		precision := "client precision"
		if lay.Precision == "approx" {
			precision = "approximate"
		}
		fmt.Fprintf(&b, `<span class="locate-chip">%s: %s · %s · %d of %d pins</span>`,
			esc(lay.Label), esc(lay.Provenance), esc(precision), lay.Shown, lay.Total)
	}
	b.WriteString(`</div>` + renderMapNote(v) + `</div>`)
	if len(v.Rows) > 0 {
		b.WriteString(`<ul class="locate-table list-none" style="list-style:none;margin:6px 0 0;padding:0;">`)
		for _, r := range v.Rows {
			label := strOf(r["label"])
			kind := strOf(r["kind"])
			id, _ := intOf(r["id"])
			href := ""
			if kind == "npc" {
				href = fmt.Sprintf("/npcs/%d", id)
			} else if kind == "object" {
				href = fmt.Sprintf("/objects/%d", id)
			}
			x, _ := floatOf(r["x"])
			y, _ := floatOf(r["y"])
			prec := strOf(r["precision"])
			if prec == "approx" {
				prec = "approximate"
			} else {
				prec = "client precision"
			}
			fmt.Fprintf(&b, `<li style="display:flex;flex-wrap:wrap;align-items:baseline;justify-content:space-between;gap:4px 12px;padding:6px 0;border-bottom:1px solid #23262c;min-width:0;"><span>%s</span><span class="font-mono text-xs text-base-content/80 tabular-nums">%.1f, %.1f · %s</span></li>`,
				recLink(href, label), x, y, esc(prec))
		}
		b.WriteString(`</ul>`)
	}
	b.WriteString(gapsHTML(v.Gaps))
	return b.String()
}

func renderMapNote(v *askengine.ViewPayload) string {
	if v.Note == "" {
		return ""
	}
	return `<p class="locate-note">` + html.EscapeString(v.Note) + `</p>`
}

func renderMapPinGroup(lay askengine.ViewMapLayer, px, py, u float64) string {
	title := lay.Label
	if title == "" {
		title = lay.Entity.Kind + " pin"
	}
	group, closeTag := `<g class="locate-pin zone-pin">`, `</g>`
	switch lay.Entity.Kind {
	case "npc":
		group, closeTag = fmt.Sprintf(`<a class="locate-pin zone-pin" href="/npcs/%d">`, lay.Entity.ID), `</a>`
	case "object":
		group, closeTag = fmt.Sprintf(`<a class="locate-pin zone-pin" href="/objects/%d">`, lay.Entity.ID), `</a>`
	}
	return fmt.Sprintf(`%s<title>%s</title>%s%s`, group, html.EscapeString(title), mapArtPinShape(lay, px, py, u), closeTag)
}

// ---------------------------------------------------------------------------
// Typed map view model (map_view.templ). Plain data only; templ owns markup.

type mapLocatePinVM struct {
	IsLink      bool
	Href        string
	Title       string
	IsPolygon   bool
	Points      string
	CX          string
	CY          string
	R           string
	Fill        string
	StrokeWidth string
}

type mapLocateRowVM struct {
	HasLink bool
	Link    viewLinkItem
	Label   string
	Coords  string
}
type mapLocateVM struct {
	HasData      bool
	CaptionPre   string
	FocusHasLink bool
	FocusLink    viewLinkItem
	FocusText    string
	ZoneHasLink  bool
	ZoneLink     viewLinkItem
	ZoneText     string
	AriaLabel    string
	HasArt       bool
	ImageSrc     string
	ImageAlt     string
	ArtWidth     int
	ArtHeight    int
	Grid         []dungeonSVGLine
	Pins         []mapLocatePinVM
	Rows         []mapLocateRowVM
	GapsText     string
}

func mapHrefForKind(kind string, id int64) string {
	switch kind {
	case "npc":
		if id > 0 {
			return fmt.Sprintf("/npcs/%d", id)
		}
	case "object":
		if id > 0 {
			return fmt.Sprintf("/objects/%d", id)
		}
	case "quest":
		if id > 0 {
			return fmt.Sprintf("/quests/%d", id)
		}
	case "zone":
		if id > 0 {
			return fmt.Sprintf("/zones/%d", id)
		}
	}
	return ""
}

func mapPinVMForLayer(lay askengine.ViewMapLayer, px, py, u float64) mapLocatePinVM {
	role := "pin"
	if len(lay.Roles) > 0 {
		role = lay.Roles[0]
	}
	p := mapLocatePinVM{Fill: "#2fbf71", StrokeWidth: fmt.Sprintf("%.2f", 0.5*u)}
	switch lay.Entity.Kind {
	case "npc", "object":
		p.IsLink = true
		p.Href = mapHrefForKind(lay.Entity.Kind, lay.Entity.ID)
	default:
		p.Href = mapHrefForKind(lay.Entity.Kind, lay.Entity.ID)
		p.IsLink = p.Href != ""
	}
	title := lay.Label
	if title == "" {
		title = lay.Entity.Kind + " pin"
	}
	p.Title = title
	switch {
	case lay.Kind == "flight":
		p.IsPolygon = true
		p.Points = fmt.Sprintf("%.2f,%.2f %.2f,%.2f %.2f,%.2f %.2f,%.2f",
			px, py-2.4*u, px+2.4*u, py, px, py+2.4*u, px-2.4*u, py)
		p.Fill = "#7cc7ff"
	case role == "finisher":
		p.IsPolygon = true
		p.Points = fmt.Sprintf("%.2f,%.2f %.2f,%.2f %.2f,%.2f %.2f,%.2f",
			px, py-2.4*u, px+2.4*u, py, px, py+2.4*u, px-2.4*u, py)
		p.Fill = "#f2c14e"
	case role == "target":
		p.IsPolygon = true
		p.Points = fmt.Sprintf("%.2f,%.2f %.2f,%.2f %.2f,%.2f",
			px, py-2.6*u, px+2.4*u, py+2*u, px-2.4*u, py+2*u)
		p.Fill = "#e06c75"
	default:
		p.CX = fmt.Sprintf("%.2f", px)
		p.CY = fmt.Sprintf("%.2f", py)
		p.R = fmt.Sprintf("%.2f", 2*u)
	}
	return p
}

func mapLocateViewData(v *askengine.ViewPayload) mapLocateVM {
	var d mapLocateVM
	if v == nil {
		return d
	}
	d.GapsText = areaGapsText(v.Gaps)
	if v.Zone != nil {
		d.ZoneHasLink = v.Zone.ID > 0
		d.ZoneLink = viewLinkItem{Href: fmt.Sprintf("/zones/%d", v.Zone.ID), Spec: tooltipSpecFromHref(fmt.Sprintf("/zones/%d", v.Zone.ID)), Name: v.Zone.Name}
		d.ZoneText = v.Zone.Name
	}
	focusKind := ""
	var focusID int64
	focusLabel := ""
	if v.Focus != nil {
		focusKind = v.Focus.Entity.Kind
		focusID = v.Focus.Entity.ID
		focusLabel = v.Focus.Label
	} else if len(v.Rows) > 0 {
		focusKind = strOf(v.Rows[0]["kind"])
		focusID, _ = intOf(v.Rows[0]["id"])
		focusLabel = strOf(v.Rows[0]["label"])
	}
	d.FocusText = focusLabel
	if href := mapHrefForKind(focusKind, focusID); href != "" {
		d.FocusHasLink = true
		d.FocusLink = viewLinkItem{Href: href, Spec: tooltipSpecFromHref(href), Name: focusLabel}
	}
	if d.ZoneText == "" {
		d.ZoneText = "this zone"
	}
	if focusKind == "zone" || focusLabel == "" || focusLabel == d.ZoneText {
		d.CaptionPre = "Map of "
		d.AriaLabel = "Map of " + d.ZoneText
	} else {
		d.CaptionPre = "Location of "
		d.AriaLabel = "Location of " + focusLabel + " in " + d.ZoneText
	}
	if focusKind == "zone" || focusLabel == "" || focusLabel == d.ZoneText {
		d.FocusHasLink = false
		d.FocusText = ""
	}
	for _, r := range v.Rows {
		kind := strOf(r["kind"])
		id, _ := intOf(r["id"])
		label := strOf(r["label"])
		href := mapHrefForKind(kind, id)
		x, _ := floatOf(r["x"])
		y, _ := floatOf(r["y"])
		row := mapLocateRowVM{Label: label, Coords: fmt.Sprintf("%.1f, %.1f", x, y)}
		if href != "" {
			row.HasLink = true
			row.Link = viewLinkItem{Href: href, Spec: tooltipSpecFromHref(href), Name: label}
		}
		d.Rows = append(d.Rows, row)
	}
	if v.Zone == nil || len(v.Layers) == 0 {
		d.HasData = false
		return d
	}
	d.HasData = true
	uimap := int64(0)
	if v.Zone.UIMapID != nil {
		uimap = *v.Zone.UIMapID
	}
	if art, hasArt := findSidecarArt(uimap); hasArt {
		d.HasArt = true
		d.ImageSrc = fmt.Sprintf("/map-art/%d.png", uimap)
		d.ImageAlt = "Map of " + v.Zone.Name
		d.ArtWidth = art.Width
		d.ArtHeight = art.Height
		for _, lay := range v.Layers {
			for _, pt := range lay.Points {
				if !inZonePct(pt.X, pt.Y) {
					continue
				}
				px, py := art.px(pt.X), art.py(pt.Y)
				d.Pins = append(d.Pins, mapPinVMForLayer(lay, px, py, float64(art.Width)/100.0))
			}
		}
	} else {
		d.Grid = dungeonSchematicGridLines()
		for _, lay := range v.Layers {
			for _, pt := range lay.Points {
				if !inZonePct(pt.X, pt.Y) {
					continue
				}
				d.Pins = append(d.Pins, mapPinVMForLayer(lay, pt.X, pt.Y, 1.0))
			}
		}
	}
	return d
}

func renderRouteView(v *askengine.ViewPayload) string {
	if v.UIMap == nil {
		return gapsHTML(v.Gaps)
	}
	art, hasArt := findSidecarArt(v.UIMap.ID)
	var W, H float64
	var b strings.Builder
	b.WriteString(`<div class="route-map">`)
	if hasArt {
		W, H = float64(art.Width), float64(art.Height)
		zoneName := v.UIMap.Name
		if zoneName == "" {
			zoneName = fmt.Sprintf("UiMap %d", v.UIMap.ID)
		}
		fmt.Fprintf(&b, `<figure class="route-map-frame route-figure" style="position:relative;margin:0"><img src="/map-art/%d.png" alt="Map of %s" style="display:block;width:100%%;height:auto"/>`,
			v.UIMap.ID, html.EscapeString(zoneName))
		fmt.Fprintf(&b, `<svg class="route-svg" style="position:absolute;top:0;left:0;width:100%%;height:100%%" viewBox="0 0 %d %d" preserveAspectRatio="xMidYMid meet" role="img" aria-label="%s">`,
			art.Width, art.Height, html.EscapeString(v.Alt))
	} else {
		W, H = 100, 100
		b.WriteString(`<div class="route-map-frame"><svg class="route-svg" style="position:relative" viewBox="0 0 100 100" preserveAspectRatio="xMidYMid meet" role="img" aria-label="`)
		b.WriteString(html.EscapeString(v.Alt))
		b.WriteString(`"><rect x="0" y="0" width="100" height="100" fill="#181c20"/>`)
		b.WriteString(svgGrid(100, 100))
	}
	for _, leg := range v.Legs {
		pts := make([]string, 0, len(leg.Points))
		for _, pt := range leg.Points {
			if len(pt) < 2 {
				continue
			}
			pts = append(pts, fmt.Sprintf("%.2f,%.2f", pt[0]/100.0*W, pt[1]/100.0*H))
		}
		if len(pts) >= 2 {
			fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="#101418" stroke-width="10" stroke-linejoin="round" stroke-linecap="round"/>`, strings.Join(pts, " "))
			fmt.Fprintf(&b, `<polyline points="%s" fill="none" stroke="#f2c14e" stroke-width="5" stroke-linejoin="round" stroke-linecap="round"/>`, strings.Join(pts, " "))
		}
	}
	if v.From != nil {
		fx, fy := v.From.X/100.0*W, v.From.Y/100.0*H
		u := W / 100.0
		fmt.Fprintf(&b, `<g><title>%s — flight start</title><circle cx="%.2f" cy="%.2f" r="%.2f" fill="#2fbf71" stroke="#101418" stroke-width="%.2f"/></g>`,
			html.EscapeString(v.From.Name), fx, fy, 2.6*u, 0.5*u)
	}
	if v.To != nil {
		tx, ty := v.To.X/100.0*W, v.To.Y/100.0*H
		u := W / 100.0
		fmt.Fprintf(&b, `<g><title>%s — flight destination</title><polygon points="%.2f,%.2f %.2f,%.2f %.2f,%.2f %.2f,%.2f" fill="#e06c75" stroke="#101418" stroke-width="0.5"/></g>`,
			html.EscapeString(v.To.Name), tx, ty-2.8*u, tx+2.8*u, ty, tx, ty+2.8*u, tx-2.8*u, ty)
	}
	if hasArt {
		fmt.Fprintf(&b, `</svg></figure><details style="margin-top:6px;"><summary class="cursor-pointer text-xs font-medium text-base-content/80" style="cursor:pointer;padding:4px 0;">Map source</summary><p class="route-cap" style="margin:6px 0 0;">Client sidecar map art, UiMap %d (build %s); route line and endpoints in UiMap percent.</p></details></div>`,
			v.UIMap.ID, clientMapBuild)
	} else {
		fmt.Fprintf(&b, `</svg></div><details style="margin-top:6px;"><summary class="cursor-pointer text-xs font-medium text-base-content/80" style="cursor:pointer;padding:4px 0;">Map source</summary><p class="route-cap" style="margin:6px 0 0;">Map art unavailable for UiMap %d — schematic grid, not client art. Route line and endpoints are client taxi data in UiMap percent.</p></details></div>`,
			v.UIMap.ID)
	}
	if len(v.Rows) > 0 {
		b.WriteString(`<div class="route-tablewrap"><table class="route-table"><thead><tr><th>Leg</th><th>From → To</th><th>Path</th><th>Cost</th><th>Path nodes</th><th>Length</th></tr></thead><tbody>`)
		for _, r := range v.Rows {
			fmt.Fprintf(&b, `<tr><td>%s</td><td>%s → %s</td><td>Path %s</td><td>cost %s</td><td>%s path nodes</td><td>%s yards (3D)</td></tr>`,
				esc(r["leg"]), esc(r["from"]), esc(r["to"]), esc(r["path_id"]), esc(r["cost"]), esc(r["node_count"]), esc(r["length_yards_3d"]))
		}
		b.WriteString(`</tbody></table></div>`)
	}
	b.WriteString(gapsHTML(v.Gaps))
	return b.String()
}

func renderChainView(v *askengine.ViewPayload) string {
	if len(v.Nodes) == 0 {
		return gapsHTML(v.Gaps)
	}
	const boxW, boxH, gapX, gapY, pad = 176, 36, 34, 22, 12
	nodes := append([]askengine.ViewChainNode(nil), v.Nodes...)
	sort.SliceStable(nodes, func(i, j int) bool {
		if nodes[i].Col != nodes[j].Col {
			return nodes[i].Col < nodes[j].Col
		}
		if nodes[i].Row != nodes[j].Row {
			return nodes[i].Row < nodes[j].Row
		}
		return nodes[i].ID < nodes[j].ID
	})
	vcols := 4
	if len(nodes) < vcols {
		vcols = len(nodes)
	}
	if vcols < 1 {
		vcols = 1
	}
	type pos struct{ x, y, idx int }
	vpos := map[int64]pos{}
	for i, n := range nodes {
		vpos[n.ID] = pos{x: i % vcols, y: i / vcols, idx: i}
	}
	vrows := (len(nodes) + vcols - 1) / vcols
	W := pad*2 + vcols*boxW + maxInt(0, vcols-1)*gapX
	H := pad*2 + vrows*boxH + maxInt(0, vrows-1)*gapY + 28
	boxPos := func(id int64) (float64, float64) {
		p := vpos[id]
		return float64(pad + p.x*(boxW+gapX)), float64(pad + p.y*(boxH+gapY))
	}
	var b strings.Builder
	b.WriteString(`<div class="chain-dag"><div class="chain-frame">`)
	fmt.Fprintf(&b, `<svg class="chain-svg" viewBox="0 0 %d %d" preserveAspectRatio="xMidYMid meet" role="img" aria-label="%s">`,
		W, H, html.EscapeString(v.Alt))
	b.WriteString(`<defs><marker id="chain-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M 0 0 L 10 5 L 0 10 z" fill="#c9a86a"/></marker></defs>`)
	for _, e := range v.Edges {
		sp, ok1 := vpos[e.From]
		tp, ok2 := vpos[e.To]
		if !ok1 || !ok2 {
			continue
		}
		sx, sy := boxPos(e.From)
		tx, ty := boxPos(e.To)
		x1, y1 := sx+boxW/2, sy+boxH/2
		x2, y2 := tx+boxW/2, ty+boxH/2
		stroke := "#c9a86a"
		dash := ""
		if e.Style == "dashed" {
			stroke = "#8a93a0"
			dash = ` stroke-dasharray="8 6"`
		}
		if tp.y == sp.y && tp.idx > sp.idx {
			fmt.Fprintf(&b, `<line x1="%.0f" y1="%.0f" x2="%.0f" y2="%.0f" stroke="%s" stroke-width="3"%s marker-end="url(#chain-arrow)"/>`,
				sx+boxW, y1, tx, y2, stroke, dash)
		} else if tp.idx > sp.idx {
			midY := (y1 + y2) / 2
			fmt.Fprintf(&b, `<path d="M %.0f %.0f C %.0f %.0f, %.0f %.0f, %.0f %.0f" fill="none" stroke="%s" stroke-width="3"%s marker-end="url(#chain-arrow)"/>`,
				x1, y1, x1, midY, x2, midY, x2, y2, stroke, dash)
		} else {
			dip := y1 + 34
			if y2+34 > dip {
				dip = y2 + 34
			}
			fmt.Fprintf(&b, `<path d="M %.0f %.0f C %.0f %.0f, %.0f %.0f, %.0f %.0f" fill="none" stroke="%s" stroke-width="3"%s marker-end="url(#chain-arrow)"/>`,
				x1, y1, x1, dip, x2, dip, x2, y2, stroke, dash)
		}
	}
	focusID := int64(0)
	if v.FocusQuest != nil {
		focusID = v.FocusQuest.ID
	}
	for _, n := range nodes {
		x, y := boxPos(n.ID)
		short := n.Title
		if len([]rune(short)) > 26 {
			short = string([]rune(short)[:25]) + "…"
		}
		label := fmt.Sprintf("#%d %s", n.ID, short)
		if n.ID == focusID {
			label += " ●"
		}
		strokeC := "#4a545e"
		fill := "#22282f"
		if n.ID == focusID {
			strokeC = "#f2c14e"
			fill = "#332d18"
		}
		inner := fmt.Sprintf(`<g><title>%s: quest %d%s</title><rect x="%.0f" y="%.0f" width="%d" height="%d" rx="8" fill="%s" stroke="%s" stroke-width="%d"/><text x="%.0f" y="%.0f" text-anchor="middle" font-size="15" fill="#ece9e0">%s</text></g>`,
			html.EscapeString(n.Title), n.ID, map[bool]string{true: " (focus quest)"}[n.ID == focusID],
			x, y, boxW, boxH, fill, strokeC, map[bool]int{true: 4, false: 2}[n.ID == focusID],
			x+boxW/2, y+boxH/2+5, html.EscapeString(label))
		if n.ID != 0 {
			fmt.Fprintf(&b, `<a href="/quests/%d">%s</a>`, n.ID, inner)
		} else {
			b.WriteString(inner)
		}
	}
	b.WriteString(`</svg></div>`)
	b.WriteString(`<p class="chain-cap">Solid link: next in chain. Dashed link: breadcrumb (or a cycle back-edge, shown dashed). ● marks the focus quest. Relations are static world-layer data, not verified requirements.</p></div>`)
	if len(v.Rows) > 0 {
		b.WriteString(`<div class="chain-tablewrap"><table class="chain-table"><thead><tr><th>Quest</th><th>Level</th><th>Zone</th><th>Next</th><th>Previous</th><th>Relations</th></tr></thead><tbody>`)
		for _, r := range v.Rows {
			id, _ := intOf(r["id"])
			title := strOf(r["title"])
			links := func(ids any) string {
				vals := intListOf(ids)
				if len(vals) == 0 {
					return "none recorded"
				}
				parts := make([]string, 0, len(vals))
				for _, q := range vals {
					parts = append(parts, fmt.Sprintf(`<a href="/quests/%d">[#%d]</a>`, q, q))
				}
				return strings.Join(parts, ", ")
			}
			rels := strings.Join(strListOf(r["relations"]), ", ")
			if rels == "" {
				rels = "none recorded"
			}
			marker := ""
			if id == focusID {
				marker = " ●"
			}
			fmt.Fprintf(&b, `<tr><td>%s (#%d)%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>`,
				recLink(fmt.Sprintf("/quests/%d", id), title), id, marker, esc(r["level"]), esc(r["zone"]),
				links(r["next"]), links(r["prev"]), esc(rels))
		}
		b.WriteString(`</tbody></table></div>`)
	}
	b.WriteString(gapsHTML(v.Gaps))
	return b.String()
}

func renderRareView(v *askengine.ViewPayload) string {
	const W, H = 1002, 668
	var b strings.Builder
	list, drawn, noSpawn := 0, 0, 0
	if v.Listed != nil {
		list = *v.Listed
	}
	if v.Drawn != nil {
		drawn = *v.Drawn
	}
	if v.NoSpawn != nil {
		noSpawn = *v.NoSpawn
	}
	fmt.Fprintf(&b, `<p class="rare-counts">%d listed / %d drawn / %d no-spawn (ForeverDB rarenpc annotation, not client data)</p>`, list, drawn, noSpawn)
	srcLine := "Source: " + v.RareSrc
	if v.RareCommit != "" {
		srcLine += " ForeverDB rarenpc commit " + shortCommit(v.RareCommit)
	}
	if v.RareBuild != "" {
		srcLine += " · build " + v.RareBuild
	}
	b.WriteString(`<div class="rare-map" style="border:1px solid #2e3239;border-radius:8px;overflow:hidden;background:#181c20;"><svg class="rare-svg" viewBox="0 0 1002 668" preserveAspectRatio="xMidYMid meet" role="img" aria-label="Rare NPC pins" style="width:100%;height:auto;display:block;">`)
	fmt.Fprintf(&b, `<rect x="0" y="0" width="%d" height="%d" fill="#181c20"/>`, W, H)
	b.WriteString(svgGrid(W, H))
	for _, r := range v.Rows {
		x, okx := floatOf(r["x"])
		y, oky := floatOf(r["y"])
		id, _ := intOf(r["id"])
		if !okx || !oky {
			continue
		}
		px, py := x/100.0*W, y/100.0*H
		fmt.Fprintf(&b, `<a class="locate-pin zone-pin" href="/npcs/%d"><title>%s</title><circle cx="%.1f" cy="%.1f" r="16" fill="#ef476f" stroke="#101418" stroke-width="4"/></a>`,
			id, html.EscapeString(strOf(r["name"])), px, py)
	}
	b.WriteString(`</svg></div>`)
	if len(v.Rows) > 0 {
		chipSet := map[string]bool{}
		var chips []string
		b.WriteString(`<ul class="area-table list-none" style="list-style:none;margin:6px 0 0;padding:0;">`)
		for _, r := range v.Rows {
			id, _ := intOf(r["id"])
			name := strOf(r["name"])
			if name == "" {
				name = fmt.Sprintf("NPC %d", id)
			}
			spawns, _ := intOf(r["spawn_count"])
			spawnText := "no spawn points recorded"
			if spawns > 0 {
				spawnText = fmt.Sprintf("%d spawn point(s)", spawns)
			}
			chip := "community:foreverdb"
			if pm, ok := r["provenance"].(map[string]any); ok {
				if tb := strOf(pm["target_build"]); tb != "" {
					chip += " · " + tb
				}
			}
			if !chipSet[chip] {
				chipSet[chip] = true
				chips = append(chips, chip)
			}
			fmt.Fprintf(&b, `<li style="display:flex;flex-wrap:wrap;align-items:baseline;justify-content:space-between;gap:4px 12px;padding:6px 0;border-bottom:1px solid #23262c;min-width:0;"><span>%s</span><span class="text-xs text-base-content/75">%s</span></li>`,
				recLink(fmt.Sprintf("/npcs/%d", id), name), html.EscapeString(spawnText))
		}
		b.WriteString(`</ul>`)
		sort.Strings(chips)
		b.WriteString(`<details style="margin-top:6px;"><summary class="cursor-pointer text-xs font-medium text-base-content/80" style="cursor:pointer;padding:4px 0;">Rare data source</summary>`)
		fmt.Fprintf(&b, `<p class="rare-source" style="margin:6px 0 0;">%s</p>`, html.EscapeString(srcLine))
		if len(chips) > 0 {
			b.WriteString(`<p class="text-xs font-mono text-base-content/60" style="margin:6px 0 0;">Sources: ` + html.EscapeString(strings.Join(chips, ", ")) + `</p>`)
		}
		b.WriteString(`</details>`)
	} else {
		b.WriteString(`<details style="margin-top:6px;"><summary class="cursor-pointer text-xs font-medium text-base-content/80" style="cursor:pointer;padding:4px 0;">Rare data source</summary>`)
		fmt.Fprintf(&b, `<p class="rare-source" style="margin:6px 0 0;">%s</p></details>`, html.EscapeString(srcLine))
	}
	if v.Note != "" {
		fmt.Fprintf(&b, `<p class="rare-note">%s</p>`, html.EscapeString(v.Note))
	}
	b.WriteString(gapsHTML(v.Gaps))
	return b.String()
}

func renderItemSourcesView(v *askengine.ViewPayload) string {
	var b strings.Builder
	b.WriteString(`<div class="sources-ask">`)
	itemName := "item"
	var itemID int64
	if v.Item != nil {
		itemName = v.Item.Name
		itemID = v.Item.ID
	}
	if v.Availability == "empty" {
		fmt.Fprintf(&b, `<p class="muted">No drop source recorded for %s in this build; this is not a claim that the item does not drop.</p>`, esc(itemName))
	} else {
		if len(v.Designed) > 0 {
			b.WriteString(`<h2>Designed drop sources (world:polestar)</h2><div class="sources-tablewrap"><table class="sources-table"><thead><tr><th>Source</th><th>Type</th><th>Chance</th></tr></thead><tbody>`)
			for _, r := range v.Designed {
				sk := strOf(r["source_kind"])
				sid, _ := intOf(r["source_id"])
				href := ""
				if sk == "npc" {
					href = fmt.Sprintf("/npcs/%d", sid)
				} else if sk == "object" {
					href = fmt.Sprintf("/objects/%d", sid)
				}
				chance := "chance not recorded"
				if c, ok := floatOf(r["chance"]); ok {
					chance = fmt.Sprintf("%g%%", c)
				}
				fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td></tr>`,
					recLink(href, fmt.Sprintf("%s %d", sk, sid)), esc(sk), esc(chance))
			}
			b.WriteString(`</tbody></table></div>`)
		}
		if v.Truncated {
			total := 0
			if v.TotalMatch != nil {
				total = *v.TotalMatch
			}
			note := fmt.Sprintf("Showing first %d of %d", v.Cap, total)
			if itemID != 0 {
				note += fmt.Sprintf(` — full list in <a href="/api/v1/items/%d">JSON (/api/v1/items/%d)</a>`, itemID, itemID)
			}
			b.WriteString(`<div class="capnote">` + note + `.</div>`)
		}
		if len(v.Recorded) > 0 {
			b.WriteString(`<h2>Player-recorded samples (world:eglink)</h2><div class="sources-tablewrap"><table class="sources-table"><thead><tr><th>Source</th><th>Chance</th><th>Windows</th></tr></thead><tbody>`)
			for _, r := range v.Recorded {
				sk := strOf(r["source_kind"])
				sid, _ := intOf(r["source_id"])
				href := ""
				if sk == "npc" {
					href = fmt.Sprintf("/npcs/%d", sid)
				} else if sk == "object" {
					href = fmt.Sprintf("/objects/%d", sid)
				}
				chance := "—"
				if c, ok := floatOf(r["chance"]); ok {
					chance = fmt.Sprintf("%g%%", c)
				}
				fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td></tr>`,
					recLink(href, fmt.Sprintf("%s %d", sk, sid)), esc(chance), esc(r["windows"]))
			}
			b.WriteString(`</tbody></table></div>`)
		}
	}
	b.WriteString(gapsHTML(v.Gaps))
	b.WriteString(`</div>`)
	return b.String()
}

func renderReputationView(v *askengine.ViewPayload) string {
	var b strings.Builder
	b.WriteString(`<div class="reputation-ask">`)
	fid := int64(0)
	if v.Faction != nil {
		fid = v.Faction.ID
	}
	fmt.Fprintf(&b, `<p class="muted">Served layer: %s · availability: %s</p>`, esc(v.ServedLayer), esc(v.Availability))
	if len(v.Rows) > 0 {
		total := 0
		if v.TotalMatch != nil {
			total = *v.TotalMatch
		}
		b.WriteString(`<h2>Quest reputation rewards (world:questie)</h2><div class="sources-tablewrap"><table class="sources-table"><thead><tr><th>Quest</th><th>Amount</th><th>Layer</th><th>Status</th></tr></thead><tbody>`)
		for _, r := range v.Rows {
			qid, _ := intOf(r["quest_id"])
			qtitle := strOf(r["quest_title"])
			if qtitle == "" {
				qtitle = fmt.Sprintf("Quest %d", qid)
			}
			status := "Agreed"
			if conf, _ := r["conflict"].(bool); conf {
				status = "Disputed (see drawer)"
			}
			fmt.Fprintf(&b, `<tr><td>%s</td><td>%v</td><td>%s</td><td>%s</td></tr>`,
				recLink(fmt.Sprintf("/quests/%d", qid), qtitle), esc(r["amount"]), esc(r["layer"]), esc(status))
		}
		b.WriteString(`</tbody></table></div>`)
		if v.Truncated {
			shown := len(v.Rows)
			if v.Cap > 0 && v.Cap < shown {
				shown = v.Cap
			}
			note := fmt.Sprintf("Showing first %d of %d quest rows", shown, total)
			if fid != 0 {
				note += fmt.Sprintf(` — full list in <a href="/factions/%d">/factions/%d</a> or <a href="/api/v1/factions/%d">JSON (/api/v1/factions/%d)</a>`, fid, fid, fid, fid)
			}
			b.WriteString(`<div class="capnote">` + note + `.</div>`)
		}
	}
	conflicts := 0
	if v.ConflictsTotal != nil {
		conflicts = *v.ConflictsTotal
	}
	if conflicts > 0 {
		fmt.Fprintf(&b, `<details class="rep-conflicts-drawer"><summary>Per-faction amount disagreements (%d)</summary>`, conflicts)
		b.WriteString(`<div class="sources-tablewrap"><table class="sources-table"><thead><tr><th>Quest</th><th>Chosen layer</th><th>Other layer</th></tr></thead><tbody>`)
		for _, c := range v.Conflicts {
			qid, _ := intOf(c["quest_id"])
			qtitle := strOf(c["quest_title"])
			if qtitle == "" {
				qtitle = fmt.Sprintf("Quest %d", qid)
			}
			fmt.Fprintf(&b, `<tr><td>%s</td><td>%s: %v</td><td>%s: %v</td></tr>`,
				recLink(fmt.Sprintf("/quests/%d", qid), qtitle), esc(c["chosen_layer"]), esc(c["chosen_amount"]), esc(c["other_layer"]), esc(c["other_amount"]))
		}
		b.WriteString(`</tbody></table></div></details>`)
		if v.ConflictsTruncated {
			shown := len(v.Conflicts)
			if v.CapConflict > 0 && v.CapConflict < shown {
				shown = v.CapConflict
			}
			note := fmt.Sprintf("Showing first %d of %d per-faction amount disagreements", shown, conflicts)
			if fid != 0 {
				note += fmt.Sprintf(` — full list in <a href="/factions/%d">/factions/%d</a> or <a href="/api/v1/factions/%d">JSON (/api/v1/factions/%d)</a>`, fid, fid, fid, fid)
			}
			b.WriteString(`<div class="capnote">` + note + `.</div>`)
		}
	}
	if fid != 0 {
		fmt.Fprintf(&b, `<p class="muted">Full faction record: <a href="/factions/%d">/factions/%d</a>.</p>`, fid, fid)
	}
	b.WriteString(gapsHTML(v.Gaps))
	b.WriteString(`</div>`)
	return b.String()
}

func renderRowsTable(v *askengine.ViewPayload, cols, heads []string) string {
	var b strings.Builder
	if len(v.Rows) == 0 {
		return gapsHTML(v.Gaps)
	}
	b.WriteString(`<div class="sources-tablewrap"><table class="sources-table"><thead><tr>`)
	for _, h := range heads {
		b.WriteString(`<th>` + html.EscapeString(h) + `</th>`)
	}
	b.WriteString(`</tr></thead><tbody>`)
	for _, r := range v.Rows {
		b.WriteString(`<tr>`)
		for _, c := range cols {
			val := r[c]
			if c == "href" || c == "name" {
				if href := strOf(r["href"]); href != "" && c == "name" {
					fmt.Fprintf(&b, `<td>%s</td>`, recLink(href, strOf(r["name"])))
					continue
				}
			}
			fmt.Fprintf(&b, `<td>%s</td>`, esc(formatFieldVal(val)))
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</tbody></table></div>`)
	b.WriteString(gapsHTML(v.Gaps))
	return b.String()
}

func renderDungeonBossesView(v *askengine.ViewPayload) string {
	if len(v.Rows) == 0 {
		return gapsHTML(v.Gaps)
	}
	var b strings.Builder
	b.WriteString(`<div class="sources-tablewrap"><table class="sources-table"><caption>Client DungeonEncounter names in client order.</caption><thead><tr><th>Encounter</th><th>Match / note</th></tr></thead><tbody>`)
	seenDetail := map[string]bool{}
	var details []string
	for _, r := range v.Rows {
		name := strOf(r["name"])
		href := strOf(r["npc_href"])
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
		b.WriteString(`<tr><td>`)
		if derived && href != "" {
			b.WriteString(plainRecLink(href, name))
		} else {
			b.WriteString(esc(name))
		}
		fmt.Fprintf(&b, `</td><td>%s</td></tr>`, esc(label))
	}
	b.WriteString(`</tbody></table></div>`)
	if len(details) > 0 {
		b.WriteString(`<details style="margin-top:4px;"><summary>Match records</summary><p>`)
		b.WriteString(esc(strings.Join(details, " · ")))
		b.WriteString(`</p></details>`)
	}
	b.WriteString(gapsHTML(v.Gaps))
	return b.String()
}

func renderDungeonEntranceView(v *askengine.ViewPayload) string {
	var b strings.Builder
	if len(v.Rows) > 0 {
		r := v.Rows[0]
		if uimap, ok := intOf(r["ui_map"]); ok {
			xp, _ := floatOf(r["x_percent"])
			yp, _ := floatOf(r["y_percent"])
			if inZonePct(xp, yp) {
				zoneName := strings.TrimSpace(strOf(r["zone_name"]))
				alt := fmt.Sprintf("Map of UiMap %d", uimap)
				if zoneName != "" {
					alt = "Map of " + zoneName
				}
				if art, hasArt := findSidecarArt(uimap); hasArt {
					px, py := art.px(xp), art.py(yp)
					u := float64(art.Width) / 100.0
					fmt.Fprintf(&b, `<div class="locate-map" style="border:1px solid #2e3239;border-radius:8px;padding:8px;background:#0d0e11;"><figure class="locate-figure" style="position:relative;margin:0"><img src="/map-art/%d.png" alt="%s" style="display:block;width:100%%;height:auto"/>`,
						uimap, html.EscapeString(alt))
					fmt.Fprintf(&b, `<svg class="locate-svg" style="position:absolute;top:0;left:0;width:100%%;height:100%%" viewBox="0 0 %d %d" preserveAspectRatio="xMidYMid meet" role="img" aria-label="%s">`,
						art.Width, art.Height, html.EscapeString(v.Alt))
					fmt.Fprintf(&b, `<circle cx="%.2f" cy="%.2f" r="%.2f" fill="#e8b04b" stroke="#181c20" stroke-width="%.2f"/></svg></figure></div>`,
						px, py, 0.7*u, 0.2*u)
					fmt.Fprintf(&b, `<p class="locate-cap">Client sidecar map art, UiMap %d (build %s); entrance in UiMap percent.</p></div>`, uimap, clientMapBuild)
				} else {
					fmt.Fprintf(&b, `<div class="locate-map"><svg class="locate-svg" viewBox="0 0 100 100" role="img" aria-label="%s">`, html.EscapeString(v.Alt))
					b.WriteString(`<rect x="0" y="0" width="100" height="100" fill="#181c20"/>`)
					b.WriteString(svgGrid(100, 100))
					fmt.Fprintf(&b, `<circle cx="%.2f" cy="%.2f" r="1.75" fill="#e8b04b" stroke="#181c20" stroke-width="0.5"/></svg>`+
						`<p class="locate-cap">Map art unavailable for UiMap %d — schematic grid, not client art.</p></div>`, xp, yp, uimap)
				}
			}
		}
	}
	b.WriteString(`<div class="sources-tablewrap" style="max-width:100%;overflow-x:auto;"><table class="sources-table" style="width:100%;table-layout:fixed;border-collapse:collapse;"><thead><tr><th style="padding:6px 4px;text-align:left;overflow-wrap:anywhere;">UiMap</th><th style="padding:6px 4px;text-align:left;overflow-wrap:anywhere;">X</th><th style="padding:6px 4px;text-align:left;overflow-wrap:anywhere;">Y</th><th style="padding:6px 4px;text-align:left;overflow-wrap:anywhere;">X %</th><th style="padding:6px 4px;text-align:left;overflow-wrap:anywhere;">Y %</th><th style="padding:6px 4px;text-align:left;overflow-wrap:anywhere;">Zone</th></tr></thead><tbody>`)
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
		fmt.Fprintf(&b, `<tr><td style="padding:6px 4px;overflow-wrap:anywhere;">%s</td><td style="padding:6px 4px;overflow-wrap:anywhere;">%s</td><td style="padding:6px 4px;overflow-wrap:anywhere;">%s</td><td style="padding:6px 4px;overflow-wrap:anywhere;">%s</td><td style="padding:6px 4px;overflow-wrap:anywhere;">%s</td><td style="padding:6px 4px;overflow-wrap:anywhere;">%s</td></tr>`,
			esc(r["ui_map"]), esc(r["x"]), esc(r["y"]), esc(r["x_percent"]), esc(r["y_percent"]), esc(zoneLabel))
	}
	b.WriteString(`</tbody></table></div>`)
	if len(details) > 0 {
		b.WriteString(`<details style="margin-top:4px;"><summary>Record details</summary><p>`)
		b.WriteString(esc(strings.Join(details, " · ")))
		b.WriteString(`</p></details>`)
	}
	b.WriteString(gapsHTML(v.Gaps))
	return b.String()
}

func renderDungeonOverviewView(v *askengine.ViewPayload) string {
	var b strings.Builder

	b.WriteString(gapsHTML(v.Gaps))
	return b.String()
}

func renderGenericView(v *askengine.ViewPayload) string {
	if len(v.Rows) == 0 {
		return gapsHTML(v.Gaps)
	}
	var b strings.Builder
	keys := make([]string, 0, len(v.Rows[0]))
	for k := range v.Rows[0] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b.WriteString(`<div class="sources-tablewrap"><table class="sources-table"><thead><tr>`)
	for _, k := range keys {
		b.WriteString(`<th>` + html.EscapeString(k) + `</th>`)
	}
	b.WriteString(`</tr></thead><tbody>`)
	for _, r := range v.Rows {
		b.WriteString(`<tr>`)
		for _, k := range keys {
			fmt.Fprintf(&b, `<td>%s</td>`, esc(formatFieldVal(r[k])))
		}
		b.WriteString(`</tr>`)
	}
	b.WriteString(`</tbody></table></div>`)
	b.WriteString(gapsHTML(v.Gaps))
	return b.String()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// --------------------------------------------------------------------------
// Ask Excellence Wave 1: 20px icon tiles, candidate helpers, bespoke views.
// Every dynamic string below passes through html.EscapeString (esc) or is an
// integer formatted with strconv/fmt. Callers render with templ.Raw(vm.ViewHTML),
// so nothing unescaped ever enters these builders.
// --------------------------------------------------------------------------

const iconTileWrapStyle = "position:relative;display:inline-flex;width:20px;height:20px;border-radius:4px;overflow:hidden;flex:none;background:#23262c;border:1px solid #2e3239;align-items:center;justify-content:center;"
const iconImgStyle = "position:absolute;inset:0;width:100%;height:100%;display:block;"

func iconTileHTML(iconVal any) string {
	var b strings.Builder
	b.WriteString(`<span style="` + iconTileWrapStyle + `" aria-hidden="true">`)
	if id, ok := intOf(iconVal); ok && id > 0 {
		fmt.Fprintf(&b, `<img src="/icons/%d.png" alt="" loading="lazy" style="%s" onerror="this.remove()"/>`, id, iconImgStyle)
	}
	b.WriteString(`</span>`)
	return b.String()
}

func candidateIconID(c askengine.Candidate) int64 {
	if c.IconID != nil && *c.IconID > 0 {
		return *c.IconID
	}
	return 0
}

func candidateHref(c askengine.Candidate) string {
	if c.Href != "" {
		return c.Href
	}
	switch c.Kind {
	case "item":
		return fmt.Sprintf("/items/%d", c.ID)
	case "spell":
		return fmt.Sprintf("/spells/%d", c.ID)
	case "quest":
		return fmt.Sprintf("/quests/%d", c.ID)
	case "npc":
		return fmt.Sprintf("/npcs/%d", c.ID)
	case "object":
		return fmt.Sprintf("/objects/%d", c.ID)
	}
	return c.Href
}

func candidateLinkStyle(c askengine.Candidate) string {
	if c.Kind == "item" && c.QualityID != nil {
		return fmt.Sprintf("color: %s;", render.QualityColor(int(*c.QualityID)))
	}
	if c.Kind == "spell" {
		return "color: #8fb3e8;"
	}
	return ""
}

func linkStyleForQuality(qualityID *int) string {
	if qualityID == nil {
		return ""
	}
	return fmt.Sprintf("color: %s;", render.QualityColor(*qualityID))
}

func isDeprecatedCandidate(c askengine.Candidate) bool {
	return strings.Contains(strings.ToLower(c.Name), "deprecated")
}

func candidateMetaText(c askengine.Candidate) string {
	parts := make([]string, 0, 4)
	if s := strings.TrimSpace(c.Subtext); s != "" {
		parts = append(parts, s)
	}
	if s := strings.TrimSpace(c.PowerCost); s != "" {
		parts = append(parts, s)
	}
	if c.ItemLevel != nil {
		if c.Kind == "quest" || c.Kind == "npc" {
			parts = append(parts, fmt.Sprintf("Level %d", *c.ItemLevel))
		} else if c.Kind == "item" {
			parts = append(parts, fmt.Sprintf("Item level %d", *c.ItemLevel))
		}
	}
	if c.Kind == "item" && c.QualityID != nil {
		parts = append(parts, render.DecodeQuality(int(*c.QualityID)))
	}
	return strings.Join(parts, " · ")
}

func sliceWindow(cands []askengine.Candidate, start, count int) []askengine.Candidate {
	if start >= len(cands) {
		return nil
	}
	end := len(cands)
	if count > 0 && start+count < end {
		end = start + count
	}
	return cands[start:end]
}

func renderQuestRewardsViewHTML(v *askengine.ViewPayload) string {
	return renderComponentHTML(context.Background(), QuestRewardsView(v))
}

func renderQuestMoneyViewHTML(v *askengine.ViewPayload) string {
	return renderComponentHTML(context.Background(), QuestMoneyView(v))
}

func renderZoneLevelViewHTML(v *askengine.ViewPayload) string {
	return renderComponentHTML(context.Background(), ZoneLevelView(v))
}

func renderNPCQuestsViewHTML(v *askengine.ViewPayload) string {
	return renderComponentHTML(context.Background(), NPCQuestsView(v))
}

func shortCommit(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

// renderQuestPrereqViewHTML renders Wave 4 quest.prereq linked chips as house
// [Name] links with data-notthott="quest:<id>" and honest mode/breadcrumb labels.
func renderQuestPrereqViewHTML(v *askengine.ViewPayload) string {
	return renderComponentHTML(context.Background(), QuestPrereqView(v))
}

// renderZoneNPCsViewHTML renders Wave 4 zone.npcs NPC [Name] chips with
// data-notthott="npc:<id>" plus a zone page link that has NO data-notthott.
func renderZoneNPCsViewHTML(v *askengine.ViewPayload) string {
	return renderComponentHTML(context.Background(), ZoneNPCsView(v))
}

// ---------------------------------------------------------------------------
// Deterministic expansion rows views (5 new view kinds; brief §3, D3).
// Shared data projection feeds both the templ component ExpandRowsView (in
// ask.templ) and renderAskView's legacy entry point.

func expandViewKind(kind string) bool {
	switch kind {
	case "trainer_profession_in_zone", "trainers_in_place", "trainer_spells_taught_by", "vendor_stock_by_npc", "npc_drops", "item_price", "compare_records", "holiday_schedule", "profession_rank_trainers":
		return true
	}
	return false
}

func expandIntent(intent string) bool {
	switch intent {
	case "trainer.profession_in_zone", "trainer.spells_taught_by", "vendors.stock_by_npc", "npc.drops", "item.price", "unheld_domain":
		return true
	}
	return false
}

type expandCell struct {
	Text     string
	Href     string
	LinkName string
}

type expandTableVM struct {
	Kind           string
	Mode           string
	Headers        []string
	Rows           [][]expandCell
	ProvHeaders    []string
	ProvRows       [][]expandCell
	Total          int
	Cap            int
	Truncated      bool
	ProvenanceText string
}

// separateProvenanceColumns moves layer/source provenance columns out of the
// visible rows table into a closed drawer table (raw values stay in HTML).
func (tv *expandTableVM) separateProvenanceColumns() {
	if len(tv.Headers) == 0 || len(tv.Rows) == 0 {
		return
	}
	provIdx := map[int]bool{}
	for i, h := range tv.Headers {
		lh := strings.ToLower(strings.TrimSpace(h))
		if lh == "source" || lh == "label source" {
			provIdx[i] = true
		}
	}
	if len(provIdx) == 0 {
		return
	}
	visIdx := make([]int, 0, len(tv.Headers))
	provCols := make([]int, 0, len(provIdx))
	origHeaders := tv.Headers
	for i, h := range origHeaders {
		if provIdx[i] {
			provCols = append(provCols, i)
			tv.ProvHeaders = append(tv.ProvHeaders, h)
		} else {
			visIdx = append(visIdx, i)
		}
	}
	visRows := make([][]expandCell, 0, len(tv.Rows))
	provRows := make([][]expandCell, 0, len(tv.Rows))
	for _, r := range tv.Rows {
		var vr, pr []expandCell
		for _, i := range visIdx {
			if i < len(r) {
				vr = append(vr, r[i])
			}
		}
		for _, i := range provCols {
			if i < len(r) {
				pr = append(pr, r[i])
			}
		}
		visRows = append(visRows, vr)
		provRows = append(provRows, pr)
	}
	tv.Headers = make([]string, 0, len(visIdx))
	for _, i := range visIdx {
		tv.Headers = append(tv.Headers, origHeaders[i])
	}
	tv.Rows = visRows
	tv.ProvRows = provRows
}

func renderExpandRowsHTML(v *askengine.ViewPayload) string {
	if v == nil {
		return ""
	}
	return renderComponentHTML(context.Background(), ExpandRowsView(v))
}

func expandI64Text(v any) string {
	switch n := v.(type) {
	case int64:
		return strconv.FormatInt(n, 10)
	case int:
		return strconv.Itoa(n)
	case float64:
		return strconv.FormatInt(int64(n), 10)
	case *int64:
		if n != nil {
			return strconv.FormatInt(*n, 10)
		}
	}
	return ""
}

func expandNilOrText(v any, fallback string) string {
	if s, ok := v.(string); ok {
		if strings.TrimSpace(s) != "" {
			return s
		}
		return fallback
	}
	if s := expandI64Text(v); s != "" {
		return s
	}
	return fallback
}

func expandPriceCell(gscText string, copper any) string {
	id := expandI64Text(copper)
	if gscText != "" && id != "" {
		return gscText + " (" + id + " copper)"
	}
	if gscText != "" {
		return gscText
	}
	return "not held"
}

// lootSourceEntryLabel maps the internal npc_drops source flags to a clean
// player-readable label for the visible "Source entries" cell. Raw tags
// (dropped_by, designed, recorded, source_origin values with underscores)
// never render outside the provenance drawer; the JSON /api/v1 payload keeps
// the verbatim fields untouched.
func lootSourceEntryLabel(sourceOrigin string, inDrop, designed bool) string {
	if inDrop && designed {
		return "Drop table + designed"
	}
	if inDrop {
		return "Drop table"
	}
	origin := strings.ToLower(strings.TrimSpace(sourceOrigin))
	if strings.Contains(origin, "dropped_by") && strings.Contains(origin, "designed") {
		return "Drop table + designed"
	}
	if strings.Contains(origin, "dropped_by") {
		return "Drop table"
	}
	switch origin {
	case "designed":
		return "Game data"
	case "recorded":
		return "Player sample"
	case "":
		return "Game data"
	}
	// Humanize any other internal tag: drop a layer prefix (annot:/world:),
	// turn underscores/hyphens into spaces, and title-case each word so no
	// underscore tag leaks into visible table text.
	if i := strings.LastIndex(origin, ":"); i >= 0 {
		origin = origin[i+1:]
	}
	origin = strings.NewReplacer("_", " ", "-", " ").Replace(origin)
	words := strings.Fields(origin)
	if len(words) == 0 {
		return "Game data"
	}
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func expandTableData(v *askengine.ViewPayload) expandTableVM {
	tv := expandTableVM{Kind: v.Kind, Mode: v.Mode, Truncated: v.Truncated, Cap: v.Cap, ProvenanceText: strings.Join(v.Provenance, ", ")}
	if v.TotalMatch != nil {
		tv.Total = *v.TotalMatch
	} else {
		tv.Total = len(v.Rows)
	}
	tv.Rows = [][]expandCell{}
	switch v.Kind {
	case "trainer_profession_in_zone":
		tv.Headers = []string{"NPC", "Label (npc.subname)", "Zone", "Label source"}
		for _, r := range v.Rows {
			href := strOf(r["href"])
			name := strOf(r["name"])
			idTxt := expandI64Text(r["npc_id"])
			tv.Rows = append(tv.Rows, []expandCell{
				{Href: href, LinkName: name, Text: "#" + idTxt},
				{Text: strOf(r["subname"])},
				{Text: strOf(r["zone_name"])},
				{Text: strOf(r["provenance"])},
			})
		}
	case "trainers_in_place":
		tv.Headers = []string{"NPC", "Label (npc.subname)", "Zone", "Label source"}
		for _, r := range v.Rows {
			tv.Rows = append(tv.Rows, []expandCell{
				{Href: strOf(r["href"]), LinkName: strOf(r["name"]), Text: "#" + expandI64Text(r["npc_id"])},
				{Text: strOf(r["subname"])},
				{Text: strOf(r["zone"])},
				{Text: strOf(r["provenance"])},
			})
		}
	case "trainer_spells_taught_by":
		if v.Mode == "trainer_cost" {
			tv.Headers = []string{"Spell", "Trainer NPC", "Rank", "Training cost"}
			for _, r := range v.Rows {
				tv.Rows = append(tv.Rows, []expandCell{
					{Href: strOf(r["href"]), LinkName: strOf(r["spell_name"]), Text: "#" + expandI64Text(r["spell_id"])},
					{Href: strOf(r["npc_href"]), LinkName: strOf(r["npc_name"]), Text: "#" + expandI64Text(r["npc_id"])},
					{Text: expandNilOrText(r["rank_text"], "not recorded")},
					{Text: expandNilOrText(r["cost_text"], "not recorded")},
				})
			}
		} else {
			tv.Headers = []string{"Spell", "Rank", "Level", "Training cost", "Source"}
			for _, r := range v.Rows {
				tv.Rows = append(tv.Rows, []expandCell{
					{Href: strOf(r["href"]), LinkName: strOf(r["name"]), Text: "#" + expandI64Text(r["spell_id"])},
					{Text: expandNilOrText(r["rank_text"], "not recorded")},
					{Text: expandNilOrText(r["level"], "not recorded")},
					{Text: expandPriceCell(strOf(r["cost_text"]), r["cost_copper"])},
					{Text: strOf(r["provenance"])},
				})
			}
		}
	case "vendor_stock_by_npc":
		tv.Headers = []string{"Item", "Stack", "Cost", "Entry sources", "Source"}
		for _, r := range v.Rows {
			tv.Rows = append(tv.Rows, []expandCell{
				{Href: strOf(r["href"]), LinkName: strOf(r["name"]), Text: "#" + expandI64Text(r["item_id"])},
				{Text: expandNilOrText(r["stack"], "not recorded")},
				{Text: expandPriceCell(strOf(r["cost_text"]), r["cost_copper"])},
				{Text: expandNilOrText(r["entry_sources"], "not recorded")},
				{Text: strOf(r["provenance"])},
			})
		}
	case "npc_drops":
		tv.Headers = []string{"Item", "Source entries", "Rate", "Source"}
		for _, r := range v.Rows {
			inDrop, _ := r["in_dropped_by"].(bool)
			designed, _ := r["designed"].(bool)
			sourceEntry := lootSourceEntryLabel(strOf(r["source_origin"]), inDrop, designed)
			rate := strOf(r["rate"])
			if rate == "" {
				rate = "not recorded"
			}
			tv.Rows = append(tv.Rows, []expandCell{
				{Href: strOf(r["href"]), LinkName: strOf(r["name"]), Text: "#" + expandI64Text(r["item_id"])},
				{Text: sourceEntry},
				{Text: rate},
				{Text: strOf(r["provenance"])},
			})
		}
	case "item_price":
		tv.Headers = []string{"Item", "Buy price", "Sell price", "Source"}
		for _, r := range v.Rows {
			tv.Rows = append(tv.Rows, []expandCell{
				{Href: strOf(r["href"]), LinkName: strOf(r["name"]), Text: "#" + expandI64Text(r["item_id"])},
				{Text: expandPriceCell(strOf(r["buy_gsc"]), r["buy_price"])},
				{Text: expandPriceCell(strOf(r["sell_gsc"]), r["sell_price"])},
				{Text: strOf(r["provenance"])},
			})
		}
	case "holiday_schedule":
		tv.Headers = []string{"Holiday", "Duration (Duration_0)", "Flags (Flags)", "Recorded calendar values"}
		for _, r := range v.Rows {
			nameTxt := strOf(r["name"]) + " (#" + expandI64Text(r["id"]) + ")"
			tv.Rows = append(tv.Rows, []expandCell{
				{Text: nameTxt},
				{Text: expandNilOrText(r["duration_text"], "Duration not recorded")},
				{Text: expandNilOrText(r["flags_text"], "Flags not recorded")},
				{Text: expandNilOrText(r["dates_text"], "Calendar dates — raw in provenance")},
			})
		}
	case "compare_records":
		leftHdr, rightHdr := "Left", "Right"
		for _, r := range v.Rows {
			if ln := strOf(r["left_name"]); ln != "" {
				leftHdr = ln
			}
			if rn := strOf(r["right_name"]); rn != "" {
				rightHdr = rn
			}
			break
		}
		tv.Headers = []string{"Field", leftHdr, rightHdr}
		for _, r := range v.Rows {
			if b, ok := r["is_entity_row"].(bool); ok && b {
				lid, rid := expandI64Text(r["left_id"]), expandI64Text(r["right_id"])
				tv.Rows = append(tv.Rows, []expandCell{
					{Text: "Record"},
					{Href: strOf(r["left_href"]), LinkName: strOf(r["left_name"]), Text: "#" + lid},
					{Href: strOf(r["right_href"]), LinkName: strOf(r["right_name"]), Text: "#" + rid},
				})
				continue
			}
			tv.Rows = append(tv.Rows, []expandCell{
				{Text: strOf(r["label"])},
				{Text: expandNilOrText(r["left_text"], "not recorded")},
				{Text: expandNilOrText(r["right_text"], "not recorded")},
			})
		}
	case "profession_rank_trainers":
		tv.Headers = []string{"NPC", "Skill line", "Rank", "Source"}
		for _, r := range v.Rows {
			tv.Rows = append(tv.Rows, []expandCell{
				{Href: strOf(r["href"]), LinkName: strOf(r["name"]), Text: "#" + expandI64Text(r["npc_id"])},
				{Text: strOf(r["skill_line_name"])},
				{Text: strOf(r["rank_label"])},
				{Text: strOf(r["provenance"])},
			})
		}
	}
	tv.separateProvenanceColumns()
	return tv
}
