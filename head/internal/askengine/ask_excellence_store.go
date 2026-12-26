package askengine

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"

	"github.com/jackc/pgx/v5/pgxpool"
)

// This file implements the read-only PG side of optional excellenceQuerier
// methods on *Oracle2Store. It is NEVER part of the base Store interface so
// pre-existing fake stores keep satisfying Store unchanged. All queries are
// read-only SELECTs over public.v_field_provenance.

func (s *Oracle2Store) BatchEntityProps(ctx context.Context, kind string, ids []int64, props []string) (map[int64]map[string]fieldPropRow, error) {
	out := make(map[int64]map[string]fieldPropRow, len(ids))
	if len(ids) == 0 || len(props) == 0 {
		return out, nil
	}
	pool := s.excellencePool()
	if pool == nil {
		return nil, ErrLayerUnavailable
	}
	idStrs := make([]string, 0, len(ids))
	seenID := make(map[int64]bool, len(ids))
	for _, id := range ids {
		if id > 0 && !seenID[id] {
			seenID[id] = true
			idStrs = append(idStrs, strconv.FormatInt(id, 10))
		}
	}
	if len(idStrs) == 0 {
		return out, nil
	}
	rows, err := pool.Query(ctx, `
SELECT entity_id, property, value_json::text, COALESCE(layer, ''), COALESCE(target_build, ''), COALESCE(source, '')
  FROM public.v_field_provenance
 WHERE kind = $1
   AND entity_id = ANY($2)
   AND property = ANY($3)
 ORDER BY entity_id, property`, kind, idStrs, props)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var eid, prop, raw, layer, build, source string
		if err := rows.Scan(&eid, &prop, &raw, &layer, &build, &source); err != nil {
			return nil, err
		}
		id, perr := strconv.ParseInt(eid, 10, 64)
		if perr != nil {
			continue
		}
		m := out[id]
		if m == nil {
			m = make(map[string]fieldPropRow, len(props))
			out[id] = m
		}
		if _, exists := m[prop]; !exists {
			m[prop] = fieldPropRow{Value: decodeJSONAny(raw), Layer: layer, Build: build, Source: source}
		}
	}
	return out, rows.Err()
}

func (s *Oracle2Store) ExactNameEntityIDs(ctx context.Context, kind, prop, name string) ([]int64, error) {
	pool := s.excellencePool()
	if pool == nil {
		return nil, ErrLayerUnavailable
	}
	rows, err := pool.Query(ctx, `
SELECT DISTINCT entity_id
  FROM public.v_field_provenance
 WHERE kind = $1
   AND property = $2
   AND lower(btrim(value_json #>> '{}')) = lower(btrim($3))`, kind, prop, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var eid string
		if err := rows.Scan(&eid); err != nil {
			return nil, err
		}
		if id, perr := strconv.ParseInt(eid, 10, 64); perr == nil {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}

// NPCQuestRefIDs mirrors W7-A /npcs/{id} quest given/finished source SQL:
// winning v_field_provenance rows of kind='quest', property IN ('givers','finishers'),
// matched with jsonb array containment on [{"id":<npc>,"kind":"npc"}].
func (s *Oracle2Store) NPCQuestRefIDs(ctx context.Context, npcID int64, property string) ([]int64, error) {
	pool := s.excellencePool()
	if pool == nil {
		return nil, ErrLayerUnavailable
	}
	if property != "givers" && property != "finishers" {
		return nil, fmt.Errorf("unsupported npc quest relation %q", property)
	}
	needle, _ := json.Marshal([]map[string]any{{"id": npcID, "kind": "npc"}})
	rows, err := pool.Query(ctx, `
SELECT DISTINCT entity_id
  FROM public.v_field_provenance
 WHERE kind = 'quest'
   AND property = $1
   AND value_json @> $2::jsonb`, property, string(needle))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := make(map[int64]bool)
	var ids []int64
	for rows.Next() {
		var eid string
		if err := rows.Scan(&eid); err != nil {
			return nil, err
		}
		id, perr := strconv.ParseInt(eid, 10, 64)
		if perr != nil || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}

func (s *Oracle2Store) ZoneLevelRowsByName(ctx context.Context, name string) ([]zoneLevelRow, error) {
	pool := s.excellencePool()
	if pool == nil {
		return nil, ErrLayerUnavailable
	}
	rows, err := pool.Query(ctx, `
SELECT n.entity_id,
       n.value_json #>> '{}' AS name,
       r.value_json::text AS level_range_json,
       COALESCE(r.layer, '') AS layer,
       COALESCE(r.target_build, '') AS build
  FROM public.v_field_provenance n
  LEFT JOIN public.v_field_provenance r
    ON r.kind = 'zone' AND r.entity_id = n.entity_id AND r.property = 'level_range'
 WHERE n.kind = 'zone'
   AND n.property = 'name'
   AND lower(btrim(n.value_json #>> '{}')) = lower(btrim($1))`, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []zoneLevelRow
	for rows.Next() {
		var eid, zname string
		var lrRaw sql.NullString
		var layer, build string
		if err := rows.Scan(&eid, &zname, &lrRaw, &layer, &build); err != nil {
			return nil, err
		}
		id, perr := strconv.ParseInt(eid, 10, 64)
		if perr != nil {
			continue
		}
		zr := zoneLevelRow{ID: id, Name: zname, Layer: layer, Build: build}
		if lrRaw.Valid && lrRaw.String != "" {
			if m, ok := decodeJSONAny(lrRaw.String).(map[string]any); ok {
				zr.LevelRange = m
			}
		}
		out = append(out, zr)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Oracle2Store) excellencePool() *pgxpool.Pool {
	if s == nil {
		return nil
	}
	return s.pool
}
