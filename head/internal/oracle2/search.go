package oracle2

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"
)

// KindOrder matches Python search_merge.KIND_ORDER plus statement-model world kinds.
var KindOrder = []string{
	"item",
	"spell",
	"quest",
	"npc",
	"vendor",
	"object",
	"zone",
	"faction",
	"reputation",
	"item_set",
	"dungeon",
	"item_source",
	"zone_level",
}

// SearchHit represents one ranked entity candidate from search.
type SearchHit struct {
	Kind       string
	ID         string
	Name       string
	Quality    *int
	IconID     int64
	Tier       int     // 4=exact ID, 3=exact name, 2=prefix, 1=substring/typo, 0=ID-only
	Similarity float64 // pg_trgm similarity when matched via trigram
	Layer      string
	Href       string
}

// SearchResponse holds ranked search hits and metadata.
type SearchResponse struct {
	Query          string
	KindFilter     string
	Hits           []SearchHit
	LiveKinds      []string
	ShortCircuited bool
}

// KindHref returns the canonical URL path for a (kind, id) record, or "" if no record page exists.
func KindHref(kind, id string) string {
	switch kind {
	case "item":
		return "/items/" + id
	case "quest":
		return "/quests/" + id
	case "npc":
		return "/npcs/" + id
	case "object":
		return "/objects/" + id
	case "spell":
		return "/spells/" + id
	case "vendor":
		return "/vendors/" + id
	case "zone", "zone_level":
		return "/zones/" + id
	case "faction", "reputation":
		return "/factions/" + id
	case "item_set":
		return "/item-sets/" + id
	case "dungeon":
		return "/dungeons/" + id
	default:
		return ""
	}
}

func kindRank(kind string) int {
	for i, k := range KindOrder {
		if k == kind {
			return i
		}
	}
	return len(KindOrder)
}

func isDeprecatedName(name string) int {
	folded := strings.ToLower(name)
	if strings.HasPrefix(folded, "deprecated") || strings.Contains(folded, " deprecated") {
		return 1
	}
	return 0
}

func scoreHit(name, id, query string, sim float64) int {
	if id == query {
		return 4
	}
	if name == "" {
		return 0
	}
	folded := strings.ToLower(name)
	q := strings.ToLower(query)
	if folded == q {
		return 3
	}
	if strings.HasPrefix(folded, q) {
		return 2
	}
	if strings.Contains(folded, q) || sim > 0 {
		return 1
	}
	return 0
}

// ValidateSearchQuery rejects malformed search input (NUL bytes or invalid
// UTF-8) before it reaches PostgreSQL, where a NUL surfaces as a database
// error (503) instead of a client input error (400).
func ValidateSearchQuery(raw string) error {
	if strings.IndexByte(raw, 0) >= 0 || !utf8.ValidString(raw) {
		return fmt.Errorf("invalid_query")
	}
	return nil
}

func parseIDOrder(id string) int64 {
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return n
	}
	return 0
}

