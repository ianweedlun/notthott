package models_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/ianweedlun/notthott/head/internal/surfaces/models"
)

func writeTestSidecar(t *testing.T) (string, string, string) {
	t.Helper()
	dir := t.TempDir()

	glb148234 := []byte("glTF-item-19019-dummy-bytes")
	sum148234 := sha256.Sum256(glb148234)
	sha148234 := hex.EncodeToString(sum148234[:])
	if err := os.WriteFile(filepath.Join(dir, "148234.glb"), glb148234, 0o644); err != nil {
		t.Fatal(err)
	}

	glb126061 := []byte("glTF-npc-2671-dummy-bytes")
	sum126061 := sha256.Sum256(glb126061)
	sha126061 := hex.EncodeToString(sum126061[:])
	if err := os.WriteFile(filepath.Join(dir, "126061.glb"), glb126061, 0o644); err != nil {
		t.Fatal(err)
	}

	// Unlisted / export-failed file on disk: must NEVER be served.
	if err := os.WriteFile(filepath.Join(dir, "118135.glb"), []byte("bad-export"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "999999.glb"), []byte("unregistered"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Spike gltf entry
	gltfBytes := []byte(`{"asset":{"version":"2.0"}}`)
	sumGltf := sha256.Sum256(gltfBytes)
	shaGltf := hex.EncodeToString(sumGltf[:])
	if err := os.WriteFile(filepath.Join(dir, "113750.gltf"), gltfBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	manifest := map[string]any{
		"schema":        "notthott-model-manifest/1",
		"build":         "1.60.1.71542",
		"build_key":     "8974db196b2e67b4609f41ce1a88f552",
		"locale":        "enUS",
		"layer":         "base",
		"source_db":     "wowf-1.60.1.71542.sqlite",
		"source_sha256": "102cabc069801d1e7f14e8ce724942aef7732db54469e50b475b935b3cc5ca42",
		"counts": map[string]any{
			"requested":                  1500,
			"exported":                   1473,
			"export-failed":              27,
			"no-model-in-export":         0,
			"no-model-in-client":         0,
			"negative_controls_exported": 0,
		},
		"first_set": map[string]any{
			"requested":                   1500,
			"item":                        1000,
			"creature":                    500,
			"item_universe_lod0_fdids":    4215,
			"item_universe_all_lod_fdids": 4877,
			"creature_universe_fdids":     1071,
		},
		"negative_controls": []map[string]any{
			{"id": 733, "kind": "item", "status": "no-model-in-export", "display_rows": 0, "exported_assets": 0},
			{"id": 1, "kind": "npc", "status": "not-in-client-export", "creature_rows": 0, "exported_assets": 0},
		},
		"models": map[string]any{
			"148234": map[string]any{
				"fdid":           148234,
				"name":           "sword_2h_ashbringer02.m2",
				"kind":           "m2",
				"first_set_kind": "item",
				"source_path":    "item/objectcomponents/weapon/sword_2h_ashbringer02.m2",
				"format":         "glb",
				"file":           "148234.glb",
				"bytes":          len(glb148234),
				"sha256":         sha148234,
				"status":         "exported",
				"triangles":      292,
				"materials":      3,
				"textures":       3,
				"entities": []map[string]any{
					{"table": "ItemModifiedAppearance", "item_id": 19019, "item_display_info_id": 30606, "model_resources_id": 16555},
				},
			},
			"126061": map[string]any{
				"fdid":                126061,
				"name":                "squirrel.m2",
				"kind":                "m2",
				"first_set_kind":      "creature",
				"source_path":         "creature/squirrel/squirrel.m2",
				"format":              "glb",
				"file":                "126061.glb",
				"bytes":               len(glb126061),
				"sha256":              sha126061,
				"status":              "exported",
				"triangles":           138,
				"materials":           0,
				"textures":            0,
				"creature_ids_sample": []int64{2671},
			},
			"118135": map[string]any{
				"fdid":                118135,
				"name":                "dwarffemale.m2",
				"kind":                "m2",
				"first_set_kind":      "creature",
				"format":              "glb",
				"file":                "118135.glb",
				"status":              "export-failed",
				"failure_class":       "export-failed/validation-errors",
				"creature_ids_sample": []int64{999},
			},
			"113750": map[string]any{
				"fdid":   113750,
				"name":   "gianttotem.wmo",
				"kind":   "wmo",
				"format": "gltf",
				"file":   "113750.gltf",
				"files": []map[string]any{
					{"name": "113750.gltf", "role": "model", "bytes": len(gltfBytes), "sha256": shaGltf},
				},
			},
		},
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, sha148234, sha126061
}

func TestManifestLookupAndSummary(t *testing.T) {
	dir, sha148234, _ := writeTestSidecar(t)
	if err := models.SetDir(dir); err != nil {
		t.Fatalf("SetDir: %v", err)
	}
	t.Cleanup(func() { _ = models.SetDir("") })

	it := models.LookupRecord("item", "19019")
	if it == nil || it.State != "exported" || it.FDID != 148234 || it.SHA256 != sha148234 {
		t.Fatalf("unexpected item 19019 lookup: %+v", it)
	}
	npc := models.LookupRecord("npc", "2671")
	if npc == nil || npc.State != "exported" || npc.FDID != 126061 {
		t.Fatalf("unexpected npc 2671 lookup: %+v", npc)
	}
	negItem := models.LookupRecord("item", "733")
	if negItem == nil || negItem.State != "no-model-in-export" {
		t.Fatalf("unexpected item 733 lookup: %+v", negItem)
	}
	negNPC := models.LookupRecord("npc", "1")
	if negNPC == nil || negNPC.State != "not-in-client-export" {
		t.Fatalf("unexpected npc 1 lookup: %+v", negNPC)
	}
	failedNPC := models.LookupRecord("npc", "999")
	if failedNPC == nil || failedNPC.State != "export-failed" {
		t.Fatalf("unexpected failed npc 999 lookup: %+v", failedNPC)
	}
	if sp := models.LookupRecord("spell", "116"); sp != nil {
		t.Fatalf("expected nil for spell, got %+v", sp)
	}

	sum := models.Summary()
	if !sum.Wired || sum.Exported != 1473 || sum.Requested != 1500 || sum.MappedItems != 1 || sum.MappedNPCs != 2 {
		t.Fatalf("unexpected summary: %+v", sum)
	}
}

func TestModelFileServingSecurityAndETag(t *testing.T) {
	dir, sha148234, _ := writeTestSidecar(t)
	if err := models.SetDir(dir); err != nil {
		t.Fatalf("SetDir: %v", err)
	}
	t.Cleanup(func() { _ = models.SetDir("") })

	h := platform.NewRouterWithPinger(nil, nil, models.Routes())

	// 1. Valid GLB
	req := httptest.NewRequest(http.MethodGet, "/model-files/148234.glb", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET 148234.glb = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "model/gltf-binary" {
		t.Errorf("Content-Type = %q, want model/gltf-binary", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q", got)
	}
	wantETag := `"` + sha148234 + `"`
	if got := rec.Header().Get("ETag"); got != wantETag {
		t.Errorf("ETag = %q, want %q", got, wantETag)
	}
	if got := rec.Header().Get("Content-Disposition"); got != "" {
		t.Errorf("unexpected Content-Disposition: %q", got)
	}

	// 2. Conditional 304
	req304 := httptest.NewRequest(http.MethodGet, "/model-files/148234.glb", nil)
	req304.Header.Set("If-None-Match", wantETag)
	rec304 := httptest.NewRecorder()
	h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("If-None-Match = %d, want 304", rec304.Code)
	}
	if rec304.Body.Len() != 0 {
		t.Errorf("304 body len = %d, want 0", rec304.Body.Len())
	}

	// 3. Valid GLTF content-type
	reqGltf := httptest.NewRequest(http.MethodGet, "/model-files/113750.gltf", nil)
	recGltf := httptest.NewRecorder()
	h.ServeHTTP(recGltf, reqGltf)
	if recGltf.Code != http.StatusOK || recGltf.Header().Get("Content-Type") != "model/gltf+json" {
		t.Fatalf("113750.gltf = %d (%q)", recGltf.Code, recGltf.Header().Get("Content-Type"))
	}

	// 4. Reject traversal, directory listing, manifest, unregistered, export-failed, /api/v1/assets/*
	for _, p := range []string{
		"/model-files/",
		"/model-files/manifest.json",
		"/model-files/..%2fetc/passwd",
		"/model-files/999999.glb",
		"/model-files/118135.glb",
		"/api/v1/assets/148234.glb",
	} {
		r := httptest.NewRequest(http.MethodGet, p, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", p, w.Code)
		}
	}

	// 5. Hash mismatch rejected
	if err := os.WriteFile(filepath.Join(dir, "148234.glb"), []byte("corrupted"), 0o644); err != nil {
		t.Fatal(err)
	}
	reqBad := httptest.NewRequest(http.MethodGet, "/model-files/148234.glb", nil)
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code == http.StatusOK {
		t.Fatalf("corrupted file must not return 200")
	}

	// 6. Unwired returns 404
	_ = models.SetDir("")
	reqUnwired := httptest.NewRequest(http.MethodGet, "/model-files/126061.glb", nil)
	recUnwired := httptest.NewRecorder()
	h.ServeHTTP(recUnwired, reqUnwired)
	if recUnwired.Code != http.StatusNotFound {
		t.Fatalf("unwired GET = %d, want 404", recUnwired.Code)
	}
}

func TestRealManifest71542IfPresent(t *testing.T) {
	const dir = "/home/ian/notthott-artifacts/models-71542"
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err != nil {
		t.Skip("durable models-71542 store not present on this host")
	}
	if err := models.SetDir(dir); err != nil {
		t.Fatalf("SetDir(%s): %v", dir, err)
	}
	t.Cleanup(func() { _ = models.SetDir("") })

	sum := models.Summary()
	if !sum.Wired || sum.Build != "1.60.1.71542" || sum.Exported != 1473 || sum.ExportFailed != 27 {
		t.Fatalf("unexpected real manifest summary: %+v", sum)
	}
	if sum.ZeroMaterialTotal != 1225 || sum.ZeroMaterialItems != 868 || sum.ZeroMaterialNPCs != 357 {
		t.Fatalf("unexpected real zero-material counts: %+v", sum)
	}
	if it := models.LookupRecord("item", "19019"); it == nil || it.State != "exported" || it.FDID != 148234 || it.ZeroMaterialQualifier {
		t.Fatalf("real item 19019 = %+v", it)
	}
	if npc := models.LookupRecord("npc", "2671"); npc == nil || npc.State != "exported" || npc.FDID != 126061 || !npc.ZeroMaterialQualifier || npc.Materials != "0" || npc.Textures != "0" {
		t.Fatalf("real npc 2671 = %+v", npc)
	}
	if neg733 := models.LookupRecord("item", "733"); neg733 == nil || neg733.State != "no-model-in-export" {
		t.Fatalf("real item 733 = %+v", neg733)
	}
	if neg1 := models.LookupRecord("npc", "1"); neg1 == nil || neg1.State != "not-in-client-export" {
		t.Fatalf("real npc 1 = %+v", neg1)
	}

	h := platform.NewRouterWithPinger(nil, nil, models.Routes())
	for _, tc := range []struct {
		path string
		want int
	}{
		{"/model-files/148234.glb", http.StatusOK},
		{"/model-files/126061.glb", http.StatusOK},
		{"/model-files/118135.glb", http.StatusNotFound}, // export-failed on disk must 404
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != tc.want {
			t.Errorf("GET %s = %d, want %d", tc.path, rec.Code, tc.want)
		}
	}
}
