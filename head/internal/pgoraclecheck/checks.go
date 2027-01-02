package pgoraclecheck

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Exact SQL predicates (or grouped filter expressions) executed by each check.
const (
	predReproHash   = "SHA-256 over public.statements ORDER BY guid, public.qualifiers ORDER BY guid, qualifier, public.entities ORDER BY kind, id (oracle2.ComputeReproHash byte format)"
	predQuestBounds = "kind = 'quest' AND property IN ('level','min_level') AND NOT (JSON number integer 0..255 via short-circuit CASE on jsonb_typeof(value_json) = 'number')"
	predMoneyNeg    = "kind = 'quest' AND property = 'money' AND jsonb_typeof(value_json) = 'number' AND (value_json #>> '{}')::numeric < 0"
	predMoneyType   = "kind = 'quest' AND property = 'money' AND (value_json IS NULL OR jsonb_typeof(value_json) IS DISTINCT FROM 'number')"
	predNPCLevel    = "kind = 'npc' AND property = 'level' AND jsonb_typeof(value_json) = 'array' AND jsonb_array_length(value_json) = 2 AND (value_json -> 0)::int > (value_json -> 1)::int"
	predBlankPref   = "v.property IN ('name','title') AND jsonb_typeof(v.value_json) = 'string' AND btrim(v.value_json #>> '{}') = '' AND EXISTS (SELECT 1 FROM public.statements s WHERE s.kind = v.kind AND s.entity_id = v.entity_id AND s.property = v.property AND s.rank <> 'deprecated' AND jsonb_typeof(s.value_json) = 'string' AND btrim(s.value_json #>> '{}') <> '')"
	predUnnamedWarn = "property = 'name' AND jsonb_typeof(value_json) = 'string' AND btrim(value_json #>> '{}') = ''"
	predNameOuterWS = "property = 'name' AND jsonb_typeof(value_json) = 'string' AND (value_json #>> '{}') <> btrim(value_json #>> '{}')"
	predLinks       = "kind-aware join against public.entities on BOTH e.kind = target_kind AND e.id = ref_id for quest givers/finishers (embedded kind, default 'npc'), item_rewards ('item' and 'choice' -> entities kind 'item'), prereq (COALESCE(elem->>'quest', elem->>'id') -> 'quest'), item_source dropped_by npcs (elem->>'npc_id' -> 'npc') and item_source entity_id -> 'item'"
	predVaultR2     = "ss.row_count <> (SELECT count(*) FROM public.source_records sr WHERE sr.snapshot_id = ss.snapshot_id)"
	predVaultSHA    = "file_sha256 IS NULL OR file_sha256 !~ '^[0-9a-f]{64}$'"
	predVaultR1     = "NOT EXISTS (SELECT 1 FROM public.source_license_evidence sle WHERE sle.origin_key = r.origin_key)"
	predVaultR3     = "notes IS NULL OR btrim(notes) = ''"
	predMatParity   = "pg_class.relkind = 'r' for public.field_provenance_mat AND count(field_provenance_mat) = count(v_field_provenance) AND sampled winners match migration 001 winner rule (non-blank string pref, valid npc.level pref, rank DESC, guid ASC; negative quest.money excluded) plus post-selection name outer ASCII-space btrim on value_json::text and layer"
	predConflict1   = "independent_families < 2"
	predConflictS   = "informational GROUP BY kind, property over public.v_fact_conflicts"
	predIdleTx      = "datname = current_database() AND state = 'idle in transaction' (on pg_stat_activity)"
)

