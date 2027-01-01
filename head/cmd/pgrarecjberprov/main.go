// pgrarecjberprov ingests pinned ForeverDB rare NPC and CJBEr dungeon
// data into the Vault and projects them into the Ledger. Dry-run
// (default) writes nothing. It never writes canonical statements.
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

	"github.com/ianweedlun/notthott/head/internal/pgrarecjberprov"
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
	rareGz := fs.String("rare-gz", pgrarecjberprov.DefaultRareGz, "pinned forever.json.gz path")
	cjSQLite := fs.String("cjber-sqlite", pgrarecjberprov.DefaultCJSqlite, "pinned CJBEr SQLite path")
	tweaksDir := fs.String("tweaks-dir", pgrarecjberprov.DefaultTweaksDir, "Tweaks Forever dir")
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
	rareSHA, cjSHA, err := pgrarecjberprov.VerifyIngestPins(*rareGz, *cjSQLite, *tweaksDir)
	if err != nil {
		return fail(dsn, err)
	}
	rRecs, _, err := pgrarecjberprov.LoadRareVault(*rareGz)
	if err != nil {
		return fail(dsn, err)
	}
	cRecs, _, err := pgrarecjberprov.LoadCJVault(*cjSQLite)
	if err != nil {
		return fail(dsn, err)
	}
	all := append(append([]pgrarecjberprov.EncodedRecord{}, rRecs...), cRecs...)
	vaultDigest := pgrarecjberprov.VaultDigest(all)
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
	if err := pgrarecjberprov.AllowIngestWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	if err := pgrarecjberprov.AssertVaultTablesExist(ctx, pool); err != nil {
		return fail(dsn, err)
	}
	if !*apply {
		return printJSON(map[string]any{
			"command":           "ingest",
			"apply":             false,
			"rare_gz_sha256":    rareSHA,
			"cjber_file_sha256": cjSHA,
			"vault_counts":      map[string]any{"foreverdb-rare-npc": len(rRecs), "cjber-tweaks-dungeons": len(cRecs)},
			"total_records":     len(all),
			"vault_digest":      vaultDigest,
		})
	}
	evidence, err := pgrarecjberprov.PrepareLicenseEvidence(*rareGz, *cjSQLite, *tweaksDir)
	if err != nil {
		return fail(dsn, err)
	}
	rAbs, err := filepath.Abs(*rareGz)
	if err != nil {
		return fail(dsn, err)
	}
	cAbs, err := filepath.Abs(*cjSQLite)
	if err != nil {
		return fail(dsn, err)
	}
	origins := []pgrarecjberprov.OriginIngest{
		{OriginKey: pgrarecjberprov.RareOriginKey, AbsPath: rAbs, FileSHA: rareSHA, SourceCommit: pgrarecjberprov.RareSourceCommit, TargetBuild: pgrarecjberprov.RareLayerTargetBuild, Records: rRecs},
		{OriginKey: pgrarecjberprov.CJOriginKey, AbsPath: cAbs, FileSHA: cjSHA, SourceCommit: pgrarecjberprov.CJCommit, TargetBuild: pgrarecjberprov.CJBuild, Records: cRecs},
	}
	sr, sc, rSkip, cSkip, err := pgrarecjberprov.IngestBoth(ctx, pool, origins, evidence)
	if err != nil {
		return fail(dsn, err)
	}
	return printJSON(map[string]any{
		"command":                 "ingest",
		"apply":                   true,
		"rare_snapshot_id":        sr,
		"cjber_snapshot_id":       sc,
		"rare_records":            len(rRecs),
		"cjber_records":           len(cRecs),
		"total_records":           len(all),
		"rare_skipped_identical":  rSkip,
		"cjber_skipped_identical": cSkip,
		"skipped_identical":       rSkip && cSkip,
		"vault_digest":            vaultDigest,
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
	if err := pgrarecjberprov.AllowRunWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	sr, sc, err := pgrarecjberprov.LatestSnapshots(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	rows, err := pgrarecjberprov.LoadVaultRowsBoth(ctx, pool, sr, sc)
	if err != nil {
		return fail(dsn, err)
	}
	vr, vc := 0, 0
	for _, r := range rows {
		if r.OriginKey == pgrarecjberprov.RareOriginKey {
			vr++
		} else if r.OriginKey == pgrarecjberprov.CJOriginKey {
			vc++
		}
	}
	entitySet, err := pgrarecjberprov.LoadEntitySet(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	assertions, err := pgrarecjberprov.BuildAssertions(rows, entitySet)
	if err != nil {
		return fail(dsn, err)
	}
	if !*apply {
		if err := pgrarecjberprov.ValidateFullRun(vr, vc, assertions); err != nil {
			return fail(dsn, err)
		}
	}
	digest := pgrarecjberprov.AssertionDigest(assertions)
	countsByOrigin := pgrarecjberprov.CountsByOrigin(assertions)
	if !*apply {
		return printJSON(map[string]any{
			"command":           "run",
			"apply":             false,
			"rare_snapshot_id":  sr,
			"cjber_snapshot_id": sc,
			"assertion_count":   len(assertions),
			"counts_by_origin":  countsByOrigin,
			"assertion_digest":  digest,
		})
	}
	skipped, err := pgrarecjberprov.ApplyRunBoth(ctx, pool, sr, sc, assertions)
	if err != nil {
		return fail(dsn, err)
	}
	return printJSON(map[string]any{
		"command":           "run",
		"apply":             true,
		"rare_snapshot_id":  sr,
		"cjber_snapshot_id": sc,
		"assertion_count":   len(assertions),
		"counts_by_origin":  countsByOrigin,
		"assertion_digest":  digest,
		"skipped_identical": skipped,
	})
}

func runMain(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: pgrarecjberprov <ingest|run> [flags]")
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
