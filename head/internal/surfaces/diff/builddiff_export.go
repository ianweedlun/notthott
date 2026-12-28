package diff

// BuildDiffSummary is the exported read-only result of the cached build-pair
// comparison shared with /api/v1/diff?mode=build. It is an alias of the exact
// internal result struct produced for the HTML /diff?mode=build page so callers
// outside this package cannot drift from the HTML data model.
type BuildDiffSummary = buildDiffResult

// LoadBuildDiffSummary resolves NOTTHOTT_BUILD_DIFF_A / NOTTHOTT_BUILD_DIFF_B
// (falling back to the held default snapshot pair) and runs buildDiffCompute,
// reusing the HTML loader's single-flight cache rather than re-scanning the
// snapshot SQLite files per request.
func LoadBuildDiffSummary() *BuildDiffSummary {
	pathA, pathB := buildDiffResolvePaths()
	return buildDiffCompute(pathA, pathB)
}
