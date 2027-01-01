// pgclientitembase ingests Item/ItemSparse DB2 rows into the Vault and
// projects them into the Ledger. Dry-run (default) writes nothing. It never
// writes canonical statements/qualifiers/entities.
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

	"github.com/ianweedlun/notthott/head/internal/pgclientitembase"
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
	sqlitePath := fs.String("sqlite", pgclientitembase.DefaultSQLitePath, "pinned SQLite path")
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
	// SHA verification BEFORE any DB write (and before opening PG).
	if err := pgclientitembase.VerifyPinnedSHA256(*sqlitePath); err != nil {
		return fail(dsn, err)
	}
	records, counts, vaultDigest, err := pgclientitembase.LoadSQLiteVault(*sqlitePath)
	if err != nil {
		return fail(dsn, err)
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
	if err := pgclientitembase.AllowIngestWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	if err := pgclientitembase.AssertVaultTablesExist(ctx, pool); err != nil {
		return fail(dsn, err)
	}
	if !*apply {
		return printJSON(map[string]any{
			"command":       "ingest",
			"apply":         false,
			"file_sha256":   pgclientitembase.PinnedSQLiteSHA256,
			"vault_counts":  counts,
			"total_records": len(records),
			"vault_digest":  vaultDigest,
		})
	}
	absPath, err := filepath.Abs(*sqlitePath)
	if err != nil {
		return fail(dsn, err)
	}
	sid, skipped, err := pgclientitembase.IngestVault(ctx, pool, absPath, pgclientitembase.PinnedSQLiteSHA256, records)
	if err != nil {
		return fail(dsn, err)
	}
	return printJSON(map[string]any{
		"command":           "ingest",
		"apply":             true,
		"snapshot_id":       sid,
		"total_records":     len(records),
		"skipped_identical": skipped,
		"vault_digest":      vaultDigest,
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
	if err := pgclientitembase.AllowRunWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	sid, err := pgclientitembase.LatestSnapshotID(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	rows, err := pgclientitembase.LoadVaultRows(ctx, pool, sid)
	if err != nil {
		return fail(dsn, err)
	}
	entitySet, err := pgclientitembase.LoadEntitySet(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	assertions, err := pgclientitembase.BuildAssertions(rows, entitySet)
	if err != nil {
		return fail(dsn, err)
	}
	// Dry-run planning validates the full pinned recipe exactly. --apply is a
	// reconcile of Ledger to the Vault+entities actually present (so a
	// perturbed Vault or a deleted entity is reflected, not refused);
	// ApplyRun still asserts RowsAffected == len(desired) inside its tx.
	if !*apply {
		if err := pgclientitembase.ValidateFullRun(len(rows), assertions); err != nil {
			return fail(dsn, err)
		}
	}
	digest := pgclientitembase.AssertionDigest(assertions)
	counts := pgclientitembase.CountsByKey(assertions)
	if !*apply {
		return printJSON(map[string]any{
			"command":          "run",
			"apply":            false,
			"snapshot_id":      sid,
			"assertion_count":  len(assertions),
			"assertion_digest": digest,
			"counts_by_key":    counts,
		})
	}
	skipped, err := pgclientitembase.ApplyRun(ctx, pool, sid, assertions)
	if err != nil {
		return fail(dsn, err)
	}
	return printJSON(map[string]any{
		"command":           "run",
		"apply":             true,
		"snapshot_id":       sid,
		"assertion_count":   len(assertions),
		"assertion_digest":  digest,
		"counts_by_key":     counts,
		"skipped_identical": skipped,
	})
}

func runMain(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: pgclientitembase <ingest|run> [flags]")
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
