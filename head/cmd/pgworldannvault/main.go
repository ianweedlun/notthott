// pgworldannvault ingests EGLink and ForeverFrAddons SQLite rows into
// the Vault and projects them into the Ledger. Dry-run (default) writes
// nothing. It never writes canonical rows.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/pgworldannvault"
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

func openPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	pool, err := pgxpool.New(cctx, dsn)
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

func runIngest(args []string) int {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	dsnFlag := fs.String("dsn", "", "PostgreSQL DSN (fallback NOTTHOTT_DSN, DATABASE_URL)")
	eglinkSQLite := fs.String("eglink-sqlite", pgworldannvault.DefaultEGLinkSQLite, "pinned EGLink SQLite path")
	ffSQLite := fs.String("ff-sqlite", pgworldannvault.DefaultFFSQLite, "pinned ForeverFrAddons SQLite path")
	ffSourceDir := fs.String("ff-source-dir", pgworldannvault.DefaultFFSourceDir, "ForeverFrAddons source dir")
	apply := fs.Bool("apply", false, "write to the database (default: dry-run)")
	allowProd := fs.Bool("allow-prod-vault-ingest", false, "allow --apply on prod DB (requires --confirm-db)")
	confirmDB := fs.String("confirm-db", "", "must equal prod DB name on prod")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	dsn := resolveDSN(*dsnFlag)
	if dsn == "" {
		return fail(dsn, fmt.Errorf("--dsn or NOTTHOTT_DSN/DATABASE_URL is required"))
	}
	qSHA, pSHA, err := pgworldannvault.VerifyIngestPins(*eglinkSQLite, *ffSQLite, *ffSourceDir)
	if err != nil {
		return fail(dsn, err)
	}
	qRecs, _, err := pgworldannvault.LoadEGLinkVault(*eglinkSQLite)
	if err != nil {
		return fail(dsn, err)
	}
	pRecs, _, err := pgworldannvault.LoadFFVault(*ffSQLite)
	if err != nil {
		return fail(dsn, err)
	}
	all := append(append([]pgworldannvault.EncodedRecord{}, qRecs...), pRecs...)
	vaultDigest := pgworldannvault.VaultDigest(all)
	ctx := context.Background()
	pool, err := openPool(ctx, dsn)
	if err != nil {
		return fail(dsn, fmt.Errorf("open pool: %v", err))
	}
	defer pool.Close()
	var dbname string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&dbname); err != nil {
		return fail(dsn, fmt.Errorf("current_database: %v", err))
	}
	if err := pgworldannvault.AllowIngestWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	if err := pgworldannvault.AssertVaultTablesExist(ctx, pool); err != nil {
		return fail(dsn, err)
	}
	if !*apply {
		return printJSON(map[string]any{
			"command":            "ingest",
			"apply":              false,
			"eglink_file_sha256": qSHA,
			"ff_file_sha256":     pSHA,
			"vault_counts":       map[string]any{"eglink-world": len(qRecs), "foreverfraddons-db": len(pRecs)},
			"total_records":      len(all),
			"vault_digest":       vaultDigest,
		})
	}
	evidence, err := pgworldannvault.PrepareLicenseEvidence(*eglinkSQLite, *ffSQLite, *ffSourceDir)
	if err != nil {
		return fail(dsn, err)
	}
	qAbs, err := filepath.Abs(*eglinkSQLite)
	if err != nil {
		return fail(dsn, err)
	}
	pAbs, err := filepath.Abs(*ffSQLite)
	if err != nil {
		return fail(dsn, err)
	}
	origins := []pgworldannvault.OriginIngest{
		{OriginKey: pgworldannvault.EGLinkOriginKey, AbsPath: qAbs, FileSHA: qSHA, SourceCommit: pgworldannvault.EGLinkCommit, TargetBuild: pgworldannvault.EGLinkBuild, Records: qRecs},
		{OriginKey: pgworldannvault.FFOriginKey, AbsPath: pAbs, FileSHA: pSHA, SourceCommit: pgworldannvault.FFCommit, TargetBuild: pgworldannvault.FFBuild, Records: pRecs},
	}
	sq, sp, qSkip, pSkip, err := pgworldannvault.IngestBoth(ctx, pool, origins, evidence)
	if err != nil {
		return fail(dsn, err)
	}
	return printJSON(map[string]any{
		"command":                  "ingest",
		"apply":                    true,
		"eglink_snapshot_id":       sq,
		"ff_snapshot_id":           sp,
		"eglink_records":           len(qRecs),
		"ff_records":               len(pRecs),
		"total_records":            len(all),
		"eglink_skipped_identical": qSkip,
		"ff_skipped_identical":     pSkip,
		"skipped_identical":        qSkip && pSkip,
		"vault_digest":             vaultDigest,
	})
}

