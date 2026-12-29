package oracle2

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// This file holds the statement-model queries for the S4-B kind surfaces:
// zones, coverage, reputation, item sets, and dungeons. Surfaces never
// hand-write SQL; everything here reads public.entities and
// public.v_field_provenance (the PG statement model).

// ---------------------------------------------------------------------------
// shared helpers (unique-prefixed to stay collision-free with sibling files)
// ---------------------------------------------------------------------------

func sbJSONString(raw string) string {
	s, _ := DecodeJSONString(raw)
	return s
}

func sbOptInt(raw string) *int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return &v
	}
	return nil
}

func sbDecodeArray[T any](raw string) ([]T, bool) {
	if raw == "" || raw == "null" {
		return nil, false
	}
	var direct []T
	if err := json.Unmarshal([]byte(raw), &direct); err == nil {
		return direct, true
	}
	var inner string
	if err := json.Unmarshal([]byte(raw), &inner); err == nil {
		if err := json.Unmarshal([]byte(inner), &direct); err == nil {
			return direct, true
		}
	}
	return nil, false
}

func sbEscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// sbNormalizePage clamps pagination inputs to the house defaults.
func sbNormalizePage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

// ---------------------------------------------------------------------------
// Zones
// ---------------------------------------------------------------------------

// ZoneLevelRange is the structured level_range statement (zone kind) or the
// compact "min-max" text of the zone_level kind.
type ZoneLevelRange struct {
	Min          *int64 `json:"min"`
	Max          *int64 `json:"max"`
	Tier         string `json:"tier"`
	Label        string `json:"label"`
	Method       string `json:"method"`
	Formula      string `json:"formula"`
	Derivation   string `json:"derivation"`
	Attribution  string `json:"attribution"`
	SourceBuild  string `json:"source_build"`
	RulesVersion string `json:"rules_version"`
}

// ZoneBrowseOptions holds distinct filter values derived from zone statements.
type ZoneBrowseOptions struct {
	States     []string
	Continents []int64
}

// ZoneBrowseFilter holds parsed URL filters for the /zones browse page.
type ZoneBrowseFilter struct {
	Query     string
	State     string
	Continent string
	Page      int
	PageSize  int
}

// ZoneBrowseRow is one zone row on the browse page.
type ZoneBrowseRow struct {
	ID          string
	Name        string
	State       string
	UIMapID     *int64
	UIMapName   string
	ContinentID *int64
	MinLevel    *int64
	MaxLevel    *int64
	LevelTier   string
}

// ZoneBrowseResult holds one page of zone browse results.
type ZoneBrowseResult struct {
	Rows     []ZoneBrowseRow
	Total    int64
	Page     int
	PageSize int
}

// ZoneQuestRow is one quest recorded in a zone (quest.zone statement).
type ZoneQuestRow struct {
	ID    string
	Title string
	Level *int64
}

// ZoneDungeonRef is a dungeon entry decoded from a zone's dungeons statement.
type ZoneDungeonRef struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	InstanceType string `json:"instance_type"`
}

// ZonePin is one map pin on a zone's map (dungeon entrances, vendor
// positions — the coordinate-bearing statements in the model). XPct/YPct are
// percentages of the UiMap layer (0-100).
type ZonePin struct {
	Kind   string
	ID     string
	Name   string
	XPct   float64
	YPct   float64
	Source string
}

// ZoneDetail holds everything the /zones/{id} page renders.
type ZoneDetail struct {
	ID               string
	Name             string
	State            string
	Fields           []FieldRow
	Statements       []StatementRow
	UIMapID          *int64
	UIMapName        string
	LevelRange       *ZoneLevelRange
	LevelRangeText   string
	LevelRangeSource string // "zone" or "zone_level" or ""
	Quests           []ZoneQuestRow
	QuestTotal       int64
	Dungeons         []ZoneDungeonRef
	Pins             []ZonePin
}

func parseZoneLevelRangeJSON(raw string) *ZoneLevelRange {
	if raw == "" || raw == "null" {
		return nil
	}
	lr := &ZoneLevelRange{}
	if err := json.Unmarshal([]byte(raw), lr); err != nil {
		return nil
	}
	if lr.Min == nil && lr.Max == nil && lr.Label == "" && lr.Tier == "" {
		return nil
	}
	return lr
}

func parseZoneLevelText(text string) (min, max *int64) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}
	parts := strings.SplitN(text, "-", 2)
	if len(parts) != 2 {
		return nil, nil
	}
	lo, err1 := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
	hi, err2 := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
	if err1 != nil || err2 != nil {
		return nil, nil
	}
	return &lo, &hi
}

// QueryZoneBrowseOptions returns distinct states and continents for the zones
// browse filters.
func QueryZoneBrowseOptions(ctx context.Context, pool *pgxpool.Pool) (ZoneBrowseOptions, error) {
	var opts ZoneBrowseOptions
	rows, err := pool.Query(ctx, `
SELECT DISTINCT COALESCE(value_json #>> '{}', '')
  FROM public.v_field_provenance
 WHERE kind = 'zone' AND property = 'state' AND COALESCE(value_json #>> '{}', '') <> ''
 ORDER BY 1`)
	if err != nil {
		return opts, fmt.Errorf("query zone states: %w", err)
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			rows.Close()
			return opts, fmt.Errorf("scan zone state: %w", err)
		}
		opts.States = append(opts.States, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return opts, fmt.Errorf("iterate zone states: %w", err)
	}

	rows, err = pool.Query(ctx, `
SELECT DISTINCT (value_json #>> '{}')::bigint
  FROM public.v_field_provenance
 WHERE kind = 'zone' AND property = 'continent_id'
   AND (value_json #>> '{}') ~ '^-?[0-9]+$'
 ORDER BY 1`)
	if err != nil {
		return opts, fmt.Errorf("query zone continents: %w", err)
	}
	for rows.Next() {
		var c int64
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			return opts, fmt.Errorf("scan zone continent: %w", err)
		}
		opts.Continents = append(opts.Continents, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return opts, fmt.Errorf("iterate zone continents: %w", err)
	}
	return opts, nil
}

