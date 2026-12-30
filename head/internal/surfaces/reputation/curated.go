package reputation

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Curated default for the /reputation index (owner-approved pass).
//
// The raw faction entity set includes client internal templates, test/
// placeholder/scenario rows, and generic system-group buckets that carry a
// ReputationIndex row but no player-facing reputation track (for example the
// generic "Alliance Forces"/"Horde Forces" parent buckets, "Battleground
// Neutral", "PvP Rank Points"). The default view keeps every faction with
// player-facing reputation data:
//
//   - a client description (description_state = 'present'), OR
//   - at least one reputation-reward quest (rep_quest_count > 0), OR
//   - a client ReputationIndex >= 0.
//
// On top of that data predicate it drops:
//
//   - internal templates (internal_template = true: PLAYER/Creature/Monster),
//   - test/placeholder/dev rows (the browse-listing marker set and the
//     version-prefixed "1.50.0 - …" rows), scenario/dev prefixes ("S03 - "),
//     and the exact placeholder names OLD/Replace,
//   - generic system-group name families ("Ambient", "Beast - *",
//     "Ashen Reign - *", "* Generic", "* Forces", "Neutral … Can Attack").
//
// This is a general, reproducible predicate (no ID allowlist). Measured on the
// pinned oracle DB (build 1.60.1.71619): 70 distinct factions remain in the
// default view out of 253 raw faction entities, and every faction with a
// reputation-reward quest count (> 0) is retained.
const curatedFactionPredicateSQL = `COALESCE(it.value_json::text, 'false') <> 'true'
  AND (COALESCE(ds.value_json #>> '{}', '') = 'present'
       OR COALESCE(rq.value_json #>> '{}', '0')::bigint > 0
       OR COALESCE(ri.value_json #>> '{}', '-1')::bigint >= 0)
  AND COALESCE(n.value_json #>> '{}', '') !~* '(test|placeholder|\[ph|dnt|unused|deprecated|do not translate|on map dungeon)'
  AND COALESCE(n.value_json #>> '{}', '') !~ '^[0-9]+\.[0-9]'
  AND COALESCE(n.value_json #>> '{}', '') !~* '^(S03 - |Beast - |Ashen Reign - |Neutral .*Can Attack|Neutral Both But )'
  AND COALESCE(n.value_json #>> '{}', '') NOT IN ('Ambient','Alliance Generic','Horde Generic','Alliance Forces','Horde Forces','Battleground Neutral','PvP Rank Points','Legacy Track','Replace','OLD')`

// curatedOverviewQuerier is an optional extension of Querier used by tests to
// exercise the curated default without a database pool. Production uses the
// pool directly through queryCuratedReputationOverview.
type curatedOverviewQuerier interface {
	QueryCuratedReputationOverview(ctx context.Context, f oracle2.ReputationOverviewFilter) (oracle2.ReputationOverview, int64, error)
}

func normalizeCuratedPage(page, pageSize int) (int, int) {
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

func curatedEscapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func curatedOptInt(raw string) *int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return &v
	}
	return nil
}

