package oracle2

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// QuestReputationFilter carries optional filters for the /api/v1/reputation
// quests view. Nil bool pointers leave that predicate unfiltered.
type QuestReputationFilter struct {
	FactionID *int64
	Conflict  *bool
	InClient  *bool
	Query     string // lowercased title substring (literal, not LIKE)
	Sort      string // "id" (default), "level", "title"
	Page      int
	PageSize  int
}

const repQuestConflictExists = `EXISTS(
	SELECT 1 FROM public.qualifiers cq
	JOIN public.statements cs2 ON cs2.guid = cq.guid
	WHERE cq.qualifier = 'conflict_with_layer'
	  AND cs2.kind = 'quest' AND cs2.entity_id = q.entity_id
	  AND cs2.property = 'reputation_rewards')`

const repQuestInClientExists = `EXISTS(
	SELECT 1 FROM public.statements cs
	WHERE cs.kind = 'quest' AND cs.entity_id = q.entity_id AND cs.layer = 'client')`

// QueryQuestReputationPage returns one page of QuestReputationRow matching the
// filter plus the full filtered total. Filtering and LIMIT/OFFSET run in SQL on
// field_provenance_mat (PK kind+entity_id+property) rather than loading all rows
// in Go. Predicate definitions match queryQuestRepProjections' Conflict/InClient.
func QueryQuestReputationPage(ctx context.Context, pool *pgxpool.Pool, f QuestReputationFilter) ([]QuestReputationRow, int, error) {
	page, pageSize := f.Page, f.PageSize
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 50
	}

	baseFrom := `
  FROM public.field_provenance_mat q
  CROSS JOIN LATERAL (SELECT ` + jsonbArrayExpr("q.value_json") + ` AS rewards) qr
  LEFT JOIN public.field_provenance_mat t
    ON t.kind = 'quest' AND t.entity_id = q.entity_id AND t.property = 'title'
  LEFT JOIN public.field_provenance_mat l
    ON l.kind = 'quest' AND l.entity_id = q.entity_id AND l.property = 'level'
  LEFT JOIN public.field_provenance_mat z
    ON z.kind = 'quest' AND z.entity_id = q.entity_id AND z.property = 'zone'
  LEFT JOIN public.field_provenance_mat zn
    ON zn.kind = 'quest' AND zn.entity_id = q.entity_id AND zn.property = 'zone_name'
  LEFT JOIN public.field_provenance_mat g
    ON g.kind = 'quest' AND g.entity_id = q.entity_id AND g.property = 'givers'
  LEFT JOIN public.field_provenance_mat f
    ON f.kind = 'quest' AND f.entity_id = q.entity_id AND f.property = 'finishers'
 WHERE q.kind = 'quest' AND q.property = 'reputation_rewards'
   AND qr.rewards IS NOT NULL`

	var conds []string
	var args []any
	if f.FactionID != nil {
		args = append(args, *f.FactionID)
		conds = append(conds, fmt.Sprintf(`
   AND EXISTS (
     SELECT 1 FROM jsonb_array_elements(qr.rewards) el
      WHERE (el->>'faction') ~ '^-?[0-9]+$' AND (el->>'faction')::bigint = $%d
   )`, len(args)))
	}
	if f.Conflict != nil {
		if *f.Conflict {
			conds = append(conds, "   AND "+repQuestConflictExists)
		} else {
			conds = append(conds, "   AND NOT "+repQuestConflictExists)
		}
	}
	if f.InClient != nil {
		if *f.InClient {
			conds = append(conds, "   AND "+repQuestInClientExists)
		} else {
			conds = append(conds, "   AND NOT "+repQuestInClientExists)
		}
	}
	if q := strings.ToLower(f.Query); q != "" {
		args = append(args, q)
		conds = append(conds, fmt.Sprintf("   AND strpos(lower(COALESCE(t.value_json #>> '{}', '')), $%d) > 0", len(args)))
	}
	whereSQL := baseFrom
	if len(conds) > 0 {
		whereSQL += "\n" + strings.Join(conds, "\n")
	}

	idOrder := `(CASE WHEN q.entity_id ~ '^[0-9]+$' THEN q.entity_id::bigint ELSE 0 END) ASC`
	var orderSQL string
	switch f.Sort {
	case "", "id":
		orderSQL = idOrder
	case "level":
		orderSQL = `(CASE WHEN l.value_json #>> '{}' ~ '^-?[0-9]+$' THEN (l.value_json #>> '{}')::bigint END) ASC NULLS LAST, ` + idOrder
	case "title":
		orderSQL = `lower(COALESCE(t.value_json #>> '{}', '')) ASC, ` + idOrder
	default:
		return nil, 0, fmt.Errorf("unsupported reputation quest sort %q", f.Sort)
	}

	var offset int64
	if int64(page-1) > math.MaxInt64/int64(pageSize) {
		offset = math.MaxInt64
	} else {
		offset = int64(page-1) * int64(pageSize)
	}

	filterArgs := append([]any(nil), args...)
	args = append(args, pageSize, offset)
	limitPos := len(args) - 1
	pageSQL := `
SELECT q.entity_id,
       COALESCE(t.value_json #>> '{}', ''),
       COALESCE(l.value_json #>> '{}', ''),
       COALESCE(z.value_json #>> '{}', ''),
       COALESCE(zn.value_json #>> '{}', ''),
       COALESCE(g.value_json #>> '{}', '[]'),
       COALESCE(f.value_json #>> '{}', '[]'),
       COALESCE(qr.rewards::text, '[]'),
       ` + repQuestInClientExists + `,
       ` + repQuestConflictExists + `,
       COUNT(*) OVER() AS full_count` + whereSQL + `
 ORDER BY ` + orderSQL + fmt.Sprintf(`
 LIMIT $%d OFFSET $%d`, limitPos, limitPos+1)

	rows, err := pool.Query(ctx, pageSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query filtered quest reputation rows: %w", err)
	}
	defer rows.Close()

	projs := make([]questRepProjection, 0, pageSize)
	total := 0
	for rows.Next() {
		var p questRepProjection
		var idStr string
		var fullCount int64
		if err := rows.Scan(&idStr, &p.Title, &p.Level, &p.Zone, &p.ZoneName,
			&p.Givers, &p.Finishers, &p.Rewards, &p.InClient, &p.Conflict, &fullCount); err != nil {
			return nil, 0, fmt.Errorf("scan filtered quest reputation row: %w", err)
		}
		p.ID, _ = strconv.ParseInt(idStr, 10, 64)
		projs = append(projs, p)
		total = int(fullCount)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	if len(projs) == 0 && offset > 0 {
		// Out-of-range page: COUNT(*) OVER() produced no row, so fetch the total.
		rows.Close()
		if err := pool.QueryRow(ctx, `SELECT count(*)`+whereSQL, filterArgs...).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("count filtered quest reputation rows: %w", err)
		}
	}

	// Resolve faction names for the returned rewards only (PK lookups on mat).
	factions, err := QueryReputationFactionNames(ctx, pool)
	if err != nil {
		return nil, 0, err
	}
	out := make([]QuestReputationRow, 0, len(projs))
	for _, p := range projs {
		rewards := []QuestReputationRewardRow{}
		for _, rw := range decodeRewards(p.Rewards) {
			var nm *string
			if n, ok := factions[rw.Faction]; ok {
				nm = n
			}
			rewards = append(rewards, QuestReputationRewardRow{
				FactionID:   rw.Faction,
				FactionName: nm,
				Amount:      rw.Amount,
			})
		}
		out = append(out, QuestReputationRow{
			ID:                p.ID,
			Title:             nullableText(p.Title),
			Level:             parseNullableInt(p.Level),
			ZoneID:            parseNullableInt(p.Zone),
			ZoneName:          nullableText(p.ZoneName),
			InClient:          p.InClient,
			ReputationRewards: rewards,
			Conflict:          p.Conflict,
			RulesVersion:      nil,
			Givers:            parseJSONPeople(p.Givers),
			Finishers:         parseJSONPeople(p.Finishers),
		})
	}
	return out, total, nil
}

// QueryReputationFactionNames loads faction ID -> name without scanning
// v_field_provenance across all kinds.
func QueryReputationFactionNames(ctx context.Context, pool *pgxpool.Pool) (map[int64]*string, error) {
	rows, err := pool.Query(ctx, `
SELECT entity_id, value_json #>> '{}'
  FROM public.field_provenance_mat
 WHERE kind = 'faction' AND property = 'name'`)
	if err != nil {
		return nil, fmt.Errorf("query reputation faction names: %w", err)
	}
	defer rows.Close()
	out := map[int64]*string{}
	for rows.Next() {
		var idStr, name string
		if err := rows.Scan(&idStr, &name); err != nil {
			return nil, fmt.Errorf("scan reputation faction name: %w", err)
		}
		id, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			continue
		}
		if name != "" {
			n := name
			out[id] = &n
		}
	}
	return out, rows.Err()
}
