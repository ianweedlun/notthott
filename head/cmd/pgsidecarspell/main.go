package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/ianweedlun/notthott/head/internal/pgsidecarspell"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		dsn = os.Getenv("NOTTHOTT_DSN")
	}
	if dsn == "" {
		return nil, fmt.Errorf("--dsn is required (or NOTTHOTT_DSN)")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	return pool, nil
}

func dumpJSON(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}

func runIngest(args []string) error {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	dsn := fs.String("dsn", "", "PostgreSQL DSN (or NOTTHOTT_DSN)")
	clientPath := fs.String("client-sqlite", pgsidecarspell.DefaultClientSQLite, "Pinned client export (read-only)")
	apply := fs.Bool("apply", false, "Write Vault rows to PostgreSQL (without --apply, only reads and reports)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx := context.Background()
	opts2 := pgsidecarspell.IngestOptions{ClientPath: *clientPath, Apply: *apply}
	if !*apply {
		result, err := pgsidecarspell.Ingest(ctx, nil, opts2)
		if err != nil {
			return err
		}
		return dumpJSON(map[string]any{"applied": false, "origin": result})
	}
	pool, err := openPool(ctx, *dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	result, err := pgsidecarspell.Ingest(ctx, pool, opts2)
	if err != nil {
		return err
	}
	return dumpJSON(map[string]any{"applied": true, "origin": result})
}

func runRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	dsn := fs.String("dsn", "", "PostgreSQL DSN (or NOTTHOTT_DSN)")
	apply := fs.Bool("apply", false, "Write sidecar rows to PostgreSQL (without --apply, only reports digests)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx := context.Background()
	pool, err := openPool(ctx, *dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	results, err := pgsidecarspell.Run(ctx, pool, pgsidecarspell.RunOptions{Apply: *apply})
	if err != nil {
		return err
	}
	return dumpJSON(map[string]any{"applied": *apply, "tables": results})
}

func runPeriod(args []string) error {
	fs := flag.NewFlagSet("period", flag.ContinueOnError)
	dsn := fs.String("dsn", "", "PostgreSQL DSN (or NOTTHOTT_DSN)")
	clientPath := fs.String("client-sqlite", pgsidecarspell.DefaultClientSQLite, "Pinned client export (read-only)")
	apply := fs.Bool("apply", false, "Add effect_aura_period_ms column if missing and write periods (without --apply, read-only match report only)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx := context.Background()
	pool, err := openPool(ctx, *dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	result, err := pgsidecarspell.PopulateEffectAuraPeriod(ctx, pool, pgsidecarspell.PeriodOptions{ClientPath: *clientPath, Apply: *apply})
	if err != nil {
		return err
	}
	return dumpJSON(result)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: pgsidecarspell <ingest|run|period> [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "ingest":
		err = runIngest(os.Args[2:])
	case "run":
		err = runRun(os.Args[2:])
	case "period":
		err = runPeriod(os.Args[2:])
	case "-h", "--help", "-help", "help":
		fmt.Println("usage: pgsidecarspell <ingest|run|period> [flags]")
		fmt.Println("  ingest --dsn <dsn> [--client-sqlite <path>] [--apply]")
		fmt.Println("  run --dsn <dsn> [--apply]")
		fmt.Println("  period --dsn <dsn> [--client-sqlite <path>] [--apply]")
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q (want ingest, run, or period)\n", os.Args[1])
		os.Exit(2)
	}
	if err != nil {
		if err == flag.ErrHelp {
			return
		}
		fmt.Fprintln(os.Stderr, "pgsidecarspell:", err)
		os.Exit(1)
	}
}
