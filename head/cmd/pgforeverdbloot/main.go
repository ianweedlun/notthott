// pgforeverdbloot ingests pinned ForeverDB drop/odrop/idrop/qrw/qg/qe tables into
// the Vault and projects NPC drop_rate and quest reward/money/xp/giver edges into
// the Ledger. Dry-run (default) writes nothing. It never writes canonical statements.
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

	"github.com/ianweedlun/notthott/head/internal/pgforeverdbloot"
)

const whatItDropsSampleItems = 1000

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

func mergeMaps(base, extra map[string]any) map[string]any {
	for k, v := range extra {
		base[k] = v
	}
	return base
}

func projectionMaps(ctx context.Context, pool *pgxpool.Pool, assertions []pgforeverdbloot.AssertionOut, skippedMissing map[string]int64) (map[string]any, error) {
	canonRaw, err := pgforeverdbloot.LoadCanonicalItemRewards(ctx, pool)
	if err != nil {
		return nil, fmt.Errorf("load canonical item_rewards: %w", err)
	}
	canonIdx := pgforeverdbloot.CanonicalRewardIndex(canonRaw)
	overlap := pgforeverdbloot.ComputeOverlap(assertions, canonIdx)

	sampleIDs := pgforeverdbloot.SampleItemIDs(assertions, whatItDropsSampleItems)
	widRows, err := pgforeverdbloot.LoadWhatItDropsDropRates(ctx, pool, sampleIDs)
	if err != nil {
		return nil, fmt.Errorf("sample WhatItDrops drop_rate: %w", err)
	}
	widCmp := pgforeverdbloot.CompareWhatItDrops(assertions, widRows, sampleIDs)

	return map[string]any{
		"assertion_count":              len(assertions),
		"assertions_by_property":       pgforeverdbloot.CountsByProperty(assertions),
		"counts_by_key":                pgforeverdbloot.CountsByKey(assertions),
		"skipped_missing_entity":       skippedMissing,
		"assertion_digest":             pgforeverdbloot.AssertionDigest(assertions),
		"overlap_with_canonical":       overlap,
		"thunderfury_7787_included":    overlap.Thunderfury7787Included,
		"whatitdrops_drop_rate_sample": widCmp,
	}, nil
}

func vaultRowsOf(recs []pgforeverdbloot.EncodedRecord) ([]pgforeverdbloot.VaultRow, error) {
	out := make([]pgforeverdbloot.VaultRow, 0, len(recs))
	for _, r := range recs {
		dec := json.NewDecoder(strings.NewReader(r.Payload))
		dec.UseNumber()
		m := map[string]any{}
		if err := dec.Decode(&m); err != nil {
			return nil, err
		}
		out = append(out, pgforeverdbloot.VaultRow{OriginKey: pgforeverdbloot.OriginKey, RecordKind: r.RecordKind, RecordKey: r.RecordKey, Payload: m})
	}
	return out, nil
}

