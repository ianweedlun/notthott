// Command pgcanonpromote rebuilds canonical lifted statements from Ledger
// assertions. Dry-run (default) is pure SELECT. It never writes Vault,
// Ledger, or entities.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ianweedlun/notthott/head/internal/pgcanonpromote"
)

var hex64Re = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

// AllowWrite is the prod interlock predicate (unit-tested).
func AllowWrite(dbname string, apply, allowProd bool, confirmDB string) error {
	return pgcanonpromote.AllowWrite(dbname, apply, allowProd, confirmDB)
}

func defaultDSN() string {
	if v := os.Getenv("NOTTHOTT_DSN"); v != "" {
		return v
	}
	return os.Getenv("DATABASE_URL")
}

func validateFlags(layersStr string, apply bool, expectHash string, expectUnchanged bool) ([]string, error) {
	layers, err := pgcanonpromote.ParseLayers(layersStr)
	if err != nil {
		return nil, err
	}
	if expectHash != "" {
		if !apply {
			return nil, fmt.Errorf("--expect-reprohash is valid only with --apply")
		}
		if !hex64Re.MatchString(expectHash) {
			return nil, fmt.Errorf("--expect-reprohash must be a 64-hex SHA-256")
		}
	}
	if expectUnchanged && !apply {
		return nil, fmt.Errorf("--expect-reprohash-unchanged is valid only with --apply")
	}
	return layers, nil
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
	dsn := flag.String("dsn", defaultDSN(), "PostgreSQL DSN (default: NOTTHOTT_DSN then DATABASE_URL)")
	apply := flag.Bool("apply", false, "write to the database (default: dry-run, zero writes)")
	layersFlag := flag.String("layers", "client:item-spell-trigger,world:cmangos,annot:whatitdrops,annot:dondata-quest-rates", "comma-separated registered layers")
	scopesFlag := flag.String("scopes", "", "comma-separated registered (layer,kind,property) scope IDs (mutually exclusive with explicit --layers)")
	expectHash := flag.String("expect-reprohash", "", "expected reprohash after promote (64-hex, --apply only)")
	expectUnchanged := flag.Bool("expect-reprohash-unchanged", false, "require reprohash unchanged ( --apply only)")
	allowProd := flag.Bool("allow-prod-canonical-promote", false, "allow --apply writes to the prod database (requires --confirm-db too)")
	confirmDB := flag.String("confirm-db", "", "must equal the prod database name when --allow-prod-canonical-promote is used on prod")
	codeSHA := flag.String("code-sha", "", "code SHA recorded in audit run (fallback NOTTHOTT_CODE_SHA)")
	flag.Parse()

	visited := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	scopedMode, err := resolveMode(visited["layers"], visited["scopes"])
	if err != nil {
		fatal(*dsn, err)
	}

	var layers []string
	var scopes []string
	if scopedMode {
		scopes, err = validateScopeFlags(*scopesFlag, *apply, *expectHash, *expectUnchanged)
		if err != nil {
			fatal(*dsn, err)
		}
	} else {
		layers, err = validateFlags(*layersFlag, *apply, *expectHash, *expectUnchanged)
		if err != nil {
			fatal(*dsn, err)
		}
	}
	if *dsn == "" {
		fatal(*dsn, fmt.Errorf("--dsn or NOTTHOTT_DSN or DATABASE_URL is required"))
	}
	if *codeSHA == "" {
		*codeSHA = os.Getenv("NOTTHOTT_CODE_SHA")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, *dsn)
	if err != nil {
		fatal(*dsn, fmt.Errorf("open pool: %v", err))
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		fatal(*dsn, fmt.Errorf("open pool: %v", err))
	}
	defer pool.Close()

	var dbname string
	if err := pool.QueryRow(ctx, `SELECT current_database()`).Scan(&dbname); err != nil {
		fatal(*dsn, fmt.Errorf("current_database: %v", err))
	}
	if err := AllowWrite(dbname, *apply, *allowProd, *confirmDB); err != nil {
		fatal(*dsn, err)
	}

	if !*apply {
		if scopedMode {
			res, err := pgcanonpromote.ScopedDryRun(ctx, pool, scopes)
			if err != nil {
				fatal(*dsn, err)
			}
			b, _ := json.MarshalIndent(res, "", "  ")
			fmt.Println(string(b))
			return
		}
		res, err := pgcanonpromote.DryRun(ctx, pool, layers)
		if err != nil {
			fatal(*dsn, err)
		}
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(b))
		return
	}
	if scopedMode {
		res, err := pgcanonpromote.ScopedApply(ctx, pool, pgcanonpromote.ScopedApplyOptions{
			Scopes:                   scopes,
			CodeSHA:                  *codeSHA,
			ExpectReprohash:          *expectHash,
			ExpectReprohashUnchanged: *expectUnchanged,
		})
		if err != nil {
			fatal(*dsn, err)
		}
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(b))
		return
	}
	res, err := pgcanonpromote.Apply(ctx, pool, pgcanonpromote.ApplyOptions{
		Layers:                   layers,
		CodeSHA:                  *codeSHA,
		ExpectReprohash:          *expectHash,
		ExpectReprohashUnchanged: *expectUnchanged,
	})
	if err != nil {
		fatal(*dsn, err)
	}
	b, _ := json.MarshalIndent(res, "", "  ")
	fmt.Println(string(b))
}
