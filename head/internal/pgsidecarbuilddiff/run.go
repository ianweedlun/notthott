package pgsidecarbuilddiff

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RunResult summarizes one pure PG-to-PG projection run.
type RunResult struct {
	OriginKey         string `json:"origin_key"`
	Applied           bool   `json:"applied"`
	SnapshotID        int64  `json:"snapshot_id"`
	SnapshotAID       int64  `json:"snapshot_a_id"`
	BuildA            string `json:"build_a"`
	BuildB            string `json:"build_b"`
	Meta              int    `json:"pg_build_diff_meta"`
	Tables            int    `json:"pg_build_diff_tables"`
	Skipped           int    `json:"pg_build_diff_skipped"`
	Added             int    `json:"pg_build_diff_added"`
	Removed           int    `json:"pg_build_diff_removed"`
	Modified          int    `json:"pg_build_diff_modified"`
	TablesChanged     int    `json:"tables_changed"`
	TablesUnchanged   int    `json:"tables_unchanged"`
	TotalClientTables int    `json:"total_client_tables"`
	ComputeMS         int64  `json:"compute_ms"`
}

type vaultData struct {
	snapshotID int64
	meta       MetaPayload
	tables     []TablePayload
}

func loadVault(ctx context.Context, pool *pgxpool.Pool) (vaultData, error) {
	var snapID int64
	var metaBytes []byte
	err := pool.QueryRow(ctx, `
SELECT s.snapshot_id, r.payload
FROM public.source_records r
JOIN public.source_snapshots s ON s.snapshot_id = r.snapshot_id
WHERE s.origin_key = $1 AND r.record_kind = 'build_diff_meta' AND r.record_key = 'pair'
ORDER BY s.snapshot_id DESC
LIMIT 1`, OriginKey).Scan(&snapID, &metaBytes)
	if err != nil {
		return vaultData{}, fmt.Errorf("no vault records for origin %s: %w", OriginKey, err)
	}
	var meta MetaPayload
	if err := json.Unmarshal(metaBytes, &meta); err != nil {
		return vaultData{}, fmt.Errorf("parse meta payload: %w", err)
	}
	rows, err := pool.Query(ctx, `
SELECT r.payload
FROM public.source_records r
JOIN public.source_snapshots s ON s.snapshot_id = r.snapshot_id
WHERE s.origin_key = $1 AND r.record_kind = 'build_diff_table' AND s.snapshot_id = $2
ORDER BY r.record_key`, OriginKey, snapID)
	if err != nil {
		return vaultData{}, err
	}
	defer rows.Close()
	var tables []TablePayload
	for rows.Next() {
		var b []byte
		if err := rows.Scan(&b); err != nil {
			return vaultData{}, err
		}
		var tp TablePayload
		if err := json.Unmarshal(b, &tp); err != nil {
			return vaultData{}, fmt.Errorf("parse table payload: %w", err)
		}
		if tp.AddedList == nil {
			tp.AddedList = []AddedEntry{}
		}
		if tp.RemovedList == nil {
			tp.RemovedList = []AddedEntry{}
		}
		if tp.ModifiedSample == nil {
			tp.ModifiedSample = []ModifiedSampleRow{}
		}
		if tp.ModifiedAll == nil {
			tp.ModifiedAll = []ModifiedAllRow{}
		}
		tables = append(tables, tp)
	}
	if err := rows.Err(); err != nil {
		return vaultData{}, err
	}
	out := vaultData{snapshotID: snapID, meta: meta, tables: tables}
	out.meta.SnapshotAID = meta.SnapshotAID
	return out, nil
}

func summarize(v vaultData, applied bool) RunResult {
	r := RunResult{
		OriginKey:         OriginKey,
		Applied:           applied,
		SnapshotID:        v.snapshotID,
		SnapshotAID:       v.meta.SnapshotAID,
		BuildA:            v.meta.BuildA,
		BuildB:            v.meta.BuildB,
		TotalClientTables: v.meta.TotalClientTables,
		ComputeMS:         v.meta.ComputeMS,
	}
	if applied {
		r.Meta = 1
	}
	changed, unchanged := 0, 0
	for _, tp := range v.tables {
		if tp.SkipReason != "" {
			r.Skipped++
			continue
		}
		r.Tables++
		r.Added += len(tp.AddedList)
		r.Removed += len(tp.RemovedList)
		if tp.Name == "SpellEffect" || tp.Name == "SpellMisc" {
			r.Modified += len(tp.ModifiedAll)
		} else {
			r.Modified += len(tp.ModifiedSample)
		}
		if (tp.Added + tp.Removed + tp.Modified) > 0 {
			changed++
		} else {
			unchanged++
		}
	}
	r.TablesChanged = changed
	r.TablesUnchanged = unchanged
	return r
}

