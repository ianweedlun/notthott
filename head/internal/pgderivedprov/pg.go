package pgderivedprov

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AllowIngestWrite is the ingest write interlock: dry-run (apply=false) always
// passes; writing to the prod database additionally requires BOTH
// allowProd (--allow-prod-vault-ingest) and confirmDB == dbname (--confirm-db).
func AllowIngestWrite(dbname string, apply bool, allowProd bool, confirmDB string) error {
	if !apply {
		return nil
	}
	if dbname == ProdDBName {
		if !allowProd || confirmDB != ProdDBName {
			return fmt.Errorf("refusing to write to database %q: prod ingest requires --allow-prod-vault-ingest and --confirm-db=%s", dbname, ProdDBName)
		}
	}
	return nil
}

// AssertVaultTablesExist checks that the four Vault tables exist (pure SELECT).
func AssertVaultTablesExist(ctx context.Context, pool *pgxpool.Pool) error {
	for _, tbl := range []string{"public.source_registry", "public.source_snapshots", "public.source_records", "public.source_license_evidence"} {
		var reg *string
		if err := pool.QueryRow(ctx, `SELECT to_regclass($1)::text`, tbl).Scan(&reg); err != nil {
			return err
		}
		if reg == nil {
			return fmt.Errorf("required table %s does not exist", tbl)
		}
	}
	return nil
}

// recordCopier implements pgx.CopyFromSource structurally without importing pgx.
type recordCopier struct {
	rows [][]any
	idx  int
	cur  []any
}

func (c *recordCopier) Next() bool {
	if c.idx >= len(c.rows) {
		c.cur = nil
		return false
	}
	c.cur = c.rows[c.idx]
	c.idx++
	return true
}

func (c *recordCopier) Values() ([]any, error) {
	return c.cur, nil
}

func (c *recordCopier) Err() error {
	return nil
}

func sortedCopy(recs []EncodedRecord) []EncodedRecord {
	out := append([]EncodedRecord(nil), recs...)
	sortRecords(out)
	return out
}

