package diff

import (
	"fmt"
	"net/http"
	"sort"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/render"
)

// Opt-in Directional change (rule) view (owner ruling 2B). Derives rows from the
// exact same cached build-pair loader as /diff?mode=build (via AllModifiedRows,
// which avoids the default view's 25-row / 4-change display caps) and applies
// pure oracle2 numeric direction rules per request — no memo caches (D1 rule).

type buildDirectionalGroup struct {
	Title string
	Rows  []oracle2.BuildDirectionalRow
}

type buildDirectionalVM struct {
	Meta      render.PageMeta
	Available bool
	Reason    string
	FromBuild string
	ToBuild   string
	ProvLine  string
	Payload   DirectionalBuildResponse
	Groups    []buildDirectionalGroup
	JSONHref  string
	BackHref  string
}

// DirectionalSideMeta is one snapshot side's pin metadata in directional JSON.
type DirectionalSideMeta struct {
	Build    string `json:"build"`
	Path     string `json:"path"`
	SHA256   string `json:"sha256"`
	BuildKey string `json:"build_key,omitempty"`
}

// DirectionalPair identifies the compared build pair.
type DirectionalPair struct {
	From DirectionalSideMeta `json:"from"`
	To   DirectionalSideMeta `json:"to"`
}

// DirectionalBuildResponse is the JSON body for
// GET /api/v1/diff?mode=build&view=directional.
type DirectionalBuildResponse struct {
	Policy                      string                        `json:"policy"`
	Mode                        string                        `json:"mode"`
	RuleVersion                 string                        `json:"rule_version"`
	Pair                        DirectionalPair               `json:"pair"`
	NumericIncrease             int                           `json:"numeric_increase"`
	NumericDecrease             int                           `json:"numeric_decrease"`
	ContextDependent            int                           `json:"context_dependent"`
	TotalModifiedRowsConsidered int                           `json:"total_modified_rows_considered"`
	Note                        string                        `json:"note"`
	Scope                       string                        `json:"scope"`
	Rows                        []oracle2.BuildDirectionalRow `json:"rows"`
}

// computeBuildDirectional runs the shared cached build-pair loader and extracts
// all modified SpellEffect and SpellMisc rows (uncapped changes) plus their row
// discriminators and SpellName labels from the same snapshot SQLite files.
func computeBuildDirectional() (DirectionalBuildResponse, *buildDiffResult, error) {
	var out DirectionalBuildResponse
	pathA, pathB := buildDiffResolvePaths()
	res := buildDiffCompute(pathA, pathB)
	out.Policy = "build"
	out.Mode = "build"
	out.RuleVersion = oracle2.DirectionalRuleVersion
	out.Note = oracle2.DirectionalNote
	out.Scope = oracle2.DirectionalScope
	out.Rows = []oracle2.BuildDirectionalRow{}
	if !res.Available {
		return out, res, fmt.Errorf("%s", res.Reason)
	}
	out.Pair = DirectionalPair{
		From: DirectionalSideMeta{Build: res.From.Build, Path: res.From.Path, SHA256: res.From.SHA256, BuildKey: res.From.BuildKey},
		To:   DirectionalSideMeta{Build: res.To.Build, Path: res.To.Path, SHA256: res.To.SHA256, BuildKey: res.To.BuildKey},
	}

	var inputs []oracle2.BuildDirectionalInput
	tableOrder := map[string]int{"SpellEffect": 0, "SpellMisc": 1}
	for _, table := range []string{"SpellEffect", "SpellMisc"} {
		det, ok := res.Details[table]
		if !ok || det.Summary.Modified == 0 {
			continue
		}
		if len(det.AllModifiedRows) != det.Summary.Modified {
			return out, res, fmt.Errorf("%s uncapped modified rows %d != summary modified %d", table, len(det.AllModifiedRows), det.Summary.Modified)
		}
		for _, m := range det.AllModifiedRows {
			d, ok := det.rowDiscs[m.ID]
			if !ok {
				return out, res, fmt.Errorf("%s modified row %d missing captured discriminators", table, m.ID)
			}
			chs := make([]oracle2.BuildDirectionalChange, 0, len(m.Changes))
			for _, c := range m.Changes {
				chs = append(chs, oracle2.BuildDirectionalChange{Field: c.Field, Before: c.From, After: c.To})
			}
			inputs = append(inputs, oracle2.BuildDirectionalInput{
				Table:      table,
				RowID:      m.ID,
				SpellID:    d.SpellID,
				SpellName:  res.spellNames[d.SpellID],
				Effect:     d.Effect,
				EffectAura: d.EffectAura,
				Changes:    chs,
			})
		}
	}

	sort.SliceStable(inputs, func(i, j int) bool {
		ti, tj := tableOrder[inputs[i].Table], tableOrder[inputs[j].Table]
		if ti != tj {
			return ti < tj
		}
		return inputs[i].RowID < inputs[j].RowID
	})

	eval := oracle2.EvaluateBuildDirectionality(inputs)
	out.NumericIncrease = eval.NumericIncrease
	out.NumericDecrease = eval.NumericDecrease
	out.ContextDependent = eval.ContextDependent
	out.TotalModifiedRowsConsidered = eval.TotalModifiedRowsConsidered
	out.Rows = eval.Rows
	if out.Rows == nil {
		out.Rows = []oracle2.BuildDirectionalRow{}
	}
	return out, res, nil
}

