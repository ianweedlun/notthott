package records_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/models"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

type modelFixtureQuerier struct {
	stubQuerier
}

func (modelFixtureQuerier) QueryEntityExists(_ context.Context, kind, entityID string) (bool, error) {
	if kind == "item" && (entityID == "19019" || entityID == "733") {
		return true, nil
	}
	if kind == "npc" && (entityID == "2671" || entityID == "1") {
		return true, nil
	}
	return false, nil
}

func (modelFixtureQuerier) QueryFieldProvenance(_ context.Context, kind, entityID string) ([]oracle2.FieldRow, error) {
	if kind == "item" && entityID == "19019" {
		return []oracle2.FieldRow{
			{Kind: "item", EntityID: entityID, Property: "name", ValueJSON: `"Thunderfury, Blessed Blade of the Windseeker"`, Rank: "normal", Layer: "client", Source: "client:ItemSparse", TargetBuild: "1.60.1.71619", StatementCount: 1},
		}, nil
	}
	if kind == "item" && entityID == "733" {
		return []oracle2.FieldRow{
			{Kind: "item", EntityID: entityID, Property: "name", ValueJSON: `"Westfall Stew"`, Rank: "normal", Layer: "client", Source: "client:ItemSparse", TargetBuild: "1.60.1.71619", StatementCount: 1},
		}, nil
	}
	if kind == "npc" && entityID == "2671" {
		return []oracle2.FieldRow{
			{Kind: "npc", EntityID: entityID, Property: "name", ValueJSON: `"Mechanical Squirrel"`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893", StatementCount: 1},
		}, nil
	}
	return []oracle2.FieldRow{
		{Kind: "npc", EntityID: entityID, Property: "name", ValueJSON: `"Waypoint (Only GM can see it)"`, Rank: "normal", Layer: "world:questie", Source: "world:questie", TargetBuild: "1.60.1.69893", StatementCount: 1},
	}, nil
}

func (modelFixtureQuerier) QueryEntityStatements(_ context.Context, _, _ string) ([]oracle2.StatementRow, error) {
	return nil, nil
}

func setupModelSidecarForRecords(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	glb1 := []byte("glb-148234")
	sum1 := sha256.Sum256(glb1)
	glb2 := []byte("glb-126061")
	sum2 := sha256.Sum256(glb2)
	_ = os.WriteFile(filepath.Join(dir, "148234.glb"), glb1, 0o644)
	_ = os.WriteFile(filepath.Join(dir, "126061.glb"), glb2, 0o644)

	m := map[string]any{
		"schema":        "notthott-model-manifest/1",
		"build":         "1.60.1.71542",
		"build_key":     "8974db196b2e67b4609f41ce1a88f552",
		"locale":        "enUS",
		"layer":         "base",
		"source_db":     "wowf-1.60.1.71542.sqlite",
		"source_sha256": "102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42",
		"counts": map[string]any{
			"requested": 1500, "exported": 1473, "export-failed": 27,
		},
		"negative_controls": []map[string]any{
			{"id": 733, "kind": "item", "status": "no-model-in-export"},
			{"id": 1, "kind": "npc", "status": "not-in-client-export"},
		},
		"models": map[string]any{
			"148234": map[string]any{
				"fdid": 148234, "name": "sword_2h_ashbringer02.m2", "kind": "m2",
				"first_set_kind": "item", "source_path": "item/objectcomponents/weapon/sword_2h_ashbringer02.m2",
				"format": "glb", "file": "148234.glb", "bytes": len(glb1),
				"sha256": hex.EncodeToString(sum1[:]), "status": "exported",
				"triangles": 292, "materials": 3, "textures": 3,
				"entities": []map[string]any{{"table": "ItemModifiedAppearance", "item_id": 19019}},
			},
			"126061": map[string]any{
				"fdid": 126061, "name": "squirrel.m2", "kind": "m2",
				"first_set_kind": "creature", "source_path": "creature/squirrel/squirrel.m2",
				"format": "glb", "file": "126061.glb", "bytes": len(glb2),
				"sha256": hex.EncodeToString(sum2[:]), "status": "exported",
				"triangles": 138, "materials": 0, "textures": 0,
				"creature_ids_sample": []int64{2671},
			},
		},
	}
	raw, _ := json.Marshal(m)
	_ = os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0o644)
	return dir
}

