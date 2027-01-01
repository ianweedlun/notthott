package coverage

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/render"
	"github.com/ianweedlun/notthott/head/internal/surfaces/models"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

// Querier abstracts statement-model coverage facts for unit tests.
type Querier interface {
	QueryCoverageFacts(ctx context.Context) (oracle2.CoverageFacts, error)
}

type querierContextKey struct{}

// WithQuerier attaches a custom Querier to ctx (for unit tests).
func WithQuerier(ctx context.Context, q Querier) context.Context {
	return context.WithValue(ctx, querierContextKey{}, q)
}

func getQuerier(ctx context.Context) (Querier, bool) {
	if q, ok := ctx.Value(querierContextKey{}).(Querier); ok && q != nil {
		return q, true
	}
	return nil, false
}

type gapEntriesContextKey struct{}

// WithGapEntriesForTest attaches fixture gap entries to ctx (test-only hook).
func WithGapEntriesForTest(ctx context.Context, entries []GapEntry) context.Context {
	return context.WithValue(ctx, gapEntriesContextKey{}, entries)
}

func loadGapEntries(ctx context.Context) []GapEntry {
	if entries, ok := ctx.Value(gapEntriesContextKey{}).([]GapEntry); ok {
		return entries
	}
	pool := platform.PoolFromContext(ctx)
	if pool == nil {
		pool = platform.DefaultPool()
	}
	if pool == nil {
		return nil
	}
	qctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	rows, err := pool.Query(qctx, `SELECT gap_id, title, layer, scope, status, evidence, impact FROM public.pg_coverage_gaps WHERE origin_key='config-coverage-gaps' ORDER BY sort_idx`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var entries []GapEntry
	for rows.Next() {
		var e GapEntry
		var title, layer, scope, status, evidence, impact *string
		if err := rows.Scan(&e.ID, &title, &layer, &scope, &status, &evidence, &impact); err != nil {
			return nil
		}
		_ = evidence
		_ = impact
		if title != nil {
			e.Title = *title
		}
		if layer != nil {
			e.Layer = *layer
		}
		if scope != nil {
			e.Scope = *scope
		}
		if status != nil {
			e.Status = *status
		}
		entries = append(entries, e)
	}
	if rows.Err() != nil {
		return nil
	}
	return entries
}

var iconsDir string

// Deployment passes --icons-dir to platform.IconsRoutes, whose flag default in
// cmd/notthott/main.go is also /home/ian/notthott-icons; main.go does not call
// SetIconsDir, so this fallback keeps coverage aligned with the serving route.
// SetIconsDir or NOTTHOTT_ICONS_DIR still override it.
var fallbackIconsDir = "/home/ian/notthott-icons"

// SetIconsDir records the icon sidecar directory (--icons-dir) so the media
// icon facet can report whether the sidecar is wired. Empty clears the explicit
// override and falls back to NOTTHOTT_ICONS_DIR, then the deployment default.
func SetIconsDir(dir string) { iconsDir = dir }

func effectiveIconsDir() string {
	if iconsDir != "" {
		return iconsDir
	}
	if envDir := os.Getenv("NOTTHOTT_ICONS_DIR"); envDir != "" {
		return envDir
	}
	return fallbackIconsDir
}

// iconsSidecarAvailable reports whether the effective icon directory exists,
// is a directory, and contains at least one <digits>.png icon file. Directory
// reads are batched so huge sidecar directories are never fully sorted.
func iconsSidecarAvailable() bool {
	dir := effectiveIconsDir()
	f, err := os.Open(dir)
	if err != nil {
		return false
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || !st.IsDir() {
		return false
	}
	for {
		entries, err := f.ReadDir(256)
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".png") {
				continue
			}
			digits := strings.TrimSuffix(name, ".png")
			if digits == "" {
				continue
			}
			numeric := true
			for i := 0; i < len(digits); i++ {
				if digits[i] < '0' || digits[i] > '9' {
					numeric = false
					break
				}
			}
			if numeric {
				return true
			}
		}
		if err != nil {
			return false
		}
		if len(entries) == 0 {
			return false
		}
	}
}

// Routes exports the coverage surface routes.
func Routes() []platform.Route {
	return []platform.Route{
		{Method: http.MethodGet, Pattern: "/coverage", Handler: handleCoverage},
		{Method: http.MethodGet, Pattern: "/models/coverage", Handler: handleModelsCoverage},
	}
}

var kinds = []string{
	"item", "spell", "quest", "npc", "object", "zone", "dungeon",
	"item_set", "faction", "reputation",
}

var surfaces = []string{
	"nav", "search_api", "search_tab", "browse", "record", "record_api",
	"media_icon", "media_map", "media_model", "media_tooltip",
}

var surfaceLabels = map[string]string{
	"nav": "Navigation", "search_api": "Search API", "search_tab": "Search page",
	"browse": "List page", "record": "Detail page",
	"record_api": "Detail API", "media_icon": "Icon",
	"media_map": "Map", "media_model": "3D model",
	"media_tooltip": "Tooltip card",
}

// kindLabels are the player-facing row names for the coverage matrix; the raw
// slug stays in data-kind/data-cell for tests and machine consumers.
var kindLabels = map[string]string{
	"item": "Items", "spell": "Spells", "quest": "Quests", "npc": "NPCs",
	"object": "Objects", "zone": "Zones", "dungeon": "Dungeons",
	"item_set": "Item sets", "faction": "Factions", "reputation": "Reputation",
}

func kindLabel(kind string) string {
	if lbl, ok := kindLabels[kind]; ok {
		return lbl
	}
	return kind
}

