package apiv1

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/ianweedlun/notthott/head/internal/oracle2"
	"github.com/ianweedlun/notthott/head/internal/surfaces/records"
)

type npcTaughtSpellsStore struct {
	*sectionParityStore
	resByNPC map[int64]*oracle2.TaughtSpellsForNPC
	err      error
	block    bool
}

func (s *npcTaughtSpellsStore) TaughtSpellsForNPC(ctx context.Context, npcID int64) (*oracle2.TaughtSpellsForNPC, error) {
	if s.block {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if s.err != nil {
		return nil, s.err
	}
	if res, ok := s.resByNPC[npcID]; ok {
		return res, nil
	}
	return &oracle2.TaughtSpellsForNPC{Rows: []oracle2.TaughtSpellEntry{}}, nil
}

func syntheticTaughtSpellsAPIResult(n int) *oracle2.TaughtSpellsForNPC {
	rows := make([]oracle2.TaughtSpellEntry, 0, n)
	for i := 0; i < n; i++ {
		rows = append(rows, oracle2.TaughtSpellEntry{
			SpellID:     int64(770001 + i),
			Name:        fmt.Sprintf("API Synthetic Spell %d", i+1),
			Level:       (i % 12) + 1,
			CostCopper:  int64(1000 + i*10),
			Layer:       "test:synth-trainer-layer",
			Source:      "test:synth-trainer-source",
			TargetBuild: "1.60.1.test",
			Attribution: "Test PG Attribution Credit (GPL-3.0; CC BY-SA 4.0)",
		})
	}
	// One unnamed row and one unknown-cost/zero-level row to pin consistent keys.
	if n > 2 {
		rows[1].Name = ""
		rows[2].Level = 0
		rows[2].CostCopper = 0
	}
	return &oracle2.TaughtSpellsForNPC{Rows: rows}
}

var taughtSpellsAPIKeys = []string{"taught_spells", "taught_spells_total", "taught_spells_provenance"}

func assertTaughtSpellsKeysAbsent(t *testing.T, fields map[string]any) {
	t.Helper()
	for _, k := range taughtSpellsAPIKeys {
		if v, present := fields[k]; present {
			t.Errorf("expected fields.%s omitted, got %v", k, v)
		}
	}
}

func TestNPCAPIWithAndWithoutTaughtSpellsOptionalInterface(t *testing.T) {
	base := buildSectionParityStore()
	base.rows["npc/880101"] = []oracle2.FieldRow{secField("npc", "880101", "name", `"API Trainer"`, "client")}
	base.rows["npc/880102"] = []oracle2.FieldRow{secField("npc", "880102", "name", `"API Non-Trainer"`, "client")}

	// Control: Store mock without optional interface -> all keys omitted, byte-identical.
	if _, ok := interface{}(base).(taughtSpellsQuerier); ok {
		t.Fatal("sectionParityStore must not implement taughtSpellsQuerier")
	}
	codeBare, bodyBare, rawBare := doSectionParityReq(t, base, "GET", "/api/v1/npcs/880101?provenance=1")
	requireStatus(t, codeBare, 200, "/api/v1/npcs/880101?provenance=1")
	validateSchema(t, bodyBare, "NpcRecord")
	assertTaughtSpellsKeysAbsent(t, bodyBare["fields"].(map[string]any))

	// Control non-trainer body from base mock (for byte-identical comparison later).
	codeBareNT, bodyBareNT, rawBareNT := doSectionParityReq(t, base, "GET", "/api/v1/npcs/880102")
	requireStatus(t, codeBareNT, 200, "/api/v1/npcs/880102")
	validateSchema(t, bodyBareNT, "NpcRecord")

	// Store mock WITH optional interface: trainer NPC 880101 has 35 taught spells.
	res35 := syntheticTaughtSpellsAPIResult(35)
	s := &npcTaughtSpellsStore{
		sectionParityStore: base,
		resByNPC:           map[int64]*oracle2.TaughtSpellsForNPC{880101: res35},
	}
	code, body, raw := doSectionParityReq(t, s, "GET", "/api/v1/npcs/880101?provenance=1")
	requireStatus(t, code, 200, "/api/v1/npcs/880101 (with taught spells)")
	validateSchema(t, body, "NpcRecord")
	fields := body["fields"].(map[string]any)

	arr, ok := fields["taught_spells"].([]any)
	if !ok {
		t.Fatalf("fields.taught_spells = %T, want []any", fields["taught_spells"])
	}
	if len(arr) != 35 {
		t.Fatalf("len(taught_spells) = %d, want 35 (API returns full array, not 30-row preview)", len(arr))
	}
	total, ok := fields["taught_spells_total"].(float64)
	if !ok || int(total) != 35 || int(total) != len(arr) {
		t.Fatalf("fields.taught_spells_total = %v (%T), want float64 35 == len(arr)", fields["taught_spells_total"], fields["taught_spells_total"])
	}
	seenIDs := map[float64]bool{}
	for i, item := range arr {
		m, ok := item.(map[string]any)
		if !ok {
			t.Fatalf("taught_spells[%d] = %T, want object", i, item)
		}
		if len(m) != 4 {
			t.Fatalf("taught_spells[%d] key count = %d, want exact 4 keys: %v", i, len(m), m)
		}
		sid, sidOK := m["spell_id"].(float64)
		nm, nmOK := m["name"].(string)
		lv, lvOK := m["level"].(float64)
		cc, ccOK := m["cost_copper"].(float64)
		if !sidOK || !nmOK || !lvOK || !ccOK {
			t.Fatalf("taught_spells[%d] value types wrong: %T %T %T %T", i, m["spell_id"], m["name"], m["level"], m["cost_copper"])
		}
		if seenIDs[sid] {
			t.Errorf("duplicate spell_id %v in API taught_spells", sid)
		}
		seenIDs[sid] = true
		if i == 1 && nm != "" {
			t.Errorf("entry 1 name = %q, want empty string for unnamed spell from PG absence", nm)
		}
		if i == 2 && (lv != 0 || cc != 0) {
			t.Errorf("entry 2 level/cost = %v/%v, want 0/0 consistent keys present", lv, cc)
		}
	}

	prov, ok := fields["taught_spells_provenance"].(map[string]any)
	if !ok {
		t.Fatalf("fields.taught_spells_provenance = %T, want map[string]any", fields["taught_spells_provenance"])
	}
	if prov["layer"] != "test:synth-trainer-layer" ||
		prov["attribution"] != "Test PG Attribution Credit (GPL-3.0; CC BY-SA 4.0)" ||
		prov["target_build"] != "1.60.1.test" ||
		prov["source"] != "test:synth-trainer-source" {
		t.Errorf("taught_spells_provenance = %v (must come verbatim from PG result provenance)", prov)
	}

	if strings.Contains(strings.ToLower(string(raw)), "wowhead") {
		t.Error("API response body contains wowhead")
	}

	// Every pre-existing field is deep-equal to the base mock's fields (only the 3 new keys added).
	bareFields := bodyBare["fields"].(map[string]any)
	if len(fields) != len(bareFields)+3 {
		t.Errorf("fields key count = %d, bare = %d (want bare+3)", len(fields), len(bareFields))
	}
	for k, bv := range bareFields {
		if !reflect.DeepEqual(fields[k], bv) {
			t.Errorf("pre-existing field %q changed: got %v, bare %v", k, fields[k], bv)
		}
	}

	// HTML vs API parity: same shared result -> HTML VM total == taught_spells_total
	// and DOM taught-spell link count in <section id="taught-spells"> == taught_spells_total.
	vm := records.NPCTaughtSpellsForResult(res35, 880101)
	if vm == nil || vm.Total != int(total) || len(vm.Entries) != int(total) {
		t.Fatalf("HTML VM total = %+v, API taught_spells_total = %v", vm, total)
	}
	var htmlBuf bytes.Buffer
	if err := records.NPCTaughtSpellsSection(*vm).Render(context.Background(), &htmlBuf); err != nil {
		t.Fatal(err)
	}
	hdoc, err := goquery.NewDocumentFromReader(bytes.NewReader(htmlBuf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	sec := hdoc.Find("section#taught-spells")
	if got := sec.Find(`a[href^="/spells/"]`).Length(); got != int(total) {
		t.Errorf("HTML DOM taught-spell link count = %d, fields.taught_spells_total = %v", got, total)
	}
	// Every API row's spell_id is linked in the DOM and rendered as [Name] (or fallback when name "").
	for _, item := range arr {
		m := item.(map[string]any)
		idStr := fmt.Sprintf("%d", int64(m["spell_id"].(float64)))
		l := sec.Find(`a[href="/spells/` + idStr + `"]`)
		if l.Length() != 1 {
			t.Errorf("DOM link to /spells/%s count = %d, want 1", idStr, l.Length())
		} else if nm, _ := m["name"].(string); nm != "" && strings.TrimSpace(l.Text()) != "["+nm+"]" {
			t.Errorf("DOM link text = %q, want [%s]", strings.TrimSpace(l.Text()), nm)
		}
	}

	// Non-trainer NPC with mock WITH interface returns 0 -> keys omitted AND raw
	// JSON byte-identical to mock WITHOUT interface.
	codeNT, bodyNT, rawNT := doSectionParityReq(t, s, "GET", "/api/v1/npcs/880102")
	requireStatus(t, codeNT, 200, "/api/v1/npcs/880102 (capable store)")
	validateSchema(t, bodyNT, "NpcRecord")
	assertTaughtSpellsKeysAbsent(t, bodyNT["fields"].(map[string]any))
	if !bytes.Equal(rawBareNT, rawNT) {
		t.Errorf("non-trainer API JSON not byte-identical before/after:\n%s\nvs\n%s", rawBareNT, rawNT)
	}
	if strings.Contains(strings.ToLower(string(rawNT)), "wowhead") {
		t.Error("non-trainer API response contains wowhead")
	}

	// Manifest untouched between bare and capable stores.
	_, _, rawManifestBare := doSectionParityReq(t, base, "GET", "/api/v1/manifest")
	_, _, rawManifestCap := doSectionParityReq(t, s, "GET", "/api/v1/manifest")
	if !bytes.Equal(rawManifestBare, rawManifestCap) {
		t.Errorf("/api/v1/manifest changed:\n%s\nvs\n%s", rawManifestBare, rawManifestCap)
	}
	if bytes.Contains(rawBare, []byte("taught_spells")) {
		t.Errorf("bare mock response unexpectedly mentions taught_spells: %s", rawBare)
	}
}

func TestNPCAPITaughtSpellsFailOpenOnErrorAndTimeout(t *testing.T) {
	base := buildSectionParityStore()
	base.rows["npc/880201"] = []oracle2.FieldRow{secField("npc", "880201", "name", `"API Fault Trainer"`, "client")}

	codeBare, bodyBare, rawBare := doSectionParityReq(t, base, "GET", "/api/v1/npcs/880201")
	requireStatus(t, codeBare, 200, "bare fault control")
	assertTaughtSpellsKeysAbsent(t, bodyBare["fields"].(map[string]any))

	// Error from optional querier -> HTTP 200, all keys omitted, byte-identical JSON.
	errStore := &npcTaughtSpellsStore{
		sectionParityStore: base,
		err:                errors.New("simulated taught-spells SQL failure"),
	}
	codeErr, bodyErr, rawErr := doSectionParityReq(t, errStore, "GET", "/api/v1/npcs/880201")
	requireStatus(t, codeErr, 200, "/api/v1/npcs/880201 under taught-spells query error")
	validateSchema(t, bodyErr, "NpcRecord")
	fieldsErr := bodyErr["fields"].(map[string]any)
	assertTaughtSpellsKeysAbsent(t, fieldsErr)
	if fieldsErr["name"] != "API Fault Trainer" {
		t.Errorf("base name field affected by taught-spells error: %v", fieldsErr["name"])
	}
	if !bytes.Equal(rawBare, rawErr) {
		t.Errorf("error response JSON differs from bare mock:\n%s\nvs\n%s", rawBare, rawErr)
	}

	// Timeout from optional querier -> HTTP 200, all keys omitted, no error text.
	blkStore := &npcTaughtSpellsStore{
		sectionParityStore: base,
		block:              true,
	}
	// Attach optional interface method path with context timeout by direct attach call
	// with a short deadline so the blocking mock returns ctx.Err() promptly.
	fieldsDirect := map[string]any{"name": "API Fault Trainer"}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	attachSectionNpcTaughtSpells(ctx, blkStore, "880201", fieldsDirect)
	assertTaughtSpellsKeysAbsent(t, fieldsDirect)
	if fieldsDirect["name"] != "API Fault Trainer" || len(fieldsDirect) != 1 {
		t.Errorf("timeout attach mutated pre-existing fields: %v", fieldsDirect)
	}
	for _, k := range taughtSpellsAPIKeys {
		if b, _ := json.Marshal(fieldsDirect[k]); strings.Contains(string(b), "deadline") {
			t.Errorf("timeout error text leaked into fields.%s", k)
		}
	}
}

func TestNPCAPITaughtSpellsOpenAPIDocumentsOptionalFields(t *testing.T) {
	spec := loadSpecDoc()
	schemas := spec["components"].(map[string]any)["schemas"].(map[string]any)
	npcRec := schemas["NpcRecord"].(map[string]any)
	var props map[string]any
	for _, sub := range npcRec["allOf"].([]any) {
		m := sub.(map[string]any)
		if p, ok := m["properties"].(map[string]any); ok {
			if f, ok := p["fields"].(map[string]any); ok {
				props = f["properties"].(map[string]any)
			}
		}
	}
	if props == nil {
		t.Fatal("NpcRecord.fields.properties missing")
	}
	for _, k := range taughtSpellsAPIKeys {
		def, ok := props[k].(map[string]any)
		if !ok {
			t.Fatalf("openapi.json NpcRecord.fields.properties missing %s", k)
		}
		typ, ok := def["type"].(string)
		if !ok || typ == "" {
			t.Errorf("openapi.json %s missing type", k)
		}
	}
	tsItems := props["taught_spells"].(map[string]any)["items"].(map[string]any)
	reqList := tsItems["required"].([]any)
	if len(reqList) != 4 {
		t.Errorf("taught_spells items required = %v, want exact 4 keys", reqList)
	}
	for _, k := range []string{"spell_id", "name", "level", "cost_copper"} {
		found := false
		for _, r := range reqList {
			if r == k {
				found = true
			}
		}
		if !found {
			t.Errorf("taught_spells items required missing %q", k)
		}
	}
}
