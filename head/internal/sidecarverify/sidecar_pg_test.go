package sidecarverify

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestPGIntegrationWave2SidecarVerifier runs only when SIDECARVERIFY_TEST_DSN
// is set (never in CI). The target DB must already contain the Wave 2
// sidecar tables and Vault rows.
func TestPGIntegrationWave2SidecarVerifier(t *testing.T) {
	dsn := os.Getenv("SIDECARVERIFY_TEST_DSN")
	if dsn == "" {
		t.Skip("SIDECARVERIFY_TEST_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	report, err := CheckWave2(ctx, pool)
	if err != nil {
		t.Fatalf("CheckWave2: %v", err)
	}
	if len(report.TablesChecked) != 5 {
		t.Fatalf("tables_checked = %v, want 5 tables", report.TablesChecked)
	}
	if len(report.PerTable) != 7 {
		t.Fatalf("per_table len = %d, want 7", len(report.PerTable))
	}
	if report.HasViolations() {
		t.Fatalf("expected clean seeded DB, got report %+v", report)
	}
}
