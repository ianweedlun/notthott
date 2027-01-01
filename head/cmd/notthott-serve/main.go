package main

import (
	"context"
	"log"
	"os"

	"github.com/ianweedlun/notthott/head/internal/runtimecmd"
	"github.com/urfave/cli/v3"
)

func buildApp() *cli.Command {
	return &cli.Command{
		Name:           "notthott-serve",
		Usage:          "Notthott lean PG runtime server (serve, ask, reprohash, manifest)",
		DefaultCommand: "serve",
		Commands: []*cli.Command{
			runtimecmd.ServeCommand(),
			runtimecmd.AskCommand(),
			runtimecmd.ReprohashCommand(),
			runtimecmd.ManifestCommand(),
		},
	}
}

func main() {
	if err := buildApp().Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
