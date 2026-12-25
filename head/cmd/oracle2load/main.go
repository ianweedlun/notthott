package main

import (
	"context"
	"encoding/json"
	"flag"
	"log"
	"os"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
)

func main() {
	src := flag.String("from", "", "Path to staging SQLite file (e.g. oracle-v1.4.sqlite)")
	dsn := flag.String("dsn", platform.DefaultDSN(), "PostgreSQL connection string (or set NOTTHOTT_DSN / DATABASE_URL)")
	flag.Parse()

	if *src == "" || *dsn == "" {
		log.Fatal("--from and --dsn (or NOTTHOTT_DSN / DATABASE_URL) are required")
	}

	ctx := context.Background()
	pool, err := platform.OpenPool(ctx, *dsn)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	stats, err := oracle2.LoadFromSQLite(ctx, pool, *src)
	if err != nil {
		log.Fatalf("oracle2load: %v", err)
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(stats); err != nil {
		log.Fatalf("encode stats: %v", err)
	}
}
