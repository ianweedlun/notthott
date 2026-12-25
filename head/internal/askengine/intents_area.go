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

// ---------------------------------------------------------------- area intent
//
// The area intent resolves a zone against the client AreaTable candidate pool
// (AreaBit > 0, no prototype-overlay flag), then counts quests in that zone
// and optional level band from the 13-kind PG statement model. The Python head
// uses the same pool and the same status/reason vocabulary.

type areaZone struct {
	ID       int64
	Name     string // AreaName_lang (display)
	ZoneName string // ZoneName (snake)
	Parent   int64
}

var areaPoolCache []areaZone

func loadAreaPool() []areaZone {
	hl := openHeldLayers()
	db := hl.clientDB()
	if db == nil {
		return nil
	}
	rows, err := db.Query(`SELECT ID, AreaName_lang, ZoneName, ParentAreaID
		FROM AreaTable
		WHERE AreaName_lang IS NOT NULL AND AreaName_lang != ''
		  AND COALESCE(AreaBit,0) > 0 AND (COALESCE(Flags_1,0) & 128) = 0
		ORDER BY ID`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []areaZone
	for rows.Next() {
		var z areaZone
		var name, zone sql.NullString
		var parent sql.NullString
		if err := rows.Scan(&z.ID, &name, &zone, &parent); err != nil {
			continue
		}
		if name.Valid {
			z.Name = name.String
		}
		if zone.Valid {
			z.ZoneName = zone.String
		}
		if parent.Valid {
			z.Parent, _ = strconv.ParseInt(parent.String, 10, 64)
		}
		out = append(out, z)
	}
	return out
}

// resolveAreaZoneExact resolves a fragment to pool zone ids that match the
// whole fragment exactly (AreaName_lang or ZoneName).
func resolveAreaZoneExact(fragment string) []int64 {
	key := areaKey(fragment)
	if key == "" {
		return nil
	}
	pool := loadAreaPool()
	var ids []int64
	seen := map[int64]bool{}
	for _, z := range pool {
		if seen[z.ID] {
			continue
		}
		if areaKey(z.Name) == key || areaKey(z.ZoneName) == key {
			seen[z.ID] = true
			ids = append(ids, z.ID)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// resolveAreaZonePrefix returns pool zones whose display name starts with the
// fragment (shortest names first), used when no exact match exists.
func resolveAreaZonePrefix(fragment string) []int64 {
	key := areaKey(fragment)
	if key == "" {
		return nil
	}
	pool := loadAreaPool()
	type hit struct {
		id  int64
		len int
	}
	var hits []hit
	seen := map[int64]bool{}
	for _, z := range pool {
		if seen[z.ID] {
			continue
		}
		if strings.HasPrefix(areaKey(z.Name), key+" ") || areaKey(z.Name) == key {
			seen[z.ID] = true
			hits = append(hits, hit{id: z.ID, len: len(areaKey(z.Name))})
		}
	}
	if len(hits) == 0 {
		return nil
	}
	shortest := hits[0].len
	for _, h := range hits[1:] {
		if h.len < shortest {
			shortest = h.len
		}
	}
	var ids []int64
	for _, h := range hits {
		if h.len == shortest {
			ids = append(ids, h.id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// zoneHasQuests reports whether the PG statement model carries quests in the
// zone (used to constrain substring matches to real quest zones).
func zoneHasQuests(ctx context.Context, pool *pgxpool.Pool, zoneID int64) bool {
	if pool == nil {
		return true
	}
	var one int
	err := pool.QueryRow(ctx, `SELECT 1 FROM v_field_provenance
		WHERE kind='quest' AND property='zone' AND (value_json #>> '{}') = $1 LIMIT 1`,
		strconv.FormatInt(zoneID, 10)).Scan(&one)
	return err == nil
}

type areaSpec struct {
	zoneRaw  string
	zoneID   *int64
	lo, hi   *int
	levelErr string
}

var (
	areaPatQuests  = regexp.MustCompile(`(?i)^what(?:'s|\s+is)?\s+quests?\s+(?:are|start\s+in|in)\s+(.+?)\s*(?:at\s+levels?\s+(\d+)\s*[-–]\s*(\d+)|at\s+level\s+(\d+))?\s*[?.!]*$`)
	areaPatHowMany = regexp.MustCompile(`(?i)^how\s+many\s+quests?\s+(?:are\s+)?in\s+(.+?)\s*(?:at\s+levels?\s+(\d+)\s*[-–]\s*(\d+)|at\s+level\s+(\d+))?\s*[?.!]*$`)
	areaPatDo      = regexp.MustCompile(`(?i)^what\s+can\s+i\s+do\s+at\s+(?:level\s+)?(\d+)(?:\s*[-–]\s*(\d+))?\s+in\s+(.+?)\s*[?.!]*$`)
	areaPatWhich   = regexp.MustCompile(`(?i)^which\s+quests?\s+start\s+in\s+(.+?)\s*[?.!]*$`)
	areaPatZone    = regexp.MustCompile(`(?i)^(?:quests?\s+in|quests?\s+start\s+in|level\s+\d+\s*[-–]\s*\d+\s+quests?\s+in|level\s+\d+\s+quests?\s+in)\s+(.+?)\s*[?.!]*$`)
	areaPatZoneID  = regexp.MustCompile(`(?i)^(?:what(?:'s|\s+is)?\s+quests?\s+(?:are|start\s+in|in)|how\s+many\s+quests?\s+(?:are\s+)?in|which\s+quests?\s+start\s+in)\s+zone\s+#?(\d+)\s*(?:at\s+levels?\s+(\d+)\s*[-–]\s*(\d+)|at\s+level\s+(\d+))?\s*[?.!]*$`)
)

func parseAreaSpec(text string) (*areaSpec, bool) {
	t := strings.TrimSpace(text)
	strip := func(s string) string { return strings.TrimSpace(strings.Trim(s, " ?.!\"'")) }
	spec := func(zoneRaw string, lo, hi *int) *areaSpec {
		zoneRaw = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(zoneRaw), "in "))
		zoneRaw = strings.TrimSpace(strings.TrimPrefix(zoneRaw, "are "))
		z := &areaSpec{zoneRaw: strip(zoneRaw)}
		if m := regexp.MustCompile(`(?i)^zone\s+#?(\d+)$`).FindStringSubmatch(z.zoneRaw); m != nil {
			if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				id64 := id
				z.zoneID = &id64
			}
		}
		z.lo, z.hi = lo, hi
		if lo != nil && (*lo < 1 || *lo > 60 || hi != nil && (*hi < 1 || *hi > 60)) {
			z.levelErr = "area_level_out_of_range"
		}
		return z
	}
	if m := areaPatZoneID.FindStringSubmatch(t); m != nil {
		id, _ := strconv.ParseInt(m[1], 10, 64)
		id64 := id
		z := &areaSpec{zoneID: &id64, zoneRaw: m[1]}
		if m[2] != "" && m[3] != "" {
			lo, _ := strconv.Atoi(m[2])
			hi, _ := strconv.Atoi(m[3])
			if lo > hi {
				return nil, false
			}
			z.lo, z.hi = &lo, &hi
			if lo < 1 || lo > 60 || hi < 1 || hi > 60 {
				z.levelErr = "area_level_out_of_range"
			}
		} else if m[4] != "" {
			n, _ := strconv.Atoi(m[4])
			lo, hi := n-2, n+2
			if lo < 1 {
				lo = 1
			}
			if hi > 60 {
				hi = 60
			}
			z.lo, z.hi = &lo, &hi
			if n < 1 || n > 60 {
				z.levelErr = "area_level_out_of_range"
			}
		}
		return z, true
	}
	if m := areaPatDo.FindStringSubmatch(t); m != nil {
		lo, hi := 0, 0
		if m[2] != "" {
			lo, _ = strconv.Atoi(m[1])
			hi, _ = strconv.Atoi(m[2])
		} else {
			n, _ := strconv.Atoi(m[1])
			lo, hi = n-2, n+2
			if lo < 1 {
				lo = 1
			}
			if hi > 60 {
				hi = 60
			}
		}
		return spec(m[3], &lo, &hi), true
	}
	if m := areaPatWhich.FindStringSubmatch(t); m != nil {
		return spec(m[1], nil, nil), true
	}
	if m := areaPatHowMany.FindStringSubmatch(t); m != nil {
		var lo, hi *int
		if m[2] != "" && m[3] != "" {
			a, _ := strconv.Atoi(m[2])
			b, _ := strconv.Atoi(m[3])
			lo, hi = &a, &b
		} else if m[4] != "" {
			n, _ := strconv.Atoi(m[4])
			a, b := n-2, n+2
			if a < 1 {
				a = 1
			}
			if b > 60 {
				b = 60
			}
			lo, hi = &a, &b
		}
		return spec(m[1], lo, hi), true
	}
	if m := areaPatQuests.FindStringSubmatch(t); m != nil {
		var lo, hi *int
		if m[2] != "" && m[3] != "" {
			a, _ := strconv.Atoi(m[2])
			b, _ := strconv.Atoi(m[3])
			lo, hi = &a, &b
		} else if m[4] != "" {
			n, _ := strconv.Atoi(m[4])
			a, b := n-2, n+2
			if a < 1 {
				a = 1
			}
			if b > 60 {
				b = 60
			}
			lo, hi = &a, &b
		}
		return spec(m[1], lo, hi), true
	}
	if m := areaPatZone.FindStringSubmatch(t); m != nil {
		return spec(m[1], nil, nil), true
	}
	return nil, false
}

func looksLikeAreaQuery(text string) bool {
	if _, ok := parseAreaSpec(text); ok {
		return true
	}
	// Catch-alls for the "what's in <area>" / bare "quests in <area>" shapes.
	low := strings.ToLower(text)
	return regexp.MustCompile(`(?i)\bquests?\b.*\b(?:in|start)\b`).MatchString(low) &&
		!regexp.MustCompile(`(?i)\b(?:spell|item|npc|quest\s*#?\d+)\b`).MatchString(low)
}

// queryAreaText answers an area quest/level query from PG and the client pool.
func queryAreaText(ctx context.Context, pool *pgxpool.Pool, text string) (*Response, error) {
	spec, ok := parseAreaSpec(text)
	if !ok {
		return nil, nil
	}
	if spec.levelErr != "" {
		return &Response{Status: "clarify", Intent: "area", Reason: spec.levelErr}, nil
	}
	var zoneID int64
	var candIDs []int64
	ambiguous := false
	if spec.zoneID != nil {
		zoneID = *spec.zoneID
		if !areaZoneExists(zoneID) {
			return &Response{Status: "not_found", Intent: "area", Reason: "area_zone_not_found"}, nil
		}
	} else {
		if ids := resolveAreaZoneExact(spec.zoneRaw); len(ids) > 0 {
			candIDs = ids
		} else if ids := resolveAreaZonePrefix(spec.zoneRaw); len(ids) > 0 {
			candIDs = ids
		} else {
			// Substring fallback restricted to zones that carry quests.
			key := areaKey(spec.zoneRaw)
			if key != "" && pool != nil {
				rows, err := pool.Query(ctx, `SELECT DISTINCT (value_json #>> '{}')::bigint AS zid
					FROM v_field_provenance WHERE kind='quest' AND property='zone'`)
				if err == nil {
					var questZones map[int64]bool
					for rows.Next() {
						var s string
						if err := rows.Scan(&s); err == nil {
							if id, err2 := strconv.ParseInt(s, 10, 64); err2 == nil {
								if questZones == nil {
									questZones = map[int64]bool{}
								}
								questZones[id] = true
							}
						}
					}
					rows.Close()
					var pool2 []areaZone = loadAreaPool()
					for _, z := range pool2 {
						if questZones[z.ID] && strings.Contains(areaKey(z.Name), key) {
							candIDs = append(candIDs, z.ID)
						}
					}
					sort.Slice(candIDs, func(i, j int) bool { return candIDs[i] < candIDs[j] })
				}
			}
		}
		if len(candIDs) == 0 {
			return &Response{Status: "not_found", Intent: "area", Reason: "area_zone_not_found"}, nil
		}
		if len(candIDs) > 1 {
			ambiguous = true
		} else {
			zoneID = candIDs[0]
		}
	}
	if ambiguous {
		return &Response{Status: "ambiguous", Intent: "area", Reason: "area_zone_ambiguous"}, nil
	}
	if !zoneHasQuests(ctx, pool, zoneID) {
		// Still answer with zero matches rather than claiming a bad zone.
	}
	rows, err := pool.Query(ctx, `
		SELECT q.entity_id,
		       COALESCE(t.value_json #>> '{}', ''),
		       COALESCE(l.value_json #>> '{}', '')
		  FROM public.v_field_provenance q
		  LEFT JOIN public.v_field_provenance t
		    ON t.kind = 'quest' AND t.entity_id = q.entity_id AND t.property = 'title'
		  LEFT JOIN public.v_field_provenance l
		    ON l.kind = 'quest' AND l.entity_id = q.entity_id AND l.property = 'level'
		 WHERE q.kind = 'quest' AND q.property = 'zone'
		   AND (q.value_json #>> '{}') = $1
		 ORDER BY 1`, strconv.FormatInt(zoneID, 10))
	if err != nil {
		return &Response{Status: "error", Intent: "area", Reason: err.Error()}, nil
	}
	defer rows.Close()
	type qrow struct {
		id    int64
		title string
		level int
	}
	var all []qrow
	for rows.Next() {
		var eid, title, lvlStr string
		if err := rows.Scan(&eid, &title, &lvlStr); err != nil {
			continue
		}
		id, _ := strconv.ParseInt(eid, 10, 64)
		level, _ := strconv.Atoi(lvlStr)
		all = append(all, qrow{id: id, title: title, level: level})
	}
	if err := rows.Err(); err != nil {
		return &Response{Status: "error", Intent: "area", Reason: err.Error()}, nil
	}
	wids := worldQuestIDSet()
	var matched []qrow
	for _, q := range all {
		if wids != nil && !wids[q.id] {
			continue
		}
		if spec.lo != nil && spec.hi != nil {
			if q.level < *spec.lo || q.level > *spec.hi {
				continue
			}
		}
		matched = append(matched, q)
	}
	sort.Slice(matched, func(i, j int) bool {
		if matched[i].level != matched[j].level {
			return matched[i].level < matched[j].level
		}
		return matched[i].id < matched[j].id
	})
	total := len(matched)
	const cap = 50
	rowsOut := make([]map[string]any, 0, cap)
	for i, q := range matched {
		if i >= cap {
			break
		}
		rowsOut = append(rowsOut, map[string]any{
			"id": q.id, "title": q.title, "level": q.level,
			"href": fmt.Sprintf("/quests/%d", q.id),
		})
	}
	questIDs := make([]int64, 0, len(matched))
	for _, q := range matched {
		questIDs = append(questIDs, q.id)
	}
	view := &ViewPayload{
		Kind:       "area",
		TotalMatch: &total,
		QuestIDs:   questIDs,
		Rows:       rowsOut,
		Truncated:  total > cap,
		Provenance: []string{"client:AreaTable + PG v_field_provenance quests"},
	}
	if zoneID != 0 {
		view.Zone = &Entity{Kind: "zone", ID: zoneID, Name: zoneDisplayName(zoneID), Href: fmt.Sprintf("/zones/%d", zoneID)}
	}
	status := "answered"
	reason := ""
	if total == 0 {
		status = "not_found"
		reason = "area_no_matches"
	}
	return &Response{Status: status, Intent: "area", Reason: reason, View: view}, nil
}

// worldQuestIDSet returns the quest ids held by the world export. The Python
// head sources its quest answer from that world database, so PG-only records
// (modern 100xxx additions) must not appear in area answers.
var worldQuestIDSetCached map[int64]bool

func worldQuestIDSet() map[int64]bool {
	if worldQuestIDSetCached != nil {
		return worldQuestIDSetCached
	}
	hl := openHeldLayers()
	db := hl.worldDB()
	if db == nil {
		return nil
	}
	rows, err := db.Query(`SELECT id FROM quests`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	set := map[int64]bool{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			set[id] = true
		}
	}
	worldQuestIDSetCached = set
	return set
}

func areaZoneExists(id int64) bool {
	for _, z := range loadAreaPool() {
		if z.ID == id {
			return true
		}
	}
	return false
}

func zoneDisplayName(id int64) string {
	for _, z := range loadAreaPool() {
		if z.ID == id {
			if z.Name != "" {
				return z.Name
			}
			return z.ZoneName
		}
	}
	return ""
}
