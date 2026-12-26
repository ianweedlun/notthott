package coverage_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/coverage"
	"github.com/ianweedlun/notthott/head/internal/surfaces/models"
)

type stubCoverageQuerier struct{}

func (stubCoverageQuerier) QueryCoverageFacts(context.Context) (oracle2.CoverageFacts, error) {
	return oracle2.CoverageFacts{
		TargetBuild:    "1.60.1.71619",
		StatementCount: 1000,
		Kinds: map[string]int64{
			"item": 32080, "spell": 33197, "quest": 6362, "npc": 15829,
			"object": 14716, "zone": 1421, "dungeon": 47, "item_set": 545,
			"faction": 253, "reputation": 253,
		},
		IconItems:       32080,
		IconSpells:      33197,
		IconItemSets:    545,
		ZoneUIMapAreas:  60,
		NPCSpawnRows:    7958,
		ObjectSpawnRows: 4933,
	}, nil
}

func TestCoverageAndModelsCoverageStates(t *testing.T) {
	h := platform.NewRouterWithPinger(nil, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(coverage.WithQuerier(r.Context(), stubCoverageQuerier{})))
		})
	}, coverage.Routes())

	// 1. Unwired state
	_ = models.SetDir("")
	recUnwired := httptest.NewRecorder()
	h.ServeHTTP(recUnwired, httptest.NewRequest(http.MethodGet, "/models/coverage", nil))
	if recUnwired.Code != http.StatusOK {
		t.Fatalf("unwired /models/coverage = %d", recUnwired.Code)
	}
	if !strings.Contains(recUnwired.Body.String(), "not wired to this head") {
		t.Errorf("unwired /models/coverage should state sidecar is not wired")
	}

	// 2. Wired state
	dir := t.TempDir()
	manifest := map[string]any{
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
		"first_set": map[string]any{
			"requested": 1500, "item": 1000, "creature": 500,
			"item_universe_lod0_fdids": 4215, "item_universe_all_lod_fdids": 4877,
			"creature_universe_fdids": 1071,
		},
		"models": map[string]any{
			"148234": map[string]any{
				"fdid": 148234, "first_set_kind": "item", "file": "148234.glb",
				"sha256": strings.Repeat("a", 64), "status": "exported",
				"entities": []map[string]any{{"item_id": 19019}},
			},
			"126061": map[string]any{
				"fdid": 126061, "first_set_kind": "creature", "file": "126061.glb",
				"sha256": strings.Repeat("b", 64), "status": "exported",
				"creature_ids_sample": []int64{2671},
			},
		},
	}
	raw, _ := json.Marshal(manifest)
	_ = os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0o644)
	if err := models.SetDir(dir); err != nil {
		t.Fatalf("SetDir: %v", err)
	}
	t.Cleanup(func() { _ = models.SetDir("") })

	recWired := httptest.NewRecorder()
	h.ServeHTTP(recWired, httptest.NewRequest(http.MethodGet, "/models/coverage", nil))
	if recWired.Code != http.StatusOK {
		t.Fatalf("wired /models/coverage = %d", recWired.Code)
	}
	bw := recWired.Body.String()
	if strings.Contains(bw, "not wired to this head") {
		t.Errorf("wired /models/coverage must not claim sidecar is not wired")
	}
	for _, want := range []string{"1,473", "1,500", "1.60.1.71542", "unverified at install scope", "4,877", "1,071"} {
		if !strings.Contains(bw, want) {
			t.Errorf("wired /models/coverage missing %q", want)
		}
	}

	recCov := httptest.NewRecorder()
	h.ServeHTTP(recCov, httptest.NewRequest(http.MethodGet, "/coverage", nil))
	if recCov.Code != http.StatusOK {
		t.Fatalf("wired /coverage = %d", recCov.Code)
	}
	covBody := recCov.Body.String()
	if strings.Contains(covBody, "model sidecar not configured") {
		t.Errorf("wired /coverage must not say model sidecar not configured")
	}
	if !strings.Contains(covBody, "model_sidecar") {
		t.Errorf("wired /coverage missing model_sidecar layer")
	}
	rep := coverage.BuildReport(oracle2.CoverageFacts{
		TargetBuild: "1.60.1.71619",
		Kinds:       map[string]int64{"item": 32080, "npc": 15829},
	})
	if rep.Matrix["item"]["media_model"].Status != "ok" || rep.Matrix["npc"]["media_model"].Status != "ok" {
		t.Errorf("expected item/npc media_model ok, got item=%+v npc=%+v", rep.Matrix["item"]["media_model"], rep.Matrix["npc"]["media_model"])
	}
	if !strings.Contains(rep.Matrix["item"]["media_model"].Evidence, "1,473 exported in 1.60.1.71542 sidecar") {
		t.Errorf("unexpected item media_model evidence: %q", rep.Matrix["item"]["media_model"].Evidence)
	}
}

func TestModelsCoverageZeroMaterialQualifier(t *testing.T) {
	h := platform.NewRouterWithPinger(nil, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			next.ServeHTTP(w, r.WithContext(coverage.WithQuerier(r.Context(), stubCoverageQuerier{})))
		})
	}, coverage.Routes())

	dir := t.TempDir()
	manifest := map[string]any{
		"schema":        "notthott-model-manifest/1",
		"build":         "1.60.1.71542",
		"build_key":     "8974db196b2e67b4609f41ce1a88f552",
		"locale":        "enUS",
		"layer":         "base",
		"source_db":     "wowf-1.60.1.71542.sqlite",
		"source_sha256": "102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42",
		"counts": map[string]any{
			"requested": 4, "exported": 3, "export-failed": 1,
		},
		"first_set": map[string]any{
			"requested": 4, "item": 2, "creature": 2,
			"item_universe_lod0_fdids": 4215, "item_universe_all_lod_fdids": 4877,
			"creature_universe_fdids": 1071,
		},
		"models": map[string]any{
			"148234": map[string]any{
				"fdid": 148234, "first_set_kind": "item", "file": "148234.glb",
				"sha256": strings.Repeat("a", 64), "status": "exported",
				"materials": 3, "textures": 3,
				"entities": []map[string]any{{"item_id": 19019}},
			},
			"126061": map[string]any{
				"fdid": 126061, "first_set_kind": "creature", "file": "126061.glb",
				"sha256": strings.Repeat("b", 64), "status": "exported",
				"materials": 0, "textures": 0,
				"creature_ids_sample": []int64{2671},
			},
			"126062": map[string]any{
				"fdid": 126062, "first_set_kind": "item", "file": "126062.glb",
				"sha256": strings.Repeat("c", 64), "status": "exported",
				"materials": 0, "textures": 0,
				"entities": []map[string]any{{"item_id": 1234}},
			},
		},
	}
	raw, _ := json.Marshal(manifest)
	_ = os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0o644)
	if err := models.SetDir(dir); err != nil {
		t.Fatalf("SetDir: %v", err)
	}
	t.Cleanup(func() { _ = models.SetDir("") })

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/models/coverage", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /models/coverage = %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Exporter-resolved from M2-internal references only; the pinned client has display-layer textures this exporter does not apply — known gap",
		"hated-wow-mcp 0.10.1",
		"wow.export 0.2.19",
		"1.60.1.71542",
		"66.7%",
		"1 item + 1 creature",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/models/coverage missing %q", want)
		}
	}
	if strings.Contains(body, "at least 840 / 868") {
		t.Errorf("/models/coverage should not emit 71542 868/357 sub-denominators for a 3-row fixture")
	}
}
