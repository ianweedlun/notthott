package askengine

import (
	"context"
	"database/sql"
	"fmt"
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
// The 13-kind PG statement model does not carry NPC spawn points, quest
// relations, taxi/flight geometry or rare flags. Those live in the pinned held
// exports (see held.go): the world export (npcs/objects/quests/quest_relations),
// the rare annotation export and the client export (AreaTable/TaxiNodes/
// TaxiPath/TaxiPathNode/UiMap). The Python engine reads the same pinned files,
// so these queries mirror its semantics while staying deterministic.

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

func entityResponse(intent, reason string, e Entity) *Response {
	return &Response{Status: "answered", Intent: intent, Entity: &e, View: &ViewPayload{Kind: "map"}}
}

// ---------------------------------------------------------------- map_locate

var (
	locateGiverRe  = regexpMustCompile(`(?i)^where\s+is\s+the\s+giver\s+of\s+(?:quest\s+)?(.+?)\s*[?.!]*$`)
	locateFlightRe = regexpMustCompile(`(?i)^where\s+is\s+the\s+flight\s+master\s+in\s+(.+?)\s*[?.!]*$`)
	locateNPCIPRe  = regexpMustCompile(`(?i)^npc\s+#?(\d+)\s*[?.!]*$`)
)

func queryMapLocate(ctx context.Context, pool *pgxpool.Pool, text string) (*Response, error) {
	_ = ctx
	_ = pool
	trimmed := strings.TrimSpace(text)

	// "where is the giver of quest N" / "where is the giver of <name>".
	if m := locateGiverRe.FindStringSubmatch(trimmed); m != nil {
		frag := strings.TrimSpace(m[1])
		if qid, ok := parseQuestID(frag); ok {
			if _, ok := worldQuestFromHeld(qid); ok {
				return entityResponse("map_locate", "", Entity{Kind: "quest", ID: qid, Href: fmt.Sprintf("/quests/%d", qid)}), nil
			}
			return &Response{Status: "not_found", Intent: "map_locate", Reason: "quest_not_found"}, nil
		}
		if qid, ok := resolveQuestByTitle(frag); ok {
			return entityResponse("map_locate", "", Entity{Kind: "quest", ID: qid, Href: fmt.Sprintf("/quests/%d", qid)}), nil
		}
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "quest_not_found"}, nil
	}

	// "where is the flight master in <zone>" -> the zone place.
	if m := locateFlightRe.FindStringSubmatch(trimmed); m != nil {
		zid, cands := resolveZoneFragment(m[1])
		switch {
		case zid != 0:
			return entityResponse("map_locate", "", Entity{Kind: "zone", ID: zid, Name: zoneName(zid), Href: fmt.Sprintf("/zones/%d", zid)}), nil
		case len(cands) > 1:
			return candidatesResponse("map_locate", "locate_ambiguous", cands), nil
		default:
			return &Response{Status: "not_found", Intent: "map_locate", Reason: "map_zone_not_found"}, nil
		}
	}

	// "what do I kill/need/collect/do for quest N" -> the quest's objectives.
	if m := locateObjectiveRe.FindStringSubmatch(trimmed); m != nil {
		frag := strings.TrimSpace(m[1])
		if qid, ok := parseQuestID(frag); ok {
			if _, ok := worldQuestFromHeld(qid); ok {
				return entityResponse("map_locate", "", Entity{Kind: "quest", ID: qid, Href: fmt.Sprintf("/quests/%d", qid)}), nil
			}
			return &Response{Status: "not_found", Intent: "map_locate", Reason: "quest_not_found"}, nil
		}
		if qid, ok := resolveQuestByTitle(frag); ok {
			return entityResponse("map_locate", "", Entity{Kind: "quest", ID: qid, Href: fmt.Sprintf("/quests/%d", qid)}), nil
		}
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "quest_not_found"}, nil
	}

	// "where is NPC <id>" -> that NPC, or npc_not_found.
	if m := locateNPCIPRe.FindStringSubmatch(trimmed); m != nil {
		id, _ := strconv.ParseInt(m[1], 10, 64)
		if _, ok := worldNPCFromHeld(id); ok {
			n, _ := worldNPCFromHeld(id)
			return entityResponse("map_locate", "", Entity{Kind: "npc", ID: id, Name: n.Name, Href: fmt.Sprintf("/npcs/%d", id)}), nil
		}
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "npc_not_found"}, nil
	}

	// Generic "where is <fragment>": exact NPC name, else the declared pool
	// (NPC word-prefix, taxi head, pool areas).
	frag := locateFragment(trimmed)
	if frag == "" {
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"}, nil
	}
	if m := regexpMustCompile(`(?i)^npc\s+#?(\d+)$`).FindStringSubmatch(frag); m != nil {
		id, _ := strconv.ParseInt(m[1], 10, 64)
		if _, ok := worldNPCFromHeld(id); ok {
			n, _ := worldNPCFromHeld(id)
			return entityResponse("map_locate", "", Entity{Kind: "npc", ID: id, Name: n.Name, Href: fmt.Sprintf("/npcs/%d", id)}), nil
		}
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "npc_not_found"}, nil
	}
	if n, ok := exactNPC(frag); ok {
		return entityResponse("map_locate", "", Entity{Kind: "npc", ID: n.ID, Name: n.Name, Href: fmt.Sprintf("/npcs/%d", n.ID)}), nil
	}
	cands := locatePool(frag)
	switch {
	case len(cands) > 1:
		return candidatesResponse("map_locate", "locate_ambiguous", cands), nil
	case len(cands) == 1:
		c := cands[0]
		switch c.Kind {
		case "npc":
			return entityResponse("map_locate", "", Entity{Kind: "npc", ID: c.ID, Name: c.Name, Href: fmt.Sprintf("/npcs/%d", c.ID)}), nil
		case "zone":
			return entityResponse("map_locate", "", Entity{Kind: "zone", ID: c.ID, Name: c.Name, Href: fmt.Sprintf("/zones/%d", c.ID)}), nil
		default:
			if zid, ok := taxiHeadZone(c.Name); ok {
				return entityResponse("map_locate", "", Entity{Kind: "zone", ID: zid, Name: zoneName(zid), Href: fmt.Sprintf("/zones/%d", zid)}), nil
			}
			return candidatesResponse("map_locate", "locate_ambiguous", []mapCandidate{c}), nil
		}
	default:
		return &Response{Status: "not_found", Intent: "map_locate", Reason: "place_not_found"}, nil
	}
}