// QueryZonesBrowse returns filtered, paginated zone rows from the statement model.
func QueryZonesBrowse(ctx context.Context, pool *pgxpool.Pool, f ZoneBrowseFilter) (ZoneBrowseResult, error) {
	f.Page, f.PageSize = sbNormalizePage(f.Page, f.PageSize)

	where := []string{"e.kind = 'zone'"}
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, fmt.Sprintf("COALESCE(n.value_json #>> '{}', '') ILIKE %s ESCAPE '\\'", addArg("%"+sbEscapeLike(q)+"%")))
	}
	if f.State != "" {
		where = append(where, fmt.Sprintf("COALESCE(st.value_json #>> '{}', '') = %s", addArg(f.State)))
	}
	if f.Continent != "" {
		where = append(where, fmt.Sprintf("COALESCE(ct.value_json #>> '{}', '') = %s", addArg(f.Continent)))
	}

	fromWhere := `FROM public.entities e
  LEFT JOIN public.v_field_provenance n ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'
  LEFT JOIN public.v_field_provenance st ON st.kind = e.kind AND st.entity_id = e.id AND st.property = 'state'
  LEFT JOIN public.v_field_provenance ui ON ui.kind = e.kind AND ui.entity_id = e.id AND ui.property = 'uimap_id'
  LEFT JOIN public.v_field_provenance un ON un.kind = e.kind AND un.entity_id = e.id AND un.property = 'uimap_name'
  LEFT JOIN public.v_field_provenance ct ON ct.kind = e.kind AND ct.entity_id = e.id AND ct.property = 'continent_id'
  LEFT JOIN public.v_field_provenance lr ON lr.kind = e.kind AND lr.entity_id = e.id AND lr.property = 'level_range'
  LEFT JOIN public.v_field_provenance zl ON zl.kind = 'zone_level' AND zl.entity_id = e.id AND zl.property = 'level_range'`
	whereTail := ` WHERE ` + strings.Join(where, " AND ")

	var total int64
	if err := pool.QueryRow(ctx, "SELECT COUNT(*)::bigint "+fromWhere+whereTail, args...).Scan(&total); err != nil {
		return ZoneBrowseResult{}, fmt.Errorf("count zones browse: %w", err)
	}

	limitPH := addArg(f.PageSize)
	offsetPH := addArg((f.Page - 1) * f.PageSize)
	// QA-91 RED-2: real map-backed zones first; UNUSED/test rows and rows
	// without a UiMap assignment sort after them, and duplicate-name copies
	// after the first occurrence. The raw total is unchanged.
	nameExpr := "COALESCE(n.value_json #>> '{}', '')"
	zoneDeprio := "(" + BrowseNameDeprioritizedSQL("zone", nameExpr) + " OR COALESCE(st.value_json #>> '{}', '') <> 'ok')"
	zoneOcc := BrowseNameOccurrenceNumberSQL(nameExpr, "e.id")
	listSQL := fmt.Sprintf(`
SELECT e.id,
       COALESCE(n.value_json #>> '{}', ''),
       COALESCE(st.value_json #>> '{}', ''),
       COALESCE(ui.value_json #>> '{}', ''),
       COALESCE(un.value_json #>> '{}', ''),
       COALESCE(ct.value_json #>> '{}', ''),
       COALESCE(lr.value_json::text, ''),
       COALESCE(zl.value_json #>> '{}', '')
%s
 ORDER BY (%s = '') ASC,
          %s ASC,
          (%s > 1) ASC,
          lower(%s) ASC,
          (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC,
          e.id ASC
 LIMIT %s OFFSET %s`, fromWhere+whereTail, nameExpr, zoneDeprio, zoneOcc, nameExpr, limitPH, offsetPH)

	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return ZoneBrowseResult{}, fmt.Errorf("query zones browse: %w", err)
	}
	defer rows.Close()

	var out []ZoneBrowseRow
	for rows.Next() {
		var id, name, state, uimapStr, uimapName, contStr, lrJSON, zlText string
		if err := rows.Scan(&id, &name, &state, &uimapStr, &uimapName, &contStr, &lrJSON, &zlText); err != nil {
			return ZoneBrowseResult{}, fmt.Errorf("scan zones browse: %w", err)
		}
		row := ZoneBrowseRow{
			ID:          id,
			Name:        name,
			State:       state,
			UIMapID:     sbOptInt(uimapStr),
			UIMapName:   uimapName,
			ContinentID: sbOptInt(contStr),
		}
		if lr := parseZoneLevelRangeJSON(lrJSON); lr != nil {
			row.MinLevel, row.MaxLevel, row.LevelTier = lr.Min, lr.Max, lr.Tier
		} else if zlText != "" {
			row.MinLevel, row.MaxLevel = parseZoneLevelText(zlText)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return ZoneBrowseResult{}, fmt.Errorf("iterate zones browse: %w", err)
	}
	return ZoneBrowseResult{Rows: out, Total: total, Page: f.Page, PageSize: f.PageSize}, nil
}

func scanZoneQuestRow(row interface{ Scan(...any) error }) (ZoneQuestRow, error) {
	var quest ZoneQuestRow
	// The LEFT JOIN can miss when a quest has no level statement.
	var level *string
	if err := row.Scan(&quest.ID, &quest.Title, &level); err != nil {
		return ZoneQuestRow{}, err
	}
	if level != nil {
		quest.Level = sbOptInt(*level)
	}
	return quest, nil
}

