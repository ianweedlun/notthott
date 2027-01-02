package pgsidecarspell

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RunOptions controls Run.
type RunOptions struct {
	Apply bool
}

// Result is the per-table projection summary.
type Result struct {
	Table         string `json:"table"`
	OriginKey     string `json:"origin_key"`
	SnapshotID    int64  `json:"snapshot_id"`
	RowCount      int64  `json:"row_count"`
	ContentDigest string `json:"content_digest"`
	Applied       bool   `json:"applied"`
}

func latestSnapshotID(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, originKey string) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key = $1 ORDER BY snapshot_id DESC LIMIT 1`, originKey).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("latest snapshot for origin %s: %w (run ingest --apply first)", originKey, err)
	}
	return id, nil
}

// Projection SELECTs read only Vault source_records (by snapshot_id +
// record_kind) and produce sidecar columns in DDL order:
// origin_key/snapshot_id are the trailing columns in the table DDL for
// these tables but the SELECTs emit them last to match insert column
// lists below. $1 = origin_key, $2 = snapshot_id.
// Projection columns intentionally omit effect_aura_period_ms so Run never
// overwrites that column on insert/conflict update; PopulateEffectAuraPeriod
// (period subcommand) owns adding and backfilling effect_aura_period_ms.
const (
	effectSelectSQL = `
SELECT (payload->>'ID')::bigint,
       (payload->>'SpellID')::bigint,
       (payload->>'EffectIndex')::bigint,
       (payload->>'EffectBasePointsF')::double precision,
       (payload->>'Variance')::double precision,
       COALESCE((payload->>'ScalingClass')::bigint, 0),
       $1::text, $2::bigint
  FROM public.source_records
 WHERE snapshot_id = $2 AND record_kind = 'SpellEffect'
   AND (payload->>'DifficultyID')::bigint = 0
 ORDER BY (payload->>'ID')::bigint`

	durationSelectSQL = `
SELECT (m.payload->>'ID')::bigint,
       (m.payload->>'SpellID')::bigint,
       (d.payload->>'Duration')::bigint,
       $1::text, $2::bigint
  FROM public.source_records m
  JOIN public.source_records d
    ON d.snapshot_id = m.snapshot_id
   AND (d.payload->>'ID')::bigint = (m.payload->>'DurationIndex')::bigint
 WHERE m.snapshot_id = $2 AND m.record_kind = 'SpellMisc'
   AND d.record_kind = 'SpellDuration'
   AND (m.payload->>'DifficultyID')::bigint = 0
   AND (m.payload->>'DurationIndex')::bigint <> 0
 ORDER BY (m.payload->>'ID')::bigint`

	descVarsSelectSQL = `
