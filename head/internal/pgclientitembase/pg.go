package pgclientitembase

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AllowIngestWrite / AllowRunWrite are the prod interlocks.
func AllowIngestWrite(dbname string, apply bool, allowProd bool, confirmDB string) error {
	return allowWrite("ingest", dbname, apply, allowProd, confirmDB)
}
func AllowRunWrite(dbname string, apply bool, allowProd bool, confirmDB string) error {
	return allowWrite("run", dbname, apply, allowProd, confirmDB)
}
func allowWrite(cmd, dbname string, apply bool, allowProd bool, confirmDB string) error {
	if !apply {
		return nil
	}
	if dbname == ProdDBName {
		if !allowProd || confirmDB != ProdDBName {
			if cmd == "ingest" {
				return fmt.Errorf("refusing to write to database %q: prod ingest requires --allow-prod-vault-ingest and --confirm-db=%s", dbname, ProdDBName)
			}
			return fmt.Errorf("refusing to write to database %q: prod run requires --allow-prod-ledger-run and --confirm-db=%s", dbname, ProdDBName)
		}
	}
	return nil
}

// AssertVaultTablesExist checks required tables via to_regclass.
func AssertVaultTablesExist(ctx context.Context, pool *pgxpool.Pool) error {
	for _, tbl := range []string{"public.source_registry", "public.source_snapshots", "public.source_records"} {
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

const registryLicense = "Blizzard client data (extracted DB2 rows; game names and text remain Blizzard Entertainment's and are not covered by upstream data licenses)"
const registryAttribution = "In-house extracted client DB2 rows (Item, ItemSparse), pinned to client build 1.60.1.71619."
const registryNotes = "C2b Vault base for item and item_detail canonical properties; pinned wowf-1.60.1.71619.sqlite sha256 88f9458ad57135b689a16581726707691df3765c88746840cf9923c7ee2314ad."

func ensureRegistry(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (origin_key) DO NOTHING`,
		OriginKey, "client-db2", "Client DB2 Item Base Facts", registryLicense, registryAttribution, "", "client_verified", registryNotes)
	return err
}

func copyRecords(ctx context.Context, tx pgx.Tx, snapshotID int64, records []EncodedRecord) error {
	rows := make([][]any, 0, len(records))
	for _, r := range records {
		rows = append(rows, []any{snapshotID, r.RecordKind, r.RecordKey, r.Payload, r.SHA256})
	}
	n, err := tx.CopyFrom(ctx, pgx.Identifier{"public", "source_records"}, []string{"snapshot_id", "record_kind", "record_key", "payload", "sha256"}, pgx.CopyFromRows(rows))
	if err != nil {
		return err
	}
	if n != int64(len(records)) {
		return fmt.Errorf("copied source_records = %d, want %d", n, len(records))
	}
	return nil
}

func cleanupStaleSnapshots(ctx context.Context, tx pgx.Tx, keep int64) error {
	// Delete ledger children for stale snapshots of this origin only.
	if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_qualifiers WHERE assertion_id IN (SELECT assertion_id FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id <> $2)`, OriginKey, keep); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_references WHERE assertion_id IN (SELECT assertion_id FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id <> $2)`, OriginKey, keep); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id <> $2`, OriginKey, keep); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id IN (SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=$1 AND snapshot_id <> $2)`, OriginKey, keep); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.source_snapshots WHERE origin_key=$1 AND snapshot_id <> $2`, OriginKey, keep); err != nil {
		return err
	}
	return nil
}

