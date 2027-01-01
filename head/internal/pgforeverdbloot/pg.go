package pgforeverdbloot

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

// AllowIngestWrite / AllowRunWrite are the prod write interlocks.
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

// AssertVaultTablesExist verifies Vault/Ledger tables and key columns exist.
func AssertVaultTablesExist(ctx context.Context, pool *pgxpool.Pool) error {
	required := map[string][]string{
		"public.source_registry":         {"origin_key", "origin_family", "name", "license_spdx", "attribution_text", "repo_url", "trust_tier", "notes"},
		"public.source_snapshots":        {"snapshot_id", "origin_key", "source_commit", "client_build", "file_path", "file_sha256", "parser_version", "row_count"},
		"public.source_records":          {"snapshot_id", "record_kind", "record_key", "payload", "sha256"},
		"public.statement_assertions":    {"assertion_id", "kind", "entity_id", "property", "value_json", "value_hash", "rank", "origin_key", "snapshot_id", "layer", "source", "source_commit", "target_build"},
		"public.source_license_evidence": {"origin_key", "artifact_kind", "artifact_label", "source_file_path", "artifact_sha256", "repo_url", "git_commit", "build_pin", "excerpt", "full_text"},
		"public.assertion_references":    {"assertion_id", "ref_hash", "ref_note"},
	}
	for tbl, cols := range required {
		var reg *string
		if err := pool.QueryRow(ctx, `SELECT to_regclass($1)::text`, tbl).Scan(&reg); err != nil {
			return err
		}
		if reg == nil {
			return fmt.Errorf("required table %s does not exist", tbl)
		}
		for _, col := range cols {
			var exists bool
			if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name=$1 AND column_name=$2)`, tableNameOnly(tbl), col).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return fmt.Errorf("required column %s.%s does not exist", tbl, col)
			}
		}
	}
	return nil
}

func tableNameOnly(qualified string) string {
	for i := 0; i < len(qualified); i++ {
		if qualified[i] == '.' {
			return qualified[i+1:]
		}
	}
	return qualified
}

func ensureRegistry(ctx context.Context, tx pgx.Tx) error {
	var cnt int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.source_registry WHERE origin_key=$1`, OriginKey).Scan(&cnt); err != nil {
		return err
	}
	if cnt == 0 {
		_, err := tx.Exec(ctx, `INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
			OriginKey, OriginFamily, RegistryName, LicenseSPDX, AttributionText, RepoURL, TrustTier, RegistryNotes)
		return err
	}
	var fam, lic, attr, repo, tier string
	if err := tx.QueryRow(ctx, `SELECT origin_family, license_spdx, attribution_text, repo_url, trust_tier FROM public.source_registry WHERE origin_key=$1`, OriginKey).Scan(&fam, &lic, &attr, &repo, &tier); err != nil {
		return err
	}
	if fam != OriginFamily || lic != LicenseSPDX || attr != AttributionText || repo != RepoURL || tier != TrustTier {
		return fmt.Errorf("pre-existing source_registry row %q has mismatched provenance fields (family=%q license=%q tier=%q)", OriginKey, fam, lic, tier)
	}
	return nil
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

type OriginIngest struct {
	AbsPath      string
	FileSHA      string
	SourceCommit string
	TargetBuild  string
	Records      []EncodedRecord
}

func cleanupStaleForOrigin(ctx context.Context, tx pgx.Tx, keep int64) error {
	rows, err := tx.Query(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=$1 AND parser_version=$2 AND snapshot_id <> $3 ORDER BY snapshot_id`, OriginKey, ParserVersion, keep)
	if err != nil {
		return err
	}
	var stale []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		stale = append(stale, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(stale) == 0 {
		return nil
	}
	// statement_assertions and source_records have ON DELETE CASCADE FKs to source_snapshots;
	// assertion_references/assertion_qualifiers cascade from statement_assertions.
	if _, err := tx.Exec(ctx, `DELETE FROM public.source_snapshots WHERE snapshot_id=ANY($1)`, stale); err != nil {
		return err
	}
	return nil
}

// IngestOrigin applies the single origin's Vault snapshot + registry + evidence in one tx.
func IngestOrigin(ctx context.Context, pool *pgxpool.Pool, o OriginIngest, evidence []LicenseEvidence) (int64, bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback(ctx)
	if err := ensureRegistry(ctx, tx); err != nil {
		return 0, false, err
	}
	var existingID, rowCount int64
	err = tx.QueryRow(ctx, `SELECT snapshot_id, row_count FROM public.source_snapshots WHERE origin_key=$1 AND file_path=$2 AND file_sha256=$3 ORDER BY snapshot_id DESC LIMIT 1`, OriginKey, o.AbsPath, o.FileSHA).Scan(&existingID, &rowCount)
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, err
	}
	var sid int64
	skipped := false
	if found {
		sid = existingID
		rrows, err := tx.Query(ctx, `SELECT record_kind, record_key, sha256 FROM public.source_records WHERE snapshot_id=$1`, sid)
		if err != nil {
			return 0, false, err
		}
		var existing []EncodedRecord
		for rrows.Next() {
			var r EncodedRecord
			if err := rrows.Scan(&r.RecordKind, &r.RecordKey, &r.SHA256); err != nil {
				rrows.Close()
				return 0, false, err
			}
			existing = append(existing, r)
		}
		if err := rrows.Err(); err != nil {
			rrows.Close()
			return 0, false, err
		}
		rrows.Close()
		sortRecords(existing)
		expected := append([]EncodedRecord(nil), o.Records...)
		sortRecords(expected)
		match := rowCount == int64(len(o.Records)) && len(existing) == len(o.Records)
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
			if err := copyRecords(ctx, tx, sid, o.Records); err != nil {
				return 0, false, err
			}
			if _, err := tx.Exec(ctx, `UPDATE public.source_snapshots SET row_count=$1, parser_version=$2, client_build=$3, source_commit=$4 WHERE snapshot_id=$5`, int64(len(o.Records)), ParserVersion, o.TargetBuild, o.SourceCommit, sid); err != nil {
				return 0, false, err
			}
		}
	} else {
		if err := tx.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING snapshot_id`,
			OriginKey, o.SourceCommit, o.TargetBuild, o.AbsPath, o.FileSHA, ParserVersion, int64(len(o.Records))).Scan(&sid); err != nil {
			return 0, false, err
		}
		if err := copyRecords(ctx, tx, sid, o.Records); err != nil {
			return 0, false, err
		}
	}
	if err := cleanupStaleForOrigin(ctx, tx, sid); err != nil {
		return 0, false, err
	}
	var cnt int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.source_records WHERE snapshot_id=$1`, sid).Scan(&cnt); err != nil {
		return 0, false, err
	}
	if cnt != int64(len(o.Records)) {
		return 0, false, fmt.Errorf("source_records count for snapshot %d = %d, want %d", sid, cnt, len(o.Records))
	}
	for _, e := range evidence {
		if _, err := tx.Exec(ctx, `INSERT INTO public.source_license_evidence (origin_key, artifact_kind, artifact_label, source_file_path, artifact_sha256, repo_url, git_commit, build_pin, excerpt, full_text) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT (origin_key, artifact_label, artifact_sha256) DO NOTHING`,
			e.OriginKey, e.ArtifactKind, e.ArtifactLabel, e.SourceFilePath, e.ArtifactSHA256, e.RepoURL, e.GitCommit, e.BuildPin, e.Excerpt, e.FullText); err != nil {
			return 0, false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, false, err
	}
	return sid, skipped, nil
}

func LatestSnapshot(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	var sid int64
	err := pool.QueryRow(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=$1 AND parser_version=$2 ORDER BY snapshot_id DESC LIMIT 1`, OriginKey, ParserVersion).Scan(&sid)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("run ingest first: missing snapshot for origin " + OriginKey)
	}
	return sid, err
}

func LoadVaultRows(ctx context.Context, pool *pgxpool.Pool, snapshotID int64) ([]VaultRow, error) {
	rows, err := pool.Query(ctx, `SELECT snapshot_id, record_kind, record_key, payload FROM public.source_records WHERE snapshot_id=$1 ORDER BY record_kind, record_key`, snapshotID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VaultRow{}
	for rows.Next() {
		var sid int64
		var kind, key string
		var payload []byte
		if err := rows.Scan(&sid, &kind, &key, &payload); err != nil {
			return nil, err
		}
		dec := json.NewDecoder(bytes.NewReader(payload))
		dec.UseNumber()
		m := map[string]any{}
		if err := dec.Decode(&m); err != nil {
			return nil, err
		}
		out = append(out, VaultRow{OriginKey: OriginKey, RecordKind: kind, RecordKey: key, Payload: m})
	}
	return out, rows.Err()
}

func LoadEntitySet(ctx context.Context, pool *pgxpool.Pool) (map[string]bool, error) {
	rows, err := pool.Query(ctx, `SELECT kind, id FROM public.entities`)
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

// ApplyRun reconciles statement_assertions for OriginKey+snapshotID to the desired
// atomic per-edge set. Temp PK includes value_json so multiple edges per (kind,entity,property)
// are preserved, while statement_assertions_uniq (snapshot_id,kind,entity_id,property,value_hash,rank)
// is respected by deduplicated value_json. Never touches public.statements.
func ApplyRun(ctx context.Context, pool *pgxpool.Pool, snapshotID int64, assertions []AssertionOut) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE pg_fdl_desired (kind text, entity_id text, property text, value_json jsonb, rank text, origin_key text, snapshot_id bigint, layer text, source text, source_commit text, target_build text, PRIMARY KEY (kind, property, entity_id, value_json)) ON COMMIT DROP`); err != nil {
		return false, err
	}
	if len(assertions) > 0 {
		drows := make([][]any, 0, len(assertions))
		for _, a := range assertions {
			drows = append(drows, []any{a.Kind, a.EntityID, a.Property, a.ValueJSON, a.Rank, a.OriginKey, snapshotID, a.Layer, a.Source, a.SourceCommit, a.TargetBuild})
		}
		n, err := tx.CopyFrom(ctx, pgx.Identifier{"pg_fdl_desired"}, []string{"kind", "entity_id", "property", "value_json", "rank", "origin_key", "snapshot_id", "layer", "source", "source_commit", "target_build"}, pgx.CopyFromRows(drows))
		if err != nil {
			return false, err
		}
		if n != int64(len(assertions)) {
			return false, fmt.Errorf("copied desired = %d, want %d", n, len(assertions))
		}
	}
	const scope = `origin_key=$1 AND snapshot_id=$2`
	cols := `kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, COALESCE(source_commit,''), target_build`
	dcols := `kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, source_commit, target_build`
	var existingCount, forward, reverse, refsCount int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE `+scope, OriginKey, snapshotID).Scan(&existingCount); err != nil {
		return false, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT `+dcols+` FROM pg_fdl_desired EXCEPT SELECT `+cols+` FROM public.statement_assertions WHERE `+scope+`) t`, OriginKey, snapshotID).Scan(&forward); err != nil {
		return false, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT `+cols+` FROM public.statement_assertions WHERE `+scope+` EXCEPT SELECT `+dcols+` FROM pg_fdl_desired) t`, OriginKey, snapshotID).Scan(&reverse); err != nil {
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
	sub := `SELECT assertion_id FROM public.statement_assertions WHERE ` + scope
	if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_qualifiers WHERE assertion_id IN (`+sub+`)`, OriginKey, snapshotID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_references WHERE assertion_id IN (`+sub+`)`, OriginKey, snapshotID); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.statement_assertions WHERE `+scope, OriginKey, snapshotID); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO public.statement_assertions (kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, source_commit, target_build) SELECT kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, NULLIF(source_commit,''), target_build FROM pg_fdl_desired`)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != want {
		return false, fmt.Errorf("inserted assertions = %d, want %d", tag.RowsAffected(), want)
	}
	tag2, err := tx.Exec(ctx, `INSERT INTO public.assertion_references (assertion_id, ref_hash, ref_url, ref_note, source_commit, target_build) SELECT sa.assertion_id, md5(sa.value_json::text), NULL, sa.source, sa.source_commit, sa.target_build FROM public.statement_assertions sa WHERE sa.origin_key=$1 AND sa.snapshot_id=$2`, OriginKey, snapshotID)
	if err != nil {
		return false, err
	}
	if tag2.RowsAffected() != want {
		return false, fmt.Errorf("inserted references = %d, want %d", tag2.RowsAffected(), want)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return false, nil
}

// LoadCanonicalItemRewards reads canonical item_rewards statements (SELECT only).
func LoadCanonicalItemRewards(ctx context.Context, pool *pgxpool.Pool) (map[string][]byte, error) {
	rows, err := pool.Query(ctx, `SELECT entity_id, value_json FROM public.statements WHERE kind='quest' AND property='item_rewards'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]byte{}
	for rows.Next() {
		var qid string
		var val []byte
		if err := rows.Scan(&qid, &val); err != nil {
			return nil, err
		}
		out[qid] = val
	}
	return out, rows.Err()
}