var (
	locateObjectiveRe = regexpMustCompile(`(?i)^what\s+do\s+i\s+(?:kill|need|collect|do)\s+for\s+(.+?)\s*[?.!]*$`)
)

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

func resolveQuestByTitle(frag string) (int64, bool) {
	want := areaKey(frag)
	if want == "" {
		return 0, false
	}
	edges, ok := worldRelations()
	if !ok {
		return 0, false
	}
	_ = edges
	hl := openHeldLayers()
	db := hl.worldDB()
	if db == nil {
		return 0, false
	}
	rows, err := db.Query(`SELECT id, title FROM quests WHERE title IS NOT NULL ORDER BY id`)
	if err != nil {
		return 0, false
	}
	defer rows.Close()
	type hit struct {
		id    int64
		title string
	}
	var matches []hit
	for rows.Next() {
		var id int64
		var title string
		if err := rows.Scan(&id, &title); err != nil {
			return 0, false
		}
		if areaKey(title) == want {
			matches = append(matches, hit{id: id, title: title})
		}
	}
	if len(matches) == 0 {
		return 0, false
	}
	sort.Slice(matches, func(i, j int) bool { return matches[i].id < matches[j].id })
	return matches[0].id, true
}

// exactNPC returns the unique NPC whose normalized name equals frag.
func exactNPC(frag string) (worldNPC, bool) {
	key := areaKey(frag)
	if key == "" {
		return worldNPC{}, false
	}
	hl := openHeldLayers()
	db := hl.worldDB()
	if db == nil {
		return worldNPC{}, false
	}
	rows, err := db.Query(`SELECT id, name, zone, level, spawns FROM npcs`)
	if err != nil {
		return worldNPC{}, false
	}
	defer rows.Close()
	var found []worldNPC
	for rows.Next() {
		var n worldNPC
		var spawns string
		if err := rows.Scan(&n.ID, &n.Name, &n.Zone, &n.Level, &spawns); err != nil {
			continue
		}
		if areaKey(n.Name) == key {
			n.Spawns = parseSpawnsJSON(spawns)
			found = append(found, n)
		}
	}
	if len(found) == 1 {
		return found[0], true
	}
	return worldNPC{}, false
}

