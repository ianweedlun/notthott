package askengine

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

var regexpMustCompile = regexp.MustCompile

// ---------------------------------------------------------------------------
// View intents: map_locate, chain, route_flight, npc.rare.
//
// Every input comes from the PG statement model (pg_layers.go): spawn points,
// quest relations, taxi geometry and zone UiMap placements. No SQLite file is
// opened at runtime.

type mapCandidate struct {
	Kind string
	ID   int64
	Name string
}

func (c mapCandidate) entity() Entity {
	href := ""
	switch c.Kind {
	case "npc":
		href = fmt.Sprintf("/npcs/%d", c.ID)
	case "zone":
		href = fmt.Sprintf("/zones/%d", c.ID)
	case "taxi_node":
		href = fmt.Sprintf("/taxi/%d", c.ID)
	}
	return Entity{Kind: c.Kind, ID: c.ID, Name: c.Name, Href: href}
}

func candidatesResponse(intent, reason string, cands []mapCandidate) *Response {
	ents := make([]Entity, 0, len(cands))
	candsOut := make([]Candidate, 0, len(cands))
	for _, c := range cands {
		ents = append(ents, c.entity())
		candsOut = append(candsOut, Candidate{Kind: c.Kind, ID: c.ID, Name: c.Name, Href: c.entity().Href})
	}
	return &Response{Status: "ambiguous", Intent: intent, Reason: reason, Entities: ents, Candidates: candsOut}
}

// ---------------------------------------------------------------- map_locate

var (
	locateGiverRe  = regexpMustCompile(`(?i)^where\s+is\s+the\s+giver\s+of\s+(?:quest\s+)?(.+?)\s*[?.!]*$`)
	locateFinishRe = regexpMustCompile(`(?i)^where\s+is\s+the\s+(?:finisher|turn-?in)\s+of\s+(?:quest\s+)?(.+?)\s*[?.!]*$`)
	locateFlightRe = regexpMustCompile(`(?i)^where\s+is\s+the\s+flight\s+master\s+in\s+(.+?)\s*[?.!]*$`)
	locateNPCIPRe  = regexpMustCompile(`(?i)^(?:(?:where\s+is\s+)?npc\s+#?(\d+)|where\s+is\s+(?:the\s+)?npc\s+#?(\d+))\s*[?.!]*$`)
)

// mapLocateDeps injects the DB lookups behind map_locate NPC resolution and view
// building so hermetic unit tests can supply fixture rows without PG.
type mapLocateDeps struct {
	worldNPCNames func(ctx context.Context) ([]npcNameRow, error) // world:questie pool (preserves zone/ambiguity rules)
	anyNPCNames   func(ctx context.Context) ([]npcNameRow, error) // all layers, fallback only
	// npcRowsForFrag, when non-nil (production PG deps), returns only the
	// winner NPC rows matching frag's SQL prefilter; the exact areaKey loops
	// then run on that shortlist. Nil in fixture deps, which fall back to
	// worldNPCNames/anyNPCNames above (the hermetic test seam).
	npcRowsForFrag func(ctx context.Context, frag string, allLayers bool) ([]npcNameRow, error)
	npcName        func(ctx context.Context, id int64) (npcNameRow, bool, error)
	spawnPoints    func(ctx context.Context, kind string, id int64) ([]spawnPoint, *layerSet, bool)
	zoneGeom       func(ctx context.Context, zoneID int64) *zoneGeom
	areaPool       func(ctx context.Context) []areaZone
	taxiNodes      func(ctx context.Context) map[int64]taxiNode
}

func pgMapLocateDeps(pool *pgxpool.Pool) mapLocateDeps {
	return mapLocateDeps{
		// worldNPCNames/anyNPCNames stay nil in production deps: every
		// fragment-matching caller goes through npcNamesForFrag, which uses
		// the SQL prefilter below. The legacy fields remain the hermetic
		// fixture seam (locate_consistency_test.go).
		npcRowsForFrag: func(ctx context.Context, frag string, allLayers bool) ([]npcNameRow, error) {
			return pgNPCNamesMatching(ctx, pool, frag, allLayers)
		},
		npcName: func(ctx context.Context, id int64) (npcNameRow, bool, error) { return pgLocateNPCName(ctx, pool, id) },
		spawnPoints: func(ctx context.Context, kind string, id int64) ([]spawnPoint, *layerSet, bool) {
			return pgSpawnPoints(ctx, pool, kind, id)
		},
		zoneGeom: func(ctx context.Context, zoneID int64) *zoneGeom {
			g, _ := loadZoneGeom(ctx, pool, zoneID)
			return g
		},
		areaPool: func(ctx context.Context) []areaZone { return loadAreaPool(ctx, pool) },
		taxiNodes: func(ctx context.Context) map[int64]taxiNode {
			nodes, _, _, ok, err := pgTaxiGraph(ctx, pool)
			if err != nil || !ok {
				return nil
			}
			return nodes
		},
	}
}

// npcNamesForFrag returns the NPC name rows to search for frag: the SQL
// prefilter shortlist when npcRowsForFrag is set (production), else the
// legacy full-pool seam (hermetic fixtures).
func (d mapLocateDeps) npcNamesForFrag(ctx context.Context, frag string, allLayers bool) ([]npcNameRow, error) {
	if d.npcRowsForFrag != nil {
		return d.npcRowsForFrag(ctx, frag, allLayers)
	}
	if allLayers {
		if d.anyNPCNames == nil {
			return nil, nil
		}
		return d.anyNPCNames(ctx)
	}
	if d.worldNPCNames == nil {
		return nil, nil
	}
	return d.worldNPCNames(ctx)
}

func queryMapLocate(ctx context.Context, pool *pgxpool.Pool, text string) (*Response, error) {
	return queryMapLocateWithDeps(ctx, pool, text, pgMapLocateDeps(pool))
}

func queryMapLocateWithDeps(ctx context.Context, pool *pgxpool.Pool, text string, deps mapLocateDeps) (*Response, error) {
	trimmed := strings.TrimSpace(text)

	// "where is the giver/finisher of quest N".
	if m := locateGiverRe.FindStringSubmatch(trimmed); m != nil {
		return locateQuestFrag(ctx, pool, m[1], "giver")
	}
	if m := locateFinishRe.FindStringSubmatch(trimmed); m != nil {
		return locateQuestFrag(ctx, pool, m[1], "finisher")
	}

	// "where is the flight master in <zone>" -> the zone's flight masters.
	if m := locateFlightRe.FindStringSubmatch(trimmed); m != nil {
		zid, cands := resolveZoneFragment(ctx, pool, m[1])
		switch {
		case zid != 0:
			return buildLocateZoneView(ctx, pool, zid), nil
		case len(cands) > 1:
			return candidatesResponse("map_locate", "locate_ambiguous", cands), nil
		default:
			return &Response{Status: "not_found", Intent: "map_locate", Reason: "map_zone_not_found"}, nil
		}
	}

	// "what do I kill/need/collect/do for quest N" -> the quest's objectives.
	if m := locateObjectiveRe.FindStringSubmatch(trimmed); m != nil {
		return locateQuestFrag(ctx, pool, m[1], "full")
	}

	// "where is NPC <id>".
	if m := locateNPCIPRe.FindStringSubmatch(trimmed); m != nil {
		num := m[1]
		if num == "" {
			num = m[2]
		}
		id, _ := strconv.ParseInt(num, 10, 64)
		if n, ok, err := deps.npcName(ctx, id); ok && err == nil {
			return buildLocateNPCViewDeps(ctx, id, n.Name, deps), nil
		}
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "npc_not_found"}, nil
	}

	// Generic "where is <fragment>": exact NPC name, else the declared pool.
	frag := locateFragment(trimmed)
	if frag == "" {
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"}, nil
	}
	if m := regexpMustCompile(`(?i)^npc\s+#?(\d+)$`).FindStringSubmatch(frag); m != nil {
		id, _ := strconv.ParseInt(m[1], 10, 64)
		if n, ok, err := deps.npcName(ctx, id); ok && err == nil {
			return buildLocateNPCViewDeps(ctx, id, n.Name, deps), nil
		}
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "npc_not_found"}, nil
	}
	if id, name, ok := exactNPCDeps(ctx, frag, deps, false); ok {
		return buildLocateNPCViewDeps(ctx, id, name, deps), nil
	}
	cands := locatePoolDeps(ctx, frag, deps)
	switch {
	case len(cands) > 1:
		return candidatesResponse("map_locate", "locate_ambiguous", cands), nil
	case len(cands) == 1:
		c := cands[0]
		switch c.Kind {
		case "npc":
			return buildLocateNPCViewDeps(ctx, c.ID, c.Name, deps), nil
		case "zone":
			return buildLocateZoneView(ctx, pool, c.ID), nil
		default:
			// Taxi node: resolve the zone through its name suffix.
			if bf, ok := flightZoneByName(ctx, pool, c.Name); ok {
				return buildLocateZoneView(ctx, pool, bf), nil
			}
			return candidatesResponse("map_locate", "locate_ambiguous", []mapCandidate{c}), nil
		}
	default:
		// Declared pool missed (e.g. Polestar-only NPC name like Groundskeeper
		// Lomar, or an exact-named NPC from a non-questie layer). Only fall back
		// to an all-layer exact NPC match that actually has spawn rows, so zone
		// prefixes (Duskwood/Stormwind) and nonexistent names are untouched.
		if id, name, ok := exactNPCDeps(ctx, frag, deps, true); ok {
			if _, _, hasSpawn := deps.spawnPoints(ctx, "npc", id); hasSpawn {
				return buildLocateNPCViewDeps(ctx, id, name, deps), nil
			}
		}
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"}, nil
	}
}

func locateQuestFrag(ctx context.Context, pool *pgxpool.Pool, frag, scope string) (*Response, error) {
	frag = strings.TrimSpace(frag)
	var qid int64
	var ok bool
	if id, isID := parseQuestID(frag); isID {
		qid, ok = id, worldQuestExists(ctx, pool, id)
	} else {
		qid, ok = resolveQuestByTitle(ctx, pool, frag)
	}
	if !ok {
		if scope == "full" && locateObjectiveRe.MatchString(frag) {
			return &Response{Status: "not_found", Intent: "map_locate", Reason: "quest_not_found"}, nil
		}
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "quest_not_found"}, nil
	}
	return buildLocateQuestView(ctx, pool, qid, scope), nil
}