// queryCuratedReputationOverview runs the default (curated) /reputation query.
// It returns the overview where TotalFactions is the RAW entity count (so the
// "Showing … of N results" figure and the Show all label keep counting every
// raw faction row) and viewTotal is the deduplicated curated-row count used for
// pagination and the last-page check.
func queryCuratedReputationOverview(ctx context.Context, pool *pgxpool.Pool, f oracle2.ReputationOverviewFilter) (oracle2.ReputationOverview, int64, error) {
	f.Page, f.PageSize = normalizeCuratedPage(f.Page, f.PageSize)
	out := oracle2.ReputationOverview{Page: f.Page, PageSize: f.PageSize}
	var viewTotal int64

	// Expansion filter options (same query as the raw overview so the
	// <option value> sequence is identical between the default and Show-all
	// views).
	exRows, err := pool.Query(ctx, `
SELECT DISTINCT (value_json #>> '{}')::bigint
  FROM public.v_field_provenance
 WHERE kind = 'faction' AND property = 'expansion'
   AND (value_json #>> '{}') ~ '^-?[0-9]+$'
 ORDER BY 1`)
	if err != nil {
		return out, 0, fmt.Errorf("query faction expansions: %w", err)
	}
	for exRows.Next() {
		var v int64
		if err := exRows.Scan(&v); err != nil {
			exRows.Close()
			return out, 0, fmt.Errorf("scan faction expansion: %w", err)
		}
		out.ExpansionOptions = append(out.ExpansionOptions, v)
	}
	exRows.Close()
	if err := exRows.Err(); err != nil {
		return out, 0, fmt.Errorf("iterate faction expansions: %w", err)
	}

	where := []string{"e.kind = 'faction'"}
	var args []any
	addArg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		where = append(where, fmt.Sprintf("COALESCE(n.value_json #>> '{}', '') ILIKE %s ESCAPE '\\'", addArg("%"+curatedEscapeLike(q)+"%")))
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

	// Raw displayed total (unchanged "of N results" figure).
	if err := pool.QueryRow(ctx, "SELECT COUNT(*)::bigint "+fromWhere+whereTail, args...).Scan(&out.TotalFactions); err != nil {
		return out, 0, fmt.Errorf("count factions: %w", err)
	}
	// Global count of quests carrying a reputation-reward list.
	if err := pool.QueryRow(ctx, `
SELECT COUNT(*)::bigint
  FROM public.v_field_provenance
 WHERE kind = 'quest' AND property = 'reputation_rewards'`).Scan(&out.TotalRepQuests); err != nil {
		return out, 0, fmt.Errorf("count rep quests: %w", err)
	}
	// Curated view total: one row per case-insensitive name (first numeric ID
	// wins), after the curated predicate.
	curatedWhereTail := whereTail + " AND " + curatedFactionPredicateSQL
	if err := pool.QueryRow(ctx,
		"SELECT COUNT(DISTINCT lower(COALESCE(n.value_json #>> '{}', '')))::bigint "+fromWhere+curatedWhereTail,
		args...).Scan(&viewTotal); err != nil {
		return out, 0, fmt.Errorf("count curated factions: %w", err)
	}

	limitPH := addArg(f.PageSize)
	offsetPH := addArg((f.Page - 1) * f.PageSize)
	occExpr := oracle2.BrowseNameOccurrenceNumberSQL("COALESCE(n.value_json #>> '{}', '')", "e.id")
	deprioritizedExpr := oracle2.BrowseNameDeprioritizedSQL("faction", "q.name")
	listSQL := fmt.Sprintf(`
SELECT q.id, q.name, q.ex, q.ds, q.ri, q.pid, q.pname, q.rq, q.rp, q.cq, q.it
FROM (
  SELECT e.id AS id,
         COALESCE(n.value_json #>> '{}', '') AS name,
         ex.value_json #>> '{}' AS ex,
         COALESCE(ds.value_json #>> '{}', '') AS ds,
         ri.value_json #>> '{}' AS ri,
         COALESCE(pi.value_json #>> '{}', '0') AS pid,
         COALESCE(pn.value_json #>> '{}', '') AS pname,
         COALESCE(rq.value_json #>> '{}', '0') AS rq,
         COALESCE(rp.value_json #>> '{}', '0') AS rp,
         COALESCE(cq.value_json #>> '{}', '0') AS cq,
         COALESCE(it.value_json::text, 'false') AS it,
         %s AS occ
  %s%s AND %s
) q
WHERE q.occ = 1
ORDER BY (q.name = '') ASC,
         %s ASC,
         lower(q.name) ASC,
         (CASE WHEN q.id ~ '^[0-9]+$' THEN q.id::bigint ELSE 0 END) ASC
LIMIT %s OFFSET %s`, occExpr, fromWhere, whereTail, curatedFactionPredicateSQL, deprioritizedExpr, limitPH, offsetPH)

	rows, err := pool.Query(ctx, listSQL, args...)
	if err != nil {
		return out, 0, fmt.Errorf("query curated factions: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id, name, exStr, descState, riStr, parentStr, parentName, rqStr, rpStr, cqStr, internalStr string
		if err := rows.Scan(&id, &name, &exStr, &descState, &riStr, &parentStr, &parentName, &rqStr, &rpStr, &cqStr, &internalStr); err != nil {
			return out, 0, fmt.Errorf("scan curated faction row: %w", err)
		}
		fid, _ := strconv.ParseInt(id, 10, 64)
		row := oracle2.FactionRow{
			ID:               fid,
			Name:             name,
			Expansion:        curatedOptInt(exStr),
			DescriptionState: descState,
			ReputationIndex:  curatedOptInt(riStr),
			ParentName:       parentName,
			InternalTemplate: strings.TrimSpace(internalStr) == "true",
		}
		if p := curatedOptInt(parentStr); p != nil {
			row.ParentID = *p
		}
		if v := curatedOptInt(rqStr); v != nil {
			row.RepQuestCount = *v
		}
		if v := curatedOptInt(rpStr); v != nil {
			row.RepPairCount = *v
		}
		if v := curatedOptInt(cqStr); v != nil {
			row.ConflictQuestCount = *v
		}
		out.Factions = append(out.Factions, row)
	}
	if err := rows.Err(); err != nil {
		return out, 0, fmt.Errorf("iterate curated faction rows: %w", err)
	}
	return out, viewTotal, nil
}
