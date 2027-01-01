// Command pgclientspellbase ingests the pinned client spell SQLite into
// the Vault (ingest) and derives Ledger assertions from Vault rows (run).
// Dry-run is the default for both subcommands and writes nothing.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/pgclientspellbase"
)

func defaultDSN() string {
	if v := os.Getenv("NOTTHOTT_DSN"); v != "" {
		return v
	}
	return os.Getenv("DATABASE_URL")
}

func redact(dsn string, err error) string {
	msg := err.Error()
	if dsn != "" {
		msg = strings.ReplaceAll(msg, dsn, "[REDACTED]")
	}
	return msg
}

type ingestFlags struct {
	dsn       string
	sqlite    string
	apply     bool
	allowProd bool
	confirmDB string
}

type runFlags struct {
	dsn       string
	apply     bool
	allowProd bool
	confirmDB string
	codeSHA   string
}

func newIngestFlagSet(f *ingestFlags) *flag.FlagSet {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&f.dsn, "dsn", defaultDSN(), "PostgreSQL DSN (default: NOTTHOTT_DSN then DATABASE_URL)")
	fs.StringVar(&f.sqlite, "sqlite", pgclientspellbase.DefaultSQLitePath, "pinned client sqlite path")
	fs.BoolVar(&f.apply, "apply", false, "write to the database (default: dry-run)")
	fs.BoolVar(&f.allowProd, "allow-prod-vault-ingest", false, "allow --apply writes to the prod database (requires --confirm-db too)")
	fs.StringVar(&f.confirmDB, "confirm-db", "", "must equal the prod database name")
	return fs
}

func newRunFlagSet(f *runFlags) *flag.FlagSet {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&f.dsn, "dsn", defaultDSN(), "PostgreSQL DSN (default: NOTTHOTT_DSN then DATABASE_URL)")
	fs.BoolVar(&f.apply, "apply", false, "write to the database (default: dry-run)")
	fs.BoolVar(&f.allowProd, "allow-prod-ledger-run", false, "allow --apply writes to the prod database (requires --confirm-db too)")
	fs.StringVar(&f.confirmDB, "confirm-db", "", "must equal the prod database name")
	fs.StringVar(&f.codeSHA, "code-sha", os.Getenv("NOTTHOTT_CODE_SHA"), "code SHA (accepted, recorded nowhere on Ledger)")
	return fs
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: pgclientspellbase <ingest|run> [flags]")
}

func openPool(ds string) (*pgxpool.Pool, error) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, ds)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

func runIngest(args []string) int {
	var f ingestFlags
	fs := newIngestFlagSet(&f)
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "ingest flags: %v\n", err)
		return 2
	}
	if f.dsn == "" {
		fmt.Fprintln(os.Stderr, "--dsn or NOTTHOTT_DSN or DATABASE_URL is required")
		return 1
	}
	records, counts, fileSHA, err := pgclientspellbase.ReadSQLite(f.sqlite)
	if err != nil {
		fmt.Fprintln(os.Stderr, redact(f.dsn, err))
		return 1
	}
	pool, err := openPool(f.dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, redact(f.dsn, fmt.Errorf("open pool: %v", err)))
		return 1
	}
	defer pool.Close()
	ctx := context.Background()
	var dbname string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&dbname); err != nil {
		fmt.Fprintln(os.Stderr, redact(f.dsn, err))
		return 1
	}
	if err := pgclientspellbase.AllowIngestWrite(dbname, f.apply, f.allowProd, f.confirmDB); err != nil {
		fmt.Fprintln(os.Stderr, redact(f.dsn, err))
		return 1
	}
	// Existence checks (SELECT only; never DDL on dry-run).
	for _, tbl := range []string{"public.source_registry", "public.source_snapshots", "public.source_records"} {
		var exists bool
		if err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, tbl).Scan(&exists); err != nil {
			fmt.Fprintln(os.Stderr, redact(f.dsn, err))
			return 1
		}
		if !exists {
			fmt.Fprintf(os.Stderr, "required table %s missing: run migrations first\n", tbl)
			return 1
		}
	}
	if !f.apply {
		res, err := pgclientspellbase.IngestDryRun(ctx, pool, counts, fileSHA)
		if err != nil {
			fmt.Fprintln(os.Stderr, redact(f.dsn, err))
			return 1
		}
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(b))
		return 0
	}
	absPath, err := filepath.Abs(f.sqlite)
	if err != nil {
		fmt.Fprintln(os.Stderr, redact(f.dsn, err))
		return 1
	}
	res, err := pgclientspellbase.IngestApply(ctx, pool, records, absPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, redact(f.dsn, err))
		return 1
	}
	b, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(b))
	return 0
}

func runRun(args []string) int {
	var f runFlags
	fs := newRunFlagSet(&f)
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "run flags: %v\n", err)
		return 2
	}
	if len(f.codeSHA) > 64 {
		fmt.Fprintln(os.Stderr, "--code-sha must be at most 64 characters")
		return 1
	}
	if f.dsn == "" {
		fmt.Fprintln(os.Stderr, "--dsn or NOTTHOTT_DSN or DATABASE_URL is required")
		return 1
	}
	pool, err := openPool(f.dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, redact(f.dsn, fmt.Errorf("open pool: %v", err)))
		return 1
	}
	defer pool.Close()
	ctx := context.Background()
	var dbname string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&dbname); err != nil {
		fmt.Fprintln(os.Stderr, redact(f.dsn, err))
		return 1
	}
	if err := pgclientspellbase.AllowRunWrite(dbname, f.apply, f.allowProd, f.confirmDB); err != nil {
		fmt.Fprintln(os.Stderr, redact(f.dsn, err))
		return 1
	}
	if !f.apply {
		res, err := pgclientspellbase.RunDryRun(ctx, pool)
		if err != nil {
			fmt.Fprintln(os.Stderr, redact(f.dsn, err))
			return 1
		}
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(b))
		return 0
	}
	res, err := pgclientspellbase.RunApply(ctx, pool)
	if err != nil {
		fmt.Fprintln(os.Stderr, redact(f.dsn, err))
		return 1
	}
	b, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(b))
	return 0
}

func run(args []string) int {
	if len(args) == 0 {
		usage(os.Stderr)
		return 2
	}
	switch args[0] {
	case "ingest":
		return runIngest(args[1:])
	case "run":
		return runRun(args[1:])
	case "help", "-h", "--help":
		usage(os.Stderr)
		return 0
	default:
		usage(os.Stderr)
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n", args[0])
		return 2
	}
}

func main() {
	os.Exit(run(os.Args[1:]))
}
