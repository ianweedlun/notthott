package oracle2

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// apiv1_queries.go holds statement-model queries that back the /api/v1 surface
// (S4-A). SQL stays inside oracle2 per head-layout rule 6.

// SearchAPIV1Kinds are the kinds declared by the SearchHit kind enum.
var SearchAPIV1Kinds = []string{
	"item", "spell", "quest", "npc", "object", "zone", "faction", "reputation", "item_set", "dungeon",
}

// QuerySearchAPIV1Total returns the honest corpus count (before the cap) for a
// search query, over the kinds the /api/v1 SearchHit enum declares.
func QuerySearchAPIV1Total(ctx context.Context, pool *pgxpool.Pool, rawQuery string) (int64, error) {
	q := strings.TrimSpace(rawQuery)
	if q == "" {
		return 0, nil
	}
	idQuery := strings.TrimPrefix(q, "#")
	isNumeric := idQuery != "" && isAllDigits(idQuery)
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q)
	pat := "%" + escaped + "%"

	var n int64
	if isNumeric {
		err := pool.QueryRow(ctx, `
WITH matched AS (
  SELECT s.kind, s.entity_id
    FROM public.statements s
   WHERE s.property IN ('name', 'title')
     AND s.kind = ANY($3)
     AND (s.value_json #>> '{}') ILIKE $1 ESCAPE '\'
  UNION
  SELECT e.kind, e.id
    FROM public.entities e
   WHERE e.id = $2
     AND e.kind = ANY($3)
)
SELECT count(*)::bigint FROM matched`, pat, idQuery, SearchAPIV1Kinds).Scan(&n)
		if err != nil {
			return 0, fmt.Errorf("query search total: %w", err)
		}
		return n, nil
	}
	err := pool.QueryRow(ctx, `
SELECT count(*)::bigint FROM (
  SELECT DISTINCT s.kind, s.entity_id
    FROM public.statements s
   WHERE s.property IN ('name', 'title')
     AND s.kind = ANY($2)
     AND ((s.value_json #>> '{}') ILIKE $1 ESCAPE '\' OR (s.value_json #>> '{}') % $3)
) m`, pat, SearchAPIV1Kinds, q).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("query search total: %w", err)
	}
	return n, nil
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// CoverageData summarizes statement-model coverage for /api/v1/coverage.
type CoverageData struct {
	Statements   int64
	Qualifiers   int64
	Entities     int64
	EntityCounts map[string]int64
	Layers       map[string]int64
	Conflicts    int64
	TargetBuild  string
}