// Run executes every gate check sequentially, each in its own explicit READ ONLY
// transaction with SET LOCAL statement_timeout, and returns a full report.
// SQL/query errors are recorded as status="ERROR" on the affected check(s) and
// never treated as zero defects; Run continues so baseline reports stay complete.
func Run(ctx context.Context, pool *pgxpool.Pool, opts Options) Report {
	start := time.Now()
	if opts.StatementTimeout <= 0 {
		opts.StatementTimeout = 45 * time.Second
	}
	if opts.Sample <= 0 {
		opts.Sample = 1000
	}
	pin, pinSrc, pinErr := ResolvePin(opts.ExpectReproHash, opts.PinFile)

	report := Report{
		SchemaVersion: 1,
		Mode:          "baseline",
		Strict:        opts.Strict,
		StartedAt:     start.UTC().Format(time.RFC3339),
		Checks:        []CheckResult{},
		Predicates:    map[string]string{},
	}
	if opts.Strict {
		report.Mode = "strict"
	}
	// Read the database label from pool config — no query outside a read-only tx.
	report.Database = pool.Config().ConnConfig.Database

	add := func(c CheckResult, err error, elapsed time.Duration) {
		c.QueryTimeMS = float64(elapsed.Microseconds()) / 1000.0
		if err != nil {
			c.failErr(err)
		}
		c.finish()
		report.Checks = append(report.Checks, c)
		if p, ok := c.Metrics["predicate"].(string); ok {
			report.Predicates[c.ID] = p
		}
	}

	// 1. Canonical reprohash pin.
	{
		c := newCheck("reprohash_pin", SeverityError, predReproHash)
		t0 := time.Now()
		c.Metrics["pin_source"] = pinSrc
		if pinErr != nil {
			add(c, pinErr, time.Since(t0))
		} else {
			err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
				rh, sN, qN, eN, err := computeReproHashTx(ctx, tx)
				if err != nil {
					return err
				}
				c.TotalChecked = sN
				c.Metrics["actual_reprohash"] = rh
				c.Metrics["expected_reprohash"] = pin
				c.Metrics["statements_count"] = sN
				c.Metrics["qualifiers_count"] = qN
				c.Metrics["entities_count"] = eN
				if pin == "" {
					c.Status = StatusSkip
					c.Metrics["skip_reason"] = "no --expect-reprohash provided and pin file missing"
				} else if rh != pin {
					c.OffendingCount = 1
					c.addSample(map[string]any{"expected_reprohash": pin, "actual_reprohash": rh})
				}
				return nil
			})
			add(c, err, time.Since(t0))
		}
	}

	// 2. quest level / min_level bounds and integer type on served winners.
	// WoW MinLevel (required player level) and QuestLevel (difficulty display)
	// are independent DB2 fields, so min_level > level is reported as info only.
	{
		c := newCheck("domain_quest_levels_bounds", SeverityError, predQuestBounds)
		t0 := time.Now()
		const q = `
SELECT entity_id, property, value_json::text, layer
FROM public.v_field_provenance
WHERE kind = 'quest' AND property IN ('level', 'min_level')
  AND CASE
    WHEN jsonb_typeof(value_json) <> 'number' THEN true
    WHEN (value_json #>> '{}')::numeric <> floor((value_json #>> '{}')::numeric) THEN true
    WHEN (value_json #>> '{}')::numeric < 0 OR (value_json #>> '{}')::numeric > 255 THEN true
    ELSE false
  END
ORDER BY entity_id, property`
		const infoQ = `
SELECT count(*)
FROM public.v_field_provenance a
JOIN public.v_field_provenance b ON b.kind = 'quest' AND b.entity_id = a.entity_id AND b.property = 'level'
WHERE a.kind = 'quest' AND a.property = 'min_level'
  AND CASE WHEN jsonb_typeof(a.value_json) = 'number' AND jsonb_typeof(b.value_json) = 'number'
           THEN (a.value_json #>> '{}')::numeric > (b.value_json #>> '{}')::numeric
           ELSE false END`
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.v_field_provenance WHERE kind = 'quest' AND property IN ('level', 'min_level')`).Scan(&c.TotalChecked); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, q)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var eid, prop, val, layer string
				if err := rows.Scan(&eid, &prop, &val, &layer); err != nil {
					return err
				}
				c.OffendingCount++
				c.addSample(map[string]any{"entity_id": eid, "property": prop, "value": val, "layer": layer})
			}
			if err := rows.Err(); err != nil {
				return err
			}
			var infoN int64
			if err := tx.QueryRow(ctx, infoQ).Scan(&infoN); err != nil {
				return err
			}
			c.Metrics["min_level_gt_quest_level_info"] = infoN
			c.Metrics["min_level_gt_quest_level_note"] = "WoW MinLevel is DB2 required player level and QuestLevel is quest difficulty display; they are independent fields, so min_level > level is informational and never gated or hidden."
			c.Metrics["predicate"] = q
			c.Metrics["bounds_rule"] = predQuestBounds
			c.Metrics["info_sql"] = infoQ
			return nil
		})
		add(c, err, time.Since(t0))
	}

	// 3. quest non-negative money.
	{
		c := newCheck("domain_nonnegative_money", SeverityError, predMoneyNeg)
		c.Metrics["non_numeric_predicate"] = predMoneyType
		t0 := time.Now()
		const q = `
SELECT entity_id, value_json::text, layer
FROM public.v_field_provenance
WHERE kind = 'quest' AND property = 'money' AND jsonb_typeof(value_json) = 'number' AND (value_json #>> '{}')::numeric < 0
ORDER BY entity_id`
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			var nonNum, total int64
			if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE value_json IS NULL OR jsonb_typeof(value_json) IS DISTINCT FROM 'number'), count(*) FROM public.v_field_provenance WHERE kind = 'quest' AND property = 'money'`).Scan(&nonNum, &total); err != nil {
				return err
			}
			c.TotalChecked = total
			c.Metrics["non_numeric_or_null_money"] = nonNum
			rows, err := tx.Query(ctx, q)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var eid, val, layer string
				if err := rows.Scan(&eid, &val, &layer); err != nil {
					return err
				}
				c.OffendingCount++
				c.addSample(map[string]any{"entity_id": eid, "money": val, "layer": layer})
			}
			return rows.Err()
		})
		c.Metrics["predicate"] = q
		c.Metrics["non_numeric_sql"] = `SELECT count(*) FILTER (WHERE value_json IS NULL OR jsonb_typeof(value_json) IS DISTINCT FROM 'number'), count(*) FROM public.v_field_provenance WHERE kind = 'quest' AND property = 'money'`
		add(c, err, time.Since(t0))
	}

	// 4. npc level range ordered.
	{
		c := newCheck("domain_level_range_ordered", SeverityError, predNPCLevel)
		t0 := time.Now()
		const q = `
SELECT entity_id, value_json::text, layer
FROM public.v_field_provenance
WHERE kind = 'npc' AND property = 'level' AND jsonb_typeof(value_json) = 'array' AND jsonb_array_length(value_json) = 2 AND (value_json -> 0)::int > (value_json -> 1)::int
ORDER BY entity_id`
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.v_field_provenance WHERE kind = 'npc' AND property = 'level'`).Scan(&c.TotalChecked); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, q)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var eid, val, layer string
				if err := rows.Scan(&eid, &val, &layer); err != nil {
					return err
				}
				c.OffendingCount++
				c.addSample(map[string]any{"entity_id": eid, "level": val, "layer": layer})
			}
			return rows.Err()
		})
		c.Metrics["predicate"] = q
		add(c, err, time.Since(t0))
	}

	// 5a. blank/whitespace name or title winners that HAVE a non-blank candidate.
	// After the 001 non-blank winner preference this is 0 on prod; a non-zero
	// count means materialization failed to prefer the non-blank candidate.
	{
		c := newCheck("domain_blank_name_preference", SeverityError, predBlankPref)
		c.Metrics["checked_properties"] = []string{"name", "title"}
		t0 := time.Now()
		const q = `
SELECT v.kind, v.entity_id, v.property, COALESCE(v.value_json #>> '{}', '') AS value_text
FROM public.v_field_provenance v
WHERE v.property IN ('name', 'title') AND jsonb_typeof(v.value_json) = 'string' AND btrim(v.value_json #>> '{}') = ''
  AND EXISTS (
    SELECT 1 FROM public.statements s
    WHERE s.kind = v.kind AND s.entity_id = v.entity_id AND s.property = v.property
      AND s.rank <> 'deprecated' AND jsonb_typeof(s.value_json) = 'string' AND btrim(s.value_json #>> '{}') <> ''
  )
ORDER BY v.kind, v.entity_id, v.property`
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.v_field_provenance WHERE property IN ('name', 'title')`).Scan(&c.TotalChecked); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, q)
			if err != nil {
				return err
			}
			defer rows.Close()
			byProp := map[string]int64{"name": 0, "title": 0}
			for rows.Next() {
				var k, eid, prop, val string
				if err := rows.Scan(&k, &eid, &prop, &val); err != nil {
					return err
				}
				c.OffendingCount++
				byProp[prop]++
				c.addSample(map[string]any{"kind": k, "entity_id": eid, "property": prop})
			}
			if err := rows.Err(); err != nil {
				return err
			}
			c.Metrics["by_property"] = byProp
			c.Metrics["predicate"] = q
			c.Metrics["rule_predicate"] = predBlankPref
			return nil
		})
		add(c, err, time.Since(t0))
	}

	// 5b. genuinely source-unnamed blank name winners (informational WARN — never
	// fails --strict; source_absent names stay transparent and tracked).
	{
		c := newCheck("source_unnamed_entities_warn", SeverityWarn, predUnnamedWarn)
		t0 := time.Now()
		const q = `
SELECT kind, layer, count(*) AS n
FROM public.v_field_provenance
WHERE property = 'name' AND jsonb_typeof(value_json) = 'string' AND btrim(value_json #>> '{}') = ''
GROUP BY kind, layer
ORDER BY n DESC, kind, layer`
		const sampQ = `
SELECT kind, layer, entity_id
FROM public.v_field_provenance
WHERE property = 'name' AND jsonb_typeof(value_json) = 'string' AND btrim(value_json #>> '{}') = ''
ORDER BY kind, entity_id LIMIT 10`
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.v_field_provenance WHERE property = 'name'`).Scan(&c.TotalChecked); err != nil {
				return err
			}
			byKindLayer := map[string]int64{}
			rows, err := tx.Query(ctx, q)
			if err != nil {
				return err
			}
			for rows.Next() {
				var k, layer string
				var n int64
				if err := rows.Scan(&k, &layer, &n); err != nil {
					rows.Close()
					return err
				}
				byKindLayer[k+"/"+layer] = n
				c.OffendingCount += n
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return err
			}
			rows.Close()
			c.Metrics["by_kind_layer"] = byKindLayer
			c.Metrics["predicate"] = predUnnamedWarn
			c.Metrics["count_sql"] = q
			srows, err := tx.Query(ctx, sampQ)
			if err != nil {
				return err
			}
			defer srows.Close()
			for srows.Next() {
				var k, layer, eid string
				if err := srows.Scan(&k, &layer, &eid); err != nil {
					return err
				}
				c.addSample(map[string]any{"kind": k, "layer": layer, "entity_id": eid})
			}
			return srows.Err()
		})
		add(c, err, time.Since(t0))
	}

	// 5c. Materialized name winners have no leading/trailing ASCII spaces. Runs on
	// the physical mat table (what v_field_provenance serves) inside READ ONLY tx.
	{
		c := newCheck("domain_name_outer_whitespace", SeverityError, predNameOuterWS)
		c.MaxAllowed = 0
		t0 := time.Now()
		const countQ = `
SELECT count(*) FILTER (WHERE (value_json #>> '{}') <> btrim(value_json #>> '{}')), count(*)
FROM public.field_provenance_mat
WHERE property = 'name' AND jsonb_typeof(value_json) = 'string'`
		const sampQ = `
SELECT kind, entity_id, value_json #>> '{}'
FROM public.field_provenance_mat
WHERE property = 'name' AND jsonb_typeof(value_json) = 'string' AND (value_json #>> '{}') <> btrim(value_json #>> '{}')
ORDER BY kind, entity_id LIMIT 5`
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, countQ).Scan(&c.OffendingCount, &c.TotalChecked); err != nil {
				return err
			}
			c.Metrics["predicate"] = predNameOuterWS
			c.Metrics["count_sql"] = countQ
			c.Metrics["sample_sql"] = sampQ
			c.Metrics["trim_rule"] = "PG btrim(text) trims ASCII space ' ' only; 001 outer projection emits to_jsonb(btrim(value_json #>> '{}')) for property='name' JSON strings"
			if c.OffendingCount == 0 {
				return nil
			}
			rows, err := tx.Query(ctx, sampQ)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var k, eid, val string
				if err := rows.Scan(&k, &eid, &val); err != nil {
					return err
				}
				c.addSample(map[string]any{"kind": k, "entity_id": eid, "value": val})
			}
			return rows.Err()
		})
		add(c, err, time.Since(t0))
	}

	// 6. Kind-aware referential integrity for entity links.
	{
		c := newCheck("ref_integrity_entity_links", SeverityError, predLinks)
		t0 := time.Now()
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			famMetrics := map[string]any{}
			sqlByFamily := map[string]string{}

			// 6a. givers and finishers: kind = COALESCE(NULLIF(elem->>'kind',''), 'npc').
			for _, prop := range []string{"givers", "finishers"} {
				const famSQL = `
SELECT count(*) AS edges,
       count(*) FILTER (WHERE elem->>'kind' IS NULL OR elem->>'kind' = '') AS missing_kind,
       count(*) FILTER (WHERE NOT EXISTS (
           SELECT 1 FROM public.entities e
           WHERE e.kind = COALESCE(NULLIF(elem->>'kind', ''), 'npc') AND e.id = elem->>'id')) AS orphans
FROM public.v_field_provenance v
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(v.value_json) = 'array' THEN v.value_json ELSE '[]'::jsonb END) elem
WHERE v.kind = 'quest' AND v.property = $1`
				var edges, missingKind, orphans int64
				if err := tx.QueryRow(ctx, famSQL, prop).Scan(&edges, &missingKind, &orphans); err != nil {
					return fmt.Errorf("%s: %w", prop, err)
				}
				famMetrics[prop] = map[string]any{"edges": edges, "orphans": orphans, "missing_kind_elements": missingKind}
				sqlByFamily[prop] = famSQL
				c.TotalChecked += edges
				c.OffendingCount += orphans
				c.Metrics["missing_kind_fallback"] = "COALESCE(NULLIF(elem->>'kind',''), 'npc')"
				if orphans > 0 {
					const sampSQL = `
SELECT v.entity_id, elem::text
FROM public.v_field_provenance v
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(v.value_json) = 'array' THEN v.value_json ELSE '[]'::jsonb END) elem
WHERE v.kind = 'quest' AND v.property = $1
  AND NOT EXISTS (SELECT 1 FROM public.entities e WHERE e.kind = COALESCE(NULLIF(elem->>'kind', ''), 'npc') AND e.id = elem->>'id')
ORDER BY v.entity_id LIMIT 10`
					r, err := tx.Query(ctx, sampSQL, prop)
					if err != nil {
						return err
					}
					for r.Next() {
						var eid, el string
						if err := r.Scan(&eid, &el); err != nil {
							r.Close()
							return err
						}
						c.addSample(map[string]any{"family": prop, "entity_id": eid, "element": el})
					}
					err = r.Err()
					r.Close()
					if err != nil {
						return err
					}
				}
			}

			// 6b. item_rewards: 'item' and 'choice' ids both reference entities kind='item'
			// (verified on prod: 1259/1259 distinct choice ids exist in entities kind='item').
			const irSQL = `
SELECT count(*) AS edges,
       count(*) FILTER (WHERE elem->>'kind' = 'choice') AS choice_edges,
       count(*) FILTER (WHERE elem->>'kind' = 'item') AS item_edges,
       count(*) FILTER (WHERE NOT EXISTS (
           SELECT 1 FROM public.entities e
           WHERE e.kind = CASE WHEN elem->>'kind' = 'choice' OR elem->>'kind' IS NULL OR elem->>'kind' = '' THEN 'item' ELSE elem->>'kind' END
             AND e.id = elem->>'id')) AS orphans
FROM public.v_field_provenance v
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(v.value_json) = 'array' THEN v.value_json ELSE '[]'::jsonb END) elem
WHERE v.kind = 'quest' AND v.property = 'item_rewards'`
			var irEdges, choiceEdges, itemEdges, irOrphans int64
			if err := tx.QueryRow(ctx, irSQL).Scan(&irEdges, &choiceEdges, &itemEdges, &irOrphans); err != nil {
				return fmt.Errorf("item_rewards: %w", err)
			}
			famMetrics["item_rewards"] = map[string]any{
				"edges": irEdges, "orphans": irOrphans,
				"item_edges": itemEdges, "choice_edges": choiceEdges, "choice_target_entity_kind": "item",
			}
			c.TotalChecked += irEdges
			c.OffendingCount += irOrphans
			if irOrphans > 0 {
				const irSamp = `
SELECT v.entity_id, elem::text
FROM public.v_field_provenance v
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(v.value_json) = 'array' THEN v.value_json ELSE '[]'::jsonb END) elem
WHERE v.kind = 'quest' AND v.property = 'item_rewards'
  AND NOT EXISTS (
      SELECT 1 FROM public.entities e
      WHERE e.kind = CASE WHEN elem->>'kind' = 'choice' OR elem->>'kind' IS NULL OR elem->>'kind' = '' THEN 'item' ELSE elem->>'kind' END
        AND e.id = elem->>'id')