// LoadWhatItDropsDropRates reads existing WhatItDrops Ledger drop_rate rows for the
// given item_ids (indexed by idx_assertions_ent_prop; SELECT only).
func LoadWhatItDropsDropRates(ctx context.Context, pool *pgxpool.Pool, itemIDs []string) ([]WhatItDropsPair, error) {
	if len(itemIDs) == 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx, `SELECT entity_id, value_json FROM public.statement_assertions WHERE kind='item_source' AND property='drop_rate' AND origin_key='whatitdrops-drop-tables' AND entity_id = ANY($1)`, itemIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []WhatItDropsPair{}
	for rows.Next() {
		var itemID string
		var raw []byte
		if err := rows.Scan(&itemID, &raw); err != nil {
			return nil, err
		}
		var v dropRateValue
		if err := json.Unmarshal(raw, &v); err != nil {
			continue
		}
		out = append(out, WhatItDropsPair{ItemID: itemID, NpcID: v.NpcID, ChancePer10000: v.ChancePer10000})
	}
	return out, rows.Err()
}

// SampleItemIDs extracts up to limit sorted item IDs that have positive-chance drop_rate assertions.
func SampleItemIDs(assertions []AssertionOut, limit int) []string {
	seen := map[string]bool{}
	for _, a := range assertions {
		if a.Kind == "item_source" && a.Property == PropertyDropRate {
			seen[a.EntityID] = true
		}
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		ni, nj := numericEntityID(ids[i]), numericEntityID(ids[j])
		if ni != nj {
			return ni < nj
		}
		return ids[i] < ids[j]
	})
	if limit > 0 && len(ids) > limit {
		ids = ids[:limit]
	}
	return ids
}
