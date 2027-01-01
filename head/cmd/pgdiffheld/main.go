package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/ianweedlun/notthott/head/internal/pgdiffheld"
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
	diffPath := fs.String("diff-sqlite", pgdiffheld.DefaultDiffSQLite, "Pinned diff artifact (read-only)")
	heldPath := fs.String("held-sqlite", pgdiffheld.DefaultHeldSQLite, "Pinned held oracle artifact (read-only)")
	apply := fs.Bool("apply", false, "Write Vault rows to PostgreSQL (without --apply, only reads and reports)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ctx := context.Background()
	opts := pgdiffheld.IngestOptions{DiffPath: *diffPath, HeldPath: *heldPath, Apply: *apply}
	if !*apply {
		results, err := pgdiffheld.Ingest(ctx, nil, opts)
		if err != nil {
			return err
		}
		return dumpJSON(map[string]any{"applied": false, "origins": results})
	}
	pool, err := openPool(ctx, *dsn)
	if err != nil {
		return err
	}
	defer pool.Close()
	results, err := pgdiffheld.Ingest(ctx, pool, opts)
	if err != nil {
		return err
	}
	return dumpJSON(map[string]any{"applied": true, "origins": results})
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
	results, err := pgdiffheld.Run(ctx, pool, pgdiffheld.RunOptions{Apply: *apply})
	if err != nil {
		return err
	}
	return dumpJSON(map[string]any{"applied": *apply, "tables": results})
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: pgdiffheld <ingest|run> [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "ingest":
		err = runIngest(os.Args[2:])
	case "run":
		err = runRun(os.Args[2:])
	case "-h", "--help", "-help", "help":
		fmt.Println("usage: pgdiffheld <ingest|run> [flags]")
		fmt.Println("  ingest --dsn <dsn> [--diff-sqlite <path>] [--held-sqlite <path>] [--apply]")
		fmt.Println("  run --dsn <dsn> [--apply]")
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q (want ingest or run)\n", os.Args[1])
		os.Exit(2)
	}
	if err != nil {
		if err == flag.ErrHelp {
			return
		}
		fmt.Fprintln(os.Stderr, "pgdiffheld:", err)
		os.Exit(1)
	}
}
