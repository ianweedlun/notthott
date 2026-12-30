package apiv1

import "github.com/ianweedlun/notthott/head/internal/oracle2"

// attachSectionNpcServices adds the additive NPC Services fields from the held
// annot:foreverfraddons npc.service_flags statement (server npcflag-derived
// service flags — never player-observed). Only new keys are added; when the
// NPC holds no valid service_flags statement the fields are omitted entirely
// (matching sibling optional section behavior like crafted_by).
func attachSectionNpcServices(id string, ownStmts []oracle2.StatementRow, fields map[string]any) {
	if fields == nil {
		return
	}
	st, svc, ok := oracle2.SelectNPCServicesStatement(ownStmts)
	if !ok {
		return
	}
	entries := make([]map[string]any, 0, len(svc.Services))
	for _, code := range svc.Services {
		entries = append(entries, map[string]any{
			"code":  code,
			"label": oracle2.NPCServiceLabel(code),
		})
	}
	fields["services"] = entries
	fields["services_total"] = len(entries)
	fields["service_provenance"] = map[string]any{
		"layer":        st.Layer,
		"derivation":   svc.Derivation,
		"attribution":  svc.Attribution,
		"target_build": svc.TargetBuild,
	}
}
