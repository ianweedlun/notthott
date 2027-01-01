package pgworldannvault

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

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
	for _, tbl := range []string{"public.source_registry", "public.source_snapshots", "public.source_records", "public.statement_assertions", "public.source_license_evidence"} {
		var reg *string
		if err := pool.QueryRow(ctx, `SELECT to_regclass($1)::text`, tbl).Scan(&reg); err != nil {
			return err
		}
		if reg == nil {
			if tbl == "public.source_license_evidence" {
				return fmt.Errorf("source_license_evidence table missing: required table public.source_license_evidence does not exist")
			}
			return fmt.Errorf("required table %s does not exist", tbl)
		}
	}
	return nil
}

func ensureRegistries(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, `INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (origin_key) DO NOTHING`,
		"eglink-world", "eglink", "Efficient Games Link (EGLink)", "CC-BY-4.0", "Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0.", "https://efficient.games", "community_measured", "Wave 4 provenance origin for layer world:eglink; pinned world-eglink-36695d33.sqlite sha256 86714c7971699f729e9b8528fc17bcf10ab2c9de1748b8c49f488e016acdaf87 commit 36695d3301cdd49d4787ae2cca20547ae95e7a7e target_build 1.60.1.71542 manifest_sha256 b839a1336833f99dbce9d8a3f11b662d22509cb0eafc8b9fd30af9c8716956dc."); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) ON CONFLICT (origin_key) DO NOTHING`,
		"foreverfraddons-db", "foreverfraddons", "ForeverFrAddons forever-db slice", "GPL-3.0", "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)", "https://github.com/foreverfraddons/forever-db", "community_measured", "Source: https://github.com/foreverfraddons/forever-db (GPL-3.0 data; CC BY-SA 4.0 parts — NOT foreverdb.net per README-SOURCE.txt). Pinned commit 4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381 slice_build 2026-12-29 target_build 1.60.1.71542; LICENSE-DATA.txt merged upstreams include QuestieDB/CMaNGOS/Drop Tables (CC BY-SA 4.0) so corroboration overlap with those families is expected; origin_family foreverfraddons kept distinct from foreverdb."); err != nil {
		return err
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

// OriginIngest is one origin's ingest input.
type OriginIngest struct {
	OriginKey    string
	AbsPath      string
	FileSHA      string
	SourceCommit string
	TargetBuild  string
	Records      []EncodedRecord
}

func cleanupStaleForOrigin(ctx context.Context, tx pgx.Tx, originKey string, keep int64) error {
	rows, err := tx.Query(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=$1 AND parser_version=$2 AND snapshot_id <> $3 ORDER BY snapshot_id`, originKey, ParserVersion, keep)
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
	var canReadAssert bool
	if err := tx.QueryRow(ctx, `SELECT has_table_privilege('public.statement_assertions','SELECT')`).Scan(&canReadAssert); err != nil {
		return err
	}
	if canReadAssert {
		var cnt int64
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE snapshot_id = ANY($1)`, stale).Scan(&cnt); err != nil {
			return err
		}
		if cnt > 0 {
			var canDelQual bool
			if err := tx.QueryRow(ctx, `SELECT has_table_privilege('public.assertion_qualifiers','DELETE')`).Scan(&canDelQual); err != nil {
				return err
			}
			if canDelQual {
				if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_qualifiers WHERE assertion_id IN (SELECT assertion_id FROM public.statement_assertions WHERE snapshot_id=ANY($1))`, stale); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_references WHERE assertion_id IN (SELECT assertion_id FROM public.statement_assertions WHERE snapshot_id=ANY($1))`, stale); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM public.statement_assertions WHERE snapshot_id=ANY($1)`, stale); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id=ANY($1)`, stale); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.source_snapshots WHERE snapshot_id=ANY($1)`, stale); err != nil {
		return err
	}
	return nil
}

