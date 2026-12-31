package layerindex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pgRareQuerier is the production RareQuerier backed strictly by PostgreSQL.
type pgRareQuerier struct{ pool *pgxpool.Pool }

func (s pgRareQuerier) BuildMeta(ctx context.Context) (oracle2.BuildMeta, error) {
	return oracle2.QueryBuildMeta(ctx, s.pool)
}

const rareListedCTEs = `
WITH listed AS (
    SELECT DISTINCT entity_id
      FROM public.statements
     WHERE kind = 'npc_rare'
       AND property = 'status'
       AND value_json = '"listed"'
), npc_f AS (
    SELECT entity_id,
           MAX(CASE WHEN property = 'name' THEN value_json #>> '{}' END) AS name,
           MAX(CASE WHEN property = 'level' THEN value_json::text END) AS level_json,
           MAX(CASE WHEN property = 'zone' THEN value_json #>> '{}' END) AS zone_id
      FROM public.v_field_provenance
     WHERE kind = 'npc'
       AND property IN ('name', 'level', 'zone')
     GROUP BY entity_id
), sp AS (
    SELECT entity_id,
           MAX(CASE WHEN jsonb_typeof(value_json) = 'array' THEN jsonb_array_length(value_json) ELSE 0 END)::int AS point_count
      FROM public.v_field_provenance
     WHERE kind = 'npc_spawn'
       AND property = 'points'
     GROUP BY entity_id
)`

const rareListJoins = `
FROM listed l
LEFT JOIN npc_f f ON f.entity_id = l.entity_id
LEFT JOIN public.v_field_provenance zn
  ON zn.kind = 'zone' AND zn.property = 'name' AND zn.entity_id = NULLIF(f.zone_id, '0')
LEFT JOIN sp ON sp.entity_id = l.entity_id`

const rareListWhere = `
 WHERE ($1 = '' OR COALESCE(f.name, '') ILIKE '%' || $1 || '%' ESCAPE '\')
   AND ($2 = '' OR COALESCE(f.zone_id, '') = $2)`

func (s pgRareQuerier) RareList(ctx context.Context, q, zone string, page, pageSize int) ([]RareListRow, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = rarePageSize
	}
	q = strings.TrimSpace(q)
	if q != "" {
		q = escapeLikeWildcards(q)
	}
	zone = strings.TrimSpace(zone)

	var total int64
	countSQL := rareListedCTEs + "\nSELECT count(*)::bigint" + rareListJoins + rareListWhere
	if err := s.pool.QueryRow(ctx, countSQL, q, zone).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count listed rares: %w", err)
	}

	rowsSQL := rareListedCTEs + `
SELECT l.entity_id::bigint,
       COALESCE(f.name, ''),
       COALESCE(f.level_json, '[]'),
       COALESCE(zn.value_json #>> '{}', ''),
       COALESCE(sp.point_count, 0)` + rareListJoins + rareListWhere + `
 ORDER BY l.entity_id::bigint ASC
 LIMIT $3 OFFSET $4`
	rows, err := s.pool.Query(ctx, rowsSQL, q, zone, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("query listed rares: %w", err)
	}
	defer rows.Close()

	out := make([]RareListRow, 0, pageSize)
	for rows.Next() {
		var id int64
		var name, levelJSON, zoneName string
		var cnt int
		if err := rows.Scan(&id, &name, &levelJSON, &zoneName, &cnt); err != nil {
			return nil, 0, fmt.Errorf("scan listed rare: %w", err)
		}
		lo, hi, ok := rareParseLevelJSON(levelJSON)
		out = append(out, RareListRow{
			ID:         id,
			Name:       name,
			LevelMin:   lo,
			LevelMax:   hi,
			HasLevel:   ok,
			ZoneName:   zoneName,
			SpawnCount: cnt,
		})
	}
	return out, total, rows.Err()
}

func (s pgRareQuerier) RareZoneOptions(ctx context.Context) ([]RareZoneOption, error) {
	rows, err := s.pool.Query(ctx, `
SELECT z.entity_id, z.value_json #>> '{}', count(DISTINCT l.entity_id)::bigint
  FROM (SELECT DISTINCT entity_id
          FROM public.statements
         WHERE kind = 'npc_rare' AND property = 'status' AND value_json = '"listed"') l
  JOIN public.v_field_provenance nz
    ON nz.kind = 'npc' AND nz.property = 'zone' AND nz.entity_id = l.entity_id
  JOIN public.v_field_provenance z
    ON z.kind = 'zone' AND z.property = 'name' AND z.entity_id = (nz.value_json #>> '{}')
 WHERE (nz.value_json #>> '{}') <> '0'
 GROUP BY z.entity_id, z.value_json #>> '{}'
 ORDER BY (z.value_json #>> '{}') ASC`)
	if err != nil {
		return nil, fmt.Errorf("query rare zone options: %w", err)
	}
	defer rows.Close()
	var out []RareZoneOption
	for rows.Next() {
		var opt RareZoneOption
		if err := rows.Scan(&opt.ID, &opt.Name, &opt.Count); err != nil {
			return nil, fmt.Errorf("scan rare zone option: %w", err)
		}
		out = append(out, opt)
	}
	return out, rows.Err()
}

