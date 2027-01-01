package main

import (
	"context"
	"fmt"

	"github.com/ianweedlun/notthott/head/internal/cookbook"
	"github.com/urfave/cli/v3"
)

func cookbookCommand() *cli.Command {
	return &cli.Command{
		Name:  "cookbook",
		Usage: "Vault-to-Ledger cookbooks (pure PG recipes over source_records)",
		Commands: []*cli.Command{
			{
				Name:  "run",
				Usage: "Run dictionary cookbooks from Vault rows (dry-run unless --apply)",
				Flags: []cli.Flag{
					dsnFlag(),
					&cli.StringFlag{Name: "recipes", Value: cookbook.DefaultRecipeList(), Usage: "Comma list of recipe aliases or keys"},
					&cli.BoolFlag{Name: "apply", Usage: "Write Ledger assertions and cookbook_runs rows (one transaction per recipe)"},
					&cli.StringFlag{Name: "code-sha", Sources: cli.EnvVars("NOTTHOTT_CODE_SHA"), Usage: "Code SHA recorded on cookbook_runs rows"},
				},
				Action: func(ctx context.Context, cmd *cli.Command) error {
					pool, err := openPool(ctx, cmd.String("dsn"))
					if err != nil {
						return err
					}
					defer pool.Close()
					results, err := cookbook.Run(ctx, pool, cookbook.RunOptions{
						Recipes: []string{cmd.String("recipes")},
						Apply:   cmd.Bool("apply"),
						CodeSHA: cmd.String("code-sha"),
					})
					if err != nil {
						return fmt.Errorf("cookbook run: %w", err)
					}
					return dumpJSON(results)
				},
			},
			cookbookIngestCommand(),
			wave2IngestCommand(),
			wave2RunCommand(),
		},
	}
}