// IngestBoth applies both origins' Vault ingest in one transaction.
// Returns eglink-world snapshot id, foreverfraddons-db snapshot id, eglink-world skipped, foreverfraddons-db skipped.
func IngestBoth(ctx context.Context, pool *pgxpool.Pool, origins []OriginIngest, evidence []LicenseEvidence) (int64, int64, bool, bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, 0, false, false, err
	}
	defer tx.Rollback(ctx)
	if err := ensureRegistries(ctx, tx); err != nil {
		return 0, 0, false, false, err
	}
	var qID, pID int64
	var qSkip, pSkip bool
	for _, o := range origins {
		var existingID int64
		var rowCount int64
		err := tx.QueryRow(ctx, `SELECT snapshot_id, row_count FROM public.source_snapshots WHERE origin_key=$1 AND file_path=$2 AND file_sha256=$3 ORDER BY snapshot_id DESC LIMIT 1`, o.OriginKey, o.AbsPath, o.FileSHA).Scan(&existingID, &rowCount)
		found := err == nil
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return 0, 0, false, false, err
		}
		var sid int64
		skipped := false
		if found {
			sid = existingID
			rrows, err := tx.Query(ctx, `SELECT record_kind, record_key, sha256 FROM public.source_records WHERE snapshot_id=$1 ORDER BY record_kind, record_key`, sid)
			if err != nil {
				return 0, 0, false, false, err
			}
			var existing []EncodedRecord
			for rrows.Next() {
				var r EncodedRecord
				if err := rrows.Scan(&r.RecordKind, &r.RecordKey, &r.SHA256); err != nil {
					rrows.Close()
					return 0, 0, false, false, err
				}
				existing = append(existing, r)
			}
			if err := rrows.Err(); err != nil {
				rrows.Close()
				return 0, 0, false, false, err
			}
			rrows.Close()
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
				if err := cleanupStaleForOrigin(ctx, tx, o.OriginKey, sid); err != nil {
					return 0, 0, false, false, err
				}
			} else {
				if _, err := tx.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id=$1`, sid); err != nil {
					return 0, 0, false, false, err
				}
				if err := copyRecords(ctx, tx, sid, o.Records); err != nil {
					return 0, 0, false, false, err
				}
				if _, err := tx.Exec(ctx, `UPDATE public.source_snapshots SET row_count=$1, parser_version=$2, client_build=$3, source_commit=$4 WHERE snapshot_id=$5`, int64(len(o.Records)), ParserVersion, o.TargetBuild, o.SourceCommit, sid); err != nil {
					return 0, 0, false, false, err
				}
				if err := cleanupStaleForOrigin(ctx, tx, o.OriginKey, sid); err != nil {
					return 0, 0, false, false, err
				}
			}
		} else {
			if err := tx.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING snapshot_id`,
				o.OriginKey, o.SourceCommit, o.TargetBuild, o.AbsPath, o.FileSHA, ParserVersion, int64(len(o.Records))).Scan(&sid); err != nil {
				return 0, 0, false, false, err
			}
			if err := copyRecords(ctx, tx, sid, o.Records); err != nil {
				return 0, 0, false, false, err
			}
			if err := cleanupStaleForOrigin(ctx, tx, o.OriginKey, sid); err != nil {
				return 0, 0, false, false, err
			}
		}
		var cnt int64
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.source_records WHERE snapshot_id=$1`, sid).Scan(&cnt); err != nil {
			return 0, 0, false, false, err
		}
		if cnt != int64(len(o.Records)) {
			return 0, 0, false, false, fmt.Errorf("source_records count for snapshot %d = %d, want %d", sid, cnt, len(o.Records))
		}
		if o.OriginKey == "eglink-world" {
			qID, qSkip = sid, skipped
		} else if o.OriginKey == "foreverfraddons-db" {
			pID, pSkip = sid, skipped
		}
	}
	for _, e := range evidence {
		if _, err := tx.Exec(ctx, `INSERT INTO public.source_license_evidence (origin_key, artifact_kind, artifact_label, source_file_path, artifact_sha256, repo_url, git_commit, build_pin, excerpt, full_text) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) ON CONFLICT (origin_key, artifact_label, artifact_sha256) DO NOTHING`,
			e.OriginKey, e.ArtifactKind, e.ArtifactLabel, e.SourceFilePath, e.ArtifactSHA256, e.RepoURL, e.GitCommit, e.BuildPin, e.Excerpt, e.FullText); err != nil {
			return 0, 0, false, false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, 0, false, false, err
	}
	return qID, pID, qSkip, pSkip, nil
}

// LatestSnapshots returns (eglink-world, foreverfraddons-db) latest ParserVersion snapshot ids.
func LatestSnapshots(ctx context.Context, pool *pgxpool.Pool) (int64, int64, error) {
	var q, p int64
	err := pool.QueryRow(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=$1 AND parser_version=$2 ORDER BY snapshot_id DESC LIMIT 1`, "eglink-world", ParserVersion).Scan(&q)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, fmt.Errorf("run ingest first: missing snapshot for origin eglink-world")
	}
	if err != nil {
		return 0, 0, err
	}
	err = pool.QueryRow(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key=$1 AND parser_version=$2 ORDER BY snapshot_id DESC LIMIT 1`, "foreverfraddons-db", ParserVersion).Scan(&p)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, fmt.Errorf("run ingest first: missing snapshot for origin foreverfraddons-db")
	}
	if err != nil {
		return 0, 0, err
	}
	return q, p, nil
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

// LoadVaultRowsBoth loads both snapshots' Vault rows.
func LoadVaultRowsBoth(ctx context.Context, pool *pgxpool.Pool, sq, sp int64) ([]VaultRow, error) {
	rows, err := pool.Query(ctx, `SELECT snapshot_id, record_kind, record_key, payload FROM public.source_records WHERE snapshot_id IN ($1,$2) ORDER BY snapshot_id, record_kind, record_key`, sq, sp)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []VaultRow
	for rows.Next() {
		var sid int64
		var kind, key string
		var payload []byte
		if err := rows.Scan(&sid, &kind, &key, &payload); err != nil {
			return nil, err
		}
		m, err := decodePayload(payload)
		if err != nil {
			return nil, err
		}
		origin := "foreverfraddons-db"
		if sid == sq {
			origin = "eglink-world"
		}
		out = append(out, VaultRow{OriginKey: origin, RecordKind: kind, RecordKey: key, Payload: m})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// LoadEntitySet loads all public.entities rows.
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

// ApplyRunBoth reconciles statement_assertions for (Sq,Sp) in one tx.
// Generic over len(assertions); CLI dry-run enforces full counts.
func ApplyRunBoth(ctx context.Context, pool *pgxpool.Pool, sq, sp int64, assertions []AssertionOut) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE pg_wann_desired (origin_key text, snapshot_id bigint, kind text, entity_id text, property text, value_json jsonb, rank text, layer text, source text, source_commit text, target_build text, PRIMARY KEY (origin_key, kind, property, entity_id)) ON COMMIT DROP`); err != nil {
		return false, err
	}
	if len(assertions) > 0 {
		drows := make([][]any, 0, len(assertions))
		for _, a := range assertions {
			snap := sp
			if a.OriginKey == "eglink-world" {
				snap = sq
			}
			drows = append(drows, []any{a.OriginKey, snap, a.Kind, a.EntityID, a.Property, a.ValueJSON, a.Rank, a.Layer, a.Source, a.SourceCommit, a.TargetBuild})
		}
		n, err := tx.CopyFrom(ctx, pgx.Identifier{"pg_wann_desired"}, []string{"origin_key", "snapshot_id", "kind", "entity_id", "property", "value_json", "rank", "layer", "source", "source_commit", "target_build"}, pgx.CopyFromRows(drows))
		if err != nil {
			return false, err
		}
		if n != int64(len(assertions)) {
			return false, fmt.Errorf("copied desired = %d, want %d", n, len(assertions))
		}
	}
	// Stale snapshot cleanup (only if any stale exist; avoids needing Vault DML when none).
	var stale []int64
	srows, err := tx.Query(ctx, `SELECT snapshot_id FROM public.source_snapshots WHERE origin_key IN ('eglink-world','foreverfraddons-db') AND parser_version=$1 AND snapshot_id NOT IN ($2,$3) ORDER BY snapshot_id`, ParserVersion, sq, sp)
	if err != nil {
		return false, err
	}
	for srows.Next() {
		var id int64
		if err := srows.Scan(&id); err != nil {
			srows.Close()
			return false, err
		}
		stale = append(stale, id)
	}
	if err := srows.Err(); err != nil {
		srows.Close()
		return false, err
	}
	srows.Close()
	if len(stale) > 0 {
		if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_qualifiers WHERE assertion_id IN (SELECT assertion_id FROM public.statement_assertions WHERE snapshot_id=ANY($1))`, stale); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_references WHERE assertion_id IN (SELECT assertion_id FROM public.statement_assertions WHERE snapshot_id=ANY($1))`, stale); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.statement_assertions WHERE snapshot_id=ANY($1)`, stale); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.source_records WHERE snapshot_id=ANY($1)`, stale); err != nil {
			return false, err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM public.source_snapshots WHERE snapshot_id=ANY($1)`, stale); err != nil {
			return false, err
		}
	}
	scope := `(origin_key='eglink-world' AND snapshot_id=$1) OR (origin_key='foreverfraddons-db' AND snapshot_id=$2)`
	var existingCount, forward, reverse, refsCount int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE `+scope, sq, sp).Scan(&existingCount); err != nil {
		return false, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT origin_key, kind, entity_id, property, value_json, rank, layer, source, source_commit, target_build FROM pg_wann_desired EXCEPT SELECT origin_key, kind, entity_id, property, value_json, rank, layer, source, COALESCE(source_commit,''), target_build FROM public.statement_assertions WHERE `+scope+`) t`, sq, sp).Scan(&forward); err != nil {
		return false, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM (SELECT origin_key, kind, entity_id, property, value_json, rank, layer, source, COALESCE(source_commit,''), target_build FROM public.statement_assertions WHERE `+scope+` EXCEPT SELECT origin_key, kind, entity_id, property, value_json, rank, layer, source, source_commit, target_build FROM pg_wann_desired) t`, sq, sp).Scan(&reverse); err != nil {
		return false, err
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions sa JOIN public.assertion_references ar ON ar.assertion_id=sa.assertion_id WHERE `+scope, sq, sp).Scan(&refsCount); err != nil {
		// scope params reference unqualified columns; qualified query below fallback
		_ = refsCount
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
	var canDelQual bool
	if err := tx.QueryRow(ctx, `SELECT has_table_privilege('public.assertion_qualifiers','DELETE')`).Scan(&canDelQual); err != nil {
		return false, err
	}
	if canDelQual {
		if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_qualifiers WHERE assertion_id IN (`+sub+`)`, sq, sp); err != nil {
			return false, err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.assertion_references WHERE assertion_id IN (`+sub+`)`, sq, sp); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM public.statement_assertions WHERE `+scope, sq, sp); err != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO public.statement_assertions (kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, source_commit, target_build) SELECT kind, entity_id, property, value_json, rank, origin_key, snapshot_id, layer, source, NULLIF(source_commit,''), target_build FROM pg_wann_desired`)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != want {
		return false, fmt.Errorf("inserted assertions = %d, want %d", tag.RowsAffected(), want)
	}
	tag2, err := tx.Exec(ctx, `INSERT INTO public.assertion_references (assertion_id, ref_hash, ref_url, ref_note, source_commit, target_build) SELECT sa.assertion_id, md5(sa.value_json::text), NULL, sa.source, sa.source_commit, sa.target_build FROM public.statement_assertions sa WHERE (sa.origin_key='eglink-world' AND sa.snapshot_id=$1) OR (sa.origin_key='foreverfraddons-db' AND sa.snapshot_id=$2)`, sq, sp)
	if err != nil {
		return false, err
	}
	if tag2.RowsAffected() != want {
		return false, fmt.Errorf("inserted references = %d, want %d", tag2.RowsAffected(), want)
	}
	var cnt int64
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM public.statement_assertions WHERE `+scope, sq, sp).Scan(&cnt); err != nil {
		return false, err
	}
	if cnt != want {
		return false, fmt.Errorf("statement_assertions count = %d, want %d", cnt, want)
	}
	grows, err := tx.Query(ctx, `SELECT origin_key, kind, property, count(*) FROM public.statement_assertions WHERE `+scope+` GROUP BY origin_key, kind, property`, sq, sp)
	if err != nil {
		return false, err
	}
	got := map[string]int64{}
	for grows.Next() {
		var o, k, p string
		var c int64
		if err := grows.Scan(&o, &k, &p, &c); err != nil {
			grows.Close()
			return false, err
		}
		got[o+"|"+k+"|"+p] = c
	}
	if err := grows.Err(); err != nil {
		grows.Close()
		return false, err
	}
	grows.Close()
	wantCounts := CountsByKey(assertions)
	// wantCounts keys may be fewer than SQL if assertions empty; compare exactly when non-empty.
	if len(assertions) > 0 {
		if len(got) != len(wantCounts) {
			return false, fmt.Errorf("group counts keys = %d, want %d (%v vs %v)", len(got), len(wantCounts), got, wantCounts)
		}
		for k, w := range wantCounts {
			if got[k] != w {
				return false, fmt.Errorf("group count %q = %d, want %d", k, got[k], w)
			}
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return false, nil
}
