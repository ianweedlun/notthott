package main

import (
	"context"
	"fmt"

	"github.com/ianweedlun/notthott/head/internal/pgsidecar"
	"github.com/urfave/cli/v3"
)

func wave2RunCommand() *cli.Command {
	return &cli.Command{
		Name:  "wave2-run",
		Usage: "Project Vault source_records into PG sidecar tables (dry-run unless --apply)",
		Flags: []cli.Flag{
			dsnFlag(),
			&cli.BoolFlag{Name: "apply", Usage: "Write sidecar rows and pg_wave2_runs audit rows"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			pool, err := openPool(ctx, cmd.String("dsn"))
			if err != nil {
				return err
			}
			defer pool.Close()
			results, err := pgsidecar.RunRecipes(ctx, pool, pgsidecar.RunOptions{Apply: cmd.Bool("apply")})
			if err != nil {
				return fmt.Errorf("wave2-run: %w", err)
			}
			return dumpJSON(results)
		},
	}
}
