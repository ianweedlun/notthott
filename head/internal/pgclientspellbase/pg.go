package pgclientspellbase

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// IngestDryResult is the ingest dry-run output.
type IngestDryResult struct {
	Command               string         `json:"command"`
	Apply                 bool           `json:"apply"`
	FileSHA256            string         `json:"file_sha256"`
	VaultCounts           map[string]int `json:"vault_counts"`
	TotalRecords          int            `json:"total_records"`
	ExistingOriginRecords int64          `json:"existing_origin_records"`
}

// IngestApplyResult is the ingest apply output.
type IngestApplyResult struct {
	Command          string `json:"command"`
	Apply            bool   `json:"apply"`
	SnapshotID       int64  `json:"snapshot_id"`
	InsertedRecords  int64  `json:"inserted_records"`
	TotalRecords     int    `json:"total_records"`
	SkippedIdentical bool   `json:"skipped_identical"`
	FileSHA256       string `json:"file_sha256"`
}

// RunResult is the Ledger run output (dry-run or apply).
type RunResult struct {
	Command          string         `json:"command"`
	Apply            bool           `json:"apply"`
	SnapshotID       int64          `json:"snapshot_id"`
	AssertionCount   int            `json:"assertion_count"`
	AssertionDigest  string         `json:"assertion_digest"`
	CountsByProperty map[string]int `json:"counts_by_property"`
	SkippedIdentical bool           `json:"skipped_identical,omitempty"`
}

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

const registryLicense = "Blizzard client data (extracted DB2 rows; game names and text remain Blizzard Entertainment's and are not covered by upstream data licenses)"
const registryAttribution = "In-house extracted client DB2 rows (Spell, SpellName, SpellMisc, SpellCastTimes, SpellRange, SpellDuration, SpellCooldowns), pinned to client build 1.60.1.71619."
const registryNotes = "C2a Vault base for client spell base canonical properties; pinned wowf-1.60.1.71619.sqlite sha256 88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad."

