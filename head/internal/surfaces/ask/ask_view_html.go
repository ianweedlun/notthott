package ask

import (
	"fmt"
	"html"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/render"
)

func esc(v any) string { return html.EscapeString(fmt.Sprintf("%v", v)) }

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
		return renderGenericView(v)
	case "dungeon_bosses":
		return renderDungeonBossesView(v)
	case "dungeon_entrance":
		return renderDungeonEntranceView(v)
	case "dungeon_overview":
		return renderDungeonOverviewView(v)
	case "diff":
		return `<p class="diff-note">Build diff: see <a href="/diff">/diff</a>.</p>`
	}
	return ""
}

func renderAreaView(v *askengine.ViewPayload) string {
	var b strings.Builder
	b.WriteString(`<div class="area-view">`)
	if v.Zone != nil {
		fmt.Fprintf(&b, `<div class="text-sm"><span class="text-base-content/70">Zone: </span>%s</div>`,
			recLink(fmt.Sprintf("/zones/%d", v.Zone.ID), v.Zone.Name))
	}
	if len(v.ZoneCandidates) > 0 {
		links := make([]string, 0, len(v.ZoneCandidates))
		for _, c := range v.ZoneCandidates {
			links = append(links, recLink(fmt.Sprintf("/zones/%d", c.ID), fmt.Sprintf("zone %d — %s", c.ID, c.Name)))
		}
		b.WriteString(`<div class="area-sugg">Ambiguous zone name; see zone record: ` + strings.Join(links, ", ") + `</div>`)
	}
	if len(v.Suggestions) > 0 {
		chips := make([]string, 0, len(v.Suggestions))
		for _, s := range v.Suggestions {
			chips = append(chips, fmt.Sprintf("%s (%d)", esc(s.Name), s.CountInBand))
		}
		b.WriteString(`<div class="area-sugg">Neighbouring zones with quests at this level: ` + strings.Join(chips, ", ") + `</div>`)
	}
	if len(v.Rows) > 0 {
		total := 0
		if v.TotalMatch != nil {
			total = *v.TotalMatch
		}
		b.WriteString(`<div class="area-tablewrap"><table class="area-table"><caption>`)
		fmt.Fprintf(&b, "Quests in this area (showing %d of %d).", len(v.Rows), total)
		b.WriteString(`</caption><thead><tr><th>Title</th><th>Level</th><th>Giver</th><th>Source</th></tr></thead><tbody>`)
		for _, r := range v.Rows {
			id, _ := intOf(r["id"])
			title := strOf(r["title"])
			if title == "" {
				title = fmt.Sprintf("Quest %d", id)
			}
			level := "not recorded"
			if lv, ok := intOf(r["level"]); ok {
				level = strconv.FormatInt(lv, 10)
			}
			giver := "not recorded"
			if gm, ok := r["giver"].(map[string]any); ok {
				gid, _ := intOf(gm["id"])
				gname := strOf(gm["name"])
				if gname == "" {
					gname = fmt.Sprintf("NPC %d", gid)
				}
				giver = recLink(fmt.Sprintf("/npcs/%d", gid), gname)
			}
			chip := "world:questie"
			if pm, ok := r["provenance"].(map[string]any); ok {
				if s := strOf(pm["source"]); s != "" {
					chip = s
				}
				if tb := strOf(pm["target_build"]); tb != "" {
					chip += " · " + tb
				}
			}
			fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td><td><span class="source-chip">%s</span></td></tr>`,
				recLink(fmt.Sprintf("/quests/%d", id), title), esc(level), giver, esc(chip))
		}
		b.WriteString(`</tbody></table></div>`)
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
	b.WriteString(`<div class="locate-map">`)
	if hasArt {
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
		b.WriteString(`</svg></figure>`)
		fmt.Fprintf(&b, `<p class="locate-cap">Client sidecar map art, UiMap %d (build %s); pin sources: %s.</p>`,
			uimap, clientMapBuild, esc(mapCoordinateSources(v.Layers)))
	} else {
		b.WriteString(`<div class="locate-map-frame"><svg class="locate-svg" style="position:relative" viewBox="0 0 100 100" preserveAspectRatio="xMidYMid meet" role="img" aria-label="`)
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
		b.WriteString(`<div class="locate-tablewrap"><table class="locate-table"><thead><tr><th>Pin</th><th>Role</th><th>Spawn zone</th><th>X %</th><th>Y %</th><th>Precision</th></tr></thead><tbody>`)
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
			role := strings.Join(strListOf(r["roles"]), ", ")
			x, _ := floatOf(r["x"])
			y, _ := floatOf(r["y"])
			prec := strOf(r["precision"])
			if prec == "approx" {
				prec = "approximate"
			} else {
				prec = "client precision"
			}
			fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td><td>%.2f</td><td>%.2f</td><td>%s · %s</td></tr>`,
				recLink(href, label), esc(role), esc(r["zone"]), x, y, esc(prec), esc(r["source"]))
		}
		b.WriteString(`</tbody></table></div>`)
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
		fmt.Fprintf(&b, `</svg></figure><p class="route-cap">Client sidecar map art, UiMap %d (build %s); route line and endpoints in UiMap percent.</p></div>`,
			v.UIMap.ID, clientMapBuild)
	} else {
		fmt.Fprintf(&b, `</svg></div><p class="route-cap">Map art unavailable for UiMap %d — schematic grid, not client art. Route line and endpoints are client taxi data in UiMap percent.</p></div>`,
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
	fmt.Fprintf(&b, `<p class="rare-source">%s</p>`, html.EscapeString(srcLine))
	b.WriteString(`<div class="rare-map"><svg class="rare-svg" viewBox="0 0 1002 668" preserveAspectRatio="xMidYMid meet" role="img" aria-label="Rare NPC pins">`)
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
		b.WriteString(`<div class="area-tablewrap"><table class="area-table"><thead><tr><th>NPC</th><th>ID</th><th>Spawns in this zone</th><th>Source</th></tr></thead><tbody>`)
		for _, r := range v.Rows {
			id, _ := intOf(r["id"])
			name := strOf(r["name"])
			if name == "" {
				name = fmt.Sprintf("NPC %d", id)
			}
			spawns, _ := intOf(r["spawn_count"])
			spawnText := "no spawn points in the world layer"
			if spawns > 0 {
				spawnText = fmt.Sprintf("%d spawn point(s)", spawns)
			}
			chip := "community:foreverdb"
			if pm, ok := r["provenance"].(map[string]any); ok {
				if tb := strOf(pm["target_build"]); tb != "" {
					chip += " · " + tb
				}
				if cm := strOf(pm["commit"]); cm != "" {
					chip += " · commit " + shortCommit(cm)
				}
			}
			fmt.Fprintf(&b, `<tr><td>%s</td><td>%d</td><td>%s</td><td><span class="source-chip">%s</span></td></tr>`,
				recLink(fmt.Sprintf("/npcs/%d", id), name), id, html.EscapeString(spawnText), html.EscapeString(chip))
		}
		b.WriteString(`</tbody></table></div>`)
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
	for _, r := range v.Rows {
		name := strOf(r["name"])
		href := strOf(r["npc_href"])
		derived, _ := r["derived"].(bool)
		label := "no NPC match recorded (client DungeonEncounter name)"
		if derived {
			label = "derived name match (derived_name_match)"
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
	if len(v.Provenance) > 0 {
		b.WriteString(`<p class="text-xs max-w-prose">Encounter source: ` + html.EscapeString(strings.Join(v.Provenance, " · ")) + `.</p>`)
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
					fmt.Fprintf(&b, `<div class="locate-map"><figure class="locate-figure" style="position:relative;margin:0"><img src="/map-art/%d.png" alt="%s" style="display:block;width:100%%;height:auto"/>`,
						uimap, html.EscapeString(alt))
					fmt.Fprintf(&b, `<svg class="locate-svg" style="position:absolute;top:0;left:0;width:100%%;height:100%%" viewBox="0 0 %d %d" preserveAspectRatio="xMidYMid meet" role="img" aria-label="%s">`,
						art.Width, art.Height, html.EscapeString(v.Alt))
					fmt.Fprintf(&b, `<circle cx="%.2f" cy="%.2f" r="%.2f" fill="#e8b04b" stroke="#181c20" stroke-width="%.2f"/></svg></figure>`,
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
	b.WriteString(`<div class="sources-tablewrap"><table class="sources-table"><thead><tr><th>ui_map</th><th>x</th><th>y</th><th>x (percent)</th><th>y (percent)</th><th>Zone</th></tr></thead><tbody>`)
	for _, r := range v.Rows {
		zoneLabel := "not recorded (zone_not_recorded)"
		if z := strOf(r["zone_name"]); z != "" {
			zoneLabel = z
		}
		fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>`,
			esc(r["ui_map"]), esc(r["x"]), esc(r["y"]), esc(r["x_percent"]), esc(r["y_percent"]), esc(zoneLabel))
	}
	b.WriteString(`</tbody></table></div>`)
	if len(v.Provenance) > 0 {
		b.WriteString(`<p class="text-xs max-w-prose">Entrance source: ` + html.EscapeString(strings.Join(v.Provenance, " · ")) + ` (cjber/tweaks-forever); level/encounter facts from client build.</p>`)
	}
	b.WriteString(gapsHTML(v.Gaps))
	return b.String()
}