// MergeSearchHits scores, deduplicates, applies fair-share caps per kind, and ranks hits.
// Ordering matches search_merge.merge_search_rows:
// exact ID > kind order > tier (exact name > prefix > substring/typo) > similarity DESC > deprecated demoted > ID ASC.
func MergeSearchHits(candidates []SearchHit, query string, limit int) []SearchHit {
	if limit <= 0 {
		limit = 50
	}
	type key struct {
		kind string
		id   string
	}
	best := make(map[key]SearchHit, len(candidates))
	for _, h := range candidates {
		t := scoreHit(h.Name, h.ID, query, h.Similarity)
		if h.Tier > t {
			t = h.Tier
		}
		h.Tier = t
		if h.Href == "" {
			h.Href = KindHref(h.Kind, h.ID)
		}
		k := key{kind: h.Kind, id: h.ID}
		if prev, ok := best[k]; !ok || h.Tier > prev.Tier || (h.Tier == prev.Tier && h.Similarity > prev.Similarity) {
			best[k] = h
		}
	}

	scored := make([]SearchHit, 0, len(best))
	presentSet := make(map[string]bool)
	for _, h := range best {
		scored = append(scored, h)
		presentSet[h.Kind] = true
	}

	lessHit := func(a, b SearchHit) bool {
		aExactID := 1
		if a.Tier == 4 {
			aExactID = 0
		}
		bExactID := 1
		if b.Tier == 4 {
			bExactID = 0
		}
		if aExactID != bExactID {
			return aExactID < bExactID
		}
		ka, kb := kindRank(a.Kind), kindRank(b.Kind)
		if ka != kb {
			return ka < kb
		}
		if a.Tier != b.Tier {
			return a.Tier > b.Tier
		}
		if a.Tier == 1 && a.Similarity != b.Similarity {
			return a.Similarity > b.Similarity
		}
		da, db := isDeprecatedName(a.Name), isDeprecatedName(b.Name)
		if da != db {
			return da < db
		}
		ia, ib := parseIDOrder(a.ID), parseIDOrder(b.ID)
		if ia != ib {
			return ia < ib
		}
		return a.ID < b.ID
	}

	sort.SliceStable(scored, func(i, j int) bool {
		return lessHit(scored[i], scored[j])
	})

	if len(scored) <= limit {
		return scored
	}

	nPresent := len(presentSet)
	if nPresent <= 1 {
		return scored[:limit]
	}

	reserve := limit / nPresent
	if reserve < 1 {
		reserve = 1
	}

	byKindCount := make(map[string]int, nPresent)
	chosen := make([]SearchHit, 0, limit)
	chosenSet := make(map[key]bool, limit)

	for _, h := range scored {
		if byKindCount[h.Kind] >= reserve {
			continue
		}
		chosen = append(chosen, h)
		chosenSet[key{kind: h.Kind, id: h.ID}] = true
		byKindCount[h.Kind]++
		if len(chosen) >= limit {
			break
		}
	}

	if len(chosen) < limit {
		for _, h := range scored {
			k := key{kind: h.Kind, id: h.ID}
			if chosenSet[k] {
				continue
			}
			chosen = append(chosen, h)
			chosenSet[k] = true
			if len(chosen) >= limit {
				break
			}
		}
	}

	sort.SliceStable(chosen, func(i, j int) bool {
		return lessHit(chosen[i], chosen[j])
	})
	if len(chosen) > limit {
		chosen = chosen[:limit]
	}
	return chosen
}

// QueryLiveKinds returns the distinct entity kinds present in public.entities, ordered by KindOrder.
func QueryLiveKinds(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `SELECT DISTINCT kind FROM public.entities`)
	if err != nil {
		return nil, fmt.Errorf("query live kinds: %w", err)
	}
	defer rows.Close()

	var kinds []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, fmt.Errorf("scan kind: %w", err)
		}
		kinds = append(kinds, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate kinds: %w", err)
	}
	sort.Slice(kinds, func(i, j int) bool {
		ki, kj := kindRank(kinds[i]), kindRank(kinds[j])
		if ki != kj {
			return ki < kj
		}
		return kinds[i] < kinds[j]
	})
	return kinds, nil
}

