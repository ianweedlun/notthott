// Package runtimecmd holds the shared PG-only CLI commands (serve, ask,
// reprohash, manifest) used by both cmd/notthott and cmd/notthott-serve.
// It must never import offline pipeline or SQLite packages.
package runtimecmd

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/apiv1"
	"github.com/ianweedlun/notthott/head/internal/surfaces/ask"
	"github.com/ianweedlun/notthott/head/internal/surfaces/camping"
	"github.com/ianweedlun/notthott/head/internal/surfaces/consumables"
	"github.com/ianweedlun/notthott/head/internal/surfaces/corrections"
	"github.com/ianweedlun/notthott/head/internal/surfaces/coverage"
	"github.com/ianweedlun/notthott/head/internal/surfaces/debug"
	"github.com/ianweedlun/notthott/head/internal/surfaces/developers"
	"github.com/ianweedlun/notthott/head/internal/surfaces/diff"
	"github.com/ianweedlun/notthott/head/internal/surfaces/dungeons"
	"github.com/ianweedlun/notthott/head/internal/surfaces/embed"
	"github.com/ianweedlun/notthott/head/internal/surfaces/events"
	"github.com/ianweedlun/notthott/head/internal/surfaces/home"
	"github.com/ianweedlun/notthott/head/internal/surfaces/itemsets"
	"github.com/ianweedlun/notthott/head/internal/surfaces/layerindex"
	"github.com/ianweedlun/notthott/head/internal/surfaces/models"
	"github.com/ianweedlun/notthott/head/internal/surfaces/mounts"
	"github.com/ianweedlun/notthott/head/internal/surfaces/pets"
	"github.com/ianweedlun/notthott/head/internal/surfaces/professions"
	"github.com/ianweedlun/notthott/head/internal/surfaces/races"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
	"github.com/ianweedlun/notthott/head/internal/surfaces/releases"
	"github.com/ianweedlun/notthott/head/internal/surfaces/reputation"
	"github.com/ianweedlun/notthott/head/internal/surfaces/search"
	"github.com/ianweedlun/notthott/head/internal/surfaces/sources"
	"github.com/ianweedlun/notthott/head/internal/surfaces/talents"
	"github.com/ianweedlun/notthott/head/internal/surfaces/titles"
	"github.com/ianweedlun/notthott/head/internal/surfaces/travel"
	"github.com/ianweedlun/notthott/head/internal/surfaces/whatsnew"
	"github.com/ianweedlun/notthott/head/internal/surfaces/zones"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/urfave/cli/v3"
)

func DSNFlag() cli.Flag {
	return &cli.StringFlag{
		Name:    "dsn",
		Value:   platform.DefaultDSN(),
		Usage:   "PostgreSQL connection string (or NOTTHOTT_DSN / DATABASE_URL)",
		Sources: cli.EnvVars("NOTTHOTT_DSN", "DATABASE_URL"),
	}
}

func OpenPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		return nil, fmt.Errorf("--dsn or NOTTHOTT_DSN / DATABASE_URL is required")
	}
	return platform.OpenPool(ctx, dsn)
}

func DumpJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func ServeCommand() *cli.Command {
	return &cli.Command{
		Name:  "serve",
		Usage: "Serve the Go HTTP head",
		Flags: []cli.Flag{
			DSNFlag(),
			&cli.StringFlag{Name: "addr", Value: ":8124", Usage: "HTTP listen address"},
			&cli.StringFlag{Name: "icons-dir", Value: "/home/ian/notthott-icons", Usage: "Directory containing <icon_id>.png icon sidecars"},
			&cli.StringFlag{Name: "map-art-dir", Value: "", Usage: "Directory containing zone map art sidecars (zone/art/<id>.png) served under /map-art/"},
			&cli.StringFlag{Name: "models-dir", Value: "", Usage: "Directory containing manifest.json and exported 3D model sidecars served under /model-files/"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			dsn := cmd.String("dsn")
			if dsn == "" {
				return fmt.Errorf("--dsn or NOTTHOTT_DSN / DATABASE_URL is required")
			}
			sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
			defer stop()

			pool, err := platform.OpenPool(sigCtx, dsn)
			if err != nil {
				return fmt.Errorf("connect db: %w", err)
			}
			defer pool.Close()

			zones.SetMapArtDir(cmd.String("map-art-dir"))
			whatsnew.SetIconDir(cmd.String("icons-dir"))
			races.SetIconDir(cmd.String("icons-dir"))
			pets.SetIconDir(cmd.String("icons-dir"))
			records.SetIconDir(cmd.String("icons-dir"))
			consumables.SetIconDir(cmd.String("icons-dir"))
			camping.SetIconDir(cmd.String("icons-dir"))
			itemsets.SetIconDir(cmd.String("icons-dir"))
			search.SetIconDir(cmd.String("icons-dir"))
			if err := models.SetDir(cmd.String("models-dir")); err != nil {
				return fmt.Errorf("load models-dir: %w", err)
			}

			router := platform.NewRouter(
				pool,
				models.Routes(),
				debug.Routes(),
				home.Routes(),
				records.Routes(),
				consumables.Routes(),
				search.Routes(),
				ask.Routes(),
				talents.Routes(),
				events.Routes(),
				mounts.Routes(),
				titles.Routes(),
				professions.Routes(),
				races.Routes(),
				pets.Routes(),
				zones.Routes(),
				coverage.Routes(),
				developers.Routes(),
				camping.Routes(),
				sources.Routes(),
				reputation.Routes(),
				itemsets.Routes(),
				dungeons.Routes(),
				embed.Routes(),
				corrections.Routes(),
				layerindex.Routes(),
				diff.Routes(),
				whatsnew.Routes(),
				releases.Routes(),
				travel.Routes(),
				apiv1.Routes(),
			)
			addr := cmd.String("addr")
			log.Printf("notthott head listening on %s", addr)
			if err := platform.ServeFastCGI(sigCtx, apiv1.WithServerConfig(router), addr); err != nil {
				return fmt.Errorf("listen: %w", err)
			}
			return nil
		},
	}
}

func ReprohashCommand() *cli.Command {
	return &cli.Command{
		Name:  "reprohash",
		Usage: "Compute deterministic SHA-256 content-hash over PG statements/qualifiers/entities",
		Flags: []cli.Flag{DSNFlag()},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			pool, err := OpenPool(ctx, cmd.String("dsn"))
			if err != nil {
				return err
			}
			defer pool.Close()
			res, err := oracle2.ComputeReproHash(ctx, pool)
			if err != nil {
				return err
			}
			return DumpJSON(res)
		},
	}
}

func ManifestCommand() *cli.Command {
	return &cli.Command{
		Name:  "manifest",
		Usage: "Print canonical manifest from PostgreSQL (counts, layers, target_build, reprohash)",
		Flags: []cli.Flag{DSNFlag()},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			pool, err := OpenPool(ctx, cmd.String("dsn"))
			if err != nil {
				return err
			}
			defer pool.Close()
			rh, err := oracle2.ComputeReproHash(ctx, pool)
			if err != nil {
				return err
			}
			kindRows, err := pool.Query(ctx, `SELECT kind, count(*) FROM public.entities GROUP BY 1 ORDER BY 1`)
			if err != nil {
				return err
			}
			kinds := make(map[string]int64)
			for kindRows.Next() {
				var k string
				var n int64
				if err := kindRows.Scan(&k, &n); err == nil {
					kinds[k] = n
				}
			}
			kindRows.Close()

			var targetBuild string
			_ = pool.QueryRow(ctx, `SELECT COALESCE(max(target_build), '') FROM public.statements`).Scan(&targetBuild)

			return DumpJSON(map[string]any{
				"target_build": targetBuild,
				"reprohash":    rh.ReproHash,
				"statements":   rh.Statements,
				"qualifiers":   rh.Qualifiers,
				"entities":     rh.Entities,
				"kinds":        kinds,
			})
		},
	}
}

func AskCommand() *cli.Command {
	return &cli.Command{
		Name:      "ask",
		Usage:     "Ask a deterministic question against PostgreSQL",
		ArgsUsage: "<query>",
		Flags:     []cli.Flag{DSNFlag()},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if cmd.Args().Len() < 1 {
				return fmt.Errorf("query required")
			}
			pool, err := OpenPool(ctx, cmd.String("dsn"))
			if err != nil {
				return err
			}
			defer pool.Close()
			res := askengine.Ask(ctx, askengine.NewOracle2Store(pool), cmd.Args().First(), nil)
			return DumpJSON(res)
		},
	}
}
