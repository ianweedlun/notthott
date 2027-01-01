// pgderivedprov ingests pinned inputs into the source Vault for the derived
// provenance origins (owner ruling 2026-01-01). It supports ONLY the ingest
// subcommand, defaults to dry-run (zero writes), and never writes Ledger or
// canonical tables.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/pgderivedprov"
)

const usageText = "usage: pgderivedprov ingest [flags]\n"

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
	b, err := json.Marshal(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println(string(b))
	return 0
}

func runIngest(args []string) int {
	fs := flag.NewFlagSet("ingest", flag.ContinueOnError)
	dsnFlag := fs.String("dsn", "", "PostgreSQL DSN (fallback NOTTHOTT_DSN, DATABASE_URL)")
	anchorsJSON := fs.String("anchors-json", pgderivedprov.DefaultAnchorsJSON, "pinned zone-level anchors JSON path")
	clientSQLite := fs.String("client-sqlite", pgderivedprov.DefaultClientSQLite, "pinned client SQLite path")
	ffdbSQLite := fs.String("ffdb-sqlite", pgderivedprov.DefaultFFDBSQLite, "pinned foreverfraddons SQLite path")
	notthottLicense := fs.String("notthott-license", pgderivedprov.DefaultNotthottLicense, "notthott LICENSE path")
	apply := fs.Bool("apply", false, "write to the database (default: off, SELECT only)")
	allowProd := fs.Bool("allow-prod-vault-ingest", false, "allow --apply on prod DB (requires --confirm-db)")
	confirmDB := fs.String("confirm-db", "", "must equal prod DB name on prod")
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 {
		return fail("", fmt.Errorf("unexpected positional arguments: %v", fs.Args()))
	}
	dsn := resolveDSN(*dsnFlag)
	if dsn == "" {
		return fail(dsn, fmt.Errorf("--dsn or NOTTHOTT_DSN/DATABASE_URL is required"))
	}
	paths := pgderivedprov.Paths{
		AnchorsJSON:     *anchorsJSON,
		ClientSQLite:    *clientSQLite,
		FFDBSQLite:      *ffdbSQLite,
		NotthottLicense: *notthottLicense,
	}
	// Verify all sha256 pins and build records BEFORE opening any DB connection.
	origins, evidence, err := pgderivedprov.LoadAll(paths)
	if err != nil {
		return fail(dsn, err)
	}
	originCounts := map[string]int{}
	total := 0
	for _, o := range origins {
		originCounts[o.OriginKey] = len(o.Records)
		total += len(o.Records)
	}
	if !*apply {
		ctx := context.Background()
		pool, err := openPool(ctx, dsn)
		if err != nil {
			return fail(dsn, fmt.Errorf("open pool: %v", err))
		}
		defer pool.Close()
		if err := pgderivedprov.AssertVaultTablesExist(ctx, pool); err != nil {
			return fail(dsn, err)
		}
		return printJSON(map[string]any{
			"command":       "ingest",
			"apply":         false,
			"origins":       originCounts,
			"total_records": total,
		})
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
	if err := pgderivedprov.AllowIngestWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	if err := pgderivedprov.AssertVaultTablesExist(ctx, pool); err != nil {
		return fail(dsn, err)
	}

	skippedByOrigin := map[string]bool{}
	snapshotIDs := map[string]int64{}
	allSkipped := true
	for _, od := range origins {
		skipped, sid, err := pgderivedprov.IngestOrigin(ctx, pool, od, evidence)
		if err != nil {
			return fail(dsn, err)
		}
		skippedByOrigin[od.OriginKey] = skipped
		snapshotIDs[od.OriginKey] = sid
		if !skipped {
			allSkipped = false
		}
	}
	return printJSON(map[string]any{
		"command":           "ingest",
		"apply":             true,
		"origins":           originCounts,
		"total_records":     total,
		"skipped":           skippedByOrigin,
		"skipped_identical": allSkipped,
		"snapshot_ids":      snapshotIDs,
	})
}

func runMain(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usageText)
		return 2
	}
	switch args[0] {
	case "--help", "-help", "-h", "help":
		fmt.Print(usageText)
		return 0
	case "ingest":
		return runIngest(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand %q\n%s", args[0], usageText)
		return 2
	}
}

func main() {
	os.Exit(runMain(os.Args[1:]))
}
