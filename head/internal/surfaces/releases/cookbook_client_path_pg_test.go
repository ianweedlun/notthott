package releases

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCookbookClientPathFromPG(t *testing.T) {
	dsn := os.Getenv("RELEASES_COOKBOOK_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("RELEASES_COOKBOOK_TEST_PG_DSN unset")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	defer pool.Close()

	const originKey = "client-db2-map"
	regTag, err := pool.Exec(ctx, `INSERT INTO public.source_registry (origin_key, origin_family, name, license_spdx, attribution_text, repo_url, trust_tier, notes) VALUES ($1, 'client-db2', 'Client DB2 Map names', 'LicenseRef-ClientDB2', 'Blizzard client data', '', 'client_verified', '') ON CONFLICT (origin_key) DO NOTHING`, originKey)
	if err != nil {
		t.Fatalf("insert source_registry fixture: %v", err)
	}
	ownRegistry := regTag.RowsAffected() == 1

	token := fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
	sum := sha256.Sum256([]byte(token))
	testFilePath := fmt.Sprintf("/tmp/amy-test-client-%d.sqlite", time.Now().UnixNano())
	var snapshotID int64
	if err := pool.QueryRow(ctx, `INSERT INTO public.source_snapshots (origin_key, source_commit, client_build, file_path, file_sha256, parser_version, row_count) VALUES ($1, '', '1.60.1.71619', $2, $3, 'test', 1) RETURNING snapshot_id`, originKey, testFilePath, hex.EncodeToString(sum[:])).Scan(&snapshotID); err != nil {
		t.Fatalf("insert source_snapshots fixture: %v", err)
	}
	defer func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer ccancel()
		ct, err := pool.Exec(cctx, `DELETE FROM public.source_snapshots WHERE snapshot_id = $1`, snapshotID)
		if err != nil {
			t.Errorf("cleanup fixture snapshot: %v", err)
			return
		}
		if ct.RowsAffected() != 1 {
			t.Errorf("cleanup fixture snapshot deleted %d rows, want 1", ct.RowsAffected())
		}
		if ownRegistry {
			ct, err := pool.Exec(cctx, `DELETE FROM public.source_registry WHERE origin_key = $1`, originKey)
			if err != nil {
				t.Errorf("cleanup fixture registry: %v", err)
				return
			}
			if ct.RowsAffected() != 1 {
				t.Errorf("cleanup fixture registry deleted %d rows, want 1", ct.RowsAffected())
			}
		}
	}()

	t.Setenv("NOTTHOTT_RELEASE_INDEX", "")
	reqCtx := platform.WithPool(ctx, pool)
	reqCtx = WithQuerier(reqCtx, stubQuerier{reproErr: errors.New("stub repro unavailable")})
	req := httptest.NewRequest(http.MethodGet, "/data-releases/cookbook", nil).WithContext(reqCtx)
	rec := httptest.NewRecorder()
	handleCookbook(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /data-releases/cookbook status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "--client "+testFilePath+" ") {
		t.Errorf("cookbook body does not contain PG-provided client path %q", "--client "+testFilePath+" ")
	}
}
