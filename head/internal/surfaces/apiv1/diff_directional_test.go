package apiv1

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/diff"
	"github.com/jackc/pgx/v5/pgxpool"
)

// directionalTestPool opens the isolated test PG seeded with the real
// pg_build_diff_* sidecars (origin build-diff-71542-vs-71619).
func directionalTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("BUILDDIFF_TEST_PG_DSN")
	if dsn == "" {
		t.Skip("BUILDDIFF_TEST_PG_DSN not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("open BUILDDIFF_TEST_PG_DSN pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func rawDirectionalGetPool(t *testing.T, pool *pgxpool.Pool, path string) (int, []byte) {
	t.Helper()
	h := platform.NewRouter(pool, Routes())
	req := httptest.NewRequest(http.MethodGet, path, nil)
	ctx := WithStore(req.Context(), newFixtureStore())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(ctx))
	return rec.Code, rec.Body.Bytes()
}

func rawDirectionalGetNoPool(t *testing.T, path string) (int, []byte) {
	t.Helper()
	h := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, path, nil)
	ctx := WithStore(req.Context(), newFixtureStore())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(ctx))
	return rec.Code, rec.Body.Bytes()
}

func TestDiffDirectionalAPIContractAndDefaultParity(t *testing.T) {
	pool := directionalTestPool(t)

	for _, p := range []string{"/api/v1/diff?mode=build", "/api/v1/diff", "/api/v1/diff?view="} {
		c1, b1 := rawDirectionalGetPool(t, pool, p)
		sep := "?"
		if bytes.Contains([]byte(p), []byte("?")) {
			sep = "&"
		}
		c2, b2 := rawDirectionalGetPool(t, pool, p+sep+"view=")
		if c1 != c2 || !bytes.Equal(b1, b2) {
			t.Fatalf("empty view changed response for %s: %d vs %d (%d vs %d bytes)", p, c1, c2, len(b1), len(b2))
		}
	}

	// Opt-in directional JSON: view=directional without mode implies mode=build.
	cImplicit, bImplicit := rawDirectionalGetPool(t, pool, "/api/v1/diff?view=directional")
	if cImplicit != 200 {
		t.Fatalf("view=directional (no mode) status = %d, body %s", cImplicit, bImplicit)
	}
	cBuild, bBuild := rawDirectionalGetPool(t, pool, "/api/v1/diff?mode=build&view=directional")
	if cBuild != 200 || !bytes.Equal(bBuild, bImplicit) {
		t.Fatalf("mode=build&view=directional mismatch with implicit build: %d (%d bytes)", cBuild, len(bBuild))
	}

	var body map[string]any
	if err := json.Unmarshal(bBuild, &body); err != nil {
		t.Fatalf("decode directional body: %v", err)
	}
	spec := loadSpecDoc()
	sumSchema := spec["components"].(map[string]any)["schemas"].(map[string]any)["DiffDirectionalSummary"]
	if err := schemaVal.validate(body, sumSchema); err != nil {
		t.Fatalf("directional body fails DiffDirectionalSummary schema: %v", err)
	}
	// Also validates against the /api/v1/diff 200 oneOf exactly once.
	opSchema := spec["paths"].(map[string]any)["/api/v1/diff"].(map[string]any)["get"].(map[string]any)["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"]
	if err := schemaVal.validate(body, opSchema); err != nil {
		t.Fatalf("directional body fails /api/v1/diff 200 oneOf schema: %v", err)
	}
	_, defaultBuild := rawDirectionalGetPool(t, pool, "/api/v1/diff?mode=build")
	var defaultObj map[string]any
	_ = json.Unmarshal(defaultBuild, &defaultObj)
	if err := schemaVal.validate(defaultObj, opSchema); err != nil {
		t.Fatalf("default build body fails oneOf after adding directional branch: %v", err)
	}

	// Expected counts for the seeded pair, derived independently from the
	// sidecar summary rows (SpellEffect + SpellMisc modified counts).
	var wantTotal int
	if err := pool.QueryRow(context.Background(), `SELECT COALESCE(SUM(modified), 0) FROM public.pg_build_diff_tables WHERE origin_key = 'build-diff-71542-vs-71619' AND name IN ('SpellEffect', 'SpellMisc')`).Scan(&wantTotal); err != nil {
		t.Fatalf("query directional total: %v", err)
	}
	if wantTotal != 104 {
		t.Fatalf("seeded directional sidecar rows = %d, want 104", wantTotal)
	}
	var metaBuildA, metaBuildB string
	if err := pool.QueryRow(context.Background(), `SELECT build_a, build_b FROM public.pg_build_diff_meta WHERE origin_key = 'build-diff-71542-vs-71619'`).Scan(&metaBuildA, &metaBuildB); err != nil {
		t.Fatalf("query meta pair: %v", err)
	}

	if body["policy"] != "build" || body["rule_version"] != oracle2.DirectionalRuleVersion || body["note"] != oracle2.DirectionalNote {
		t.Fatalf("unexpected envelope fields: %#v", body)
	}
	// Direction counts on the deterministic seeded pair (verified against
	// the pre-cutover SQLite-backed production service).
	if body["numeric_increase"].(float64) != 87 || body["numeric_decrease"].(float64) != 14 || body["context_dependent"].(float64) != 3 || body["total_modified_rows_considered"].(float64) != float64(wantTotal) {
		t.Fatalf("counts = %v / %v / %v / %v, want 87/14/3/%d",
			body["numeric_increase"], body["numeric_decrease"], body["context_dependent"], body["total_modified_rows_considered"], wantTotal)
	}
	rows := body["rows"].([]any)
	if len(rows) != wantTotal {
		t.Fatalf("rows len = %d, want %d (proves uncapped modified rows)", len(rows), wantTotal)
	}
	pair, _ := body["pair"].(map[string]any)
	pairFrom, _ := pair["from"].(map[string]any)
	pairTo, _ := pair["to"].(map[string]any)
	if pairFrom["build"] != metaBuildA || pairTo["build"] != metaBuildB {
		t.Fatalf("pair builds = %v -> %v, want %s -> %s", pairFrom["build"], pairTo["build"], metaBuildA, metaBuildB)
	}
	// Rows must be ordered SpellEffect (by row_id) then SpellMisc (by row_id).
	tableOrder := map[string]int{"SpellEffect": 0, "SpellMisc": 1}
	prevTable, prevID := -1, int64(-1)
	for _, r := range rows {
		rm, _ := r.(map[string]any)
		ord, ok := tableOrder[rm["table"].(string)]
		if !ok {
			t.Fatalf("unexpected directional row table %v", rm["table"])
		}
		id := int64(rm["row_id"].(float64))
		if ord < prevTable || (ord == prevTable && id <= prevID) {
			t.Fatalf("directional rows out of order at %v/%d after table=%d id=%d", rm["table"], id, prevTable, prevID)
		}
		prevTable, prevID = ord, id
	}

	// Parameter validation branches.
	for _, bad := range []string{
		"/api/v1/diff?mode=live_vs_era&view=directional",
		"/api/v1/diff?view=bogus",
	} {
		code, raw := rawDirectionalGetPool(t, pool, bad)
		if code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400 (body %s)", bad, code, raw)
		}
	}

	// HTML default carries link; opt-in HTML renders groups JS-off.
	dh := platform.NewRouter(pool, diff.Routes())
	hr := httptest.NewRecorder()
	dh.ServeHTTP(hr, httptest.NewRequest(http.MethodGet, "/diff?mode=build", nil))
	if hr.Code != 200 || !bytes.Contains(hr.Body.Bytes(), []byte(`href="/diff?mode=build&view=directional"`)) {
		t.Fatalf("default /diff?mode=build missing directional link (status %d)", hr.Code)
	}
	hr2 := httptest.NewRecorder()
	dh.ServeHTTP(hr2, httptest.NewRequest(http.MethodGet, "/diff?mode=build&view=directional", nil))
	if hr2.Code != 200 || !bytes.Contains(hr2.Body.Bytes(), []byte("Directional change (rule): numeric increase")) {
		t.Fatalf("directional HTML missing group/status: %d", hr2.Code)
	}

	// Unavailable sidecars -> 503 diff_unavailable (no pool in context; set
	// last so HTML checks use the real pair).
	code, raw := rawDirectionalGetNoPool(t, "/api/v1/diff?mode=build&view=directional")
	if code != http.StatusServiceUnavailable {
		t.Fatalf("no-pool directional status = %d, want 503 (%s)", code, raw)
	}
}