ORDER BY v.entity_id LIMIT 10`
				r, err := tx.Query(ctx, irSamp)
				if err != nil {
					return err
				}
				for r.Next() {
					var eid, el string
					if err := r.Scan(&eid, &el); err != nil {
						r.Close()
						return err
					}
					c.addSample(map[string]any{"family": "item_rewards", "entity_id": eid, "element": el})
				}
				err = r.Err()
				r.Close()
				if err != nil {
					return err
				}
			}

			// 6c. prereq: elem->>'quest' (fallback elem->>'id') -> entities kind='quest'.
			const preSQL = `
SELECT count(*) AS edges,
       count(*) FILTER (WHERE t.ref_id IS NULL OR NOT EXISTS (SELECT 1 FROM public.entities e WHERE e.kind = 'quest' AND e.id = t.ref_id)) AS orphans
FROM (
  SELECT v.entity_id, COALESCE(elem->>'quest', elem->>'id') AS ref_id
  FROM public.v_field_provenance v
  CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(v.value_json) = 'array' THEN v.value_json ELSE '[]'::jsonb END) elem
  WHERE v.kind = 'quest' AND v.property = 'prereq'
) t`
			var preEdges, preOrphans int64
			if err := tx.QueryRow(ctx, preSQL).Scan(&preEdges, &preOrphans); err != nil {
				return fmt.Errorf("prereq: %w", err)
			}
			famMetrics["prereq"] = map[string]any{"edges": preEdges, "orphans": preOrphans}
			c.TotalChecked += preEdges
			c.OffendingCount += preOrphans
			if preOrphans > 0 {
				r, err := tx.Query(ctx, `SELECT entity_id, ref_id FROM (`+preSQLSubquery+`) t WHERE t.ref_id IS NULL OR NOT EXISTS (SELECT 1 FROM public.entities e WHERE e.kind = 'quest' AND e.id = t.ref_id) ORDER BY entity_id LIMIT 10`)
				if err != nil {
					return err
				}
				for r.Next() {
					var eid string
					var ref *string
					if err := r.Scan(&eid, &ref); err != nil {
						r.Close()
						return err
					}
					c.addSample(map[string]any{"family": "prereq", "entity_id": eid, "ref_id": ref})
				}
				err = r.Err()
				r.Close()
				if err != nil {
					return err
				}
			}

			// 6d. item_source dropped_by npcs -> entities kind='npc'.
			const dropSQL = `
