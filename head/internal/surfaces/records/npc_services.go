package records

import "github.com/ianweedlun/notthott/head/internal/oracle2"

// Additive NPC Services block from the held annot:foreverfraddons
// npc.service_flags statement (server npcflag-derived service flags — never a
// player-observed census in Forever). The service count rendered in the block
// equals the record API fields.services_total by construction.

type NPCServicesEntryVM struct {
	Code  string
	Label string
}

type NPCServicesVM struct {
	Entries     []NPCServicesEntryVM
	Layer       string
	TargetBuild string
	Attribution string
	Note        string
}

// NPCServicesNote is the honest provenance note rendered on the page and
// echoed in prose: server npcflag derived flags, not player-observed.
const NPCServicesNote = "Server-derived npcflag flags (derivation server_npcflag) — server-derived flags, not a player-observed census in Forever."

// NPCServicesForStatements builds the Services block VM from an NPC's entity
// statements. Returns nil when no valid npc.service_flags statement exists.
func NPCServicesForStatements(stmts []oracle2.StatementRow) *NPCServicesVM {
	st, svc, ok := oracle2.SelectNPCServicesStatement(stmts)
	if !ok {
		return nil
	}
	entries := make([]NPCServicesEntryVM, 0, len(svc.Services))
	for _, code := range svc.Services {
		entries = append(entries, NPCServicesEntryVM{Code: code, Label: oracle2.NPCServiceLabel(code)})
	}
	if len(entries) == 0 {
		return nil
	}
	return &NPCServicesVM{
		Entries:     entries,
		Layer:       st.Layer,
		TargetBuild: svc.TargetBuild,
		Attribution: svc.Attribution,
		Note:        NPCServicesNote,
	}
}

// attachNPCServicesDisplay sets vm.NPCServices when the NPC holds service flags;
// otherwise the block is omitted (no Services section rendered).
func attachNPCServicesDisplay(vm *DetailViewModel, id string, ownStmts []oracle2.StatementRow) {
	if vm == nil {
		return
	}
	vm.NPCServices = NPCServicesForStatements(ownStmts)
}
