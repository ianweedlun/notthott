package apiv1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/diff"
	"github.com/jackc/pgx/v5/pgxpool"
)

// buildModePool opens the isolated test PG seeded with the real
// pg_build_diff_* sidecars (origin build-diff-71542-vs-71619).
func buildModePool(t *testing.T) *pgxpool.Pool {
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

// buildModeGet performs one request through a router carrying the test pool.
func buildModeGet(t *testing.T, pool *pgxpool.Pool, path string) (int, map[string]any, http.Header) {
	t.Helper()
	h := platform.NewRouter(pool, Routes())
	req := httptest.NewRequest(http.MethodGet, path, nil)
	ctx := WithStore(req.Context(), newFixtureStore())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(ctx))
	body := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode %s %s: %v (body %q)", http.MethodGet, path, err, rec.Body.String())
		}
	}
	return rec.Code, body, rec.Result().Header
}

type buildModeMeta struct {
	BuildA, BuildB, FileA, FileB, SHAa, SHAb, KeyA, KeyB string
	Total, Changed, Unchanged                            int
	Compared, Skipped                                    int
}

func buildModeQueryMeta(t *testing.T, pool *pgxpool.Pool) buildModeMeta {
	t.Helper()
	var m buildModeMeta
	ctx := context.Background()
	if err := pool.QueryRow(ctx, `SELECT build_a, build_b, file_name_a, file_name_b, sha256_a, sha256_b, build_key_a, build_key_b, total_client_tables, tables_changed, tables_unchanged FROM public.pg_build_diff_meta WHERE origin_key = 'build-diff-71542-vs-71619'`).Scan(
		&m.BuildA, &m.BuildB, &m.FileA, &m.FileB, &m.SHAa, &m.SHAb, &m.KeyA, &m.KeyB, &m.Total, &m.Changed, &m.Unchanged); err != nil {
		t.Fatalf("query sidecar meta: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_build_diff_tables WHERE origin_key = 'build-diff-71542-vs-71619'`).Scan(&m.Compared); err != nil {
		t.Fatalf("count sidecar tables: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.pg_build_diff_skipped WHERE origin_key = 'build-diff-71542-vs-71619'`).Scan(&m.Skipped); err != nil {
		t.Fatalf("count sidecar skipped: %v", err)
	}
	return m
}

func TestDiffBuildModeProjectionMatchesHTMLSummary(t *testing.T) {
	pool := buildModePool(t)
	meta := buildModeQueryMeta(t, pool)

	// Render HTML /diff?mode=build on the same seeded sidecars via the real diff routes.
	htmlRouter := platform.NewRouter(pool, diff.Routes())
	hr := httptest.NewRecorder()
	htmlRouter.ServeHTTP(hr, httptest.NewRequest(http.MethodGet, "/diff?mode=build", nil))
	if hr.Code != http.StatusOK {
		t.Fatalf("HTML /diff?mode=build status = %d, want 200", hr.Code)
	}
	html := hr.Body.String()
	wantHTMLSummary := fmt.Sprintf("%d tables have row or value changes, %d comparable tables have zero changes, %d tables skipped.",
		meta.Changed, meta.Unchanged, meta.Skipped)
	if !strings.Contains(html, wantHTMLSummary) {
		t.Fatalf("HTML summary line %q missing from rendered /diff?mode=build", wantHTMLSummary)
	}

	// Build mode works even when no live_vs_era diff artifact is configured (Config{}).
	code, body, hdr := buildModeGet(t, pool, "/api/v1/diff?mode=build")
	requireStatus(t, code, 200, "/api/v1/diff?mode=build")
	if ct := hdr.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	validateSchema(t, body, "DiffBuildSummary")

	if got := body["policy"]; got != "build" {
		t.Fatalf("policy = %#v, want build (and != live_vs_era)", got)
	}
	if got := body["mode"]; got != "build" {
		t.Fatalf("mode = %#v, want build", got)
	}
	if got := body["available"]; got != true {
		t.Fatalf("available = %#v, want true", got)
	}
	wantTotals := map[string]float64{
		"tables_changed":      float64(meta.Changed),
		"tables_unchanged":    float64(meta.Unchanged),
		"tables_skipped":      float64(meta.Skipped),
		"tables_compared":     float64(meta.Compared),
		"total_client_tables": float64(meta.Total),
	}
	for k, want := range wantTotals {
		if got, ok := body[k].(float64); !ok || got != want {
			t.Errorf("%s = %#v, want %v", k, body[k], want)
		}
	}
	if tables, ok := body["tables"].([]any); !ok || len(tables) != meta.Compared {
		t.Fatalf("tables len = %#v, want %d entries", body["tables"], meta.Compared)
	}

	// Skipped tables must equal the sidecar rows in name-ascending order.
	var wantSkipped [][2]string
	srows, err := pool.Query(context.Background(), `SELECT name, reason FROM public.pg_build_diff_skipped WHERE origin_key = 'build-diff-71542-vs-71619' ORDER BY name COLLATE "C" ASC`)
	if err != nil {
		t.Fatalf("query skipped: %v", err)
	}
	for srows.Next() {
		var n, r string
		if err := srows.Scan(&n, &r); err != nil {
			t.Fatalf("scan skipped: %v", err)
		}
		wantSkipped = append(wantSkipped, [2]string{n, r})
	}
	srows.Close()
	skipped, ok := body["skipped_tables"].([]any)
	if !ok || len(skipped) != len(wantSkipped) {
		t.Fatalf("skipped_tables = %#v, want %d entries", body["skipped_tables"], len(wantSkipped))
	}
	for i, want := range wantSkipped {
		sk, ok := skipped[i].(map[string]any)
		if !ok || sk["name"] != want[0] || sk["reason"] != want[1] {
			t.Fatalf("skipped_tables[%d] = %#v, want %s / %s", i, skipped[i], want[0], want[1])
		}
	}
	if sk0, ok := skipped[0].(map[string]any); ok {
		if !strings.Contains(html, "<li>"+sk0["name"].(string)+" — "+sk0["reason"].(string)+"</li>") {
			t.Errorf("skipped table/reason %v not rendered on HTML page", sk0)
		}
	}

	from := body["from"].(map[string]any)
	to := body["to"].(map[string]any)
	if from["build"] != meta.BuildA || to["build"] != meta.BuildB {
		t.Errorf("build pair = %v -> %v, want %s -> %s", from["build"], to["build"], meta.BuildA, meta.BuildB)
	}
	if from["path"] != meta.FileA || to["path"] != meta.FileB {
		t.Errorf("file pair = %v -> %v, want %s -> %s", from["path"], to["path"], meta.FileA, meta.FileB)
	}
	if meta.KeyA != "" && from["build_key"] != meta.KeyA {
		t.Errorf("from build_key = %v, want %s", from["build_key"], meta.KeyA)
	}
	if meta.KeyB != "" && to["build_key"] != meta.KeyB {
		t.Errorf("to build_key = %v, want %s", to["build_key"], meta.KeyB)
	}
	if from["sha256"] != meta.SHAa || body["snapshot_a_sha256"] != meta.SHAa {
		t.Errorf("from sha256 provenance mismatch: %v vs %v", from["sha256"], body["snapshot_a_sha256"])
	}
	if to["sha256"] != meta.SHAb || body["snapshot_b_sha256"] != meta.SHAb {
		t.Errorf("to sha256 provenance mismatch: %v vs %v", to["sha256"], body["snapshot_b_sha256"])
	}
	bk, ok := body["build_keys"].(map[string]any)
	if !ok {
		t.Fatalf("build_keys = %#v", body["build_keys"])
	}
	if meta.KeyA != "" && bk["from"] != meta.KeyA {
		t.Errorf("build_keys[from] = %v, want %s", bk["from"], meta.KeyA)
	}
	if meta.KeyB != "" && bk["to"] != meta.KeyB {
		t.Errorf("build_keys[to] = %v, want %s", bk["to"], meta.KeyB)
	}

	// Route 200 response schema (oneOf of DiffSummary / DiffBuildSummary) also accepts it.
	spec := loadSpecDoc()
	op := spec["paths"].(map[string]any)["/api/v1/diff"].(map[string]any)["get"].(map[string]any)
	sch200 := op["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"]
	if err := schemaVal.validate(body, sch200); err != nil {
		t.Errorf("?mode=build body fails route 200 OpenAPI schema: %v", err)
	}

	// Unavailable sidecars are explicit 503 diff_unavailable, never an empty 200:
	// a request with no pool in its context fails closed.
	uc, ubody, _ := doRouter(t, newFixtureStore(), Config{}, "/api/v1/diff?mode=build")
	requireStatus(t, uc, 503, "/api/v1/diff?mode=build (no pool)")
	if ubody["error"] != "diff_unavailable" {
		t.Errorf("no-pool error = %#v, want diff_unavailable", ubody["error"])
	}
	validateSchema(t, ubody, "Error")
}

func TestDiffDefaultLiveVsEraAndUnknownModeBehavior(t *testing.T) {
	rawGet := func(target string) (int, string) {
		t.Helper()
		rec := httptest.NewRecorder()
		newTestRouter(newFixtureStore(), Config{}).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		return rec.Code, rec.Body.String()
	}

	dCode, dBody := rawGet("/api/v1/diff")
	lCode, lBody := rawGet("/api/v1/diff?mode=live_vs_era")
	if dCode != 503 || lCode != 503 {
		t.Fatalf("unattached default diff statuses = %d, %d, want 503 (diff_not_configured)", dCode, lCode)
	}
	if dBody != lBody {
		t.Errorf("default vs mode=live_vs_era bytes differ:\n%s\n%s", dBody, lBody)
	}
	var defObj map[string]any
	decodeJSONBody(t, dBody, &defObj)
	if defObj["error"] != "diff_not_configured" {
		t.Errorf("default error = %v, want diff_not_configured", defObj["error"])
	}

	for _, bad := range []string{"bogus", "build2", "BUILD", "live_only"} {
		bCode, bBody := rawGet("/api/v1/diff?mode=" + bad)
		if bCode != http.StatusBadRequest {
			t.Errorf("?mode=%s status = %d, want 400", bad, bCode)
		}
		obj := map[string]any{}
		decodeJSONBody(t, bBody, &obj)
		if obj["error"] != "unknown_mode" {
			t.Errorf("?mode=%s error = %v, want unknown_mode", bad, obj["error"])
		}
		validateSchema(t, obj, "Error")
	}
}

func decodeJSONBody(t *testing.T, raw string, out any) {
	t.Helper()
	if err := json.Unmarshal([]byte(raw), out); err != nil {
		t.Fatalf("decode body %q: %v", raw, err)
	}
}

func TestDiffModeOpenAPIContractDocumented(t *testing.T) {
	spec := loadSpecDoc()
	op := spec["paths"].(map[string]any)["/api/v1/diff"].(map[string]any)["get"].(map[string]any)
	params, ok := op["parameters"].([]any)
	if !ok {
		t.Fatal("/api/v1/diff missing parameters array")
	}
	var modeParam map[string]any
	for _, p := range params {
		pm := p.(map[string]any)
		if pm["name"] == "mode" && pm["in"] == "query" {
			modeParam = pm
		}
	}
	if modeParam == nil {
		t.Fatal("/api/v1/diff missing mode query parameter in OpenAPI")
	}
	sch := modeParam["schema"].(map[string]any)
	enums := stringList(sch["enum"])
	if !containsString(enums, "build") || !containsString(enums, "live_vs_era") {
		t.Errorf("mode enum = %v, want build and live_vs_era", enums)
	}
	desc, _ := modeParam["description"].(string)
	if !strings.Contains(desc, "400") || !strings.Contains(desc, "unknown_mode") {
		t.Errorf("mode description must document 400 unknown_mode behavior, got %q", desc)
	}
	responses := op["responses"].(map[string]any)
	if _, ok := responses["400"]; !ok {
		t.Error("/api/v1/diff missing 400 response for invalid mode")
	}
}
