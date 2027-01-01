// Package pgcanonpromote rebuilds canonical lifted statements purely from
// Ledger statement_assertions and existing entities. It never writes Vault
// or Ledger tables and never writes entities.
package pgcanonpromote

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed materialize_body.sql
var materializeSQL string

// MaterializeSQL returns the embedded field-provenance materialization body.
func MaterializeSQL() string { return materializeSQL }

const ProdDBName = "oracle_v3_gqfill_f882c777"

// AllowWrite enforces the prod interlock for apply runs.
func AllowWrite(dbname string, apply, allowProd bool, confirmDB string) error {
	if !apply {
		return nil
	}
	if dbname == ProdDBName {
		if !allowProd {
			return fmt.Errorf("refusing to write to database %q: prod writes require --allow-prod-canonical-promote", dbname)
		}
		if confirmDB != ProdDBName {
			return fmt.Errorf("refusing to write to database %q: prod writes require --confirm-db=%s", dbname, ProdDBName)
		}
	}
	return nil
}

// Recipe is one registered Ledger-to-canonical promotion.
type Recipe struct {
	Layer   string
	Select  string
	RefURL  string
	RefNote string
}

const recipeClientItemSpellTrigger = `SELECT
  format('lifted:item:%s:spell_trigger:%s:%s', sa.entity_id, sa.value_json->>'spell_id', sa.value_json->>'trigger_type') AS guid,
  'item'::text AS kind,
  sa.entity_id,
  'spell_trigger'::text AS property,
  sa.value_json,
  'normal'::text AS rank,
  'client:item-spell-trigger'::text AS layer,
  'client:ItemXItemEffect+ItemEffect'::text AS source,
  NULL::text AS source_commit,
  '1.60.1.71619'::text AS target_build,
  NULL::text AS retrieved_at
FROM public.statement_assertions sa
WHERE sa.layer = 'client:item-spell-trigger' AND sa.property = 'spell_trigger'
  AND EXISTS (SELECT 1 FROM public.entities e WHERE e.kind='item' AND e.id = sa.entity_id)
  AND EXISTS (SELECT 1 FROM public.entities e WHERE e.kind='spell' AND e.id = (sa.value_json->>'spell_id'))`

const recipeAnnotWhatItDrops = `SELECT
      format('lifted:item_source:%s:dropped_by:%s', t.entity_id, 'whatitdrops') AS guid,
      'item_source'::text AS kind,
      t.entity_id,
      'dropped_by'::text AS property,
      jsonb_build_object('npcs', t.npcs_json, 'count', jsonb_array_length(t.npcs_json), 'source', 'annot:whatitdrops Forever Vanilla'::text, 'source_commit', t.src_commit, 'attribution', 'WhatItDrops (GPL-3.0): CMaNGOS classic-db (GPL-3.0), Forever Drop Tables contributors (CC BY-SA 4.0), LibForeverLoot (MIT / Efficient Games CC BY 4.0), ForeverDB (GPL-3.0)'::text) AS value_json,
      'normal'::text AS rank,
      'annot:whatitdrops'::text AS layer,
      'annot:whatitdrops Forever Vanilla'::text AS source,
      t.src_commit AS source_commit,
      '1.60.1.71619'::text AS target_build,
      NULL::text AS retrieved_at
    FROM (
      SELECT sa.entity_id, MAX(sa.source_commit) AS src_commit,
             jsonb_agg(jsonb_build_object('npc_id', (sa.value_json->>'npc_id')::bigint, 'chance_per_10000', COALESCE((sa.value_json->>'chance_per_10000')::bigint, 0)) ORDER BY (sa.value_json->>'npc_id')::bigint) AS npcs_json
      FROM public.statement_assertions sa
      WHERE sa.layer = 'annot:whatitdrops' AND sa.property = 'drop_rate' AND sa.origin_key IN ('whatitdrops-drop-tables','whatitdrops-early','whatitdrops-cmangos')
        AND EXISTS (SELECT 1 FROM public.entities e WHERE e.kind='item' AND e.id = sa.entity_id)
        AND EXISTS (SELECT 1 FROM public.entities e WHERE e.kind='npc' AND e.id = (sa.value_json->>'npc_id'))
      GROUP BY sa.entity_id
    ) t
    WHERE EXISTS (SELECT 1 FROM public.entities e WHERE e.kind='item_source' AND e.id = t.entity_id)`