// IngestOrigin ingests one origin in a single transaction. If the existing
// snapshot for (origin_key, abs file_path, pinned sha256) already has the exact
// same (record_kind, record_key, sha256) set and row_count, it returns
// skippedIdentical=true with zero DML. Otherwise it inserts the registry row
// (ON CONFLICT DO NOTHING), deletes stale snapshots of this origin with
// parser_version='derived-vault-v1' (records first, then snapshots), inserts a
// fresh snapshot + records and idempotent license evidence, then commits.
func IngestOrigin(ctx context.Context, pool *pgxpool.Pool, od OriginData, evidence []EvidenceRow) (skippedIdentical bool, snapshotID int64, err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, 0, fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after Commit

	var existingID, existingRowCount int64
	erows, err := tx.Query(ctx, `SELECT snapshot_id, row_count FROM public.source_snapshots WHERE origin_key=$1 AND file_path=$2 AND file_sha256=$3 ORDER BY snapshot_id DESC LIMIT 1`,
		od.OriginKey, od.SnapshotAbs, od.FileSHA)
	if err != nil {
		return false, 0, err
	}
	found := false
	if erows.Next() {
		if serr := erows.Scan(&existingID, &existingRowCount); serr != nil {
			erows.Close()
			return false, 0, serr
		}
		found = true
	}
	if eerr := erows.Err(); eerr != nil {
		erows.Close()
		return false, 0, eerr
	}
	erows.Close()

	if found {
		rows, qerr := tx.Query(ctx, `SELECT record_kind, record_key, sha256 FROM public.source_records WHERE snapshot_id=$1 ORDER BY record_kind, record_key`, existingID)
		if qerr != nil {
			return false, 0, qerr
		}
		var existing []EncodedRecord
		for rows.Next() {
			var r EncodedRecord
			if serr := rows.Scan(&r.RecordKind, &r.RecordKey, &r.SHA256); serr != nil {
				rows.Close()
				return false, 0, serr
			}
			existing = append(existing, r)
		}
		rerr := rows.Err()
		rows.Close()
		if rerr != nil {
			return false, 0, rerr
		}
		match := existingRowCount == int64(len(od.Records)) && len(existing) == len(od.Records)
		if match {
			expected := sortedCopy(od.Records)
			existingSorted := sortedCopy(existing)
			for i := range expected {
				if existingSorted[i].RecordKind != expected[i].RecordKind ||
					existingSorted[i].RecordKey != expected[i].RecordKey ||
					existingSorted[i].SHA256 != expected[i].SHA256 {
					match = false
					break
				}
			}
		}
		if match {
			// Pure SELECTs only; commit with zero DML executed.
			if cerr := tx.Commit(ctx); cerr != nil {
				return false, 0, cerr
			}
			return true, existingID, nil
		}
	}

	// 1. Registry (insert-only, never updates a pre-existing row).
	if _, err := tx.Exec(ctx, `INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (origin_key) DO NOTHING`,
		od.OriginKey, OriginFamily, od.Name, LicenseSPDX, AttributionText, RepoURL, TrustTier, od.Notes); err != nil {
		return false, 0, fmt.Errorf("insert source_registry %s: %w", od.OriginKey, err)
	}

	// 2. Stale snapshots for this origin with our parser_version only.
	srows, err := tx.Query(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=$1 AND parser_version=$2 ORDER BY snapshot_id`, od.OriginKey, ParserVersion)
	if err != nil {
		return false, 0, err
	}
	var stale []int64
	for srows.Next() {
		var id int64
		if serr := srows.Scan(&id); serr != nil {
			srows.Close()
			return false, 0, serr
		}
		stale = append(stale, id)
	}
	if err := srows.Err(); err != nil {
		srows.Close()
		return false, 0, err
	}
	srows.Close()
	if len(stale) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id=ANY($1)`, stale); err != nil {
			return false, 0, fmt.Errorf("delete stale source_records: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.source_snapshots WHERE snapshot_id=ANY($1)`, stale); err != nil {
			return false, 0, fmt.Errorf("delete stale source_snapshots: %w", err)
		}
	}

	// 3. Fresh snapshot row (source_commit='' as column is NOT NULL DEFAULT '').
	var sid int64
	if err := tx.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING snapshot_id`,
		od.OriginKey, "", ClientBuild, od.SnapshotAbs, od.FileSHA, ParserVersion, int64(len(od.Records))).Scan(&sid); err != nil {
		return false, 0, fmt.Errorf("insert source_snapshots %s: %w", od.OriginKey, err)
	}

	// 4. Copy source_records.
	crows := make([][]any, 0, len(od.Records))
	for _, r := range od.Records {
		crows = append(crows, []any{sid, r.RecordKind, r.RecordKey, r.Payload, r.SHA256})
	}
	n, err := tx.CopyFrom(ctx, []string{"public", "source_records"}, []string{"snapshot_id", "record_kind", "record_key", "payload", "sha256"}, &recordCopier{rows: crows})
	if err != nil {
		return false, 0, fmt.Errorf("copy source_records %s: %w", od.OriginKey, err)
	}
	if n != int64(len(od.Records)) {
		return false, 0, fmt.Errorf("copied source_records = %d, want %d", n, len(od.Records))
	}

	// 5. License evidence (2 rows per origin, insert-only).
	for _, e := range evidence {
		if e.OriginKey != od.OriginKey {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO public.source_license_evidence (origin_key, artifact_kind, artifact_label, source_file_path, artifact_sha256, repo_url, git_commit, build_pin, excerpt, full_text) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT (origin_key, artifact_label, artifact_sha256) DO NOTHING`,
			e.OriginKey, e.ArtifactKind, e.ArtifactLabel, e.SourceFilePath, e.ArtifactSHA256, e.RepoURL, e.GitCommit, e.BuildPin, e.Excerpt, e.FullText); err != nil {
			return false, 0, fmt.Errorf("insert source_license_evidence %s/%s: %w", e.OriginKey, e.ArtifactLabel, err)
		}
	}

	var cnt int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.source_records WHERE snapshot_id=$1`, sid).Scan(&cnt); err != nil {
		return false, 0, err
	}
	if cnt != int64(len(od.Records)) {
		return false, 0, fmt.Errorf("source_records count for snapshot %d = %d, want %d", sid, cnt, len(od.Records))
	}
	if err := tx.Commit(ctx); err != nil {
		return false, 0, fmt.Errorf("commit: %w", err)
	}
	return false, sid, nil
}