// IngestVault applies the Vault ingest in one transaction. records may be a
// small fixture in tests; the CLI enforces full pinned counts before calling.
func IngestVault(ctx context.Context, pool *pgxpool.Pool, absPath, fileSHA string, records []EncodedRecord) (int64, bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback(ctx)
	if err := ensureRegistry(ctx, tx); err != nil {
		return 0, false, err
	}
	var existingID int64
	var rowCount int64
	err = tx.QueryRow(ctx, `SELECT snapshot_id, row_count FROM public.source_snapshots WHERE origin_key=$1 AND file_path=$2 AND file_sha256=$3`, OriginKey, absPath, fileSHA).Scan(&existingID, &rowCount)
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, err
	}
	var sid int64
	skipped := false
	if found {
		sid = existingID
		// Compare ordered (record_kind, record_key, sha256).
		rows, err := tx.Query(ctx, `SELECT record_kind, record_key, sha256 FROM public.source_records WHERE snapshot_id=$1 ORDER BY record_kind, record_key`, sid)
		if err != nil {
			return 0, false, err
		}
		var existing []EncodedRecord
		for rows.Next() {
			var r EncodedRecord
			if err := rows.Scan(&r.RecordKind, &r.RecordKey, &r.SHA256); err != nil {
				rows.Close()
				return 0, false, err
			}
			existing = append(existing, r)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return 0, false, err
		}
		rows.Close()
		// Build sorted expected list in text order.
		expected := append([]EncodedRecord(nil), records...)
		// records from LoadSQLiteVault are sorted by kind then text key;
		// ensure same order.
		sortEncoded(expected)
		match := rowCount == int64(len(records)) && len(existing) == len(records)
		if match {
			for i := range existing {
				if existing[i].RecordKind != expected[i].RecordKind || existing[i].RecordKey != expected[i].RecordKey || existing[i].SHA256 != expected[i].SHA256 {
					match = false
					break
				}
			}
		}
		if match {
			skipped = true
		} else {
			if _, err := tx.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id=$1`, sid); err != nil {
				return 0, false, err
			}
			if err := copyRecords(ctx, tx, sid, records); err != nil {
				return 0, false, err
			}
			if _, err := tx.Exec(ctx, `UPDATE public.source_snapshots SET row_count=$1, parser_version=$2, client_build=$3 WHERE snapshot_id=$4`, int64(len(records)), ParserVersion, TargetBuild, sid); err != nil {
				return 0, false, err
			}
			if err := cleanupStaleSnapshots(ctx, tx, sid); err != nil {
				return 0, false, err
			}
		}
	} else {
		// source_snapshots.source_commit is NOT NULL DEFAULT '' in schema;
		// omitting it yields '' (NULL would violate the constraint).
		if err := tx.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1,'',$2,$3,$4,$5,$6) RETURNING snapshot_id`,
			OriginKey, TargetBuild, absPath, fileSHA, ParserVersion, int64(len(records))).Scan(&sid); err != nil {
			return 0, false, err
		}
		if err := copyRecords(ctx, tx, sid, records); err != nil {
			return 0, false, err
		}
		if err := cleanupStaleSnapshots(ctx, tx, sid); err != nil {
			return 0, false, err
		}
	}
	var cnt int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.source_records WHERE snapshot_id=$1`, sid).Scan(&cnt); err != nil {
		return 0, false, err
	}
	if cnt != int64(len(records)) {
		return 0, false, fmt.Errorf("source_records count for snapshot %d = %d, want %d", sid, cnt, len(records))
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, false, err
	}
	return sid, skipped, nil
}

func sortEncoded(recs []EncodedRecord) {
	sort.Slice(recs, func(i, j int) bool {
		if recs[i].RecordKind != recs[j].RecordKind {
			return recs[i].RecordKind < recs[j].RecordKind
		}
		if recs[i].RecordKey != recs[j].RecordKey {
			return recs[i].RecordKey < recs[j].RecordKey
		}
		return recs[i].SHA256 < recs[j].SHA256
	})
}

// LatestSnapshotID returns the newest snapshot for OriginKey.
func LatestSnapshotID(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	var id int64
	err := pool.QueryRow(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=$1 ORDER BY snapshot_id DESC LIMIT 1`, OriginKey).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("run ingest first: no snapshot for origin client-db2-item-base")
	}
	return id, err
}