// RunPGToPG projects Vault source_records into the six sidecar tables.
// When apply is false it only reads Vault counts and writes nothing.
// When apply is true it rewrites only this origin's rows in one transaction.
func RunPGToPG(ctx context.Context, pool *pgxpool.Pool, apply bool) (RunResult, error) {
	v, err := loadVault(ctx, pool)
	if err != nil {
		return RunResult{}, err
	}
	if !apply {
		r := summarize(v, false)
		// Dry-run reports the would-be row counts.
		r.Meta = 1
		return r, nil
	}
	if err := EnsureSchema(ctx, pool); err != nil {
		return RunResult{}, fmt.Errorf("ensure schema: %w", err)
	}
	summary := summarize(v, true)

	tx, err := pool.Begin(ctx)
	if err != nil {
		return RunResult{}, err
	}
	defer tx.Rollback(ctx)

	for _, tbl := range []string{
		"public.pg_build_diff_modified",
		"public.pg_build_diff_added",
		"public.pg_build_diff_removed",
		"public.pg_build_diff_skipped",
		"public.pg_build_diff_tables",
		"public.pg_build_diff_meta",
	} {
		if _, err := tx.Exec(ctx, `DELETE FROM `+tbl+` WHERE origin_key = $1`, OriginKey); err != nil {
			return RunResult{}, fmt.Errorf("delete %s: %w", tbl, err)
		}
	}

	batch := &pgx.Batch{}

	batch.Queue(`
INSERT INTO public.pg_build_diff_meta
  (origin_key, snapshot_id, snapshot_a_id, build_a, build_b, file_name_a, file_name_b, sha256_a, sha256_b, build_key_a, build_key_b, total_client_tables, tables_changed, tables_unchanged, compute_ms)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
ON CONFLICT (origin_key) DO UPDATE SET snapshot_id = EXCLUDED.snapshot_id, snapshot_a_id = EXCLUDED.snapshot_a_id, build_a = EXCLUDED.build_a, build_b = EXCLUDED.build_b, file_name_a = EXCLUDED.file_name_a, file_name_b = EXCLUDED.file_name_b, sha256_a = EXCLUDED.sha256_a, sha256_b = EXCLUDED.sha256_b, build_key_a = EXCLUDED.build_key_a, build_key_b = EXCLUDED.build_key_b, total_client_tables = EXCLUDED.total_client_tables, tables_changed = EXCLUDED.tables_changed, tables_unchanged = EXCLUDED.tables_unchanged, compute_ms = EXCLUDED.compute_ms`,
		OriginKey, v.snapshotID, v.meta.SnapshotAID, v.meta.BuildA, v.meta.BuildB,
		v.meta.FileNameA, v.meta.FileNameB, v.meta.SHA256A, v.meta.SHA256B,
		v.meta.BuildKeyA, v.meta.BuildKeyB, v.meta.TotalClientTables,
		summary.TablesChanged, summary.TablesUnchanged, v.meta.ComputeMS)

	for _, tp := range v.tables {
		if tp.SkipReason != "" {
			batch.Queue(`INSERT INTO public.pg_build_diff_skipped (origin_key, snapshot_id, name, reason) VALUES ($1,$2,$3,$4)`,
				OriginKey, v.snapshotID, tp.Name, tp.SkipReason)
			continue
		}
		batch.Queue(`INSERT INTO public.pg_build_diff_tables (origin_key, snapshot_id, name, rows_a, rows_b, net_delta, added, removed, modified, label_col) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
			OriginKey, v.snapshotID, tp.Name, tp.RowsA, tp.RowsB, tp.NetDelta, tp.Added, tp.Removed, tp.Modified, tp.LabelCol)
		for _, e := range tp.AddedList {
			batch.Queue(`INSERT INTO public.pg_build_diff_added (origin_key, snapshot_id, table_name, id, label) VALUES ($1,$2,$3,$4,$5)`,
				OriginKey, v.snapshotID, tp.Name, e.ID, e.Label)
		}
		for _, e := range tp.RemovedList {
			batch.Queue(`INSERT INTO public.pg_build_diff_removed (origin_key, snapshot_id, table_name, id, label) VALUES ($1,$2,$3,$4,$5)`,
				OriginKey, v.snapshotID, tp.Name, e.ID, e.Label)
		}
		if tp.Name == "SpellEffect" || tp.Name == "SpellMisc" {
			for _, m := range tp.ModifiedAll {
				cb, err := json.Marshal(m.Changes)
				if err != nil {
					return RunResult{}, err
				}
				if m.Changes == nil {
					cb = []byte("[]")
				}
				batch.Queue(`INSERT INTO public.pg_build_diff_modified (origin_key, snapshot_id, table_name, row_id, label, changes_json, spell_id, effect, effect_aura, spell_name) VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9,$10)`,
					OriginKey, v.snapshotID, tp.Name, m.RowID, m.Label, string(cb), m.SpellID, m.Effect, m.EffectAura, m.SpellName)
			}
		} else {
			for _, m := range tp.ModifiedSample {
				cb, err := json.Marshal(m.Changes)
				if err != nil {
					return RunResult{}, err
				}
				if m.Changes == nil {
					cb = []byte("[]")
				}
				batch.Queue(`INSERT INTO public.pg_build_diff_modified (origin_key, snapshot_id, table_name, row_id, label, changes_json, spell_id, effect, effect_aura, spell_name) VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7,$8,$9,$10)`,
					OriginKey, v.snapshotID, tp.Name, m.RowID, m.Label, string(cb), int64(0), int64(0), int64(0), "")
			}
		}
	}

	br := tx.SendBatch(ctx, batch)
	for i := 0; i < batch.Len(); i++ {
		if _, err := br.Exec(); err != nil {
			br.Close()
			return RunResult{}, fmt.Errorf("batch insert %d: %w", i, err)
		}
	}
	if err := br.Close(); err != nil {
		return RunResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RunResult{}, err
	}
	return summary, nil
}