var locateObjectiveRe = regexpMustCompile(`(?i)^what\s+do\s+i\s+(?:kill|need|collect|do)\s+for\s+(.+?)\s*[?.!]*$`)

func locateFragment(text string) string {
	f := text
	f = regexpMustCompile(`(?i)^where\s+(?:is|are)\s+`).ReplaceAllString(f, "")
	f = strings.TrimSpace(f)
	f = strings.Trim(f, " ?.!\"'")
	return f
}

func parseQuestID(frag string) (int64, bool) {
	f := strings.TrimSpace(frag)
	f = regexpMustCompile(`(?i)^quest\s+#?(\d+)$`).ReplaceAllString(f, "$1")
	f = strings.TrimSpace(f)
	if id, err := strconv.ParseInt(f, 10, 64); err == nil {
		return id, true
	}
	return 0, false
}

func resolveQuestByTitle(ctx context.Context, pool *pgxpool.Pool, frag string) (int64, bool) {
	want := areaKey(frag)
	if want == "" {
		return 0, false
	}
	titles, err := pgQuestTitlesMatching(ctx, pool, frag)
	if err != nil {
		return 0, false
	}
	var matches []int64
	for _, q := range titles {
		if !q.WorldExport {
			continue
		}
		if areaKey(q.Title) == want {
			matches = append(matches, q.ID)
		}
	}
	if len(matches) == 0 {
		return 0, false
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i] < matches[j] })
	return matches[0], true
}

// exactNPCDeps returns the unique NPC whose normalized name equals frag. When
// allLayers is false it uses the world:questie pool (zone/ambiguity safe); when
// true it also searches non-questie layers for the place_not_found fallback.
func exactNPCDeps(ctx context.Context, frag string, deps mapLocateDeps, allLayers bool) (int64, string, bool) {
	key := areaKey(frag)
	if key == "" {
		return 0, "", false
	}
	names, err := deps.npcNamesForFrag(ctx, frag, allLayers)
	if err != nil {
		return 0, "", false
	}
	var found []npcNameRow
	for _, n := range names {
		if areaKey(n.Name) == key {
			found = append(found, n)
		}
	}
	if len(found) == 1 {
		return found[0].ID, found[0].Name, true
	}
	return 0, "", false
}