// QueryZoneDetail loads the statement-backed /zones/{id} record, its quests,
// its dungeon refs, and coordinate-bearing pins. Returns (nil, nil) when the
// zone entity does not exist.
func QueryZoneDetail(ctx context.Context, pool *pgxpool.Pool, id string) (*ZoneDetail, error) {
	exists, err := QueryEntityExists(ctx, pool, "zone", id)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	fields, err := QueryFieldProvenance(ctx, pool, "zone", id)
	if err != nil {
		return nil, err
	}
	stmts, err := QueryEntityStatements(ctx, pool, "zone", id)
	if err != nil {
		return nil, err
	}
	det := &ZoneDetail{ID: id, Fields: fields, Statements: stmts}
	for _, r := range fields {
		switch r.Property {
		case "name":
			det.Name = sbJSONString(r.ValueJSON)
		case "state":
			det.State = sbJSONString(r.ValueJSON)
		case "uimap_id":
			det.UIMapID = sbOptInt(sbJSONString(r.ValueJSON))
		case "uimap_name":
			det.UIMapName = sbJSONString(r.ValueJSON)
		case "level_range":
			if lr := parseZoneLevelRangeJSON(r.ValueJSON); lr != nil {
				det.LevelRange = lr
				det.LevelRangeSource = "zone"
			}
		case "dungeons":
			if arr, ok := sbDecodeArray[ZoneDungeonRef](r.ValueJSON); ok {
				det.Dungeons = arr
			}
		}
	}
	// zone_level kind carries the compact "min-max" level range for 93 zones;
	// it is the fallback when the zone statement has no level_range object.
	zlRows, err := QueryFieldProvenance(ctx, pool, "zone_level", id)
	if err != nil {
		return nil, err
	}
	for _, r := range zlRows {
		if r.Property == "level_range" {
			det.LevelRangeText = sbJSONString(r.ValueJSON)
			if det.LevelRange == nil && det.LevelRangeText != "" {
				det.LevelRangeSource = "zone_level"
			}
		}
	}

	// Quests recorded in this zone.
	qRows, err := pool.Query(ctx, `
SELECT q.entity_id,
       COALESCE(t.value_json #>> '{}', ''),
       lv.value_json #>> '{}'
  FROM public.v_field_provenance q
  LEFT JOIN public.v_field_provenance t
    ON t.kind = 'quest' AND t.entity_id = q.entity_id AND t.property = 'title'
  LEFT JOIN public.v_field_provenance lv
    ON lv.kind = 'quest' AND lv.entity_id = q.entity_id AND lv.property = 'level'
 WHERE q.kind = 'quest' AND q.property = 'zone'
   AND (q.value_json #>> '{}') = $1
 ORDER BY (CASE WHEN lv.value_json #>> '{}' ~ '^[0-9]+$' THEN (lv.value_json #>> '{}')::int ELSE 9999 END) ASC,
          lower(COALESCE(t.value_json #>> '{}', '')) ASC,
          (CASE WHEN q.entity_id ~ '^[0-9]+$' THEN q.entity_id::bigint ELSE 0 END) ASC`, id)
	if err != nil {
		return nil, fmt.Errorf("query zone quests: %w", err)
	}
	for qRows.Next() {
		quest, err := scanZoneQuestRow(qRows)
		if err != nil {
			qRows.Close()
			return nil, fmt.Errorf("scan zone quest: %w", err)
		}
		det.Quests = append(det.Quests, quest)
	}
	qRows.Close()
	if err := qRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate zone quests: %w", err)
	}
	det.QuestTotal = int64(len(det.Quests))

	// Pins: the statement model's coordinate-bearing records that sit on this
	// zone's UiMap — dungeon entrances and vendor positions. No spawn layer is
	// carried by the statement model, so pin layers are limited to these two.
	if det.UIMapID != nil {
		uimap := strconv.FormatInt(*det.UIMapID, 10)

		entRows, err := pool.Query(ctx, `
SELECT d.entity_id,
       COALESCE(n.value_json #>> '{}', ''),
       d.value_json::text
  FROM public.v_field_provenance d
  LEFT JOIN public.v_field_provenance n
    ON n.kind = 'dungeon' AND n.entity_id = d.entity_id AND n.property = 'name'
 WHERE d.kind = 'dungeon' AND d.property = 'entrance'
   AND (d.value_json ->> 'ui_map') = $1
 ORDER BY (CASE WHEN d.entity_id ~ '^[0-9]+$' THEN d.entity_id::bigint ELSE 0 END) ASC`, uimap)
		if err != nil {
			return nil, fmt.Errorf("query zone dungeon pins: %w", err)
		}
		for entRows.Next() {
			var did, name, raw string
			if err := entRows.Scan(&did, &name, &raw); err != nil {
				entRows.Close()
				return nil, fmt.Errorf("scan dungeon pin: %w", err)
			}
			var ent struct {
				X     *float64 `json:"x"`
				Y     *float64 `json:"y"`
				UIMap *int64   `json:"ui_map"`
			}
			if json.Unmarshal([]byte(raw), &ent) == nil && ent.X != nil && ent.Y != nil {
				det.Pins = append(det.Pins, ZonePin{
					Kind:   "dungeon",
					ID:     did,
					Name:   name,
					XPct:   *ent.X * 100,
					YPct:   *ent.Y * 100,
					Source: "dungeon.entrance",
				})
			}
		}
		entRows.Close()
		if err := entRows.Err(); err != nil {
			return nil, fmt.Errorf("iterate dungeon pins: %w", err)
		}

		// Vendor ui_map membership is served by the indexed entity_positions
		// projection (same winning positions array rows); the full value_json
		// array is still returned so Go pin filtering stays byte-identical.
		// Dungeon entrance above is a 25-row scalar lookup served by the
		// field_provenance_mat (property, kind) index without array unnesting.
		venRows, err := pool.Query(ctx, `
SELECT v.entity_id,
       COALESCE(n.value_json #>> '{}', ''),
       COALESCE(`+jsonbArrayExpr("v.value_json")+`::text, '[]')
  FROM public.v_field_provenance v
  LEFT JOIN public.v_field_provenance n
    ON n.kind = 'vendor' AND n.entity_id = v.entity_id AND n.property = 'name'
 WHERE v.kind = 'vendor' AND v.property = 'positions'
   AND EXISTS (
     SELECT 1 FROM public.entity_positions ep
      WHERE ep.kind = 'vendor' AND ep.entity_id = v.entity_id
        AND ep.ui_map = $1::bigint
   )
 ORDER BY (CASE WHEN v.entity_id ~ '^[0-9]+$' THEN v.entity_id::bigint ELSE 0 END) ASC`, *det.UIMapID)
		if err != nil {
			return nil, fmt.Errorf("query zone vendor pins: %w", err)
		}
		for venRows.Next() {
			var vid, name, raw string
			if err := venRows.Scan(&vid, &name, &raw); err != nil {
				venRows.Close()
				return nil, fmt.Errorf("scan vendor pin: %w", err)
			}
			var positions []struct {
				UIMap *int64   `json:"ui_map"`
				MapX  *float64 `json:"map_x"`
				MapY  *float64 `json:"map_y"`
			}
			if json.Unmarshal([]byte(raw), &positions) == nil {
				for _, p := range positions {
					if p.UIMap == nil || p.MapX == nil || p.MapY == nil {
						continue
					}
					if strconv.FormatInt(*p.UIMap, 10) != uimap {
						continue
					}
					det.Pins = append(det.Pins, ZonePin{
						Kind:   "vendor",
						ID:     vid,
						Name:   name,
						XPct:   *p.MapX * 100,
						YPct:   *p.MapY * 100,
						Source: "vendor.positions",
					})
				}
			}
		}
		venRows.Close()
		if err := venRows.Err(); err != nil {
			return nil, fmt.Errorf("iterate vendor pins: %w", err)
		}
	}
	return det, nil
}

