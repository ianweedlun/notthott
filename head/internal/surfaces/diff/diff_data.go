package diff

import (
	"context"
	"sort"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/platform"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DiffPolicyError reports a diff artifact that is attached but not servable:
// the artifact could not be read or the publication policy gate rejected it.
// Code is the stable machine-readable code returned to clients.
type DiffPolicyError struct {
	Code string
	Msg  string
}

func (e *DiffPolicyError) Error() string { return e.Msg }

// DiffData is the artifact-derived, policy-gated summary shared by the /diff
// HTML page and the /api/v1/diff JSON endpoints. Everything here comes from
// the pinned artifact (or its manifest comparison); nothing is typed from the
// served build.
type DiffData struct {
	Path          string
	DiffID        string
	Policy        string
	Summary       []oracle2.DiffKindCount
	Breakdown     []oracle2.DiffFieldBreakdownRow
	Census        oracle2.DiffCensus
	Caveats       []string
	DiffSHA       string
	Live          oracle2.DiffSide
	Era           oracle2.DiffSide
	Cross         bool
	Stale         bool
	Kinds         []string
	ToolVersion   string
	SchemaVersion string
	GeneratedFrom []string
}

// LoadDiffDataWithPool opens the PG sidecars for path (an origin_key or a
// recorded source file_path), applies the publication policy, and reads the
// summary blocks. It returns the open store for callers that need the
// artifact (per-record rows) plus the shared summary data. It returns a
// *DiffPolicyError with a stable code when the artifact is missing/unreadable
// or the policy gate rejects it; the caller decides the HTTP status.
func LoadDiffDataWithPool(ctx context.Context, pool *pgxpool.Pool, path, policy, servedBuild string) (*oracle2.DiffStore, DiffData, error) {
	if strings.TrimSpace(path) == "" || pool == nil {
		return nil, DiffData{}, &DiffPolicyError{Code: "diff_unavailable", Msg: "the attached diff artifact could not be read."}
	}
	if ctx == nil {
		ctx = context.Background()
	}
	store, err := oracle2.OpenDiffStorePG(ctx, pool, path)
	if err != nil {
		return nil, DiffData{}, &DiffPolicyError{Code: "diff_unavailable", Msg: "the attached diff artifact could not be read."}
	}

	ok, code, msg := oracle2.DiffPolicyDecision(store, policy)
	if !ok {
		store.Close()
		return nil, DiffData{}, &DiffPolicyError{Code: code, Msg: msg}
	}

	summary, err := store.KindSummary()
	if err != nil {
		store.Close()
		return nil, DiffData{}, &DiffPolicyError{Code: "diff_unavailable", Msg: "the attached diff artifact could not be read."}
	}
	breakdown, err := store.FieldBreakdown()
	if err != nil {
		store.Close()
		return nil, DiffData{}, &DiffPolicyError{Code: "diff_unavailable", Msg: "the attached diff artifact could not be read."}
	}
	census, err := store.Census()
	if err != nil {
		store.Close()
		return nil, DiffData{}, &DiffPolicyError{Code: "diff_unavailable", Msg: "the attached diff artifact could not be read."}
	}

	resolvedFilePath := store.ArtifactFilePath()
	if resolvedFilePath == "" {
		resolvedFilePath = path
	}
	sha := store.ArtifactSHA256()

	live, era := store.LivePin(), store.EraPin()
	generatedFrom := make([]string, 0, 2)
	for _, name := range []string{live.FileName, era.FileName} {
		if strings.TrimSpace(name) != "" {
			generatedFrom = append(generatedFrom, name)
		}
	}

	return store, DiffData{
		Path:          resolvedFilePath,
		DiffID:        strings.TrimSuffix(fileBaseName(resolvedFilePath), fileExt(resolvedFilePath)),
		Policy:        policy,
		Summary:       summary,
		Breakdown:     breakdown,
		Census:        census,
		Caveats:       store.Caveats(),
		DiffSHA:       sha,
		Live:          live,
		Era:           era,
		Cross:         store.ArtifactClass() == "cross_product",
		Stale:         store.StaleVsManifest(servedBuild),
		Kinds:         append([]string(nil), store.Kinds...),
		ToolVersion:   store.ToolVersion(),
		SchemaVersion: store.SchemaVersion(),
		GeneratedFrom: generatedFrom,
	}, nil
}

// LoadDiffData is the legacy wrapper using the process-default pool.
func LoadDiffData(path, policy, servedBuild string) (*oracle2.DiffStore, DiffData, error) {
	return LoadDiffDataWithPool(context.Background(), platform.DefaultPool(), path, policy, servedBuild)
}

// sortedKinds returns the artifact's kinds in canonical display order.
func sortedKinds(kinds []string) []string {
	out := append([]string(nil), kinds...)
	sort.Strings(out)
	return out
}