// covColumnClass marks secondary columns hidden below 640px; the <td> cells
// stay in the DOM so tests and copy still see the full matrix. Media columns
// carry cov-col-media; Navigation/Search page/Detail API carry cov-col-opt so
// the remaining Type/Records/Search API/List page/Detail page matrix fits 390px
// without any cut-off horizontal scroll.
func covColumnClass(surface string) string {
	switch surface {
	case "media_icon", "media_map", "media_model", "media_tooltip":
		return "cov-col-media"
	case "nav", "search_tab", "record_api":
		return "cov-col-opt"
	}
	return ""
}

type routeTriple struct{ Browse, RecordPrefix, API string }

var routePaths = map[string]routeTriple{
	"item":       {"/items", "/items/", "/api/v1/items/<id>"},
	"spell":      {"/spells", "/spells/", "/api/v1/spells/<id>"},
	"quest":      {"/quests", "/quests/", "/api/v1/quests/<id>"},
	"npc":        {"/npcs", "/npcs/", "/api/v1/npcs/<id>"},
	"object":     {"/objects", "/objects/", "/api/v1/objects/<id>"},
	"zone":       {"/zones", "/zones/", "/api/v1/zones/<id>"},
	"dungeon":    {"/dungeons", "/dungeons/", "/api/v1/dungeons/<id>"},
	"item_set":   {"/item-sets", "/item-sets/", "/api/v1/item-sets/<id>"},
	"faction":    {"/reputation", "/factions/", "/api/v1/factions/<id>"},
	"reputation": {"/reputation", "/factions/", "/api/v1/reputation"},
}

var navDepth = map[string]int{
	"item": 1, "spell": 1, "quest": 1, "npc": 1, "object": 1, "zone": 1,
	"dungeon": 1, "item_set": 1, "faction": 2, "reputation": 1,
}

var mediaScope = map[string]map[string]bool{
	"media_icon":    {"item": true, "spell": true, "item_set": true, "npc": true},
	"media_map":     {"zone": true, "npc": true, "object": true, "quest": true, "dungeon": true, "item": true, "spell": true},
	"media_model":   {"item": true, "npc": true},
	"media_tooltip": {"item": true, "spell": true},
}

var definitions = map[string]string{
	"nav": "Browse path linked from the home navigation (depth 1), except " +
		"faction records, which are reached in 2 clicks via /reputation.",
	"search_api": "GET /api/v1/search returns a row of this kind for a " +
		"named record in the serving layer (faction searches as " +
		"reputation and vice versa — one collection).",
	"search_tab": "The /search page carries a tab/row for this kind " +
		"(same search index as search_api).",
	"browse": "The browse page lists records: the serving layer count " +
		"for the kind is greater than zero. A zero count is an " +
		"empty layer, reported missing — not an absent page.",
	"record": "A record page route is dispatched for the kind and the " +
		"serving layer returns at least one record.",
	"record_api": "The per-record JSON route is dispatched and returns " +
		"records (reputation: the /api/v1/reputation " +
		"collection). Faction routes require the oracle layer.",
	"media_icon": "Record-page icon from a client icon FileDataID + the " +
		"icon sidecar. Live for item, spell, and item_set (derived " +
		"from member item); live for npc via Slice A (540 of 15,817 " +
		"NPCs: 34 portrait, 506 family from PG npc_icons sidecar (origin derived-npc-icons-eglink); " +
		"/npcs list tiles + additive /api/v1/npcs/{id} media; the " +
		"rest hold no icon and render no tile). By " +
		"design for quest/object/zone/faction/reputation (no " +
		"per-record client icon field). Dungeon has an icon slot " +
		"that is 0-populated in this build — see gap " +
		"dungeon_icon_absent.",
	"media_map": "Map pins or map art on record pages; a cell is ok when the " +
		"kind's map data is present. Covers zone maps, NPC/object " +
		"world:questie spawn maps, quest giver/finisher maps, and " +
		"dungeon Entrance maps on exterior zone art (interior dungeon " +
		"floor maps are not yet surfaced and are not required for ok). " +
		"Also live: item source maps (NPC source pins) and spell trainer maps " +
		"with world:questie positions; items or spells with 0 positioned " +
		"sources/trainers show an honest note and table instead of a blank map. " +
		"By design for item_set/faction/reputation (not geographic records).",
	"media_model": "Exported 3D record model in the sidecar manifest. Live " +
		"for item/npc; planned for object (GameObjectDisplayInfo, " +
		"1,181 reachable FDIDs). By design for spell/quest/zone/" +
		"dungeon/item_set/faction/reputation (no record model).",
	"media_tooltip": "Record-page hero tooltip card (in-game tooltip " +
		"look). Live for item/spell; by design for other " +
		"kinds. Hover/embeddable tooltips are a separate " +
		"surface (/embed/tooltips.js) and already support " +
		"item, spell, quest, npc and object.",
}

var gapCounterDefs = []KV{
	{"total", "Entries in the gaps registry (gaps.json) shipped with this deployment."},
	{"open", "Registry entries with status \"open\": known gaps not yet resolved. Changing what counts as a gap changes this number, which is why each entry's definition is listed below."},
	{"tool_limitation", "Registry entries with status \"tool-limitation\": gaps caused by this tool/export, not by the data."},
	{"accepted", "Registry entries with status \"accepted\": known, intentional behaviour (e.g. a normal lookup miss returns not_available rather than a fabricated record)."},
}

// Four-state presentation labels (status stays ok/missing/n-a). Plain
// player-facing words: the raw `held_pending_slice` disposition stays in the
// data-disposition/data-state attributes and the machine JSON.
var stateLabel = map[string]string{
	"ok":                 "working",
	"missing":            "missing",
	"held_pending_slice": "planned",
	"by_design":          "not applicable",
}

type naDetail struct {
	Slice    string
	Reason   string
	Evidence string
}

