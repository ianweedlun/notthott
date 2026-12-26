package releases

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/semtest"
)

func writeDummyArtifact(t *testing.T, dir, name, content string) (string, string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write artifact %s: %v", name, err)
	}
	sum := sha256.Sum256([]byte(content))
	return p, hex.EncodeToString(sum[:])
}

// syntheticReleaseFixture builds 5 small layer files + a diff file in temp dirs
// and a matching current release record.
func syntheticReleaseFixture(t *testing.T) (oracle2.Release, string, string, string) {
	t.Helper()
	artDir := t.TempDir()
	diffDir := t.TempDir()
	_, diffSHA := writeDummyArtifact(t, diffDir, "diff-test.sqlite", "diff-content")

	labels := []string{"client", "world", "oracle", "eglink", "annot"}
	rel := oracle2.Release{
		ID:        "v2026.12.3",
		CreatedAt: "2026-12-23T00:00:00Z",
		Build: oracle2.ReleaseBuild{
			Product:  "wowf",
			Version:  "1.60.1.71619",
			BuildKey: "2544a6cbf19971cf97258bcc87b3285c",
		},
		RepinTrigger: "build-pin-change",
		Policy:       oracle2.ReleasePolicy{DiffPublish: oracle2.DiffPolicyLiveVsEra},
		Diff: &oracle2.ReleaseDiff{
			ID:            "diff-test",
			SchemaVersion: "1",
			SHA256:        diffSHA,
			Policy:        oracle2.DiffPolicyLiveVsEra,
		},
	}
	for _, label := range labels {
		name := label + "-artifact.sqlite"
		_, sha := writeDummyArtifact(t, artDir, name, "content-of-"+label)
		rel.Layers = append(rel.Layers, oracle2.ReleaseLayer{
			Layer: label, Artifact: name, SHA256: sha,
			SourceType: "derived", Namespace: label, TargetBuild: rel.Build.Version,
		})
	}
	return rel, artDir, filepath.Join(diffDir, "diff-test.sqlite"), diffSHA
}

func writeReleaseIndexJSON(t *testing.T, rels []oracle2.Release) string {
	t.Helper()
	doc, err := json.Marshal(map[string]any{"schema_version": 1, "releases": rels})
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "index.json")
	if err := os.WriteFile(p, doc, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func checkByLabel(t *testing.T, sc oracle2.ServedCheck, label string) oracle2.ServedCheckEntry {
	t.Helper()
	for _, c := range sc.Checks {
		if c.Label == label {
			return c
		}
	}
	t.Fatalf("pin label %q not found in %+v", label, sc.Checks)
	return oracle2.ServedCheckEntry{}
}

func TestReleaseServedCheckMatchAllAndBannerHidden(t *testing.T) {
	rel, artDir, diffPath, diffSHA := syntheticReleaseFixture(t)
	t.Setenv("NOTTHOTT_ARTIFACT_DIR", artDir)
	served := oracle2.ServedBuild{Version: rel.Build.Version, BuildKey: rel.Build.BuildKey}
	sc := releaseServedCheck(rel, &rel, served, diffPath, diffSHA, "")
	if !sc.ReleaseCurrent || sc.OK == nil || !*sc.OK || sc.Matched == nil || *sc.Matched != 7 || sc.Total == nil || *sc.Total != 7 {
		t.Fatalf("expected 7/7 OK match, got %+v", sc)
	}
	for _, c := range sc.Checks {
		if c.Status != "match" {
			t.Errorf("pin %s status = %q, want match", c.Label, c.Status)
		}
	}
	if b := indexPinBanner(sc, rel, served); b.Show || b.Mismatch {
		t.Errorf("expected banner hidden when all match, got %+v", b)
	}

	// End-to-end handler render with temp dir: no unverified banner on index,
	// detail per-pin data-status matches.
	idxPath := writeReleaseIndexJSON(t, []oracle2.Release{rel})
	h := newReleasesRouter(t, idxPath, diffPath, "", stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: rel.Build.Version, StatementCount: 10},
	})
	t.Setenv("NOTTHOTT_ARTIFACT_DIR", artDir)
	rec := get(t, h, http.MethodGet, "/data-releases")
	if rec.Code != http.StatusOK {
		t.Fatalf("index status = %d", rec.Code)
	}
	for _, bad := range []string{"could not be verified", "Release pins do not match served data"} {
		if strings.Contains(rec.Body.String(), bad) {
			t.Errorf("index HTML unexpectedly contains %q when all pins match", bad)
		}
	}
	rec = get(t, h, http.MethodGet, "/data-releases/"+rel.ID)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail status = %d", rec.Code)
	}
	doc := semtest.ParseHTML(t, rec.Body.String())
	countMatch := 0
	doc.Find(`[data-status="match"]`).Each(func(_ int, _ *goquery.Selection) {
		countMatch++
	})
	if countMatch != 7 {
		t.Errorf("detail HTML rendered %d match cells, want 7; body snippet=%s", countMatch, rec.Body.String()[:min(600, len(rec.Body.String()))])
	}
}

