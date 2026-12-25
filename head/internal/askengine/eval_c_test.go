package askengine

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAskEvalKindsCLivePG(t *testing.T) {
	dsn := os.Getenv("NOTTHOTT_DSN")
	if dsn == "" {
		t.Skip("NOTTHOTT_DSN not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("pgxpool.New: %v", err)
	}
	defer pool.Close()

	rows := loadAllEvalRows(t)
	store := NewOracle2Store(pool)

	var session *SessionState
	var totalPass, cTotal, cPass, cFail int
	var cFailures []string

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

		rowFails := checkEvalRow(row, resp)
		if len(rowFails) == 0 {
			totalPass++
		}

		if row.Intent == "dungeon.level" || row.Intent == "vendors.sold_by" {
			cTotal++
			if len(rowFails) == 0 {
				cPass++
			} else {
				cFail++
				cFailures = append(cFailures, fmt.Sprintf("%s:%d %q -> %s", row.File, row.RowNum, row.Query, strings.Join(rowFails, "; ")))
			}
		}
	}

	t.Logf("ASK EVAL KINDS_C LIVE PG: overall_pass=%d/%d kinds_c_pass=%d/%d", totalPass, len(rows), cPass, cTotal)
	if cFail > 0 {
		for _, f := range cFailures {
			t.Logf("FAIL: %s", f)
		}
		t.Fatalf("%d/%d kinds_c eval rows failed", cFail, cTotal)
	}
}
