package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/pgsidecarbuilddiff"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: pgbuilddiff <ingest|run> [flags]")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "ingest":
		err = runIngest(os.Args[2:])
	case "run":
		err = runRun(os.Args[2:])
	case "-h", "--help", "-help":
		fmt.Fprintln(os.Stderr, "usage: pgbuilddiff <ingest|run> [flags]")
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n", os.Args[1])
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func dsnValue(flagVal string) string {
	if strings.TrimSpace(flagVal) != "" {
		return flagVal
	}
	if v := os.Getenv("NOTTHOTT_DSN"); v != "" {
		return v
	}
	return os.Getenv("DATABASE_URL")
}

func openPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, fmt.Errorf("--dsn (or NOTTHOTT_DSN/DATABASE_URL) is required")
	}
	return pgxpool.New(ctx, dsn)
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
	dsn := fs.String("dsn", "", "PostgreSQL DSN")
	apply := fs.Bool("apply", false, "Write Vault rows to PostgreSQL (without --apply, dry-run)")
	fromA := fs.String("from-a", pgsidecarbuilddiff.DefaultPathA, "older build source file")
	fromB := fs.String("from-b", pgsidecarbuilddiff.DefaultPathB, "newer build source file")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	if !*apply {
		res, err := pgsidecarbuilddiff.Ingest(ctx, nil, pgsidecarbuilddiff.IngestOptions{
			PathA: *fromA, PathB: *fromB, Apply: false,
		})
		if err != nil {
			return err
		}
		return dumpJSON(res)
	}
	pool, err := openPool(ctx, dsnValue(*dsn))
	if err != nil {
		return err
	}
	defer pool.Close()
	res, err := pgsidecarbuilddiff.Ingest(ctx, pool, pgsidecarbuilddiff.IngestOptions{
		PathA: *fromA, PathB: *fromB, Apply: true,
	})
	if err != nil {
		return err
	}
	return dumpJSON(res)
}

func runRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	dsn := fs.String("dsn", "", "PostgreSQL DSN")
	apply := fs.Bool("apply", false, "Write sidecar rows to PostgreSQL (without --apply, dry-run)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	pool, err := openPool(ctx, dsnValue(*dsn))
	if err != nil {
		return err
	}
	defer pool.Close()
	res, err := pgsidecarbuilddiff.RunPGToPG(ctx, pool, *apply)
	if err != nil {
		return err
	}
	return dumpJSON(res)
}