func TestReleaseServedCheckByteFlipMismatchAndBanner(t *testing.T) {
	rel, artDir, diffPath, diffSHA := syntheticReleaseFixture(t)
	t.Setenv("NOTTHOTT_ARTIFACT_DIR", artDir)
	// Flip 1 byte inside the oracle artifact without changing size or mtime.
	p := filepath.Join(artDir, "oracle-artifact.sqlite")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	data[0] ^= 0xff
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, fi.ModTime().Add(3*time.Second), fi.ModTime().Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	served := oracle2.ServedBuild{Version: rel.Build.Version, BuildKey: rel.Build.BuildKey}
	sc := releaseServedCheck(rel, &rel, served, diffPath, diffSHA, "")
	if got := checkByLabel(t, sc, "oracle").Status; got != "mismatch" {
		t.Fatalf("oracle status after byte flip = %q, want mismatch", got)
	}
	for _, c := range sc.Checks {
		if c.Label != "oracle" && c.Status != "match" {
			t.Errorf("unrelated pin %s changed to %q", c.Label, c.Status)
		}
	}
	b := indexPinBanner(sc, rel, served)
	if !b.Show || !b.Mismatch || !strings.Contains(b.Text, "oracle") {
		t.Fatalf("expected mismatch banner naming oracle, got %+v", b)
	}
	// Handler render: index banner visible, detail marks oracle mismatch.
	idxPath := writeReleaseIndexJSON(t, []oracle2.Release{rel})
	h := newReleasesRouter(t, idxPath, diffPath, "", stubQuerier{
		meta: oracle2.BuildMeta{TargetBuild: rel.Build.Version},
	})
	t.Setenv("NOTTHOTT_ARTIFACT_DIR", artDir)
	rec := get(t, h, http.MethodGet, "/data-releases")
	if !strings.Contains(rec.Body.String(), "oracle:") || !strings.Contains(rec.Body.String(), "Release pins do not match served data") {
		t.Errorf("index HTML missing oracle mismatch banner: %s", rec.Body.String())
	}
	rec = get(t, h, http.MethodGet, "/data-releases/"+rel.ID)
	if !strings.Contains(rec.Body.String(), `data-status="mismatch"`) {
		t.Errorf("detail HTML missing mismatch data-status")
	}
}

func TestReleaseServedCheckMissingArtifactNotChecked(t *testing.T) {
	rel, artDir, diffPath, diffSHA := syntheticReleaseFixture(t)
	t.Setenv("NOTTHOTT_ARTIFACT_DIR", artDir)
	if err := os.Remove(filepath.Join(artDir, "eglink-artifact.sqlite")); err != nil {
		t.Fatal(err)
	}
	served := oracle2.ServedBuild{Version: rel.Build.Version, BuildKey: rel.Build.BuildKey}
	sc := releaseServedCheck(rel, &rel, served, diffPath, diffSHA, "")
	e := checkByLabel(t, sc, "eglink")
	if e.Status != "not_checked" {
		t.Fatalf("missing artifact status = %q, want not_checked", e.Status)
	}
	if e.Release != "eglink-artifact.sqlite" {
		t.Errorf("missing artifact Release = %q", e.Release)
	}
	if sc.OK == nil || *sc.OK {
		t.Errorf("OK should be false with a missing artifact")
	}
	b := indexPinBanner(sc, rel, served)
	if !b.Show || b.Mismatch || !strings.Contains(b.Text, "eglink") || !strings.Contains(b.Text, "could not be verified") {
		t.Errorf("expected incomplete banner naming eglink, got %+v", b)
	}
}

