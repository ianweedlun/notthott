package apiv1

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func assertFieldsHaveNoProvenanceKeys(t *testing.T, body map[string]any) map[string]any {
	t.Helper()
	if _, present := body["provenance"]; present {
		t.Fatalf("default response must omit top-level provenance, got %v", body["provenance"])
	}
	fields, ok := body["fields"].(map[string]any)
	if !ok {
		t.Fatalf("body.fields = %T, want map[string]any", body["fields"])
	}
	for k := range fields {
		if k == "provenance" || strings.HasSuffix(k, "_provenance") {
			t.Errorf("default fields must omit provenance key %q (value %v)", k, fields[k])
		}
	}
	layers, ok := body["layers"].(map[string]any)
	if !ok || len(layers) == 0 {
		t.Errorf("layers availability map must be left intact, got %v", body["layers"])
	}
	return fields
}

func TestCleanUIAPINPCDefaultOmitsAndOptInReturnsProvenance(t *testing.T) {
	base := buildNPCServicesSectionStore() // NPC 500 carries service_flags -> service_provenance
	res := syntheticTaughtSpellsAPIResult(5)
	s := &npcTaughtSpellsStore{
		sectionParityStore: base,
		resByNPC:           map[int64]*oracle2.TaughtSpellsForNPC{500: res},
	}

	// Default request: provenance maps omitted, game fields and availability layers intact.
	code, defBody, _ := doSectionParityReq(t, s, "GET", "/api/v1/npcs/500")
	requireStatus(t, code, http.StatusOK, "/api/v1/npcs/500")
	validateSchema(t, defBody, "NpcRecord")
	defFields := assertFieldsHaveNoProvenanceKeys(t, defBody)
	for _, k := range []string{"taught_spells_provenance", "service_provenance"} {
		if _, present := defFields[k]; present {
			t.Fatalf("default NPC fields must omit %s", k)
		}
	}
	if nc, present := defFields["name_conflict"]; present {
		if _, ok := nc.(bool); !ok {
			t.Errorf("fields.name_conflict boolean must be kept when present, got %T (%v)", nc, nc)
		}
	}
	arr, ok := defFields["taught_spells"].([]any)
	if !ok || len(arr) != 5 {
		t.Fatalf("default fields.taught_spells = %v, want 5 entries", defFields["taught_spells"])
	}
	if total, ok := defFields["taught_spells_total"].(float64); !ok || int(total) != 5 {
		t.Fatalf("default fields.taught_spells_total = %v, want 5", defFields["taught_spells_total"])
	}
	if services, ok := defFields["services"].([]any); !ok || len(services) != 3 {
		t.Fatalf("default fields.services = %v, want 3 entries", defFields["services"])
	}
	if defFields["name"] != "Synthetic Services NPC" {
		t.Errorf("default fields.name = %v", defFields["name"])
	}

	// Opt-in ?provenance=1: provenance maps return verbatim with expected PG-derived content.
	pcode, pBody, _ := doSectionParityReq(t, s, "GET", "/api/v1/npcs/500?provenance=1")
	requireStatus(t, pcode, http.StatusOK, "/api/v1/npcs/500?provenance=1")
	validateSchema(t, pBody, "NpcRecord")
	prov, ok := pBody["provenance"].(map[string]any)
	if !ok || len(prov) == 0 {
		t.Fatalf("?provenance=1 top-level provenance = %T (%v), want non-empty map", pBody["provenance"], pBody["provenance"])
	}
	if _, ok := prov["name"].(map[string]any); !ok {
		t.Errorf("?provenance=1 provenance.name = %v, want map", prov["name"])
	}
	pFields := pBody["fields"].(map[string]any)
	tsProv, ok := pFields["taught_spells_provenance"].(map[string]any)
	if !ok {
		t.Fatalf("?provenance=1 fields.taught_spells_provenance = %T, want map", pFields["taught_spells_provenance"])
	}
	if tsProv["layer"] != "test:synth-trainer-layer" ||
		tsProv["source"] != "test:synth-trainer-source" ||
		tsProv["target_build"] != "1.60.1.test" ||
		tsProv["attribution"] != "Test PG Attribution Credit (GPL-3.0; CC BY-SA 4.0)" {
		t.Errorf("?provenance=1 taught_spells_provenance content mismatch: %v", tsProv)
	}
	svcProv, ok := pFields["service_provenance"].(map[string]any)
	if !ok || svcProv["layer"] != "annot:foreverfraddons" || svcProv["derivation"] != "server_npcflag" {
		t.Errorf("?provenance=1 service_provenance = %v", pFields["service_provenance"])
	}
	if !reflect.DeepEqual(pFields["taught_spells"], arr) || pFields["taught_spells_total"] != float64(5) {
		t.Errorf("game data changed between default and ?provenance=1: %v vs %v", pFields["taught_spells_total"], defFields["taught_spells_total"])
	}
}