// ---------------------------------------------------------------------------
// Coverage facts
// ---------------------------------------------------------------------------

// CoverageFacts holds live counts from the statement model for the coverage
// matrix. Counts map every coverage kind to its entity count; Named holds the
// rows with a non-empty name/title.
type CoverageFacts struct {
	Kinds           map[string]int64
	Named           map[string]int64
	IconItems       int64
	IconSpells      int64
	IconItemSets    int64
	ZoneUIMapAreas  int64
	NPCSpawnRows    int64
	ObjectSpawnRows int64
	TargetBuild     string
	StatementCount  int64
	RetrievedAt     string
	EntitiesTotal   int64
}

// CoverageKinds is the kind list the coverage matrix reports.
var CoverageKinds = []string{
	"item", "spell", "quest", "npc", "object", "zone", "dungeon",
	"item_set", "faction", "reputation",
}

// QueryCoverageFacts computes the coverage matrix inputs from the PG statement model.
func QueryCoverageFacts(ctx context.Context, pool *pgxpool.Pool) (CoverageFacts, error) {
	facts := CoverageFacts{
		Kinds: make(map[string]int64),
		Named: make(map[string]int64),
	}
	rows, err := pool.Query(ctx, `
SELECT kind, count(*)::bigint
  FROM public.entities
 WHERE kind = ANY($1)
 GROUP BY kind`, CoverageKinds)
	if err != nil {
		return facts, fmt.Errorf("coverage entity counts: %w", err)
	}
	for rows.Next() {
		var kind string
		var n int64
		if err := rows.Scan(&kind, &n); err != nil {
			rows.Close()
			return facts, fmt.Errorf("scan coverage count: %w", err)
		}
		facts.Kinds[kind] = n
		facts.EntitiesTotal += n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return facts, fmt.Errorf("iterate coverage counts: %w", err)
	}

	rows, err = pool.Query(ctx, `
SELECT e.kind, count(*)::bigint
  FROM public.entities e
  JOIN public.v_field_provenance n
    ON n.kind = e.kind AND n.entity_id = e.id
   AND n.property = CASE WHEN e.kind = 'quest' THEN 'title' ELSE 'name' END
 WHERE e.kind = ANY($1)
   AND COALESCE(n.value_json #>> '{}', '') <> ''
 GROUP BY e.kind`, CoverageKinds)
	if err != nil {
		return facts, fmt.Errorf("coverage named counts: %w", err)
	}
	for rows.Next() {
		var kind string
		var n int64
		if err := rows.Scan(&kind, &n); err != nil {
			rows.Close()
			return facts, fmt.Errorf("scan coverage named count: %w", err)
		}
		facts.Named[kind] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return facts, fmt.Errorf("iterate coverage named counts: %w", err)
	}

	countProp := func(kind, prop string) (int64, error) {
		var n int64
		err := pool.QueryRow(ctx, `
SELECT count(DISTINCT entity_id)::bigint
  FROM public.v_field_provenance
 WHERE kind = $1 AND property = $2
   AND (value_json #>> '{}') ~ '^[0-9]+$'
   AND (value_json #>> '{}')::bigint > 0`, kind, prop).Scan(&n)
		if err != nil {
			return 0, fmt.Errorf("coverage %s.%s count: %w", kind, prop, err)
		}
		return n, nil
	}
	if facts.IconItems, err = countProp("item", "icon_id"); err != nil {
		return facts, err
	}
	if facts.IconSpells, err = countProp("spell", "icon_id"); err != nil {
		return facts, err
	}
	if facts.IconItemSets, err = countProp("item_set", "icon_id"); err != nil {
		return facts, err
	}
	if facts.ZoneUIMapAreas, err = countProp("zone", "uimap_id"); err != nil {
		return facts, err
	}
	// The statement model carries no spawn coordinate property; these read 0
	// honestly (the query stays so a future spawn statement is picked up).
	if err := pool.QueryRow(ctx, `
SELECT count(DISTINCT entity_id)::bigint FROM public.v_field_provenance
 WHERE kind = 'npc' AND property = 'spawns'`).Scan(&facts.NPCSpawnRows); err != nil {
		return facts, fmt.Errorf("coverage npc spawn rows: %w", err)
	}
	if err := pool.QueryRow(ctx, `
SELECT count(DISTINCT entity_id)::bigint FROM public.v_field_provenance
 WHERE kind = 'object' AND property = 'spawns'`).Scan(&facts.ObjectSpawnRows); err != nil {
		return facts, fmt.Errorf("coverage object spawn rows: %w", err)
	}

	err = pool.QueryRow(ctx, `
SELECT COALESCE(MAX(target_build), ''), COUNT(*)::bigint, COALESCE(MAX(COALESCE(retrieved_at::text, '')), '')
  FROM public.statements`).Scan(&facts.TargetBuild, &facts.StatementCount, &facts.RetrievedAt)
	if err != nil {
		return facts, fmt.Errorf("coverage build meta: %w", err)
	}
	return facts, nil
}

