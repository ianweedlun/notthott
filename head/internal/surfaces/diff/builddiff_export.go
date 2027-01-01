package diff

import (
	"context"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

// BuildDiffSummary is the exported read-only result of the build-pair
// comparison shared with /api/v1/diff?mode=build. It is an alias of the exact
// internal result struct produced for the HTML /diff?mode=build page so callers
// outside this package cannot drift from the HTML data model.
type BuildDiffSummary = buildDiffResult

// LoadBuildDiffSummaryWithPool loads the build-pair summary from the
// preloaded PG pg_build_diff_* sidecars using the given pool.
func LoadBuildDiffSummaryWithPool(ctx context.Context, pool *pgxpool.Pool) *BuildDiffSummary {
	return loadBuildDiffSummaryFromPG(ctx, pool)
}

// LoadBuildDiffSummary is the legacy wrapper using the process-default pool.
func LoadBuildDiffSummary() *BuildDiffSummary {
	return LoadBuildDiffSummaryWithPool(context.Background(), platform.DefaultPool())
}
