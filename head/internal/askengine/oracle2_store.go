package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Oracle2Store implements Store over PostgreSQL (oracle2 statement model).
// Live kinds in PG today: item, npc, object, quest, item_source, zone_level.
// Kinds/layers pending D7 (spell, vendor, trainer, faction/reputation, item_set,
// dungeon, route, chain, map_locate, rare, diff) return ErrLayerUnavailable.
type Oracle2Store struct {
	pool *pgxpool.Pool
}

// NewOracle2Store constructs a PostgreSQL-backed Store.
func NewOracle2Store(pool *pgxpool.Pool) *Oracle2Store {
	return &Oracle2Store{pool: pool}
}

func (s *Oracle2Store) BuildMeta(ctx context.Context) string {
	meta, err := oracle2.QueryBuildMeta(ctx, s.pool)
	if err != nil {
		return ""
	}
	return meta.TargetBuild
}

func isLivePGKind(kind string) bool {
	switch kind {
	case "item", "npc", "object", "quest", "item_source", "zone_level", "spell", "item_set":
		return true
	default:
		return false
	}
}

func (s *Oracle2Store) GetRecord(ctx context.Context, kind string, id int64) (*RecordData, error) {
	if !isLivePGKind(kind) {
		return nil, ErrLayerUnavailable
	}
	idStr := strconv.FormatInt(id, 10)
	exists, err := oracle2.QueryEntityExists(ctx, s.pool, kind, idStr)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}
	rows, err := oracle2.QueryFieldProvenance(ctx, s.pool, kind, idStr)
	if err != nil {
		return nil, err
	}
	return s.buildRecordFromRows(ctx, kind, id, rows)
}

func (s *Oracle2Store) buildRecordFromRows(ctx context.Context, kind string, id int64, rows []oracle2.FieldRow) (*RecordData, error) {
	rec := &RecordData{
		Kind:   kind,
		ID:     id,
		Fields: make(map[string]any, len(rows)),
	}
	provSeen := make(map[string]bool)
	for _, row := range rows {
		if rec.Build == "" && row.TargetBuild != "" {
			rec.Build = row.TargetBuild
		}
		if rec.Layer == "" && row.Layer != "" {
			rec.Layer = row.Layer
		}
		if row.Layer != "" && !provSeen[row.Layer] {
			provSeen[row.Layer] = true
			if row.TargetBuild != "" {
				rec.Provenance = append(rec.Provenance, fmt.Sprintf("%s (%s)", row.Layer, row.TargetBuild))
			} else {
				rec.Provenance = append(rec.Provenance, row.Layer)
			}
		}

		val := decodeJSONAny(row.ValueJSON)
		rec.Fields[row.Property] = val
		if kind == "item" && row.Property == "quality" {
			rec.Fields["quality_id"] = val
		}
		if (kind == "quest" || kind == "npc" || kind == "object") && row.Property == "zone" {
			rec.Fields["zone_id"] = val
		}
		if (kind == "quest" && row.Property == "title") || (kind != "quest" && row.Property == "name") {
			if str, ok := val.(string); ok {
				rec.Name = str
			}
		}
	}

	// Derive zone_name from zone ID if not directly present on npc/object
	if (kind == "npc" || kind == "object") && rec.Fields["zone_name"] == nil {
		if zRaw, ok := rec.Fields["zone"]; ok && zRaw != nil {
			if zid, ok := toInt(zRaw); ok {
				if zNames, err := oracle2.QueryZoneNames(ctx, s.pool); err == nil {
					if zn, ok := zNames[zid]; ok {
						rec.Fields["zone_name"] = zn
					}
				}
			}
		}
	}

	return rec, nil
}

func decodeJSONAny(raw string) any {
	if raw == "" || raw == "null" {
		return nil
	}
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err == nil {
		if f, ok := v.(float64); ok && f == float64(int64(f)) {
			return int64(f)
		}
		return v
	}
	return raw
}

