package records

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func syntheticServiceFlagsStmt(npcID, servicesJSON string) oracle2.StatementRow {
	return oracle2.StatementRow{
		GUID:        "npc:" + npcID + ":service_flags:1",
		Kind:        "npc",
		EntityID:    npcID,
		Property:    "service_flags",
		ValueJSON:   servicesJSON,
		Rank:        "normal",
		Layer:       "annot:foreverfraddons",
		Source:      "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / nsvc",
		TargetBuild: "1.60.1.71542",
	}
}

func TestNPCServicesForStatementsAndRender(t *testing.T) {
	raw := `{"flags":["q","r","v"],"services":["quest_giver","repair","vendor"],"count":3,"derivation":"server_npcflag","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / nsvc","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	vm := NPCServicesForStatements([]oracle2.StatementRow{syntheticServiceFlagsStmt("100", raw)})
	if vm == nil {
		t.Fatal("NPCServicesForStatements = nil, want Services VM")
	}
	if len(vm.Entries) != 3 {
		t.Fatalf("entries = %d, want 3", len(vm.Entries))
	}
	wantCodes := []string{"quest_giver", "repair", "vendor"}
	wantLabels := []string{"Quest giver", "Repairs", "Vendor"}
	for i, e := range vm.Entries {
		if e.Code != wantCodes[i] || e.Label != wantLabels[i] {
			t.Errorf("entry[%d] = %+v, want code=%s label=%s", i, e, wantCodes[i], wantLabels[i])
		}
	}
	var buf bytes.Buffer
	if err := NPCServicesSection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render NPCServicesSection: %v", err)
	}
	html := buf.String()
	for _, needle := range []string{
		`data-section="npc-services"`, `aria-label="Services"`, ">Services<",
		`data-service-entry="1"`, `data-service-code="quest_giver"`, "Quest giver",
		"Repairs", "Vendor",
		"server-derived flags, not a player-observed census in Forever",
		"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)",
		"annot:foreverfraddons", "1.60.1.71542", "server_npcflag",
	} {
		if !strings.Contains(html, needle) {
			t.Errorf("Services HTML missing %q:\n%s", needle, html)
		}
	}
	if got := strings.Count(html, `data-service-entry="1"`); got != len(vm.Entries) {
		t.Errorf("rendered service entries = %d, want %d", got, len(vm.Entries))
	}
	if strings.Contains(strings.ToLower(html), "wowhead") {
		t.Errorf("Services HTML must never mention wowhead: %s", html)
	}

	// NPC without a service_flags statement gets no Services block.
	if got := NPCServicesForStatements([]oracle2.StatementRow{{Kind: "npc", EntityID: "101", Property: "name", ValueJSON: `"Synthetic NPC"`}}); got != nil {
		t.Errorf("NPC without service_flags must yield nil VM, got %+v", got)
	}

	// attachNPCServicesDisplay wires the VM onto the detail view model.
	dvm := &DetailViewModel{ID: "100"}
	attachNPCServicesDisplay(dvm, "100", []oracle2.StatementRow{syntheticServiceFlagsStmt("100", raw)})
	if dvm.NPCServices == nil || len(dvm.NPCServices.Entries) != 3 {
		t.Errorf("attachNPCServicesDisplay did not attach VM: %+v", dvm.NPCServices)
	}
	empty := &DetailViewModel{ID: "101"}
	attachNPCServicesDisplay(empty, "101", nil)
	if empty.NPCServices != nil {
		t.Errorf("no-flag NPC must not get a Services VM: %+v", empty.NPCServices)
	}
}
