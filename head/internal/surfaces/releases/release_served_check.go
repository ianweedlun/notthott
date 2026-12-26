package releases

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

const defaultReleaseArtifactDir = "/home/ian/notthott-data"

// artifactSHA256Cache caches streaming sha256 digests keyed by
// path|size|modTimeUnixNano so repeated page renders do not re-read hundreds of
// MB while any file content/size/mtime change invalidates the entry.
var artifactSHA256Cache = struct {
	sync.Mutex
	entries map[string]string
}{entries: make(map[string]string)}

func artifactDir() string {
	if dir := strings.TrimSpace(os.Getenv("NOTTHOTT_ARTIFACT_DIR")); dir != "" {
		return dir
	}
	return defaultReleaseArtifactDir
}

func streamFileSHA256(path string) (string, error) {
	fh, err := os.Open(filepath.Clean(path))
	if err != nil {
		return "", err
	}
	defer fh.Close()
	h := sha256.New()
	if _, err := io.CopyBuffer(h, fh, make([]byte, 1<<20)); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func cachedFileSHA256(path string, info os.FileInfo) (string, error) {
	key := fmt.Sprintf("%s|%d|%d", path, info.Size(), info.ModTime().UnixNano())
	artifactSHA256Cache.Lock()
	cached, ok := artifactSHA256Cache.entries[key]
	artifactSHA256Cache.Unlock()
	if ok {
		return cached, nil
	}
	sum, err := streamFileSHA256(path)
	if err != nil {
		return "", err
	}
	artifactSHA256Cache.Lock()
	artifactSHA256Cache.entries[key] = sum
	artifactSHA256Cache.Unlock()
	return sum, nil
}

// releaseServedCheck computes pin-vs-served checks for the HTML surfaces by
// hashing the pinned layer artifact files on disk, matching apiv1's
// computeServedCheck status rules one-to-one. Missing files stay not_checked;
// nothing is fabricated as a match.
func releaseServedCheck(rel oracle2.Release, current *oracle2.Release, servedBuild oracle2.ServedBuild, diffDB, diffSHA, diffStatState string) oracle2.ServedCheck {
	if current == nil || rel.ID != current.ID {
		return oracle2.ServedCheck{ReleaseCurrent: false, OK: nil, Matched: nil, Total: nil, Checks: []oracle2.ServedCheckEntry{}}
	}

	relVer, relKey := rel.Build.Version, rel.Build.BuildKey
	var bStatus string
	switch {
	case relVer == "" || relKey == "":
		bStatus = "not_recorded"
	case servedBuild.Version == "" || servedBuild.BuildKey == "":
		bStatus = "unverified"
	case relVer == servedBuild.Version && relKey == servedBuild.BuildKey:
		bStatus = "match"
	default:
		bStatus = "mismatch"
	}
	checks := []oracle2.ServedCheckEntry{{
		Pin: "build", Label: "build", Status: bStatus,
		Release: relVer, Served: servedBuild.Version,
	}}

	dir := artifactDir()
	for _, layer := range rel.Layers {
		entry := oracle2.ServedCheckEntry{
			Pin: "layer", Label: layer.Layer,
			Release: layer.Artifact, Served: "",
			ReleaseSHA256: layer.SHA256,
		}
		base := filepath.Base(layer.Artifact)
		path := filepath.Join(dir, base)
		info, err := os.Stat(path)
		if layer.Artifact == "" || err != nil || info.IsDir() {
			entry.Status = "not_checked"
			checks = append(checks, entry)
			continue
		}
		entry.Served = base
		servedSHA, hashErr := cachedFileSHA256(path, info)
		switch {
		case hashErr != nil:
			entry.Status = "unverified"
		case layer.SHA256 == "":
			entry.Status = "not_recorded"
		case servedSHA == layer.SHA256:
			entry.Status = "match"
		default:
			entry.Status = "mismatch"
		}
		if hashErr == nil {
			entry.ServedSHA256 = servedSHA
		}
		checks = append(checks, entry)
	}

	if rel.Diff != nil {
		checks = append(checks, oracle2.CheckDiffPin(rel.Diff, diffDB, diffSHA, diffStatState))
	}
	total := len(checks)
	matched := 0
	for _, c := range checks {
		if c.Status == "match" {
			matched++
		}
	}
	ok := matched == total
	return oracle2.ServedCheck{ReleaseCurrent: true, OK: &ok, Matched: &matched, Total: &total, Checks: checks}
}
