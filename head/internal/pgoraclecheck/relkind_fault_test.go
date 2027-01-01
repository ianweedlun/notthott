package pgoraclecheck

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5"
)

// TestRelkindLookupFaultInjection covers the exact amy refusal #1 defect:
// non-ErrNoRows errors on the relkind lookup must propagate so the check is
// status="ERROR" and exits non-zero in BOTH baseline and strict modes, while
// pgx.ErrNoRows (relation absent) maps to DEFECT (baseline 0, strict non-zero).
// Runs hermetically (no PGORACLECHECK_TEST_ADMIN_DSN or NOTTHOTT_DSN needed).
func TestRelkindLookupFaultInjection(t *testing.T) {
	orig := lookupMatRelkind
	defer func() { lookupMatRelkind = orig }()

	cases := []struct {
		name       string
		injectErr  error
		wantStatus string
		wantBaseRC int // 0 = exit 0 expected, 1 = non-zero expected
		wantStrRC  int
	}{
		{"permission denied", errors.New("permission denied"), StatusError, 1, 1},
		{"statement timeout / deadline", context.DeadlineExceeded, StatusError, 1, 1},
		{"wrapped deadline error", fmt.Errorf("relkind query: %w", context.DeadlineExceeded), StatusError, 1, 1},
		{"relation absent ErrNoRows", pgx.ErrNoRows, StatusDefect, 0, 1},
		{"wrapped ErrNoRows", fmt.Errorf("relkind query: %w", pgx.ErrNoRows), StatusDefect, 0, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lookupMatRelkind = func(ctx context.Context, tx pgx.Tx) (*string, error) {
				return nil, tc.injectErr
			}
			c, err := runMatParityCheck(context.Background(), Options{Sample: 10}, func(fn func(pgx.Tx) error) error {
				// tx is never touched when lookupMatRelkind returns an error.
				return fn(nil)
			})
			// Mirror Run's add() error-to-status recording.
			if err != nil {
				c.failErr(err)
			}
			c.finish()

			if c.Status != tc.wantStatus {
				t.Fatalf("status = %s (err=%v, msg=%q), want %s", c.Status, err, c.Error, tc.wantStatus)
			}
			baseRC := ExitCode([]CheckResult{c}, false)
			strictRC := ExitCode([]CheckResult{c}, true)
			if (baseRC != 0) != (tc.wantBaseRC != 0) {
				t.Errorf("baseline exit = %d, want non-zero=%v (status %s)", baseRC, tc.wantBaseRC != 0, c.Status)
			}
			if (strictRC != 0) != (tc.wantStrRC != 0) {
				t.Errorf("strict exit = %d, want non-zero=%v (status %s)", strictRC, tc.wantStrRC != 0, c.Status)
			}
			if tc.wantStatus == StatusDefect {
				if c.OffendingCount != 1 || c.Metrics["relkind"] != "MISSING" {
					t.Errorf("ErrNoRows must record MISSING defect (offending=%d, relkind=%v)", c.OffendingCount, c.Metrics["relkind"])
				}
				if err == nil {
					// Expected: ErrNoRows is the ONLY error swallowed into DEFECT.
				}
			} else if err == nil || c.Error == "" {
				t.Errorf("ERROR status must carry a non-empty error message (err=%v, c.Error=%q)", err, c.Error)
			}
		})
	}
}

// TestNoPoolQueriesOutsideReadOnlyTx statically asserts that checks.go never
// calls pool.Query/QueryRow/Exec directly (the old best-effort current_database()
// lookup is gone; report.Database comes from pool.Config() without a query).
func TestNoPoolQueriesOutsideReadOnlyTx(t *testing.T) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join("checks.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if ok && id.Name == "pool" {
			switch sel.Sel.Name {
			case "Query", "QueryRow", "Exec":
				t.Errorf("direct pool.%s call outside withReadOnlyTx at %v", sel.Sel.Name, fset.Position(call.Pos()))
			}
		}
		return true
	})
}
