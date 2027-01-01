// pgforeverdbcore ingests pinned ForeverDB quest/obj/npc tables into the Vault
// and projects them into the Ledger. Dry-run (default) writes nothing.
// It never writes canonical statements.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/pgforeverdbcore"
)

func resolveDSN(flagVal string) string {
	if flagVal != "" {
		return flagVal
	}
	if v := os.Getenv("NOTTHOTT_DSN"); v != "" {
		return v
	}
	return os.Getenv("DATABASE_URL")
}

func fail(dsn string, err error) int {
	msg := err.Error()
	if dsn != "" {
		msg = strings.ReplaceAll(msg, dsn, "[REDACTED]")
	}
	fmt.Fprintln(os.Stderr, msg)
	return 1
}

func openPool(ctx context.Context, dsn string, timeout time.Duration, readOnly bool) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	if cfg.ConnConfig.RuntimeParams == nil {
		cfg.ConnConfig.RuntimeParams = map[string]string{}
	}
	if timeout <= 0 {
		return nil, fmt.Errorf("--statement-timeout must be positive")
	}
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = strconv.Itoa(int(timeout / time.Millisecond))
	if cfg.ConnConfig.RuntimeParams["statement_timeout"] == "0" {
		cfg.ConnConfig.RuntimeParams["statement_timeout"] = "1"
	}
	if readOnly {
		cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(cctx, cfg)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(cctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func printJSON(m map[string]any) int {
	b, _ := json.Marshal(m)
	fmt.Println(string(b))
	return 0
}

func projectionMaps(assertions []pgforeverdbcore.AssertionOut, skippedMissing map[string]int64) map[string]any {
	return map[string]any{
		"assertion_count":        len(assertions),
		"assertions_by_property": pgforeverdbcore.CountsByProperty(assertions),
		"counts_by_key":          pgforeverdbcore.CountsByKey(assertions),
		"skipped_missing_entity": skippedMissing,
		"assertion_digest":       pgforeverdbcore.AssertionDigest(assertions),
	}
}

func mergeMaps(base, extra map[string]any) map[string]any {
	for k, v := range extra {
		base[k] = v
	}
	return base
}

func runIngest(args []string) int {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	dsnFlag := fs.String("dsn", "", "PostgreSQL DSN (fallback NOTTHOTT_DSN, DATABASE_URL)")
	artifact := fs.String("artifact", pgforeverdbcore.DefaultArtifact, "pinned forever.json.gz path")
	apply := fs.Bool("apply", false, "write to the database (default: dry-run)")
	allowProd := fs.Bool("allow-prod-vault-ingest", false, "allow --apply on prod DB (requires --confirm-db)")
	confirmDB := fs.String("confirm-db", "", "must equal prod DB name on prod")
	stmtTimeout := fs.Duration("statement-timeout", 60*time.Second, "PostgreSQL statement_timeout")
	allowNonProd := fs.Bool("allow-non-prod", false, "accepted for runner compatibility (non-prod --apply already allowed)")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	_ = allowNonProd
	dsn := resolveDSN(*dsnFlag)
	if dsn == "" {
		return fail(dsn, fmt.Errorf("--dsn or NOTTHOTT_DSN/DATABASE_URL is required"))
	}
	recs, stats, sha, err := pgforeverdbcore.LoadVault(*artifact)
	if err != nil {
		return fail(dsn, err)
	}
	abs, err := filepath.Abs(*artifact)
	if err != nil {
		return fail(dsn, err)
	}
	ctx := context.Background()
	pool, err := openPool(ctx, dsn, *stmtTimeout, !*apply)
	if err != nil {
		return fail(dsn, fmt.Errorf("open pool: %v", err))
	}
	defer pool.Close()
	var dbname string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&dbname); err != nil {
		return fail(dsn, fmt.Errorf("current_database: %v", err))
	}
	if err := pgforeverdbcore.AllowIngestWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	if err := pgforeverdbcore.AssertVaultTablesExist(ctx, pool); err != nil {
		return fail(dsn, err)
	}
	var registryCount int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_registry WHERE origin_key=$1`, pgforeverdbcore.OriginKey).Scan(&registryCount); err != nil {
		return fail(dsn, err)
	}
	vaultRows, err := vaultRowsOf(recs)
	if err != nil {
		return fail(dsn, err)
	}
	entitySet, err := pgforeverdbcore.LoadEntitySet(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	assertions, skippedMissing := pgforeverdbcore.BuildAssertions(vaultRows, entitySet)
	vaultCounts := map[string]int{}
	for _, r := range recs {
		vaultCounts[r.RecordKind]++
	}
	base := map[string]any{
		"command":                "ingest",
		"apply":                  *apply,
		"artifact_sha256":        sha,
		"origin_key":             pgforeverdbcore.OriginKey,
		"origin_family":          pgforeverdbcore.OriginFamily,
		"layer":                  pgforeverdbcore.Layer,
		"registry_count":         registryCount,
		"vault_counts":           vaultCounts,
		"total_records":          len(recs),
		"skipped_invalid_value":  stats.InvalidValues,
		"skipped_malformed_rows": stats.SkippedMalformedRows,
		"vault_digest":           pgforeverdbcore.VaultDigest(recs),
	}
	if !*apply {
		return printJSON(mergeMaps(base, projectionMaps(assertions, skippedMissing)))
	}
	evidence, err := pgforeverdbcore.PrepareLicenseEvidence(*artifact)
	if err != nil {
		return fail(dsn, err)
	}
	sid, skipped, err := pgforeverdbcore.IngestOrigin(ctx, pool, pgforeverdbcore.OriginIngest{
		AbsPath: abs, FileSHA: sha, SourceCommit: pgforeverdbcore.SourceCommit,
		TargetBuild: pgforeverdbcore.ClientBuild, Records: recs,
	}, evidence)
	if err != nil {
		return fail(dsn, err)
	}
	base["snapshot_id"] = sid
	base["skipped_identical"] = skipped
	return printJSON(mergeMaps(base, projectionMaps(assertions, skippedMissing)))
}

func vaultRowsOf(recs []pgforeverdbcore.EncodedRecord) ([]pgforeverdbcore.VaultRow, error) {
	// Reuse the pure Vault decoder via JSON payloads.
	out := make([]pgforeverdbcore.VaultRow, 0, len(recs))
	for _, r := range recs {
		dec := json.NewDecoder(strings.NewReader(r.Payload))
		dec.UseNumber()
		m := map[string]any{}
		if err := dec.Decode(&m); err != nil {
			return nil, err
		}
		out = append(out, pgforeverdbcore.VaultRow{OriginKey: pgforeverdbcore.OriginKey, RecordKind: r.RecordKind, RecordKey: r.RecordKey, Payload: m})
	}
	return out, nil
}

func runRun(args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	dsnFlag := fs.String("dsn", "", "PostgreSQL DSN (fallback NOTTHOTT_DSN, DATABASE_URL)")
	apply := fs.Bool("apply", false, "write to the database (default: dry-run)")
	allowProd := fs.Bool("allow-prod-ledger-run", false, "allow --apply on prod DB (requires --confirm-db)")
	confirmDB := fs.String("confirm-db", "", "must equal prod DB name on prod")
	codeSHA := fs.String("code-sha", os.Getenv("NOTTHOTT_CODE_SHA"), "accepted code SHA (informational)")
	stmtTimeout := fs.Duration("statement-timeout", 60*time.Second, "PostgreSQL statement_timeout")
	allowNonProd := fs.Bool("allow-non-prod", false, "accepted for runner compatibility")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	_ = codeSHA
	_ = allowNonProd
	dsn := resolveDSN(*dsnFlag)
	if dsn == "" {
		return fail(dsn, fmt.Errorf("--dsn or NOTTHOTT_DSN/DATABASE_URL is required"))
	}
	ctx := context.Background()
	pool, err := openPool(ctx, dsn, *stmtTimeout, !*apply)
	if err != nil {
		return fail(dsn, fmt.Errorf("open pool: %v", err))
	}
	defer pool.Close()
	var dbname string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&dbname); err != nil {
		return fail(dsn, fmt.Errorf("current_database: %v", err))
	}
	if err := pgforeverdbcore.AllowRunWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	if err := pgforeverdbcore.AssertVaultTablesExist(ctx, pool); err != nil {
		return fail(dsn, err)
	}
	sid, err := pgforeverdbcore.LatestSnapshot(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	rows, err := pgforeverdbcore.LoadVaultRows(ctx, pool, sid)
	if err != nil {
		return fail(dsn, err)
	}
	entitySet, err := pgforeverdbcore.LoadEntitySet(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	assertions, skippedMissing := pgforeverdbcore.BuildAssertions(rows, entitySet)
	base := map[string]any{
		"command":       "run",
		"apply":         *apply,
		"snapshot_id":   sid,
		"total_records": len(rows),
	}
	if !*apply {
		return printJSON(mergeMaps(base, projectionMaps(assertions, skippedMissing)))
	}
	skipped, err := pgforeverdbcore.ApplyRun(ctx, pool, sid, assertions)
	if err != nil {
		return fail(dsn, err)
	}
	base["skipped_identical"] = skipped
	return printJSON(mergeMaps(base, projectionMaps(assertions, skippedMissing)))
}

func runMain(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: pgforeverdbcore <ingest|run> [flags]")
		return 2
	}
	switch args[0] {
	case "ingest":
		return runIngest(args[1:])
	case "run":
		return runRun(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n", args[0])
		return 2
	}
}

func main() {
	os.Exit(runMain(os.Args[1:]))
}
