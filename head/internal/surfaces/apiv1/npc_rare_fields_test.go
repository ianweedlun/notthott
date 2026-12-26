package apiv1

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

type npcRareVec struct {
	name         string
	clientBuild  string
	rows         []oracle2.StatementRow
	wantStatus   string
	wantSrc      any
	wantBuild    any
	wantEvidence any // nil or "nonempty"
}

func npcRarePureVectors() []npcRareVec {
	base := oracle2.StatementRow{
		Kind: "npc_rare", EntityID: "61", Property: "status",
		Layer: "community:foreverdb", Source: "community:foreverdb rarenpc",
		TargetBuild: "1.60.1.71619", RetrievedAt: "2026-12-23T15:33:02Z",
	}
	with := func(v, build string) oracle2.StatementRow {
		r := base
		r.ValueJSON = v
		r.TargetBuild = build
		return r
	}
	return []npcRareVec{
		{
			name: "listed_matching_build", clientBuild: "1.60.1.71619",
			rows:       []oracle2.StatementRow{with(`"listed"`, "1.60.1.71619")},
			wantStatus: "listed", wantSrc: "community:foreverdb", wantBuild: "1.60.1.71619", wantEvidence: "nonempty",
		},
		{
			name: "not_listed_matching_build", clientBuild: "1.60.1.71619",
			rows:       []oracle2.StatementRow{with(`"not_listed"`, "1.60.1.71619")},
			wantStatus: "not_listed", wantSrc: "community:foreverdb", wantBuild: "1.60.1.71619", wantEvidence: "nonempty",
		},
		{
			name: "drifted_target_build", clientBuild: "1.60.1.71619",
			rows:       []oracle2.StatementRow{with(`"listed"`, "1.60.1.69893")},
			wantStatus: "unknown", wantSrc: "community:foreverdb", wantBuild: "1.60.1.69893", wantEvidence: nil,
		},
		{
			name: "empty_target_build", clientBuild: "1.60.1.71619",
			rows:       []oracle2.StatementRow{with(`"listed"`, "")},
			wantStatus: "unknown", wantSrc: "community:foreverdb", wantBuild: nil, wantEvidence: nil,
		},
		{
			name: "missing_row", clientBuild: "1.60.1.71619",
			rows:       nil,
			wantStatus: "unknown", wantSrc: nil, wantBuild: nil, wantEvidence: nil,
		},
		{
			name: "decoy_questie_layer_ignored", clientBuild: "1.60.1.71619",
			rows: []oracle2.StatementRow{{
				Kind: "npc_rare", EntityID: "61", Property: "status", ValueJSON: `"listed"`,
				Layer: "world:questie", Source: "questie", TargetBuild: "1.60.1.71619",
			}},
			wantStatus: "unknown", wantSrc: nil, wantBuild: nil, wantEvidence: nil,
		},
		{
			name: "bad_json_value", clientBuild: "1.60.1.71619",
			rows:       []oracle2.StatementRow{with(`{bad`, "1.60.1.71619")},
			wantStatus: "unknown", wantSrc: nil, wantBuild: nil, wantEvidence: nil,
		},
		{
			name: "unexpected_value", clientBuild: "1.60.1.71619",
			rows:       []oracle2.StatementRow{with(`"maybe"`, "1.60.1.71619")},
			wantStatus: "unknown", wantSrc: nil, wantBuild: nil, wantEvidence: nil,
		},
		{
			name: "empty_client_build", clientBuild: "",
			rows:       []oracle2.StatementRow{with(`"listed"`, "1.60.1.71619")},
			wantStatus: "unknown", wantSrc: "community:foreverdb", wantBuild: "1.60.1.71619", wantEvidence: nil,
		},
		{
			name: "decoy_non_status_property", clientBuild: "1.60.1.71619",
			rows: []oracle2.StatementRow{{
				Kind: "npc_rare", EntityID: "61", Property: "tier", ValueJSON: `"listed"`,
				Layer: "community:foreverdb", Source: "community:foreverdb rarenpc", TargetBuild: "1.60.1.71619",
			}},
			wantStatus: "unknown", wantSrc: nil, wantBuild: nil, wantEvidence: nil,
		},
	}
}