var heldCells = map[string]naDetail{
	"object.media_model": {Slice: "D1-8", Reason: "planned: slice D1-8 (object model)", Evidence: "6,208/14,716 objects resolve to 1,181 distinct GameObjectDisplayInfo FDIDs (brief §3 D1-8)"},
}

var byDesignCells = map[string]naDetail{
	"spell.media_model":        {Reason: "by design: no record model for spells; spell visual tables are FX attachments, not one record model", Evidence: "SpellVisualEffectName / SpellVisualKitModelAttach / SpellXSpellVisual: many FX models per spell (brief §4.1)"},
	"quest.media_icon":         {Reason: "by design: no per-quest icon in client DB2 (QuestInfo has no icon field)", Evidence: "install-wide 1,161-table DB2 scan: no per-quest icon field (brief §4.3)"},
	"quest.media_model":        {Reason: "by design: no record model for quests", Evidence: "no model column or concept for quests in the 1,161 DB2 tables (brief §4.1)"},
	"quest.media_tooltip":      {Reason: "by design: record-page hero tooltip is item/spell; hover embed covers quest", Evidence: "hover/embeddable tooltips (/embed/tooltips.js) support item, spell, quest, npc and object (brief §4.4)"},
	"npc.media_tooltip":        {Reason: "by design: no record-page hero tooltip card for NPCs; hover embed covers npc", Evidence: "hover/embeddable tooltips support npc; record template hero is the NPC record (brief §4.4)"},
	"object.media_icon":        {Reason: "by design: no per-object icon in client DB2 (GameObjectArtKit is texture variations, no icon)", Evidence: "install-wide 1,161-table DB2 scan: no per-object icon field (brief §4.3)"},
	"object.media_tooltip":     {Reason: "by design: no record-page hero tooltip card for objects; hover embed covers object", Evidence: "hover/embeddable tooltips support object; record template hero is the object record (brief §4.4)"},
	"zone.media_icon":          {Reason: "by design: zones carry map art, no per-zone icon column", Evidence: "AreaTable 1,421 / UiMap 60 have no icon field (brief §4.3)"},
	"zone.media_model":         {Reason: "by design: zone media is the map, not a record model", Evidence: "no model column or concept for zones (brief §4.1)"},
	"zone.media_tooltip":       {Reason: "by design: no tooltip-card concept for zones", Evidence: "record-page hero tooltip card is item/spell only (brief §4.4)"},
	"dungeon.media_model":      {Reason: "by design: dungeon media are map + encounters, no record model", Evidence: "no model column or concept for dungeons (brief §4.1)"},
	"dungeon.media_tooltip":    {Reason: "by design: no tooltip-card concept for dungeons", Evidence: "record-page hero tooltip card is item/spell only (brief §4.4)"},
	"item_set.media_map":       {Reason: "by design: item sets have no location of their own (only 18/545 reachable via members)", Evidence: "member item locations are covered by item.media_map (brief §4.2)"},
	"item_set.media_model":     {Reason: "by design: no set model; members have item models", Evidence: "no model column or concept for item sets (brief §4.1)"},
	"item_set.media_tooltip":   {Reason: "by design: no set tooltip card", Evidence: "record-page hero tooltip card is item/spell only (brief §4.4)"},
	"faction.media_icon":       {Reason: "by design: Faction has no icon field in client DB2", Evidence: "install-wide 1,161-table DB2 scan: Faction 253 has no icon; FactionGroup textures are not faction icons (brief §4.3)"},
	"faction.media_map":        {Reason: "by design: factions are not geographic records", Evidence: "no location of their own (brief §4.2)"},
	"faction.media_model":      {Reason: "by design: no record model for factions", Evidence: "no model column or concept for factions (brief §4.1)"},
	"faction.media_tooltip":    {Reason: "by design: no faction tooltip card", Evidence: "record-page hero tooltip card is item/spell only (brief §4.4)"},
	"reputation.media_icon":    {Reason: "by design: same collection as faction; no icon field in client DB2", Evidence: "install-wide 1,161-table DB2 scan: no reputation icon field (brief §4.3)"},
	"reputation.media_map":     {Reason: "by design: reputation is not a geographic record", Evidence: "no location of its own (brief §4.2)"},
	"reputation.media_model":   {Reason: "by design: no record model for reputation", Evidence: "no model column or concept for reputation (brief §4.1)"},
	"reputation.media_tooltip": {Reason: "by design: no reputation tooltip card", Evidence: "record-page hero tooltip card is item/spell only (brief §4.4)"},
}

var gapCells = map[string]naDetail{
	"dungeon.media_icon": {
		Reason:   "expected data absent: gap dungeon_icon_absent: LFGDungeons.IconTextureFileID 0/76 and DungeonEncounter.SpellIconFileID 0/403 in build 1.60.1.71619",
		Evidence: "install-wide 1,161-table DB2 scan found no other per-dungeon icon column; CASC/Lua/XML not enumerated (brief §5)",
	},
}

// Cell is one kind × surface coverage cell. Status keeps the ok/missing/n-a
// enum; Disposition is the additive four-state classification.
type Cell struct {
	Status      string `json:"status"`
	Reason      string `json:"reason"`
	Evidence    string `json:"evidence"`
	Disposition string `json:"disposition"`
	Slice       string `json:"slice"`
}

// KV is an ordered label/value pair rendered in tables.
type KV struct {
	Key   string
	Value string
}

// GapEntry is one gaps-registry row.
type GapEntry struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Layer  string `json:"layer"`
	Scope  string `json:"scope"`
	Status string `json:"status"`
}

// GapCounterRow is one gaps-registry counter with its definition.
type GapCounterRow struct {
	Name       string
	Count      string
	Definition string
}

