package oracle2

import (
	"reflect"
	"strings"
	"testing"
)

func TestNPCServiceLabelsAndOrder(t *testing.T) {
	want := map[string]string{
		"vendor":        "Vendor",
		"repair":        "Repairs",
		"innkeeper":     "Innkeeper",
		"trainer":       "Trainer",
		"banker":        "Banker",
		"auctioneer":    "Auctioneer",
		"stable_master": "Stable master",
		"flight_master": "Flight master",
		"quest_giver":   "Quest giver",
	}
	for code, label := range want {
		if got := NPCServiceLabel(code); got != label {
			t.Errorf("NPCServiceLabel(%q) = %q, want %q", code, got, label)
		}
	}
	if got := NPCServiceLabel("unknown"); got != "" {
		t.Errorf("NPCServiceLabel(unknown) = %q, want empty", got)
	}
	got := NormalizeNPCServices([]string{"vendor", "repair", "vendor", "bogus", "auctioneer"})
	wantOrder := []string{"auctioneer", "repair", "vendor"}
	if !reflect.DeepEqual(got, wantOrder) {
		t.Errorf("NormalizeNPCServices = %v, want %v", got, wantOrder)
	}
}

func TestParseNPCServicesValue(t *testing.T) {
	raw := `{"flags":["v","q","v"],"services":["vendor","quest_giver","vendor"],"count":2,"derivation":"server_npcflag","attribution":"Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)","source":"foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / nsvc","target_build":"1.60.1.71542","slice_build":"2026-12-29","source_commit":"4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381"}`
	v, ok := ParseNPCServicesValue(raw)
	if !ok {
		t.Fatal("ParseNPCServicesValue rejected valid payload")
	}
	if !reflect.DeepEqual(v.Services, []string{"quest_giver", "vendor"}) {
		t.Errorf("services = %v, want [quest_giver vendor]", v.Services)
	}
	if !reflect.DeepEqual(v.Flags, []string{"q", "v"}) {
		t.Errorf("flags = %v, want [q v]", v.Flags)
	}
	if v.Derivation != "server_npcflag" || v.TargetBuild != "1.60.1.71542" {
		t.Errorf("derivation/build = %q/%q", v.Derivation, v.TargetBuild)
	}
	if strings.Contains(strings.ToLower(raw), "wowhead") {
		t.Fatal("test fixture must not mention wowhead")
	}
	// Unknown-only services are rejected (never guessed codes).
	if _, ok := ParseNPCServicesValue(`{"services":["bogus"],"count":1}`); ok {
		t.Error("unknown-only services payload should be rejected")
	}
	if _, ok := ParseNPCServicesValue(`not json`); ok {
		t.Error("malformed payload should be rejected")
	}
}

func TestSelectNPCServicesStatementPrefersAnnotationLayer(t *testing.T) {
	valid := `{"services":["vendor"],"flags":["v"],"count":1,"derivation":"server_npcflag"}`
	other := `{"services":["banker"],"flags":["b"],"count":1,"derivation":"other"}`
	stmts := []StatementRow{
		{GUID: "npc:1:service_flags:1", Kind: "npc", EntityID: "1", Property: "service_flags", ValueJSON: other, Layer: "client"},
		{GUID: "npc:1:service_flags:2", Kind: "npc", EntityID: "1", Property: "service_flags", ValueJSON: valid, Layer: "annot:foreverfraddons"},
	}
	st, svc, ok := SelectNPCServicesStatement(stmts)
	if !ok || st.Layer != "annot:foreverfraddons" || svc.Layer != "annot:foreverfraddons" {
		t.Fatalf("selected st=%+v svc=%+v ok=%v, want annotation layer", st, svc, ok)
	}
	if !reflect.DeepEqual(svc.Services, []string{"vendor"}) {
		t.Errorf("services = %v", svc.Services)
	}
	if _, _, ok := SelectNPCServicesStatement([]StatementRow{{Kind: "npc", Property: "name", ValueJSON: `"x"`}}); ok {
		t.Error("no service_flags statement should yield ok=false")
	}
}