// SearchEntities runs the tiered, kind-agnostic PG search using entities(kind, id) PK
// and the partial pg_trgm GIN index on statements(value_json #>> '{}') WHERE property IN ('name', 'title').
func SearchEntities(ctx context.Context, pool *pgxpool.Pool, rawQuery, kindFilter string, limit int) (SearchResponse, error) {
	q := strings.TrimSpace(rawQuery)
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}

	liveKinds, err := QueryLiveKinds(ctx, pool)
	if err != nil {
		return SearchResponse{}, err
	}
	resp := SearchResponse{
		Query:      q,
		KindFilter: strings.TrimSpace(kindFilter),
		LiveKinds:  liveKinds,
	}
	if q == "" {
		return resp, nil
	}

	var candidates []SearchHit

	// Check if query is an ID (digits or "#123")
	idQuery := strings.TrimPrefix(q, "#")
	isNumeric := idQuery != ""
	for _, r := range idQuery {
		if r < '0' || r > '9' {
			isNumeric = false
			break
		}
	}

	// Tier 4: Exact ID lookup via entities(kind, id) PK
	if isNumeric {
		var sqlStr string
		var args []any
		if resp.KindFilter != "" {
			sqlStr = `
SELECT e.kind, e.id,
       COALESCE((
         SELECT s.value_json #>> '{}'
           FROM public.statements s
          WHERE s.kind = e.kind AND s.entity_id = e.id AND s.property IN ('name', 'title')
          ORDER BY s.rank DESC, s.guid ASC
          LIMIT 1
       ), ''),
       COALESCE((
         SELECT s.layer
           FROM public.statements s
          WHERE s.kind = e.kind AND s.entity_id = e.id AND s.property IN ('name', 'title')
          ORDER BY s.rank DESC, s.guid ASC
          LIMIT 1
       ), '')
  FROM public.entities e
 WHERE e.kind = $1 AND e.id = $2`
			args = []any{resp.KindFilter, idQuery}
		} else {
			sqlStr = `
SELECT e.kind, e.id,
       COALESCE((
         SELECT s.value_json #>> '{}'
           FROM public.statements s
          WHERE s.kind = e.kind AND s.entity_id = e.id AND s.property IN ('name', 'title')
          ORDER BY s.rank DESC, s.guid ASC
          LIMIT 1
       ), ''),
       COALESCE((
         SELECT s.layer
           FROM public.statements s
          WHERE s.kind = e.kind AND s.entity_id = e.id AND s.property IN ('name', 'title')
          ORDER BY s.rank DESC, s.guid ASC
          LIMIT 1
       ), '')
  FROM public.entities e
 WHERE e.id = $1`
			args = []any{idQuery}
		}
		rows, err := pool.Query(ctx, sqlStr, args...)
		if err != nil {
			return resp, fmt.Errorf("search exact id: %w", err)
		}
		for rows.Next() {
			var h SearchHit
			if err := rows.Scan(&h.Kind, &h.ID, &h.Name, &h.Layer); err != nil {
				rows.Close()
				return resp, fmt.Errorf("scan exact id hit: %w", err)
			}
			h.Tier = 4
			candidates = append(candidates, h)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return resp, fmt.Errorf("iterate exact id hits: %w", err)
		}
		rows.Close()
	}

	qLen := utf8.RuneCountInString(q)
	if qLen < 3 {
		// Short-circuit <3 chars to avoid 33ms+ seq scan on %xx%; exact ID still ran above.
		if !isNumeric {
			resp.ShortCircuited = true
		}
		resp.Hits, err = rankSearchHitsForQuery(ctx, pool, candidates, idQuery, limit)
		if err != nil {
			return resp, err
		}
		if err := enrichItemHits(ctx, pool, resp.Hits); err != nil {
			return resp, err
		}
		return resp, nil
	}

	// Tier 3 / 2 / 1: Name/title search via idx_stmt_name_trgm
	fetchCap := limit * 4
	if fetchCap < 100 {
		fetchCap = 100
	}

	escaped := escapeLike(q)
	prefixPat := escaped + "%"
	infixPat := "%" + escaped + "%"

	var trgmSQL string
	var trgmArgs []any
	if resp.KindFilter != "" {
		trgmSQL = `
SELECT kind, entity_id, name, layer, tier, sim
FROM (
  SELECT DISTINCT ON (s.kind, s.entity_id)
         s.kind,
         s.entity_id,
         s.value_json #>> '{}' AS name,
         s.layer,
         CASE
           WHEN lower(s.value_json #>> '{}') = lower($1) THEN 3
           WHEN (s.value_json #>> '{}') ILIKE $2 ESCAPE '\' THEN 2
           ELSE 1
         END AS tier,
         similarity(s.value_json #>> '{}', $1)::double precision AS sim
    FROM public.statements s
   WHERE s.property IN ('name', 'title')
     AND s.kind = $4
     AND (
       (s.value_json #>> '{}') ILIKE $3 ESCAPE '\'
       OR (s.value_json #>> '{}') % $1
     )
   ORDER BY s.kind, s.entity_id, s.rank DESC, s.guid ASC
) sub
ORDER BY tier DESC, sim DESC, lower(name) ASC, kind ASC, entity_id ASC
LIMIT $5`
		trgmArgs = []any{q, prefixPat, infixPat, resp.KindFilter, fetchCap}
	} else {
		trgmSQL = `
SELECT kind, entity_id, name, layer, tier, sim
FROM (
  SELECT DISTINCT ON (s.kind, s.entity_id)
         s.kind,
         s.entity_id,
         s.value_json #>> '{}' AS name,
         s.layer,
         CASE
           WHEN lower(s.value_json #>> '{}') = lower($1) THEN 3
           WHEN (s.value_json #>> '{}') ILIKE $2 ESCAPE '\' THEN 2
           ELSE 1
         END AS tier,
         similarity(s.value_json #>> '{}', $1)::double precision AS sim
    FROM public.statements s
   WHERE s.property IN ('name', 'title')
     AND (
       (s.value_json #>> '{}') ILIKE $3 ESCAPE '\'
       OR (s.value_json #>> '{}') % $1
     )
   ORDER BY s.kind, s.entity_id, s.rank DESC, s.guid ASC
) sub
ORDER BY tier DESC, sim DESC, lower(name) ASC, kind ASC, entity_id ASC
LIMIT $4`
		trgmArgs = []any{q, prefixPat, infixPat, fetchCap}
	}

	rows, err := pool.Query(ctx, trgmSQL, trgmArgs...)
	if err != nil {
		return resp, fmt.Errorf("search trgm: %w", err)
	}
	for rows.Next() {
		var h SearchHit
		if err := rows.Scan(&h.Kind, &h.ID, &h.Name, &h.Layer, &h.Tier, &h.Similarity); err != nil {
			rows.Close()
			return resp, fmt.Errorf("scan trgm hit: %w", err)
		}
		candidates = append(candidates, h)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return resp, fmt.Errorf("iterate trgm hits: %w", err)
	}
	rows.Close()

	resp.Hits, err = rankSearchHitsForQuery(ctx, pool, candidates, q, limit)
	if err != nil {
		return resp, err
	}
	if err := enrichItemHits(ctx, pool, resp.Hits); err != nil {
		return resp, err
	}
	return resp, nil
}