func (s pgRareQuerier) rareFieldRow(ctx context.Context, kind, entityID, property string) (oracle2.FieldRow, bool, error) {
	var r oracle2.FieldRow
	err := s.pool.QueryRow(ctx, `
SELECT kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(target_build, ''), statement_count, COALESCE(all_statements, '')
  FROM public.v_field_provenance
 WHERE kind = $1 AND entity_id = $2 AND property = $3`,
		kind, entityID, property).Scan(
		&r.Kind, &r.EntityID, &r.Property, &r.ValueJSON, &r.Rank, &r.Layer,
		&r.Source, &r.TargetBuild, &r.StatementCount, &r.AllStatements)
	if errors.Is(err, pgx.ErrNoRows) {
		return oracle2.FieldRow{}, false, nil
	}
	if err != nil {
		return oracle2.FieldRow{}, false, fmt.Errorf("query %s.%s for %s: %w", kind, property, entityID, err)
	}
	return r, true, nil
}

func (s pgRareQuerier) RareDetail(ctx context.Context, id int64) (*RareDetailData, error) {
	idStr := strconv.FormatInt(id, 10)
	st, ok, err := s.rareFieldRow(ctx, "npc_rare", idStr, "status")
	if err != nil || !ok {
		return nil, err
	}
	var statusVal string
	if err := json.Unmarshal([]byte(st.ValueJSON), &statusVal); err != nil || statusVal != "listed" {
		return nil, nil
	}

	d := &RareDetailData{ID: id, StatusProv: st, HasStatusProv: true}
	nameRow, hasName, err := s.rareFieldRow(ctx, "npc", idStr, "name")
	if err != nil {
		return nil, err
	}
	if hasName {
		_ = json.Unmarshal([]byte(nameRow.ValueJSON), &d.Name)
	}
	lvlRow, hasLvl, err := s.rareFieldRow(ctx, "npc", idStr, "level")
	if err != nil {
		return nil, err
	}
	if hasLvl {
		d.LevelProv = lvlRow
		d.HasLevelProv = true
		d.LevelMin, d.LevelMax, d.HasLevel = rareParseLevelJSON(lvlRow.ValueJSON)
	}
	subRow, hasSub, err := s.rareFieldRow(ctx, "npc", idStr, "subname")
	if err != nil {
		return nil, err
	}
	if hasSub {
		_ = json.Unmarshal([]byte(subRow.ValueJSON), &d.Subname)
		d.HasSubname = strings.TrimSpace(d.Subname) != ""
	}
	zoneRow, hasZone, err := s.rareFieldRow(ctx, "npc", idStr, "zone")
	if err != nil {
		return nil, err
	}
	if hasZone {
		var zraw interface{}
		_ = json.Unmarshal([]byte(zoneRow.ValueJSON), &zraw)
		switch v := zraw.(type) {
		case string:
			d.ZoneID = v
		case float64:
			d.ZoneID = strconv.FormatInt(int64(v), 10)
		}
	}

	ptRow, hasPts, err := s.rareFieldRow(ctx, "npc_spawn", idStr, "points")
	if err != nil {
		return nil, err
	}
	if hasPts {
		pts, err := rareDecodePoints(ptRow.ValueJSON)
		if err != nil {
			return nil, err
		}
		if len(pts) > 0 {
			d.Points = pts
			d.SpawnProv = ptRow
			d.HasSpawnProv = true
		}
	}
	// The Area column displays npc_spawn.points[].map. Resolve those IDs
	// directly in the same zone namespace as the NPC's own zone field.
	zoneIDs := map[string]struct{}{d.ZoneID: {}}
	for _, point := range d.Points {
		zoneIDs[strconv.FormatInt(point.Map, 10)] = struct{}{}
	}
	delete(zoneIDs, "")
	delete(zoneIDs, "0")
	if len(zoneIDs) == 0 {
		return d, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}'
  FROM public.v_field_provenance
 WHERE kind = 'zone' AND property = 'name'
   AND entity_id = ANY($1::text[]) AND jsonb_typeof(value_json) = 'string'`, slices.Collect(maps.Keys(zoneIDs)))
	if err != nil {
		return nil, fmt.Errorf("query rare zone names: %w", err)
	}
	defer rows.Close()
	zoneNames := make(map[string]string, len(zoneIDs))
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan rare zone name: %w", err)
		}
		zoneNames[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read rare zone names: %w", err)
	}
	d.ZoneName = zoneNames[d.ZoneID]
	for i, point := range d.Points {
		d.Points[i].AreaZoneName = zoneNames[strconv.FormatInt(point.Map, 10)]
	}
	return d, nil
}

func rareDecodePoints(raw string) ([]RarePoint, error) {
	type rawPt struct {
		X   float64  `json:"x"`
		Y   float64  `json:"y"`
		Z   *float64 `json:"z"`
		Map int64    `json:"map"`
	}
	var decode func(string) ([]rawPt, error)
	decode = func(s string) ([]rawPt, error) {
		var direct []rawPt
		if err := json.Unmarshal([]byte(s), &direct); err == nil {
			return direct, nil
		}
		var inner string
		if err := json.Unmarshal([]byte(s), &inner); err == nil {
			return decode(inner)
		}
		return nil, fmt.Errorf("decode spawn points")
	}
	rp, err := decode(raw)
	if err != nil {
		return nil, err
	}
	out := make([]RarePoint, 0, len(rp))
	for _, p := range rp {
		out = append(out, RarePoint{X: p.X, Y: p.Y, Z: p.Z, Map: p.Map})
	}
	return out, nil
}
