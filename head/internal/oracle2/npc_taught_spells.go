package oracle2

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// NPC "Spells taught" reader over canonical PG trainer_service.trainers winners
// in public.v_field_provenance (physical table public.field_provenance_mat).
//
// PG shape (verified on prod RO): trainer_service.trainers winner rows have
// entity_id = spell id (text) and value_json = JSON array of per-trainer objects
// {npc_id (number), spell_id (number), level (required player level int),
// cost_copper (int), rank_text (optional string), attribution (optional string),
// source_layer, source_build, sources:[{attribution, ...}], ...}. To answer "what
// spells does NPC $1 teach" we expand ONLY trainer_service.trainers arrays and
// filter server-side on npc_id = $1 (numeric JSON values only), never loading
// unrelated arrays' rows to Go. Spell names and icon IDs for ONLY the matched
// spell IDs are fetched in one batched second query.

const (
	// TaughtSpellsKind and TaughtSpellsProperty identify the canonical rows.
	TaughtSpellsKind     = "trainer_service"
	TaughtSpellsProperty = "trainers"
	// TaughtSpellsPreviewLimit is the visible row count before the HTML drawer.
	TaughtSpellsPreviewLimit = 30
	// taughtSpellsQueryTimeout bounds both SQL reads per request.
	taughtSpellsQueryTimeout = 3 * time.Second
)

// TaughtSpellEntry is one deduplicated taught spell for an NPC. The JSON-facing
// fields (spell_id, name, level, cost_copper) are emitted via APIRow with an
// exact, consistent four-key schema; icon/rank/provenance fields support the
// HTML section and shared provenance map without adding extra API row keys.
type TaughtSpellEntry struct {
	SpellID     int64  `json:"spell_id"`
	Name        string `json:"name"`
	Level       int    `json:"level"`
	CostCopper  int64  `json:"cost_copper"`
	IconID      int64  `json:"-"`
	RankText    string `json:"-"`
	Attribution string `json:"-"`
	SourceLayer string `json:"-"`
	SourceBuild string `json:"-"`
	Layer       string `json:"-"`
	Source      string `json:"-"`
	TargetBuild string `json:"-"`
}

// APIRow returns the canonical API entry map for fields.taught_spells with the
// exact key set {spell_id (int64), name (string), level (int), cost_copper
// (int64)}. level is 0 when unrecorded and cost_copper is <= 0 when unrecorded;
// both keys are always present (consistent schema, documented in OpenAPI).
func (e TaughtSpellEntry) APIRow() map[string]any {
	return map[string]any{
		"spell_id":    e.SpellID,
		"name":        e.Name,
		"level":       e.Level,
		"cost_copper": e.CostCopper,
	}
}

// TaughtSpellsForNPC is the shared result for HTML and /api/v1 so both surfaces
// render the exact same deduplicated, sorted taught-spell set and provenance.
type TaughtSpellsForNPC struct {
	Rows []TaughtSpellEntry
}

// Total returns the deduplicated taught spell count (len(Rows)).
func (l *TaughtSpellsForNPC) Total() int {
	if l == nil {
		return 0
	}
	return len(l.Rows)
}

