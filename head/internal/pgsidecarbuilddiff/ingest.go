package pgsidecarbuilddiff

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/jackc/pgx/v5/pgxpool"
)

// IngestOptions controls Ingest.
type IngestOptions struct {
	PathA string
	PathB string
	Apply bool
}

// IngestResult is the JSON summary printed by the CLI.
type IngestResult struct {
	OriginKey             string `json:"origin_key"`
	Applied               bool   `json:"applied"`
	SnapshotAID           int64  `json:"snapshot_a_id"`
	SnapshotBID           int64  `json:"snapshot_b_id"`
	SourceRecordsUpserted int    `json:"source_records_upserted"`
	ComputeMS             int64  `json:"compute_ms"`
	TablesChanged         int    `json:"tables_changed"`
	TablesUnchanged       int    `json:"tables_unchanged"`
	TotalClientTables     int    `json:"total_client_tables"`
	SHA256A               string `json:"sha256_a"`
	SHA256B               string `json:"sha256_b"`
	BuildA                string `json:"build_a"`
	BuildB                string `json:"build_b"`
}

func shaHex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func ensureRegistrySQL() string {
	return `
INSERT INTO public.source_registry
    (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes)
SELECT 'build-diff-71542-vs-71619',
  COALESCE((SELECT origin_family FROM public.source_registry WHERE origin_key='client-db2-map'), 'client-db2'),
  'Client DB2 build diff 71542 vs 71619',
  COALESCE((SELECT license_spdx FROM public.source_registry WHERE origin_key='client-db2-map'), 'Blizzard client data (extracted DB2 rows; game names and text remain Blizzard Entertainment''s and are not covered by upstream data licenses)'),
  'In-house comparison of two pinned client DB2 extractions (1.60.1.71542 vs 1.60.1.71619).',
  COALESCE((SELECT repo_url FROM public.source_registry WHERE origin_key='client-db2-map'), ''),
  COALESCE((SELECT trust_tier FROM public.source_registry WHERE origin_key='client-db2-map'), 'client_verified'),
  'Wave 3D build-diff PG sidecar origin'
ON CONFLICT (origin_key) DO NOTHING`
}

// EnsureRegistry inserts the build-diff origin row copying client-db2-map
// provenance when present, with a literal fallback so a fresh DB without
// client-db2-map still works. Idempotent.
func EnsureRegistry(ctx context.Context, pool *pgxpool.Pool) error {
	_, err := pool.Exec(ctx, ensureRegistrySQL())
	if err != nil {
		return fmt.Errorf("register origin %s: %w", OriginKey, err)
	}
	return nil
}

func upsertSnapshot(ctx context.Context, pool *pgxpool.Pool, absPath, sha, build string) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, `
INSERT INTO public.source_snapshots (origin_key, file_path, file_sha256, client_build, parser_version)
VALUES ($1,$2,$3,$4,$5)
ON CONFLICT (origin_key, file_path, file_sha256) DO UPDATE SET loaded_at = public.source_snapshots.loaded_at
RETURNING snapshot_id`, OriginKey, absPath, sha, build, ParserVersion).Scan(&id)
	return id, err
}

