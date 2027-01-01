package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ianweedlun/notthott/head/internal/pgsidecaritemteach"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("pgitemteach", flag.ContinueOnError)
	dsn := fs.String("dsn", "", "PostgreSQL DSN (fallback NOTTHOTT_DSN/DATABASE_URL)")
	apply := fs.Bool("apply", false, "Write sidecar rows to PostgreSQL (without --apply, dry-run)")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return nil
		}
		return err
	}
	dsnVal := strings.TrimSpace(*dsn)
	if dsnVal == "" {
		dsnVal = platform.DefaultDSN()
	}
	if dsnVal == "" {
		return fmt.Errorf("--dsn (or NOTTHOTT_DSN/DATABASE_URL) is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsnVal)
	if err != nil {
		return fmt.Errorf("open pool failed")
	}
	defer pool.Close()
	if !*apply {
		recipeItems, learnSpells, err := pgsidecaritemteach.StatementCounts(ctx, pool)
		if err != nil {
			return err
		}
		return dumpJSON(map[string]any{
			"apply":                   false,
			"statements_recipe_items": recipeItems,
			"statements_learn_spells": learnSpells,
			"sidecar_tables_exist":    pgsidecaritemteach.SidecarsExist(ctx, pool),
		})
	}
	if err := pgsidecaritemteach.EnsureSchema(ctx, pool); err != nil {
		return err
	}
	counts, err := pgsidecaritemteach.Rebuild(ctx, pool)
	if err != nil {
		return err
	}
	return dumpJSON(map[string]any{"apply": true, "counts": counts})
}

func dumpJSON(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(b))
	return nil
}
