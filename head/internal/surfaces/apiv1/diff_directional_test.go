package apiv1

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/diff"
	_ "modernc.org/sqlite"
)

func writeDirectionalSnapshot(t *testing.T, dir, name, version, buildKey string, effectPts [][2]any, miscAttr [][2]any) string {
	t.Helper()
	p := filepath.Join(dir, name)
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer db.Close()
	ddl := []string{
		`CREATE TABLE _meta (key TEXT, value TEXT)`,
		fmt.Sprintf(`INSERT INTO _meta (key, value) VALUES ('build_version', '%s'), ('build_key', '%s')`, version, buildKey),
		`CREATE TABLE SpellName (ID INTEGER PRIMARY KEY, Name_lang TEXT)`,
		`CREATE TABLE SpellEffect (ID INTEGER PRIMARY KEY, SpellID INT, Effect INT, EffectAura INT, EffectBasePointsF REAL, EffectBonusCoefficient REAL)`,
		`CREATE TABLE SpellMisc (ID INTEGER PRIMARY KEY, SpellID INT, Attributes_4 INT)`,
		`INSERT INTO SpellName (ID, Name_lang) VALUES (133, 'Frostbolt'), (700, 'TestSpell')`,
	}
	for _, s := range ddl {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("exec %q: %v", s, err)
		}
	}
	for i, r := range effectPts {
		if _, err := db.Exec(`INSERT INTO SpellEffect (ID, SpellID, Effect, EffectAura, EffectBasePointsF, EffectBonusCoefficient) VALUES (?, 133, 2, 0, ?, ?)`, 1000+i, r[0], r[1]); err != nil {
			t.Fatalf("insert SpellEffect: %v", err)
		}
	}
	for i, r := range miscAttr {
		if _, err := db.Exec(`INSERT INTO SpellMisc (ID, SpellID, Attributes_4) VALUES (?, 700, ?)`, 2000+i, r[0]); err != nil {
			t.Fatalf("insert SpellMisc: %v", err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close fixture: %v", err)
	}
	return p
}

func setupDirectionalSnapshots(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	// 30 modified SpellMisc rows (> default 25-row display cap) + 2 SpellEffect rows.
	eA := [][2]any{{10.0, 1.0}, {10.0, 1.0}, {10.0, 1.0}}
	eB := [][2]any{{12.0, 1.0}, {10.0, 0.5}, {12.0, 0.5}}
	mA := make([][2]any, 30)
	mB := make([][2]any, 30)
	for i := 0; i < 30; i++ {
		mA[i] = [2]any{0, i}
		mB[i] = [2]any{16, i}
	}
	pa := writeDirectionalSnapshot(t, dir, "wowf-1.60.1.71542.sqlite", "1.60.1.71542", "ka", eA, mA)
	pb := writeDirectionalSnapshot(t, dir, "wowf-1.60.1.71619.sqlite", "1.60.1.71619", "kb", eB, mB)
	t.Setenv("NOTTHOTT_BUILD_DIFF_A", pa)
	t.Setenv("NOTTHOTT_BUILD_DIFF_B", pb)
}

func rawDirectionalGet(t *testing.T, path string) (int, []byte) {
	t.Helper()
	h := platform.NewRouter(nil, Routes())
	req := httptest.NewRequest(http.MethodGet, path, nil)
	ctx := WithStore(req.Context(), newFixtureStore())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req.WithContext(ctx))
	return rec.Code, rec.Body.Bytes()
}

func TestDiffDirectionalAPIContractAndDefaultParity(t *testing.T) {
	setupDirectionalSnapshots(t)

	for _, p := range []string{"/api/v1/diff?mode=build", "/api/v1/diff", "/api/v1/diff?view="} {
		c1, b1 := rawDirectionalGet(t, p)
		sep := "?"
		if bytes.Contains([]byte(p), []byte("?")) {
			sep = "&"
		}
		c2, b2 := rawDirectionalGet(t, p+sep+"view=")
		if c1 != c2 || !bytes.Equal(b1, b2) {
			t.Fatalf("empty view changed response for %s: %d vs %d (%d vs %d bytes)", p, c1, c2, len(b1), len(b2))
		}
	}

	// Opt-in directional JSON: view=directional without mode implies mode=build.
	cImplicit, bImplicit := rawDirectionalGet(t, "/api/v1/diff?view=directional")
	if cImplicit != 200 {
		t.Fatalf("view=directional (no mode) status = %d, body %s", cImplicit, bImplicit)
	}
	cBuild, bBuild := rawDirectionalGet(t, "/api/v1/diff?mode=build&view=directional")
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
	_, defaultBuild := rawDirectionalGet(t, "/api/v1/diff?mode=build")
	var defaultObj map[string]any
	_ = json.Unmarshal(defaultBuild, &defaultObj)
	if err := schemaVal.validate(defaultObj, opSchema); err != nil {
		t.Fatalf("default build body fails oneOf after adding directional branch: %v", err)
	}

	if body["policy"] != "build" || body["rule_version"] != oracle2.DirectionalRuleVersion || body["note"] != oracle2.DirectionalNote {
		t.Fatalf("unexpected envelope fields: %#v", body)
	}
	if body["numeric_increase"].(float64) != 31 || body["numeric_decrease"].(float64) != 1 || body["context_dependent"].(float64) != 1 || body["total_modified_rows_considered"].(float64) != 33 {
		t.Fatalf("counts = %v / %v / %v / %v, want 31/1/1/33",
			body["numeric_increase"], body["numeric_decrease"], body["context_dependent"], body["total_modified_rows_considered"])
	}
	rows := body["rows"].([]any)
	if len(rows) != 33 {
		t.Fatalf("rows len = %d, want 33 (proves uncapped modified rows)", len(rows))
	}

	// Parameter validation branches.
	for _, bad := range []string{
		"/api/v1/diff?mode=live_vs_era&view=directional",
		"/api/v1/diff?view=bogus",
	} {
		code, raw := rawDirectionalGet(t, bad)
		if code != http.StatusBadRequest {
			t.Errorf("%s status = %d, want 400 (body %s)", bad, code, raw)
		}
	}

	// HTML default carries link; opt-in HTML renders groups JS-off.
	dh := platform.NewRouter(nil, diff.Routes())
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

	// Unavailable snapshots -> 503 diff_unavailable (set last so HTML checks use real pair).
	t.Setenv("NOTTHOTT_BUILD_DIFF_A", filepath.Join(t.TempDir(), "missing-a.sqlite"))
	code, raw := rawDirectionalGet(t, "/api/v1/diff?mode=build&view=directional")
	if code != http.StatusServiceUnavailable {
		t.Fatalf("missing snapshot directional status = %d, want 503 (%s)", code, raw)
	}
}