const recipeAnnotDondataQuestRates = `SELECT
      format('lifted:item_source:%s:dropped_by:%s', t.entity_id, 'dondata') AS guid,
      'item_source'::text AS kind,
      t.entity_id,
      'dropped_by'::text AS property,
      jsonb_build_object('npcs', t.npcs_json, 'count', jsonb_array_length(t.npcs_json), 'source', 'annot:dondata-quest-rates ForeverDB QuestRates'::text, 'source_commit', t.src_commit, 'attribution', 'Data from ForeverDB.net (https://foreverdb.net)'::text) AS value_json,
      'normal'::text AS rank,
      'annot:dondata-quest-rates'::text AS layer,
      'annot:dondata-quest-rates ForeverDB QuestRates'::text AS source,
      t.src_commit AS source_commit,
      '1.60.1.71619'::text AS target_build,
      NULL::text AS retrieved_at
    FROM (
      SELECT sa.entity_id, MAX(sa.source_commit) AS src_commit,
             jsonb_agg(jsonb_build_object('npc_id', (sa.value_json->>'npc_id')::bigint, 'chance_per_10000', COALESCE((sa.value_json->>'chance_per_10000')::bigint, 0)) ORDER BY (sa.value_json->>'npc_id')::bigint) AS npcs_json
      FROM public.statement_assertions sa
      WHERE sa.layer = 'annot:dondata-quest-rates' AND sa.property = 'drop_rate' AND sa.origin_key IN ('foreverdb-quest-rates')
        AND EXISTS (SELECT 1 FROM public.entities e WHERE e.kind='item' AND e.id = sa.entity_id)
        AND EXISTS (SELECT 1 FROM public.entities e WHERE e.kind='npc' AND e.id = (sa.value_json->>'npc_id'))
      GROUP BY sa.entity_id
    ) t
    WHERE EXISTS (SELECT 1 FROM public.entities e WHERE e.kind='item_source' AND e.id = t.entity_id)`

const recipeWorldCMaNGOS = `SELECT
  format('lifted:npc_spawn:%s:interior:%s', t.entity_id, t.map_id::text) AS guid,
  'npc_spawn'::text AS kind,
  t.entity_id,
  'interior_points'::text AS property,
  jsonb_agg(t.pt ORDER BY t.assertion_id) AS value_json,
  'normal'::text AS rank,
  'world:cmangos'::text AS layer,
  'world:cmangos creature_1_12_1'::text AS source,
  t.src_commit AS source_commit,
  '1.60.1.71619'::text AS target_build,
  NULL::text AS retrieved_at
FROM (
  SELECT sa.assertion_id, sa.entity_id, (sa.value_json->>'map_id')::bigint AS map_id, sa.value_json AS pt, sa.source_commit AS src_commit
  FROM public.statement_assertions sa
  WHERE sa.layer = 'world:cmangos' AND sa.property = 'interior_point'
    AND EXISTS (SELECT 1 FROM public.entities e WHERE e.kind='npc' AND e.id = sa.entity_id)
    AND EXISTS (SELECT 1 FROM public.entities e WHERE e.kind='npc_spawn' AND e.id = sa.entity_id)
) t
GROUP BY t.entity_id, t.map_id, t.src_commit`