// Ingest computes the offline comparison and, when opts.Apply, writes Vault
// source_registry/source_snapshots/source_records rows. When Apply is false
// it writes nothing and pool may be nil. It never runs the PG projection.
func Ingest(ctx context.Context, pool *pgxpool.Pool, opts IngestOptions) (IngestResult, error) {
	pathA := opts.PathA
	if pathA == "" {
		pathA = DefaultPathA
	}
	pathB := opts.PathB
	if pathB == "" {
		pathB = DefaultPathB
	}
	res, err := Compute(pathA, pathB)
	if err != nil {
		return IngestResult{}, err
	}
	out := IngestResult{
		OriginKey:             OriginKey,
		Applied:               opts.Apply,
		SourceRecordsUpserted: 1 + len(res.Tables),
		ComputeMS:             res.ComputeMS,
		TablesChanged:         res.TablesChanged,
		TablesUnchanged:       res.TablesUnchanged,
		TotalClientTables:     res.TotalClientTables,
		SHA256A:               res.SHA256A,
		SHA256B:               res.SHA256B,
		BuildA:                res.BuildA,
		BuildB:                res.BuildB,
	}
	if !opts.Apply {
		return out, nil
	}
	if pool == nil {
		return IngestResult{}, fmt.Errorf("--dsn is required for ingest --apply")
	}
	absA, err := filepath.Abs(pathA)
	if err != nil {
		return IngestResult{}, err
	}
	absB, err := filepath.Abs(pathB)
	if err != nil {
		return IngestResult{}, err
	}
	if err := EnsureSchema(ctx, pool); err != nil {
		return IngestResult{}, fmt.Errorf("ensure schema: %w", err)
	}
	if err := EnsureRegistry(ctx, pool); err != nil {
		return IngestResult{}, err
	}
	snapA, err := upsertSnapshot(ctx, pool, absA, res.SHA256A, res.BuildA)
	if err != nil {
		return IngestResult{}, fmt.Errorf("snapshot A: %w", err)
	}
	snapB, err := upsertSnapshot(ctx, pool, absB, res.SHA256B, res.BuildB)
	if err != nil {
		return IngestResult{}, fmt.Errorf("snapshot B: %w", err)
	}
	out.SnapshotAID = snapA
	out.SnapshotBID = snapB

	// Re-ingesting the same snapshot pair reuses the stored compute_ms so
	// repeated ingest+run cycles are byte-identical (stable deterministic
	// meta), while a first ingest records the actual wall time.
	computeMS := res.ComputeMS
	var existingMeta []byte
	if err := pool.QueryRow(ctx, `SELECT payload FROM public.source_records WHERE snapshot_id=$1 AND record_kind='build_diff_meta' AND record_key='pair'`, snapB).Scan(&existingMeta); err == nil {
		var prev MetaPayload
		if err := json.Unmarshal(existingMeta, &prev); err == nil {
			computeMS = prev.ComputeMS
			out.ComputeMS = computeMS
		}
	}

	meta := MetaPayload{
		OriginKey:         OriginKey,
		SnapshotAID:       snapA,
		SnapshotBID:       snapB,
		BuildA:            res.BuildA,
		BuildB:            res.BuildB,
		FileNameA:         res.FileNameA,
		FileNameB:         res.FileNameB,
		SHA256A:           res.SHA256A,
		SHA256B:           res.SHA256B,
		BuildKeyA:         res.BuildKeyA,
		BuildKeyB:         res.BuildKeyB,
		TotalClientTables: res.TotalClientTables,
		TablesChanged:     res.TablesChanged,
		TablesUnchanged:   res.TablesUnchanged,
		ComputeMS:         computeMS,
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return IngestResult{}, err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return IngestResult{}, err
	}
	defer tx.Rollback(ctx)

	upsert := `
INSERT INTO public.source_records (snapshot_id, record_kind, record_key, payload, sha256)
VALUES ($1,$2,$3,$4::jsonb,$5)
ON CONFLICT (snapshot_id, record_kind, record_key) DO UPDATE SET payload = EXCLUDED.payload, sha256 = EXCLUDED.sha256`

	if _, err := tx.Exec(ctx, upsert, snapB, "build_diff_meta", "pair", string(metaBytes), shaHex(metaBytes)); err != nil {
		return IngestResult{}, fmt.Errorf("upsert meta record: %w", err)
	}
	for _, tp := range res.Tables {
		// Guarantee non-nil slices marshal as [] not null.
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
		b, err := json.Marshal(tp)
		if err != nil {
			return IngestResult{}, err
		}
		if _, err := tx.Exec(ctx, upsert, snapB, "build_diff_table", tp.Name, string(b), shaHex(b)); err != nil {
			return IngestResult{}, fmt.Errorf("upsert table record %s: %w", tp.Name, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return IngestResult{}, err
	}
	out.SourceRecordsUpserted = 1 + len(res.Tables)
	return out, nil
}