func runRun(args []string) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	dsnFlag := fs.String("dsn", "", "PostgreSQL DSN (fallback NOTTHOTT_DSN, DATABASE_URL)")
	apply := fs.Bool("apply", false, "write to the database (default: dry-run)")
	allowProd := fs.Bool("allow-prod-ledger-run", false, "allow --apply on prod DB (requires --confirm-db)")
	confirmDB := fs.String("confirm-db", "", "must equal prod DB name on prod")
	codeSHA := fs.String("code-sha", os.Getenv("NOTTHOTT_CODE_SHA"), "accepted code SHA (informational)")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	_ = codeSHA
	dsn := resolveDSN(*dsnFlag)
	if dsn == "" {
		return fail(dsn, fmt.Errorf("--dsn or NOTTHOTT_DSN/DATABASE_URL is required"))
	}
	ctx := context.Background()
	pool, err := openPool(ctx, dsn)
	if err != nil {
		return fail(dsn, fmt.Errorf("open pool: %v", err))
	}
	defer pool.Close()
	var dbname string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&dbname); err != nil {
		return fail(dsn, fmt.Errorf("current_database: %v", err))
	}
	if err := pgworldannvault.AllowRunWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	sq, sp, err := pgworldannvault.LatestSnapshots(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	rows, err := pgworldannvault.LoadVaultRowsBoth(ctx, pool, sq, sp)
	if err != nil {
		return fail(dsn, err)
	}
	vq, vp := 0, 0
	for _, r := range rows {
		if r.OriginKey == "eglink-world" {
			vq++
		} else if r.OriginKey == "foreverfraddons-db" {
			vp++
		}
	}
	entitySet, err := pgworldannvault.LoadEntitySet(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	assertions, err := pgworldannvault.BuildAssertions(rows, entitySet)
	if err != nil {
		return fail(dsn, err)
	}
	if !*apply {
		if err := pgworldannvault.ValidateFullRun(vq, vp, assertions); err != nil {
			return fail(dsn, err)
		}
	}
	digest := pgworldannvault.AssertionDigest(assertions)
	countsByOrigin := pgworldannvault.CountsByOrigin(assertions)
	if !*apply {
		return printJSON(map[string]any{
			"command":            "run",
			"apply":              false,
			"eglink_snapshot_id": sq,
			"ff_snapshot_id":     sp,
			"assertion_count":    len(assertions),
			"counts_by_origin":   countsByOrigin,
			"assertion_digest":   digest,
		})
	}
	skipped, err := pgworldannvault.ApplyRunBoth(ctx, pool, sq, sp, assertions)
	if err != nil {
		return fail(dsn, err)
	}
	return printJSON(map[string]any{
		"command":            "run",
		"apply":              true,
		"eglink_snapshot_id": sq,
		"ff_snapshot_id":     sp,
		"assertion_count":    len(assertions),
		"counts_by_origin":   countsByOrigin,
		"assertion_digest":   digest,
		"skipped_identical":  skipped,
	})
}

func runMain(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: pgworldannvault <ingest|run> [flags]")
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
