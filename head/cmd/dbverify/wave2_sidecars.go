package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/ianweedlun/notthott/head/internal/sidecarverify"
	"github.com/jackc/pgx/v5/pgxpool"
)

// runWave2Sidecars prints one clean JSON report to out and returns an error
// (non-zero exit in main) when the report has any violation. The DSN is
// never printed.
func runWave2Sidecars(ctx context.Context, pool *pgxpool.Pool, out io.Writer) error {
	report, err := sidecarverify.CheckWave2(ctx, pool)
	if err != nil {
		return fmt.Errorf("wave2 sidecars: %w", err)
	}
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(report); err != nil {
		return fmt.Errorf("wave2 sidecars: encode report: %w", err)
	}
	if report.HasViolations() {
		return fmt.Errorf("wave2 sidecar violations detected: missing_snapshot_refs=%d origin_key_mismatches=%d unregistered_origins=%d vault_bad_sha256=%d payload_value_mismatches=%d key_mismatch_count=%d",
			report.SidecarMissingSnapshotRefs, report.SidecarOriginKeyMismatches, report.SidecarUnregisteredOrigins,
			report.VaultBadSHA256, report.PayloadValueMismatches, report.KeyMismatchCount)
	}
	return nil
}