// IngestDryRun is a pure SELECT count query.
func IngestDryRun(ctx context.Context, pool *pgxpool.Pool, counts map[string]int, fileSHA string) (IngestDryResult, error) {
	var existing int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_records sr JOIN public.source_snapshots ss USING (snapshot_id) WHERE ss.origin_key = $1`, OriginKey).Scan(&existing); err != nil {
		return IngestDryResult{}, fmt.Errorf("existing origin records: %w", err)
	}
	total := 0
	for _, n := range counts {
		total += n
	}
	return IngestDryResult{
		Command:               "ingest",
		Apply:                 false,
		FileSHA256:            fileSHA,
		VaultCounts:           counts,
		TotalRecords:          total,
		ExistingOriginRecords: existing,
	}, nil
}

func copySourceRecords(ctx context.Context, tx pgx.Tx, snapshotID int64, records []SourceRecord) (int64, error) {
	rows := make([][]any, 0, len(records))
	for _, r := range records {
		rows = append(rows, []any{snapshotID, r.RecordKind, r.RecordKey, r.Payload, r.SHA256})
	}
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "source_records"},
		[]string{"snapshot_id", "record_kind", "record_key", "payload", "sha256"},
		pgx.CopyFromRows(rows))
	if err != nil {
		return 0, err
	}
	return n, nil
}

func deleteSnapshotData(ctx context.Context, tx pgx.Tx, snapshotID int64) error {
	stmts := []string{
		`DELETE FROM public.assertion_qualifiers WHERE assertion_id IN (SELECT assertion_id FROM public.statement_assertions WHERE snapshot_id = $1)`,
		`DELETE FROM public.assertion_references WHERE assertion_id IN (SELECT assertion_id FROM public.statement_assertions WHERE snapshot_id = $1)`,
		`DELETE FROM public.statement_assertions WHERE snapshot_id = $1`,
		`DELETE FROM public.source_records WHERE snapshot_id = $1`,
	}
	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s, snapshotID); err != nil {
			return err
		}
	}
	return nil
}

// IngestApply writes the Vault snapshot in one transaction.
func IngestApply(ctx context.Context, pool *pgxpool.Pool, records []SourceRecord, absPath string) (IngestApplyResult, error) {
	var res IngestApplyResult
	res.Command = "ingest"
	res.Apply = true
	res.FileSHA256 = PinnedSQLiteSHA256
	res.TotalRecords = len(records)

	tx, err := pool.Begin(ctx)
	if err != nil {
		return res, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (origin_key) DO NOTHING`,
		OriginKey, "client-db2", "Client DB2 Spell Base Facts", registryLicense, registryAttribution, "", "client_verified", registryNotes); err != nil {
		return res, fmt.Errorf("upsert source_registry: %w", err)
	}

	var snapshotID int64
	var rowCount int64
	err = tx.QueryRow(ctx, `SELECT snapshot_id, row_count FROM public.source_snapshots WHERE origin_key=$1 AND file_path=$2 AND file_sha256=$3`,
		OriginKey, absPath, PinnedSQLiteSHA256).Scan(&snapshotID, &rowCount)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return res, err
	}

	skipped := false
	var inserted int64
	if err == nil {
		// Compare (record_kind, record_key, sha256) triples exactly.
		sorted := append([]SourceRecord(nil), records...)
		sort.Slice(sorted, func(i, j int) bool {
			if sorted[i].RecordKind != sorted[j].RecordKind {
				return sorted[i].RecordKind < sorted[j].RecordKind
			}
			return sorted[i].RecordKey < sorted[j].RecordKey
		})
		rows, err := tx.Query(ctx, `SELECT record_kind, record_key, sha256 FROM public.source_records WHERE snapshot_id=$1 ORDER BY record_kind, record_key`, snapshotID)
		if err != nil {
			return res, err
		}
		type triple struct{ kind, key, sha string }
		var existing []triple
		for rows.Next() {
			var t triple
			if err := rows.Scan(&t.kind, &t.key, &t.sha); err != nil {
				rows.Close()
				return res, err
			}
			existing = append(existing, t)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return res, err
		}
		rows.Close()
		match := len(existing) == len(sorted) && rowCount == int64(len(sorted))
		if match {
			for i := range sorted {
				if existing[i].kind != sorted[i].RecordKind || existing[i].key != sorted[i].RecordKey || existing[i].sha != sorted[i].SHA256 {
					match = false
					break
				}
			}
		}
		if match {
			skipped = true
		} else {
			if err := deleteSnapshotData(ctx, tx, snapshotID); err != nil {
				return res, fmt.Errorf("delete existing snapshot data: %w", err)
			}
			n, err := copySourceRecords(ctx, tx, snapshotID, sorted)
			if err != nil {
				return res, fmt.Errorf("copy source_records: %w", err)
			}
			inserted = n
			if _, err := tx.Exec(ctx, `UPDATE public.source_snapshots SET row_count=$2, parser_version=$3, client_build=$4 WHERE snapshot_id=$1`,
				snapshotID, int64(len(sorted)), ParserVersion, TargetBuild); err != nil {
				return res, err
			}
		}
	} else {
		// source_commit is NOT NULL in the schema; empty string is the
		// stored representation (never a commit for this pinned file).
		if err := tx.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1,'',$2,$3,$4,$5,$6) RETURNING snapshot_id`,
			OriginKey, TargetBuild, absPath, PinnedSQLiteSHA256, ParserVersion, len(records)).Scan(&snapshotID); err != nil {
			return res, fmt.Errorf("insert source_snapshots: %w", err)
		}
		n, err := copySourceRecords(ctx, tx, snapshotID, records)
		if err != nil {
			return res, fmt.Errorf("copy source_records: %w", err)
		}
		inserted = n
	}

	// Clean up any other stale snapshots for this origin only.
	rows, err := tx.Query(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=$1 AND snapshot_id <> $2`, OriginKey, snapshotID)
	if err != nil {
		return res, err
	}
	var stale []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return res, err
		}
		stale = append(stale, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, err
	}
	rows.Close()
	for _, id := range stale {
		if err := deleteSnapshotData(ctx, tx, id); err != nil {
			return res, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.source_snapshots WHERE origin_key=$1 AND snapshot_id=$2`, OriginKey, id); err != nil {
			return res, err
		}
	}

	var cnt int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.source_records WHERE snapshot_id=$1`, snapshotID).Scan(&cnt); err != nil {
		return res, err
	}
	if cnt != int64(len(records)) {
		return res, fmt.Errorf("source_records count %d want %d", cnt, len(records))
	}
	if err := tx.Commit(ctx); err != nil {
		return res, err
	}
	res.SnapshotID = snapshotID
	res.InsertedRecords = inserted
	res.SkippedIdentical = skipped
	return res, nil
}