SELECT (x.payload->>'ID')::bigint,
       (x.payload->>'SpellID')::bigint,
       (v.payload->>'Variables')::text,
       $1::text, $2::bigint
  FROM public.source_records x
  JOIN public.source_records v
    ON v.snapshot_id = x.snapshot_id
   AND (v.payload->>'ID')::bigint = (x.payload->>'SpellDescriptionVariablesID')::bigint
 WHERE x.snapshot_id = $2 AND x.record_kind = 'SpellXDescriptionVariables'
   AND v.record_kind = 'SpellDescriptionVariables'
 ORDER BY (x.payload->>'ID')::bigint`
)

type tableProjection struct {
	Table       string
	Columns     string
	SelectSQL   string
	DigestQuery string
}

var projections = []tableProjection{
	{
		Table:       "pg_spell_effect_base",
		Columns:     "id, spell_id, effect_index, base_points, variance, scaling_class, origin_key, snapshot_id",
		SelectSQL:   effectSelectSQL,
		DigestQuery: `SELECT id, spell_id, effect_index, base_points, variance, scaling_class, origin_key, snapshot_id FROM public.pg_spell_effect_base WHERE origin_key = $1 AND snapshot_id = $2 ORDER BY id`,
	},
	{
		Table:       "pg_spell_duration_by_spell",
		Columns:     "row_id, spell_id, duration, origin_key, snapshot_id",
		SelectSQL:   durationSelectSQL,
		DigestQuery: `SELECT row_id, spell_id, duration, origin_key, snapshot_id FROM public.pg_spell_duration_by_spell WHERE origin_key = $1 AND snapshot_id = $2 ORDER BY row_id`,
	},
	{
		Table:       "pg_spell_desc_vars_by_spell",
		Columns:     "row_id, spell_id, variables, origin_key, snapshot_id",
		SelectSQL:   descVarsSelectSQL,
		DigestQuery: `SELECT row_id, spell_id, variables, origin_key, snapshot_id FROM public.pg_spell_desc_vars_by_spell WHERE origin_key = $1 AND snapshot_id = $2 ORDER BY row_id`,
	},
}

// ContentDigest is SHA-256 hex over newline-joined JSON rows in given order.
func ContentDigest(rows [][]any) string {
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		b, err := json.Marshal(r)
		if err != nil {
			continue
		}
		lines = append(lines, string(b))
	}
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

func scanDigestRows(rows pgx.Rows) ([][]any, string, error) {
	defer rows.Close()
	var out [][]any
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, "", err
		}
		out = append(out, vals)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	return out, ContentDigest(out), nil
}

// Run projects Vault source_records into the three sidecar tables, pure
// PG-to-PG. Schema is ensured first when Apply. All three projections
// run inside one transaction: delete rows for (origin_key, snapshot_id),
// insert via PG SQL SELECTs over the Vault, digest the sorted rows, and
// append one pg_spelltokens_runs audit row per table. Re-running
// replaces the same rows and yields identical digests. Without Apply it
// only reports counts/digests computed from the Vault projection SELECTs.
func Run(ctx context.Context, pool *pgxpool.Pool, opts RunOptions) ([]Result, error) {
	if opts.Apply {
		if err := EnsureSchema(ctx, pool); err != nil {
			return nil, fmt.Errorf("ensure schema: %w", err)
		}
	}
	snapshotID, err := latestSnapshotID(ctx, pool, OriginKey)
	if err != nil {
		return nil, err
	}
	if !opts.Apply {
		var results []Result
		for _, p := range projections {
			rows, err := pool.Query(ctx, p.SelectSQL, OriginKey, snapshotID)
			if err != nil {
				return nil, fmt.Errorf("project %s: %w", p.Table, err)
			}
			scanned, digest, err := scanDigestRows(rows)
			if err != nil {
				return nil, fmt.Errorf("digest %s: %w", p.Table, err)
			}
			results = append(results, Result{Table: p.Table, OriginKey: OriginKey, SnapshotID: snapshotID, RowCount: int64(len(scanned)), ContentDigest: digest, Applied: false})
		}
		return results, nil
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var results []Result
	for _, p := range projections {
		if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM public.%s WHERE origin_key = $1 AND snapshot_id = $2`, p.Table), OriginKey, snapshotID); err != nil {
			return nil, fmt.Errorf("delete %s: %w", p.Table, err)
		}
		insertSQL := fmt.Sprintf(`INSERT INTO public.%s (%s) %s`, p.Table, p.Columns, p.SelectSQL)
		if _, err := tx.Exec(ctx, insertSQL, OriginKey, snapshotID); err != nil {
			return nil, fmt.Errorf("insert %s: %w", p.Table, err)
		}
	}
	for _, p := range projections {
		rows, err := tx.Query(ctx, p.DigestQuery, OriginKey, snapshotID)
		if err != nil {
			return nil, fmt.Errorf("digest %s: %w", p.Table, err)
		}
		scanned, digest, err := scanDigestRows(rows)
		if err != nil {
			return nil, fmt.Errorf("digest %s: %w", p.Table, err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO public.pg_spelltokens_runs (origin_key, table_name, row_count, content_digest) VALUES ($1,$2,$3,$4)`,
			OriginKey, p.Table, int64(len(scanned)), digest); err != nil {
			return nil, fmt.Errorf("insert pg_spelltokens_runs %s: %w", p.Table, err)
		}
		results = append(results, Result{Table: p.Table, OriginKey: OriginKey, SnapshotID: snapshotID, RowCount: int64(len(scanned)), ContentDigest: digest, Applied: true})
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return results, nil
}
