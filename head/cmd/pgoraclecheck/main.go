// Command pgoraclecheck is a read-only, pure-SELECT PostgreSQL oracle integrity
// and rock-solid gate. It writes machine-readable JSON to stdout (and optionally
// --out) and a human summary to stderr.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/pgoraclecheck"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("pgoraclecheck", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dsn := fs.String("dsn", os.Getenv("NOTTHOTT_DSN"), "PostgreSQL DSN (default env NOTTHOTT_DSN; SELECT-only)")
	expectRH := fs.String("expect-reprohash", "", "expected 64-hex canonical reprohash pin (overrides --pin-file)")
	pinFile := fs.String("pin-file", pgoraclecheck.DefaultPinFile, "path to canonical reprohash pin file")
	stmtTimeout := fs.Duration("statement-timeout", 45*time.Second, "per-check statement_timeout applied via SET LOCAL inside read-only transactions")
	sample := fs.Int("sample", 1000, "bounded winner parity sample size")
	outPath := fs.String("out", "", "optional JSON report output file path")
	strict := fs.Bool("strict", false, "exit non-zero unless every severity=error check is PASS and no query ERRORs")
	baseline := fs.Bool("baseline", false, "baseline mode (default): exit non-zero only on query/connection ERROR")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *strict && *baseline {
		fmt.Fprintln(stderr, "pgoraclecheck: --strict and --baseline are mutually exclusive")
		return 2
	}
	if *dsn == "" {
		fmt.Fprintln(stderr, "pgoraclecheck: --dsn or NOTTHOTT_DSN is required")
		return 2
	}

	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(*dsn)
	if err != nil {
		fmt.Fprintf(stderr, "pgoraclecheck: parse DSN: %v\n", err)
		return 1
	}
	// Defense in depth: sessions start read-only; each check also opens BEGIN READ ONLY.
	cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "pgoraclecheck: open pool: %v\n", err)
		return 1
	}
	defer pool.Close()

	start := time.Now()
	rep := pgoraclecheck.Run(ctx, pool, pgoraclecheck.Options{
		ExpectReproHash:  *expectRH,
		PinFile:          *pinFile,
		StatementTimeout: *stmtTimeout,
		Sample:           *sample,
		Strict:           *strict,
	})
	wallS := time.Since(start).Seconds()

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		fmt.Fprintf(stderr, "pgoraclecheck: encode JSON: %v\n", err)
		return 1
	}
	if _, err := stdout.Write(buf.Bytes()); err != nil {
		fmt.Fprintf(stderr, "pgoraclecheck: write stdout: %v\n", err)
		return 1
	}
	if *outPath != "" {
		if err := os.WriteFile(*outPath, buf.Bytes(), 0o644); err != nil {
			fmt.Fprintf(stderr, "pgoraclecheck: write --out %s: %v\n", *outPath, err)
			return 1
		}
	}

	fmt.Fprintf(stderr, "pgoraclecheck mode=%s db=%s wall=%.3fs pass=%d defect=%d warn=%d error=%d skip=%d exit=%d\n",
		rep.Mode, rep.Database, wallS, rep.Summary.Pass, rep.Summary.Defect, rep.Summary.Warn, rep.Summary.Error, rep.Summary.Skip, rep.Summary.ExitCode)
	for _, c := range rep.Checks {
		fmt.Fprintf(stderr, "  %-36s %-5s %-6s offending=%-8d checked=%-9d %8.1fms\n",
			c.ID, c.Severity, c.Status, c.OffendingCount, c.TotalChecked, c.QueryTimeMS)
	}
	return rep.Summary.ExitCode
}