func TestReleaseServedCheckCacheInvalidation(t *testing.T) {
	rel, artDir, diffPath, diffSHA := syntheticReleaseFixture(t)
	t.Setenv("NOTTHOTT_ARTIFACT_DIR", artDir)
	served := oracle2.ServedBuild{Version: rel.Build.Version, BuildKey: rel.Build.BuildKey}
	sc1 := releaseServedCheck(rel, &rel, served, diffPath, diffSHA, "")
	if checkByLabel(t, sc1, "world").Status != "match" {
		t.Fatal("world should start as match")
	}
	// Rewrite with different content of the SAME byte size, then bump mtime.
	p := filepath.Join(artDir, "world-artifact.sqlite")
	orig, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	tampered := append([]byte(nil), orig...)
	tampered[0] ^= 0x55
	if err := os.WriteFile(p, tampered, 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(5 * time.Second)
	if err := os.Chtimes(p, future, future); err != nil {
		t.Fatal(err)
	}
	sc2 := releaseServedCheck(rel, &rel, served, diffPath, diffSHA, "")
	if got := checkByLabel(t, sc2, "world").Status; got != "mismatch" {
		t.Fatalf("world after rewrite+mtime update = %q, want mismatch (stale cache?)", got)
	}
	// Restore content, bump mtime again -> match again.
	if err := os.WriteFile(p, orig, 0o644); err != nil {
		t.Fatal(err)
	}
	future2 := future.Add(5 * time.Second)
	if err := os.Chtimes(p, future2, future2); err != nil {
		t.Fatal(err)
	}
	sc3 := releaseServedCheck(rel, &rel, served, diffPath, diffSHA, "")
	if got := checkByLabel(t, sc3, "world").Status; got != "match" {
		t.Fatalf("world after restore = %q, want match", got)
	}
}

func TestReleaseServedCheckNonCurrentAndBuildMismatchAndTraversal(t *testing.T) {
	rel, artDir, diffPath, diffSHA := syntheticReleaseFixture(t)
	t.Setenv("NOTTHOTT_ARTIFACT_DIR", artDir)
	older := rel
	older.ID = "v2026.12.1"
	current := rel
	served := oracle2.ServedBuild{Version: rel.Build.Version, BuildKey: rel.Build.BuildKey}

	olderSc := releaseServedCheck(older, &current, served, diffPath, diffSHA, "")
	if olderSc.ReleaseCurrent || olderSc.OK != nil || len(olderSc.Checks) != 0 {
		t.Fatalf("non-current release must have ReleaseCurrent=false and nil OK, got %+v", olderSc)
	}

	// Different served build version must never report build match.
	servedOther := served
	servedOther.Version = "1.60.1.99999"
	sc := releaseServedCheck(rel, &rel, servedOther, diffPath, diffSHA, "")
	if got := checkByLabel(t, sc, "build").Status; got != "mismatch" {
		t.Errorf("build status with differing version = %q, want mismatch", got)
	}

	// Path traversal artifact string must only resolve its basename inside dir.
	parentDir := t.TempDir()
	subDir := filepath.Join(parentDir, "artifacts")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "outside-secret"
	if err := os.WriteFile(filepath.Join(parentDir, "secret.sqlite"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(content))
	rel2 := rel
	rel2.Layers = append([]oracle2.ReleaseLayer{}, rel.Layers...)
	rel2.Layers[0].Artifact = "../secret.sqlite"
	rel2.Layers[0].SHA256 = hex.EncodeToString(sum[:])
	t.Setenv("NOTTHOTT_ARTIFACT_DIR", subDir)
	scT := releaseServedCheck(rel2, &rel2, served, diffPath, diffSHA, "")
	if got := checkByLabel(t, scT, "client").Status; got != "not_checked" {
		t.Errorf("traversal path resolved outside dir? got status %q, want not_checked", got)
	}
}
