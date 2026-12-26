package apiv1

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func npcRareStrPtr(s string) *string { return &s }

// npcRareClientBuild mirrors records.npcRareClientBuild: prefer this NPC's
// client name (or any client) statement build, falling back to the served
// build version when this NPC has no client-layer statements.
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

// computeNpcRareStatus is the pure positive-only rule mirrored 1:1 in records.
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

func npcRareAnyVal(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

// attachNpcRareFields sets all five rare_* keys documented on OpenAPI
// NpcRecord. It never mutates pre-existing keys (none of rare_* existed).
// On nil section querier or SectionStatements error it sets deterministic
// rare_status="unknown" with the four nullable keys set to null.
func attachNpcRareFields(ctx context.Context, sq sectionStatementQuerier, store Store, id string, ownStmts []oracle2.StatementRow, rows []oracle2.FieldRow, fields map[string]any) {
	if fields == nil {
		return
	}
	for _, k := range []string{"rare_status", "rare_src", "rare_build", "rare_commit", "rare_evidence"} {
		if _, exists := fields[k]; exists {
			return
		}
	}

	status := "unknown"
	var src, build, evidence *string
	if sq != nil {
		servedBuild := ""
		if store != nil {
			if info, err := store.BuildInfo(ctx); err == nil {
				servedBuild = info.Version
			}
		}
		if rareRows, err := sq.SectionStatements(ctx, []string{"npc_rare"}, []string{id}); err == nil {
			status, src, build, evidence = computeNpcRareStatus(npcRareClientBuild(ownStmts, servedBuild), rareRows)
		}
	}

	fields["rare_status"] = status
	fields["rare_src"] = npcRareAnyVal(src)
	fields["rare_build"] = npcRareAnyVal(build)
	fields["rare_commit"] = nil
	fields["rare_evidence"] = npcRareAnyVal(evidence)
}
