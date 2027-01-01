// pgwhatitdropsvault backfills Vault source_records for the
// whatitdrops-drop-tables and whatitdrops-early snapshots from the pinned
// WhatItDrops Lua files. Dry-run (default) writes nothing. It never writes
// Ledger or canonical tables.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/pgwhatitdropsvault"
)

const prodDBName = pgwhatitdropsvault.ProdDBName

// AllowWrite is the prod interlock predicate (unit-tested), mirroring
// sourcedbload's allowWriteToDatabase. Dry-run always allows (no write);
// apply on the prod database additionally requires BOTH
// --allow-prod-vault-backfill and --confirm-db=<prod db name>.
func AllowWrite(dbname string, apply, allowProd bool, confirmDB string) error {
	if !apply {
		return nil
	}
	if dbname == prodDBName {
		if !allowProd {
			return fmt.Errorf("refusing to write to database %q: prod writes require --allow-prod-vault-backfill", dbname)
		}
		if confirmDB != prodDBName {
			return fmt.Errorf("refusing to write to database %q: prod writes require --confirm-db=%s", dbname, prodDBName)
		}
	}
	return nil
}

func fatal(dsn string, err error) {
	msg := err.Error()
	if dsn != "" {
		msg = strings.ReplaceAll(msg, dsn, "[REDACTED]")
	}
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(1)
}

func main() {
	dsn := flag.String("dsn", os.Getenv("NOTTHOTT_DSN"), "PostgreSQL DSN (default: NOTTHOTT_DSN env)")
	repo := flag.String("repo", "/home/ian/notthott-backups/addon-discovery-github/WhatItDrops", "WhatItDrops source checkout")
	apply := flag.Bool("apply", false, "write to the database (default: dry-run, zero writes)")
	allowProd := flag.Bool("allow-prod-vault-backfill", false, "allow --apply writes to the prod database (requires --confirm-db too)")
	confirmDB := flag.String("confirm-db", "", "must equal the prod database name when --allow-prod-vault-backfill is used on prod")
	flag.Parse()

	if *dsn == "" {
		fatal(*dsn, fmt.Errorf("--dsn or NOTTHOTT_DSN is required"))
	}
	ctx := context.Background()
	files, head, err := pgwhatitdropsvault.LoadRepoFiles(*repo)
	if err != nil {
		fatal(*dsn, err)
	}
	recs, err := pgwhatitdropsvault.ParseRawDropRecords(files)
	if err != nil {
		fatal(*dsn, err)
	}
	digest := pgwhatitdropsvault.ComputeFileDigest(files)

	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	pool, err := pgxpool.New(cctx, *dsn)
	if err != nil {
		cancel()
		fatal(*dsn, err)
	}
	if err := pool.Ping(cctx); err != nil {
		pool.Close()
		cancel()
		fatal(*dsn, fmt.Errorf("open pool: %v", err))
	}
	defer pool.Close()
	defer cancel()

	var dbname string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&dbname); err != nil {
		fatal(*dsn, fmt.Errorf("current_database: %v", err))
	}

	// Interlock is checked against the actual database name before any
	// write, and never trusts a flag for the target name.
	if err := AllowWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		fatal(*dsn, err)
	}

	if !*apply {
		plan, err := pgwhatitdropsvault.Plan(ctx, pool, files, head)
		if err != nil {
			fatal(*dsn, err)
		}
		out := map[string]any{
			"apply":        false,
			"dbname":       dbname,
			"would_insert": plan.WouldInsert,
			"existing":     plan.Existing,
			"raw_records":  len(recs),
			"file_sha256":  digest,
			"source_head":  head,
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		fmt.Println(string(b))
		return
	}

	stats, err := pgwhatitdropsvault.Backfill(ctx, pool, files, head)
	if err != nil {
		fatal(*dsn, err)
	}
	out := map[string]any{
		"apply":       true,
		"dbname":      dbname,
		"stats":       stats,
		"source_head": head,
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
}