// LoadVaultRows loads and unmarshals payloads for a snapshot.
func LoadVaultRows(ctx context.Context, pool *pgxpool.Pool, snapshotID int64) ([]VaultRow, error) {
	rows, err := pool.Query(ctx, `SELECT record_kind, record_key, payload FROM public.source_records WHERE snapshot_id=$1 AND record_kind IN ('Item','ItemSparse') ORDER BY record_kind, record_key`, snapshotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VaultRow
	for rows.Next() {
		var kind, key string
		var payload []byte
		if err := rows.Scan(&kind, &key, &payload); err != nil {
			return nil, err
		}
		m, err := decodePayload(payload)
		if err != nil {
			return nil, err
		}
		out = append(out, VaultRow{RecordKind: kind, RecordKey: key, Payload: m})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func decodePayload(b []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

// LoadEntitySet loads item/item_detail entities.
func LoadEntitySet(ctx context.Context, pool *pgxpool.Pool) (map[string]bool, error) {
	rows, err := pool.Query(ctx, `SELECT kind, id FROM public.entities WHERE kind IN ('item','item_detail')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[string]bool{}
	for rows.Next() {
		var kind, id string
		if err := rows.Scan(&kind, &id); err != nil {
			return nil, err
		}
		m[kind+":"+id] = true
	}
	return m, rows.Err()
}

// ApplyRun reconciles statement_assertions for (OriginKey, snapshotID) in one tx.
// Generic over len(assertions); CLI enforces full counts.
func ApplyRun(ctx context.Context, pool *pgxpool.Pool, snapshotID int64, assertions []AssertionOut) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE pg_itembase_desired (kind text, entity_id text, property text, value_json jsonb, rank text, layer text, source text, target_build text, PRIMARY KEY (kind, property, entity_id)) ON COMMIT DROP`); err != nil {
		return false, err
	}
	if len(assertions) > 0 {
		rows := make([][]any, 0, len(assertions))
		for _, a := range assertions {
			src := a.Source
			rows = append(rows, []any{a.Kind, a.EntityID, a.Property, a.ValueJSON, a.Rank, a.Layer, src, a.TargetBuild})
		}
		n, err := tx.CopyFrom(ctx, pgx.Identifier{"pg_itembase_desired"}, []string{"kind", "entity_id", "property", "value_json", "rank", "layer", "source", "target_build"}, pgx.CopyFromRows(rows))
		if err != nil {
			return false, err
		}
		if n != int64(len(assertions)) {
			return false, fmt.Errorf("copied desired = %d, want %d", n, len(assertions))
		}
	}
	var existingCount, forward, reverse, refsCount int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2`, OriginKey, snapshotID).Scan(&existingCount); err != nil {
		return false, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT kind, entity_id, property, value_json, rank, layer, source, target_build FROM pg_itembase_desired EXCEPT SELECT kind, entity_id, property, value_json, rank, layer, source, target_build FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2) t`, OriginKey, snapshotID).Scan(&forward); err != nil {
		return false, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT kind, entity_id, property, value_json, rank, layer, source, target_build FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2 EXCEPT SELECT kind, entity_id, property, value_json, rank, layer, source, target_build FROM pg_itembase_desired) t`, OriginKey, snapshotID).Scan(&reverse); err != nil {
		return false, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions sa JOIN public.assertion_references ar ON ar.assertion_id=sa.assertion_id WHERE sa.origin_key=$1 AND sa.snapshot_id=$2`, OriginKey, snapshotID).Scan(&refsCount); err != nil {
		return false, err
	}
	want := int64(len(assertions))
	if existingCount == want && forward == 0 && reverse == 0 && refsCount == want {
		if err := tx.Commit(ctx); err != nil {
			return false, err
		}
		return true, nil
	}
	sub := `SELECT assertion_id FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2`
	if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_qualifiers WHERE assertion_id IN (`+sub+`)`, OriginKey, snapshotID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_references WHERE assertion_id IN (`+sub+`)`, OriginKey, snapshotID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2`, OriginKey, snapshotID); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO public.statement_assertions (kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, source_commit, target_build) SELECT kind, entity_id, property, value_json, rank, $1, $2, layer, source, NULL, target_build FROM pg_itembase_desired`, OriginKey, snapshotID)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != want {
		return false, fmt.Errorf("inserted assertions = %d, want %d", tag.RowsAffected(), want)
	}
	tag2, err := tx.Exec(ctx, `INSERT INTO public.assertion_references (assertion_id, ref_hash, ref_url, ref_note, source_commit, target_build) SELECT sa.assertion_id, md5(sa.value_json::text), NULL, sa.source, NULL, sa.target_build FROM public.statement_assertions sa WHERE sa.origin_key=$1 AND sa.snapshot_id=$2`, OriginKey, snapshotID)
	if err != nil {
		return false, err
	}
	if tag2.RowsAffected() != want {
		return false, fmt.Errorf("inserted references = %d, want %d", tag2.RowsAffected(), want)
	}
	var cnt int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2`, OriginKey, snapshotID).Scan(&cnt); err != nil {
		return false, err
	}
	if cnt != want {
		return false, fmt.Errorf("statement_assertions count = %d, want %d", cnt, want)
	}
	// Per (kind,property) verification against desired counts.
	rows, err := tx.Query(ctx, `SELECT kind, property, count(*) FROM public.statement_assertions WHERE origin_key=$1 AND snapshot_id=$2 GROUP BY kind, property`, OriginKey, snapshotID)
	if err != nil {
		return false, err
	}
	got := map[string]int64{}
	for rows.Next() {
		var k, p string
		var c int64
		if err := rows.Scan(&k, &p, &c); err != nil {
			rows.Close()
			return false, err
		}
		got[k+"."+p] = c
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	rows.Close()
	wantCounts := CountsByKey(assertions)
	if len(got) != len(wantCounts) {
		return false, fmt.Errorf("group counts keys = %d, want %d", len(got), len(wantCounts))
	}
	for k, w := range wantCounts {
		if got[k] != w {
			return false, fmt.Errorf("group count %q = %d, want %d", k, got[k], w)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return false, nil
}
