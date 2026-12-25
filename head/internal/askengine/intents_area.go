package askengine

import (
	"context"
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
	ID               int64
	Name             string // AreaName_lang (display)
	ZoneName         string // ZoneName (snake)
	Parent           int64
	Continent        int64
	FactionGroupMask int64
}

func loadAreaPool(ctx context.Context, pool *pgxpool.Pool) []areaZone {
	out, err := pgAreaPool(ctx, pool)
	if err != nil {
		return nil
	}
	return out
}

// resolveAreaZoneExact resolves a fragment to pool zone ids that match the
// whole fragment exactly (AreaName_lang or ZoneName).
func resolveAreaZoneExact(ctx context.Context, pool *pgxpool.Pool, fragment string) []int64 {
	key := areaKey(fragment)
	if key == "" {
		return nil
	}
	poolZones := loadAreaPool(ctx, pool)
	var ids []int64
	seen := map[int64]bool{}
	for _, z := range poolZones {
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
func resolveAreaZonePrefix(ctx context.Context, pool *pgxpool.Pool, fragment string) []int64 {
	key := areaKey(fragment)
	if key == "" {
		return nil
	}
	poolZones := loadAreaPool(ctx, pool)
	type hit struct {
		id  int64
		len int
	}
	var hits []hit
	seen := map[int64]bool{}
	for _, z := range poolZones {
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
	exact    *int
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
		if z.exact != nil {
			if *z.exact < 1 || *z.exact > 60 {
				z.levelErr = "area_level_out_of_range"
			}
		} else if lo != nil && (*lo < 1 || *lo > 60 || hi != nil && (*hi < 1 || *hi > 60)) {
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
			z.lo, z.hi = &lo, &hi
			z.exact = &n
		}
		return z, true
	}
	if m := areaPatDo.FindStringSubmatch(t); m != nil {
		if m[2] != "" {
			lo, _ := strconv.Atoi(m[1])
			hi, _ := strconv.Atoi(m[2])
			return spec(m[3], &lo, &hi), true
		}
		n, _ := strconv.Atoi(m[1])
		lo, hi := n-2, n+2
		out := spec(m[3], &lo, &hi)
		out.exact = &n
		out.levelErr = ""
		if n < 1 || n > 60 {
			out.levelErr = "area_level_out_of_range"
		}
		return out, true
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
			lo, hi = &a, &b
			out := spec(m[1], lo, hi)
			out.exact = &n
			out.levelErr = ""
			if n < 1 || n > 60 {
				out.levelErr = "area_level_out_of_range"
			}
			return out, true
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
			lo, hi = &a, &b
			out := spec(m[1], lo, hi)
			out.exact = &n
			out.levelErr = ""
			if n < 1 || n > 60 {
				out.levelErr = "area_level_out_of_range"
			}
			return out, true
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

func areaZoneExists(ctx context.Context, pool *pgxpool.Pool, id int64) bool {
	for _, z := range loadAreaPool(ctx, pool) {
		if z.ID == id {
			return true
		}
	}
	return false
}