func renderDungeonOverviewView(v *askengine.ViewPayload) string {
	var b strings.Builder
	b.WriteString(`<p class="text-xs max-w-prose">Summary fields above.`)
	if len(v.Provenance) > 0 {
		b.WriteString(` Provenance pins: ` + html.EscapeString(strings.Join(v.Provenance, " · ")) + ` (cjber/tweaks-forever for entrance).`)
	}
	b.WriteString(`</p>`)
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
	var fixedRows, choiceRows, moneyRows, repRows []map[string]any
	for _, r := range v.Rows {
		switch strOf(r["row_type"]) {
		case "item":
			if strOf(r["group"]) == "choice" {
				choiceRows = append(choiceRows, r)
			} else {
				fixedRows = append(fixedRows, r)
			}
		case "money":
			moneyRows = append(moneyRows, r)
		case "reputation":
			repRows = append(repRows, r)
		}
	}
	var b strings.Builder
	b.WriteString(`<div class="space-y-4" data-view-mode="quest_rewards">`)
	writeItemGroup := func(title string, rows []map[string]any) {
		if len(rows) == 0 {
			return
		}
		b.WriteString(`<section><h2 class="text-sm font-semibold mb-2">` + esc(title) + `</h2><ul class="space-y-1.5 list-none p-0 m-0">`)
		for _, r := range rows {
			id, _ := intOf(r["item_id"])
			name := strOf(r["name"])
			href := strOf(r["href"])
			suffix := ""
			if cnt, ok := intOf(r["count"]); ok && cnt > 1 {
				suffix = fmt.Sprintf(" × %d", cnt)
			}
			b.WriteString(`<li class="flex items-center gap-2 flex-wrap">`)
			b.WriteString(iconTileHTML(r["icon_id"]))
			if name != "" && href != "" {
				b.WriteString(recLink(href, name))
			} else if name != "" {
				b.WriteString(`<span>[` + esc(name) + `]</span>`)
			} else {
				b.WriteString(esc(fmt.Sprintf("Item #%d", id)))
			}
			if suffix != "" {
				b.WriteString(`<span class="text-xs font-mono text-base-content/80">` + esc(suffix) + `</span>`)
			}
			b.WriteString(`</li>`)
		}
		b.WriteString(`</ul></section>`)
	}
	writeItemGroup("You receive", fixedRows)
	writeItemGroup("Choose one", choiceRows)
	for _, mr := range moneyRows {
		mt := strOf(mr["money_text"])
		if mt == "" {
			continue
		}
		mk := strOf(mr["money_kind"])
		b.WriteString(`<div class="text-sm font-medium" data-reward-money data-money-kind="` + esc(mk) + `">` + esc(mt) + `</div>`)
	}
	if len(repRows) > 0 {
		b.WriteString(`<section><h2 class="text-sm font-semibold mb-2">Reputation rewards</h2><ul class="flex flex-wrap gap-x-4 gap-y-1.5 list-none p-0 m-0 text-sm">`)
		for _, r := range repRows {
			prefix := strOf(r["prefix"])
			fid, _ := intOf(r["faction_id"])
			fname := strOf(r["faction_name"])
			if fname == "" {
				fname = fmt.Sprintf("Faction #%d", fid)
			}
			href := strOf(r["href"])
			if href == "" && fid > 0 {
				href = fmt.Sprintf("/factions/%d", fid)
			}
			b.WriteString(`<li class="flex items-center gap-1"><span class="font-mono text-xs text-base-content/80">` + esc(prefix) + `</span>`)
			b.WriteString(recLink(href, fname))
			b.WriteString(`</li>`)
		}
		b.WriteString(`</ul></section>`)
	}
	if len(fixedRows)+len(choiceRows) == 0 && len(moneyRows) == 0 {
		b.WriteString(`<p class="text-xs text-base-content/75">No item or money rewards recorded in the held layers for this quest (absence stated explicitly, never guessed).</p>`)
	}
	if len(v.Provenance) > 0 {
		b.WriteString(`<p class="text-xs font-mono text-base-content/60">Reward sources: ` + esc(strings.Join(v.Provenance, ", ")) + `</p>`)
	}
	b.WriteString(gapsHTML(v.Gaps))
	b.WriteString(`</div>`)
	return b.String()
}

