// Package pgoraclecheck implements a read-only, pure-SELECT PostgreSQL oracle
// integrity and rock-solid gate. Every query runs inside an explicit READ ONLY
// transaction with SET LOCAL statement_timeout; no table, sequence, or data is
// ever created or modified.
package pgoraclecheck

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	SeverityError = "error"
	SeverityWarn  = "warn"

	StatusPass   = "PASS"
	StatusDefect = "DEFECT"
	StatusWarn   = "WARN"
	StatusError  = "ERROR"
	StatusSkip   = "SKIP"

	DefaultPinFile = "/home/ian/notthott-serve/canon-reprohash"
	MaxSamples     = 10
)

var hex64Re = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Options configures a pgoraclecheck run.
type Options struct {
	ExpectReproHash  string
	PinFile          string
	StatementTimeout time.Duration
	Sample           int
	Strict           bool
}

// CheckResult is the uniform JSON record for one gate check.
type CheckResult struct {
	ID             string           `json:"id"`
	Severity       string           `json:"severity"`
	Status         string           `json:"status"`
	QueryTimeMS    float64          `json:"query_time_ms"`
	OffendingCount int64            `json:"offending_count"`
	TotalChecked   int64            `json:"total_checked"`
	MaxAllowed     int64            `json:"max_allowed"`
	Error          string           `json:"error,omitempty"`
	Samples        []map[string]any `json:"samples"`
	Metrics        map[string]any   `json:"metrics,omitempty"`
}

// ReportSummary aggregates check statuses.
type ReportSummary struct {
	Total    int `json:"total"`
	Pass     int `json:"pass"`
	Defect   int `json:"defect"`
	Warn     int `json:"warn"`
	Error    int `json:"error"`
	Skip     int `json:"skip"`
	ExitCode int `json:"exit_code"`
}

// Report is the machine-readable JSON report.
type Report struct {
	SchemaVersion int               `json:"schema_version"`
	Mode          string            `json:"mode"`
	Strict        bool              `json:"strict"`
	Database      string            `json:"database"`
	StartedAt     string            `json:"started_at"`
	DurationMS    float64           `json:"duration_ms"`
	Checks        []CheckResult     `json:"checks"`
	Predicates    map[string]string `json:"predicates"`
	Summary       ReportSummary     `json:"summary"`
}

func newCheck(id, severity, predicate string) CheckResult {
	c := CheckResult{
		ID:         id,
		Severity:   severity,
		Status:     StatusPass,
		MaxAllowed: 0,
		Samples:    []map[string]any{},
		Metrics:    map[string]any{"predicate": predicate},
	}
	return c
}

// addSample appends s to c.Samples keeping at most MaxSamples entries while
// leaving c.OffendingCount untouched (true total).
func (c *CheckResult) addSample(s map[string]any) {
	if len(c.Samples) < MaxSamples {
		c.Samples = append(c.Samples, s)
	}
}

// finish finalizes status from OffendingCount/MaxAllowed/Error, except when the
// check already has an explicit terminal status such as SKIP.
func (c *CheckResult) finish() {
	if c.Metrics == nil {
		c.Metrics = map[string]any{}
	}
	if c.Samples == nil {
		c.Samples = []map[string]any{}
	}
	if c.Error != "" || c.Status == StatusError {
		c.Status = StatusError
		if c.Error == "" {
			c.Error = "check failed"
		}
		return
	}
	if c.Status == StatusSkip {
		return
	}
	if c.OffendingCount > c.MaxAllowed {
		if c.Severity == SeverityWarn {
			c.Status = StatusWarn
		} else {
			c.Status = StatusDefect
		}
	} else {
		c.Status = StatusPass
	}
}

// ExitCode computes the CLI exit code for completed check results.
// Baseline: 1 iff any check has status ERROR; otherwise 0 (DEFECT/WARN/SKIP pass
// baseline measurement runs).
// Strict: 0 only if no check has status ERROR (on ANY severity) and every
// severity="error" check has status PASS (so DEFECT and SKIP both fail strict).
// WARN status on warn-severity rules never fails strict.
func ExitCode(results []CheckResult, strict bool) int {
	for _, r := range results {
		if r.Status == StatusError {
			return 1
		}
		if strict && r.Severity == SeverityError && r.Status != StatusPass {
			return 1
		}
	}
	return 0
}

// ResolvePin returns the expected 64-hex pin and its source ("flag", "file", or
// "" when none configured). Missing pin file is not an error: pin is "" and the
// reprohash_pin check reports SKIP (which --strict fails and baseline reports).
func ResolvePin(expectFlag, pinFile string) (pin, source string, err error) {
	if s := strings.TrimSpace(expectFlag); s != "" {
		s = strings.ToLower(s)
		if !hex64Re.MatchString(s) {
			return "", "", fmt.Errorf("--expect-reprohash must be 64 lowercase hex characters (got length %d)", len(s))
		}
		return s, "flag", nil
	}
	if pinFile == "" {
		pinFile = DefaultPinFile
	}
	b, rerr := os.ReadFile(pinFile)
	if rerr != nil {
		if errors.Is(rerr, os.ErrNotExist) {
			return "", "", nil
		}
		return "", "", fmt.Errorf("read pin file %s: %w", pinFile, rerr)
	}
	s := strings.ToLower(strings.TrimSpace(string(b)))
	if !hex64Re.MatchString(s) {
		return "", "", fmt.Errorf("pin file %s does not contain a 64-hex pin", pinFile)
	}
	return s, "file", nil
}

// withReadOnlyTx runs fn inside BEGIN READ ONLY with SET LOCAL statement_timeout.
// The transaction is always rolled back (pure SELECT leaves nothing to commit)
// so SET LOCAL auto-resets and no lock/state leaks into pooled sessions.
func withReadOnlyTx(ctx context.Context, pool *pgxpool.Pool, timeout time.Duration, fn func(tx pgx.Tx) error) error {
	ms := timeout.Milliseconds()
	if ms < 1 {
		ms = 1
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, fmt.Sprintf("SET LOCAL statement_timeout = %d", ms)); err != nil {
		return fmt.Errorf("SET LOCAL statement_timeout: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Rollback(ctx); err != nil {
		return fmt.Errorf("rollback read-only tx: %w", err)
	}
	return nil
}

func (c *CheckResult) failErr(err error) {
	c.Error = err.Error()
	c.Status = StatusError
}
