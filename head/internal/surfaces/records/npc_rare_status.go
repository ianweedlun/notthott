package records

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

// npcRareListedText is the positive-only label rendered on HTML record pages
// when the NPC is in the curated ForeverDB rarenpc set on the served build.
const npcRareListedText = "Listed in ForeverDB rarenpc set"

func npcRareStrPtr(s string) *string { return &s }

// npcRareClientBuild resolves the served client build from this NPC's client
// name statement (or any client statement), falling back to the served build
// version when this NPC has no client-layer rows (true for most NPCs, whose
// names come from world:questie while npc_rare is pinned to the client build).
func npcRareClientBuild(ownStmts []oracle2.StatementRow, fallbackBuild string) string {
	for _, st := range ownStmts {
		if st.Layer == "client" && st.Property == "name" && st.TargetBuild != "" {
			return st.TargetBuild
		}
	}
	for _, st := range ownStmts {
		if st.Layer == "client" && st.TargetBuild != "" {
			return st.TargetBuild
		}
	}
	return fallbackBuild
}

// computeNpcRareStatus is the pure positive-only rule mirrored 1:1 in apiv1.
// Only community:foreverdb status rows are considered; stale/build-drift or
// unparseable rows yield "unknown" and never a positive badge. commit is
// intentionally never fabricated (always omitted/null from StatementRow).
func computeNpcRareStatus(clientBuild string, rareStmts []oracle2.StatementRow) (status string, src, build, evidence *string) {
	var cand *oracle2.StatementRow
	for i := range rareStmts {
		st := &rareStmts[i]
		if st.Kind == "npc_rare" && st.Property == "status" && st.Layer == "community:foreverdb" {
			cand = st
			break
		}
	}
	if cand == nil {
		return "unknown", nil, nil, nil
	}
	var val string
	if err := json.Unmarshal([]byte(cand.ValueJSON), &val); err != nil || (val != "listed" && val != "not_listed") {
		return "unknown", nil, nil, nil
	}
	if clientBuild == "" || cand.TargetBuild == "" || cand.TargetBuild != clientBuild {
		var b *string
		if cand.TargetBuild != "" {
			b = npcRareStrPtr(cand.TargetBuild)
		}
		return "unknown", npcRareStrPtr(cand.Layer), b, nil
	}
	return val, npcRareStrPtr(cand.Layer), npcRareStrPtr(cand.TargetBuild),
		npcRareStrPtr(fmt.Sprintf("%s · target build %s · retrieved %s", cand.Source, cand.TargetBuild, cand.RetrievedAt))
}

// attachNpcRareDisplay appends the "Rare status" field row ONLY when the NPC is
// positively listed in the ForeverDB rarenpc set on the served client build.
// Best-effort: nil vm/stmts source, query error, not_listed, or unknown all
// leave vm untouched so no negative verdict or stale badge is rendered.
func attachNpcRareDisplay(ctx context.Context, vm *DetailViewModel, id string, ownStmts []oracle2.StatementRow, stmtSrc StatementQuerier, servedBuild string) {
	if vm == nil || stmtSrc == nil {
		return
	}
	rows, err := stmtSrc.QueryStatementsByKinds(ctx, []string{"npc_rare"}, []string{id})
	if err != nil {
		return
	}
	filtered := make([]oracle2.StatementRow, 0, 1)
	for _, st := range rows {
		if st.Kind == "npc_rare" && st.Property == "status" && st.Layer == "community:foreverdb" {
			filtered = append(filtered, st)
		}
	}
	status, _, _, _ := computeNpcRareStatus(npcRareClientBuild(ownStmts, servedBuild), filtered)
	if status != "listed" || len(filtered) == 0 {
		return
	}
	st := filtered[0]
	vm.Fields = append(vm.Fields, DetailField{
		Property: "rare_status",
		Label:    "Rare status",
		Status:   "present",
		Text:     npcRareListedText,
		HasProv:  true,
		ProvRow: oracle2.FieldRow{
			Kind:           "npc",
			EntityID:       id,
			Property:       "rare_status",
			ValueJSON:      st.ValueJSON,
			Rank:           st.Rank,
			Layer:          st.Layer,
			Source:         st.Source,
			TargetBuild:    st.TargetBuild,
			StatementCount: 1,
		},
		Statements: filtered,
	})
}