func renderQuestMoneyViewHTML(v *askengine.ViewPayload) string {
	var b strings.Builder
	b.WriteString(`<div class="space-y-3" data-view-mode="quest_money">`)
	wroteMoney := false
	for _, r := range v.Rows {
		if strOf(r["row_type"]) != "money" {
			continue
		}
		mt := strOf(r["money_text"])
		if mt == "" {
			continue
		}
		wroteMoney = true
		b.WriteString(`<div class="text-sm font-semibold" data-reward-money data-money-kind="` + esc(strOf(r["money_kind"])) + `">` + esc(mt) + `</div>`)
	}
	if !wroteMoney {
		b.WriteString(`<div data-reward-money data-money-kind="none" class="text-sm text-base-content/80">No turn-in cost or money reward recorded in held layers.</div>`)
	}
	var qRows []map[string]any
	for _, r := range v.Rows {
		if strOf(r["row_type"]) == "quest" {
			qRows = append(qRows, r)
		}
	}
	if len(qRows) > 0 {
		b.WriteString(`<section><h2 class="text-sm font-semibold mb-2">Matching quests with this entry</h2><ul class="grid grid-cols-1 sm:grid-cols-2 gap-1.5 list-none p-0 m-0 text-sm">`)
		for _, r := range qRows {
			id, _ := intOf(r["quest_id"])
			title := strOf(r["title"])
			if title == "" {
				title = fmt.Sprintf("Quest %d", id)
			}
			href := strOf(r["href"])
			if href == "" {
				href = fmt.Sprintf("/quests/%d", id)
			}
			b.WriteString(`<li class="flex items-baseline gap-2 min-w-0 flex-wrap">`)
			b.WriteString(recLink(href, title))
			b.WriteString(`<span class="font-mono text-[11px] text-base-content/60">#` + strconv.FormatInt(id, 10) + `</span>`)
			b.WriteString(`</li>`)
		}
		b.WriteString(`</ul></section>`)
	}
	if len(v.Provenance) > 0 {
		b.WriteString(`<p class="text-xs font-mono text-base-content/60">Money source layer: ` + esc(strings.Join(v.Provenance, ", ")) + `</p>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}

func renderZoneLevelViewHTML(v *askengine.ViewPayload) string {
	var b strings.Builder
	b.WriteString(`<div class="space-y-2 text-sm" data-view-mode="zone_level">`)
	if len(v.Rows) > 0 {
		r := v.Rows[0]
		mn, ok1 := intOf(r["min_level"])
		mx, ok2 := intOf(r["max_level"])
		if ok1 && ok2 {
			fmt.Fprintf(&b, `<div><span class="text-base-content/70">Level range: </span><span class="font-mono font-semibold">%d–%d</span> <span class="text-xs text-base-content/60">(levels %d-%d)</span></div>`, mn, mx, mn, mx)
		} else {
			b.WriteString(`<p class="text-base-content/80">Level range not recorded for this zone (zone_level_not_recorded); never substituted with a dungeon level.</p>`)
		}
		ml := strOf(r["method_label"])
		if ml != "" {
			b.WriteString(`<div class="text-xs text-base-content/75">Method: ` + esc(ml) + `</div>`)
		}
	}
	if len(v.Provenance) > 0 {
		b.WriteString(`<p class="text-xs font-mono text-base-content/60">Layer: ` + esc(strings.Join(v.Provenance, ", ")) + `</p>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}

func renderNPCQuestsViewHTML(v *askengine.ViewPayload) string {
	var givenRows, finRows []map[string]any
	for _, r := range v.Rows {
		switch strOf(r["row_type"]) {
		case "given":
			givenRows = append(givenRows, r)
		case "finished":
			finRows = append(finRows, r)
		}
	}
	givenTotal, finTotal := len(givenRows), len(finRows)
	if len(givenRows) > 0 {
		if n, ok := intOf(givenRows[0]["given_total"]); ok {
			givenTotal = int(n)
		}
	}
	if len(finRows) > 0 {
		if n, ok := intOf(finRows[0]["finished_total"]); ok {
			finTotal = int(n)
		}
	}
	var b strings.Builder
	b.WriteString(`<div class="space-y-4" data-view-mode="npc_quests">`)
	writeQuestGroup := func(heading, capText string, rows []map[string]any, emptyNote string) {
		b.WriteString(`<section><h2 class="text-sm font-semibold mb-1">` + esc(heading) + `</h2>`)
		if capText != "" {
			b.WriteString(`<p class="text-xs text-base-content/70 mb-2">` + esc(capText) + `</p>`)
		}
		if len(rows) == 0 {
			b.WriteString(`<p class="text-sm text-base-content/75">` + esc(emptyNote) + `</p></section>`)
			return
		}
		b.WriteString(`<ul class="space-y-1 list-none p-0 m-0 text-sm">`)
		for _, r := range rows {
			id, _ := intOf(r["quest_id"])
			title := strOf(r["title"])
			if title == "" {
				title = fmt.Sprintf("Quest %d", id)
			}
			href := strOf(r["href"])
			if href == "" {
				href = fmt.Sprintf("/quests/%d", id)
			}
			lvText := "Level not recorded"
			if lv, ok := intOf(r["level"]); ok {
				lvText = fmt.Sprintf("Level %d", lv)
			}
			b.WriteString(`<li class="flex items-baseline justify-between gap-3 flex-wrap border-b border-neutral/30 pb-1">`)
			b.WriteString(recLink(href, title))
			b.WriteString(`<span class="font-mono text-[11px] text-base-content/70">` + esc(lvText) + `</span>`)
			b.WriteString(`</li>`)
		}
		b.WriteString(`</ul></section>`)
	}
	gCap := ""
	if givenTotal > 0 {
		gCap = fmt.Sprintf("Showing %d of %d quests given", len(givenRows), givenTotal)
	}
	fCap := ""
	if finTotal > 0 {
		fCap = fmt.Sprintf("Showing %d of %d turn-in quests", len(finRows), finTotal)
	}
	writeQuestGroup("Quests given", gCap, givenRows, "No quests given recorded in the held givers layer for this NPC.")
	writeQuestGroup("Turn-in quests", fCap, finRows, "No turn-in quests recorded in the held finishers layer for this NPC.")
	if len(v.Provenance) > 0 {
		b.WriteString(`<p class="text-xs font-mono text-base-content/60">Quest relation source: ` + esc(strings.Join(v.Provenance, ", ")) + `</p>`)
	}
	b.WriteString(`</div>`)
	return b.String()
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
	if v == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<div class="space-y-3 text-sm" data-view-mode="quest_prereq">`)
	b.WriteString(`<section><h2 class="text-sm font-semibold mb-1">Linked prerequisite / lead-in quests</h2>`)
	if len(v.Rows) == 0 {
		b.WriteString(`<p class="text-sm text-base-content/80 max-w-prose">No prerequisite quests listed in the held field.</p></section></div>`)
		return b.String()
	}
	b.WriteString(`<ul class="flex flex-wrap gap-3 list-none p-0 m-0">`)
	for _, r := range v.Rows {
		id, _ := intOf(r["id"])
		if id <= 0 {
			continue
		}
		href := strOf(r["href"])
		if href == "" {
			href = fmt.Sprintf("/quests/%d", id)
		}
		name := strOf(r["name"])
		if name == "" {
			name = fmt.Sprintf("#%d", id)
		}
		md := strOf(r["mode"])
		b.WriteString(`<li class="flex items-baseline gap-2 flex-wrap">`)
		b.WriteString(recLink(href, name))
		meta := ""
		if md != "" {
			meta = "mode " + md
		}
		if bc, _ := r["breadcrumb"].(bool); bc {
			if meta != "" {
				meta += " · "
			}
			meta += "lead-in"
		}
		if meta != "" {
			b.WriteString(`<span class="text-xs text-base-content/75">` + esc(meta) + `</span>`)
		}
		b.WriteString(`</li>`)
	}
	b.WriteString(`</ul></section>`)
	if len(v.Provenance) > 0 {
		b.WriteString(`<p class="text-xs text-base-content/70 max-w-prose">Source: held quest.prereq winner field (` + esc(strings.Join(v.Provenance, ", ")) + `).</p>`)
	} else {
		b.WriteString(`<p class="text-xs text-base-content/70 max-w-prose">Source: held quest.prereq winner field (v_field_provenance).</p>`)
	}
	b.WriteString(`</div>`)
	return b.String()
}

// renderZoneNPCsViewHTML renders Wave 4 zone.npcs NPC [Name] chips with
// data-notthott="npc:<id>" plus a zone page link that has NO data-notthott.
func renderZoneNPCsViewHTML(v *askengine.ViewPayload) string {
	if v == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<div class="space-y-3 text-sm" data-view-mode="zone_npcs">`)
	if v.Zone != nil && v.Zone.ID > 0 {
		b.WriteString(`<div class="text-xs text-base-content/80">Zone spawn map and layers: ` +
			recLink(fmt.Sprintf("/zones/%d", v.Zone.ID), v.Zone.Name) + `</div>`)
	}
	b.WriteString(`<section><h2 class="text-sm font-semibold mb-1">NPCs with this held zone assignment</h2>`)
	if len(v.Rows) == 0 {
		b.WriteString(`<p class="text-sm text-base-content/80 max-w-prose">0 NPCs carry a held npc.zone assignment for this zone. Open the linked zone page for held spawn map layers.</p></section></div>`)
		return b.String()
	}
	b.WriteString(`<ul class="space-y-1.5 list-none p-0 m-0 text-sm">`)
	for _, r := range v.Rows {
		id, _ := intOf(r["id"])
		if id <= 0 {
			continue
		}
		href := strOf(r["href"])
		if href == "" {
			href = fmt.Sprintf("/npcs/%d", id)
		}
		name := strOf(r["name"])
		if name == "" {
			name = fmt.Sprintf("NPC %d", id)
		}
		lv := strOf(r["level"])
		b.WriteString(`<li class="flex items-baseline justify-between gap-3 flex-wrap border-b border-neutral/30 pb-1">`)
		b.WriteString(recLink(href, name))
		if lv != "" && lv != "not recorded" {
			b.WriteString(`<span class="text-xs text-base-content/75">Level ` + esc(lv) + `</span>`)
		} else {
			b.WriteString(`<span class="text-xs text-base-content/70">Level not recorded</span>`)
		}
		b.WriteString(`</li>`)
	}
	b.WriteString(`</ul></section>`)
	b.WriteString(`<p class="text-xs text-base-content/70 max-w-prose">Source: npc.zone from world:questie; held zone assignment, not an exhaustive world spawn census.</p>`)
	b.WriteString(`</div>`)
	return b.String()
}