// locatePool builds the declared candidate pool for a generic "where is X":
// NPCs whose name starts with "<frag> ", taxi nodes whose head equals frag,
// and areas whose name equals frag or starts with "<frag> ".
func locatePool(frag string) []mapCandidate {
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

	hl := openHeldLayers()
	if db := hl.worldDB(); db != nil {
		rows, err := db.Query(`SELECT id, name FROM npcs ORDER BY id`)
		if err == nil {
			for rows.Next() {
				var id int64
				var name string
				if err := rows.Scan(&id, &name); err != nil {
					continue
				}
				if strings.ToLower(name) == low || strings.HasPrefix(strings.ToLower(name), low+" ") {
					add("npc", id, name)
				}
			}
			rows.Close()
		}
	}
	if db := hl.clientDB(); db != nil {
		rows, err := db.Query(`SELECT ID, Name_lang FROM TaxiNodes ORDER BY ID`)
		if err == nil {
			for rows.Next() {
				var id int64
				var name sql.NullString
				if err := rows.Scan(&id, &name); err != nil {
					continue
				}
				n := ""
				if name.Valid {
					n = name.String
				}
				head := n
				if i := strings.Index(n, ","); i >= 0 {
					head = n[:i]
				}
				if strings.EqualFold(strings.TrimSpace(head), low) {
					add("taxi_node", id, n)
				}
			}
			rows.Close()
		}
		rows, err = db.Query(`SELECT ID, AreaName_lang, ZoneName, ParentAreaID, COALESCE(AreaBit,0), COALESCE(Flags_1,0)
			FROM AreaTable
			WHERE AreaName_lang IS NOT NULL AND AreaName_lang != ''
			  AND COALESCE(AreaBit,0) > 0 AND (COALESCE(Flags_1,0) & 128) = 0
			ORDER BY ID`)
		if err == nil {
			for rows.Next() {
				var id int64
				var name, zone sql.NullString
				var parent sql.NullString
				var areaBit, flags int64
				if err := rows.Scan(&id, &name, &zone, &parent, &areaBit, &flags); err != nil {
					continue
				}
				n := ""
				if name.Valid {
					n = name.String
				}
				if strings.EqualFold(strings.TrimSpace(n), low) ||
					strings.HasPrefix(strings.ToLower(n), low+" ") {
					add("zone", id, n)
				}
			}
			rows.Close()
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
// candidate areas when ambiguous (mirrors the Python unique-shortest-prefix
// rule, preferring top-level areas).
func resolveZoneFragment(frag string) (int64, []mapCandidate) {
	frag = strings.TrimSpace(frag)
	if id, ok := parseQuestID(frag); ok {
		// A bare number is a zone id in this vocabulary.
		if zoneExists(id) {
			return id, nil
		}
		return 0, nil
	}
	if m := regexpMustCompile(`(?i)^zone\s+#?(\d+)$`).FindStringSubmatch(frag); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil && zoneExists(id) {
			return id, nil
		}
		return 0, nil
	}
	key := areaKey(frag)
	if key == "" {
		return 0, nil
	}
	hl := openHeldLayers()
	db := hl.clientDB()
	if db == nil {
		return 0, nil
	}
	rows, err := db.Query(`SELECT ID, AreaName_lang, ZoneName, ParentAreaID, COALESCE(AreaBit,0), COALESCE(Flags_1,0)
			FROM AreaTable
			WHERE AreaName_lang IS NOT NULL AND AreaName_lang != ''
			  AND COALESCE(AreaBit,0) > 0 AND (COALESCE(Flags_1,0) & 128) = 0
			ORDER BY ID`)
	if err != nil {
		return 0, nil
	}
	defer rows.Close()
	type area struct {
		id     int64
		name   string
		parent string
	}
	var pool []area
	for rows.Next() {
		var a area
		var name, zone, parent sql.NullString
		var areaBit, flags int64
		if err := rows.Scan(&a.id, &name, &zone, &parent, &areaBit, &flags); err != nil {
			continue
		}
		if name.Valid {
			a.name = name.String
		}
		if parent.Valid {
			a.parent = parent.String
		}
		pool = append(pool, a)
	}
	var exact []area
	for _, a := range pool {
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
	for _, a := range pool {
		if strings.HasPrefix(strings.ToLower(a.name), key+" ") {
			prefix = append(prefix, a)
		}
	}
	// Bare zone name => top-level map area, not a subzone sharing the prefix.
	var top []area
	for _, a := range prefix {
		if a.parent == "" || a.parent == "0" {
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

func zoneExists(id int64) bool {
	hl := openHeldLayers()
	db := hl.clientDB()
	if db == nil {
		return false
	}
	var one int64
	return db.QueryRow(`SELECT ID FROM AreaTable WHERE ID = ?`, id).Scan(&one) == nil
}

func zoneName(id int64) string {
	hl := openHeldLayers()
	db := hl.clientDB()
	if db == nil {
		return ""
	}
	var name string
	if err := db.QueryRow(`SELECT COALESCE(NULLIF(AreaName_lang, ''), ZoneName) FROM AreaTable WHERE ID = ?`, id).Scan(&name); err != nil {
		return ""
	}
	return name
}

// taxiHeadZone maps a taxi node name ("Stormwind, Elwynn") to its attributed
// area id via UiMapAssignment when available.
func taxiHeadZone(name string) (int64, bool) {
	hl := openHeldLayers()
	db := hl.clientDB()
	if db == nil {
		return 0, false
	}
	head := name
	if i := strings.Index(name, ","); i >= 0 {
		head = name[:i]
	}
	rows, err := db.Query(`SELECT z.ID FROM UiMapAssignment a JOIN AreaTable z ON z.ID = a.UiMapID WHERE z.ZoneName = ? LIMIT 1`, head)
	if err != nil {
		return 0, false
	}
	defer rows.Close()
	if rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			return id, true
		}
	}
	return 0, false
}

// ------------------------------------------------------------------- chain

var (
	chainAfterRe  = regexpMustCompile(`(?i)^what(?:'s|\s+is)?\s+(?:next|after)\s+(.+?)\s*[?.!]*$`)
	chainBeforeRe = regexpMustCompile(`(?i)^what\s+(?:comes\s+)?before\s+(.+?)\s*[?.!]*$`)
	chainLeadsRe  = regexpMustCompile(`(?i)^what\s+chain\s+leads\s+to\s+(.+?)\s*[?.!]*$`)
	chainQuestRe  = regexpMustCompile(`(?i)^(.+?)\s+quest\s+chain\s*[?.!]*$`)
)

func queryQuestChain(ctx context.Context, pool *pgxpool.Pool, text string) (*Response, error) {
	_ = ctx
	_ = pool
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

	focus, outcome := resolveChainFocus(fragment)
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

	view := buildChainView(focus.id, direction)
	return &Response{
		Status:     "answered",
		Intent:     "chain",
		Entity:     &Entity{Kind: "quest", ID: focus.id, Href: fmt.Sprintf("/quests/%d", focus.id)},
		View:       view,
		Provenance: []string{"held:world-questie quest_relations"},
	}, nil
}

type chainFocus struct {
	id     int64
	cands  []mapCandidate
	series bool
}

func resolveChainFocus(fragment string) (chainFocus, string) {
	if id, ok := parseQuestID(fragment); ok {
		if _, ok := worldQuestFromHeld(id); ok {
			return chainFocus{id: id}, "ok"
		}
		return chainFocus{}, "not_found"
	}
	key := areaKey(fragment)
	if key == "" {
		return chainFocus{}, "not_found"
	}
	hl := openHeldLayers()
	db := hl.worldDB()
	if db == nil {
		return chainFocus{}, "not_found"
	}
	rows, err := db.Query(`SELECT id, title FROM quests WHERE title IS NOT NULL ORDER BY id`)
	if err != nil {
		return chainFocus{}, "not_found"
	}
	defer rows.Close()
	type qhit struct {
		id    int64
		title string
	}
	var qhits []qhit
	for rows.Next() {
		var id int64
		var title string
		if err := rows.Scan(&id, &title); err != nil {
			continue
		}
		qhits = append(qhits, qhit{id: id, title: title})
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
	// Item hits from the client export (ItemSparse.Display_lang).
	var itemHits []mapCandidate
	if cdb := hl.clientDB(); cdb != nil {
		irows, err := cdb.Query(`SELECT ID, Display_lang FROM ItemSparse WHERE Display_lang IS NOT NULL ORDER BY ID`)
		if err == nil {
			for irows.Next() {
				var id int64
				var name sql.NullString
				if err := irows.Scan(&id, &name); err != nil {
					continue
				}
				if !name.Valid {
					continue
				}
				n := name.String
				if areaKey(n) == key || strings.Contains(areaKey(n), key) {
					itemHits = append(itemHits, mapCandidate{Kind: "item", ID: id, Name: n})
				}
			}
			irows.Close()
		}
	}
	if len(exactQ) > 0 && len(itemHits) > 0 {
		cands := []mapCandidate{{Kind: "quest", ID: exactQ[0].id, Name: exactQ[0].title}}
		cands = append(cands, itemHits[0])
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
		titles := map[string]bool{}
		for _, q := range subQ {
			titles[areaKey(q.title)] = true
		}
		if len(subQ) == 1 || len(titles) == 1 {
			return chainFocus{id: subQ[0].id, series: len(subQ) > 1}, "ok"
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

type chainNode struct {
	ID    int64
	Title string
}

func buildChainView(focusID int64, direction string) *ViewPayload {
	edges, ok := worldRelations()
	if !ok {
		return &ViewPayload{Kind: "chain", FocusID: &focusID, GapCodes: []string{"chain_layer_unavailable"}}
	}
	orient := func(e worldEdge) (int64, int64) {
		switch e.Relation {
		case "next_in_chain", "breadcrumb":
			return e.From, e.To
		case "pre_quest_single", "breadcrumb_for":
			return e.To, e.From
		}
		return 0, 0
	}
	// Dedupe pairs by (min,max) with relation priority.
	prio := map[string]int{"next_in_chain": 0, "breadcrumb": 1, "pre_quest_single": 2, "breadcrumb_for": 3}
	type pairKey struct{ a, b int64 }
	best := map[pairKey]worldEdge{}
	for _, e := range edges {
		a, b := orient(e)
		if a == 0 || b == 0 || a == b {
			continue
		}
		k := pairKey{min64(a, b), max64(a, b)}
		if cur, ok := best[k]; !ok || prio[e.Relation] < prio[cur.Relation] {
			best[k] = worldEdge{From: a, To: b, Relation: e.Relation}
		}
	}
	var edgesOut []worldEdge
	for _, e := range best {
		edgesOut = append(edgesOut, e)
	}
	sort.Slice(edgesOut, func(i, j int) bool {
		if edgesOut[i].From != edgesOut[j].From {
			return edgesOut[i].From < edgesOut[j].From
		}
		return edgesOut[i].To < edgesOut[j].To
	})

	// Restrict to the component containing the focus (limited depth).
	adj := map[int64][]worldEdge{}
	radj := map[int64][]worldEdge{}
	for _, e := range edgesOut {
		adj[e.From] = append(adj[e.From], e)
		radj[e.To] = append(radj[e.To], e)
	}
	seen := map[int64]bool{focusID: true}
	queue := []int64{focusID}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		nexts := adj[n]
		if direction == "before" || direction == "leads" {
			nexts = radj[n]
		}
		for _, e := range nexts {
			nxt := e.To
			if direction == "before" || direction == "leads" {
				nxt = e.From
			}
			if !seen[nxt] {
				seen[nxt] = true
				queue = append(queue, nxt)
			}
		}
	}
	nodes := make([]chainNode, 0, len(seen))
	for id := range seen {
		if q, ok := worldQuestFromHeld(id); ok {
			nodes = append(nodes, chainNode{ID: id, Title: q.Title})
		}
	}
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].ID < nodes[j].ID })
	ids := make([]int64, 0, len(nodes))
	for _, n := range nodes {
		ids = append(ids, n.ID)
	}
	view := &ViewPayload{Kind: "chain", FocusID: &focusID, QuestIDs: ids}
	if len(nodes) == 1 {
		if direction == "after" {
			view.GapCodes = []string{"chain_no_successors"}
		} else if direction == "before" || direction == "leads" {
			view.GapCodes = []string{"chain_no_prerequisites"}
		}
	}
	return view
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

type taxiNode struct {
	ID   int64
	Name string
	X    float64
	Y    float64
}

type taxiPath struct {
	ID        int64
	From, To  int64
	Cost      int64
	HasPoints bool
}

func loadTaxiGraph() (map[int64]taxiNode, []taxiPath, bool) {
	hl := openHeldLayers()
	db := hl.clientDB()
	if db == nil {
		return nil, nil, false
	}
	rows, err := db.Query(`SELECT ID, Name_lang, Pos_0, Pos_1 FROM TaxiNodes ORDER BY ID`)
	if err != nil {
		return nil, nil, false
	}
	nodes := map[int64]taxiNode{}
	for rows.Next() {
		var n taxiNode
		var name sql.NullString
		var x, y sql.NullFloat64
		if err := rows.Scan(&n.ID, &name, &x, &y); err != nil {
			continue
		}
		if name.Valid {
			n.Name = name.String
		}
		if x.Valid {
			n.X = x.Float64
		}
		if y.Valid {
			n.Y = y.Float64
		}
		nodes[n.ID] = n
	}
	rows.Close()

	withPoints := map[int64]bool{}
	prows, err := db.Query(`SELECT DISTINCT PathID FROM TaxiPathNode`)
	if err == nil {
		for prows.Next() {
			var id int64
			if err := prows.Scan(&id); err == nil {
				withPoints[id] = true
			}
		}
		prows.Close()
	}
	prows2, err := db.Query(`SELECT ID, FromTaxiNode, ToTaxiNode, Cost FROM TaxiPath ORDER BY ID`)
	if err != nil {
		return nodes, nil, true
	}
	var paths []taxiPath
	for prows2.Next() {
		var p taxiPath
		var from, to sql.NullInt64
		var cost sql.NullInt64
		if err := prows2.Scan(&p.ID, &from, &to, &cost); err != nil {
			continue
		}
		if !from.Valid || !to.Valid {
			continue
		}
		p.From, p.To = from.Int64, to.Int64
		if cost.Valid {
			p.Cost = cost.Int64
		}
		p.HasPoints = withPoints[p.ID]
		paths = append(paths, p)
	}
	prows2.Close()
	return nodes, paths, true
}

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
	if len(sub) == 1 {
		return sub[0], nil, true
	}
	return taxiNode{}, sub, false
}

func queryFlightRoute(ctx context.Context, pool *pgxpool.Pool, fromQ, toQ string) (*Response, error) {
	_ = ctx
	_ = pool
	nodes, paths, ok := loadTaxiGraph()
	if !ok {
		return &Response{Status: "clarify", Intent: "route_flight", Reason: "route_layer_unavailable"}, nil
	}
	src, srcCands, srcOK := resolveTaxiPlace(nodes, fromQ)
	dst, dstCands, dstOK := resolveTaxiPlace(nodes, toQ)
	if !srcOK || !dstOK {
		_ = srcCands
		_ = dstCands
		return &Response{Status: "not_found", Intent: "route_flight", Reason: "route_place_not_found"}, nil
	}
	_ = src
	_ = dst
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
	for k := range adj {
		sort.Slice(adj[k], func(i, j int) bool { return adj[k][i].ID < adj[k][j].ID })
	}
	// BFS fewest legs, ties by path id.
	type step struct {
		node int64
		path []taxiPath
	}
	queue := []step{{node: src.ID}}
	visited := map[int64]bool{src.ID: true}
	found := []taxiPath(nil)
	for len(queue) > 0 && found == nil {
		cur := queue[0]
		queue = queue[1:]
		// Sort outgoing by path id for determinism (ties by path id).
		outs := append([]taxiPath(nil), adj[cur.node]...)
		sort.Slice(outs, func(i, j int) bool { return outs[i].ID < outs[j].ID })
		for _, p := range outs {
			if visited[p.To] {
				continue
			}
			next := step{node: p.To, path: append(append([]taxiPath{}, cur.path...), p)}
			if p.To == dst.ID {
				found = next.path
				queue = nil
				break
			}
			visited[p.To] = true
			queue = append(queue, next)
		}
	}
	if found == nil {
		return &Response{Status: "not_found", Intent: "route_flight", Reason: "route_no_path"}, nil
	}
	// Project the path points for the view.
	view := &ViewPayload{Kind: "route", PathID: strconv.FormatInt(found[0].ID, 10)}
	nodesN, edgesN := len(found)+1, len(found)
	view.NodeCount = &nodesN
	view.EdgeCount = &edgesN
	rows := make([]map[string]any, 0, len(found))
	totalCost := int64(0)
	for _, p := range found {
		totalCost += p.Cost
		rows = append(rows, map[string]any{
			"path_id": p.ID, "from": p.From, "to": p.To, "cost": p.Cost,
		})
	}
	view.Rows = rows
	totalN := len(found)
	view.TotalMatch = &totalN
	view.Provenance = []string{"client:wowf-1.60.1.71542 TaxiPath/TaxiPathNode"}
	_ = totalCost
	return &Response{Status: "answered", Intent: "route_flight", View: view}, nil
}

// -------------------------------------------------------------------- rare

func queryRareNPCs(ctx context.Context, pool *pgxpool.Pool, zoneQuery string) (*Response, error) {
	_ = ctx
	_ = pool
	text := strings.TrimSpace(zoneQuery)
	// Optional level band: "rare mobs in Z at level N" / "... levels A-B".
	level := 0
	if m := regexpMustCompile(`(?i)\bat\s+level\s+(\d+)\s*$`).FindStringSubmatch(text); m != nil {
		level, _ = strconv.Atoi(m[1])
		text = strings.TrimSpace(regexpMustCompile(`(?i)\s+at\s+level\s+\d+\s*$`).ReplaceAllString(text, ""))
	}
	if level > 0 && (level < 1 || level > 60) {
		return &Response{Status: "clarify", Intent: "npc.rare", Reason: "area_level_out_of_range"}, nil
	}
	zid, cands := resolveRareZone(text)
	if zid == 0 && len(cands) > 1 {
		return candidatesResponse("npc.rare", "area_zone_ambiguous", cands), nil
	}
	if zid == 0 {
		return &Response{Status: "not_found", Intent: "npc.rare", Reason: "area_zone_not_found"}, nil
	}
	rareIDs := rareNPCIDsInZone(zid)
	listed := len(rareIDs)
	view := &ViewPayload{
		Kind:       "rare",
		Zone:       &Entity{Kind: "zone", ID: zid, Name: zoneName(zid), Href: fmt.Sprintf("/zones/%d", zid)},
		RareIDs:    rareIDs,
		RareListed: &listed,
		RareDrawn:  &listed,
	}
	if listed == 0 {
		view.GapCodes = []string{"rare_no_listed"}
	}
	return &Response{Status: "answered", Intent: "npc.rare", View: view,
		Provenance: []string{"held:rare-annotation npc_rare_status + world npcs zone"}}, nil
}

// resolveRareZone resolves a rare-query zone fragment, preferring the
// lowest-ID zone when several pool zones share a display name (the rare
// layer reports one curated zone, not an ambiguous area pick).
func resolveRareZone(fragment string) (int64, []mapCandidate) {
	fragment = strings.TrimSpace(fragment)
	if m := regexpMustCompile(`(?i)^zone\s+#?(\d+)$`).FindStringSubmatch(fragment); m != nil {
		if id, err := strconv.ParseInt(m[1], 10, 64); err == nil && areaZoneExists(id) {
			return id, nil
		}
		return 0, nil
	}
	if ids := resolveAreaZoneExact(fragment); len(ids) > 0 {
		return ids[0], nil
	}
	if ids := resolveAreaZonePrefix(fragment); len(ids) > 0 {
		return ids[0], nil
	}
	// Substring fallback: display names containing the fragment.
	key := areaKey(fragment)
	if key == "" {
		return 0, nil
	}
	var ids []int64
	for _, z := range loadAreaPool() {
		if strings.Contains(areaKey(z.Name), key) {
			ids = append(ids, z.ID)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) == 0 {
		return 0, nil
	}
	return ids[0], nil
}

// rareNPCIDsInZone returns the rare NPC ids held in a zone (from the rare
// annotation status export, joined to the world zone).
func rareNPCIDsInZone(zoneID int64) []int64 {
	hl := openHeldLayers()
	rdb := hl.rareDB()
	wdb := hl.worldDB()
	if rdb == nil || wdb == nil {
		return nil
	}
	// Rare statuses are anything other than the explicit "not_listed".
	rows, err := rdb.Query(`SELECT id FROM npc_rare_status WHERE COALESCE(rare_status,'') <> 'not_listed' ORDER BY id`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var rareIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			continue
		}
		if n, ok := worldNPCFromHeld(id); ok && n.Zone == zoneID {
			rareIDs = append(rareIDs, id)
		}
	}
	sort.Slice(rareIDs, func(i, j int) bool { return rareIDs[i] < rareIDs[j] })
	return rareIDs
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
