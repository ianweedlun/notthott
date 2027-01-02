package apiv1

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

func buildNPCServicesSectionStore() *sectionParityStore {
	base := buildSectionParityStore()
	raw := `{"flags":["q","r","v"],"services":["quest_giver","repair","vendor"],"count":3,"derivation":"server_npcflag","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / nsvc","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	base.rows["npc/500"] = []oracle2.FieldRow{
		secField("npc", "500", "name", `"Synthetic Services NPC"`, "client"),
		secField("npc", "500", "service_flags", raw, "annot:foreverfraddons"),
	}
	base.own["npc/500"] = []oracle2.StatementRow{
		secStmt("npc", "500", "name", `"Synthetic Services NPC"`, "client"),
		{
			GUID: "npc:500:service_flags:1", Kind: "npc", EntityID: "500", Property: "service_flags",
			ValueJSON: raw, Rank: "normal", Layer: "annot:foreverfraddons",
			Source:      "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / nsvc",
			TargetBuild: "1.60.1.71542",
		},
	}
	// NPC 501 exists with no service_flags row.
	base.rows["npc/501"] = []oracle2.FieldRow{
		secField("npc", "501", "name", `"Synthetic No-Flag NPC"`, "client"),
	}
	base.own["npc/501"] = []oracle2.StatementRow{
		secStmt("npc", "501", "name", `"Synthetic No-Flag NPC"`, "client"),
	}
	return base
}

func TestSectionNPCServicesAPIParityWithHTML(t *testing.T) {
	s := buildNPCServicesSectionStore()
	code, body, raw := doSectionParityReq(t, s, "GET", "/api/v1/npcs/500?provenance=1")
	requireStatus(t, code, 200, "/api/v1/npcs/500?provenance=1")
	validateSchema(t, body, "NpcRecord")
	fields := body["fields"].(map[string]any)

	services, ok := fields["services"].([]any)
	if !ok {
		t.Fatalf("fields.services = %T, want array", fields["services"])
	}
	if total, _ := fields["services_total"].(float64); int(total) != len(services) || int(total) != 3 {
		t.Fatalf("services_total = %v, len(services) = %d, want 3", fields["services_total"], len(services))
	}
	want := []struct{ code, label string }{
		{"quest_giver", "Quest giver"},
		{"repair", "Repairs"},
		{"vendor", "Vendor"},
	}
	for i, w := range want {
		m, _ := services[i].(map[string]any)
		if m["code"] != w.code || m["label"] != w.label {
			t.Errorf("services[%d] = %v, want code %s label %s", i, m, w.code, w.label)
		}
	}
	prov, ok := fields["service_provenance"].(map[string]any)
	if !ok {
		t.Fatalf("service_provenance missing: %v", fields)
	}
	if prov["layer"] != "annot:foreverfraddons" || prov["derivation"] != "server_npcflag" ||
		prov["attribution"] != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" ||
		prov["target_build"] != "1.60.1.71542" {
		t.Errorf("service_provenance = %v", prov)
	}
	if strings.Contains(strings.ToLower(string(raw)), "wowhead") {
		t.Errorf("NPC API body must never mention wowhead")
	}

	// Same fixture -> HTML Services block count equals fields.services_total.
	vm := records.NPCServicesForStatements(s.own["npc/500"])
	if vm == nil {
		t.Fatal("HTML Services VM nil for NPC 500")
	}
	var buf bytes.Buffer
	if err := records.NPCServicesSection(*vm).Render(context.Background(), &buf); err != nil {
		t.Fatalf("render NPCServicesSection: %v", err)
	}
	if got := strings.Count(buf.String(), `data-service-entry="1"`); got != int(fields["services_total"].(float64)) {
		t.Errorf("HTML service entries = %d, API services_total = %v", got, fields["services_total"])
	}

	// NPC without a service_flags row: fields omitted entirely and HTML nil.
	code2, body2, raw2 := doSectionParityReq(t, s, "GET", "/api/v1/npcs/501?provenance=1")
	requireStatus(t, code2, 200, "/api/v1/npcs/501?provenance=1")
	validateSchema(t, body2, "NpcRecord")
	fields2 := body2["fields"].(map[string]any)
	for _, k := range []string{"services", "services_total", "service_provenance"} {
		if _, present := fields2[k]; present {
			t.Errorf("no-flag NPC must omit fields.%s, got %v", k, fields2[k])
		}
	}
	if got := records.NPCServicesForStatements(s.own["npc/501"]); got != nil {
		t.Errorf("no-flag NPC must have no HTML Services block: %+v", got)
	}
	if strings.Contains(strings.ToLower(string(raw2)), "wowhead") {
		t.Errorf("no-flag NPC API body must never mention wowhead")
	}
}