// rankSearchHitsForQuery merges candidates at a deeper fair-share cap, applies
// the locked tier-first rank (dwight W1-search review: exact name before
// prefixes before related records, with spell rank tie-breaks) and slices to
// the requested limit. Every SearchEntities caller (/search Ranked list,
// /api/v1/search and the omnibar dropdown, CLI) shares this one rank rule.
func rankSearchHitsForQuery(ctx context.Context, pool *pgxpool.Pool, candidates []SearchHit, query string, limit int) ([]SearchHit, error) {
	merged := MergeSearchHits(candidates, query, SearchTierMergeCap(limit))
	if len(merged) == 0 {
		return merged, nil
	}
	spellRanks, err := searchSpellRanks(ctx, pool, merged)
	if err != nil {
		return nil, err
	}
	ranked := RankSearchHitsTierFirst(merged, query, spellRanks)
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	return ranked, nil
}

// searchSpellRanks fetches the "subtext" statement for every candidate spell in
// ONE batched read-only query (same semantics as the /search page's
// SpellRankSubtexts) and parses "Rank N" values into entity ID -> rank.
func searchSpellRanks(ctx context.Context, pool *pgxpool.Pool, hits []SearchHit) (map[string]int, error) {
	seen := make(map[string]bool)
	var ids []string
	for _, h := range hits {
		if h.Kind != "spell" || seen[h.ID] {
			continue
		}
		seen[h.ID] = true
		ids = append(ids, h.ID)
	}
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `
SELECT DISTINCT ON (entity_id)
       entity_id, value_json #>> '{}'
  FROM public.statements
 WHERE kind = 'spell'
   AND property = 'subtext'
   AND entity_id = ANY($1)
 ORDER BY entity_id, rank DESC, guid ASC`, ids)
	if err != nil {
		return nil, fmt.Errorf("search spell ranks: %w", err)
	}
	defer rows.Close()

	ranks := make(map[string]int, len(ids))
	for rows.Next() {
		var id, subtext string
		if err := rows.Scan(&id, &subtext); err != nil {
			return nil, fmt.Errorf("scan spell rank: %w", err)
		}
		if n, _, ok := ParseSpellRank(subtext); ok {
			ranks[id] = n
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate spell ranks: %w", err)
	}
	return ranks, nil
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func enrichItemHits(ctx context.Context, pool *pgxpool.Pool, hits []SearchHit) error {
	var itemIDs []string
	for _, h := range hits {
		if h.Kind == "item" {
			itemIDs = append(itemIDs, h.ID)
		}
	}
	if len(itemIDs) == 0 {
		return nil
	}
	rows, err := pool.Query(ctx, `
SELECT DISTINCT ON (entity_id, property)
       entity_id, property, value_json #>> '{}'
  FROM public.statements
 WHERE kind = 'item'
   AND entity_id = ANY($1)
   AND property IN ('quality', 'icon_id')
 ORDER BY entity_id, property, rank DESC, guid ASC`, itemIDs)
	if err != nil {
		return fmt.Errorf("enrich item hits: %w", err)
	}
	defer rows.Close()

	type itemMeta struct {
		quality *int
		iconID  int64
	}
	metaMap := make(map[string]*itemMeta, len(itemIDs))
	for rows.Next() {
		var eid, prop, val string
		if err := rows.Scan(&eid, &prop, &val); err != nil {
			return fmt.Errorf("scan item meta: %w", err)
		}
		m := metaMap[eid]
		if m == nil {
			m = &itemMeta{}
			metaMap[eid] = m
		}
		if v, err := strconv.Atoi(val); err == nil {
			switch prop {
			case "quality":
				m.quality = &v
			case "icon_id":
				if v > 0 {
					m.iconID = int64(v)
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate item meta: %w", err)
	}

	for i := range hits {
		if hits[i].Kind == "item" {
			if m := metaMap[hits[i].ID]; m != nil {
				hits[i].Quality = m.quality
				hits[i].IconID = m.iconID
			}
		}
	}
	return nil
}