func npcRareStrOrNil(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func runNpcRarePureVectors(t *testing.T) int {
	t.Helper()
	vecs := npcRarePureVectors()
	for _, tc := range vecs {
		t.Run(tc.name, func(t *testing.T) {
			status, src, build, evidence := computeNpcRareStatus(tc.clientBuild, tc.rows)
			if status != tc.wantStatus {
				t.Errorf("status = %q, want %q", status, tc.wantStatus)
			}
			if got := npcRareStrOrNil(src); !reflect.DeepEqual(got, tc.wantSrc) {
				t.Errorf("src = %#v, want %#v", got, tc.wantSrc)
			}
			if got := npcRareStrOrNil(build); !reflect.DeepEqual(got, tc.wantBuild) {
				t.Errorf("build = %#v, want %#v", got, tc.wantBuild)
			}
			switch tc.wantEvidence {
			case nil:
				if evidence != nil {
					t.Errorf("evidence = %q, want nil", *evidence)
				}
			case "nonempty":
				if evidence == nil || !strings.Contains(*evidence, "community:foreverdb rarenpc") || !strings.Contains(*evidence, "1.60.1.71619") {
					t.Errorf("evidence = %v, want non-nil string naming source and build", evidence)
				}
			}
		})
	}
	return len(vecs)
}

func TestNpcRareFieldsPureVectors(t *testing.T) {
	n := runNpcRarePureVectors(t)
	t.Logf("shared pure vectors PASS count=%d", n)

	ownWorldOnly := []oracle2.StatementRow{{Layer: "world:questie", Property: "name", TargetBuild: "1.60.1.69893"}}
	if got := npcRareClientBuild(ownWorldOnly, "1.60.1.71619"); got != "1.60.1.71619" {
		t.Errorf("served build fallback when NPC has no client rows: got %q", got)
	}
	ownClientName := []oracle2.StatementRow{
		{Layer: "world:questie", Property: "name", TargetBuild: "1.60.1.69893"},
		{Layer: "client", Property: "name", TargetBuild: "1.60.1.71619"},
	}
	if got := npcRareClientBuild(ownClientName, "1.60.1.70000"); got != "1.60.1.71619" {
		t.Errorf("client name build preferred: got %q", got)
	}
}

func npcRareTestStore(id, val string) *sectionParityStore {
	s := &sectionParityStore{
		rows: map[string][]oracle2.FieldRow{
			"npc/" + id: {{
				Kind: "npc", EntityID: id, Property: "name", ValueJSON: `"Test NPC"`,
				Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.69893",
			}},
		},
		own: map[string][]oracle2.StatementRow{
			"npc/" + id: {{
				Kind: "npc", EntityID: id, Property: "name", ValueJSON: `"Test NPC"`,
				Rank: "normal", Layer: "world:questie", TargetBuild: "1.60.1.69893",
			}},
		},
		sec: []oracle2.StatementRow{{
			Kind: "npc_rare", EntityID: id, Property: "status", ValueJSON: `"` + val + `"`,
			Rank: "normal", Layer: "community:foreverdb", Source: "community:foreverdb rarenpc",
			TargetBuild: "1.60.1.71619", RetrievedAt: "2026-12-23T15:33:02Z",
		}},
	}
	return s
}

func TestNpcRareFieldsHTTPHandlerAndSchema(t *testing.T) {
	keys := []string{"rare_status", "rare_src", "rare_build", "rare_commit", "rare_evidence"}

	// Listed NPC 61 (no client-layer ownStmts -> served build 1.60.1.71619 fallback).
	s61 := npcRareTestStore("61", "listed")
	code, body, _ := doSectionParityReq(t, s61, "GET", "/api/v1/npcs/61")
	requireStatus(t, code, 200, "/api/v1/npcs/61")
	validateSchema(t, body, "NpcRecord")
	f := body["fields"].(map[string]any)
	for _, k := range keys {
		if _, ok := f[k]; !ok {
			t.Fatalf("missing key %s in fields", k)
		}
	}
	if f["rare_status"] != "listed" || f["rare_src"] != "community:foreverdb" || f["rare_build"] != "1.60.1.71619" {
		t.Errorf("unexpected listed fields: %#v", f)
	}
	if f["rare_commit"] != nil {
		t.Errorf("rare_commit must be null, got %#v", f["rare_commit"])
	}
	ev, ok := f["rare_evidence"].(string)
	if !ok || !strings.Contains(ev, "community:foreverdb rarenpc") {
		t.Errorf("rare_evidence = %#v, want string with community:foreverdb rarenpc", f["rare_evidence"])
	}

	// not_listed NPC 272 still exposes all 5 keys, status not_listed (never a 'not rare' string).
	s272 := npcRareTestStore("272", "not_listed")
	code, body272, _ := doSectionParityReq(t, s272, "GET", "/api/v1/npcs/272")
	requireStatus(t, code, 200, "/api/v1/npcs/272")
	validateSchema(t, body272, "NpcRecord")
	f272 := body272["fields"].(map[string]any)
	if f272["rare_status"] != "not_listed" || f272["rare_src"] != "community:foreverdb" {
		t.Errorf("unexpected not_listed fields: %#v", f272)
	}
	raw272, _ := json.Marshal(body272)
	if s272sec := strings.ToLower(string(raw272)); strings.Contains(s272sec, "not rare") {
		t.Errorf("response contains forbidden phrase 'not rare'")
	}

	// SectionStatements error -> deterministic unknown + nulls, all 5 keys present, schema valid.
	sErr := npcRareTestStore("61", "listed")
	sErr.secErr = errors.New("section query failed")
	code, bodyErr, _ := doSectionParityReq(t, sErr, "GET", "/api/v1/npcs/61")
	requireStatus(t, code, 200, "error-path NPC")
	validateSchema(t, bodyErr, "NpcRecord")
	fErr := bodyErr["fields"].(map[string]any)
	if fErr["rare_status"] != "unknown" || fErr["rare_src"] != nil || fErr["rare_build"] != nil || fErr["rare_commit"] != nil || fErr["rare_evidence"] != nil {
		t.Errorf("error path fields = %#v, want unknown + nulls", fErr)
	}

	// Store without optional sectionStatementQuerier (sq == nil) -> unknown + nulls, all keys present.
	sBare := npcRareTestStore("61", "listed")
	code, bodyBare, _ := doSectionParityReq(t, bareSectionStore{Store: sBare}, "GET", "/api/v1/npcs/61")
	requireStatus(t, code, 200, "bare-store NPC")
	validateSchema(t, bodyBare, "NpcRecord")
	fBare := bodyBare["fields"].(map[string]any)
	if fBare["rare_status"] != "unknown" || fBare["rare_src"] != nil || fBare["rare_evidence"] != nil {
		t.Errorf("bare store fields = %#v, want unknown + nulls", fBare)
	}
}