func latestSnapshot(ctx context.Context, q querier) (int64, error) {
	var id int64
	err := q.QueryRow(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key = $1 ORDER BY snapshot_id DESC LIMIT 1`, OriginKey).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("run ingest first: no snapshot for origin %s", OriginKey)
	}
	if err != nil {
		return 0, err
	}
	return id, nil
}

func loadVaultRows(ctx context.Context, q querier, snapshotID int64) ([]VaultRow, error) {
	rows, err := q.Query(ctx, `SELECT record_kind, record_key, payload FROM public.source_records WHERE snapshot_id = $1 AND record_kind = ANY($2::text[]) ORDER BY record_kind, record_key`,
		snapshotID, RecordKinds)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VaultRow
	for rows.Next() {
		var kind, key string
		var payloadBytes []byte
		if err := rows.Scan(&kind, &key, &payloadBytes); err != nil {
			return nil, err
		}
		var m map[string]any
		if err := json.Unmarshal(payloadBytes, &m); err != nil {
			return nil, fmt.Errorf("unmarshal payload %s/%s: %w", kind, key, err)
		}
		if m == nil {
			m = map[string]any{}
		}
		out = append(out, VaultRow{RecordKind: kind, RecordKey: key, Payload: m})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// RunDryRun is a pure SELECT derivation.
func RunDryRun(ctx context.Context, pool *pgxpool.Pool) (RunResult, error) {
	snapshotID, err := latestSnapshot(ctx, pool)
	if err != nil {
		return RunResult{}, err
	}
	rows, err := loadVaultRows(ctx, pool, snapshotID)
	if err != nil {
		return RunResult{}, err
	}
	assertions, err := BuildAssertions(rows)
	if err != nil {
		return RunResult{}, err
	}
	return RunResult{
		Command:          "run",
		Apply:            false,
		SnapshotID:       snapshotID,
		AssertionCount:   len(assertions),
		AssertionDigest:  AssertionDigest(assertions),
		CountsByProperty: CountsByProperty(assertions),
	}, nil
}

// RunApply derives Ledger assertions in one transaction. A second apply
// with identical content performs zero DML on the Ledger tables.
func RunApply(ctx context.Context, pool *pgxpool.Pool) (RunResult, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return RunResult{}, err
	}
	defer tx.Rollback(ctx)

	snapshotID, err := latestSnapshot(ctx, tx)
	if err != nil {
		return RunResult{}, err
	}
	rows, err := loadVaultRows(ctx, tx, snapshotID)
	if err != nil {
		return RunResult{}, err
	}
	assertions, err := BuildAssertions(rows)
	if err != nil {
		return RunResult{}, err
	}
	res := RunResult{
		Command:          "run",
		Apply:            true,
		SnapshotID:       snapshotID,
		AssertionCount:   len(assertions),
		AssertionDigest:  AssertionDigest(assertions),
		CountsByProperty: CountsByProperty(assertions),
	}

	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE sb_desired (kind text, entity_id text, property text, value_json jsonb, rank text, layer text, source text, target_build text) ON COMMIT DROP`); err != nil {
		return RunResult{}, fmt.Errorf("create temp desired: %w", err)
	}
	copyRows := make([][]any, 0, len(assertions))
	for _, a := range assertions {
		copyRows = append(copyRows, []any{a.Kind, a.EntityID, a.Property, string(a.ValueJSON), a.Rank, a.Layer, a.Source, a.TargetBuild})
	}
	if len(copyRows) > 0 {
		if _, err := tx.CopyFrom(ctx, pgx.Identifier{"sb_desired"},
			[]string{"kind", "entity_id", "property", "value_json", "rank", "layer", "source", "target_build"},
			pgx.CopyFromRows(copyRows)); err != nil {
			return RunResult{}, fmt.Errorf("copy desired: %w", err)
		}
	}

	var onlyDesired, onlyExisting, existingCount, existingRefs, existingCommitNonNull int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM ((SELECT kind, entity_id, property, value_json, rank, layer, source, target_build FROM sb_desired) EXCEPT (SELECT kind, entity_id, property, value_json, rank, layer, source, target_build FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2)) d`, OriginKey, snapshotID).Scan(&onlyDesired); err != nil {
		return RunResult{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM ((SELECT kind, entity_id, property, value_json, rank, layer, source, target_build FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2) EXCEPT (SELECT kind, entity_id, property, value_json, rank, layer, source, target_build FROM sb_desired)) d`, OriginKey, snapshotID).Scan(&onlyExisting); err != nil {
		return RunResult{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2`, OriginKey, snapshotID).Scan(&existingCount); err != nil {
		return RunResult{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.assertion_references ar JOIN public.statement_assertions sa USING (assertion_id) WHERE sa.origin_key=$1 AND sa.snapshot_id=$2`, OriginKey, snapshotID).Scan(&existingRefs); err != nil {
		return RunResult{}, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2 AND (source_commit IS NOT NULL)`, OriginKey, snapshotID).Scan(&existingCommitNonNull); err != nil {
		return RunResult{}, err
	}

	identical := onlyDesired == 0 && onlyExisting == 0 && existingCount == int64(len(assertions)) && existingRefs == int64(len(assertions)) && existingCommitNonNull == 0
	if identical {
		res.SkippedIdentical = true
		if err := tx.Commit(ctx); err != nil {
			return RunResult{}, err
		}
		return res, nil
	}

	if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_qualifiers WHERE assertion_id IN (SELECT assertion_id FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2)`, OriginKey, snapshotID); err != nil {
		return RunResult{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_references WHERE assertion_id IN (SELECT assertion_id FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2)`, OriginKey, snapshotID); err != nil {
		return RunResult{}, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2`, OriginKey, snapshotID); err != nil {
		return RunResult{}, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO public.statement_assertions (kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, source_commit, target_build) SELECT kind, entity_id, property, value_json, rank, $1, $2, layer, source, NULL, target_build FROM sb_desired`, OriginKey, snapshotID)
	if err != nil {
		return RunResult{}, fmt.Errorf("insert assertions: %w", err)
	}
	if tag.RowsAffected() != int64(len(assertions)) {
		return RunResult{}, fmt.Errorf("inserted assertions %d want %d", tag.RowsAffected(), len(assertions))
	}
	rtag, err := tx.Exec(ctx, `INSERT INTO public.assertion_references (assertion_id, ref_hash, ref_url, ref_note, source_commit, target_build) SELECT sa.assertion_id, md5(sa.value_json::text), NULL, sa.source, NULL, sa.target_build FROM public.statement_assertions sa WHERE sa.origin_key = $1 AND sa.snapshot_id = $2`, OriginKey, snapshotID)
	if err != nil {
		return RunResult{}, fmt.Errorf("insert assertion references: %w", err)
	}
	if rtag.RowsAffected() != int64(len(assertions)) {
		return RunResult{}, fmt.Errorf("inserted assertion references %d want %d", rtag.RowsAffected(), len(assertions))
	}
	var total int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2`, OriginKey, snapshotID).Scan(&total); err != nil {
		return RunResult{}, err
	}
	if total != int64(len(assertions)) {
		return RunResult{}, fmt.Errorf("statement_assertions total %d want %d", total, len(assertions))
	}
	if err := tx.Commit(ctx); err != nil {
		return RunResult{}, err
	}
	res.SkippedIdentical = false
	return res, nil
}