func TestCleanUIAPIItemAndQuestDefaultOmitProvenance(t *testing.T) {
	s := buildSectionParityStore()
	s.rows["item/19019"] = []oracle2.FieldRow{
		secField("item", "19019", "name", `"Thunderfury"`, "client"),
		secField("item", "19019", "item_level", `80`, "client"),
	}
	s.own["item/19019"] = []oracle2.StatementRow{
		secStmt("item", "19019", "name", `"Thunderfury"`, "client"),
	}
	s.rows["quest/349"] = []oracle2.FieldRow{
		secField("quest", "349", "title", `"Synthetic Quest 349"`, "client"),
	}
	s.own["quest/349"] = []oracle2.StatementRow{
		secStmt("quest", "349", "title", `"Synthetic Quest 349"`, "client"),
	}

	for _, tc := range []struct {
		path       string
		schema     string
		fieldKey   string
		fieldValue string
	}{
		{"/api/v1/items/19019", "ItemRecord", "name", "Thunderfury"},
		{"/api/v1/quests/349", "QuestRecord", "title", "Synthetic Quest 349"},
	} {
		code, body, _ := doSectionParityReq(t, s, "GET", tc.path)
		requireStatus(t, code, http.StatusOK, tc.path)
		validateSchema(t, body, tc.schema)
		fields := assertFieldsHaveNoProvenanceKeys(t, body)
		if fields[tc.fieldKey] != tc.fieldValue {
			t.Errorf("%s default fields.%s = %v, want %q", tc.path, tc.fieldKey, fields[tc.fieldKey], tc.fieldValue)
		}

		pcode, pBody, _ := doSectionParityReq(t, s, "GET", tc.path+"?provenance=1")
		requireStatus(t, pcode, http.StatusOK, tc.path+"?provenance=1")
		validateSchema(t, pBody, tc.schema)
		prov, ok := pBody["provenance"].(map[string]any)
		if !ok || prov[tc.fieldKey] == nil {
			t.Errorf("%s?provenance=1 must include provenance.%s, got %v", tc.path, tc.fieldKey, pBody["provenance"])
		}
		if pBody["fields"].(map[string]any)[tc.fieldKey] != tc.fieldValue {
			t.Errorf("%s?provenance=1 fields.%s changed", tc.path, tc.fieldKey)
		}
	}
}

func TestIncludeProvenanceQueryParsing(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want bool
	}{
		{"http://example.test/api/v1/npcs/328", false},
		{"http://example.test/api/v1/npcs/328?provenance=0", false},
		{"http://example.test/api/v1/npcs/328?provenance=true", false},
		{"http://example.test/api/v1/npcs/328?provenance=1", true},
	} {
		req, err := http.NewRequest(http.MethodGet, tc.raw, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := includeProvenance(req); got != tc.want {
			t.Errorf("includeProvenance(%q) = %v, want %v", tc.raw, got, tc.want)
		}
	}
}