// LoadBuildDirectionalView is the shared entry point for /api/v1/diff JSON. The
// boolean return reports snapshot availability; reason explains unavailability.
func LoadBuildDirectionalView() (DirectionalBuildResponse, bool, string) {
	payload, res, err := computeBuildDirectional()
	if err != nil {
		reason := err.Error()
		if res != nil && res.Reason != "" {
			reason = res.Reason
		}
		return payload, false, reason
	}
	return payload, true, ""
}

func handleBuildDirectional(w http.ResponseWriter, r *http.Request) {
	payload, res, err := computeBuildDirectional()
	if err != nil {
		reason := err.Error()
		if res != nil && res.Reason != "" {
			reason = res.Reason
		}
		meta := render.PageMeta{Title: "Directional change (rule)"}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_ = BuildDiffDirectionalPage(buildDirectionalVM{Meta: meta, Available: false, Reason: reason}).Render(r.Context(), w)
		return
	}
	fromBuild, toBuild := payload.Pair.From.Build, payload.Pair.To.Build
	provLine := fmt.Sprintf("Snapshot files %s (sha256:%s…) → %s (sha256:%s…); build_key %s → %s.",
		res.From.Path, shortSHA12(res.From.SHA256), res.To.Path, shortSHA12(res.To.SHA256),
		dashIfEmpty(res.From.BuildKey), dashIfEmpty(res.To.BuildKey))
	var inc, dec, ctx []oracle2.BuildDirectionalRow
	inc = make([]oracle2.BuildDirectionalRow, 0)
	dec = make([]oracle2.BuildDirectionalRow, 0)
	ctx = make([]oracle2.BuildDirectionalRow, 0)
	for _, row := range payload.Rows {
		switch row.Direction {
		case oracle2.DirectionalIncrease:
			inc = append(inc, row)
		case oracle2.DirectionalDecrease:
			dec = append(dec, row)
		default:
			ctx = append(ctx, row)
		}
	}
	vm := buildDirectionalVM{
		Meta:      render.PageMeta{Title: "Directional change (rule)", Build: toBuild},
		Available: true,
		FromBuild: fromBuild,
		ToBuild:   toBuild,
		ProvLine:  provLine,
		Payload:   payload,
		Groups: []buildDirectionalGroup{
			{Title: oracle2.DirectionalLabel + ": " + oracle2.DirectionalIncrease, Rows: inc},
			{Title: oracle2.DirectionalLabel + ": " + oracle2.DirectionalDecrease, Rows: dec},
			{Title: oracle2.DirectionalLabel + ": " + oracle2.DirectionalContextDep, Rows: ctx},
		},
		JSONHref: "/api/v1/diff?mode=build&view=directional",
		BackHref: "/diff?mode=build",
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = BuildDiffDirectionalPage(vm).Render(r.Context(), w)
}

func shortSHA12(s string) string {
	if len(s) < 12 {
		return s
	}
	return s[:12]
}
