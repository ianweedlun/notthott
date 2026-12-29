package home

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Front-page counts honesty (OD-1=B, OD-2=A, ruling 2026-12-29): the primary
// number on each curated home card is the in-game population a player actually
// encounters; the raw client row count is disclosed inside a closed scope
// <details> chip beside it. The raw `/api/v1` surfaces keep raw truth — this
// curation is presentation-layer only and computed from existing statements.

// zoneWorldExclusions is the measured exclusion list that separates the 45
// world zones a player sees on the map from other root client areas with a
// UiMap assignment: 3 instanced battlegrounds and 6 capital cities (cities are
// not world zones and battlegrounds are instanced PvP). Measured at the pinned
// prod DB (oracle_v3_f1_b777b9da, build 1.60.1.71619): root + named + UiMap
// = 54, minus these 9 = 45.
var zoneWorldExclusions = []string{
	// Instanced battlegrounds.
	"Alterac Valley",
	"Arathi Basin",
	"Warsong Gulch",
	// Capital cities.
	"Darnassus",
	"Ironforge",
	"Orgrimmar",
	"Stormwind City",
	"Thunder Bluff",
	"Undercity",
}

// testAndPlaceholderMarkers is the measured name-marker rule for items and
// spells: names carrying any of these markers are test/placeholder/DEPRECATED
// client rows and are excluded from the primary count (OD-2), disclosed in the
// scope chip instead.
const testAndPlaceholderMarkers = `name <> '' AND name NOT ILIKE '%[PH]%' AND name NOT ILIKE '%[DNT]%' AND name NOT ILIKE '%TEST%' AND name NOT ILIKE '%DEPRECATED%' AND name NOT ILIKE '%***On Map Dungeon***%'`

// curatedCountsSQL measures every curated primary count from
// public.statements in one round trip. Per kind, measured rules (all verified
// live against the pinned prod DB, 2026-12-29):
//   - zone (45): root areas (parent_area_id = 0), named, with a UiMap
//     assignment, excluding the 9 zoneWorldExclusions names.
//   - faction (73): named, reputation_index > 0 (numeric-guarded cast),
//     excluding the one client test row "DNT Test Reputation".
//   - item (26,169) / spell (32,099): rank-pinned top name (same rn=1
//     semantics as v_field_provenance) excluding test/placeholder markers.
//   - title (40): excluding the "[DNT] Test %s" client test title.
//   - mount (139): named (5 empty-name client rows excluded).
//   - holiday (15): distinct non-empty names (unnamed and duplicate client
//     rows excluded).
//   - dungeon (47): named (one unnamed client row excluded).
const curatedCountsSQL = `
SELECT
 (SELECT count(*) FROM (
    SELECT s.entity_id,
      MIN(s.value_json #>> '{}') FILTER (WHERE s.property = 'name') AS name,
      MIN(s.value_json #>> '{}') FILTER (WHERE s.property = 'parent_area_id') AS parent,
      MIN(s.value_json #>> '{}') FILTER (WHERE s.property = 'uimap_id') AS uimap
    FROM public.statements s
    WHERE s.kind = 'zone' AND s.property IN ('name', 'parent_area_id', 'uimap_id')
    GROUP BY s.entity_id) z
  WHERE COALESCE(z.name, '') <> '' AND z.parent = '0' AND COALESCE(z.uimap, '') <> ''
    AND z.name <> ALL($1::text[])) AS zone_curated,
 (SELECT count(*) FROM (
    SELECT s.entity_id,
      MIN(s.value_json #>> '{}') FILTER (WHERE s.property = 'name') AS name,
      MIN(s.value_json #>> '{}') FILTER (WHERE s.property = 'reputation_index') AS rep
    FROM public.statements s
    WHERE s.kind = 'faction' AND s.property IN ('name', 'reputation_index')
    GROUP BY s.entity_id) f
  WHERE COALESCE(f.name, '') <> '' AND f.rep ~ '^[0-9]+$' AND f.rep::int > 0
    AND f.name <> 'DNT Test Reputation') AS faction_curated,
 (SELECT count(*) FROM (
    SELECT DISTINCT ON (s.entity_id) s.value_json #>> '{}' AS name
    FROM public.statements s
    WHERE s.kind = 'item' AND s.property = 'name'
    ORDER BY s.entity_id, s.rank DESC, s.guid) n
  WHERE ` + testAndPlaceholderMarkers + `) AS item_curated,
 (SELECT count(*) FROM (
    SELECT DISTINCT ON (s.entity_id) s.value_json #>> '{}' AS name
    FROM public.statements s
    WHERE s.kind = 'spell' AND s.property = 'name'
    ORDER BY s.entity_id, s.rank DESC, s.guid) n
  WHERE ` + testAndPlaceholderMarkers + `) AS spell_curated,
 (SELECT count(*) FROM (
    SELECT DISTINCT ON (s.entity_id) s.value_json #>> '{}' AS name
    FROM public.statements s
    WHERE s.kind = 'title' AND s.property = 'name'
    ORDER BY s.entity_id, s.rank DESC, s.guid) n
  WHERE name <> '' AND name <> '[DNT] Test %s') AS title_curated,
 (SELECT count(*) FROM (
    SELECT DISTINCT ON (s.entity_id) s.value_json #>> '{}' AS name
    FROM public.statements s
    WHERE s.kind = 'mount' AND s.property = 'name'
    ORDER BY s.entity_id, s.rank DESC, s.guid) n
  WHERE name <> '') AS mount_curated,
 (SELECT count(DISTINCT s.value_json #>> '{}') FROM public.statements s
    WHERE s.kind = 'holiday' AND s.property = 'name' AND s.value_json #>> '{}' <> '') AS holiday_curated,
 (SELECT count(*) FROM (
    SELECT DISTINCT ON (s.entity_id) s.value_json #>> '{}' AS name
    FROM public.statements s
    WHERE s.kind = 'dungeon' AND s.property = 'name'
    ORDER BY s.entity_id, s.rank DESC, s.guid) n
  WHERE name <> '') AS dungeon_curated`

