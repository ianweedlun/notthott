package pgsidecar

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RunOptions controls RunRecipes.
type RunOptions struct {
	Apply bool
}

// RecipeResult is the per-table/per-origin run summary.
type RecipeResult struct {
	Table         string `json:"table"`
	RecipeKey     string `json:"recipe_key"`
	OriginKey     string `json:"origin_key"`
	SnapshotID    int64  `json:"snapshot_id"`
	RowCount      int64  `json:"row_count"`
	ContentDigest string `json:"content_digest"`
	Applied       bool   `json:"applied"`
}

func latestSnapshotID(ctx context.Context, pool *pgxpool.Pool, originKey string) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key = $1 ORDER BY snapshot_id DESC LIMIT 1`, originKey).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("latest snapshot for origin %s: %w (run wave2-ingest first)", originKey, err)
	}
	return id, nil
}

type vaultRow struct {
	RecordKey string
	Payload   map[string]any
}

func loadVault(ctx context.Context, pool *pgxpool.Pool, snapshotID int64, kind string) ([]vaultRow, error) {
	rows, err := pool.Query(ctx, `SELECT record_key, payload FROM public.source_records WHERE snapshot_id = $1 AND record_kind = $2`, snapshotID, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []vaultRow
	for rows.Next() {
		var rk string
		var raw []byte
		if err := rows.Scan(&rk, &raw); err != nil {
			return nil, err
		}
		p := map[string]any{}
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, fmt.Errorf("decode payload %s/%s: %w", kind, rk, err)
			}
		}
		out = append(out, vaultRow{RecordKey: rk, Payload: p})
	}
	return out, rows.Err()
}

// RunRecipes projects Vault rows to the sidecar tables, pure PG-to-PG.
// Schema is ensured first outside any transaction. Dry-run writes no rows.
func RunRecipes(ctx context.Context, pool *pgxpool.Pool, opts RunOptions) ([]RecipeResult, error) {
	if err := EnsureWave2Schema(ctx, pool); err != nil {
		return nil, fmt.Errorf("ensure wave2 schema: %w", err)
	}
	var results []RecipeResult
	for _, spec := range Specs {
		for _, originKey := range spec.OriginKeys {
			snapshotID, err := latestSnapshotID(ctx, pool, originKey)
			if err != nil {
				return nil, err
			}
			vaultRows, err := loadVault(ctx, pool, snapshotID, spec.VaultRecordKind)
			if err != nil {
				return nil, fmt.Errorf("load vault %s: %w", spec.Name, err)
			}
			extracted := make([][]any, 0, len(vaultRows))
			for _, vr := range vaultRows {
				row, err := ExtractRow(spec, vr.RecordKey, vr.Payload)
				if err != nil {
					return nil, err
				}
				extracted = append(extracted, row)
			}
			SortRows(spec, extracted)
			// Digest over full inserted values for determinism.
			full := make([][]any, 0, len(extracted))
			for _, r := range extracted {
				fr := make([]any, 0, len(r)+2)
				fr = append(fr, originKey, snapshotID)
				fr = append(fr, r...)
				full = append(full, fr)
			}
			digest := ContentDigest(full)
			res := RecipeResult{
				Table: spec.Name, RecipeKey: spec.RecipeKey, OriginKey: originKey,
				SnapshotID: snapshotID, RowCount: int64(len(extracted)),
				ContentDigest: digest, Applied: opts.Apply,
			}
			if opts.Apply {
				if err := applySpec(ctx, pool, spec, originKey, snapshotID, full, digest); err != nil {
					return nil, err
				}
			}
			results = append(results, res)
		}
	}
	return results, nil
}

func applySpec(ctx context.Context, pool *pgxpool.Pool, spec SidecarSpec, originKey string, snapshotID int64, full [][]any, digest string) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, fmt.Sprintf(`DELETE FROM public.%s WHERE origin_key = $1 AND snapshot_id = $2`, spec.Name), originKey, snapshotID); err != nil {
		return fmt.Errorf("delete %s: %w", spec.Name, err)
	}
	cols := append([]string{"origin_key", "snapshot_id"}, spec.Columns...)
	if len(full) > 0 {
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"public", spec.Name}, cols, pgx.CopyFromRows(full)); err != nil {
			return fmt.Errorf("copy into %s: %w", spec.Name, err)
		}
	}
	if _, err := tx.Exec(ctx, `INSERT INTO public.pg_wave2_runs (recipe_key, origin_key, snapshot_id, row_count, content_digest, applied) VALUES ($1,$2,$3,$4,$5,true)`,
		spec.RecipeKey, originKey, snapshotID, int64(len(full)), digest); err != nil {
		return fmt.Errorf("insert pg_wave2_runs %s: %w", spec.Name, err)
	}
	return tx.Commit(ctx)
}