// QueryCoverageData collects coverage counters from the statement model.
func QueryCoverageData(ctx context.Context, pool *pgxpool.Pool) (CoverageData, error) {
	var c CoverageData
	c.EntityCounts = map[string]int64{}
	c.Layers = map[string]int64{}

	if err := pool.QueryRow(ctx, `SELECT count(*)::bigint FROM public.statements`).Scan(&c.Statements); err != nil {
		return c, fmt.Errorf("coverage statements: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::bigint FROM public.qualifiers`).Scan(&c.Qualifiers); err != nil {
		return c, fmt.Errorf("coverage qualifiers: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::bigint FROM public.entities`).Scan(&c.Entities); err != nil {
		return c, fmt.Errorf("coverage entities: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT COALESCE(max(target_build), '') FROM public.statements`).Scan(&c.TargetBuild); err != nil {
		return c, fmt.Errorf("coverage target build: %w", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*)::bigint FROM public.qualifiers WHERE qualifier = 'conflict_with_layer'`).Scan(&c.Conflicts); err != nil {
		return c, fmt.Errorf("coverage conflicts: %w", err)
	}

	rows, err := pool.Query(ctx, `SELECT kind, count(*)::bigint FROM public.entities GROUP BY kind ORDER BY kind`)
	if err != nil {
		return c, fmt.Errorf("coverage entity counts: %w", err)
	}
	for rows.Next() {
		var k string
		var n int64
		if err := rows.Scan(&k, &n); err != nil {
			rows.Close()
			return c, fmt.Errorf("scan coverage entity count: %w", err)
		}
		c.EntityCounts[k] = n
	}
	rows.Close()

	lrows, err := pool.Query(ctx, `SELECT layer, count(*)::bigint FROM public.statements GROUP BY layer ORDER BY layer`)
	if err != nil {
		return c, fmt.Errorf("coverage layers: %w", err)
	}
	defer lrows.Close()
	for lrows.Next() {
		var l string
		var n int64
		if err := lrows.Scan(&l, &n); err != nil {
			return c, fmt.Errorf("scan coverage layer: %w", err)
		}
		c.Layers[l] = n
	}
	return c, lrows.Err()
}

// ReputationFactionRow is one FactionRepRow from openapi.yaml.
type ReputationFactionRow struct {
	ID                 int64   `json:"id"`
	Name               *string `json:"name"`
	Description        *string `json:"description"`
	DescriptionState   string  `json:"description_state"`
	ReputationIndex    *int64  `json:"reputation_index"`
	ParentID           int64   `json:"parent_id"`
	ParentName         *string `json:"parent_name"`
	TemplateRows       int64   `json:"template_rows"`
	ItemLinkRows       int64   `json:"item_link_rows"`
	RepQuestCount      int64   `json:"rep_quest_count"`
	RepPairCount       int64   `json:"rep_pair_count"`
	ConflictQuestCount int64   `json:"conflict_quest_count"`
	InternalTemplate   bool    `json:"internal_template"`
}

// QuestRepPersonRow is a QuestRepPerson from openapi.yaml.
type QuestRepPersonRow struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
}

// QuestReputationRewardRow is a ReputationReward from openapi.yaml.
type QuestReputationRewardRow struct {
	FactionID   int64   `json:"faction_id"`
	FactionName *string `json:"faction_name"`
	Amount      float64 `json:"amount"`
}

// QuestReputationRow is one QuestRepRow from openapi.yaml.
type QuestReputationRow struct {
	ID                int64                      `json:"id"`
	Title             *string                    `json:"title"`
	Level             *int64                     `json:"level"`
	ZoneID            *int64                     `json:"zone_id"`
	ZoneName          *string                    `json:"zone_name"`
	InClient          bool                       `json:"in_client"`
	ReputationRewards []QuestReputationRewardRow `json:"reputation_rewards"`
	Conflict          bool                       `json:"conflict"`
	RulesVersion      *string                    `json:"rules_version"`
	Givers            []QuestRepPersonRow        `json:"givers"`
	Finishers         []QuestRepPersonRow        `json:"finishers"`
}

// FactionQuestRow is one FactionQuestRow from openapi.yaml.
type FactionQuestRow struct {
	ID        int64               `json:"id"`
	Title     *string             `json:"title"`
	Level     *int64              `json:"level"`
	ZoneID    *int64              `json:"zone_id"`
	ZoneName  *string             `json:"zone_name"`
	Amount    float64             `json:"amount"`
	InClient  bool                `json:"in_client"`
	Conflict  bool                `json:"conflict"`
	Givers    []QuestRepPersonRow `json:"givers"`
	Finishers []QuestRepPersonRow `json:"finishers"`
}

func nullableText(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func parseNullableInt(v string) *int64 {
	if v == "" {
		return nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

func parseJSONPeople(raw string) []QuestRepPersonRow {
	out := []QuestRepPersonRow{}
	var arr []struct {
		ID   int64  `json:"id"`
		Kind string `json:"kind"`
	}
	if json.Unmarshal([]byte(raw), &arr) == nil {
		for _, p := range arr {
			kind := p.Kind
			if kind == "" {
				kind = "npc"
			}
			out = append(out, QuestRepPersonRow{ID: p.ID, Kind: kind})
		}
	}
	return out
}

// QueryReputationFactions returns every faction as a FactionRepRow.
func QueryReputationFactions(ctx context.Context, pool *pgxpool.Pool) ([]ReputationFactionRow, error) {
	const q = `
SELECT e.id,
       COALESCE(MAX(CASE WHEN v.property = 'name' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'description' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'description_state' THEN v.value_json #>> '{}' END), 'missing'),
       COALESCE(MAX(CASE WHEN v.property = 'reputation_index' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'parent_id' THEN v.value_json #>> '{}' END), '0'),
       COALESCE(MAX(CASE WHEN v.property = 'parent_name' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'template_rows' THEN v.value_json #>> '{}' END), '0'),
       COALESCE(MAX(CASE WHEN v.property = 'item_link_rows' THEN v.value_json #>> '{}' END), '0'),
       COALESCE(MAX(CASE WHEN v.property = 'rep_quest_count' THEN v.value_json #>> '{}' END), '0'),
       COALESCE(MAX(CASE WHEN v.property = 'rep_pair_count' THEN v.value_json #>> '{}' END), '0'),
       COALESCE(MAX(CASE WHEN v.property = 'conflict_quest_count' THEN v.value_json #>> '{}' END), '0'),
       COALESCE(MAX(CASE WHEN v.property = 'internal_template' THEN v.value_json #>> '{}' END), 'false')
  FROM public.entities e
  LEFT JOIN public.v_field_provenance v
    ON v.kind = e.kind AND v.entity_id = e.id
 WHERE e.kind = 'faction'
 GROUP BY e.id
 ORDER BY (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC`

	rows, err := pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("query reputation factions: %w", err)
	}
	defer rows.Close()

	var out []ReputationFactionRow
	for rows.Next() {
		var idStr, name, desc, descState, repIdx, parentID, parentName string
		var tmplRows, itemRows, repQuests, repPairs, conflictCount, internal string
		if err := rows.Scan(&idStr, &name, &desc, &descState, &repIdx, &parentID, &parentName,
			&tmplRows, &itemRows, &repQuests, &repPairs, &conflictCount, &internal); err != nil {
			return nil, fmt.Errorf("scan reputation faction: %w", err)
		}
		id, _ := strconv.ParseInt(idStr, 10, 64)
		row := ReputationFactionRow{
			ID:                 id,
			Name:               nullableText(name),
			DescriptionState:   descState,
			ParentID:           derefInt(parseNullableInt(parentID)),
			ParentName:         nullableText(parentName),
			TemplateRows:       derefInt(parseNullableInt(tmplRows)),
			ItemLinkRows:       derefInt(parseNullableInt(itemRows)),
			RepQuestCount:      derefInt(parseNullableInt(repQuests)),
			RepPairCount:       derefInt(parseNullableInt(repPairs)),
			ConflictQuestCount: derefInt(parseNullableInt(conflictCount)),
			InternalTemplate:   internal == "true",
		}
		if descState != "missing" {
			row.Description = &desc
		}
		if idx := parseNullableInt(repIdx); idx != nil {
			row.ReputationIndex = idx
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func derefInt(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

type questRepProjection struct {
	ID        int64
	Title     string
	Level     string
	Zone      string
	ZoneName  string
	Givers    string
	Finishers string
	Rewards   string
	InClient  bool
	Conflict  bool
}

func queryQuestRepProjections(ctx context.Context, pool *pgxpool.Pool, factionID *int64) ([]questRepProjection, error) {
	base := `
SELECT q.entity_id,
       COALESCE(t.value_json #>> '{}', ''),
       COALESCE(l.value_json #>> '{}', ''),
       COALESCE(z.value_json #>> '{}', ''),
       COALESCE(zn.value_json #>> '{}', ''),
       COALESCE(g.value_json #>> '{}', '[]'),
       COALESCE(f.value_json #>> '{}', '[]'),
       COALESCE(qr.rewards::text, '[]'),
       EXISTS(SELECT 1 FROM public.statements cs
               WHERE cs.kind = 'quest' AND cs.entity_id = q.entity_id AND cs.layer = 'client'),
       EXISTS(SELECT 1 FROM public.qualifiers cq
                JOIN public.statements cs2 ON cs2.guid = cq.guid
               WHERE cq.qualifier = 'conflict_with_layer'
                 AND cs2.kind = 'quest' AND cs2.entity_id = q.entity_id
                 AND cs2.property = 'reputation_rewards')
  FROM public.v_field_provenance q
  CROSS JOIN LATERAL (SELECT ` + jsonbArrayExpr("q.value_json") + ` AS rewards) qr
  LEFT JOIN public.v_field_provenance t
    ON t.kind = 'quest' AND t.entity_id = q.entity_id AND t.property = 'title'
  LEFT JOIN public.v_field_provenance l
    ON l.kind = 'quest' AND l.entity_id = q.entity_id AND l.property = 'level'
  LEFT JOIN public.v_field_provenance z
    ON z.kind = 'quest' AND z.entity_id = q.entity_id AND z.property = 'zone'
  LEFT JOIN public.v_field_provenance zn
    ON zn.kind = 'quest' AND zn.entity_id = q.entity_id AND zn.property = 'zone_name'
  LEFT JOIN public.v_field_provenance g
    ON g.kind = 'quest' AND g.entity_id = q.entity_id AND g.property = 'givers'
  LEFT JOIN public.v_field_provenance f
    ON f.kind = 'quest' AND f.entity_id = q.entity_id AND f.property = 'finishers'
 WHERE q.kind = 'quest' AND q.property = 'reputation_rewards'
   AND qr.rewards IS NOT NULL`

	var sqlStr string
	var args []any
	if factionID != nil {
		sqlStr = base + `
   AND EXISTS (
     SELECT 1 FROM jsonb_array_elements(qr.rewards) el
      WHERE (el->>'faction') ~ '^-?[0-9]+$' AND (el->>'faction')::bigint = $1
   )
 ORDER BY (CASE WHEN q.entity_id ~ '^[0-9]+$' THEN q.entity_id::bigint ELSE 0 END) ASC`
		args = []any{*factionID}
	} else {
		sqlStr = base + `
 ORDER BY (CASE WHEN q.entity_id ~ '^[0-9]+$' THEN q.entity_id::bigint ELSE 0 END) ASC`
	}
	rows, err := pool.Query(ctx, sqlStr, args...)
	if err != nil {
		return nil, fmt.Errorf("query quest reputation rows: %w", err)
	}
	defer rows.Close()

	var out []questRepProjection
	for rows.Next() {
		var p questRepProjection
		var idStr string
		if err := rows.Scan(&idStr, &p.Title, &p.Level, &p.Zone, &p.ZoneName,
			&p.Givers, &p.Finishers, &p.Rewards, &p.InClient, &p.Conflict); err != nil {
			return nil, fmt.Errorf("scan quest reputation row: %w", err)
		}
		p.ID, _ = strconv.ParseInt(idStr, 10, 64)
		out = append(out, p)
	}
	return out, rows.Err()
}

func decodeRewards(raw string) []struct {
	Faction int64   `json:"faction"`
	Amount  float64 `json:"amount"`
} {
	var rewards []struct {
		Faction int64   `json:"faction"`
		Amount  float64 `json:"amount"`
	}
	_ = json.Unmarshal([]byte(raw), &rewards)
	return rewards
}

// QueryQuestReputationRows returns every quest carrying a reputation_rewards statement.
func QueryQuestReputationRows(ctx context.Context, pool *pgxpool.Pool) ([]QuestReputationRow, error) {
	projs, err := queryQuestRepProjections(ctx, pool, nil)
	if err != nil {
		return nil, err
	}
	// Resolve faction names in one pass.
	factions, err := QueryReputationFactions(ctx, pool)
	if err != nil {
		return nil, err
	}
	names := make(map[int64]*string, len(factions))
	for _, f := range factions {
		names[f.ID] = f.Name
	}
	out := make([]QuestReputationRow, 0, len(projs))
	for _, p := range projs {
		rewards := []QuestReputationRewardRow{}
		for _, rw := range decodeRewards(p.Rewards) {
			var nm *string
			if n, ok := names[rw.Faction]; ok {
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
	return out, nil
}

// QueryFactionQuests returns the projected reputation-reward quest rows for one faction.
func QueryFactionQuests(ctx context.Context, pool *pgxpool.Pool, factionID int64) ([]FactionQuestRow, error) {
	projs, err := queryQuestRepProjections(ctx, pool, &factionID)
	if err != nil {
		return nil, err
	}
	out := make([]FactionQuestRow, 0, len(projs))
	for _, p := range projs {
		var amount float64
		for _, rw := range decodeRewards(p.Rewards) {
			if rw.Faction == factionID {
				amount = rw.Amount
				break
			}
		}
		out = append(out, FactionQuestRow{
			ID:        p.ID,
			Title:     nullableText(p.Title),
			Level:     parseNullableInt(p.Level),
			ZoneID:    parseNullableInt(p.Zone),
			ZoneName:  nullableText(p.ZoneName),
			Amount:    amount,
			InClient:  p.InClient,
			Conflict:  p.Conflict,
			Givers:    parseJSONPeople(p.Givers),
			Finishers: parseJSONPeople(p.Finishers),
		})
	}
	return out, nil
}

// VendorIndexRow is one VendorIndexRow from openapi.yaml.
type VendorIndexRow struct {
	NPCID         int64   `json:"npc_id"`
	Name          *string `json:"name"`
	EntriesCount  int64   `json:"entries_count"`
	DistinctItems int64   `json:"distinct_items"`
	Visits        *int64  `json:"visits"`
	Sources       *int64  `json:"sources"`
	LastSeen      *string `json:"last_seen"`
	Repairs       bool    `json:"repairs"`
	PositionsCnt  int64   `json:"positions_count"`
	Layer         string  `json:"layer"`
	TargetBuild   *string `json:"target_build"`
}

// QueryVendorsIndex returns a page of vendor index rows and the full total.
func QueryVendorsIndex(ctx context.Context, pool *pgxpool.Pool, page, pageSize int) ([]VendorIndexRow, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 50
	}
	var total int64
	if err := pool.QueryRow(ctx, `SELECT count(*)::bigint FROM public.entities WHERE kind = 'vendor'`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count vendors: %w", err)
	}
	rows, err := pool.Query(ctx, `
SELECT e.id,
       COALESCE(MAX(CASE WHEN v.property = 'name' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'entries_count' THEN v.value_json #>> '{}' END), '0'),
       COALESCE(MAX(CASE WHEN v.property = 'distinct_items' THEN v.value_json #>> '{}' END), '0'),
       COALESCE(MAX(CASE WHEN v.property = 'visits' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'sources' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'last_seen' THEN v.value_json #>> '{}' END), ''),
       COALESCE(MAX(CASE WHEN v.property = 'repairs' THEN v.value_json #>> '{}' END), 'false'),
       COALESCE(MAX(CASE WHEN v.property = 'positions' THEN COALESCE(jsonb_array_length(`+jsonbArrayExpr("v.value_json")+`), 0)::text END), '0'),
       COALESCE(MAX(v.layer), ''),
       COALESCE(MAX(v.target_build), '')
  FROM public.entities e
  LEFT JOIN public.v_field_provenance v
    ON v.kind = e.kind AND v.entity_id = e.id
 WHERE e.kind = 'vendor'
 GROUP BY e.id
 ORDER BY (CASE WHEN e.id ~ '^[0-9]+$' THEN e.id::bigint ELSE 0 END) ASC
 LIMIT $1 OFFSET $2`, pageSize, (page-1)*pageSize)
	if err != nil {
		return nil, 0, fmt.Errorf("query vendors index: %w", err)
	}
	defer rows.Close()

	var out []VendorIndexRow
	for rows.Next() {
		var idStr, name, entries, distinct, visits, sources, lastSeen, repairs, pos, layer, build string
		if err := rows.Scan(&idStr, &name, &entries, &distinct, &visits, &sources,
			&lastSeen, &repairs, &pos, &layer, &build); err != nil {
			return nil, 0, fmt.Errorf("scan vendor index: %w", err)
		}
		id, _ := strconv.ParseInt(idStr, 10, 64)
		out = append(out, VendorIndexRow{
			NPCID:         id,
			Name:          nullableText(name),
			EntriesCount:  derefInt(parseNullableInt(entries)),
			DistinctItems: derefInt(parseNullableInt(distinct)),
			Visits:        parseNullableInt(visits),
			Sources:       parseNullableInt(sources),
			LastSeen:      nullableText(lastSeen),
			Repairs:       repairs == "true",
			PositionsCnt:  derefInt(parseNullableInt(pos)),
			Layer:         layer,
			TargetBuild:   nullableText(build),
		})
	}
	return out, total, rows.Err()
}
