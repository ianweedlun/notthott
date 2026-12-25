package diff

import (
	"sort"
	"strings"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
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

// LoadDiffData opens the artifact at path, applies the publication policy, and
// reads the summary blocks. It returns the open store for callers that need the
// artifact (per-record rows) plus the shared summary data. It returns a
// *DiffPolicyError with a stable code when the artifact is missing/unreadable
// or the policy gate rejects it; the caller decides the HTTP status.
func LoadDiffData(path, policy, servedBuild string) (*oracle2.DiffStore, DiffData, error) {
	store, err := oracle2.OpenDiffStore(path)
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

	sha := ""
	if s, err := oracle2.FileSHA256(path); err == nil {
		sha = s
	}

	live, era := store.LivePin(), store.EraPin()
	generatedFrom := make([]string, 0, 2)
	for _, name := range []string{live.FileName, era.FileName} {
		if strings.TrimSpace(name) != "" {
			generatedFrom = append(generatedFrom, name)
		}
	}

	return store, DiffData{
		Path:          path,
		DiffID:        strings.TrimSuffix(fileBaseName(path), fileExt(path)),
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

// sortedKinds returns the artifact's kinds in canonical display order.
func sortedKinds(kinds []string) []string {
	out := append([]string(nil), kinds...)
	sort.Strings(out)
	return out
}
