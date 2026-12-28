package apiv1

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/diff"
	_ "modernc.org/sqlite"
)

// writeDiffBuildSnapshot writes a tiny two-build SQLite snapshot fixture with:
//   - Spell: changed between builds (1 modified, 1 removed, 1 added)
//   - ItemSparse: identical rows (unchanged)
//   - _meta: no integer ID primary key (skipped)
func writeDiffBuildSnapshot(t *testing.T, dir, name, version, buildKey string, spellRows [][3]any) string {
	t.Helper()
	path := filepath.Join(dir, name)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open snapshot fixture: %v", err)
	}
	defer db.Close()
	stmts := []string{
		`CREATE TABLE _meta (key TEXT, value TEXT)`,
		`INSERT INTO _meta (key, value) VALUES ('build_version', '` + version + `'), ('build_key', '` + buildKey + `')`,
		`CREATE TABLE Spell (ID INTEGER PRIMARY KEY, Name_lang TEXT, Power INT)`,
		`CREATE TABLE ItemSparse (ID INTEGER PRIMARY KEY, Display_lang TEXT)`,
		`INSERT INTO ItemSparse (ID, Display_lang) VALUES (900, 'Same Item')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec fixture stmt: %v", err)
		}
	}
	for _, r := range spellRows {
		if _, err := db.Exec(`INSERT INTO Spell (ID, Name_lang, Power) VALUES (?, ?, ?)`, r[0], r[1], r[2]); err != nil {
			t.Fatalf("insert spell fixture: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close snapshot fixture: %v", err)
	}
	return path
}

func setupDiffBuildSnapshots(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	pa := writeDiffBuildSnapshot(t, dir, "wowf-1.0.1.100.sqlite", "1.0.1.100", "key-a-100", [][3]any{
		{1, "Unchanged", 10},
		{2, "Mod", 20},
		{3, "Gone", 30},
	})
	pb := writeDiffBuildSnapshot(t, dir, "wowf-1.0.1.200.sqlite", "1.0.1.200", "key-b-200", [][3]any{
		{1, "Unchanged", 10},
		{2, "Mod", 25},
		{4, "New", 40},
	})
	t.Setenv("NOTTHOTT_BUILD_DIFF_A", pa)
	t.Setenv("NOTTHOTT_BUILD_DIFF_B", pb)
	return pa, pb
}

func fileSHA256Hex(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestDiffBuildModeProjectionMatchesHTMLSummary(t *testing.T) {
	pa, pb := setupDiffBuildSnapshots(t)

	// Render HTML /diff?mode=build on the same fixture env via the real diff routes.
	htmlRouter := platform.NewRouter(nil, diff.Routes())
	hr := httptest.NewRecorder()
	htmlRouter.ServeHTTP(hr, httptest.NewRequest(http.MethodGet, "/diff?mode=build", nil))
	if hr.Code != http.StatusOK {
		t.Fatalf("HTML /diff?mode=build status = %d, want 200", hr.Code)
	}
	html := hr.Body.String()
	wantHTMLSummary := "1 tables have row or value changes, 1 comparable tables have zero changes, 1 tables skipped."
	if !strings.Contains(html, wantHTMLSummary) {
		t.Fatalf("HTML summary line %q missing from rendered /diff?mode=build", wantHTMLSummary)
	}

	// Build mode works even when no live_vs_era diff artifact is configured (Config{}).
	code, body, hdr := doRouter(t, newFixtureStore(), Config{}, "/api/v1/diff?mode=build")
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
		"tables_changed":      1,
		"tables_unchanged":    1,
		"tables_skipped":      1,
		"tables_compared":     2,
		"total_client_tables": 3,
	}
	for k, want := range wantTotals {
		if got, ok := body[k].(float64); !ok || got != want {
			t.Errorf("%s = %#v, want %v", k, body[k], want)
		}
	}

	skipped, ok := body["skipped_tables"].([]any)
	if !ok || len(skipped) != 1 {
		t.Fatalf("skipped_tables = %#v, want 1 entry", body["skipped_tables"])
	}
	sk, ok := skipped[0].(map[string]any)
	if !ok || sk["name"] != "_meta" || sk["reason"] != "no integer ID primary key" {
		t.Fatalf("skipped_tables[0] = %#v, want _meta / no integer ID primary key", skipped[0])
	}
	if !strings.Contains(html, "<li>"+sk["name"].(string)+" — "+sk["reason"].(string)+"</li>") {
		t.Errorf("skipped table/reason %v not rendered on HTML page", sk)
	}

	from := body["from"].(map[string]any)
	to := body["to"].(map[string]any)
	if from["build"] != "1.0.1.100" || to["build"] != "1.0.1.200" {
		t.Errorf("build pair = %v -> %v, want 1.0.1.100 -> 1.0.1.200", from["build"], to["build"])
	}
	if from["build_key"] != "key-a-100" || to["build_key"] != "key-b-200" {
		t.Errorf("build keys = %v -> %v", from["build_key"], to["build_key"])
	}
	if from["sha256"] != fileSHA256Hex(t, pa) || body["snapshot_a_sha256"] != fileSHA256Hex(t, pa) {
		t.Errorf("from sha256 provenance mismatch: %v vs %v", from["sha256"], body["snapshot_a_sha256"])
	}
	if to["sha256"] != fileSHA256Hex(t, pb) || body["snapshot_b_sha256"] != fileSHA256Hex(t, pb) {
		t.Errorf("to sha256 provenance mismatch: %v vs %v", to["sha256"], body["snapshot_b_sha256"])
	}
	bk, ok := body["build_keys"].(map[string]any)
	if !ok || bk["from"] != "key-a-100" || bk["to"] != "key-b-200" {
		t.Errorf("build_keys = %#v", body["build_keys"])
	}

	// Route 200 response schema (oneOf of DiffSummary / DiffBuildSummary) also accepts it.
	spec := loadSpecDoc()
	op := spec["paths"].(map[string]any)["/api/v1/diff"].(map[string]any)["get"].(map[string]any)
	sch200 := op["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"]
	if err := schemaVal.validate(body, sch200); err != nil {
		t.Errorf("?mode=build body fails route 200 OpenAPI schema: %v", err)
	}

	// Unavailable snapshots are explicit 503 diff_unavailable, never an empty 200.
	t.Setenv("NOTTHOTT_BUILD_DIFF_A", filepath.Join(t.TempDir(), "missing-a.sqlite"))
	t.Setenv("NOTTHOTT_BUILD_DIFF_B", filepath.Join(t.TempDir(), "missing-b.sqlite"))
	uc, ubody, _ := doRouter(t, newFixtureStore(), Config{}, "/api/v1/diff?mode=build")
	requireStatus(t, uc, 503, "/api/v1/diff?mode=build (missing snapshots)")
	if ubody["error"] != "diff_unavailable" {
		t.Errorf("missing snapshots error = %#v, want diff_unavailable", ubody["error"])
	}
	validateSchema(t, ubody, "Error")
}

func TestDiffDefaultLiveVsEraAndUnknownModeBehavior(t *testing.T) {
	pa, pb := setupDiffBuildSnapshots(t)
	// Build snapshot env must NOT hijack default /api/v1/diff.
	_ = pa
	_ = pb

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