SELECT count(*) AS edges,
       count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM public.entities e WHERE e.kind = 'npc' AND e.id = elem->>'npc_id')) AS orphans
FROM public.v_field_provenance v
CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(v.value_json -> 'npcs') = 'array' THEN v.value_json -> 'npcs' ELSE '[]'::jsonb END) elem
WHERE v.kind = 'item_source' AND v.property = 'dropped_by'`
			var dropEdges, dropOrphans int64
			if err := tx.QueryRow(ctx, dropSQL).Scan(&dropEdges, &dropOrphans); err != nil {
				return fmt.Errorf("dropped_by: %w", err)
			}
			famMetrics["item_source_dropped_by_npcs"] = map[string]any{"edges": dropEdges, "orphans": dropOrphans}
			c.TotalChecked += dropEdges
			c.OffendingCount += dropOrphans

			// 6e. item_source rows' entity_id itself -> entities kind='item'.
			const isSQL = `
SELECT count(*) AS rows_checked,
       count(*) FILTER (WHERE NOT EXISTS (SELECT 1 FROM public.entities e WHERE e.kind = 'item' AND e.id = v.entity_id)) AS orphans
FROM public.v_field_provenance v WHERE v.kind = 'item_source'`
			var isRows, isOrphans int64
			if err := tx.QueryRow(ctx, isSQL).Scan(&isRows, &isOrphans); err != nil {
				return fmt.Errorf("item_source entity_id: %w", err)
			}
			famMetrics["item_source_entity_id"] = map[string]any{"rows": isRows, "orphans": isOrphans}
			c.TotalChecked += isRows
			c.OffendingCount += isOrphans

			sqlByFamily["item_rewards"] = irSQL
			sqlByFamily["prereq"] = preSQL
			sqlByFamily["item_source_dropped_by_npcs"] = dropSQL
			sqlByFamily["item_source_entity_id"] = isSQL
			c.Metrics["sql_by_family"] = sqlByFamily
			c.Metrics["families"] = famMetrics
			return nil
		})
		add(c, err, time.Since(t0))
	}

	// 7. Vault integrity checks (R2 row_count, file_sha256 warn, R1 license, R3 notes).
	{
		c := newCheck("vault_r2_row_count_drift", SeverityError, predVaultR2)
		t0 := time.Now()
		const q = `
