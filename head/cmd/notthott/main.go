package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/ask"
	"github.com/ianweedlun/notthott/head/internal/surfaces/debug"
	"github.com/ianweedlun/notthott/head/internal/surfaces/home"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
	"github.com/ianweedlun/notthott/head/internal/surfaces/search"
)

func main() {
	dsn := flag.String("dsn", platform.DefaultDSN(), "PostgreSQL connection string (or set NOTTHOTT_DSN / DATABASE_URL)")
	addr := flag.String("addr", ":8124", "HTTP listen address")
	iconsDir := flag.String("icons-dir", "/home/ian/notthott-icons", "Directory containing <icon_id>.png icon sidecars")
	flag.Parse()

	if *dsn == "" {
		log.Fatal("-dsn or NOTTHOTT_DSN / DATABASE_URL is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := platform.OpenPool(ctx, *dsn)
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	router := platform.NewRouter(
		pool,
		platform.IconsRoutes(*iconsDir),
		debug.Routes(),
		home.Routes(),
		records.Routes(),
		search.Routes(),
		ask.Routes(),
	)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("notthott head listening on %s", *addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("listen: %v", err)
	}
}