func TestRecordPagesModelViewerFixturesAndControls(t *testing.T) {
	dir := setupModelSidecarForRecords(t)
	if err := models.SetDir(dir); err != nil {
		t.Fatalf("SetDir: %v", err)
	}
	t.Cleanup(func() { _ = models.SetDir("") })

	h := platform.NewRouterWithPinger(nil, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(records.WithQuerier(r.Context(), modelFixtureQuerier{})))
		})
	}, records.Routes(), models.Routes())

	// Positive fixtures: /items/19019 and /npcs/2671
	for _, tc := range []struct {
		path string
		url  string
		fdid string
	}{
		{"/items/19019", "/model-files/148234.glb", "148234"},
		{"/npcs/2671", "/model-files/126061.glb", "126061"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d", tc.path, rec.Code)
		}
		body := rec.Body.String()
		for _, want := range []string{
			`data-model-url="` + tc.url + `"`,
			`FileDataID ` + tc.fdid,
			`1.60.1.71542`,
			`/static/model-viewer.js`,
			`/static/vendor/three.module.min.js`,
			`tabindex="0"`,
			`data-model-action="reset"`,
			`display only, no download`,
		} {
			if !strings.Contains(body, want) {
				t.Errorf("%s missing %q", tc.path, want)
			}
		}
		if strings.Contains(body, "no-model-in-client") {
			t.Errorf("%s must not contain forbidden no-model-in-client", tc.path)
		}
	}

	// Negative control /items/733
	rec733 := httptest.NewRecorder()
	h.ServeHTTP(rec733, httptest.NewRequest(http.MethodGet, "/items/733", nil))
	if rec733.Code != http.StatusOK {
		t.Fatalf("GET /items/733 = %d", rec733.Code)
	}
	b733 := rec733.Body.String()
	if !strings.Contains(b733, "No model in this client export") || !strings.Contains(b733, "no-model-in-export") {
		t.Errorf("/items/733 missing honest no-model-in-export state")
	}
	if strings.Contains(b733, "<canvas") || strings.Contains(b733, "/model-files/") || strings.Contains(b733, "no-model-in-client") {
		t.Errorf("/items/733 must not render canvas, model-files link, or no-model-in-client")
	}

	// Negative control /npcs/1
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/npcs/1", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("GET /npcs/1 = %d", rec1.Code)
	}
	b1 := rec1.Body.String()
	if !strings.Contains(b1, "Not in this client build") || !strings.Contains(b1, "not-in-client-export") {
		t.Errorf("/npcs/1 missing honest not-in-client-export state")
	}
	if strings.Contains(b1, "<canvas") || strings.Contains(b1, "/model-files/") || strings.Contains(b1, "no-model-in-client") {
		t.Errorf("/npcs/1 must not render canvas, model-files link, or no-model-in-client")
	}

	// Self-hosted static vendor assets
	for _, staticPath := range []string{
		"/static/model-viewer.js",
		"/static/vendor/three.module.min.js",
		"/static/vendor/addons/loaders/GLTFLoader.js",
		"/static/vendor/addons/utils/BufferGeometryUtils.js",
		"/static/vendor/THREE-LICENSE.txt",
	} {
		recS := httptest.NewRecorder()
		h.ServeHTTP(recS, httptest.NewRequest(http.MethodGet, staticPath, nil))
		if recS.Code != http.StatusOK || recS.Body.Len() == 0 {
			t.Errorf("GET %s = %d (len %d)", staticPath, recS.Code, recS.Body.Len())
		}
	}
}