var recipesByLayer = map[string]Recipe{
	"client:item-spell-trigger": {
		Layer:   "client:item-spell-trigger",
		Select:  recipeClientItemSpellTrigger,
		RefURL:  "",
		RefNote: "client DB2 ItemXItemEffect+ItemEffect (build 1.60.1.71619)",
	},
	"annot:whatitdrops": {
		Layer:   "annot:whatitdrops",
		Select:  recipeAnnotWhatItDrops,
		RefURL:  "https://github.com/SokratisV/WhatItDrops",
		RefNote: "WhatItDrops Forever Vanilla loot (GPL-3.0)",
	},
	"annot:dondata-quest-rates": {
		Layer:   "annot:dondata-quest-rates",
		Select:  recipeAnnotDondataQuestRates,
		RefURL:  "https://foreverdb.net",
		RefNote: "Data from ForeverDB.net (https://foreverdb.net)",
	},
	"world:cmangos": {
		Layer:   "world:cmangos",
		Select:  recipeWorldCMaNGOS,
		RefURL:  "https://github.com/cmangos/classic-db",
		RefNote: "CMaNGOS classic-db creature_1_12_1 interior projection",
	},
}

// RegisteredLayers returns the four registered layer names sorted.
func RegisteredLayers() []string {
	out := make([]string, 0, len(recipesByLayer))
	for k := range recipesByLayer {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// RecipeFor returns a registered recipe by layer.
func RecipeFor(layer string) (Recipe, bool) {
	r, ok := recipesByLayer[layer]
	return r, ok
}

// DefaultLayers is the sorted registered set.
func DefaultLayers() []string { return RegisteredLayers() }

// ParseLayers parses and validates a comma-separated layer list.
func ParseLayers(s string) ([]string, error) {
	if strings.TrimSpace(s) == "" {
		return nil, fmt.Errorf("--layers must not be empty")
	}
	parts := strings.Split(s, ",")
	seen := map[string]bool{}
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return nil, fmt.Errorf("--layers contains an empty element")
		}
		if _, ok := recipesByLayer[p]; !ok {
			return nil, fmt.Errorf("unregistered layer %q (valid: %s)", p, strings.Join(RegisteredLayers(), ","))
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

// ValidateLayers validates an already-split layer list.
func ValidateLayers(layers []string) ([]string, error) {
	if len(layers) == 0 {
		return nil, fmt.Errorf("--layers must not be empty")
	}
	seen := map[string]bool{}
	var out []string
	for _, p := range layers {
		p = strings.TrimSpace(p)
		if p == "" {
			return nil, fmt.Errorf("--layers contains an empty element")
		}
		if _, ok := recipesByLayer[p]; !ok {
			return nil, fmt.Errorf("unregistered layer %q (valid: %s)", p, strings.Join(RegisteredLayers(), ","))
		}
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Querier is satisfied by pgx.Tx and *pgxpool.Pool.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func projectedUnion(layers []string) string {
	parts := make([]string, 0, len(layers))
	for _, layer := range layers {
		r := recipesByLayer[layer]
		parts = append(parts, "("+r.Select+")")
	}
	return strings.Join(parts, "\nUNION ALL\n")
}

func zeroCounts(layers []string) map[string]int64 {
	m := make(map[string]int64, len(layers))
	for _, l := range layers {
		m[l] = 0
	}
	return m
}

const unknownNullsSQL = `SELECT count(*) FROM public.statement_assertions sa
WHERE sa.layer = ANY($1::text[]) AND sa.property = 'drop_rate'
  AND (sa.value_json->>'chance_per_10000') IS NULL
  AND ((sa.layer = 'annot:whatitdrops' AND sa.origin_key IN ('whatitdrops-drop-tables','whatitdrops-early','whatitdrops-cmangos'))
    OR (sa.layer = 'annot:dondata-quest-rates' AND sa.origin_key IN ('foreverdb-quest-rates')))
  AND EXISTS (SELECT 1 FROM public.entities e WHERE e.kind='item' AND e.id = sa.entity_id)
  AND EXISTS (SELECT 1 FROM public.entities e WHERE e.kind='npc' AND e.id = (sa.value_json->>'npc_id'))`

// DryRunResult is the dry-run comparison output.
type DryRunResult struct {
	Apply                      bool             `json:"apply"`
	Layers                     []string         `json:"layers"`
	ProjectedCounts            map[string]int64 `json:"projected_counts"`
	CurrentCounts              map[string]int64 `json:"current_counts"`
	MissingGuids               int64            `json:"missing_guids"`
	ExtraGuids                 int64            `json:"extra_guids"`
	ChangedRows                int64            `json:"changed_rows"`
	MatchesCurrentCanonical    bool             `json:"matches_current_canonical"`
	UnknownDropRateNullsMapped int64            `json:"unknown_drop_rate_nulls_mapped_to_zero"`
}

// DryRun computes projected vs current canonical using only SELECTs.
func DryRun(ctx context.Context, q Querier, layers []string) (DryRunResult, error) {
	var res DryRunResult
	validated, err := ValidateLayers(layers)
	if err != nil {
		return res, err
	}
	layers = validated
	res.Layers = layers
	res.ProjectedCounts = zeroCounts(layers)
	res.CurrentCounts = zeroCounts(layers)
	unionSQL := projectedUnion(layers)

	rows, err := q.Query(ctx, `SELECT layer, count(*) FROM (`+unionSQL+`) p GROUP BY layer`)
	if err != nil {
		return res, fmt.Errorf("projected counts: %w", err)
	}
	for rows.Next() {
		var layer string
		var n int64
		if err := rows.Scan(&layer, &n); err != nil {
			rows.Close()
			return res, err
		}
		res.ProjectedCounts[layer] = n
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, err
	}
	rows.Close()

	rows, err = q.Query(ctx, `SELECT layer, count(*) FROM public.statements WHERE layer = ANY($1::text[]) GROUP BY layer`, layers)
	if err != nil {
		return res, fmt.Errorf("current counts: %w", err)
	}
	for rows.Next() {
		var layer string
		var n int64
		if err := rows.Scan(&layer, &n); err != nil {
			rows.Close()
			return res, err
		}
		res.CurrentCounts[layer] = n
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, err
	}
	rows.Close()

	compareSQL := `WITH projected AS (
` + unionSQL + `
), current_rows AS (
  SELECT guid, kind, entity_id, property, value_json, rank, layer, source, source_commit, target_build, retrieved_at
  FROM public.statements WHERE layer = ANY($1::text[])
)
SELECT
  (SELECT count(*) FROM projected p WHERE NOT EXISTS (SELECT 1 FROM current_rows c WHERE c.guid = p.guid)),
  (SELECT count(*) FROM current_rows c WHERE NOT EXISTS (SELECT 1 FROM projected p WHERE p.guid = c.guid)),
  (SELECT count(*) FROM projected p JOIN current_rows c ON c.guid = p.guid
   WHERE p.kind IS DISTINCT FROM c.kind
      OR p.entity_id IS DISTINCT FROM c.entity_id
      OR p.property IS DISTINCT FROM c.property
      OR p.value_json::text IS DISTINCT FROM c.value_json::text
      OR p.rank IS DISTINCT FROM c.rank
      OR p.layer IS DISTINCT FROM c.layer
      OR COALESCE(p.source,'') IS DISTINCT FROM COALESCE(c.source,'')
      OR COALESCE(p.source_commit,'') IS DISTINCT FROM COALESCE(c.source_commit,'')
      OR COALESCE(p.target_build,'') IS DISTINCT FROM COALESCE(c.target_build,'')
      OR COALESCE(p.retrieved_at,'') IS DISTINCT FROM COALESCE(c.retrieved_at,''))`
	var missing, extra, changed int64
	if err := q.QueryRow(ctx, compareSQL, layers).Scan(&missing, &extra, &changed); err != nil {
		return res, fmt.Errorf("compare projected vs current: %w", err)
	}
	res.MissingGuids = missing
	res.ExtraGuids = extra
	res.ChangedRows = changed
	res.MatchesCurrentCanonical = missing == 0 && extra == 0 && changed == 0

	var unknown int64
	if err := q.QueryRow(ctx, unknownNullsSQL, layers).Scan(&unknown); err != nil {
		return res, fmt.Errorf("unknown drop rate nulls: %w", err)
	}
	res.UnknownDropRateNullsMapped = unknown
	return res, nil
}

// ComputeReproHashTx computes the canonical reprohash using any Querier.
func ComputeReproHashTx(ctx context.Context, q Querier) (string, error) {
	h := sha256.New()
	sRows, err := q.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(source_commit, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements
 ORDER BY guid`)
	if err != nil {
		return "", fmt.Errorf("query statements: %w", err)
	}
	for sRows.Next() {
		var guid, kind, eid, prop, val, rank, layer, src, srcCommit, build, ret string
		if err := sRows.Scan(&guid, &kind, &eid, &prop, &val, &rank, &layer, &src, &srcCommit, &build, &ret); err != nil {
			sRows.Close()
			return "", fmt.Errorf("scan statement: %w", err)
		}
		fmt.Fprintf(h, "S\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\n",
			guid, kind, eid, prop, val, rank, layer, src, srcCommit, build, ret)
	}
	if err := sRows.Err(); err != nil {
		sRows.Close()
		return "", fmt.Errorf("iterate statements: %w", err)
	}
	sRows.Close()

	qRows, err := q.Query(ctx, `
SELECT guid, qualifier, COALESCE(value_json::text, '')
  FROM public.qualifiers
 ORDER BY guid, qualifier`)
	if err != nil {
		return "", fmt.Errorf("query qualifiers: %w", err)
	}
	for qRows.Next() {
		var guid, qual, val string
		if err := qRows.Scan(&guid, &qual, &val); err != nil {
			qRows.Close()
			return "", fmt.Errorf("scan qualifier: %w", err)
		}
		fmt.Fprintf(h, "Q\x00%s\x00%s\x00%s\n", guid, qual, val)
	}
	if err := qRows.Err(); err != nil {
		qRows.Close()
		return "", fmt.Errorf("iterate qualifiers: %w", err)
	}
	qRows.Close()

	eRows, err := q.Query(ctx, `
SELECT kind, id
  FROM public.entities
 ORDER BY kind, id`)
	if err != nil {
		return "", fmt.Errorf("query entities: %w", err)
	}
	for eRows.Next() {
		var kind, id string
		if err := eRows.Scan(&kind, &id); err != nil {
			eRows.Close()
			return "", fmt.Errorf("scan entity: %w", err)
		}
		fmt.Fprintf(h, "E\x00%s\x00%s\n", kind, id)
	}
	if err := eRows.Err(); err != nil {
		eRows.Close()
		return "", fmt.Errorf("iterate entities: %w", err)
	}
	eRows.Close()
	return hex.EncodeToString(h.Sum(nil)), nil
}

// EnsureSchema creates the audit table idempotently.
func EnsureSchema(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS public.pg_canon_promote_runs (
  run_id bigserial PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT now(),
  code_sha text NOT NULL DEFAULT '',
  layers text[] NOT NULL,
  projected_counts jsonb NOT NULL,
  statement_count bigint NOT NULL,
  references_count bigint NOT NULL,
  reprohash_before text NOT NULL,
  reprohash_after text NOT NULL,
  reprohash_unchanged boolean NOT NULL
)`)
	if err != nil {
		return fmt.Errorf("ensure schema: %w", err)
	}
	return nil
}

// ApplyOptions controls an apply run.
type ApplyOptions struct {
	Layers                   []string
	CodeSHA                  string
	ExpectReprohash          string
	ExpectReprohashUnchanged bool
}

// ApplyResult is the apply output.
type ApplyResult struct {
	Apply                      bool             `json:"apply"`
	Layers                     []string         `json:"layers"`
	ProjectedCounts            map[string]int64 `json:"projected_counts"`
	StatementCount             int64            `json:"statement_count"`
	ReferencesCount            int64            `json:"references_count"`
	EntitiesBefore             int64            `json:"entities_before"`
	EntitiesAfter              int64            `json:"entities_after"`
	ReprohashBefore            string           `json:"reprohash_before"`
	ReprohashAfter             string           `json:"reprohash_after"`
	ReprohashUnchanged         bool             `json:"reprohash_unchanged"`
	UnknownDropRateNullsMapped int64            `json:"unknown_drop_rate_nulls_mapped_to_zero"`
	FieldProvenanceMatRows     int64            `json:"field_provenance_mat_rows"`
}

// Apply rebuilds selected canonical layers in one transaction.
func Apply(ctx context.Context, pool *pgxpool.Pool, opts ApplyOptions) (ApplyResult, error) {
	var res ApplyResult
	layers, err := ValidateLayers(opts.Layers)
	if err != nil {
		return res, err
	}
	res.Layers = layers
	res.Apply = true
	tx, err := pool.Begin(ctx)
	if err != nil {
		return res, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `SET LOCAL work_mem = '256MB'`); err != nil {
		return res, fmt.Errorf("set local work_mem: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(72780401)`); err != nil {
		return res, fmt.Errorf("advisory lock: %w", err)
	}
	reproBefore, err := ComputeReproHashTx(ctx, tx)
	if err != nil {
		return res, err
	}
	res.ReprohashBefore = reproBefore

	var entitiesBefore int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.entities`).Scan(&entitiesBefore); err != nil {
		return res, fmt.Errorf("entities count: %w", err)
	}
	res.EntitiesBefore = entitiesBefore

	// Projected counts and unknown nulls inside tx.
	projected := zeroCounts(layers)
	unionSQL := projectedUnion(layers)
	rows, err := tx.Query(ctx, `SELECT layer, count(*) FROM (`+unionSQL+`) p GROUP BY layer`)
	if err != nil {
		return res, fmt.Errorf("projected counts: %w", err)
	}
	for rows.Next() {
		var layer string
		var n int64
		if err := rows.Scan(&layer, &n); err != nil {
			rows.Close()
			return res, err
		}
		projected[layer] = n
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, err
	}
	rows.Close()
	res.ProjectedCounts = projected
	var totalProjected int64
	for _, n := range projected {
		totalProjected += n
	}
	var unknown int64
	if err := tx.QueryRow(ctx, unknownNullsSQL, layers).Scan(&unknown); err != nil {
		return res, fmt.Errorf("unknown drop rate nulls: %w", err)
	}
	res.UnknownDropRateNullsMapped = unknown

	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE IF NOT EXISTS pg_promote_old_guids (guid text PRIMARY KEY) ON COMMIT DROP`); err != nil {
		return res, fmt.Errorf("create temp old guids: %w", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO pg_promote_old_guids (guid) SELECT guid FROM public.statements WHERE layer = ANY($1::text[])`, layers); err != nil {
		return res, fmt.Errorf("record old guids: %w", err)
	}
	tag, err := tx.Exec(ctx, `DELETE FROM public.statements WHERE layer = ANY($1::text[])`, layers)
	if err != nil {
		return res, fmt.Errorf("delete selected statements: %w", err)
	}
	_ = tag

	insertSQL := `INSERT INTO public.statements (guid, kind, entity_id, property, value_json, rank, layer, source, source_commit, target_build, retrieved_at) ` + unionSQL
	tag, err = tx.Exec(ctx, insertSQL)
	if err != nil {
		return res, fmt.Errorf("insert projected statements: %w", err)
	}
	if tag.RowsAffected() != totalProjected {
		return res, fmt.Errorf("inserted statements %d != projected total %d", tag.RowsAffected(), totalProjected)
	}
	res.StatementCount = tag.RowsAffected()

	// Per-layer inserted counts must equal projected counts.
	inserted := zeroCounts(layers)
	rows, err = tx.Query(ctx, `SELECT layer, count(*) FROM public.statements WHERE layer = ANY($1::text[]) GROUP BY layer`, layers)
	if err != nil {
		return res, fmt.Errorf("inserted counts: %w", err)
	}
	for rows.Next() {
		var layer string
		var n int64
		if err := rows.Scan(&layer, &n); err != nil {
			rows.Close()
			return res, err
		}
		inserted[layer] = n
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, err
	}
	rows.Close()
	for _, layer := range layers {
		if inserted[layer] != projected[layer] {
			return res, fmt.Errorf("layer %s inserted %d != projected %d", layer, inserted[layer], projected[layer])
		}
	}

	var containmentBad int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statements s WHERE s.layer = ANY($1::text[]) AND NOT EXISTS (SELECT 1 FROM public.entities e WHERE e.kind = s.kind AND e.id = s.entity_id)`, layers).Scan(&containmentBad); err != nil {
		return res, fmt.Errorf("containment check: %w", err)
	}
	if containmentBad != 0 {
		return res, fmt.Errorf("entity containment violations: %d", containmentBad)
	}
	var entitiesMid int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.entities`).Scan(&entitiesMid); err != nil {
		return res, err
	}
	if entitiesMid != entitiesBefore {
		return res, fmt.Errorf("entities count changed during promote: before %d mid %d", entitiesBefore, entitiesMid)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM public.references_ WHERE guid IN (SELECT guid FROM pg_promote_old_guids) OR guid IN (SELECT guid FROM public.statements WHERE layer = ANY($1::text[]) AND guid LIKE 'lifted:%')`, layers); err != nil {
		return res, fmt.Errorf("delete old references: %w", err)
	}
	var refsTotal int64
	for _, layer := range layers {
		r := recipesByLayer[layer]
		rtag, err := tx.Exec(ctx, `INSERT INTO public.references_ (guid, ref_url, ref_note) SELECT guid, $1, $2 FROM (`+r.Select+`) p`, r.RefURL, r.RefNote)
		if err != nil {
			return res, fmt.Errorf("insert references for %s: %w", layer, err)
		}
		refsTotal += rtag.RowsAffected()
	}
	if refsTotal != totalProjected {
		return res, fmt.Errorf("references inserted %d != projected total %d", refsTotal, totalProjected)
	}
	res.ReferencesCount = refsTotal

	if _, err := tx.Exec(ctx, materializeSQL); err != nil {
		return res, fmt.Errorf("materialize field provenance: %w", err)
	}
	var matRows int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.field_provenance_mat`).Scan(&matRows); err != nil {
		return res, fmt.Errorf("field_provenance_mat count: %w", err)
	}
	if matRows <= 0 {
		return res, fmt.Errorf("field_provenance_mat is empty after materialize")
	}
	res.FieldProvenanceMatRows = matRows
	var viewMissing bool
	if err := tx.QueryRow(ctx, `SELECT to_regclass('public.v_field_provenance') IS NULL`).Scan(&viewMissing); err != nil {
		return res, fmt.Errorf("v_field_provenance check: %w", err)
	}
	if viewMissing {
		return res, fmt.Errorf("v_field_provenance missing after materialize")
	}

	reproAfter, err := ComputeReproHashTx(ctx, tx)
	if err != nil {
		return res, err
	}
	res.ReprohashAfter = reproAfter
	res.ReprohashUnchanged = reproAfter == reproBefore

	var entitiesAfter int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.entities`).Scan(&entitiesAfter); err != nil {
		return res, err
	}
	res.EntitiesAfter = entitiesAfter
	if entitiesAfter != entitiesBefore {
		return res, fmt.Errorf("entities count changed: before %d after %d", entitiesBefore, entitiesAfter)
	}
	if opts.ExpectReprohash != "" && !strings.EqualFold(opts.ExpectReprohash, reproAfter) {
		return res, fmt.Errorf("reprohash mismatch: got %s want %s", reproAfter, strings.ToLower(opts.ExpectReprohash))
	}
	if opts.ExpectReprohashUnchanged && reproAfter != reproBefore {
		return res, fmt.Errorf("reprohash changed: before %s after %s", reproBefore, reproAfter)
	}

	if err := EnsureSchema(ctx, tx); err != nil {
		return res, err
	}
	countsJSON, err := json.Marshal(projected)
	if err != nil {
		return res, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO public.pg_canon_promote_runs (code_sha, layers, projected_counts, statement_count, references_count, reprohash_before, reprohash_after, reprohash_unchanged) VALUES ($1,$2,$3::jsonb,$4,$5,$6,$7,$8)`,
		opts.CodeSHA, layers, string(countsJSON), res.StatementCount, res.ReferencesCount, reproBefore, reproAfter, res.ReprohashUnchanged); err != nil {
		return res, fmt.Errorf("insert audit run: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return res, fmt.Errorf("commit: %w", err)
	}
	return res, nil
}