func runIngest(args []string) int {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	dsnFlag := fs.String("dsn", "", "PostgreSQL DSN (fallback NOTTHOTT_DSN, DATABASE_URL)")
	artifact := fs.String("artifact", pgforeverdbloot.DefaultArtifact, "pinned forever.json.gz path")
	shaPin := fs.String("sha256", pgforeverdbloot.PinnedSHA256, "expected artifact sha256 pin")
	apply := fs.Bool("apply", false, "write to the database (default: dry-run)")
	allowProd := fs.Bool("allow-prod-vault-ingest", false, "allow --apply on prod DB (requires --confirm-db)")
	confirmDB := fs.String("confirm-db", "", "must equal prod DB name on prod")
	stmtTimeout := fs.Duration("statement-timeout", 120*time.Second, "PostgreSQL statement_timeout")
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
	enforcePinnedCounts := *shaPin == pgforeverdbloot.PinnedSHA256
	recs, stats, sha, err := pgforeverdbloot.LoadVaultWithPin(*artifact, *shaPin, enforcePinnedCounts)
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
	if err := pgforeverdbloot.AllowIngestWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	if err := pgforeverdbloot.AssertVaultTablesExist(ctx, pool); err != nil {
		return fail(dsn, err)
	}
	var registryCount int64
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.source_registry WHERE origin_key=$1`, pgforeverdbloot.OriginKey).Scan(&registryCount); err != nil {
		return fail(dsn, err)
	}
	vaultRows, err := vaultRowsOf(recs)
	if err != nil {
		return fail(dsn, err)
	}
	entitySet, err := pgforeverdbloot.LoadEntitySet(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	assertions, skippedMissing := pgforeverdbloot.BuildAssertions(vaultRows, entitySet)
	proj, err := projectionMaps(ctx, pool, assertions, skippedMissing)
	if err != nil {
		return fail(dsn, err)
	}
	base := map[string]any{
		"command":                  "ingest",
		"apply":                    *apply,
		"artifact_sha256":          sha,
		"origin_key":               pgforeverdbloot.OriginKey,
		"origin_family":            pgforeverdbloot.OriginFamily,
		"layer":                    pgforeverdbloot.Layer,
		"registry_count":           registryCount,
		"vault_counts":             pgforeverdbloot.VaultCountsFromRecords(recs),
		"total_records":            len(recs),
		"skipped_invalid_value":    stats.InvalidValues,
		"skipped_malformed_rows":   stats.SkippedMalformedRows,
		"non_positive_chance":      stats.NonPositiveChance,
		"non_creature_prefix_refs": stats.NonCreaturePrefixRefs,
		"vault_digest":             pgforeverdbloot.VaultDigest(recs),
		"skipped_identical":        false,
	}
	if !*apply {
		return printJSON(mergeMaps(base, proj))
	}
	evidence, err := pgforeverdbloot.PrepareLicenseEvidence(*artifact, *shaPin, enforcePinnedCounts)
	if err != nil {
		return fail(dsn, err)
	}
	sid, skipped, err := pgforeverdbloot.IngestOrigin(ctx, pool, pgforeverdbloot.OriginIngest{
		AbsPath: abs, FileSHA: sha, SourceCommit: pgforeverdbloot.SourceCommit,
		TargetBuild: pgforeverdbloot.ClientBuild, Records: recs,
	}, evidence)
	if err != nil {
		return fail(dsn, err)
	}
	base["snapshot_id"] = sid
	base["skipped_identical"] = skipped
	return printJSON(mergeMaps(base, proj))
}

func runRun(args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	dsnFlag := fs.String("dsn", "", "PostgreSQL DSN (fallback NOTTHOTT_DSN, DATABASE_URL)")
	apply := fs.Bool("apply", false, "write to the database (default: dry-run)")
	allowProd := fs.Bool("allow-prod-ledger-run", false, "allow --apply on prod DB (requires --confirm-db)")
	confirmDB := fs.String("confirm-db", "", "must equal prod DB name on prod")
	codeSHA := fs.String("code-sha", os.Getenv("NOTTHOTT_CODE_SHA"), "accepted code SHA (informational)")
	stmtTimeout := fs.Duration("statement-timeout", 120*time.Second, "PostgreSQL statement_timeout")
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
	if err := pgforeverdbloot.AllowRunWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	if err := pgforeverdbloot.AssertVaultTablesExist(ctx, pool); err != nil {
		return fail(dsn, err)
	}
	sid, err := pgforeverdbloot.LatestSnapshot(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	rows, err := pgforeverdbloot.LoadVaultRows(ctx, pool, sid)
	if err != nil {
		return fail(dsn, err)
	}
	entitySet, err := pgforeverdbloot.LoadEntitySet(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	assertions, skippedMissing := pgforeverdbloot.BuildAssertions(rows, entitySet)
	proj, err := projectionMaps(ctx, pool, assertions, skippedMissing)
	if err != nil {
		return fail(dsn, err)
	}
	base := map[string]any{
		"command":           "run",
		"apply":             *apply,
		"snapshot_id":       sid,
		"total_records":     len(rows),
		"vault_counts":      pgforeverdbloot.VaultCountsFromRows(rows),
		"origin_key":        pgforeverdbloot.OriginKey,
		"origin_family":     pgforeverdbloot.OriginFamily,
		"layer":             pgforeverdbloot.Layer,
		"skipped_identical": false,
	}
	if !*apply {
		return printJSON(mergeMaps(base, proj))
	}
	skipped, err := pgforeverdbloot.ApplyRun(ctx, pool, sid, assertions)
	if err != nil {
		return fail(dsn, err)
	}
	base["skipped_identical"] = skipped
	return printJSON(mergeMaps(base, proj))
}

func runMain(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: pgforeverdbloot <ingest|run> [flags]")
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
