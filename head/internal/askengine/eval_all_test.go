package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// TestAskEvalAll302Live runs every eval row with no skips against the live
// PostgreSQL store. It is the strict gate: all 323 rows must pass.
func TestAskEvalAll302Live(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set; skipping live PG ask eval")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect pg: %v", err)
	}
	defer pool.Close()

	rows := loadAllEvalRows(t)
	store := NewOracle2Store(pool)

	var session *SessionState
	var pass, fail int
	var failures []string
	for _, row := range rows {
		if row.Reset == "1" {
			session = &SessionState{Version: 1}
		} else if row.Setup != "" {
			var s SessionState
			if err := json.Unmarshal([]byte(row.Setup), &s); err == nil {
				session = &s
			}
		} else if row.Chain != "1" {
			session = nil
		}

		resp := Ask(ctx, store, row.Query, session)
		if row.Chain == "1" || row.Reset == "1" || row.Setup != "" {
			session = resp.Session
		}

		if f := checkEvalRow(row, resp); len(f) == 0 {
			pass++
		} else {
			fail++
			failures = append(failures, fmt.Sprintf("%s:%d %q -> %s", row.File, row.RowNum, row.Query, strings.Join(f, "; ")))
		}
	}

	sort.Strings(failures)
	t.Logf("ASK EVAL ALL %d LIVE PG: total=%d pass=%d fail=%d", len(rows), len(rows), pass, fail)
	for _, f := range failures {
		t.Logf("FAIL: %s", f)
	}
	if fail > 0 {
		t.Fatalf("%d/%d live PG all-row eval rows failed", fail, len(rows))
	}
}