// CuratedQuerier is the optional extension of Querier that supplies the
// curated primary counts. Hermetic stubs that do not implement it keep the
// legacy raw-count rendering.
type CuratedQuerier interface {
	QueryCuratedCounts(ctx context.Context) (map[string]int64, error)
}

// curatedKinds is the canonical column order of curatedCountsSQL.
var curatedKinds = []string{"zone", "faction", "item", "spell", "title", "mount", "holiday", "dungeon"}

const (
	curatedCacheTTL  = 10 * time.Minute
	scopeSummaryText = "scope"
)

var (
	curatedMu    sync.Mutex
	curatedCache map[string]int64
	curatedStamp time.Time
)

// QueryCuratedCounts measures the curated primary counts from the statement
// store, memoized for a short window (the counts only move on a DB re-pin).
// A failed fetch leaves the cache unset so the next request retries.
func QueryCuratedCounts(ctx context.Context, pool *pgxpool.Pool) (map[string]int64, error) {
	curatedMu.Lock()
	if curatedCache != nil && time.Since(curatedStamp) < curatedCacheTTL {
		cached := curatedCache
		curatedMu.Unlock()
		return cached, nil
	}
	curatedMu.Unlock()

	var vals [8]int64
	if err := pool.QueryRow(ctx, curatedCountsSQL, zoneWorldExclusions).Scan(
		&vals[0], &vals[1], &vals[2], &vals[3], &vals[4], &vals[5], &vals[6], &vals[7],
	); err != nil {
		return nil, fmt.Errorf("query curated counts: %w", err)
	}
	out := make(map[string]int64, len(curatedKinds))
	for i, k := range curatedKinds {
		out[k] = vals[i]
	}

	curatedMu.Lock()
	curatedCache = out
	curatedStamp = time.Now()
	curatedMu.Unlock()
	return out, nil
}

// curatedScopeSpec carries the disclosure wording for one curated card's
// scope chip: what the primary counts and what the raw row figure is.
type curatedScopeSpec struct {
	Noun    string // what the primary number counts, e.g. "world zones"
	RawNoun string // what the raw figure is, e.g. "client areas"
	Note    string // the OD-2 exclusion disclosure
}

var curatedScopeSpecs = map[string]curatedScopeSpec{
	"zone":    {Noun: "world zones", RawNoun: "client areas", Note: "excludes capital cities and instanced battlegrounds"},
	"faction": {Noun: "reputation factions", RawNoun: "client rows", Note: "excludes one client test row"},
	"item":    {Noun: "named items", RawNoun: "client rows", Note: "excludes test and placeholder names"},
	"spell":   {Noun: "named spells", RawNoun: "client rows", Note: "excludes test and placeholder names"},
	"title":   {Noun: "titles", RawNoun: "client rows", Note: "excludes one client test title"},
	"mount":   {Noun: "named mounts", RawNoun: "client rows", Note: "excludes unnamed rows"},
	"holiday": {Noun: "named events", RawNoun: "client rows", Note: "excludes unnamed rows and duplicate client rows"},
	"dungeon": {Noun: "named dungeons", RawNoun: "client rows", Note: "excludes one unnamed row"},
}

// scopeChip composes the closed disclosure shown inside a curated card's
// scope <details>: primary figure · raw client row figure · exclusions.
func scopeChip(kind string, curated, raw int64) (summary, body string, ok bool) {
	spec, ok := curatedScopeSpecs[kind]
	if !ok {
		return "", "", false
	}
	return scopeSummaryText, fmt.Sprintf("%s %s · %s %s · %s",
		render.FormatInt(curated), spec.Noun, render.FormatInt(raw), spec.RawNoun, spec.Note), true
}

// talentScopeBody is the talents card disclosure (no count change): the raw
// Talent row figure plus the honest provenance note fry specified — talent
// trees are Classic Era data in the held export, no invented Forever numbers.
func talentScopeBody(raw int64) string {
	return fmt.Sprintf("%s Talent rows · talent trees are Classic Era data in the held export", render.FormatInt(raw))
}