// ---------------------------------------------------------------------------
// Reputation (faction overview + per-faction page)
// ---------------------------------------------------------------------------

// FactionRow is one row of the /reputation overview list.
type FactionRow struct {
	ID                 int64
	Name               string
	Expansion          *int64
	DescriptionState   string
	ReputationIndex    *int64
	ParentID           int64
	ParentName         string
	RepQuestCount      int64
	RepPairCount       int64
	ConflictQuestCount int64
	InternalTemplate   bool
}

// ReputationOverviewFilter holds parsed URL filters for /reputation.
type ReputationOverviewFilter struct {
	Query     string
	Expansion string
	Page      int
	PageSize  int
}

// ReputationOverview is the /reputation overview dataset.
type ReputationOverview struct {
	Factions         []FactionRow
	TotalFactions    int64
	TotalRepQuests   int64
	ExpansionOptions []int64
	Page             int
	PageSize         int
}

// FactionTemplateGroup is one FactionTemplate row decoded from faction.template_groups.
type FactionTemplateGroup struct {
	TemplateID   *int64  `json:"template_id"`
	FactionGroup int64   `json:"faction_group"`
	GroupName    *string `json:"group_name"`
	Resolved     bool    `json:"resolved"`
}

// FactionItemLink is one item linked to a faction (ItemSparse.MinFactionID).
type FactionItemLink struct {
	ID   int64   `json:"id"`
	Name *string `json:"name"`
}

// RepQuestRow is one reputation-reward quest for a faction.
type RepQuestRow struct {
	ID       int64   `json:"id"`
	Title    string  `json:"title"`
	Level    *int64  `json:"level"`
	Amount   float64 `json:"amount"`
	ZoneID   *int64  `json:"zone_id"`
	ZoneName string  `json:"-"`
	Conflict bool    `json:"conflict"`
	InClient bool    `json:"in_client"`
}

// FactionDetail is the /factions/{id} dataset.
type FactionDetail struct {
	ID                 int64
	Name               string
	Fields             []FieldRow
	Statements         []StatementRow
	Description        string
	DescriptionState   string
	Expansion          *int64
	FriendshipRepID    *int64
	RenownFactionID    *int64
	ParagonFactionID   *int64
	ReputationIndex    *int64
	ParentID           int64
	ParentName         string
	ParentExists       bool
	TemplateRows       int64
	ItemLinkRows       int64
	RepQuestCount      int64
	RepPairCount       int64
	ConflictQuestCount int64
	InternalTemplate   bool
	TemplateGroups     []FactionTemplateGroup
	ItemLinks          []FactionItemLink
	Quests             []RepQuestRow
	QuestTotal         int64
}

// QueryReputationOverview returns the paginated faction list plus global counts.
func QueryReputationOverview(ctx context.Context, pool *pgxpool.Pool, f ReputationOverviewFilter) (ReputationOverview, error) {
	f.Page, f.PageSize = sbNormalizePage(f.Page, f.PageSize)
	out := ReputationOverview{Page: f.Page, PageSize: f.PageSize}

	// Expansion filter options.
	exRows, err := pool.Query(ctx, `
SELECT DISTINCT (value_json #>> '{}')::bigint
  FROM public.v_field_provenance
 WHERE kind = 'faction' AND property = 'expansion'
   AND (value_json #>> '{}') ~ '^-?[0-9]+$'
 ORDER BY 1`)
	if err != nil {
		return out, fmt.Errorf("query faction expansions: %w", err)
	}
	for exRows.Next() {
		var v int64
		if err := exRows.Scan(&v); err != nil {
			exRows.Close()
			return out, fmt.Errorf("scan faction expansion: %w", err)
		}
		out.ExpansionOptions = append(out.ExpansionOptions, v)
	}
	exRows.Close()
	if err := exRows.Err(); err != nil {
		return out, fmt.Errorf("iterate faction expansions: %w", err)
	}

	where := []string{"e.kind = 'faction'"}
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, fmt.Sprintf("COALESCE(n.value_json #>> '{}', '') ILIKE %s ESCAPE '\\'", addArg("%"+sbEscapeLike(q)+"%")))
	}
	if f.Expansion != "" {
		where = append(where, fmt.Sprintf("COALESCE(ex.value_json #>> '{}', '') = %s", addArg(f.Expansion)))
	}
	fromWhere := `FROM public.entities e
  LEFT JOIN public.v_field_provenance n ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'
  LEFT JOIN public.v_field_provenance ex ON ex.kind = e.kind AND ex.entity_id = e.id AND ex.property = 'expansion'
 LEFT JOIN public.v_field_provenance ds ON ds.kind = e.kind AND ds.entity_id = e.id AND ds.property = 'description_state'
 LEFT JOIN public.v_field_provenance ri ON ri.kind = e.kind AND ri.entity_id = e.id AND ri.property = 'reputation_index'
 LEFT JOIN public.v_field_provenance pi ON pi.kind = e.kind AND pi.entity_id = e.id AND pi.property = 'parent_id'
 LEFT JOIN public.v_field_provenance pn ON pn.kind = e.kind AND pn.entity_id = e.id AND pn.property = 'parent_name'
 LEFT JOIN public.v_field_provenance rq ON rq.kind = e.kind AND rq.entity_id = e.id AND rq.property = 'rep_quest_count'
 LEFT JOIN public.v_field_provenance rp ON rp.kind = e.kind AND rp.entity_id = e.id AND rp.property = 'rep_pair_count'
 LEFT JOIN public.v_field_provenance cq ON cq.kind = e.kind AND cq.entity_id = e.id AND cq.property = 'conflict_quest_count'
 LEFT JOIN public.v_field_provenance it ON it.kind = e.kind AND it.entity_id = e.id AND it.property = 'internal_template'`
	whereTail := ` WHERE ` + strings.Join(where, " AND ")

	if err := pool.QueryRow(ctx, "SELECT COUNT(*)::bigint "+fromWhere+whereTail, args...).Scan(&out.TotalFactions); err != nil {
		return out, fmt.Errorf("count factions: %w", err)
	}
	// Global count of quests carrying a reputation-reward list.
	if err := pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = 'reputation_rewards'`).Scan(&out.TotalRepQuests); err != nil {
		return out, fmt.Errorf("count rep quests: %w", err)
	}

	limitPH := addArg(f.PageSize)
	offsetPH := addArg((f.Page - 1) * f.PageSize)
	// QA-91 RED-2: real named factions first; version-prefixed dev rows and
	// test/placeholder rows sort after them, and duplicate-name copies after
	// the first occurrence. The raw total is unchanged.
	factionName := "COALESCE(n.value_json #>> '{}', '')"
	factionOcc := BrowseNameOccurrenceNumberSQL(factionName, "e.id")
	listSQL := fmt.Sprintf(`