func toInt(v any) (int, bool) {
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	case string:
		n, err := strconv.Atoi(x)
		return n, err == nil
	default:
		return 0, false
	}
}

func (s *Oracle2Store) SearchRecordsByName(ctx context.Context, kind, name string) ([]RecordData, error) {
	if !isLivePGKind(kind) {
		return nil, ErrLayerUnavailable
	}
	frag := strings.TrimSpace(name)
	if frag == "" {
		return nil, nil
	}
	prop := "name"
	if kind == "quest" {
		prop = "title"
	}
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(frag)
	pat := "%" + escaped + "%"
	rows, err := s.pool.Query(ctx, `
SELECT DISTINCT ON (s.entity_id) s.entity_id
  FROM public.statements s
 WHERE s.kind = $1
   AND s.property = $2
   AND (s.value_json #>> '{}') ILIKE $3 ESCAPE '\'
 ORDER BY s.entity_id, s.rank DESC, s.guid ASC
 LIMIT 100`, kind, prop, pat)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var eid string
		if err := rows.Scan(&eid); err != nil {
			rows.Close()
			return nil, err
		}
		if id, err := strconv.ParseInt(eid, 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	out := make([]RecordData, 0, len(ids))
	for _, id := range ids {
		rec, err := s.GetRecord(ctx, kind, id)
		if err != nil || rec == nil {
			continue
		}
		out = append(out, *rec)
	}
	return out, nil
}

func (s *Oracle2Store) AllNames(ctx context.Context, kind string) ([]Candidate, error) {
	if !isLivePGKind(kind) {
		return nil, ErrLayerUnavailable
	}
	prop := "name"
	if kind == "quest" {
		prop = "title"
	}
	rows, err := s.pool.Query(ctx, `
SELECT DISTINCT ON (entity_id) entity_id, value_json #>> '{}'
  FROM public.statements
 WHERE kind = $1 AND property = $2
 ORDER BY entity_id, rank DESC, guid ASC`, kind, prop)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Candidate
	for rows.Next() {
		var eid, name string
		if err := rows.Scan(&eid, &name); err != nil {
			return nil, err
		}
		id, err := strconv.ParseInt(eid, 10, 64)
		if err != nil {
			continue
		}
		out = append(out, Candidate{
			Kind: kind,
			ID:   id,
			Name: name,
			Href: kindHref(kind, id),
		})
	}
	return out, rows.Err()
}

func (s *Oracle2Store) RankItems(_ context.Context, _ RankRequest) (*RankResult, error) {
	// class_id / subclass_id are not yet in oracle_v2_canon (pending D7)
	return nil, ErrLayerUnavailable
}

func (s *Oracle2Store) QueryArea(ctx context.Context, req AreaRequest) (*ViewPayload, string, string, error) {
	zNames, err := oracle2.QueryZoneNames(ctx, s.pool)
	if err != nil {
		return nil, "error", err.Error(), err
	}
	var matched []int
	qLower := strings.ToLower(strings.TrimSpace(req.ZoneQuery))
	for zid, zn := range zNames {
		if strings.EqualFold(zn, req.ZoneQuery) || strings.Contains(strings.ToLower(zn), qLower) {
			matched = append(matched, zid)
		}
	}
	if len(matched) == 0 {
		return &ViewPayload{Kind: "area"}, "not_found", "area_zone_not_found", nil
	}
	if len(matched) > 1 {
		var exact []int
		for _, zid := range matched {
			if strings.EqualFold(zNames[zid], req.ZoneQuery) {
				exact = append(exact, zid)
			}
		}
		if len(exact) == 1 {
			matched = exact
		} else {
			cands := make([]int64, 0, len(matched))
			for _, zid := range matched {
				cands = append(cands, int64(zid))
			}
			return &ViewPayload{Kind: "area", CandZones: cands}, "ambiguous", "area_zone_ambiguous", nil
		}
	}

	zid := matched[0]
	zname := zNames[zid]
	rows, err := s.pool.Query(ctx, `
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
 ORDER BY (CASE WHEN q.entity_id ~ '^[0-9]+$' THEN q.entity_id::bigint ELSE 0 END) ASC`, strconv.Itoa(zid))
	if err != nil {
		return nil, "error", err.Error(), err
	}
	defer rows.Close()

	var qids []int64
	var viewRows []map[string]any
	for rows.Next() {
		var eid, title, lvlStr string
		if err := rows.Scan(&eid, &title, &lvlStr); err != nil {
			return nil, "error", err.Error(), err
		}
		lv, hasLv := strconv.Atoi(lvlStr)
		if req.LevelMin != nil && req.LevelMax != nil {
			if hasLv != nil || lv < *req.LevelMin || lv > *req.LevelMax {
				continue
			}
		} else if req.ExactLvl != nil {
			if hasLv != nil || lv != *req.ExactLvl {
				continue
			}
		}
		qid, _ := strconv.ParseInt(eid, 10, 64)
		qids = append(qids, qid)
		if len(viewRows) < 25 {
			viewRows = append(viewRows, map[string]any{
				"id":    qid,
				"title": title,
				"level": lvlStr,
				"href":  fmt.Sprintf("/quests/%d", qid),
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, "error", err.Error(), err
	}

	total := len(qids)
	status := "answered"
	reason := ""
	if total == 0 {
		status = "partial"
		reason = "area_no_matches"
	}
	return &ViewPayload{
		Kind:       "area",
		Zone:       &Entity{Kind: "zone", ID: int64(zid), Name: zname, Href: fmt.Sprintf("/zones/%d", zid)},
		TotalMatch: &total,
		QuestIDs:   qids,
		LevelMin:   req.LevelMin,
		LevelMax:   req.LevelMax,
		Rows:       viewRows,
		Truncated:  total > len(viewRows),
	}, status, reason, nil
}

func (s *Oracle2Store) QueryDungeonLevel(ctx context.Context, target string) (*Response, error) {
	return s.queryDungeonLevelC(ctx, target)
}

func (s *Oracle2Store) QueryItemSet(ctx context.Context, target string) (*Response, error) {
	q := strings.TrimSpace(strings.TrimPrefix(target, "#"))
	if q == "" {
		return &Response{Status: "not_found", Intent: "item_set", Reason: "item_set_not_found"}, nil
	}
	isNumeric := true
	for _, r := range q {
		if r < '0' || r > '9' {
			isNumeric = false
			break
		}
	}

	var idStr string
	if isNumeric {
		idStr = q
	} else {
		hits, err := oracle2.QueryKindASearchRows(ctx, s.pool, "item_set", q, 25)
		if err != nil {
			return nil, err
		}
		if len(hits) == 0 {
			return &Response{Status: "not_found", Intent: "item_set", Reason: "item_set_not_found"}, nil
		}
		var exact []oracle2.SearchHit
		for _, h := range hits {
			if strings.EqualFold(h.Name, q) {
				exact = append(exact, h)
			}
		}
		if len(exact) == 1 {
			idStr = exact[0].ID
		} else if len(exact) > 1 {
			cands := make([]Candidate, 0, len(exact))
			for _, h := range exact {
				cid, _ := strconv.ParseInt(h.ID, 10, 64)
				cands = append(cands, Candidate{Kind: "item_set", ID: cid, Name: h.Name, Href: h.Href})
			}
			return &Response{Status: "ambiguous", Intent: "item_set", Reason: "item_set_ambiguous", Candidates: cands}, nil
		} else if len(hits) == 1 {
			idStr = hits[0].ID
		} else {
			cands := make([]Candidate, 0, len(hits))
			for _, h := range hits {
				cid, _ := strconv.ParseInt(h.ID, 10, 64)
				cands = append(cands, Candidate{Kind: "item_set", ID: cid, Name: h.Name, Href: h.Href})
			}
			return &Response{Status: "ambiguous", Intent: "item_set", Reason: "item_set_ambiguous", Candidates: cands}, nil
		}
	}

	rec, err := oracle2.QueryItemSetRecord(ctx, s.pool, idStr)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return &Response{Status: "not_found", Intent: "item_set", Reason: "item_set_not_found"}, nil
	}

	idNum, _ := strconv.ParseInt(rec.ID, 10, 64)
	var missing []string
	if len(rec.Members) == 0 {
		missing = append(missing, "members")
	} else {
		for _, m := range rec.Members {
			if m.Name == nil {
				missing = append(missing, "members")
				break
			}
		}
	}
	if len(rec.Bonuses) == 0 {
		missing = append(missing, "bonuses")
	} else {
		for _, b := range rec.Bonuses {
			hasMissing := false
			for _, sp := range b.Spells {
				if sp.Name == nil {
					hasMissing = true
					break
				}
			}
			if hasMissing {
				missing = append(missing, "bonuses")
				break
			}
		}
	}

	status := "answered"
	if len(missing) > 0 {
		status = "partial"
	}
	return &Response{
		Status:  status,
		Intent:  "item_set",
		Entity:  &Entity{Kind: "item_set", ID: idNum, Name: rec.Name, Href: kindHref("item_set", idNum)},
		Missing: missing,
		Fields: map[string]any{
			"name":                rec.Name,
			"members":             rec.Members,
			"bonuses":             rec.Bonuses,
			"required_skill":      rec.RequiredSkill,
			"required_skill_rank": rec.RequiredSkillRank,
		},
	}, nil
}

func (s *Oracle2Store) QueryItemSources(ctx context.Context, item *RecordData) (*Response, error) {
	prefix := fmt.Sprintf("%d:", item.ID)
	rows, err := s.pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}', layer, COALESCE(target_build, '')
  FROM public.v_field_provenance
 WHERE kind = 'item_source' AND entity_id LIKE $1 AND property = 'chance'
 ORDER BY entity_id`, prefix+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var viewRows []map[string]any
	var prov []string
	for rows.Next() {
		var eid, chance, layer, build string
		if err := rows.Scan(&eid, &chance, &layer, &build); err != nil {
			return nil, err
		}
		viewRows = append(viewRows, map[string]any{
			"source": eid,
			"chance": chance,
			"layer":  layer,
			"build":  build,
		})
		if build != "" {
			prov = append(prov, fmt.Sprintf("%s (%s)", layer, build))
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	total := len(viewRows)
	avail := "available"
	status := "answered"
	reason := ""
	var missing []string
	if total == 0 {
		avail = "empty"
		status = "partial"
		reason = "drop_sources_not_recorded"
		missing = []string{"drop_sources"}
	}
	return &Response{
		Status:  status,
		Intent:  "item.sources",
		Reason:  reason,
		Entity:  &Entity{Kind: "item", ID: item.ID, Name: item.Name, Href: kindHref("item", item.ID)},
		Missing: missing,
		Fields: map[string]any{
			"name":         item.Name,
			"availability": avail,
			"total_rows":   total,
		},
		View: &ViewPayload{
			Kind:         "item_sources",
			Availability: avail,
			TotalMatch:   &total,
			Rows:         viewRows,
			Provenance:   prov,
		},
	}, nil
}

func (s *Oracle2Store) QueryVendorsSoldBy(ctx context.Context, item *RecordData) (*Response, error) {
	return s.queryVendorsSoldByC(ctx, item)
}

func (s *Oracle2Store) QueryTrainersTaughtBy(_ context.Context, _ *RecordData) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (s *Oracle2Store) QueryReputation(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (s *Oracle2Store) QueryRareNPCs(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (s *Oracle2Store) QueryFlightRoute(_ context.Context, _, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (s *Oracle2Store) QueryQuestChain(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (s *Oracle2Store) QueryMapLocate(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}

func (s *Oracle2Store) QueryDiff(_ context.Context, _ string) (*Response, error) {
	return nil, ErrLayerUnavailable
}
