package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/ianweedlun/notthott/head/internal/askengine"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/pipeline/blizzardapi"
	"github.com/ianweedlun/notthott/head/internal/pipeline/cjber"
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
	"github.com/ianweedlun/notthott/head/internal/pipeline/foreverdb"
	_ "github.com/ianweedlun/notthott/head/internal/pipeline/itemset"
	"github.com/ianweedlun/notthott/head/internal/pipeline/oracle"
	"github.com/ianweedlun/notthott/head/internal/pipeline/polestar"
	"github.com/ianweedlun/notthott/head/internal/pipeline/questie"
	_ "github.com/ianweedlun/notthott/head/internal/pipeline/spell"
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

func dumpJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func openPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		return nil, fmt.Errorf("--dsn or NOTTHOTT_DSN / DATABASE_URL is required")
	}
	return platform.OpenPool(ctx, dsn)
}

func dsnFlag() cli.Flag {
	return &cli.StringFlag{
		Name:    "dsn",
		Value:   platform.DefaultDSN(),
		Usage:   "PostgreSQL connection string (or NOTTHOTT_DSN / DATABASE_URL)",
		Sources: cli.EnvVars("NOTTHOTT_DSN", "DATABASE_URL"),
	}
}

func buildApp() *cli.Command {
	return &cli.Command{
		Name:           "notthott",
		Usage:          "Notthott Go head server, straight-to-PG importers, and oracle2 CLI",
		DefaultCommand: "serve",
		Commands: []*cli.Command{
			{
				Name:  "serve",
				Usage: "Serve the Go HTTP head",
				Flags: []cli.Flag{
					dsnFlag(),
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
						platform.IconsRoutes(cmd.String("icons-dir")),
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
					srv := &http.Server{
						Addr:              addr,
						Handler:           apiv1.WithServerConfig(router),
						ReadHeaderTimeout: 5 * time.Second,
					}
					go func() {
						<-sigCtx.Done()
						sCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
						defer cancel()
						_ = srv.Shutdown(sCtx)
					}()
					log.Printf("notthott head listening on %s", addr)
					if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
						return fmt.Errorf("listen: %w", err)
					}
					return nil
				},
			},
			{
				Name:  "world-import",
				Usage: "Import QuestieDB Forever Lua tables + corrections straight to PostgreSQL",
				Flags: []cli.Flag{
					dsnFlag(),
					&cli.StringFlag{Name: "source-dir", Value: questie.DefaultSourceDir, Usage: "QuestieDB checkout directory"},
					&cli.StringFlag{Name: "source-commit", Usage: "Override QuestieDB git commit"},
					&cli.StringFlag{Name: "retrieved-at", Usage: "RFC3339 UTC timestamp"},
					&cli.BoolFlag{Name: "dry-run", Usage: "Parse and report without writing to PostgreSQL"},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					opts := questie.Options{
						SourceDir:    cmd.String("source-dir"),
						SourceCommit: cmd.String("source-commit"),
						RetrievedAt:  cmd.String("retrieved-at"),
					}
					if cmd.Bool("dry-run") {
						_, rep, err := questie.Load(opts)
						if err != nil {
							return err
						}
						return dumpJSON(rep)
					}
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					rep, err := questie.ImportToPG(ctx, pool, opts)
					if err != nil {
						return err
					}
					return dumpJSON(rep)
				},
			},
			{
				Name:  "import-polestar",
				Usage: "Import pinned Polestar forever-db JSONL package straight to PostgreSQL",
				Flags: []cli.Flag{
					dsnFlag(),
					&cli.StringFlag{Name: "package", Value: polestar.DefaultPackageDir, Usage: "Polestar package directory"},
					&cli.StringFlag{Name: "source-commit", Usage: "Override Polestar release commit"},
					&cli.StringFlag{Name: "retrieved-at", Usage: "RFC3339 UTC timestamp"},
					&cli.BoolFlag{Name: "dry-run", Usage: "Parse and verify without writing to PostgreSQL"},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					opts := polestar.Options{
						PackageDir:   cmd.String("package"),
						SourceCommit: cmd.String("source-commit"),
						RetrievedAt:  cmd.String("retrieved-at"),
					}
					if cmd.Bool("dry-run") {
						_, rep, err := polestar.Load(opts)
						if err != nil {
							return err
						}
						return dumpJSON(rep)
					}
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					rep, err := polestar.ImportToPG(ctx, pool, opts)
					if err != nil {
						return err
					}
					return dumpJSON(rep)
				},
			},
			{
				Name:  "import-eglink",
				Usage: "Import pinned EG Link JSON snapshot straight to PostgreSQL",
				Flags: []cli.Flag{
					dsnFlag(),
					&cli.StringFlag{Name: "src", Value: eglink.DefaultSrcDir, Usage: "EG Link snapshot directory"},
					&cli.StringFlag{Name: "source-commit", Usage: "Override EG Link commit"},
					&cli.StringFlag{Name: "manifest-sha256", Usage: "Override expected manifest sha256"},
					&cli.StringFlag{Name: "retrieved-at", Usage: "RFC3339 UTC timestamp"},
					&cli.BoolFlag{Name: "dry-run", Usage: "Parse and verify without writing to PostgreSQL"},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					opts := eglink.Options{
						SrcDir:         cmd.String("src"),
						SourceCommit:   cmd.String("source-commit"),
						ManifestSHA256: cmd.String("manifest-sha256"),
						RetrievedAt:    cmd.String("retrieved-at"),
					}
					if cmd.Bool("dry-run") {
						_, rep, err := eglink.Load(opts)
						if err != nil {
							return err
						}
						return dumpJSON(rep)
					}
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					rep, err := eglink.ImportToPG(ctx, pool, opts)
					if err != nil {
						return err
					}
					return dumpJSON(rep)
				},
			},
			{
				Name:  "import-cjber",
				Usage: "Import pinned CJBEr Lua annotations straight to PostgreSQL",
				Flags: []cli.Flag{
					dsnFlag(),
					&cli.StringFlag{Name: "src-dir", Value: cjber.DefaultSrcDir, Usage: "CJBEr clones directory"},
					&cli.StringFlag{Name: "retrieved-at", Usage: "RFC3339 UTC timestamp"},
					&cli.BoolFlag{Name: "dry-run", Usage: "Parse and verify without writing to PostgreSQL"},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					opts := cjber.Options{
						SrcDir:      cmd.String("src-dir"),
						RetrievedAt: cmd.String("retrieved-at"),
					}
					if cmd.Bool("dry-run") {
						_, rep, err := cjber.Load(opts)
						if err != nil {
							return err
						}
						return dumpJSON(rep)
					}
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					rep, err := cjber.ImportToPG(ctx, pool, opts)
					if err != nil {
						return err
					}
					return dumpJSON(rep)
				},
			},
			{
				Name:  "import-foreverdb",
				Usage: "Import pinned ForeverDB addon forever.json.gz straight to PostgreSQL",
				Flags: []cli.Flag{
					dsnFlag(),
					&cli.StringFlag{Name: "src", Value: foreverdb.DefaultSrc, Usage: "Path to forever.json.gz"},
					&cli.StringFlag{Name: "source-commit", Usage: "Override ForeverDB commit"},
					&cli.StringFlag{Name: "expected-sha256", Usage: "Override expected sha256 (or 'skip')"},
					&cli.StringFlag{Name: "retrieved-at", Usage: "RFC3339 UTC timestamp"},
					&cli.BoolFlag{Name: "dry-run", Usage: "Parse and verify without writing to PostgreSQL"},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					opts := foreverdb.Options{
						SrcPath:        cmd.String("src"),
						SourceCommit:   cmd.String("source-commit"),
						ExpectedSHA256: cmd.String("expected-sha256"),
						RetrievedAt:    cmd.String("retrieved-at"),
					}
					if cmd.Bool("dry-run") {
						_, rep, err := foreverdb.Load(opts)
						if err != nil {
							return err
						}
						return dumpJSON(rep)
					}
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					rep, err := foreverdb.ImportToPG(ctx, pool, opts)
					if err != nil {
						return err
					}
					return dumpJSON(rep)
				},
			},
			{
				Name:  "import-blizzardapi",
				Usage: "Import Blizzard API static sets (build-guarded net/http) straight to PostgreSQL",
				Flags: []cli.Flag{
					dsnFlag(),
					&cli.StringFlag{Name: "cache-dir", Required: true, Usage: "Private response cache directory"},
					&cli.Float64Flag{Name: "rps", Value: blizzardapi.DefaultRPS, Usage: "Max requests per second"},
					&cli.StringFlag{Name: "retrieved-at", Usage: "RFC3339 UTC timestamp"},
					&cli.BoolFlag{Name: "skip-guard", Usage: "Skip live guard probe (offline cache replay)"},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					rep, err := blizzardapi.ImportToPG(ctx, pool, blizzardapi.Options{
						CacheDir:    cmd.String("cache-dir"),
						RPS:         cmd.Float64("rps"),
						RetrievedAt: cmd.String("retrieved-at"),
						SkipGuard:   cmd.Bool("skip-guard"),
					})
					if err != nil {
						return err
					}
					return dumpJSON(rep)
				},
			},
			{
				Name:  "oracle",
				Usage: "Oracle v2 synthesis commands",
				Commands: []*cli.Command{
					{
						Name:  "build",
						Usage: "Run full Go cookbook (pinned sources -> Go importers -> synthesis -> PG)",
						Flags: []cli.Flag{
							dsnFlag(),
							&cli.StringFlag{Name: "client", Value: client.DefaultClientDB, Usage: "Pinned client export SQLite (read-only)"},
							&cli.StringFlag{Name: "questie-dir", Value: "/home/ian/notthott-data/questiedb-clean-5a68449a377a", Usage: "Pinned QuestieDB checkout"},
							&cli.StringFlag{Name: "polestar-dir", Value: polestar.DefaultPackageDir, Usage: "Pinned Polestar package directory"},
							&cli.StringFlag{Name: "eglink-dir", Value: eglink.DefaultSrcDir, Usage: "Pinned EG Link snapshot directory"},
							&cli.StringFlag{Name: "cjber-dir", Value: cjber.DefaultSrcDir, Usage: "Pinned CJBEr clones directory"},
							&cli.StringFlag{Name: "foreverfraddons-db", Value: oracle.DefaultForeverFraddonsDB, Usage: "Pinned foreverfraddons/forever-db trainer sqlite (sha256-pinned)"},
							&cli.StringFlag{Name: "foreverfraddons-prank", Value: oracle.DefaultForeverFraddonsPrank, Usage: "Pinned foreverfraddons/forever-db prank profession-rank trainer JSON (sha256-pinned)"},
							&cli.StringFlag{Name: "rare-artifact", Value: oracle.DefaultRareArtifact, Usage: "Pinned ForeverDB rare annotation artifact (forever.json.gz)"},
							&cli.StringFlag{Name: "target-build", Value: oracle.DefaultTargetBuild, Usage: "Target build recorded on statements"},
							&cli.StringFlag{Name: "retrieved-at", Usage: "RFC3339 UTC timestamp"},
							&cli.StringFlag{Name: "zone-anchors", Value: oracle.DefaultZoneAnchorsPath, Usage: "Forever reference zone level anchors JSON (read-only, optional)"},
						},
						Action: func(ctx context.Context, cmd *cli.Command) error {
							pool, err := openPool(ctx, cmd.String("dsn"))
							if err != nil {
								return err
							}
							defer pool.Close()
							rep, err := oracle.BuildToPG(ctx, pool, oracle.Options{
								ClientDB:             cmd.String("client"),
								QuestieDir:           cmd.String("questie-dir"),
								PolestarDir:          cmd.String("polestar-dir"),
								EGLinkDir:            cmd.String("eglink-dir"),
								CJBErDir:             cmd.String("cjber-dir"),
								ForeverFraddonsDB:    cmd.String("foreverfraddons-db"),
								ForeverFraddonsPrank: cmd.String("foreverfraddons-prank"),
								RareArtifact:         cmd.String("rare-artifact"),
								TargetBuild:          cmd.String("target-build"),
								RetrievedAt:          cmd.String("retrieved-at"),
								ZoneAnchorsPath:      cmd.String("zone-anchors"),
							})
							if err != nil {
								return err
							}
							return dumpJSON(rep)
						},
					},
				},
			},
			{
				Name:  "oracle2load",
				Usage: "Load a staging SQLite database into PostgreSQL",
				Flags: []cli.Flag{
					dsnFlag(),
					&cli.StringFlag{Name: "from", Required: true, Usage: "Path to staging SQLite file"},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					stats, err := oracle2.LoadFromSQLite(ctx, pool, cmd.String("from"))
					if err != nil {
						return err
					}
					return dumpJSON(stats)
				},
			},
			{
				Name:  "reprohash",
				Usage: "Compute deterministic SHA-256 content-hash over PG statements/qualifiers/entities",
				Flags: []cli.Flag{dsnFlag()},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					res, err := oracle2.ComputeReproHash(ctx, pool)
					if err != nil {
						return err
					}
					return dumpJSON(res)
				},
			},
			{
				Name:  "manifest",
				Usage: "Print canonical manifest from PostgreSQL (counts, layers, target_build, reprohash)",
				Flags: []cli.Flag{dsnFlag()},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					pool, err := openPool(ctx, cmd.String("dsn"))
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

					return dumpJSON(map[string]any{
						"target_build": targetBuild,
						"reprohash":    rh.ReproHash,
						"statements":   rh.Statements,
						"qualifiers":   rh.Qualifiers,
						"entities":     rh.Entities,
						"kinds":        kinds,
					})
				},
			},
			{
				Name:      "item",
				Usage:     "Read one item by ID from PostgreSQL",
				ArgsUsage: "<id>",
				Flags:     []cli.Flag{dsnFlag()},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() < 1 {
						return fmt.Errorf("item id required")
					}
					id, err := strconv.ParseInt(cmd.Args().First(), 10, 64)
					if err != nil {
						return fmt.Errorf("invalid item id: %w", err)
					}
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					rows, err := oracle2.QueryFieldProvenance(ctx, pool, "item", strconv.FormatInt(id, 10))
					if err != nil {
						return err
					}
					avail := "available"
					if len(rows) == 0 {
						avail = "not_available"
					}
					return dumpJSON(map[string]any{
						"kind":         "item",
						"id":           id,
						"availability": avail,
						"fields":       rows,
					})
				},
			},
			{
				Name:      "spell",
				Usage:     "Read one spell by ID from PostgreSQL",
				ArgsUsage: "<id>",
				Flags:     []cli.Flag{dsnFlag()},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() < 1 {
						return fmt.Errorf("spell id required")
					}
					id, err := strconv.ParseInt(cmd.Args().First(), 10, 64)
					if err != nil {
						return fmt.Errorf("invalid spell id: %w", err)
					}
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					rows, err := oracle2.QueryFieldProvenance(ctx, pool, "spell", strconv.FormatInt(id, 10))
					if err != nil {
						return err
					}
					avail := "available"
					if len(rows) == 0 {
						avail = "not_available"
					}
					return dumpJSON(map[string]any{
						"kind":         "spell",
						"id":           id,
						"availability": avail,
						"fields":       rows,
					})
				},
			},
			{
				Name:      "ask",
				Usage:     "Ask a deterministic question against PostgreSQL",
				ArgsUsage: "<query>",
				Flags:     []cli.Flag{dsnFlag()},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() < 1 {
						return fmt.Errorf("query required")
					}
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					res := askengine.Ask(ctx, askengine.NewOracle2Store(pool), cmd.Args().First(), nil)
					return dumpJSON(res)
				},
			},
			{
				Name:      "search",
				Usage:     "Run tiered pg_trgm search against PostgreSQL",
				ArgsUsage: "<query>",
				Flags: []cli.Flag{
					dsnFlag(),
					&cli.StringFlag{Name: "kind", Usage: "Filter by kind"},
					&cli.IntFlag{Name: "limit", Value: 20, Usage: "Result limit"},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					if cmd.Args().Len() < 1 {
						return fmt.Errorf("query required")
					}
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					res, err := oracle2.SearchEntities(ctx, pool, cmd.Args().First(), cmd.String("kind"), int(cmd.Int("limit")))
					if err != nil {
						return err
					}
					return dumpJSON(res)
				},
			},
			{
				Name:  "gaps",
				Usage: "List statement-model kind coverage gaps (pending D7)",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: "status", Usage: "Filter by status"},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					gaps := []map[string]string{
						{"id": "D7-kinds", "status": "pending_owner", "detail": "Statement model covers 6 kinds (item, npc, object, quest, item_source, zone_level); 7 omnibar kinds (spell, vendor, zone, faction, reputation, item_set, dungeon) pending D7."},
					}
					if f := cmd.String("status"); f != "" {
						var filtered []map[string]string
						for _, g := range gaps {
							if g["status"] == f {
								filtered = append(filtered, g)
							}
						}
						gaps = filtered
					}
					return dumpJSON(gaps)
				},
			},
			cookbookCommand(),
		},
	}
}

func main() {
	if err := buildApp().Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