SELECT ss.snapshot_id, ss.origin_key, ss.row_count AS expected_rows,
       (SELECT count(*) FROM public.source_records sr WHERE sr.snapshot_id = ss.snapshot_id) AS actual_rows
FROM public.source_snapshots ss
WHERE ss.row_count <> (SELECT count(*) FROM public.source_records sr WHERE sr.snapshot_id = ss.snapshot_id)
ORDER BY ss.snapshot_id`
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.source_snapshots`).Scan(&c.TotalChecked); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, q)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var sid int64
				var ok string
				var exp, act int64
				if err := rows.Scan(&sid, &ok, &exp, &act); err != nil {
					return err
				}
				c.OffendingCount++
				c.addSample(map[string]any{"snapshot_id": sid, "origin_key": ok, "expected_row_count": exp, "actual_row_count": act})
			}
			return rows.Err()
		})
		add(c, err, time.Since(t0))
	}
	{
		c := newCheck("vault_file_sha256_format_warn", SeverityWarn, predVaultSHA)
		t0 := time.Now()
		const q = `
SELECT snapshot_id, origin_key, COALESCE(file_sha256, '') AS file_sha256
FROM public.source_snapshots
WHERE file_sha256 IS NULL OR file_sha256 !~ '^[0-9a-f]{64}$'
ORDER BY snapshot_id`
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.source_snapshots`).Scan(&c.TotalChecked); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, q)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var sid int64
				var ok, sha string
				if err := rows.Scan(&sid, &ok, &sha); err != nil {
					return err
				}
				c.OffendingCount++
				c.addSample(map[string]any{"snapshot_id": sid, "origin_key": ok, "file_sha256": sha})
			}
			return rows.Err()
		})
		add(c, err, time.Since(t0))
	}
	{
		c := newCheck("vault_r1_missing_license_evidence", SeverityError, predVaultR1)
		t0 := time.Now()
		const q = `
SELECT r.origin_key, r.origin_family, r.name
FROM public.source_registry r
WHERE NOT EXISTS (SELECT 1 FROM public.source_license_evidence sle WHERE sle.origin_key = r.origin_key)
ORDER BY r.origin_key`
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.source_registry`).Scan(&c.TotalChecked); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, q)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var ok, fam, name string
				if err := rows.Scan(&ok, &fam, &name); err != nil {
					return err
				}
				c.OffendingCount++
				c.addSample(map[string]any{"origin_key": ok, "origin_family": fam, "name": name})
			}
			return rows.Err()
		})
		add(c, err, time.Since(t0))
	}
	{
		c := newCheck("vault_r3_missing_notes", SeverityError, predVaultR3)
		t0 := time.Now()
		const q = `
SELECT r.origin_key, r.origin_family
FROM public.source_registry r
WHERE r.notes IS NULL OR btrim(r.notes) = ''
ORDER BY r.origin_key`
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			// Confirm the column exists via information_schema first (schema drift -> explicit error).
			var hasNotes bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema = 'public' AND table_name = 'source_registry' AND column_name = 'notes')`).Scan(&hasNotes); err != nil {
				return err
			}
			if !hasNotes {
				return fmt.Errorf("source_registry.notes column missing in information_schema")
			}
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.source_registry`).Scan(&c.TotalChecked); err != nil {
				return err
			}
			rows, err := tx.Query(ctx, q)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var ok, fam string
				if err := rows.Scan(&ok, &fam); err != nil {
					return err
				}
				c.OffendingCount++
				c.addSample(map[string]any{"origin_key": ok, "origin_family": fam})
			}
			return rows.Err()
		})
		add(c, err, time.Since(t0))
	}

	// 8. Materialized winner table physical-ness, count parity, and bounded winner parity.
	{
		t0 := time.Now()
		c, err := runMatParityCheck(ctx, opts, func(fn func(pgx.Tx) error) error {
			return withReadOnlyTx(ctx, pool, opts.StatementTimeout, fn)
		})
		add(c, err, time.Since(t0))
	}

	// 9. v_fact_conflicts: ONE scan feeds both single-family check and summary.
	{
		cSingle := newCheck("conflict_view_single_family", SeverityError, predConflict1)
		cSum := newCheck("conflict_view_summary", SeverityWarn, predConflictS)
		t0 := time.Now()
		const q = `SELECT kind, property, count(*) AS n, count(*) FILTER (WHERE independent_families < 2) AS nf1 FROM public.v_fact_conflicts GROUP BY kind, property`
		type kpRow struct {
			Kind, Property string
			Total, Single  int64
		}
		var groups []kpRow
		var totalAll, totalSingle int64
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, q)
			if err != nil {
				return err
			}
			defer rows.Close()
			for rows.Next() {
				var r kpRow
				if err := rows.Scan(&r.Kind, &r.Property, &r.Total, &r.Single); err != nil {
					return err
				}
				groups = append(groups, r)
				totalAll += r.Total
				totalSingle += r.Single
			}
			return rows.Err()
		})
		elapsed := time.Since(t0)
		topByTotal := append([]kpRow(nil), groups...)
		sort.Slice(topByTotal, func(i, j int) bool {
			if topByTotal[i].Total != topByTotal[j].Total {
				return topByTotal[i].Total > topByTotal[j].Total
			}
			if topByTotal[i].Kind != topByTotal[j].Kind {
				return topByTotal[i].Kind < topByTotal[j].Kind
			}
			return topByTotal[i].Property < topByTotal[j].Property
		})
		var top10 []map[string]any
		for i := 0; i < len(topByTotal) && i < 10; i++ {
			g := topByTotal[i]
			top10 = append(top10, map[string]any{"kind": g.Kind, "property": g.Property, "count": g.Total, "single_family": g.Single})
		}
		if top10 == nil {
			top10 = []map[string]any{}
		}

		topBySingle := append([]kpRow(nil), groups...)
		sort.Slice(topBySingle, func(i, j int) bool {
			if topBySingle[i].Single != topBySingle[j].Single {
				return topBySingle[i].Single > topBySingle[j].Single
			}
			if topBySingle[i].Kind != topBySingle[j].Kind {
				return topBySingle[i].Kind < topBySingle[j].Kind
			}
			return topBySingle[i].Property < topBySingle[j].Property
		})
		for _, g := range topBySingle {
			if g.Single <= 0 {
				break
			}
			cSingle.addSample(map[string]any{"kind": g.Kind, "property": g.Property, "single_family_conflicts": g.Single, "total_conflicts": g.Total})
		}
		cSingle.TotalChecked = totalAll
		cSingle.OffendingCount = totalSingle
		cSingle.Metrics["total_conflicts"] = totalAll
		cSingle.Metrics["top_kind_property"] = top10
		add(cSingle, err, elapsed)

		cSum.TotalChecked = totalAll
		cSum.OffendingCount = 0
		cSum.Metrics["total_conflicts"] = totalAll
		cSum.Metrics["single_family_conflicts"] = totalSingle
		cSum.Metrics["top_kind_property"] = top10
		add(cSum, err, elapsed)
	}

	// 10. PG health: idle-in-transaction + informational size/tuple/index metrics.
	{
		c := newCheck("pg_health_idle_in_transaction", SeverityError, predIdleTx)
		t0 := time.Now()
		err := withReadOnlyTx(ctx, pool, opts.StatementTimeout, func(tx pgx.Tx) error {
			var n int64
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND state = 'idle in transaction'`).Scan(&n); err != nil {
				return err
			}
			c.OffendingCount = n
			var totalAct int64
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database()`).Scan(&totalAct); err != nil {
				return err
			}
			c.TotalChecked = totalAct
			if n > 0 {
				r, err := tx.Query(ctx, `SELECT pid, COALESCE(usename, '') FROM pg_stat_activity WHERE datname = current_database() AND state = 'idle in transaction' ORDER BY pid LIMIT 10`)
				if err != nil {
					return err
				}
				for r.Next() {
					var pid int
					var usr string
					if err := r.Scan(&pid, &usr); err != nil {
						r.Close()
						return err
					}
					c.addSample(map[string]any{"pid": pid, "usename": usr})
				}
				err = r.Err()
				r.Close()
				if err != nil {
					return err
				}
			}

			var dbSize string
			if err := tx.QueryRow(ctx, `SELECT pg_size_pretty(pg_database_size(current_database()))`).Scan(&dbSize); err != nil {
				return err
			}
			c.Metrics["database_size_pretty"] = dbSize

			tableStats := map[string]any{}
			tr, err := tx.Query(ctx, `SELECT relname, n_live_tup, n_dead_tup FROM pg_stat_user_tables WHERE schemaname = 'public' AND relname = ANY($1::text[])`, []string{"statement_assertions", "statements", "source_records", "field_provenance_mat"})
			if err != nil {
				return err
			}
			for tr.Next() {
				var rel string
				var live, dead int64
				if err := tr.Scan(&rel, &live, &dead); err != nil {
					tr.Close()
					return err
				}
				tableStats[rel] = map[string]any{"n_live_tup": live, "n_dead_tup": dead}
			}
			if err := tr.Err(); err != nil {
				tr.Close()
				return err
			}
			tr.Close()
			c.Metrics["table_stats"] = tableStats

			hotIdx := map[string]bool{}
			ir, err := tx.Query(ctx, `SELECT name, to_regclass('public.' || name) IS NOT NULL FROM unnest($1::text[]) AS name`, []string{"idx_assertions_ent_prop", "idx_assertions_corrob", "idx_sa_drop_rate_npc"})
			if err != nil {
				return err
			}
			for ir.Next() {
				var name string
				var present bool
				if err := ir.Scan(&name, &present); err != nil {
					ir.Close()
					return err
				}
				hotIdx[name] = present
			}
			if err := ir.Err(); err != nil {
				ir.Close()
				return err
			}
			ir.Close()
			c.Metrics["hot_indexes"] = hotIdx
			return nil
		})
		add(c, err, time.Since(t0))
	}

	report.DurationMS = float64(time.Since(start).Microseconds()) / 1000.0
	report.Summary.Total = len(report.Checks)
	for _, r := range report.Checks {
		switch r.Status {
		case StatusPass:
			report.Summary.Pass++
		case StatusDefect:
			report.Summary.Defect++
		case StatusWarn:
			report.Summary.Warn++
		case StatusError:
			report.Summary.Error++
		case StatusSkip:
			report.Summary.Skip++
		}
	}
	report.Summary.ExitCode = ExitCode(report.Checks, opts.Strict)
	return report
}