// locatePoolDeps builds the declared candidate pool for a generic "where is X":
// NPCs whose name starts with "<frag> ", taxi nodes whose head equals frag,
// and areas whose name equals frag or starts with "<frag> ".
func locatePoolDeps(ctx context.Context, frag string, deps mapLocateDeps) []mapCandidate {
	low := strings.ToLower(strings.TrimSpace(frag))
	if low == "" {
		return nil
	}
	var out []mapCandidate
	seen := map[int64]bool{}

	add := func(kind string, id int64, name string) {
		if seen[id] {
			return
		}
		seen[id] = true
		out = append(out, mapCandidate{Kind: kind, ID: id, Name: name})
	}

	if names, err := deps.npcNamesForFrag(ctx, frag, false); err == nil {
		for _, n := range names {
			nl := strings.ToLower(n.Name)
			if nl == low || strings.HasPrefix(nl, low+" ") {
				add("npc", n.ID, n.Name)
			}
		}
	}
	if nodes := deps.taxiNodes(ctx); nodes != nil {
		ids := make([]int64, 0, len(nodes))
		for id := range nodes {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			n := nodes[id]
			head := n.Name
			if i := strings.Index(head, ","); i >= 0 {
				head = head[:i]
			}
			if strings.EqualFold(strings.TrimSpace(head), low) {
				add("taxi_node", id, n.Name)
			}
		}
	}
	for _, z := range deps.areaPool(ctx) {
		if strings.EqualFold(strings.TrimSpace(z.Name), low) ||
			strings.HasPrefix(strings.ToLower(z.Name), low+" ") {
			add("zone", z.ID, z.Name)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return kindRank(out[i].Kind) < kindRank(out[j].Kind)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func kindRank(k string) int {
	switch k {
	case "npc":
		return 0
	case "zone":
		return 1
	case "taxi_node":
		return 2
	}
	return 3
}

// resolveZoneFragment resolves a zone name/id to one area id, returning the
// candidate areas when ambiguous (preferring top-level areas).
func resolveZoneFragment(ctx context.Context, pool *pgxpool.Pool, frag string) (int64, []mapCandidate) {
	frag = strings.TrimSpace(frag)
	if id, ok := parseQuestID(frag); ok {
		if zoneExists(ctx, pool, id) {
			return id, nil
		}
		return 0, nil
	}
	if m := regexpMustCompile(`(?i)^zone\s+#?(\d+)$`).FindStringSubmatch(frag); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil && zoneExists(ctx, pool, id) {
			return id, nil
		}
		return 0, nil
	}
	key := areaKey(frag)
	if key == "" {
		return 0, nil
	}
	poolZones := loadAreaPool(ctx, pool)
	type area struct {
		id     int64
		name   string
		parent int64
	}
	var areas []area
	for _, z := range poolZones {
		areas = append(areas, area{id: z.ID, name: z.Name, parent: z.Parent})
	}
	var exact []area
	for _, a := range areas {
		if areaKey(a.name) == key {
			exact = append(exact, a)
		}
	}
	if len(exact) == 1 {
		return exact[0].id, nil
	}
	if len(exact) > 1 {
		cands := make([]mapCandidate, 0, len(exact))
		for _, a := range exact {
			cands = append(cands, mapCandidate{Kind: "zone", ID: a.id, Name: a.name})
		}
		return 0, cands
	}
	var prefix []area
	for _, a := range areas {
		if strings.HasPrefix(strings.ToLower(a.name), key+" ") {
			prefix = append(prefix, a)
		}
	}
	// Bare zone name => top-level map area, not a subzone sharing the prefix.
	var top []area
	for _, a := range prefix {
		if a.parent == 0 {
			top = append(top, a)
		}
	}
	if len(top) > 0 {
		prefix = top
	}
	if len(prefix) == 0 {
		return 0, nil
	}
	shortest := len(areaKey(prefix[0].name))
	for _, a := range prefix[1:] {
		if len(areaKey(a.name)) < shortest {
			shortest = len(areaKey(a.name))
		}
	}
	exact = exact[:0]
	for _, a := range prefix {
		if len(areaKey(a.name)) == shortest {
			exact = append(exact, a)
		}
	}
	if len(exact) == 1 {
		return exact[0].id, nil
	}
	cands := make([]mapCandidate, 0, len(exact))
	for _, a := range exact {
		cands = append(cands, mapCandidate{Kind: "zone", ID: a.id, Name: a.name})
	}
	return 0, cands
}

func zoneExists(ctx context.Context, pool *pgxpool.Pool, id int64) bool {
	return pgZoneExists(ctx, pool, id)
}

// ------------------------------------------------------------ locate builders

type spawnPt struct {
	Zone  int64 // AreaTable zone id (zone-percent layers only)
	X, Y  float64
	Layer string
}

type spawnGroup struct {
	UIMap  int64
	Points []spawnPt
}

type spawnGroupStats struct {
	WithheldYards    int // world-yard (non zone-percent) tuples withheld from plotting
	WithheldSentinel int // (-1,-1) sentinels and out-of-range tuples filtered out
}

// groupZonePercentSpawns keeps only verified zone-percent points (map = AreaTable
// zone id, x/y in 0..100). Polestar points carry continent Map IDs and world
// yards, so they are never looked up as AreaTable ids and never plotted as %.
func groupZonePercentSpawns(pts []spawnPoint, geomFor func(int64) *zoneGeom) ([]spawnGroup, spawnGroupStats) {
	var st spawnGroupStats
	groups := map[int64]*spawnGroup{}
	for _, p := range pts {
		if p.X == -1 && p.Y == -1 {
			st.WithheldSentinel++
			continue
		}
		if p.Layer != "world:questie" {
			st.WithheldYards++
			continue
		}
		if p.X < 0 || p.X > 100 || p.Y < 0 || p.Y > 100 {
			st.WithheldSentinel++
			continue
		}
		g := geomFor(p.Map)
		if g == nil || g.Zone.UIMapID == nil {
			continue
		}
		uid := *g.Zone.UIMapID
		grp := groups[uid]
		if grp == nil {
			grp = &spawnGroup{UIMap: uid}
			groups[uid] = grp
		}
		grp.Points = append(grp.Points, spawnPt{Zone: p.Map, X: p.X, Y: p.Y, Layer: p.Layer})
	}
	ids := make([]int64, 0, len(groups))
	for id := range groups {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out := make([]spawnGroup, 0, len(ids))
	for _, id := range ids {
		out = append(out, *groups[id])
	}
	return out, st
}

func groupSpawnsWithStats(ctx context.Context, pool *pgxpool.Pool, pts []spawnPoint, geoms map[int64]*zoneGeom) ([]spawnGroup, spawnGroupStats) {
	return groupZonePercentSpawns(pts, func(zoneID int64) *zoneGeom {
		g, ok := geoms[zoneID]
		if !ok {
			g, _ = loadZoneGeom(ctx, pool, zoneID)
			geoms[zoneID] = g
		}
		return g
	})
}

func pointLayersLabel(pts []spawnPt) string {
	seen := map[string]bool{}
	var labels []string
	for _, p := range pts {
		if p.Layer != "" && !seen[p.Layer] {
			seen[p.Layer] = true
			labels = append(labels, p.Layer)
		}
	}
	sort.Strings(labels)
	return strings.Join(labels, ", ")
}

func layerSetLayerLabel(ls *layerSet) string {
	if ls == nil {
		return ""
	}
	seen := map[string]bool{}
	var labels []string
	for _, r := range ls.list {
		if r.Layer != "" && !seen[r.Layer] {
			seen[r.Layer] = true
			labels = append(labels, r.Layer)
		}
	}
	sort.Strings(labels)
	return strings.Join(labels, ", ")
}

func spawnWithheldNote(st spawnGroupStats) string {
	var parts []string
	if st.WithheldYards == 1 {
		// Singular count phrasing; keep the general rule clause naming the
		// plural category for existing S1 verify/unit substring contracts.
		parts = append(parts, "1 world-yard source point withheld from map projection (world-yard source points withheld from map projection are never plotted as zone-percent pins)")
	} else if st.WithheldYards > 1 {
		parts = append(parts, fmt.Sprintf("%d world-yard source points withheld from map projection", st.WithheldYards))
	}
	if st.WithheldSentinel > 0 {
		parts = append(parts, fmt.Sprintf("%d sentinel (-1,-1) or out-of-range source point%s excluded", st.WithheldSentinel, plural(st.WithheldSentinel)))
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, "; ") + "."
}

func buildMapView(zoneID int64, geom *zoneGeom, focus ViewMapFocus, layers []ViewMapLayer, rows []map[string]any, gaps []GapEntry, prov []string, alt string) *ViewPayload {
	zv := geom.Zone
	zv.ID = zoneID
	zv.Art = nil
	total := 0
	truncated := false
	for _, l := range layers {
		total += l.Total
		if l.Truncated {
			truncated = true
		}
	}
	if len(rows) > viewCapMap {
		rows = rows[:viewCapMap]
	}
	if alt == "" {
		alt = fmt.Sprintf("%s: %d pins in %s", focus.Label, total, zv.Name)
	}
	if len(alt) > 240 {
		alt = alt[:240]
	}
	v := &ViewPayload{
		Kind: "map", Mode: "locate", Alt: alt, TotalMatch: intPtr(total),
		Cap: viewCapMap, Truncated: truncated, Provenance: prov, Gaps: gaps,
		Rows: rows, Zone: &zv, Focus: &focus, Projection: "uimap-percent",
		Layers: layers,
	}
	normalizeView(v)
	return v
}

func buildLocateNPCView(ctx context.Context, pool *pgxpool.Pool, npcID int64, name string) *Response {
	return buildLocateNPCViewDeps(ctx, npcID, name, pgMapLocateDeps(pool))
}

func buildLocateNPCViewDeps(ctx context.Context, npcID int64, name string, deps mapLocateDeps) *Response {
	if name == "" {
		name = fmt.Sprintf("NPC %d", npcID)
	}
	pts, ls, ok := deps.spawnPoints(ctx, "npc", npcID)
	if ls == nil {
		ls = newLayerSet()
	}
	geoms := map[int64]*zoneGeom{}
	groups, stats := groupZonePercentSpawns(pts, func(zoneID int64) *zoneGeom {
		g, ok := geoms[zoneID]
		if !ok {
			g = deps.zoneGeom(ctx, zoneID)
			geoms[zoneID] = g
		}
		return g
	})
	withheldNote := spawnWithheldNote(stats)
	if !ok || len(groups) == 0 {
		resp := &Response{
			Status: "not_found", Intent: "map_locate", Reason: "map_zone_not_found",
			Entity:     &Entity{Kind: "npc", ID: npcID, Name: name, Href: fmt.Sprintf("/npcs/%d", npcID)},
			Provenance: ls.provenance(), Layers: ls.refs(),
		}
		if withheldNote != "" {
			resp.Fields = map[string]any{
				"withheld_note": withheldNote,
				"source_layers": layerSetLayerLabel(ls),
				"source_points": rawWithheldPointsSummary(pts),
			}
		}
		return resp
	}
	grp := groups[0]
	spawnZone := grp.Points[0].Zone
	geom := geoms[spawnZone]
	if geom == nil {
		geom = deps.zoneGeom(ctx, spawnZone)
	}
	layer, rows := buildNPCPinLayer(name, npcID, grp.Points)
	prov := ls.provenance()
	alt := fmt.Sprintf("%s: %d pin%s in %s (UiMap %d).", name, layer.Total, plural(layer.Total), geom.Zone.Name, grp.UIMap)
	focus := ViewMapFocus{Entity: ViewEntityRef{Kind: "npc", ID: npcID}, Label: name}
	view := buildMapView(spawnZone, geom, focus, []ViewMapLayer{layer}, rows, []GapEntry{}, prov, alt)
	view.Note = withheldNote
	return &Response{
		Status: "answered", Intent: "map_locate",
		Entity: &Entity{Kind: "npc", ID: npcID, Name: name, Href: fmt.Sprintf("/npcs/%d", npcID)},
		View:   view, Provenance: prov, Layers: ls.refs(),
	}
}

func buildNPCPinLayer(name string, npcID int64, points []spawnPt) (ViewMapLayer, []map[string]any) {
	layer := ViewMapLayer{
		ID: "pins", Kind: "pins", Label: name,
		Entity: ViewEntityRef{Kind: "npc", ID: npcID}, Roles: []string{"npc"},
		Precision: "approx", Provenance: pointLayersLabel(points),
		Points: []ViewMapPoint{},
	}
	rows := make([]map[string]any, 0, len(points))
	for i, pt := range points {
		if i >= viewCapMap {
			layer.Truncated = true
			break
		}
		layer.Points = append(layer.Points, ViewMapPoint{X: pt.X, Y: pt.Y, Precision: "approx", Source: pt.Layer})
		rows = append(rows, map[string]any{
			"label": name, "kind": "npc", "id": npcID, "role": "npc",
			"roles": []string{"npc"}, "zone": pt.Zone, "x": pt.X, "y": pt.Y,
			"precision": "approx", "source": pt.Layer,
		})
	}
	layer.Shown = len(layer.Points)
	layer.Total = len(points)
	return layer, rows
}

func rawWithheldPointsSummary(pts []spawnPoint) string {
	var parts []string
	limit := len(pts)
	if limit > 5 {
		limit = 5
	}
	for i := 0; i < limit; i++ {
		p := pts[i]
		if p.Layer != "world:questie" {
			parts = append(parts, fmt.Sprintf("%s: map %d (%.2f, %.2f) world yards", p.Layer, p.Map, p.X, p.Y))
		} else {
			parts = append(parts, fmt.Sprintf("%s: map %d (%.2f, %.2f) unplottable", p.Layer, p.Map, p.X, p.Y))
		}
	}
	return strings.Join(parts, "; ")
}

type flightPin struct {
	NodeID int64
	Name   string
	X, Y   float64
}

// flightSuffixAreaIDs resolves a TaxiNodes name suffix ("Redridge") to the
// client AreaTable candidate ids, mirroring the Python _flight_area_ids rule.
func flightSuffixAreaIDs(areas []areaZone, suffix string, continent int64) []int64 {
	key := areaKey(suffix)
	if key == "" {
		return nil
	}
	var exact []areaZone
	for _, a := range areas {
		if areaKey(a.Name) == key {
			exact = append(exact, a)
		}
	}
	cands := exact
	if len(cands) == 0 {
		var prefix []areaZone
		for _, a := range areas {
			if strings.HasPrefix(areaKey(a.Name), key+" ") {
				prefix = append(prefix, a)
			}
		}
		if len(prefix) == 0 {
			return nil
		}
		shortest := len(areaKey(prefix[0].Name))
		for _, a := range prefix[1:] {
			if l := len(areaKey(a.Name)); l < shortest {
				shortest = l
			}
		}
		for _, a := range prefix {
			if len(areaKey(a.Name)) == shortest {
				cands = append(cands, a)
			}
		}
	}
	if len(cands) > 1 {
		var sameCont []areaZone
		for _, a := range cands {
			if a.Continent == continent {
				sameCont = append(sameCont, a)
			}
		}
		if len(sameCont) > 0 {
			cands = sameCont
		}
	}
	ids := make([]int64, 0, len(cands))
	for _, a := range cands {
		ids = append(ids, a.ID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func flightPinsForZone(ctx context.Context, pool *pgxpool.Pool, zoneID int64, geom *zoneGeom) ([]flightPin, *layerSet) {
	ls := newLayerSet()
	if geom == nil || !geom.HasRegion {
		return nil, ls
	}
	nodes, _, _, ok, err := pgTaxiGraph(ctx, pool)
	if err != nil || !ok {
		return nil, ls
	}
	areas := loadAreaPool(ctx, pool)
	byID := make(map[int64]areaZone, len(areas))
	for _, a := range areas {
		byID[a.ID] = a
	}
	zoneChain := zoneRegionChain(areas, zoneID)
	ids := make([]int64, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var pins []flightPin
	for _, id := range ids {
		n := nodes[id]
		if i := strings.Index(n.Name, ","); i < 0 {
			continue
		}
		parts := strings.SplitN(n.Name, ",", 2)
		suffix := strings.TrimSpace(parts[1])
		areaIDs := flightSuffixAreaIDs(areas, suffix, n.Continent)
		if len(areaIDs) == 0 {
			continue
		}
		hit := false
		for _, aid := range areaIDs {
			chain := zoneRegionChain(areas, aid)
			for z := range chain {
				if zoneChain[z] {
					hit = true
					break
				}
			}
			if hit {
				break
			}
		}
		if !hit {
			continue
		}
		xp, yp := worldToUIMapPct(geom.R0, geom.R1, geom.R3, geom.R4, n.X, n.Y)
		if xp < 0 || xp > 100 || yp < 0 || yp > 100 {
			continue
		}
		pins = append(pins, flightPin{NodeID: id, Name: n.Name, X: round2(xp), Y: round2(yp)})
		ls.add("client", "1.60.1.71619", "")
	}
	return pins, ls
}

func flightZoneByName(ctx context.Context, pool *pgxpool.Pool, nodeName string) (int64, bool) {
	if i := strings.Index(nodeName, ","); i < 0 {
		return 0, false
	}
	suffix := strings.TrimSpace(nodeName[strings.Index(nodeName, ",")+1:])
	areas := loadAreaPool(ctx, pool)
	ids := flightSuffixAreaIDs(areas, suffix, -1)
	if len(ids) == 0 {
		return 0, false
	}
	return ids[0], true
}

func buildLocateZoneView(ctx context.Context, pool *pgxpool.Pool, zoneID int64) *Response {
	geom, _ := loadZoneGeom(ctx, pool, zoneID)
	zName := geom.Zone.Name
	if zName == "" {
		zName = fmt.Sprintf("zone %d", zoneID)
	}
	pins, fl := flightPinsForZone(ctx, pool, zoneID, geom)
	layer := ViewMapLayer{
		ID: "flight", Kind: "flight", Label: "Flight masters",
		Entity: ViewEntityRef{Kind: "zone", ID: zoneID}, Roles: []string{"flight"},
		Precision: "client", Provenance: "client TaxiNodes",
	}
	rows := make([]map[string]any, 0, len(pins))
	for i, p := range pins {
		if i >= viewCapMap {
			layer.Truncated = true
			break
		}
		layer.Points = append(layer.Points, ViewMapPoint{X: p.X, Y: p.Y, Precision: "client", Source: "client TaxiNodes"})
		rows = append(rows, map[string]any{
			"label": p.Name, "kind": "taxi_node", "id": p.NodeID, "role": "flight",
			"roles": []string{"flight"}, "zone": zoneID, "x": p.X, "y": p.Y,
			"precision": "client", "source": "client TaxiNodes",
		})
	}
	layer.Shown = len(layer.Points)
	layer.Total = len(pins)
	status := "answered"
	gaps := []GapEntry{}
	if len(pins) == 0 {
		status = "partial"
		gaps = append(gaps, GapEntry{Code: "map_no_flight_master", Count: intPtr(1)})
	}
	prov := []string{"client TaxiNodes (name-suffix -> AreaTable)"}
	alt := fmt.Sprintf("Flight master in %s", zName)
	focus := ViewMapFocus{Entity: ViewEntityRef{Kind: "zone", ID: zoneID}, Label: zName}
	view := buildMapView(zoneID, geom, focus, []ViewMapLayer{layer}, rows, gaps, prov, alt)
	_ = fl
	return &Response{
		Status: status, Intent: "map_locate",
		Entity: &Entity{Kind: "zone", ID: zoneID, Name: zName, Href: fmt.Sprintf("/zones/%d", zoneID)},
		View:   view, Provenance: prov,
	}
}

type locateGroup struct {
	Kind  string
	ID    int64
	Name  string
	Roles []string
}

func addLocateEntity(list []locateGroup, idx map[string]int, ref locateRef, role string) ([]locateGroup, map[string]int) {
	kind := ref.Kind
	if kind != "object" {
		kind = "npc"
	}
	if ref.Kind == "item" {
		kind = "item"
	}
	key := fmt.Sprintf("%s:%d", kind, ref.ID)
	if i, ok := idx[key]; ok {
		for _, r := range list[i].Roles {
			if r == role {
				return list, idx
			}
		}
		list[i].Roles = append(list[i].Roles, role)
		return list, idx
	}
	idx[key] = len(list)
	list = append(list, locateGroup{Kind: kind, ID: ref.ID, Roles: []string{role}})
	return list, idx
}

func buildLocateQuestView(ctx context.Context, pool *pgxpool.Pool, qid int64, scope string) *Response {
	info, ok := pgQuestLocate(ctx, pool, qid)
	if !ok || !info.WorldExport {
		if !ok {
			return &Response{Status: "not_found", Intent: "map_locate", Reason: "quest_not_found"}
		}
	}
	title := info.Title
	if title == "" {
		title = fmt.Sprintf("Quest %d", qid)
	}
	var questGeom *zoneGeom
	questZone := int64(0)
	if info.Zone != nil && *info.Zone > 0 {
		questZone = *info.Zone
		questGeom, _ = loadZoneGeom(ctx, pool, questZone)
	}
	// Entities in declared order: givers, finishers, objective targets (full).
	var groups []locateGroup
	idx := map[string]int{}
	if scope == "full" || scope == "giver" {
		for _, r := range info.Givers {
			groups, idx = addLocateEntity(groups, idx, r, "giver")
		}
	}
	if scope == "full" || scope == "finisher" {
		for _, r := range info.Finishers {
			groups, idx = addLocateEntity(groups, idx, r, "finisher")
		}
	}
	if scope == "full" {
		for _, r := range info.Targets {
			groups, idx = addLocateEntity(groups, idx, r, "target")
		}
	}
	// Resolve spawn points per group.
	geoms := map[int64]*zoneGeom{}
	if questZone != 0 && questGeom != nil {
		geoms[questZone] = questGeom
	}
	npcNames := map[int64]string{}
	groupIDs := make([]int64, 0, len(groups))
	for _, g := range groups {
		groupIDs = append(groupIDs, g.ID)
	}
	if names, err := pgWorldNPCNamesByIDs(ctx, pool, groupIDs); err == nil {
		for _, n := range names {
			npcNames[n.ID] = n.Name
		}
	}
	type resolvedGroup struct {
		g      locateGroup
		name   string
		groups []spawnGroup
		ls     *layerSet
	}
	resolved := make([]resolvedGroup, 0, len(groups))
	allGroups := map[int64]bool{}
	var totalStats spawnGroupStats
	for _, g := range groups {
		rg := resolvedGroup{g: g, name: npcNames[g.ID]}
		if g.Kind == "npc" || g.Kind == "object" {
			pts, ls, _ := pgSpawnPoints(ctx, pool, g.Kind, g.ID)
			rg.ls = ls
			var st spawnGroupStats
			rg.groups, st = groupSpawnsWithStats(ctx, pool, pts, geoms)
			totalStats.WithheldYards += st.WithheldYards
			totalStats.WithheldSentinel += st.WithheldSentinel
			for _, sg := range rg.groups {
				allGroups[sg.UIMap] = true
			}
		}
		resolved = append(resolved, rg)
	}
	// Primary UiMap: quest zone's map when it has pins, else first entity map.
	uimap := int64(0)
	if questGeom != nil && questGeom.Zone.UIMapID != nil && allGroups[*questGeom.Zone.UIMapID] {
		uimap = *questGeom.Zone.UIMapID
	}
	if uimap == 0 {
		var ids []int64
		for id := range allGroups {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		if len(ids) > 0 {
			uimap = ids[0]
		}
	}
	if uimap == 0 {
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "map_zone_not_found"}
	}
	viewZone := int64(0)
	var geom *zoneGeom
	if questGeom != nil && questGeom.Zone.UIMapID != nil && *questGeom.Zone.UIMapID == uimap {
		viewZone = questZone
		geom = questGeom
	} else {
		for _, rg := range resolved {
			for _, sg := range rg.groups {
				if sg.UIMap == uimap && len(sg.Points) > 0 {
					viewZone = sg.Points[0].Zone
					geom = geoms[viewZone]
					break
				}
			}
			if viewZone != 0 {
				break
			}
		}
	}
	if viewZone == 0 || geom == nil {
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "map_zone_not_found"}
	}

	roleLabels := map[string]string{"giver": "Quest giver", "finisher": "Quest finisher", "target": "Objective target"}
	layers := make([]ViewMapLayer, 0, len(resolved))
	rows := make([]map[string]any, 0)
	targetMissing, noSpawns := 0, 0
	for _, rg := range resolved {
		var points []spawnPt
		if rg.g.Kind == "npc" || rg.g.Kind == "object" {
			for _, sg := range rg.groups {
				if sg.UIMap == uimap {
					points = sg.Points
					break
				}
			}
		}
		role := rg.g.Roles[0]
		label := roleLabels[role]
		if label == "" {
			label = role
		}
		if len(rg.g.Roles) > 1 {
			label = fmt.Sprintf("%s (%s)", label, strings.Join(rg.g.Roles, ", "))
		}
		lid := fmt.Sprintf("%s-%d", role, rg.g.ID)
		if len(rg.g.Roles) > 1 {
			lid = fmt.Sprintf("%s-%d", rg.g.Kind, rg.g.ID)
		}
		layerProv := pointLayersLabel(points)
		if layerProv == "" {
			layerProv = layerSetLayerLabel(rg.ls)
		}
		layer := ViewMapLayer{
			ID: lid, Kind: "pins", Label: label,
			Entity: ViewEntityRef{Kind: rg.g.Kind, ID: rg.g.ID}, Roles: rg.g.Roles,
			Precision: "approx", Provenance: layerProv,
			Points: []ViewMapPoint{},
		}
		name := rg.name
		if name == "" {
			name = fmt.Sprintf("%s %d", rg.g.Kind, rg.g.ID)
		}
		for i, pt := range points {
			if i >= viewCapMap {
				layer.Truncated = true
				break
			}
			layer.Points = append(layer.Points, ViewMapPoint{X: pt.X, Y: pt.Y, Precision: "approx", Source: pt.Layer})
			rows = append(rows, map[string]any{
				"label": name, "kind": rg.g.Kind, "id": rg.g.ID, "role": role,
				"roles": append([]string{}, rg.g.Roles...), "zone": pt.Zone,
				"x": pt.X, "y": pt.Y, "precision": "approx", "source": pt.Layer,
			})
		}
		layer.Shown = len(layer.Points)
		layer.Total = len(points)
		layers = append(layers, layer)
		if len(points) == 0 {
			if len(rg.g.Roles) == 1 && rg.g.Roles[0] == "target" {
				targetMissing++
			} else {
				noSpawns++
			}
		}
	}
	gaps := []GapEntry{}
	if scope == "full" && !info.HasObj {
		gaps = append(gaps, GapEntry{Code: "quest_objectives_missing", Count: intPtr(1)})
	}
	if targetMissing > 0 {
		gaps = append(gaps, GapEntry{Code: "target_npc_missing", Count: intPtr(targetMissing)})
	}
	if noSpawns > 0 {
		gaps = append(gaps, GapEntry{Code: "map_no_spawn_points", Count: intPtr(noSpawns)})
	}
	prov := info.Layers.provenance()
	alt := fmt.Sprintf("Quest %s (#%d): %s", title, qid, "objective pins")
	focus := ViewMapFocus{Entity: ViewEntityRef{Kind: "quest", ID: qid}, Label: title}
	view := buildMapView(viewZone, geom, focus, layers, rows, gaps, prov, alt)
	view.Note = spawnWithheldNote(totalStats)
	status := "answered"
	total := 0
	if view.TotalMatch != nil {
		total = *view.TotalMatch
	}
	if total == 0 {
		status = "partial"
	}
	return &Response{
		Status: status, Intent: "map_locate",
		Entity: &Entity{Kind: "quest", ID: qid, Name: title, Href: fmt.Sprintf("/quests/%d", qid)},
		View:   view, Provenance: prov, Layers: info.Layers.refs(),
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// ------------------------------------------------------------------- chain

var (
	chainAfterRe  = regexpMustCompile(`(?i)^what(?:'s|\s+is)?\s+(?:next|after|comes\s+after)\s+(.+?)\s*[?.!]*$`)
	chainBeforeRe = regexpMustCompile(`(?i)^what\s+(?:comes\s+)?before\s+(.+?)\s*[?.!]*$`)
	chainLeadsRe  = regexpMustCompile(`(?i)^what\s+chain\s+leads\s+to\s+(.+?)\s*[?.!]*$`)
	chainQuestRe  = regexpMustCompile(`(?i)^(.+?)\s+quest\s+chain\s*[?.!]*$`)
)

type chainEdge struct {
	From, To int64
	Relation string
	Style    string
}

var chainRelPriority = map[string]int{"next_in_chain": 0, "pre_quest_single": 1, "breadcrumb": 2, "breadcrumb_for": 3}
var chainRelStyle = map[string]string{"next_in_chain": "solid", "pre_quest_single": "solid", "breadcrumb": "dashed", "breadcrumb_for": "dashed"}

func queryQuestChain(ctx context.Context, pool *pgxpool.Pool, text string) (*Response, error) {
	trimmed := strings.TrimSpace(text)
	direction := ""
	fragment := ""
	switch {
	case chainAfterRe.MatchString(trimmed):
		direction, fragment = "after", chainAfterRe.FindStringSubmatch(trimmed)[1]
	case chainBeforeRe.MatchString(trimmed):
		direction, fragment = "before", chainBeforeRe.FindStringSubmatch(trimmed)[1]
	case chainLeadsRe.MatchString(trimmed):
		direction, fragment = "leads", chainLeadsRe.FindStringSubmatch(trimmed)[1]
	case chainQuestRe.MatchString(trimmed):
		direction, fragment = "leads", chainQuestRe.FindStringSubmatch(trimmed)[1]
	default:
		return nil, nil
	}
	fragment = strings.TrimSpace(strings.Trim(fragment, " ?.!\"'"))

	focus, outcome := resolveChainFocus(ctx, pool, fragment)
	switch outcome {
	case "ambiguous":
		cands := make([]mapCandidate, 0, len(focus.cands))
		for _, c := range focus.cands {
			cands = append(cands, mapCandidate{Kind: c.Kind, ID: c.ID, Name: c.Name})
		}
		return candidatesResponse("chain", "chain_ambiguous", cands), nil
	case "not_found":
		return &Response{Status: "not_found", Intent: "chain", Reason: "quest_not_found"}, nil
	}

	// Fetch titles only for quest ids that appear in the relation graph
	// (plus the focus), instead of bulk-loading every quest title:
	// buildChainView filters edges by membership in this map.
	relRows, _, _, _ := pgQuestRelations(ctx, pool)
	relIDSet := map[int64]bool{focus.id: true}
	for _, r := range relRows {
		relIDSet[r.From] = true
		relIDSet[r.To] = true
	}
	relIDs := make([]int64, 0, len(relIDSet))
	for id := range relIDSet {
		relIDs = append(relIDs, id)
	}
	titles, _ := pgQuestTitlesByIDs(ctx, pool, relIDs)
	quests := map[int64]questTitleRow{}
	for _, q := range titles {
		if q.WorldExport {
			quests[q.ID] = q
		}
	}
	focusTitle := quests[focus.id].Title
	if focusTitle == "" {
		focusTitle = fmt.Sprintf("quest %d", focus.id)
	}
	view, layers := buildChainView(ctx, pool, focus.id, focusTitle, direction, focus.series, quests)
	return &Response{
		Status:     "answered",
		Intent:     "chain",
		Entity:     &Entity{Kind: "quest", ID: focus.id, Name: focusTitle, Href: fmt.Sprintf("/quests/%d", focus.id)},
		View:       view,
		Provenance: layers.provenance(),
		Layers:     layers.refs(),
	}, nil
}

type chainFocus struct {
	id     int64
	cands  []mapCandidate
	series bool
}

func resolveChainFocus(ctx context.Context, pool *pgxpool.Pool, fragment string) (chainFocus, string) {
	if id, ok := parseQuestID(fragment); ok {
		if worldQuestExists(ctx, pool, id) {
			return chainFocus{id: id}, "ok"
		}
		return chainFocus{}, "not_found"
	}
	key := areaKey(fragment)
	if key == "" {
		return chainFocus{}, "not_found"
	}
	cleaned := regexpMustCompile(`(?i)^quest\s+`).ReplaceAllString(strings.TrimSpace(fragment), "")
	key = areaKey(cleaned)
	type qhit struct {
		id    int64
		title string
	}
	var qhits []qhit
	if titles, err := pgQuestTitlesMatching(ctx, pool, key); err == nil {
		for _, q := range titles {
			if q.WorldExport {
				qhits = append(qhits, qhit{id: q.ID, title: q.Title})
			}
		}
	}
	var exactQ []qhit
	var subQ []qhit
	for _, q := range qhits {
		switch {
		case areaKey(q.title) == key:
			exactQ = append(exactQ, q)
		case strings.Contains(areaKey(q.title), key):
			subQ = append(subQ, q)
		}
	}
	// Item hits from the client layer (ItemSparse.Display_lang).
	var itemHits []mapCandidate
	var exactItems []mapCandidate
	if items, err := pgClientItemNamesMatching(ctx, pool, key); err == nil {
		for _, it := range items {
			if areaKey(it.Name) == key || strings.Contains(areaKey(it.Name), key) {
				cand := mapCandidate{Kind: "item", ID: it.ID, Name: it.Name}
				itemHits = append(itemHits, cand)
				if areaKey(it.Name) == key {
					exactItems = append(exactItems, cand)
				}
			}
		}
	}
	if len(exactItems) > 0 && len(exactQ) > 0 {
		sort.Slice(exactQ, func(i, j int) bool { return exactQ[i].id < exactQ[j].id })
		cands := []mapCandidate{{Kind: "quest", ID: exactQ[0].id, Name: exactQ[0].title}}
		cands = append(cands, exactItems...)
		return chainFocus{cands: cands}, "ambiguous"
	}
	if len(exactQ) > 0 {
		sort.Slice(exactQ, func(i, j int) bool { return exactQ[i].id < exactQ[j].id })
		return chainFocus{id: exactQ[0].id, series: len(exactQ) > 1}, "ok"
	}
	if len(subQ) > 0 && len(itemHits) > 0 {
		sort.Slice(subQ, func(i, j int) bool { return subQ[i].id < subQ[j].id })
		cands := []mapCandidate{{Kind: "quest", ID: subQ[0].id, Name: subQ[0].title}}
		cands = append(cands, itemHits[0])
		return chainFocus{cands: cands}, "ambiguous"
	}
	if len(subQ) > 0 {
		sort.Slice(subQ, func(i, j int) bool { return subQ[i].id < subQ[j].id })
		titlesSeen := map[string]bool{}
		for _, q := range subQ {
			titlesSeen[areaKey(q.title)] = true
		}
		if len(subQ) == 1 || len(titlesSeen) == 1 {
			return chainFocus{id: subQ[0].id, series: len(titlesSeen) == 1 && len(subQ) > 1}, "ok"
		}
		cands := make([]mapCandidate, 0, len(subQ))
		for _, q := range subQ {
			cands = append(cands, mapCandidate{Kind: "quest", ID: q.id, Name: q.title})
		}
		return chainFocus{cands: cands}, "ambiguous"
	}
	if len(itemHits) > 0 {
		return chainFocus{cands: itemHits}, "ambiguous"
	}
	return chainFocus{}, "not_found"
}

func buildChainView(ctx context.Context, pool *pgxpool.Pool, focusID int64, focusTitle, direction string, series bool, quests map[int64]questTitleRow) (*ViewPayload, *layerSet) {
	layers := newLayerSet()
	relRows, relLayers, ok, err := pgQuestRelations(ctx, pool)
	if err != nil || !ok {
		return &ViewPayload{Kind: "chain", Alt: "Quest chain unavailable", FocusQuest: &ViewChainQuest{ID: focusID, Title: focusTitle}, Nodes: []ViewChainNode{}, Edges: []ViewChainEdge{}, Gaps: []GapEntry{{Code: "chain_layer_unavailable", Count: intPtr(1)}}}, layers
	}
	layers.merge(relLayers)

	// Dedupe mirrored pairs by unordered quest pair; corroborated orientation
	// wins, ties break toward next_in_chain forward (the declared edge policy).
	type pairKey struct{ a, b int64 }
	type orientKey struct{ from, to int64 }
	pairs := map[pairKey]map[orientKey]map[string]bool{}
	for _, r := range relRows {
		from, to := r.From, r.To
		if from == 0 || to == 0 || from == to {
			continue
		}
		if _, ok := quests[from]; !ok {
			continue
		}
		if _, ok := quests[to]; !ok {
			continue
		}
		var of, ot int64
		switch r.Relation {
		case "next_in_chain", "breadcrumb":
			of, ot = from, to
		case "pre_quest_single", "breadcrumb_for":
			of, ot = to, from
		default:
			continue
		}
		if _, ok := chainRelPriority[r.Relation]; !ok {
			continue
		}
		k := pairKey{min64(from, to), max64(from, to)}
		if pairs[k] == nil {
			pairs[k] = map[orientKey]map[string]bool{}
		}
		okey := orientKey{of, ot}
		if pairs[k][okey] == nil {
			pairs[k][okey] = map[string]bool{}
		}
		pairs[k][okey][r.Relation] = true
	}
	var edges []chainEdge
	for _, byOrient := range pairs {
		var bestOrient orientKey
		var bestRels map[string]bool
		bestScoreN, bestScoreP := -1, 99
		first := true
		for o, rels := range byOrient {
			minP := 99
			for rel := range rels {
				if p := chainRelPriority[rel]; p < minP {
					minP = p
				}
			}
			better := false
			if first {
				better = true
			} else if len(rels) > bestScoreN {
				better = true
			} else if len(rels) == bestScoreN && minP < bestScoreP {
				better = true
			} else if len(rels) == bestScoreN && minP == bestScoreP && (o.from < bestOrient.from || (o.from == bestOrient.from && o.to < bestOrient.to)) {
				better = true
			}
			if better {
				first = false
				bestOrient = o
				bestRels = rels
				bestScoreN = len(rels)
				bestScoreP = minP
			}
		}
		rel := ""
		bestP := 99
		for r := range bestRels {
			if p := chainRelPriority[r]; p < bestP {
				bestP = p
				rel = r
			}
		}
		edges = append(edges, chainEdge{From: bestOrient.from, To: bestOrient.to, Relation: rel, Style: chainRelStyle[rel]})
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].From != edges[j].From {
			return edges[i].From < edges[j].From
		}
		if edges[i].To != edges[j].To {
			return edges[i].To < edges[j].To
		}
		return edges[i].Relation < edges[j].Relation
	})
	outgoing := map[int64][]chainEdge{}
	incoming := map[int64][]chainEdge{}
	for _, e := range edges {
		outgoing[e.From] = append(outgoing[e.From], e)
		incoming[e.To] = append(incoming[e.To], e)
	}

	nodeSet := map[int64]bool{focusID: true}
	var chosen []chainEdge
	specificGap := ""
	chosenKeys := map[string]bool{}
	addChosen := func(e chainEdge) {
		k := fmt.Sprintf("%d:%d:%s", e.From, e.To, e.Relation)
		if chosenKeys[k] {
			return
		}
		chosenKeys[k] = true
		chosen = append(chosen, e)
	}
	switch {
	case direction == "after":
		for _, e := range outgoing[focusID] {
			addChosen(e)
			nodeSet[e.To] = true
		}
		if len(outgoing[focusID]) == 0 {
			specificGap = "chain_no_successors"
		}
	case direction == "before":
		for _, e := range incoming[focusID] {
			addChosen(e)
			nodeSet[e.From] = true
		}
		if len(incoming[focusID]) == 0 {
			specificGap = "chain_no_prerequisites"
		}
	case series:
		frontier := []int64{focusID}
		for len(frontier) > 0 {
			var following []int64
			for _, node := range frontier {
				for _, e := range outgoing[node] {
					if e.Style != "solid" {
						continue
					}
					addChosen(e)
					if !nodeSet[e.To] {
						nodeSet[e.To] = true
						following = append(following, e.To)
					}
				}
			}
			frontier = following
		}
		if len(chosen) == 0 {
			specificGap = "chain_no_successors"
		}
	default: // leads
		frontier := []int64{focusID}
		for len(frontier) > 0 {
			var following []int64
			for _, node := range frontier {
				for _, e := range incoming[node] {
					if e.Style != "solid" {
						continue
					}
					addChosen(e)
					if !nodeSet[e.From] {
						nodeSet[e.From] = true
						following = append(following, e.From)
					}
				}
			}
			frontier = following
		}
		if len(chosen) == 0 {
			hasAny := len(outgoing[focusID]) > 0 || len(incoming[focusID]) > 0
			if hasAny {
				specificGap = "chain_no_prerequisites"
			} else {
				specificGap = "chain_no_relations"
			}
		}
	}
	var nodeIDs []int64
	for id := range nodeSet {
		nodeIDs = append(nodeIDs, id)
	}
	sort.Slice(nodeIDs, func(i, j int) bool { return nodeIDs[i] < nodeIDs[j] })

	col, rowOf, edgesOut, hasCycle := chainLayered(nodeIDs, chosen, edges)
	totalNodes := len(nodeIDs)
	type layeredNode struct {
		id, col, row int64
	}
	layered := make([]layeredNode, 0, len(nodeIDs))
	for _, id := range nodeIDs {
		layered = append(layered, layeredNode{id: id, col: int64(col[id]), row: int64(rowOf[id])})
	}
	sort.Slice(layered, func(i, j int) bool {
		if layered[i].col != layered[j].col {
			return layered[i].col < layered[j].col
		}
		if layered[i].row != layered[j].row {
			return layered[i].row < layered[j].row
		}
		return layered[i].id < layered[j].id
	})
	if len(layered) > viewCapChain {
		layered = layered[:viewCapChain]
	}
	shownSet := map[int64]bool{}
	for _, n := range layered {
		shownSet[n.id] = true
	}
	shownEdges := make([]chainEdge, 0, len(edgesOut))
	for _, e := range edgesOut {
		if shownSet[e.From] && shownSet[e.To] {
			shownEdges = append(shownEdges, e)
		}
	}
	truncated := totalNodes > len(layered)
	if len(shownEdges) > 400 {
		shownEdges = shownEdges[:400]
		truncated = true
	}
	questFields := func(qid int64) (string, *int64, *int64) {
		title := quests[qid].Title
		var level, zone *int64
		if rows, err := queryFieldRows(ctx, pool, "quest", strconv.FormatInt(qid, 10), "level", "zone"); err == nil {
			for _, r := range rows {
				if n, ok := jsonScalarInt(r.ValueJSON); ok {
					switch r.Property {
					case "level":
						level = int64Ptr(n)
					case "zone":
						zone = int64Ptr(n)
					}
				}
			}
		}
		return title, level, zone
	}
	fTitle, fLevel, fZone := questFields(focusID)
	if fTitle == "" {
		fTitle = focusTitle
	}
	focusQuest := &ViewChainQuest{ID: focusID, Title: fTitle, Level: fLevel, Zone: fZone}
	nodes := make([]ViewChainNode, 0, len(layered))
	for _, n := range layered {
		title, level, zone := questFields(n.id)
		nodes = append(nodes, ViewChainNode{ID: n.id, Title: title, Level: level, Zone: zone, Col: int(n.col), Row: int(n.row)})
	}
	edgesPayload := make([]ViewChainEdge, 0, len(shownEdges))
	for _, e := range shownEdges {
		edgesPayload = append(edgesPayload, ViewChainEdge{From: e.From, To: e.To, Relation: e.Relation, Style: e.Style})
	}
	rowsOut := make([]map[string]any, 0, len(layered))
	for _, n := range layered {
		title, level, zone := questFields(n.id)
		next := []int64{}
		prev := []int64{}
		relSet := map[string]bool{}
		for _, e := range shownEdges {
			if e.From == n.id {
				next = append(next, e.To)
				relSet[e.Relation] = true
			}
			if e.To == n.id {
				prev = append(prev, e.From)
				relSet[e.Relation] = true
			}
		}
		sort.Slice(next, func(i, j int) bool { return next[i] < next[j] })
		sort.Slice(prev, func(i, j int) bool { return prev[i] < prev[j] })
		rels := make([]string, 0, len(relSet))
		for r := range relSet {
			rels = append(rels, r)
		}
		sort.Strings(rels)
		var lv, zn any
		if level != nil {
			lv = *level
		}
		if zone != nil {
			zn = *zone
		}
		rowsOut = append(rowsOut, map[string]any{
			"id": n.id, "title": title, "level": lv, "zone": zn,
			"next": next, "prev": prev, "relations": rels,
		})
	}
	// Gaps: specific gap, cycle, then static_relation_layer_only.
	chosenSet := map[string]bool{}
	for _, e := range chosen {
		chosenSet[fmt.Sprintf("%d:%d:%s", e.From, e.To, e.Relation)] = true
	}
	brokenCount := 0
	for _, e := range edgesOut {
		if !chosenSet[fmt.Sprintf("%d:%d:%s", e.From, e.To, e.Relation)] {
			brokenCount++
		}
	}
	gaps := []GapEntry{}
	if specificGap != "" {
		gaps = append(gaps, GapEntry{Code: specificGap, Count: intPtr(1)})
	}
	if hasCycle && brokenCount > 0 {
		gaps = append(gaps, GapEntry{Code: "chain_cycle", Count: intPtr(brokenCount)})
	}
	gaps = append(gaps, GapEntry{Code: "static_relation_layer_only", Count: intPtr(1)})

	alt := fmt.Sprintf("Quest chain %s (#%d): %d quest(s), %d edge(s). Static world relations, not verified requirements.", fTitle, focusID, totalNodes, len(edgesOut))
	if len(alt) > 240 {
		alt = alt[:240]
	}
	view := &ViewPayload{
		Kind: "chain", Alt: alt, TotalMatch: intPtr(totalNodes), Cap: viewCapChain,
		Truncated: truncated, Provenance: layers.provenance(), Gaps: gaps,
		Rows: rowsOut, FocusQuest: focusQuest, Nodes: nodes, Edges: edgesPayload,
		HasCycle: hasCycle,
	}
	normalizeView(view)
	// Chain schema has no map layer/zone; keep neutral shared fields empty.
	view.Zone = nil
	view.ZoneCandidates = []ViewZone{}
	view.Filters = nil
	view.ByLevelBand = []ViewAreaBand{}
	view.Suggestions = []ViewAreaSuggestion{}
	return view, layers
}

// chainLayered computes longest-path layers (col/row), breaking a surviving
// cycle at its lexicographically smallest remaining edge as a dashed back-edge.
func chainLayered(nodeIDs []int64, chosen, allEdges []chainEdge) (map[int64]int, map[int64]int, []chainEdge, bool) {
	remaining := append([]chainEdge{}, chosen...)
	hasCycle := false
	var broken []chainEdge
	col := map[int64]int{}
	for _, n := range nodeIDs {
		col[n] = 0
	}
	for {
		indeg := map[int64]int{}
		outgoing := map[int64][]chainEdge{}
		inSet := map[int64]bool{}
		for _, n := range nodeIDs {
			inSet[n] = true
		}
		for _, e := range remaining {
			if inSet[e.From] && inSet[e.To] {
				indeg[e.To]++
				outgoing[e.From] = append(outgoing[e.From], e)
			}
		}
		var ready []int64
		for _, n := range nodeIDs {
			if indeg[n] == 0 {
				ready = append(ready, n)
			}
		}
		sort.Slice(ready, func(i, j int) bool { return ready[i] < ready[j] })
		if len(ready) == 0 && len(remaining) > 0 {
			sort.Slice(remaining, func(i, j int) bool {
				if remaining[i].From != remaining[j].From {
					return remaining[i].From < remaining[j].From
				}
				if remaining[i].To != remaining[j].To {
					return remaining[i].To < remaining[j].To
				}
				return remaining[i].Relation < remaining[j].Relation
			})
			back := remaining[0]
			back.Style = "dashed"
			broken = append(broken, back)
			remaining = remaining[1:]
			hasCycle = true
			continue
		}
		queue := append([]int64{}, ready...)
		for i := 0; i < len(queue); i++ {
			node := queue[i]
			outs := append([]chainEdge{}, outgoing[node]...)
			sort.Slice(outs, func(a, b int) bool {
				if outs[a].To != outs[b].To {
					return outs[a].To < outs[b].To
				}
				return outs[a].Relation < outs[b].Relation
			})
			for _, e := range outs {
				if col[node]+1 > col[e.To] {
					col[e.To] = col[node] + 1
				}
				indeg[e.To]--
				if indeg[e.To] == 0 {
					queue = append(queue, e.To)
				}
			}
		}
		break
	}
	byCol := map[int][]int64{}
	for _, n := range nodeIDs {
		byCol[col[n]] = append(byCol[col[n]], n)
	}
	rowOf := map[int64]int{}
	for _, layer := range byCol {
		sort.Slice(layer, func(i, j int) bool { return layer[i] < layer[j] })
		for i, n := range layer {
			rowOf[n] = i
		}
	}
	out := append(remaining, broken...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		if out[i].To != out[j].To {
			return out[i].To < out[j].To
		}
		return out[i].Relation < out[j].Relation
	})
	return col, rowOf, out, hasCycle
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// --------------------------------------------------------------- route_flight

func resolveTaxiPlace(nodes map[int64]taxiNode, frag string) (taxiNode, []taxiNode, bool) {
	frag = strings.TrimSpace(frag)
	key := strings.ToLower(strings.TrimSpace(frag))
	if key == "" {
		return taxiNode{}, nil, false
	}
	head := func(n taxiNode) string { return strings.ToLower(strings.SplitN(n.Name, ",", 2)[0]) }
	full := func(n taxiNode) string { return strings.ToLower(n.Name) }
	for _, pred := range []func(taxiNode) string{full, head} {
		var hits []taxiNode
		for _, n := range nodes {
			if pred(n) == key {
				hits = append(hits, n)
			}
		}
		sort.Slice(hits, func(i, j int) bool { return hits[i].ID < hits[j].ID })
		if len(hits) == 1 {
			return hits[0], nil, true
		}
		if len(hits) > 1 {
			return taxiNode{}, hits, false
		}
	}
	var sub []taxiNode
	for _, n := range nodes {
		if strings.Contains(head(n), key) || strings.Contains(full(n), key) {
			sub = append(sub, n)
		}
	}
	sort.Slice(sub, func(i, j int) bool { return sub[i].ID < sub[j].ID })
	if len(sub) == 1 {
		return sub[0], nil, true
	}
	return taxiNode{}, sub, false
}

func queryFlightRoute(ctx context.Context, pool *pgxpool.Pool, fromQ, toQ string) (*Response, error) {
	nodes, paths, layers, ok, err := pgTaxiGraph(ctx, pool)
	if err != nil {
		return nil, err
	}
	if !ok {
		return &Response{Status: "clarify", Intent: "route_flight", Reason: "route_layer_unavailable"}, nil
	}
	src, srcCands, srcOK := resolveTaxiPlace(nodes, fromQ)
	dst, dstCands, dstOK := resolveTaxiPlace(nodes, toQ)
	if !srcOK && len(srcCands) > 1 {
		cands := make([]mapCandidate, 0, len(srcCands))
		for _, c := range srcCands {
			cands = append(cands, mapCandidate{Kind: "taxi_node", ID: c.ID, Name: c.Name})
		}
		return candidatesResponse("route_flight", "route_place_ambiguous", cands), nil
	}
	if !dstOK && len(dstCands) > 1 {
		cands := make([]mapCandidate, 0, len(dstCands))
		for _, c := range dstCands {
			cands = append(cands, mapCandidate{Kind: "taxi_node", ID: c.ID, Name: c.Name})
		}
		return candidatesResponse("route_flight", "route_place_ambiguous", cands), nil
	}
	if !srcOK || !dstOK {
		return &Response{Status: "not_found", Intent: "route_flight", Reason: "route_place_not_found"}, nil
	}
	// Adjacency: paths with points, valid endpoints, no self-loops.
	adj := map[int64][]taxiPath{}
	for _, p := range paths {
		if !p.HasPoints || p.From == p.To {
			continue
		}
		if _, ok := nodes[p.From]; !ok {
			continue
		}
		if _, ok := nodes[p.To]; !ok {
			continue
		}
		adj[p.From] = append(adj[p.From], p)
	}
	// BFS fewest legs (max 4), ties by path id.
	type step struct {
		node int64
		path []taxiPath
	}
	const maxLegs = 4
	queue := []step{{node: src.ID}}
	visited := map[int64]bool{src.ID: true}
	var found []taxiPath
	if src.ID == dst.ID {
		found = []taxiPath{}
	}
	for len(queue) > 0 && found == nil {
		cur := queue[0]
		queue = queue[1:]
		if len(cur.path) >= maxLegs {
			continue
		}
		outs := append([]taxiPath(nil), adj[cur.node]...)
		sort.Slice(outs, func(i, j int) bool { return outs[i].ID < outs[j].ID })
		for _, p := range outs {
			if visited[p.To] {
				continue
			}
			visited[p.To] = true
			next := step{node: p.To, path: append(append([]taxiPath{}, cur.path...), p)}
			if p.To == dst.ID {
				found = next.path
				queue = nil
				break
			}
			queue = append(queue, next)
		}
	}
	if found == nil {
		return &Response{Status: "not_found", Intent: "route_flight", Reason: "route_no_path"}, nil
	}
	// All endpoints must share one continent with a continent UiMap frame.
	cont := src.Continent
	for _, p := range found {
		if nodes[p.From].Continent != cont || nodes[p.To].Continent != cont {
			return &Response{Status: "not_found", Intent: "route_flight", Reason: "route_cross_map"}, nil
		}
	}
	if dst.Continent != cont {
		return &Response{Status: "not_found", Intent: "route_flight", Reason: "route_cross_map"}, nil
	}
	contGeom, _ := loadContinentGeom(ctx, pool, cont)
	if contGeom == nil || !contGeom.HasContinent {
		return &Response{Status: "not_found", Intent: "route_flight", Reason: "route_cross_map"}, nil
	}
	cR0, cR1, cR3, cR4 := contGeom.CR0, contGeom.CR1, contGeom.CR3, contGeom.CR4
	build := "1.60.1.71619"
	legs := make([]ViewRouteLeg, 0, len(found))
	rows := make([]map[string]any, 0, len(found))
	for i, p := range found {
		pts := append([]taxiPathPoint(nil), p.Points...)
		sort.SliceStable(pts, func(a, b int) bool { return pts[a].NodeIndex < pts[b].NodeIndex })
		projected := make([][]float64, 0, len(pts))
		length := 0.0
		var prev *taxiPathPoint
		for j := range pts {
			pt := pts[j]
			xp, yp := worldToUIMapPct(cR0, cR1, cR3, cR4, pt.X, pt.Y)
			projected = append(projected, []float64{round2(xp), round2(yp)})
			if prev != nil {
				dx := pt.X - prev.X
				dy := pt.Y - prev.Y
				dz := pt.Z - prev.Z
				length += sqrt(dx*dx + dy*dy + dz*dz)
			}
			prev = &pts[j]
		}
		cost := p.Cost
		leg := ViewRouteLeg{
			PathID: p.ID, FromNode: p.From, ToNode: p.To, Cost: &cost,
			NodeCount: len(projected), LengthYards3D: round1(length), Points: projected,
		}
		legs = append(legs, leg)
		rows = append(rows, map[string]any{
			"leg": i + 1, "from": nodes[p.From].Name, "to": nodes[p.To].Name,
			"path_id": p.ID, "cost": cost, "node_count": len(projected), "length_yards_3d": round1(length),
		})
	}
	projectNode := func(n taxiNode) ViewRouteEndpoint {
		xp, yp := worldToUIMapPct(cR0, cR1, cR3, cR4, n.X, n.Y)
		return ViewRouteEndpoint{TaxiNode: n.ID, Name: n.Name, X: round2(xp), Y: round2(yp)}
	}
	view := &ViewPayload{
		Kind: "route", Mode: "flight", Alt: fmt.Sprintf("Flight route from %s to %s: %d leg(s).", src.Name, dst.Name, len(legs)),
		TotalMatch: intPtr(len(legs)), Cap: viewCapRoute, Truncated: false,
		Provenance: []string{fmt.Sprintf("client TaxiNodes/TaxiPath/TaxiPathNode %s · client precision", build)},
		Gaps:       []GapEntry{{Code: "flight_time_unavailable", Count: intPtr(1)}, {Code: "cost_is_currency", Count: intPtr(1)}},
		Rows:       rows,
		UIMap:      &ViewUiMap{ID: contGeom.ContinentUIMap, Name: contGeom.ContinentName, Art: artBlock(contGeom.ContinentUIMap, build)},
		From:       &[]ViewRouteEndpoint{projectNode(src)}[0],
		To:         &[]ViewRouteEndpoint{projectNode(dst)}[0],
		Legs:       legs,
	}
	if len(view.Alt) > 240 {
		view.Alt = view.Alt[:240]
	}
	normalizeView(view)
	view.Zone = nil
	view.ZoneCandidates = []ViewZone{}
	view.Filters = nil
	view.ByLevelBand = []ViewAreaBand{}
	view.Suggestions = []ViewAreaSuggestion{}
	return &Response{Status: "answered", Intent: "route_flight", View: view,
		Provenance: layers.provenance(), Layers: layers.refs()}, nil
}

func sqrt(v float64) float64 {
	if v <= 0 {
		return 0
	}
	return math.Sqrt(v)
}

func round1(v float64) float64 { return float64(int(v*10+0.5)) / 10 }

// loadContinentGeom finds the continent UiMap frame emitted on top-level zone
// statements (continent_uimap_id/continent_region_*).
func loadContinentGeom(ctx context.Context, pool *pgxpool.Pool, continent int64) (*zoneGeom, *layerSet) {
	areas := loadAreaPool(ctx, pool)
	sort.Slice(areas, func(i, j int) bool { return areas[i].ID < areas[j].ID })
	for _, a := range areas {
		if a.Continent != continent || a.Parent != 0 {
			continue
		}
		g, ls := loadZoneGeom(ctx, pool, a.ID)
		if g != nil && g.HasContinent {
			return g, ls
		}
	}
	return nil, newLayerSet()
}

// -------------------------------------------------------------------- rare

func queryRareNPCs(ctx context.Context, pool *pgxpool.Pool, zoneQuery string) (*Response, error) {
	text := strings.TrimSpace(zoneQuery)
	view := &ViewPayload{
		Kind: "rare", Cap: viewCapRare, ZoneCandidates: []ViewZone{},
		Provenance: []string{}, Gaps: []GapEntry{}, Rows: []map[string]any{},
		ByLevelBand: []ViewAreaBand{}, Suggestions: []ViewAreaSuggestion{},
	}
	src := text
	view.SourceFragment = &src
	filters := &ViewAreaFilters{}
	view.Filters = filters
	finish := func(status, reason string) *Response {
		normalizeView(view)
		if view.Alt == "" {
			zoneName := "this zone"
			if view.Zone != nil && view.Zone.Name != "" {
				zoneName = view.Zone.Name
			} else if src != "" {
				zoneName = src
			}
			total := 0
			if view.Listed != nil {
				total = *view.Listed
			}
			view.Alt = fmt.Sprintf("%d listed rare NPCs in %s", total, zoneName)
			if len(view.Alt) > 240 {
				view.Alt = view.Alt[:240]
			}
		}
		return &Response{Status: status, Intent: "npc.rare", Reason: reason, View: view}
	}
	// Optional level band: "rare mobs in Z at level N".
	level := 0
	if m := regexpMustCompile(`(?i)\bat\s+level\s+(\d+)\s*$`).FindStringSubmatch(text); m != nil {
		level, _ = strconv.Atoi(m[1])
		text = strings.TrimSpace(regexpMustCompile(`(?i)\s+at\s+level\s+\d+\s*$`).ReplaceAllString(text, ""))
	}
	if level > 0 && (level < 1 || level > 60) {
		return finish("clarify", "area_level_out_of_range"), nil
	}
	if strings.TrimSpace(text) == "" {
		view.Gaps = []GapEntry{{Code: "rare_zone_required", Count: nil}}
		return finish("clarify", "rare_zone_required"), nil
	}
	zid, cands := resolveRareZone(ctx, pool, text)
	if zid == 0 && len(cands) > 1 {
		for _, c := range cands {
			view.ZoneCandidates = append(view.ZoneCandidates, ViewZone{ID: c.ID, Name: c.Name})
		}
		return finish("ambiguous", "area_zone_ambiguous"), nil
	}
	if zid == 0 {
		zero := 0
		view.TotalMatch = &zero
		return finish("not_found", "area_zone_not_found"), nil
	}
	filters.ZoneID = int64Ptr(zid)
	var zv ViewZone
	for _, z := range loadAreaPool(ctx, pool) {
		if z.ID == zid {
			zv = areaZoneToView(z)
			break
		}
	}
	if zv.ID == 0 {
		zv = ViewZone{ID: zid}
	}
	view.Zone = &zv
	rareIDs, layers, _ := pgRareNPCsInZone(ctx, pool, zid)
	// Spawn counts for the listed rares (npc_spawn points keyed to this zone).
	names := map[int64]string{}
	if nn, err := pgWorldNPCNamesByIDs(ctx, pool, rareIDs); err == nil {
		for _, n := range nn {
			names[n.ID] = n.Name
		}
	}
	rareSrc, rareBuild, rareCommit := pgRareMeta(ctx, pool)
	rows := make([]map[string]any, 0, len(rareIDs))
	drawn := 0
	for i, id := range rareIDs {
		pts, _, _ := pgSpawnPoints(ctx, pool, "npc", id)
		spawnCount := 0
		var firstX, firstY float64
		hasXY := false
		for _, p := range pts {
			if p.Layer == "world:questie" && p.Map == zid &&
				p.X >= 0 && p.X <= 100 && p.Y >= 0 && p.Y <= 100 {
				spawnCount++
				if !hasXY {
					firstX, firstY, hasXY = p.X, p.Y, true
				}
			}
		}
		if spawnCount > 0 {
			drawn++
		}
		if i >= viewCapRare {
			continue
		}
		name := names[id]
		if name == "" {
			name = fmt.Sprintf("NPC %d", id)
		}
		rowMap := map[string]any{
			"id": id, "kind": "npc", "name": name, "href": fmt.Sprintf("/npcs/%d", id),
			"zone_id": zid, "spawn_count": spawnCount, "has_spawn_points": spawnCount > 0,
			"rare_status": "listed",
			"provenance": map[string]any{
				"source": rareSrc, "target_build": rareBuild, "layer": "community:foreverdb", "commit": rareCommit,
			},
		}
		if hasXY {
			rowMap["x"] = firstX
			rowMap["y"] = firstY
		}
		rows = append(rows, rowMap)
	}
	listed := len(rareIDs)
	noSpawn := listed - drawn
	view.Rows = rows
	view.TotalMatch = intPtr(listed)
	view.Listed = intPtr(listed)
	view.Drawn = intPtr(drawn)
	view.NoSpawn = intPtr(noSpawn)
	view.RareSrc = rareSrc
	view.RareBuild = rareBuild
	view.RareCommit = rareCommit
	view.Truncated = listed > len(rows)
	prov := layers.provenance()
	if rareCommit != "" {
		prov = append(prov, "ForeverDB rarenpc commit "+rareCommit)
	}
	sort.Strings(prov)
	view.Provenance = prov
	if listed == 0 {
		view.Note = "0 rare NPCs listed in the ForeverDB 414 for this zone; this is a count of the annotation, not a claim that no rare NPCs exist"
		view.Alt = fmt.Sprintf("0 listed rare NPCs in %s (annotation count, not a claim that no rares exist)", zv.Name)
	} else {
		view.Alt = fmt.Sprintf("%d listed rare NPCs in %s (%d drawn / %d no-spawn; ForeverDB rarenpc annotation, not client data)", listed, zv.Name, drawn, noSpawn)
		if noSpawn > 0 {
			view.Note = fmt.Sprintf("%d listed rare NPC%s with no spawn points in the world layer for this zone (shown, not drawn)", noSpawn, plural(noSpawn))
		}
	}
	if len(view.Alt) > 240 {
		view.Alt = view.Alt[:240]
	}
	return finish("answered", ""), nil
}

func pgRareMeta(ctx context.Context, pool *pgxpool.Pool) (src, build, commit string) {
	src = "community:foreverdb"
	if pool == nil {
		return
	}
	_ = pool.QueryRow(ctx, `SELECT COALESCE(source, ''), COALESCE(target_build, ''), COALESCE(source_commit, '')
		FROM public.statements WHERE kind='npc_rare' AND property='status' ORDER BY guid LIMIT 1`).Scan(&src, &build, &commit)
	if src == "" {
		src = "community:foreverdb"
	}
	return
}

// resolveRareZone resolves a rare-query zone fragment, preferring the
// lowest-ID mapped zone when several pool zones share a display name.
func resolveRareZone(ctx context.Context, pool *pgxpool.Pool, fragment string) (int64, []mapCandidate) {
	fragment = strings.TrimSpace(fragment)
	if m := regexpMustCompile(`(?i)^zone\s+#?(\d+)$`).FindStringSubmatch(fragment); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil && areaZoneExists(ctx, pool, id) {
			return id, nil
		}
		return 0, nil
	}
	if ids := resolveAreaZoneExact(ctx, pool, fragment); len(ids) > 0 {
		return pickMappedZone(ctx, pool, ids), nil
	}
	if ids := resolveAreaZonePrefix(ctx, pool, fragment); len(ids) > 0 {
		return pickMappedZone(ctx, pool, ids), nil
	}
	key := areaKey(fragment)
	if key == "" {
		return 0, nil
	}
	var ids []int64
	for _, z := range loadAreaPool(ctx, pool) {
		if strings.Contains(areaKey(z.Name), key) {
			ids = append(ids, z.ID)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) == 0 {
		return 0, nil
	}
	return pickMappedZone(ctx, pool, ids), nil
}

// pickMappedZone breaks duplicate AreaTable name ties by preferring the single
// candidate that carries a UiMap assignment (client data only).
func pickMappedZone(ctx context.Context, pool *pgxpool.Pool, ids []int64) int64 {
	if len(ids) == 1 {
		return ids[0]
	}
	var mapped []int64
	for _, id := range ids {
		g, _ := loadZoneGeom(ctx, pool, id)
		if g != nil && g.Zone.UIMapID != nil {
			mapped = append(mapped, id)
		}
	}
	if len(mapped) == 1 {
		return mapped[0]
	}
	return ids[0]
}

// areaKey normalizes a free-text name for matching: casefold, trim, collapse
// whitespace, strip a leading article/punctuation.
func areaKey(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.Trim(s, " ?.!\"'")
	s = regexpMustCompile(`^(?:the|a|an)\s+`).ReplaceAllString(s, "")
	s = regexpMustCompile(`\s+`).ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}
