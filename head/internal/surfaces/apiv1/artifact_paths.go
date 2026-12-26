package apiv1

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

const defaultArtifactDir = "/home/ian/notthott-data"

// resolveArtifactDir returns the directory holding pinned layer artifact files.
func resolveArtifactDir() string {
	if dir := strings.TrimSpace(os.Getenv("NOTTHOTT_ARTIFACT_DIR")); dir != "" {
		return dir
	}
	return defaultArtifactDir
}

// resolveArtifactPaths maps each current-release layer label to its exact pinned
// artifact file under the artifact directory, and only when that file exists on
// disk as a regular (non-directory) entry. Missing files stay absent so the
// served check reports them honestly as not_checked rather than substituting
// another file.
func resolveArtifactPaths(indexPath string) map[string]string {
	paths := make(map[string]string)
	rels, err := oracle2.LoadReleaseIndex(indexPath)
	if err != nil {
		return paths
	}
	cur := oracle2.CurrentRelease(rels)
	if cur == nil {
		return paths
	}
	dir := resolveArtifactDir()
	for _, layer := range cur.Layers {
		label := strings.TrimSpace(layer.Layer)
		artifact := strings.TrimSpace(layer.Artifact)
		if label == "" || artifact == "" {
			continue
		}
		full := filepath.Join(dir, artifact)
		if rel, err := filepath.Rel(dir, full); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			continue
		}
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			continue
		}
		paths[label] = full
	}
	return paths
}

// resolveArtifactBuildKey returns the pinned client build_key of the current
// release so the served build pin compares version + build_key truthfully.
func resolveArtifactBuildKey(indexPath string) string {
	rels, err := oracle2.LoadReleaseIndex(indexPath)
	if err != nil {
		return ""
	}
	cur := oracle2.CurrentRelease(rels)
	if cur == nil {
		return ""
	}
	return cur.Build.BuildKey
}
