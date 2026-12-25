package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

func main() {
	dsn := flag.String("dsn", platform.DefaultDSN(), "PostgreSQL connection string (or set NOTTHOTT_DSN / DATABASE_URL)")
	flag.Parse()

	if *dsn == "" {
		log.Fatal("-dsn or NOTTHOTT_DSN / DATABASE_URL is required")
	}

	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, *dsn)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	res, err := oracle2.ComputeReproHash(ctx, pool)
	if err != nil {
		log.Fatalf("compute reprohash: %v", err)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(res); err != nil {
		fmt.Fprintf(os.Stderr, "encode json: %v\n", err)
		os.Exit(1)
	}
}
