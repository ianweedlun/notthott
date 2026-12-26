package records

import (
	"context"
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

func TestNpcRareStatusPureVectors(t *testing.T) {
	n := runNpcRarePureVectors(t)
	t.Logf("shared pure vectors PASS count=%d", n)

	own := []oracle2.StatementRow{
		{Layer: "world:questie", Property: "name", TargetBuild: "1.60.1.69893"},
		{Layer: "client", Property: "level", TargetBuild: "1.60.1.71619"},
		{Layer: "client", Property: "name", TargetBuild: "1.60.1.71600"},
	}
	if got := npcRareClientBuild(own, "1.60.1.70000"); got != "1.60.1.71600" {
		t.Errorf("client name build preferred: got %q", got)
	}
	ownNoName := []oracle2.StatementRow{{Layer: "client", Property: "level", TargetBuild: "1.60.1.71601"}}
	if got := npcRareClientBuild(ownNoName, "1.60.1.70000"); got != "1.60.1.71601" {
		t.Errorf("client fallback build: got %q", got)
	}
	ownWorldOnly := []oracle2.StatementRow{{Layer: "world:questie", Property: "name", TargetBuild: "1.60.1.69893"}}
	if got := npcRareClientBuild(ownWorldOnly, "1.60.1.71619"); got != "1.60.1.71619" {
		t.Errorf("served build fallback when NPC has no client rows: got %q", got)
	}
}

type fakeNpcRareStmtQuerier struct {
	rows []oracle2.StatementRow
	err  error
}

func (f fakeNpcRareStmtQuerier) QueryStatementsByKinds(ctx context.Context, kinds, entityIDs []string) ([]oracle2.StatementRow, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.rows, nil
}

func TestNpcRareStatusDetailFieldPositiveOnly(t *testing.T) {
	// NPC 61 real-world ownStmts shape: only world:questie rows at 1.60.1.69893,
	// served build 1.60.1.71619 — must still yield listed badge.
	ownWorldOnly := []oracle2.StatementRow{
		{Kind: "npc", EntityID: "61", Property: "name", ValueJSON: `"Thuros Lightfingers"`, Layer: "world:questie", TargetBuild: "1.60.1.69893"},
	}
	rareRow := func(val, layer, build string) oracle2.StatementRow {
		return oracle2.StatementRow{
			Kind: "npc_rare", EntityID: "61", Property: "status", ValueJSON: `"` + val + `"`,
			Rank: "normal", Layer: layer, Source: "community:foreverdb rarenpc",
			TargetBuild: build, RetrievedAt: "2026-12-23T15:33:02Z",
		}
	}

	cases := []struct {
		name   string
		q      StatementQuerier
		wanted bool
	}{
		{"listed_appends", fakeNpcRareStmtQuerier{rows: []oracle2.StatementRow{rareRow("listed", "community:foreverdb", "1.60.1.71619")}}, true},
		{"not_listed_omits", fakeNpcRareStmtQuerier{rows: []oracle2.StatementRow{rareRow("not_listed", "community:foreverdb", "1.60.1.71619")}}, false},
		{"drift_unknown_omits", fakeNpcRareStmtQuerier{rows: []oracle2.StatementRow{rareRow("listed", "community:foreverdb", "1.60.1.69893")}}, false},
		{"decoy_layer_omits", fakeNpcRareStmtQuerier{rows: []oracle2.StatementRow{rareRow("listed", "world:questie", "1.60.1.71619")}}, false},
		{"store_error_omits", fakeNpcRareStmtQuerier{err: errors.New("pg down")}, false},
		{"nil_querier_omits", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			vm := DetailViewModel{Fields: []DetailField{{Property: "id", Label: "ID", Status: "present"}}}
			attachNpcRareDisplay(context.Background(), &vm, "61", ownWorldOnly, tc.q, "1.60.1.71619")
			var found []DetailField
			for _, f := range vm.Fields {
				if f.Property == "rare_status" {
					found = append(found, f)
				}
			}
			if !tc.wanted {
				if len(found) != 0 {
					t.Fatalf("rare_status appended unexpectedly: %+v", found)
				}
				return
			}
			if len(found) != 1 {
				t.Fatalf("want 1 rare_status row, got %d", len(found))
			}
			f := found[0]
			if f.Label != "Rare status" || f.Text != npcRareListedText || f.Status != "present" || !f.HasProv {
				t.Errorf("unexpected DetailField: %+v", f)
			}
			if f.ProvRow.Layer != "community:foreverdb" || f.ProvRow.Source != "community:foreverdb rarenpc" ||
				f.ProvRow.TargetBuild != "1.60.1.71619" || f.ProvRow.StatementCount != 1 || len(f.Statements) != 1 {
				t.Errorf("unexpected ProvRow/Statements: %+v / %+v", f.ProvRow, f.Statements)
			}
		})
	}
}
