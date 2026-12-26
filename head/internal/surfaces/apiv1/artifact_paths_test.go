package apiv1

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const (
	testPinBuildVersion = "1.60.1.71619"
	testPinBuildKey     = "0123456789abcdef0123456789abcdef"
	testPinReleaseID    = "v2026.12.9"
)

type pinFixture struct {
	indexPath    string
	artifactDir  string
	diffPath     string
	layerFiles   map[string]string
	buildVersion string
	buildKey     string
}

func writePinFixture(t *testing.T) pinFixture {
	t.Helper()
	dir := t.TempDir()
	artifactDir := filepath.Join(dir, "artifacts")
	if err := os.Mkdir(artifactDir, 0o700); err != nil {
		t.Fatal(err)
	}
	shaOf := func(b []byte) string {
		s := sha256.Sum256(b)
		return hex.EncodeToString(s[:])
	}
	layerFiles := map[string]string{}
	layers := []any{}
	for _, name := range []string{"client", "world", "oracle", "eglink", "annot"} {
		fname := name + "-pinned.sqlite"
		full := filepath.Join(artifactDir, fname)
		data := []byte("pinned-" + name + "-bytes")
		if err := os.WriteFile(full, data, 0o600); err != nil {
			t.Fatal(err)
		}
		layerFiles[name] = full
		layers = append(layers, map[string]any{
			"layer": name, "artifact": fname, "sha256": shaOf(data),
		})
	}
	diffPath := filepath.Join(artifactDir, "diff-fixture.sqlite")
	diffBytes := []byte("pinned-diff-bytes")
	if err := os.WriteFile(diffPath, diffBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	rel := map[string]any{
		"id":         testPinReleaseID,
		"created_at": "2026-12-26T00:00:00Z",
		"build": map[string]any{
			"product":   "wowf",
			"version":   testPinBuildVersion,
			"build_key": testPinBuildKey,
			"locale":    "enUS",
		},
		"layers": layers,
		"diff": map[string]any{
			"id":     "diff-fixture",
			"sha256": shaOf(diffBytes),
		},
		"repin_trigger": "other",
		"policy":        map[string]any{"diff_publish": "live_vs_era"},
	}
	raw, err := json.Marshal(map[string]any{"schema_version": 1, "releases": []any{rel}})
	if err != nil {
		t.Fatal(err)
	}
	idxPath := filepath.Join(dir, "releases.json")
	if err := os.WriteFile(idxPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NOTTHOTT_RELEASE_INDEX", idxPath)
	t.Setenv("NOTTHOTT_ARTIFACT_DIR", artifactDir)
	t.Setenv("NOTTHOTT_DIFF_PATH", diffPath)
	return pinFixture{
		indexPath: idxPath, artifactDir: artifactDir, diffPath: diffPath,
		layerFiles: layerFiles, buildVersion: testPinBuildVersion, buildKey: testPinBuildKey,
	}
}

func servedCheckByLabel(t *testing.T, sc map[string]any) map[string]map[string]any {
	t.Helper()
	out := map[string]map[string]any{}
	checks, ok := sc["checks"].([]any)
	if !ok {
		t.Fatalf("served_check.checks has type %T", sc["checks"])
	}
	for _, c := range checks {
		cm := c.(map[string]any)
		out[cm["label"].(string)] = cm
	}
	return out
}

func TestDefaultServerConfigWiresArtifactPathsAndBuildKey(t *testing.T) {
	fx := writePinFixture(t)
	cfg := DefaultServerConfig()

	if cfg.ReleaseIndexPath != fx.indexPath {
		t.Fatalf("ReleaseIndexPath = %q, want %q", cfg.ReleaseIndexPath, fx.indexPath)
	}
	if cfg.DiffPath != fx.diffPath {
		t.Fatalf("DiffPath = %q, want %q", cfg.DiffPath, fx.diffPath)
	}
	if cfg.BuildKey != fx.buildKey {
		t.Fatalf("BuildKey = %q, want %q", cfg.BuildKey, fx.buildKey)
	}
	if !reflect.DeepEqual(cfg.ArtifactPaths, fx.layerFiles) {
		t.Fatalf("ArtifactPaths = %v, want %v", cfg.ArtifactPaths, fx.layerFiles)
	}

	idx, err := loadReleaseIndexFile(cfg.ReleaseIndexPath)
	if err != nil {
		t.Fatal(err)
	}
	current := idx.Releases[len(idx.Releases)-1]
	sc := computeServedCheck(current, current, fx.buildVersion, cfg.BuildKey, cfg.ArtifactPaths, cfg.DiffPath)
	if sc["ok"] != true || sc["matched"] != 7 || sc["total"] != 7 {
		t.Fatalf("served_check ok/matched/total = %v/%v/%v, want true/7/7 (%v)", sc["ok"], sc["matched"], sc["total"], sc)
	}
	for label, entry := range servedCheckByLabel(t, sc) {
		if entry["status"] != "match" {
			t.Errorf("layer %s status = %v, want match", label, entry["status"])
		}
	}

	store := newFixtureStore()
	store.d.build.Version = fx.buildVersion
	store.d.build.BuildKey = fx.buildKey
	code, detail, _ := doRouter(t, store, cfg, "/api/v1/data-releases/"+testPinReleaseID)
	requireStatus(t, code, 200, "detail")
	scBody := detail["served_check"].(map[string]any)
	if scBody["ok"] != true {
		t.Errorf("detail served_check.ok = %v, want true", scBody["ok"])
	}
	code, manifest, _ := doRouter(t, store, cfg, "/api/v1/manifest")
	requireStatus(t, code, 200, "manifest")
	if manifest["release"].(map[string]any)["matches_served"] != true {
		t.Errorf("manifest release.matches_served = %v, want true", manifest["release"])
	}

	// Explicit WithConfig configs keep the caller's ArtifactPaths untouched.
	callerPaths := map[string]string{"client": "/caller/supplied.sqlite"}
	got := getConfig(WithConfig(context.Background(), Config{
		ReleaseIndexPath: fx.indexPath,
		ArtifactPaths:    callerPaths,
	}))
	if !reflect.DeepEqual(got.ArtifactPaths, callerPaths) {
		t.Errorf("getConfig mutated caller ArtifactPaths: got %v, want %v", got.ArtifactPaths, callerPaths)
	}
}

func TestDefaultServerConfigArtifactPinMismatchAndMissing(t *testing.T) {
	fx := writePinFixture(t)

	// Mutating one byte of a pinned artifact flips that layer to mismatch and ok=false.
	oraclePath := fx.layerFiles["oracle"]
	if err := os.WriteFile(oraclePath, []byte("mutated-oracle-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := DefaultServerConfig()
	idx, err := loadReleaseIndexFile(cfg.ReleaseIndexPath)
	if err != nil {
		t.Fatal(err)
	}
	current := idx.Releases[len(idx.Releases)-1]
	sc := computeServedCheck(current, current, fx.buildVersion, cfg.BuildKey, cfg.ArtifactPaths, cfg.DiffPath)
	if sc["ok"] != false {
		t.Errorf("mutated artifact: served_check.ok = %v, want false", sc["ok"])
	}
	if got := servedCheckByLabel(t, sc)["oracle"]["status"]; got != "mismatch" {
		t.Errorf("mutated oracle status = %v, want mismatch", got)
	}

	// Missing files are absent from ArtifactPaths (no substitute lookup) and report not_checked.
	if err := os.Remove(fx.layerFiles["annot"]); err != nil {
		t.Fatal(err)
	}
	// A sibling with a different filename must never be substituted for annot.
	if err := os.WriteFile(filepath.Join(fx.artifactDir, "annot-other.sqlite"), []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	// A directory with the artifact's name is not a file and is also skipped.
	eglinkPath := fx.layerFiles["eglink"]
	if err := os.Remove(eglinkPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(eglinkPath, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg2 := DefaultServerConfig()
	if _, ok := cfg2.ArtifactPaths["annot"]; ok {
		t.Errorf("missing annot artifact was added to ArtifactPaths: %v", cfg2.ArtifactPaths)
	}
	if _, ok := cfg2.ArtifactPaths["eglink"]; ok {
		t.Errorf("directory eglink path was added to ArtifactPaths: %v", cfg2.ArtifactPaths)
	}
	sc2 := computeServedCheck(current, current, fx.buildVersion, cfg2.BuildKey, cfg2.ArtifactPaths, cfg2.DiffPath)
	byLabel := servedCheckByLabel(t, sc2)
	if byLabel["annot"]["status"] != "not_checked" || byLabel["eglink"]["status"] != "not_checked" {
		t.Errorf("missing/dir layer statuses = %v / %v, want not_checked", byLabel["annot"]["status"], byLabel["eglink"]["status"])
	}
	if sc2["ok"] != false {
		t.Errorf("missing layer: served_check.ok = %v, want false", sc2["ok"])
	}
}

func TestDefaultServerConfigArtifactDirDefaultAndBareConfig(t *testing.T) {
	t.Setenv("NOTTHOTT_ARTIFACT_DIR", "")
	if got := resolveArtifactDir(); got != "/home/ian/notthott-data" {
		t.Errorf("default artifact dir = %q, want /home/ian/notthott-data", got)
	}
	// Unattached release index env keeps bare/unset config on the 503 contract.
	t.Setenv("NOTTHOTT_RELEASE_INDEX", "")
	t.Setenv("NOTTHOTT_DIFF_PATH", "")
	cfg := getConfig(context.Background())
	if cfg.ReleaseIndexPath != "" || len(cfg.ArtifactPaths) != 0 {
		t.Errorf("fallback config unexpectedly attached: %+v", cfg)
	}
	store := newFixtureStore()
	for _, path := range []string{"/api/v1/data-releases", "/api/v1/data-releases/v2026.12.1"} {
		code, _, _ := doRouter(t, store, Config{}, path)
		if code != 503 {
			t.Errorf("%s status = %d, want 503", path, code)
		}
	}
}