// NonOKRow is one row in the missing / held / by-design detail tables.
type NonOKRow struct {
	Ref      string
	State    string
	Label    string
	Detail   string
	Evidence string
}

// Report is the assembled coverage dataset for the page.
type Report struct {
	Build            string
	RetrievedAt      string
	ReleaseID        string
	ReleaseCreatedAt string
	StatementCount   int64
	Counts           map[string]string // kind -> formatted count or "0"
	Matrix           map[string]map[string]Cell
	StateCounts      map[string]int
	StateLabels      map[string]string
	MissingRows      []NonOKRow
	HeldRows         []NonOKRow
	DesignRows       []NonOKRow
	Definitions      []KV
	GapCounterRows   []GapCounterRow
	GapEntries       []GapEntry
	Layers           []KV
	OKBySurface      []KV
	// TypeAccordions is the mobile <768px per-type accordion view of Matrix.
	TypeAccordions []TypeAccordionRow
}

func newCell(status string) Cell { return Cell{Status: status} }

// mapSQLQuerier is an optional pgx-style QueryRow capability. *pgxpool.Pool
// satisfies it in production; unit-test Querier stubs that do not implement it
// fall back to CoverageFacts for npc/object and verified layer scope for
// quest/dungeon entrance maps.
type mapSQLQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Spawn map counts query public.statements directly (never v_field_provenance,
// which window-scans the whole table). Point rows count only when at least one
// element has numeric 0..100 x/y zone percentages and a map (AreaTable zone
// entity_id) that carries a uimap_id statement — the exact inputs record pages
// use to pick zone map art.
const spawnMapCountSQL = `-- coverage-map:spawn_rows
WITH zmap AS MATERIALIZED (
    SELECT DISTINCT entity_id FROM public.statements WHERE kind = 'zone' AND property = 'uimap_id'
)
SELECT count(*)::bigint AS total_rows,
       count(*) FILTER (WHERE EXISTS (
           SELECT 1 FROM jsonb_array_elements(s.value_json) p
           WHERE jsonb_typeof(p) = 'object'
             AND jsonb_typeof(p->'x') = 'number' AND jsonb_typeof(p->'y') = 'number'
             AND (p->>'x')::float8 BETWEEN 0 AND 100 AND (p->>'y')::float8 BETWEEN 0 AND 100
             AND (p->>'map') IN (SELECT entity_id FROM zmap)
       ))::bigint AS qualifying_rows
  FROM public.statements s
 WHERE s.kind = $1 AND s.property = 'points' AND s.layer = 'world:questie'
   AND jsonb_typeof(s.value_json) = 'array'`

const questMapCountSQL = `-- coverage-map:quest_giver_finisher
WITH zmap AS MATERIALIZED (
    SELECT DISTINCT entity_id FROM public.statements WHERE kind = 'zone' AND property = 'uimap_id'
), posnpc AS MATERIALIZED (
    SELECT DISTINCT s.entity_id AS npc_id
      FROM public.statements s, jsonb_array_elements(s.value_json) p(value)
     WHERE s.kind = 'npc_spawn' AND s.property = 'points' AND s.layer = 'world:questie'
       AND jsonb_typeof(s.value_json) = 'array' AND jsonb_typeof(p.value) = 'object'
       AND jsonb_typeof(p.value->'x') = 'number' AND jsonb_typeof(p.value->'y') = 'number'
       AND (p.value->>'x')::float8 BETWEEN 0 AND 100 AND (p.value->>'y')::float8 BETWEEN 0 AND 100
       AND (p.value->>'map') IN (SELECT entity_id FROM zmap)
), qnpc AS MATERIALIZED (
    SELECT DISTINCT s.entity_id AS qid, (el.value->>'id') AS npc_id
      FROM public.statements s, jsonb_array_elements(s.value_json) el(value)
     WHERE s.kind = 'quest' AND s.property IN ('givers', 'finishers')
       AND jsonb_typeof(s.value_json) = 'array' AND jsonb_typeof(el.value) = 'object'
       AND el.value->>'kind' = 'npc'
)
SELECT count(DISTINCT q.qid)::bigint FROM qnpc q JOIN posnpc p ON p.npc_id = q.npc_id`

const dungeonEntranceCountSQL = `-- coverage-map:dungeon_entrance
SELECT count(DISTINCT entity_id)::bigint
  FROM public.statements
 WHERE kind = 'dungeon' AND property = 'entrance'
   AND jsonb_typeof(value_json) = 'object'
   AND jsonb_typeof(value_json->'ui_map') = 'number'
   AND (value_json->>'ui_map')::bigint > 0
   AND (value_json->>'x')::float8 BETWEEN 0 AND 1
   AND (value_json->>'y')::float8 BETWEEN 0 AND 1`

type mapSQLFacts struct {
	active   bool
	npcTotal int64
	npcQual  int64
	npcErr   error
	objTotal int64
	objQual  int64
	objErr   error
	questN   int64
	questErr error
	dungN    int64
	dungErr  error
}

func queryMapSQLFacts(ctx context.Context, q mapSQLQuerier) mapSQLFacts {
	ms := mapSQLFacts{active: true}
	err := q.QueryRow(ctx, spawnMapCountSQL, "npc_spawn").Scan(&ms.npcTotal, &ms.npcQual)
	ms.npcErr = err
	err = q.QueryRow(ctx, spawnMapCountSQL, "object_spawn").Scan(&ms.objTotal, &ms.objQual)
	ms.objErr = err
	ms.questErr = q.QueryRow(ctx, questMapCountSQL).Scan(&ms.questN)
	ms.dungErr = q.QueryRow(ctx, dungeonEntranceCountSQL).Scan(&ms.dungN)
	return ms
}

func buildMediaMapCell(kind string, positive bool, layerReason, layerEvidence string, facts oracle2.CoverageFacts, ms mapSQLFacts) Cell {
	layerMissing := Cell{Status: "missing", Reason: layerReason, Evidence: layerEvidence}
	switch kind {
	case "zone":
		n := facts.ZoneUIMapAreas
		if positive && n > 0 {
			return Cell{Status: "ok", Evidence: fmt.Sprintf("%s areas with a UiMapAssignment in serving layer", render.FormatInt(n))}
		}
		if positive {
			return Cell{Status: "missing", Reason: "no qualifying map data in the serving layer", Evidence: fmt.Sprintf("qualifying rows: %s", render.FormatInt(n))}
		}
		return layerMissing
	case "npc", "object":
		if !positive {
			return layerMissing
		}
		label := "NPC"
		if kind == "object" {
			label = "object"
		}
		if ms.active {
			qual, total, qerr := ms.npcQual, ms.npcTotal, ms.npcErr
			if kind == "object" {
				qual, total, qerr = ms.objQual, ms.objTotal, ms.objErr
			}
			switch {
			case qerr != nil:
				return Cell{Status: "missing", Reason: fmt.Sprintf("%s_spawn map count query failed", kind), Evidence: qerr.Error()}
			case qual > 0:
				return Cell{
					Status: "ok",
					Evidence: fmt.Sprintf("%s of %s %s_spawn point rows (world:questie) carry verified 0-100%% zone points on a zone with uimap_id; maps render on %s record pages",
						render.FormatInt(qual), render.FormatInt(total), kind, label),
				}
			default:
				return Cell{
					Status:   "missing",
					Reason:   fmt.Sprintf("no %s_spawn point rows (world:questie) with 0-100%% points on a zone uimap_id", kind),
					Evidence: fmt.Sprintf("qualifying %s_spawn rows: 0 (of %s world:questie point rows)", kind, render.FormatInt(total)),
				}
			}
		}
		// Fallback when the Querier supplies no SQL interface (unit-test stubs).
		n := facts.NPCSpawnRows
		if kind == "object" {
			n = facts.ObjectSpawnRows
		}
		if n > 0 {
			return Cell{Status: "ok", Evidence: fmt.Sprintf("%s %s spawn rows reported in coverage facts; maps render on %s record pages", render.FormatInt(n), kind, label)}
		}
		return Cell{Status: "missing", Reason: "no qualifying map data in the serving layer", Evidence: "qualifying rows: 0"}
	case "quest":
		if !positive {
			return layerMissing
		}
		if ms.active {
			switch {
			case ms.questErr != nil:
				return Cell{Status: "missing", Reason: "quest giver/finisher map count query failed", Evidence: ms.questErr.Error()}
			case ms.questN > 0:
				return Cell{
					Status:   "ok",
					Evidence: fmt.Sprintf("Quest giver/finisher maps live on quest pages (verified world:questie NPC points); %s quests with a positionable giver/finisher NPC", render.FormatInt(ms.questN)),
				}
			default:
				return Cell{Status: "missing", Reason: "no quests with a positionable giver/finisher NPC on zone uimap_id", Evidence: "positionable giver/finisher quests: 0 (world:questie)"}
			}
		}
		return Cell{Status: "ok", Evidence: "Quest giver/finisher maps render on quest pages with verified world:questie NPC points (/map-art)"}
	case "dungeon":
		if !positive {
			return layerMissing
		}
		if ms.active {
			switch {
			case ms.dungErr != nil:
				return Cell{Status: "missing", Reason: "dungeon entrance map count query failed", Evidence: ms.dungErr.Error()}
			case ms.dungN > 0:
				return Cell{
					Status:   "ok",
					Evidence: fmt.Sprintf("Entrance map (exterior zone art) live on %s dungeons; interior floor maps not yet surfaced", render.FormatInt(ms.dungN)),
				}
			default:
				return Cell{Status: "missing", Reason: "no dungeons with recorded entrance coordinates on zone art", Evidence: "dungeons with entrance coords: 0; interior floor maps not yet surfaced"}
			}
		}
		return Cell{Status: "ok", Evidence: "Entrance map (exterior zone art) renders on dungeon record pages (annot:cjber); interior floor maps not yet surfaced"}
	case "item":
		if !positive {
			return layerMissing
		}
		return Cell{
			Status: "ok",
			Evidence: "Item source maps live on item pages for NPC sources with positioned coordinates " +
				"(1,794/1,979 NPC-sourced items have >=1 source NPC with world:questie points; measured 2026-12-26 layer census on build 1.60.1.71619); " +
				"items with 0 positioned sources show an honest note + Sources table",
		}
	case "spell":
		if !positive {
			return layerMissing
		}
		return Cell{
			Status: "ok",
			Evidence: "Spell trainer maps live on spell pages with positioned trainers " +
				"(12/15 recorded trainer NPCs have world:questie spawns; measured 2026-12-26 layer census on build 1.60.1.71619); " +
				"honest note shown when 0 positioned trainers",
		}
	default:
		return Cell{Status: "n-a", Evidence: "no map facet on this kind; map media applies to zone/npc/object/quest/dungeon/item/spell"}
	}
}

func cellState(c Cell) string {
	if c.Status == "ok" {
		return "ok"
	}
	if c.Status == "missing" {
		return "missing"
	}
	if c.Disposition == "held_pending_slice" {
		return "held_pending_slice"
	}
	if c.Disposition == "by_design" {
		return "by_design"
	}
	return "missing"
}

// BuildReport assembles the coverage matrix from statement-model facts without
// an attached SQL pool (unit-test entry point).
func BuildReport(facts oracle2.CoverageFacts) Report {
	return buildReport(context.Background(), facts, nil)
}

// BuildReportWithQuerier assembles the coverage matrix, using optional live map
// count SQL when q implements mapSQLQuerier (as *pgxpool.Pool does).
func BuildReportWithQuerier(ctx context.Context, facts oracle2.CoverageFacts, q Querier) Report {
	var sqlQ mapSQLQuerier
	if q != nil {
		sqlQ, _ = q.(mapSQLQuerier)
	}
	return buildReport(ctx, facts, sqlQ)
}

// BuildReportWithPool is the production entry point shared by /coverage and
// /api/v1/coverage: the pgx pool supplies the live map-count SQL the page uses.
func BuildReportWithPool(ctx context.Context, facts oracle2.CoverageFacts, pool *pgxpool.Pool) Report {
	var sqlQ mapSQLQuerier
	if pool != nil {
		sqlQ = pool
		ctx = platform.WithPool(ctx, pool)
	}
	return buildReport(ctx, facts, sqlQ)
}

func buildReport(ctx context.Context, facts oracle2.CoverageFacts, sqlQ mapSQLQuerier) Report {
	var ms mapSQLFacts
	if sqlQ != nil {
		ms = queryMapSQLFacts(ctx, sqlQ)
	}
	rep := Report{
		Build:          facts.TargetBuild,
		RetrievedAt:    facts.RetrievedAt,
		StatementCount: facts.StatementCount,
		Counts:         make(map[string]string, len(kinds)),
		Matrix:         make(map[string]map[string]Cell, len(kinds)),
		StateCounts:    map[string]int{"ok": 0, "missing": 0, "held_pending_slice": 0, "by_design": 0},
		StateLabels:    stateLabel,
	}
	// Surface the current data-release pin (id + created_at) so the page is not
	// anchored to the older per-row statements.retrieved_at column alone. The
	// release index is optional: unattached/unreadable leaves the fields empty
	// and the page keeps printing what the serving DB reports.
	if path := strings.TrimSpace(oracle2.ResolveReleaseIndexPath()); path != "" {
		if rels, err := oracle2.LoadReleaseIndex(path); err == nil {
			if cur := oracle2.CurrentRelease(rels); cur != nil {
				rep.ReleaseID = cur.ID
				rep.ReleaseCreatedAt = cur.CreatedAt
			}
		}
	}
	// Computed once per report build, never inside the kind loop.
	iconsEnabled := iconsSidecarAvailable()

	layerReason := func(kind string, count int64, present bool) (string, string) {
		if !present {
			return "serving layer/table unavailable in this deployment", "count unavailable"
		}
		if count == 0 {
			return "serving layer present but returns 0 rows (empty, not absent)", "0 rows"
		}
		return "", fmt.Sprintf("%s rows in serving layer", render.FormatInt(count))
	}

	for _, kind := range kinds {
		count, present := facts.Kinds[kind]
		if present {
			rep.Counts[kind] = render.FormatInt(count)
		} else {
			rep.Counts[kind] = "0"
		}
		positive := present && count > 0
		named := facts.Named[kind] > 0
		reason, evidence := layerReason(kind, count, present)
		rt := routePaths[kind]
		cells := map[string]Cell{}

		cells["nav"] = Cell{
			Status:   "ok",
			Evidence: fmt.Sprintf("%s reachable in %d click(s) from /", rt.Browse, navDepth[kind]),
		}
		for _, surface := range []string{"search_api", "search_tab"} {
			switch {
			case positive && named:
				cells[surface] = Cell{Status: "ok", Evidence: evidence}
			case positive:
				cells[surface] = Cell{
					Status:   "missing",
					Reason:   "no named record in the serving layer to find",
					Evidence: "named rows: 0",
				}
			default:
				cells[surface] = Cell{Status: "missing", Reason: reason, Evidence: evidence}
			}
		}
		if positive {
			cells["browse"] = Cell{Status: "ok", Evidence: evidence}
			cells["record"] = Cell{Status: "ok", Evidence: evidence}
			cells["record_api"] = Cell{Status: "ok", Evidence: fmt.Sprintf("%s dispatched; %s", rt.API, evidence)}
		} else {
			cells["browse"] = Cell{Status: "missing", Reason: reason, Evidence: evidence}
			cells["record"] = Cell{Status: "missing", Reason: reason, Evidence: evidence}
			cells["record_api"] = Cell{Status: "missing", Reason: reason, Evidence: evidence}
		}

		// media_icon
		if mediaScope["media_icon"][kind] {
			if kind == "npc" {
				portrait, family, union, artifactOK := records.NPCIconArtifactCountsWithPool(ctx, platform.PoolFromContext(ctx))
				switch {
				case positive && iconsEnabled && artifactOK && union > 0:
					cells["media_icon"] = Cell{
						Status: "ok",
						Evidence: fmt.Sprintf("NPC icon Slice A shipped: %s NPCs carry an icon (%s portrait, %s family) from PG npc_icons sidecar (origin derived-npc-icons-eglink); /npcs list tiles + additive /api/v1/npcs/{id} media; %s hold no icon (API icon_tier: none, no placeholder tile rendered); icons sidecar serving configured",
							render.FormatInt(int64(union)), render.FormatInt(int64(portrait)), render.FormatInt(int64(family)), render.FormatInt(count-int64(union))),
					}
				case positive && artifactOK && union > 0:
					cells["media_icon"] = Cell{
						Status:   "missing",
						Reason:   "icon data present but icons sidecar directory missing or empty (no <id>.png files found)",
						Evidence: fmt.Sprintf("NPC icon Slice A artifact: %s/%s NPCs (%s portrait, %s family)", render.FormatInt(int64(union)), render.FormatInt(count), render.FormatInt(int64(portrait)), render.FormatInt(int64(family))),
					}
				case positive:
					cells["media_icon"] = Cell{
						Status:   "missing",
						Reason:   "NPC icon PG sidecar rows unavailable or invalid in PostgreSQL",
						Evidence: "qualifying NPC icons: 0",
					}
				default:
					cells["media_icon"] = Cell{Status: "missing", Reason: reason, Evidence: evidence}
				}
			} else {
				var n int64
				label := ""
				column := "IconFileDataID"
				switch kind {
				case "spell":
					n = facts.IconSpells
					label = "SpellMisc rows with SpellIconFileDataID > 0"
					column = "SpellIconFileDataID"
				case "item_set":
					n = facts.IconItemSets
					label = "item sets with a member-item icon"
					column = "Item.IconFileDataID"
				default:
					n = facts.IconItems
					label = "Item rows with IconFileDataID > 0"
				}
				switch {
				case positive && iconsEnabled && n > 0:
					cells["media_icon"] = Cell{Status: "ok", Evidence: fmt.Sprintf("%s %s; icon statements present; icons sidecar serving configured", render.FormatInt(n), label)}
				case positive && n > 0:
					cells["media_icon"] = Cell{
						Status:   "missing",
						Reason:   "icon data present but icons sidecar directory missing or empty (no <id>.png files found)",
						Evidence: fmt.Sprintf("%s %s", render.FormatInt(n), label),
					}
				case positive:
					cells["media_icon"] = Cell{
						Status:   "missing",
						Reason:   fmt.Sprintf("no %s row with %s > 0", kind, column),
						Evidence: fmt.Sprintf("qualifying rows: %s", render.FormatInt(n)),
					}
				default:
					cells["media_icon"] = Cell{Status: "missing", Reason: reason, Evidence: evidence}
				}
			}
		} else {
			cells["media_icon"] = Cell{Status: "n-a", Evidence: "icon facet is item/spell/item_set/npc-only in this deployment"}
		}

		// media_map
		if mediaScope["media_map"][kind] {
			cells["media_map"] = buildMediaMapCell(kind, positive, reason, evidence, facts, ms)
		} else {
			cells["media_map"] = Cell{Status: "n-a", Evidence: "no map facet on this kind; map media applies to zone/npc/object/quest/dungeon/item/spell"}
		}

		// media_model: live manifest-backed when --models-dir is wired, missing otherwise.
		ms := models.Summary()
		if mediaScope["media_model"][kind] {
			if positive && ms.Wired {
				mapped := ms.MappedItems
				if kind == "npc" {
					mapped = ms.MappedNPCs
				}
				cells["media_model"] = Cell{
					Status:   "ok",
					Evidence: fmt.Sprintf("%s exported in %s sidecar (%s %ss mapped in manifest; subset, install-wide check pending)", render.FormatInt(int64(ms.Exported)), ms.Build, render.FormatInt(int64(mapped)), kind),
				}
			} else if positive {
				cells["media_model"] = Cell{
					Status:   "missing",
					Reason:   "model sidecar not configured",
					Evidence: "exported records: 0",
				}
			} else {
				cells["media_model"] = Cell{Status: "missing", Reason: reason, Evidence: evidence}
			}
		} else {
			cells["media_model"] = Cell{Status: "n-a", Evidence: "model facet is item/npc-only in this slice"}
		}

		// media_tooltip
		if mediaScope["media_tooltip"][kind] {
			if positive {
				cells["media_tooltip"] = Cell{Status: "ok", Evidence: fmt.Sprintf("record template renders tooltip-hero card for %s", kind)}
			} else {
				cells["media_tooltip"] = Cell{Status: "missing", Reason: reason, Evidence: evidence}
			}
		} else {
			cells["media_tooltip"] = Cell{Status: "n-a", Evidence: "tooltip facet is item/spell-only here"}
		}

		for _, s := range surfaces {
			c := cells[s]
			ref := kind + "." + s
			if c.Status == "ok" {
				c.Disposition, c.Slice = "", ""
			} else if c.Status == "n-a" {
				if d, ok := gapCells[ref]; ok {
					c.Status, c.Reason, c.Evidence, c.Disposition, c.Slice = "missing", d.Reason, d.Evidence, "data_absent", ""
				} else if d, ok := heldCells[ref]; ok {
					c.Reason, c.Evidence, c.Disposition, c.Slice = d.Reason, d.Evidence, "held_pending_slice", d.Slice
				} else if d, ok := byDesignCells[ref]; ok {
					c.Reason, c.Evidence, c.Disposition, c.Slice = d.Reason, d.Evidence, "by_design", ""
				} else {
					c.Disposition, c.Slice = "data_absent", ""
				}
			} else {
				c.Disposition, c.Slice = "data_absent", ""
			}
			cells[s] = c
		}
		rep.Matrix[kind] = cells
	}

	for _, kind := range kinds {
		for _, s := range surfaces {
			c := rep.Matrix[kind][s]
			state := cellState(c)
			rep.StateCounts[state]++
			row := NonOKRow{
				Ref:      kind + "." + s,
				State:    state,
				Label:    stateLabel[state],
				Detail:   c.Reason,
				Evidence: c.Evidence,
			}
			switch state {
			case "missing":
				rep.MissingRows = append(rep.MissingRows, row)
			case "held_pending_slice":
				rep.HeldRows = append(rep.HeldRows, row)
			case "by_design":
				rep.DesignRows = append(rep.DesignRows, row)
			}
		}
	}

	for _, s := range surfaces {
		ok := 0
		for _, kind := range kinds {
			if rep.Matrix[kind][s].Status == "ok" {
				ok++
			}
		}
		rep.OKBySurface = append(rep.OKBySurface, KV{Key: s, Value: fmt.Sprintf("%d/%d ok", ok, len(kinds))})
	}
	for _, s := range surfaces {
		rep.Definitions = append(rep.Definitions, KV{Key: surfaceLabels[s], Value: definitions[s]})
	}

	// Serving layers.
	layerState := func(ok bool) string {
		if ok {
			return "available"
		}
		return "not_wired"
	}
	if iconsEnabled {
		rep.Layers = append(rep.Layers, KV{"icons_sidecar", layerState(true)})
	} else {
		rep.Layers = append(rep.Layers, KV{"icons_sidecar", layerState(false)})
	}
	rep.Layers = append([]KV{
		{"statement_model_pg", "available"},
		{"model_sidecar", layerState(models.Configured())},
	}, rep.Layers...)

	// Gaps registry read from PG sidecar pg_coverage_gaps (Vault provenance).
	rep.GapEntries = loadGapEntries(ctx)
	counts := map[string]int64{
		"total":           int64(len(rep.GapEntries)),
		"open":            0,
		"tool_limitation": 0,
		"accepted":        0,
	}
	for _, g := range rep.GapEntries {
		switch g.Status {
		case "open":
			counts["open"]++
		case "tool-limitation":
			counts["tool_limitation"]++
		case "accepted":
			counts["accepted"]++
		}
	}
	for _, def := range gapCounterDefs {
		rep.GapCounterRows = append(rep.GapCounterRows, GapCounterRow{Name: def.Key, Count: render.FormatInt(counts[def.Key]), Definition: def.Value})
	}
	rep.TypeAccordions = buildTypeAccordions(rep)
	return rep
}

// JSONReport returns the machine-readable coverage report. It carries the same
// matrix cells, counts, definitions, states and release pin the /coverage page
// renders so the HTML page and /api/v1/coverage cannot drift apart.
func (rep Report) JSONReport() map[string]any {
	counts := make(map[string]string, len(kinds))
	for _, k := range kinds {
		counts[k] = rep.Counts[k]
	}
	defs := make(map[string]string, len(rep.Definitions))
	for _, kv := range rep.Definitions {
		defs[kv.Key] = kv.Value
	}
	okBySurface := make(map[string]string, len(rep.OKBySurface))
	for _, kv := range rep.OKBySurface {
		okBySurface[kv.Key] = kv.Value
	}
	layers := make(map[string]string, len(rep.Layers))
	for _, kv := range rep.Layers {
		layers[kv.Key] = kv.Value
	}
	missing := make([]string, 0, len(rep.MissingRows))
	for _, r := range rep.MissingRows {
		missing = append(missing, r.Ref)
	}
	held := make([]string, 0, len(rep.HeldRows))
	for _, r := range rep.HeldRows {
		held = append(held, r.Ref)
	}
	design := make([]string, 0, len(rep.DesignRows))
	for _, r := range rep.DesignRows {
		design = append(design, r.Ref)
	}
	gapCounts := make(map[string]string, len(rep.GapCounterRows))
	gapDefs := make(map[string]string, len(rep.GapCounterRows))
	for _, row := range rep.GapCounterRows {
		gapCounts[row.Name] = row.Count
		gapDefs[row.Name] = row.Definition
	}
	gapEntries := make([]map[string]any, 0, len(rep.GapEntries))
	for _, g := range rep.GapEntries {
		gapEntries = append(gapEntries, map[string]any{
			"id": g.ID, "title": g.Title, "layer": g.Layer, "scope": g.Scope, "status": g.Status,
		})
	}
	release := map[string]any{}
	if rep.ReleaseID != "" {
		release["id"] = rep.ReleaseID
		release["created_at"] = rep.ReleaseCreatedAt
	}
	return map[string]any{
		"build":          map[string]any{"version": rep.Build},
		"release":        release,
		"retrieved_at":   rep.RetrievedAt,
		"statements":     rep.StatementCount,
		"counts":         counts,
		"matrix":         rep.Matrix,
		"surfaces":       surfaces,
		"surface_labels": surfaceLabels,
		"definitions":    defs,
		"state_counts":   rep.StateCounts,
		"ok_by_surface":  okBySurface,
		"missing":        missing,
		"n_a_held":       held,
		"n_a_by_design":  design,
		"layers":         layers,
		"gaps": map[string]any{
			"counts":              gapCounts,
			"counter_definitions": gapDefs,
			"entries":             gapEntries,
		},
	}
}

func handleCoverage(w http.ResponseWriter, r *http.Request) {
	var (
		facts oracle2.CoverageFacts
		err   error
		sqlQ  mapSQLQuerier
	)
	if q, ok := getQuerier(r.Context()); ok {
		facts, err = q.QueryCoverageFacts(r.Context())
		// Optional local SQL capability via type assertion: stubs without it
		// fall back to facts; SQL-capable fakes exercise the live query path.
		sqlQ, _ = q.(mapSQLQuerier)
	} else {
		pool := platform.PoolFromContext(r.Context())
		if pool == nil {
			http.Error(w, "database pool not configured", http.StatusServiceUnavailable)
			return
		}
		facts, err = oracle2.QueryCoverageFacts(r.Context(), pool)
		sqlQ = pool
	}
	if err != nil {
		http.Error(w, "database error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	report := buildReport(r.Context(), facts, sqlQ)
	pageMeta := render.PageMeta{
		Title:          "Coverage",
		Build:          facts.TargetBuild,
		StatementCount: facts.StatementCount,
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := CoveragePage(pageMeta, report).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}

func handleModelsCoverage(w http.ResponseWriter, r *http.Request) {
	pageMeta := render.PageMeta{Title: "Model coverage"}
	ms := models.Summary()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := ModelsCoveragePage(pageMeta, ms).Render(r.Context(), w); err != nil {
		http.Error(w, "render error: "+err.Error(), http.StatusInternalServerError)
	}
}