func sortedUniqueNonBlank(vals []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(vals))
	for _, v := range vals {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

// LayerText returns the contributing statement layers in deterministic order.
func (l *TaughtSpellsForNPC) LayerText() string {
	if l == nil {
		return ""
	}
	vals := make([]string, 0, len(l.Rows))
	for _, r := range l.Rows {
		vals = append(vals, r.Layer)
	}
	return strings.Join(sortedUniqueNonBlank(vals), " + ")
}

// SourceLayerText returns the contributing inner source layers from PG rows.
func (l *TaughtSpellsForNPC) SourceLayerText() string {
	if l == nil {
		return ""
	}
	vals := make([]string, 0, len(l.Rows))
	for _, r := range l.Rows {
		vals = append(vals, r.SourceLayer)
	}
	return strings.Join(sortedUniqueNonBlank(vals), " + ")
}

// AttributionText returns verbatim attribution credits read from the PG rows
// (never a hardcoded literal), deduplicated in sorted order.
func (l *TaughtSpellsForNPC) AttributionText() string {
	if l == nil {
		return ""
	}
	vals := make([]string, 0, len(l.Rows))
	for _, r := range l.Rows {
		vals = append(vals, r.Attribution)
	}
	return strings.Join(sortedUniqueNonBlank(vals), " / ")
}

// TargetBuild returns the contributing statement target_build read from PG
// rows (falling back to the row's source_build when statement target_build is
// empty; never an invented constant).
func (l *TaughtSpellsForNPC) TargetBuild() string {
	if l == nil {
		return ""
	}
	builds := make([]string, 0, len(l.Rows))
	srcBuilds := make([]string, 0, len(l.Rows))
	for _, r := range l.Rows {
		builds = append(builds, r.TargetBuild)
		srcBuilds = append(srcBuilds, r.SourceBuild)
	}
	if u := sortedUniqueNonBlank(builds); len(u) > 0 {
		return u[0]
	}
	if u := sortedUniqueNonBlank(srcBuilds); len(u) > 0 {
		return u[0]
	}
	return ""
}

// SourceText returns the contributing statement source strings from PG rows.
func (l *TaughtSpellsForNPC) SourceText() string {
	if l == nil {
		return ""
	}
	vals := make([]string, 0, len(l.Rows))
	for _, r := range l.Rows {
		vals = append(vals, r.Source)
	}
	return strings.Join(sortedUniqueNonBlank(vals), " + ")
}

// ProvenanceMap builds fields.taught_spells_provenance from real queried PG row
// provenance columns/elements (layer, attribution, target_build, source).
func (l *TaughtSpellsForNPC) ProvenanceMap() map[string]any {
	return map[string]any{
		"layer":        l.LayerText(),
		"attribution":  l.AttributionText(),
		"target_build": l.TargetBuild(),
		"source":       l.SourceText(),
	}
}

// taughtSpellsForNPCSQL expands only trainer_service.trainers winner arrays and
// filters elements server-side by numeric npc_id matching $1 (bound as text of
// the integer npcID). npc_id uses text equality plus jsonb_typeof = 'number' so:
//   - JSON string values like "328" never match (numeric npc_id only),
//   - non-numeric npc_id values (e.g. "abc", objects) can NEVER throw a SQL
//     integer cast error (there is no ::int cast in WHERE at all),
//   - regex extraction of spell_id/level/cost_copper lives ONLY in the SELECT
//     target list guarded by CASE so it runs solely on this NPC's matched rows
//     and never throws on malformed text or overflows bigint.
//
// Do NOT add a WHERE predicate on spell_id here: PostgreSQL would push it into
// the jsonb_array_elements filter and regex-test all 29,429 elements (~65 ms
// instead of ~12 ms warm, measured via EXPLAIN ANALYZE on prod RO).
const taughtSpellsForNPCSQL = `
SELECT
  CASE WHEN jsonb_typeof(e.elem->'spell_id') = 'number' THEN CASE WHEN (e.elem->>'spell_id') ~ '^[0-9]{1,15}$' THEN (e.elem->>'spell_id')::bigint END END AS spell_id,
  CASE WHEN (e.elem->>'level') ~ '^-?[0-9]{1,10}$' THEN (e.elem->>'level')::int ELSE 0 END AS level,
  CASE WHEN (e.elem->>'cost_copper') ~ '^-?[0-9]{1,15}$' THEN (e.elem->>'cost_copper')::bigint ELSE 0 END AS cost_copper,
  COALESCE(e.elem->>'rank_text', '') AS rank_text,
  COALESCE(NULLIF(e.elem->>'attribution', ''), (
    SELECT s.src->>'attribution'
    FROM jsonb_array_elements(CASE WHEN jsonb_typeof(e.elem->'sources') = 'array' THEN e.elem->'sources' ELSE '[]'::jsonb END) AS s(src)
    WHERE COALESCE(s.src->>'attribution', '') <> ''
    LIMIT 1
  ), '') AS attribution,
  COALESCE(e.elem->>'source_layer', '') AS source_layer,
  COALESCE(e.elem->>'source_build', '') AS source_build,
  v.layer,
  COALESCE(v.source, '') AS source,
  COALESCE(v.target_build, '') AS target_build
FROM public.v_field_provenance v
CROSS JOIN LATERAL jsonb_array_elements(v.value_json) AS e(elem)
WHERE v.kind = 'trainer_service' AND v.property = 'trainers'
  AND jsonb_typeof(v.value_json) = 'array'
  AND e.elem->>'npc_id' = $1
  AND jsonb_typeof(e.elem->'npc_id') = 'number'`

// taughtSpellsMetaSQL batch-fetches non-blank string names and numeric icon
// IDs from v_field_provenance for ONLY the matched spell IDs ($1 text[]).
const taughtSpellsMetaSQL = `
SELECT entity_id, property, value_json #>> '{}' AS val
FROM public.v_field_provenance
WHERE kind = 'spell' AND property IN ('name', 'icon_id')
  AND entity_id = ANY($1::text[])
  AND ((property = 'name' AND jsonb_typeof(value_json) = 'string')
       OR (property = 'icon_id' AND jsonb_typeof(value_json) = 'number'))
ORDER BY entity_id, property`

// Function seams swapped ONLY in package tests (never in production paths).
var (
	fetchTaughtSpellCandidates = queryTaughtSpellCandidatesPG
	fetchTaughtSpellMeta       = queryTaughtSpellMetaPG
)

func queryTaughtSpellCandidatesPG(ctx context.Context, pool *pgxpool.Pool, npcID int64) ([]TaughtSpellEntry, error) {
	if pool == nil {
		return nil, fmt.Errorf("taught spells query: nil pg pool")
	}
	rows, err := pool.Query(ctx, taughtSpellsForNPCSQL, strconv.FormatInt(npcID, 10))
	if err != nil {
		return nil, fmt.Errorf("query trainer_service rows: %w", err)
	}
	defer rows.Close()
	out := make([]TaughtSpellEntry, 0, 64)
	for rows.Next() {
		var e TaughtSpellEntry
		var sid *int64
		if err := rows.Scan(&sid, &e.Level, &e.CostCopper, &e.RankText, &e.Attribution,
			&e.SourceLayer, &e.SourceBuild, &e.Layer, &e.Source, &e.TargetBuild); err != nil {
			return nil, fmt.Errorf("scan taught spell row: %w", err)
		}
		if sid == nil || *sid <= 0 {
			continue
		}
		e.SpellID = *sid
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate taught spell rows: %w", err)
	}
	return out, nil
}

func queryTaughtSpellMetaPG(ctx context.Context, pool *pgxpool.Pool, spellIDs []string) (map[int64]string, map[int64]int64, error) {
	names := map[int64]string{}
	icons := map[int64]int64{}
	if pool == nil {
		return nil, nil, fmt.Errorf("taught spells meta query: nil pg pool")
	}
	if len(spellIDs) == 0 {
		return names, icons, nil
	}
	rows, err := pool.Query(ctx, taughtSpellsMetaSQL, spellIDs)
	if err != nil {
		return nil, nil, fmt.Errorf("query spell name/icon meta: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var entityID, prop, val string
		if err := rows.Scan(&entityID, &prop, &val); err != nil {
			return nil, nil, fmt.Errorf("scan spell meta row: %w", err)
		}
		id, perr := strconv.ParseInt(strings.TrimSpace(entityID), 10, 64)
		if perr != nil || id <= 0 {
			continue
		}
		switch prop {
		case "name":
			if _, exists := names[id]; !exists && strings.TrimSpace(val) != "" {
				names[id] = val
			}
		case "icon_id":
			if n, ierr := strconv.ParseInt(strings.TrimSpace(val), 10, 64); ierr == nil && n > 0 {
				icons[id] = n
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("iterate spell meta rows: %w", err)
	}
	return names, icons, nil
}

// taughtSpellCandidateBetter reports whether a is preferred over b for the
// same spell_id during deduplication. Exact tie-break chain (in order):
//  1. Prefer non-blank Name over blank Name.
//  2. Prefer positive Level (> 0) over non-positive Level; if both positive,
//     smaller Level wins.
//  3. Prefer positive CostCopper (> 0) over non-positive CostCopper; if both
//     positive, smaller CostCopper wins.
//  4. Smaller SpellID wins (identity tie-break within one spell_id group).
//  5. Final deterministic tie-break on PG provenance/text columns ascending
//     (SourceLayer, RankText, Layer, Source, SourceBuild, TargetBuild,
//     Attribution) so the winner never depends on SQL row arrival order.
func taughtSpellCandidateBetter(a, b TaughtSpellEntry) bool {
	if ab, bb := strings.TrimSpace(a.Name) != "", strings.TrimSpace(b.Name) != ""; ab != bb {
		return ab
	}
	if ap, bp := a.Level > 0, b.Level > 0; ap != bp {
		return ap
	} else if ap && a.Level != b.Level {
		return a.Level < b.Level
	}
	if ap, bp := a.CostCopper > 0, b.CostCopper > 0; ap != bp {
		return ap
	} else if ap && a.CostCopper != b.CostCopper {
		return a.CostCopper < b.CostCopper
	}
	if a.SpellID != b.SpellID {
		return a.SpellID < b.SpellID
	}
	ta := []string{a.SourceLayer, a.RankText, a.Layer, a.Source, a.SourceBuild, a.TargetBuild, a.Attribution}
	tb := []string{b.SourceLayer, b.RankText, b.Layer, b.Source, b.SourceBuild, b.TargetBuild, b.Attribution}
	for i := range ta {
		if ta[i] != tb[i] {
			return ta[i] < tb[i]
		}
	}
	return false
}

// dedupeAndSortTaughtSpells deduplicates candidates by spell_id using
// taughtSpellCandidateBetter and sorts the result deterministically by
// (level > 0 ? level : 999999) ASC, spell_id ASC — i.e. ascending required
// player level with unknown/zero levels last, then spell_id ascending.
// Always returns a non-nil slice.
func dedupeAndSortTaughtSpells(cands []TaughtSpellEntry) []TaughtSpellEntry {
	best := make(map[int64]TaughtSpellEntry, len(cands))
	for _, c := range cands {
		if c.SpellID <= 0 {
			continue
		}
		cur, ok := best[c.SpellID]
		if !ok || taughtSpellCandidateBetter(c, cur) {
			best[c.SpellID] = c
		}
	}
	out := make([]TaughtSpellEntry, 0, len(best))
	for _, e := range best {
		out = append(out, e)
	}
	levelKey := func(lv int) int {
		if lv > 0 {
			return lv
		}
		return 999999
	}
	sort.Slice(out, func(i, j int) bool {
		ki, kj := levelKey(out[i].Level), levelKey(out[j].Level)
		if ki != kj {
			return ki < kj
		}
		return out[i].SpellID < out[j].SpellID
	})
	return out
}

// QueryTaughtSpellsForNPC reads and deduplicates all spells taught by npcID from
// canonical PG trainer_service.trainers winners, resolving spell names and
// icon IDs from v_field_provenance for the matched spell IDs only. Reads are
// bounded by a 3s context timeout (also respecting any shorter caller deadline).
// Non-trainer NPCs return a non-nil result with Rows len 0 and nil error.
// Callers treat any error as fail-open (omit the section/fields cleanly).
func QueryTaughtSpellsForNPC(ctx context.Context, pool *pgxpool.Pool, npcID int64) (*TaughtSpellsForNPC, error) {
	if npcID <= 0 {
		return &TaughtSpellsForNPC{Rows: []TaughtSpellEntry{}}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, taughtSpellsQueryTimeout)
	defer cancel()

	cands, err := fetchTaughtSpellCandidates(ctx, pool, npcID)
	if err != nil {
		return nil, fmt.Errorf("query taught spells for npc: %w", err)
	}
	idSet := map[string]bool{}
	var idStrs []string
	for _, c := range cands {
		if c.SpellID <= 0 {
			continue
		}
		s := strconv.FormatInt(c.SpellID, 10)
		if !idSet[s] {
			idSet[s] = true
			idStrs = append(idStrs, s)
		}
	}
	sort.Slice(idStrs, func(i, j int) bool {
		a, _ := strconv.ParseInt(idStrs[i], 10, 64)
		b, _ := strconv.ParseInt(idStrs[j], 10, 64)
		return a < b
	})

	names := map[int64]string{}
	icons := map[int64]int64{}
	if len(idStrs) > 0 {
		names, icons, err = fetchTaughtSpellMeta(ctx, pool, idStrs)
		if err != nil {
			return nil, fmt.Errorf("query taught spell meta for npc: %w", err)
		}
	}
	for i := range cands {
		cands[i].Name = names[cands[i].SpellID]
		cands[i].IconID = icons[cands[i].SpellID]
	}
	return &TaughtSpellsForNPC{Rows: dedupeAndSortTaughtSpells(cands)}, nil
}
