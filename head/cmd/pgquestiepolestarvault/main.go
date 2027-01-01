// pgquestiepolestarvault ingests QuestieDB and Polestar SQLite rows into
// the Vault and projects them into the Ledger. Dry-run (default) writes
// nothing. It never writes canonical statements/qualifiers/entities.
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

	"github.com/ianweedlun/notthott/head/internal/pgquestiepolestarvault"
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
	questieSQLite := fs.String("questie-sqlite", pgquestiepolestarvault.QuestieSQLiteDefault, "pinned QuestieDB SQLite path")
	polestarSQLite := fs.String("polestar-sqlite", pgquestiepolestarvault.PolestarSQLiteDefault, "pinned Polestar SQLite path")
	questieLicense := fs.String("questie-license", pgquestiepolestarvault.QuestieLicenseDefault, "QuestieDB LICENSE.md path")
	polestarDir := fs.String("polestar-dir", pgquestiepolestarvault.PolestarPackageDirDefault, "Polestar package dir")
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
	qSHA, pSHA, err := pgquestiepolestarvault.VerifyIngestPins(*questieSQLite, *polestarSQLite, *questieLicense, *polestarDir)
	if err != nil {
		return fail(dsn, err)
	}
	qRecs, _, err := pgquestiepolestarvault.LoadQuestieVault(*questieSQLite)
	if err != nil {
		return fail(dsn, err)
	}
	pRecs, _, err := pgquestiepolestarvault.LoadPolestarVault(*polestarSQLite)
	if err != nil {
		return fail(dsn, err)
	}
	all := append(append([]pgquestiepolestarvault.EncodedRecord{}, qRecs...), pRecs...)
	vaultDigest := pgquestiepolestarvault.VaultDigest(all)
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
	if err := pgquestiepolestarvault.AllowIngestWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	if err := pgquestiepolestarvault.AssertVaultTablesExist(ctx, pool); err != nil {
		return fail(dsn, err)
	}
	if !*apply {
		return printJSON(map[string]any{
			"command":              "ingest",
			"apply":                false,
			"questie_file_sha256":  qSHA,
			"polestar_file_sha256": pSHA,
			"vault_counts":         map[string]any{"questie": len(qRecs), "polestar": len(pRecs)},
			"total_records":        len(all),
			"vault_digest":         vaultDigest,
		})
	}
	evidence, err := pgquestiepolestarvault.PrepareLicenseEvidence(*questieSQLite, *polestarSQLite, *questieLicense, *polestarDir)
	if err != nil {
		return fail(dsn, err)
	}
	qAbs, err := filepath.Abs(*questieSQLite)
	if err != nil {
		return fail(dsn, err)
	}
	pAbs, err := filepath.Abs(*polestarSQLite)
	if err != nil {
		return fail(dsn, err)
	}
	origins := []pgquestiepolestarvault.OriginIngest{
		{OriginKey: "questiedb", AbsPath: qAbs, FileSHA: qSHA, SourceCommit: "5a68449a377a079b5266ded5ce8bcc132586de17", TargetBuild: "1.60.1.69893", Records: qRecs},
		{OriginKey: "polestar", AbsPath: pAbs, FileSHA: pSHA, SourceCommit: "ca47a79499df17026c035db02f5f7e173740856e", TargetBuild: "1.60.1.71346", Records: pRecs},
	}
	sq, sp, qSkip, pSkip, err := pgquestiepolestarvault.IngestBoth(ctx, pool, origins, evidence)
	if err != nil {
		return fail(dsn, err)
	}
	return printJSON(map[string]any{
		"command":                    "ingest",
		"apply":                      true,
		"questie_snapshot_id":        sq,
		"polestar_snapshot_id":       sp,
		"questie_records":            len(qRecs),
		"polestar_records":           len(pRecs),
		"total_records":              len(all),
		"questie_skipped_identical":  qSkip,
		"polestar_skipped_identical": pSkip,
		"skipped_identical":          qSkip && pSkip,
		"vault_digest":               vaultDigest,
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
	if err := pgquestiepolestarvault.AllowRunWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		return fail(dsn, err)
	}
	sq, sp, err := pgquestiepolestarvault.LatestSnapshots(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	rows, err := pgquestiepolestarvault.LoadVaultRowsBoth(ctx, pool, sq, sp)
	if err != nil {
		return fail(dsn, err)
	}
	vq, vp := 0, 0
	for _, r := range rows {
		if r.OriginKey == "questiedb" {
			vq++
		} else if r.OriginKey == "polestar" {
			vp++
		}
	}
	entitySet, err := pgquestiepolestarvault.LoadEntitySet(ctx, pool)
	if err != nil {
		return fail(dsn, err)
	}
	assertions, err := pgquestiepolestarvault.BuildAssertions(rows, entitySet)
	if err != nil {
		return fail(dsn, err)
	}
	if !*apply {
		if err := pgquestiepolestarvault.ValidateFullRun(vq, vp, assertions); err != nil {
			return fail(dsn, err)
		}
	}
	digest := pgquestiepolestarvault.AssertionDigest(assertions)
	countsByOrigin := pgquestiepolestarvault.CountsByOrigin(assertions)
	if !*apply {
		return printJSON(map[string]any{
			"command":              "run",
			"apply":                false,
			"questie_snapshot_id":  sq,
			"polestar_snapshot_id": sp,
			"assertion_count":      len(assertions),
			"counts_by_origin":     countsByOrigin,
			"assertion_digest":     digest,
		})
	}
	skipped, err := pgquestiepolestarvault.ApplyRunBoth(ctx, pool, sq, sp, assertions)
	if err != nil {
		return fail(dsn, err)
	}
	return printJSON(map[string]any{
		"command":              "run",
		"apply":                true,
		"questie_snapshot_id":  sq,
		"polestar_snapshot_id": sp,
		"assertion_count":      len(assertions),
		"counts_by_origin":     countsByOrigin,
		"assertion_digest":     digest,
		"skipped_identical":    skipped,
	})
}

func runMain(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: pgquestiepolestarvault <ingest|run> [flags]")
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