// lookupMatRelkind is a seam overridable by hermetic unit tests to inject
// relkind lookup failures without a live PostgreSQL server.
var lookupMatRelkind = func(ctx context.Context, tx pgx.Tx) (*string, error) {
	var relkind *string
	err := tx.QueryRow(ctx, `SELECT c.relkind::text FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relname = 'field_provenance_mat'`).Scan(&relkind)
	if err != nil {
		return nil, err
	}
	return relkind, nil
}

// runMatParityCheck runs check 8's queries through runTx (a READ ONLY tx with
// SET LOCAL statement_timeout). Only pgx.ErrNoRows on the relkind lookup maps
// to a missing-table DEFECT; any other query error propagates for status=ERROR.
func runMatParityCheck(ctx context.Context, opts Options, runTx func(func(pgx.Tx) error) error) (CheckResult, error) {
	c := newCheck("mat_table_and_winner_sample_parity", SeverityError, predMatParity)
	err := runTx(func(tx pgx.Tx) error {
		relkind, err := lookupMatRelkind(ctx, tx)
		if errors.Is(err, pgx.ErrNoRows) {
			c.OffendingCount++
			c.Metrics["relkind"] = "MISSING"
			c.addSample(map[string]any{"part": "A", "reason": "field_provenance_mat relation missing"})
			return nil
		}
		if err != nil {
			return fmt.Errorf("relkind lookup: %w", err)
		}
		rk := ""
		if relkind != nil {
			rk = *relkind
		}
		c.Metrics["relkind"] = rk
		if rk != "r" {
			c.OffendingCount++
			c.addSample(map[string]any{"part": "A", "reason": "field_provenance_mat relkind != 'r'", "relkind": rk})
		}
		var matN, viewN int64
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM public.field_provenance_mat), (SELECT count(*) FROM public.v_field_provenance)`).Scan(&matN, &viewN); err != nil {
			return err
		}
		c.Metrics["mat_row_count"] = matN
		c.Metrics["view_row_count"] = viewN
		if matN != viewN {
			c.OffendingCount++
			c.addSample(map[string]any{"part": "A", "reason": "mat count != view count", "mat_count": matN, "view_count": viewN})
		}

		sampleN := opts.Sample
		if sampleN <= 0 {
			sampleN = 1000
		}
		type matRow struct {
			Kind, EntityID, Property, ValueText, Layer, Rank string
		}
		sampleQ := `SELECT kind, entity_id, property, value_json::text, layer, rank FROM public.field_provenance_mat TABLESAMPLE SYSTEM (0.2) LIMIT $1`
		sampleMethod := "TABLESAMPLE SYSTEM (0.2)"
		fetchSample := func(sql string) ([]matRow, error) {
			r, err := tx.Query(ctx, sql, sampleN)
			if err != nil {
				return nil, err
			}
			defer r.Close()
			var out []matRow
			for r.Next() {
				var m matRow
				if err := r.Scan(&m.Kind, &m.EntityID, &m.Property, &m.ValueText, &m.Layer, &m.Rank); err != nil {
					return nil, err
				}
				out = append(out, m)
			}
			return out, r.Err()
		}
		sampled, err := fetchSample(sampleQ)
		if err != nil {
			return err
		}
		if len(sampled) == 0 && matN > 0 {
			sampled, err = fetchSample(`SELECT kind, entity_id, property, value_json::text, layer, rank FROM public.field_provenance_mat ORDER BY kind, entity_id, property LIMIT $1`)
			if err != nil {
				return err
			}
			sampleMethod = "ORDER BY kind, entity_id, property fallback (TABLESAMPLE returned 0 rows on small table)"
		}
		c.Metrics["sampled_count"] = len(sampled)
		c.Metrics["sample_method"] = sampleMethod
		c.TotalChecked = int64(len(sampled))
		if len(sampled) == 0 {
			return nil
		}

		ks := make([]string, len(sampled))
		ids := make([]string, len(sampled))
		ps := make([]string, len(sampled))
		for i, m := range sampled {
			ks[i], ids[i], ps[i] = m.Kind, m.EntityID, m.Property
		}
		const candSQL = `
SELECT s.kind, s.entity_id, s.property, s.guid, s.rank, s.value_json::text, s.layer
FROM unnest($1::text[], $2::text[], $3::text[]) AS u(kind, entity_id, property)
JOIN public.statements s ON s.kind = u.kind AND s.entity_id = u.entity_id AND s.property = u.property
WHERE NOT (s.kind='quest' AND s.property='money' AND jsonb_typeof(s.value_json)='number' AND s.value_json::numeric < 0)`
		crows, err := tx.Query(ctx, candSQL, ks, ids, ps)
		if err != nil {
			return err
		}
		byKey := map[string][]winnerCandidate{}
		for crows.Next() {
			var k, eid, p string
			var guid, rank, valText, layer string
			if err := crows.Scan(&k, &eid, &p, &guid, &rank, &valText, &layer); err != nil {
				crows.Close()
				return err
			}
			if winnerCandidateExcluded(k, p, valText) {
				continue
			}
			key := k + "\x00" + eid + "\x00" + p
			byKey[key] = append(byKey[key], newWinnerCandidate(k, p, guid, rank, valText, layer))
		}
		if err := crows.Err(); err != nil {
			crows.Close()
			return err
		}
		crows.Close()

		var mismatches int64
		for _, m := range sampled {
			key := m.Kind + "\x00" + m.EntityID + "\x00" + m.Property
			cands := byKey[key]
			// Exact migration 001 rule: non-blank string pref, valid npc.level pref,
			// then rank DESC, guid ASC (negative quest.money excluded above).
			sort.Slice(cands, func(i, j int) bool {
				return winnerCandidateLess(cands[i], cands[j])
			})
			if len(cands) == 0 {
				mismatches++
				c.addSample(map[string]any{"kind": m.Kind, "entity_id": m.EntityID, "property": m.Property, "reason": "no candidate statements"})
				continue
			}
			w := cands[0]
			expectedVal := materializeWinnerValueText(m.Property, w.valText)
			if !winnerMatValueMatches(m.Property, expectedVal, m.ValueText) || w.layer != m.Layer {
				mismatches++
				c.addSample(map[string]any{
					"kind": m.Kind, "entity_id": m.EntityID, "property": m.Property,
					"mat_value": m.ValueText, "winner_value": expectedVal,
					"mat_layer": m.Layer, "winner_layer": w.layer, "winner_guid": w.guid,
				})
			}
		}
		c.OffendingCount += mismatches
		c.Metrics["mismatches"] = mismatches
		return nil
	})
	return c, err
}

const preSQLSubquery = `
  SELECT v.entity_id, COALESCE(elem->>'quest', elem->>'id') AS ref_id
  FROM public.v_field_provenance v
  CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(v.value_json) = 'array' THEN v.value_json ELSE '[]'::jsonb END) elem
  WHERE v.kind = 'quest' AND v.property = 'prereq'
`

// computeReproHashTx copies oracle2.ComputeReproHash's exact SQL and NUL-separated
// record framing byte-for-byte so the hash matches `notthott-go reprohash`.
func computeReproHashTx(ctx context.Context, tx pgx.Tx) (hashHex string, statements, qualifiers, entities int64, err error) {
	h := sha256.New()

	sRows, err := tx.Query(ctx, `
SELECT guid, kind, entity_id, property, value_json::text, rank, layer,
       COALESCE(source, ''), COALESCE(source_commit, ''), COALESCE(target_build, ''), COALESCE(retrieved_at, '')
  FROM public.statements
 ORDER BY guid`)
	if err != nil {
		return "", 0, 0, 0, fmt.Errorf("query statements: %w", err)
	}
	for sRows.Next() {
		var guid, kind, eid, prop, val, rank, layer, src, srcCommit, build, ret string
		if err := sRows.Scan(&guid, &kind, &eid, &prop, &val, &rank, &layer, &src, &srcCommit, &build, &ret); err != nil {
			sRows.Close()
			return "", 0, 0, 0, fmt.Errorf("scan statement: %w", err)
		}
		fmt.Fprintf(h, "S\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\n",
			guid, kind, eid, prop, val, rank, layer, src, srcCommit, build, ret)
		statements++
	}
	if err := sRows.Err(); err != nil {
		sRows.Close()
		return "", 0, 0, 0, fmt.Errorf("iterate statements: %w", err)
	}
	sRows.Close()

	qRows, err := tx.Query(ctx, `
SELECT guid, qualifier, COALESCE(value_json::text, '')
  FROM public.qualifiers
 ORDER BY guid, qualifier`)
	if err != nil {
		return "", 0, 0, 0, fmt.Errorf("query qualifiers: %w", err)
	}
	for qRows.Next() {
		var guid, qual, val string
		if err := qRows.Scan(&guid, &qual, &val); err != nil {
			qRows.Close()
			return "", 0, 0, 0, fmt.Errorf("scan qualifier: %w", err)
		}
		fmt.Fprintf(h, "Q\x00%s\x00%s\x00%s\n", guid, qual, val)
		qualifiers++
	}
	if err := qRows.Err(); err != nil {
		qRows.Close()
		return "", 0, 0, 0, fmt.Errorf("iterate qualifiers: %w", err)
	}
	qRows.Close()

	eRows, err := tx.Query(ctx, `
SELECT kind, id
  FROM public.entities
 ORDER BY kind, id`)
	if err != nil {
		return "", 0, 0, 0, fmt.Errorf("query entities: %w", err)
	}
	for eRows.Next() {
		var kind, id string
		if err := eRows.Scan(&kind, &id); err != nil {
			eRows.Close()
			return "", 0, 0, 0, fmt.Errorf("scan entity: %w", err)
		}
		fmt.Fprintf(h, "E\x00%s\x00%s\n", kind, id)
		entities++
	}
	if err := eRows.Err(); err != nil {
		eRows.Close()
		return "", 0, 0, 0, fmt.Errorf("iterate entities: %w", err)
	}
	eRows.Close()

	return hex.EncodeToString(h.Sum(nil)), statements, qualifiers, entities, nil
}