SELECT e.id,
       COALESCE(n.value_json #>> '{}', ''),
       ex.value_json #>> '{}',
       COALESCE(ds.value_json #>> '{}', ''),
       ri.value_json #>> '{}',
       COALESCE(pi.value_json #>> '{}', '0'),
       COALESCE(pn.value_json #>> '{}', ''),
       COALESCE(rq.value_json #>> '{}', '0'),
       COALESCE(rp.value_json #>> '{}', '0'),
       COALESCE(cq.value_json #>> '{}', '0'),
       COALESCE(it.value_json::text, 'false')
%s
 ORDER BY (%s = '') ASC,
          %s ASC,
          (%s > 1) ASC,
          lower(%s) ASC,
          (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC
 LIMIT %s OFFSET %s`, fromWhere+whereTail, factionName, BrowseNameDeprioritizedSQL("faction", factionName), factionOcc, factionName, limitPH, offsetPH)

	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return out, fmt.Errorf("query factions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, exStr, descState, riStr, parentStr, parentName, rqStr, rpStr, cqStr, internalStr string
		if err := rows.Scan(&id, &name, &exStr, &descState, &riStr, &parentStr, &parentName, &rqStr, &rpStr, &cqStr, &internalStr); err != nil {
			return out, fmt.Errorf("scan faction row: %w", err)
		}
		fid, _ := strconv.ParseInt(id, 10, 64)
		row := FactionRow{
			ID:               fid,
			Name:             name,
			Expansion:        sbOptInt(exStr),
			DescriptionState: descState,
			ReputationIndex:  sbOptInt(riStr),
			ParentName:       parentName,
			InternalTemplate: strings.TrimSpace(internalStr) == "true",
		}
		if p := sbOptInt(parentStr); p != nil {
			row.ParentID = *p
		}
		if v := sbOptInt(rqStr); v != nil {
			row.RepQuestCount = *v
		}
		if v := sbOptInt(rpStr); v != nil {
			row.RepPairCount = *v
		}
		if v := sbOptInt(cqStr); v != nil {
			row.ConflictQuestCount = *v
		}
		out.Factions = append(out.Factions, row)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate faction rows: %w", err)
	}
	return out, nil
}

// QueryFactionDetail loads the /factions/{id} dataset from faction +
// reputation statements. Returns (nil, nil) when the faction entity is absent.
func QueryFactionDetail(ctx context.Context, pool *pgxpool.Pool, id string) (*FactionDetail, error) {
	exists, err := QueryEntityExists(ctx, pool, "faction", id)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	fields, err := QueryFieldProvenance(ctx, pool, "faction", id)
	if err != nil {
		return nil, err
	}
	stmts, err := QueryEntityStatements(ctx, pool, "faction", id)
	if err != nil {
		return nil, err
	}
	fid, _ := strconv.ParseInt(id, 10, 64)
	det := &FactionDetail{ID: fid, Fields: fields, Statements: stmts}
	for _, r := range fields {
		switch r.Property {
		case "name":
			det.Name = sbJSONString(r.ValueJSON)
		case "description":
			det.Description = sbJSONString(r.ValueJSON)
		case "description_state":
			det.DescriptionState = sbJSONString(r.ValueJSON)
		case "expansion":
			det.Expansion = sbOptInt(sbJSONString(r.ValueJSON))
		case "friendship_rep_id":
			det.FriendshipRepID = sbOptInt(sbJSONString(r.ValueJSON))
		case "renown_faction_id":
			det.RenownFactionID = sbOptInt(sbJSONString(r.ValueJSON))
		case "paragon_faction_id":
			det.ParagonFactionID = sbOptInt(sbJSONString(r.ValueJSON))
		case "reputation_index":
			det.ReputationIndex = sbOptInt(sbJSONString(r.ValueJSON))
		case "parent_id":
			if v := sbOptInt(sbJSONString(r.ValueJSON)); v != nil {
				det.ParentID = *v
			}
		case "parent_name":
			det.ParentName = sbJSONString(r.ValueJSON)
		case "template_rows":
			if v := sbOptInt(sbJSONString(r.ValueJSON)); v != nil {
				det.TemplateRows = *v
			}
		case "item_link_rows":
			if v := sbOptInt(sbJSONString(r.ValueJSON)); v != nil {
				det.ItemLinkRows = *v
			}
		case "rep_quest_count":
			if v := sbOptInt(sbJSONString(r.ValueJSON)); v != nil {
				det.RepQuestCount = *v
			}
		case "rep_pair_count":
			if v := sbOptInt(sbJSONString(r.ValueJSON)); v != nil {
				det.RepPairCount = *v
			}
		case "conflict_quest_count":
			if v := sbOptInt(sbJSONString(r.ValueJSON)); v != nil {
				det.ConflictQuestCount = *v
			}
		case "internal_template":
			det.InternalTemplate = strings.TrimSpace(r.ValueJSON) == "true"
		case "template_groups":
			if arr, ok := sbDecodeArray[FactionTemplateGroup](r.ValueJSON); ok {
				det.TemplateGroups = arr
			}
		case "item_links":
			if arr, ok := sbDecodeArray[FactionItemLink](r.ValueJSON); ok {
				det.ItemLinks = arr
			}
		}
	}
	if det.DescriptionState == "" {
		if det.Description == "" {
			det.DescriptionState = "missing"
		} else {
			det.DescriptionState = "present"
		}
	}
	if det.ParentID != 0 {
		parentID := strconv.FormatInt(det.ParentID, 10)
		if ok, err := QueryEntityExists(ctx, pool, "faction", parentID); err == nil {
			det.ParentExists = ok
		}
	}

	// Reputation-reward quests for this faction live on the reputation kind.
	repRows, err := QueryFieldProvenance(ctx, pool, "reputation", id)
	if err != nil {
		return nil, err
	}
	for _, r := range repRows {
		if r.Property != "rep_quests" {
			continue
		}
		quests, ok := sbDecodeArray[RepQuestRow](r.ValueJSON)
		if !ok {
			continue
		}
		zoneIDs := make(map[int64]bool)
		for i := range quests {
			if quests[i].ZoneID != nil {
				zoneIDs[*quests[i].ZoneID] = true
			}
		}
		if len(zoneIDs) > 0 {
			idStrs := make([]string, 0, len(zoneIDs))
			for zid := range zoneIDs {
				idStrs = append(idStrs, strconv.FormatInt(zid, 10))
			}
			zRows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}'
  FROM public.v_field_provenance
 WHERE kind = 'zone' AND property = 'name' AND entity_id = ANY($1)`, idStrs)
			if err != nil {
				return nil, fmt.Errorf("resolve quest zone names: %w", err)
			}
			names := make(map[int64]string)
			for zRows.Next() {
				var zid, name string
				if err := zRows.Scan(&zid, &name); err != nil {
					zRows.Close()
					return nil, fmt.Errorf("scan quest zone name: %w", err)
				}
				if n, err := strconv.ParseInt(zid, 10, 64); err == nil {
					names[n] = name
				}
			}
			zRows.Close()
			if err := zRows.Err(); err != nil {
				return nil, fmt.Errorf("iterate quest zone names: %w", err)
			}
			for i := range quests {
				if quests[i].ZoneID != nil {
					quests[i].ZoneName = names[*quests[i].ZoneID]
				}
			}
		}
		det.Quests = quests
		det.QuestTotal = int64(len(quests))
	}
	return det, nil
}

// ---------------------------------------------------------------------------
// Item sets (browse only — detail reads QueryItemSetRecord in kinds_a.go)
// ---------------------------------------------------------------------------

// ItemSetBrowseFilter holds parsed URL filters for /item-sets.
type ItemSetBrowseFilter struct {
	Query    string
	Skill    string
	Page     int
	PageSize int
}

// ItemSetBrowseRow is one row on the /item-sets browse page.
type ItemSetBrowseRow struct {
	ID            string
	Name          string
	MemberCount   int64
	IconID        *int64
	RequiredSkill *int64
}

// ItemSetBrowseResult holds one page of item-set browse rows plus skill options.
type ItemSetBrowseResult struct {
	Rows         []ItemSetBrowseRow
	Total        int64
	Page         int
	PageSize     int
	SkillOptions []int64
}

// QueryItemSetsBrowse returns filtered, paginated item sets from the statement model.
func QueryItemSetsBrowse(ctx context.Context, pool *pgxpool.Pool, f ItemSetBrowseFilter) (ItemSetBrowseResult, error) {
	f.Page, f.PageSize = sbNormalizePage(f.Page, f.PageSize)
	out := ItemSetBrowseResult{Page: f.Page, PageSize: f.PageSize}

	skRows, err := pool.Query(ctx, `
SELECT DISTINCT (value_json #>> '{}')::bigint
  FROM public.v_field_provenance
 WHERE kind = 'item_set' AND property = 'required_skill'
   AND (value_json #>> '{}') ~ '^[0-9]+$'
 ORDER BY 1`)
	if err != nil {
		return out, fmt.Errorf("query item_set skills: %w", err)
	}
	for skRows.Next() {
		var v int64
		if err := skRows.Scan(&v); err != nil {
			skRows.Close()
			return out, fmt.Errorf("scan item_set skill: %w", err)
		}
		out.SkillOptions = append(out.SkillOptions, v)
	}
	skRows.Close()
	if err := skRows.Err(); err != nil {
		return out, fmt.Errorf("iterate item_set skills: %w", err)
	}

	where := []string{"e.kind = 'item_set'"}
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, fmt.Sprintf("COALESCE(n.value_json #>> '{}', '') ILIKE %s ESCAPE '\\'", addArg("%"+sbEscapeLike(q)+"%")))
	}
	if f.Skill != "" {
		where = append(where, fmt.Sprintf("COALESCE(sk.value_json #>> '{}', '') = %s", addArg(f.Skill)))
	}
	fromWhere := `FROM public.entities e
  LEFT JOIN public.v_field_provenance n ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'
  LEFT JOIN public.v_field_provenance sk ON sk.kind = e.kind AND sk.entity_id = e.id AND sk.property = 'required_skill' LEFT JOIN public.v_field_provenance mem ON mem.kind = e.kind AND mem.entity_id = e.id AND mem.property = 'members'
 LEFT JOIN public.v_field_provenance ic ON ic.kind = e.kind AND ic.entity_id = e.id AND ic.property = 'icon_id'`
	whereTail := ` WHERE ` + strings.Join(where, " AND ")

	if err := pool.QueryRow(ctx, "SELECT COUNT(*)::bigint "+fromWhere+whereTail, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("count item_sets: %w", err)
	}
	limitPH := addArg(f.PageSize)
	offsetPH := addArg((f.Page - 1) * f.PageSize)
	listSQL := fmt.Sprintf(`
SELECT e.id,
       COALESCE(n.value_json #>> '{}', ''),
       COALESCE(jsonb_array_length(`+jsonbArrayExpr("mem.value_json")+`), 0),
       COALESCE(ic.value_json #>> '{}', ''),
       sk.value_json #>> '{}'
%s

 ORDER BY (COALESCE(n.value_json #>> '{}', '') = '') ASC,
          lower(COALESCE(n.value_json #>> '{}', '')) ASC,
          (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC
 LIMIT %s OFFSET %s`, fromWhere+whereTail, limitPH, offsetPH)

	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return out, fmt.Errorf("query item_sets: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, icStr, skStr string
		var memberCount int64
		if err := rows.Scan(&id, &name, &memberCount, &icStr, &skStr); err != nil {
			return out, fmt.Errorf("scan item_set row: %w", err)
		}
		out.Rows = append(out.Rows, ItemSetBrowseRow{
			ID:            id,
			Name:          name,
			MemberCount:   memberCount,
			IconID:        sbOptInt(icStr),
			RequiredSkill: sbOptInt(skStr),
		})
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate item_set rows: %w", err)
	}
	return out, nil
}

// ---------------------------------------------------------------------------
// Dungeons (browse only — detail reads QueryDungeonRecord in kinds_c.go)
// ---------------------------------------------------------------------------

// DungeonBrowseFilter holds parsed URL filters for /dungeons.
type DungeonBrowseFilter struct {
	Query    string
	Type     string
	Page     int
	PageSize int
}

// DungeonBrowseRow is one row on the /dungeons browse page.
type DungeonBrowseRow struct {
	ID             string
	Name           string
	InstanceType   string
	EncounterCount *int64
	MinLevel       *int64
	MaxLevel       *int64
	ZoneID         *int64
	ZoneName       string
}

// DungeonBrowseResult holds one page of dungeon rows plus type options.
type DungeonBrowseResult struct {
	Rows        []DungeonBrowseRow
	Total       int64
	Page        int
	PageSize    int
	TypeOptions []string
}

// QueryDungeonsBrowse returns filtered, paginated dungeon rows from the statement model.
func QueryDungeonsBrowse(ctx context.Context, pool *pgxpool.Pool, f DungeonBrowseFilter) (DungeonBrowseResult, error) {
	f.Page, f.PageSize = sbNormalizePage(f.Page, f.PageSize)
	out := DungeonBrowseResult{Page: f.Page, PageSize: f.PageSize}

	tRows, err := pool.Query(ctx, `
SELECT DISTINCT value_json #>> '{}'
  FROM public.v_field_provenance
 WHERE kind = 'dungeon' AND property = 'instance_type'
   AND COALESCE(value_json #>> '{}', '') <> ''
 ORDER BY 1`)
	if err != nil {
		return out, fmt.Errorf("query dungeon types: %w", err)
	}
	for tRows.Next() {
		var v string
		if err := tRows.Scan(&v); err != nil {
			tRows.Close()
			return out, fmt.Errorf("scan dungeon type: %w", err)
		}
		out.TypeOptions = append(out.TypeOptions, v)
	}
	tRows.Close()
	if err := tRows.Err(); err != nil {
		return out, fmt.Errorf("iterate dungeon types: %w", err)
	}

	where := []string{"e.kind = 'dungeon'"}
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, fmt.Sprintf("COALESCE(n.value_json #>> '{}', '') ILIKE %s ESCAPE '\\'", addArg("%"+sbEscapeLike(q)+"%")))
	}
	if f.Type != "" {
		where = append(where, fmt.Sprintf("COALESCE(it.value_json #>> '{}', '') = %s", addArg(f.Type)))
	}
	fromWhere := `FROM public.entities e
  LEFT JOIN public.v_field_provenance n ON n.kind = e.kind AND n.entity_id = e.id AND n.property = 'name'
  LEFT JOIN public.v_field_provenance it ON it.kind = e.kind AND it.entity_id = e.id AND it.property = 'instance_type' LEFT JOIN public.v_field_provenance ec ON ec.kind = e.kind AND ec.entity_id = e.id AND ec.property = 'encounter_count'
 LEFT JOIN public.v_field_provenance ml ON ml.kind = e.kind AND ml.entity_id = e.id AND ml.property = 'min_level'
 LEFT JOIN public.v_field_provenance xl ON xl.kind = e.kind AND xl.entity_id = e.id AND xl.property = 'max_level_suggestion'
 LEFT JOIN public.v_field_provenance zi ON zi.kind = e.kind AND zi.entity_id = e.id AND zi.property = 'zone_id'
 LEFT JOIN public.v_field_provenance zn ON zn.kind = e.kind AND zn.entity_id = e.id AND zn.property = 'zone_name'`
	whereTail := ` WHERE ` + strings.Join(where, " AND ")

	if err := pool.QueryRow(ctx, "SELECT COUNT(*)::bigint "+fromWhere+whereTail, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("count dungeons: %w", err)
	}
	limitPH := addArg(f.PageSize)
	offsetPH := addArg((f.Page - 1) * f.PageSize)
	listSQL := fmt.Sprintf(`
SELECT e.id,
       COALESCE(n.value_json #>> '{}', ''),
       COALESCE(it.value_json #>> '{}', ''),
       COALESCE(ec.value_json #>> '{}', ''),
       COALESCE(ml.value_json #>> '{}', ''),
       COALESCE(xl.value_json #>> '{}', ''),
       COALESCE(zi.value_json #>> '{}', ''),
       COALESCE(zn.value_json #>> '{}', '')
%s

 ORDER BY (COALESCE(n.value_json #>> '{}', '') = '') ASC,
          lower(COALESCE(n.value_json #>> '{}', '')) ASC,
          (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC
 LIMIT %s OFFSET %s`, fromWhere+whereTail, limitPH, offsetPH)

	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return out, fmt.Errorf("query dungeons: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, itype, ecStr, mlStr, xlStr, ziStr, zn string
		if err := rows.Scan(&id, &name, &itype, &ecStr, &mlStr, &xlStr, &ziStr, &zn); err != nil {
			return out, fmt.Errorf("scan dungeon row: %w", err)
		}
		out.Rows = append(out.Rows, DungeonBrowseRow{
			ID:             id,
			Name:           name,
			InstanceType:   itype,
			EncounterCount: sbOptInt(ecStr),
			MinLevel:       sbOptInt(mlStr),
			MaxLevel:       sbOptInt(xlStr),
			ZoneID:         sbOptInt(ziStr),
			ZoneName:       zn,
		})
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("iterate dungeon rows: %w", err)
	}
	return out, nil
}
