package oracle

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func newSyntheticQuestNPCFillFF(t *testing.T, rows map[string]map[string]string) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ff-quest-npc-synthetic.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open synthetic ff sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE kv (tbl TEXT, entity_key TEXT, value_json TEXT, PRIMARY KEY(tbl, entity_key))`); err != nil {
		t.Fatalf("create kv: %v", err)
	}
	for tbl, tableRows := range rows {
		for k, v := range tableRows {
			if _, err := db.Exec(`INSERT INTO kv(tbl, entity_key, value_json) VALUES (?, ?, ?)`, tbl, k, v); err != nil {
				t.Fatalf("insert %s %s: %v", tbl, k, err)
			}
		}
	}
	return db
}

func TestForeverFraddonsQuestNPCFillDecodeAndEmit(t *testing.T) {
	ff := newSyntheticQuestNPCFillFF(t, map[string]map[string]string{
		"qg": {
			"100": `["c200","c300","c200","o400"]`,
			"101": `["c200"]`,
			"102": `["c999"]`,
			"103": `["c200"]`,
			"104": `["c","x","c-3"]`,
			"105": `not-json`,
			"106": `["c100"]`,
			"107": `["c300"]`,
			"108": `[]`,
			"bad": `["c200"]`,
		},
		"qe": {
			"100": `["c200","c300"]`,
			"101": `["c200"]`,
			"102": `["c999"]`,
			"103": `["c300"]`,
			"104": `["o5"]`,
			"106": `["c100"]`,
		},
	})
	doc, err := decodeForeverFraddonsQuestNPCFill(ff)
	if err != nil {
		t.Fatalf("decodeForeverFraddonsQuestNPCFill: %v", err)
	}
	if doc.Givers.TotalRows != 10 || doc.Givers.SkippedBadKey != 1 || doc.Givers.SkippedBadValue != 1 {
		t.Errorf("qg totals rows=%d badkey=%d badval=%d", doc.Givers.TotalRows, doc.Givers.SkippedBadKey, doc.Givers.SkippedBadValue)
	}
	if doc.Givers.RawCRefs != 10 || doc.Givers.MalformedCRefs != 2 || doc.Givers.DuplicateCPairs != 1 || doc.Givers.OtherRefs != 2 {
		t.Errorf("qg refs c=%d malformed=%d dup=%d other=%d, want 10/2/1/2",
			doc.Givers.RawCRefs, doc.Givers.MalformedCRefs, doc.Givers.DuplicateCPairs, doc.Givers.OtherRefs)
	}
	if doc.Givers.DistinctRawPairs != 7 {
		t.Errorf("qg distinct pairs = %d, want 7", doc.Givers.DistinctRawPairs)
	}
	if doc.Finishers.DistinctRawPairs != 6 || doc.Finishers.OtherRefs != 1 {
		t.Errorf("qe distinct=%d other=%d, want 6/1", doc.Finishers.DistinctRawPairs, doc.Finishers.OtherRefs)
	}

	b := newBuilder("1.60.1.71619")
	for _, id := range []int64{100, 102, 103, 104, 105, 106, 107, 108} {
		if err := b.addBase("quest", id, "title", "Synthetic Quest", "client"); err != nil {
			t.Fatalf("add quest %d: %v", id, err)
		}
	}
	for _, id := range []int64{100, 200, 300} {
		if err := b.addBase("npc", id, "name", "Synthetic NPC", "client"); err != nil {
			t.Fatalf("add npc %d: %v", id, err)
		}
	}
	// Existing typed-link statements (must stay byte-identical).
	if err := b.addBase("quest", 100, "givers", []map[string]any{{"id": 300, "kind": "npc"}}, "world:questie"); err != nil {
		t.Fatalf("add givers 100: %v", err)
	}
	if err := b.addBase("quest", 103, "givers", []map[string]any{{"id": 200, "kind": "npc"}}, "world:questie"); err != nil {
		t.Fatalf("add givers 103: %v", err)
	}
	// Item id 100 in givers must never block NPC id 100 from the fill.
	if err := b.addBase("quest", 106, "givers", []map[string]any{{"id": 100, "kind": "item"}}, "world:questie"); err != nil {
		t.Fatalf("add givers 106: %v", err)
	}
	if err := b.addBase("quest", 107, "givers", []map[string]any{{"id": 300, "kind": "npc"}}, "world:questie"); err != nil {
		t.Fatalf("add givers 107: %v", err)
	}
	if err := b.addBase("quest", 100, "finishers", []map[string]any{{"id": 200, "kind": "npc"}}, "world:questie"); err != nil {
		t.Fatalf("add finishers 100: %v", err)
	}
	if err := b.addBase("quest", 103, "finishers", []map[string]any{{"id": 300, "kind": "item"}}, "world:questie"); err != nil {
		t.Fatalf("add finishers 103: %v", err)
	}
	snapshot := append([]oracle2.StatementInput(nil), b.stmts...)
	before := len(b.stmts)

	giverAcct, finisherAcct, err := addForeverFraddonsQuestNPCFill(b, doc)
	if err != nil {
		t.Fatalf("addForeverFraddonsQuestNPCFill: %v", err)
	}
	if giverAcct.OverlapExistingNPC != 3 || giverAcct.EmittedNPCPairs != 2 ||
		giverAcct.SkippedMissingQuest != 1 || giverAcct.SkippedMissingNPC != 1 {
		t.Errorf("giver accounting = %+v", giverAcct)
	}
	if giverAcct.DistinctRawPairs != giverAcct.OverlapExistingNPC+giverAcct.EmittedNPCPairs+
		giverAcct.SkippedMissingQuest+giverAcct.SkippedMissingNPC {
		t.Errorf("giver reconciliation does not close: %+v", giverAcct)
	}
	if giverAcct.EmittedQuestStatements != 2 || giverAcct.DistinctNPCs != 2 {
		t.Errorf("giver statements=%d distinct_npcs=%d, want 2/2", giverAcct.EmittedQuestStatements, giverAcct.DistinctNPCs)
	}
	if finisherAcct.OverlapExistingNPC != 1 || finisherAcct.EmittedNPCPairs != 3 ||
		finisherAcct.SkippedMissingQuest != 1 || finisherAcct.SkippedMissingNPC != 1 {
		t.Errorf("finisher accounting = %+v", finisherAcct)
	}
	if finisherAcct.DistinctRawPairs != finisherAcct.OverlapExistingNPC+finisherAcct.EmittedNPCPairs+
		finisherAcct.SkippedMissingQuest+finisherAcct.SkippedMissingNPC {
		t.Errorf("finisher reconciliation does not close: %+v", finisherAcct)
	}
	if finisherAcct.EmittedQuestStatements != 3 || finisherAcct.DistinctNPCs != 2 {
		t.Errorf("finisher statements=%d distinct_npcs=%d, want 3/2", finisherAcct.EmittedQuestStatements, finisherAcct.DistinctNPCs)
	}
	if got := len(b.stmts) - before; got != 5 {
		t.Fatalf("emitted %d statements, want 5 (2 giver fill + 3 finisher fill)", got)
	}
	// Pre-existing statements must stay byte-identical.
	for _, old := range snapshot {
		var kept *oracle2.StatementInput
		for i := range b.stmts {
			if b.stmts[i].GUID == old.GUID {
				kept = &b.stmts[i]
				break
			}
		}
		if kept == nil || !reflect.DeepEqual(*kept, old) {
			t.Errorf("pre-existing statement %s changed or removed", old.GUID)
		}
	}
	// Empty/overlap/missing-output quests emit nothing.
	for _, tc := range []struct{ qid, prop string }{
		{"101", "ffdb_giver_npcs"}, {"102", "ffdb_giver_npcs"}, {"103", "ffdb_giver_npcs"},
		{"104", "ffdb_giver_npcs"}, {"105", "ffdb_giver_npcs"}, {"107", "ffdb_giver_npcs"},
		{"108", "ffdb_giver_npcs"}, {"101", "ffdb_finisher_npcs"}, {"102", "ffdb_finisher_npcs"},
		{"104", "ffdb_finisher_npcs"}, {"107", "ffdb_finisher_npcs"},
	} {
		if findStatementByEntity(b.stmts, "quest", tc.qid, tc.prop) != nil {
			t.Errorf("quest %s must not emit %s", tc.qid, tc.prop)
		}
	}

	checkFill := func(qid, prop string, wantIDs []int64, wantSourceSuffix, wantDerivation string) {
		t.Helper()
		st := findStatementByEntity(b.stmts, "quest", qid, prop)
		if st == nil {
			t.Fatalf("missing %s for quest %s", prop, qid)
		}
		if st.Layer != "annot:foreverfraddons" || st.TargetBuild != "1.60.1.71542" ||
			st.SourceCommit != trainerExactSourceCommit {
			t.Errorf("%s quest %s layer/build/commit = %s/%s/%v", prop, qid, st.Layer, st.TargetBuild, st.SourceCommit)
		}
		if !strings.HasSuffix(stValueString(st), wantSourceSuffix) {
			t.Errorf("%s quest %s source = %q, want suffix %q", prop, qid, stValueString(st), wantSourceSuffix)
		}
		if strings.Contains(strings.ToLower(st.ValueJSON), "wowhead") {
			t.Errorf("%s quest %s value_json contains wowhead: %s", prop, qid, st.ValueJSON)
		}
		var v foreverQuestNPCFillValue
		if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil {
			t.Fatalf("decode %s quest %s: %v", prop, qid, err)
		}
		if !reflect.DeepEqual(v.NPCIDs, wantIDs) {
			t.Errorf("%s quest %s npc_ids = %v, want %v", prop, qid, v.NPCIDs, wantIDs)
		}
		if v.Count != len(wantIDs) {
			t.Errorf("%s quest %s count = %d, want %d", prop, qid, v.Count, len(wantIDs))
		}
		if v.Derivation != wantDerivation ||
			v.Attribution != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" ||
			v.TargetBuild != "1.60.1.71542" || v.SliceBuild != "2026-12-29" ||
			v.SourceCommit != "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381" {
			t.Errorf("%s quest %s provenance = %+v", prop, qid, v)
		}
	}
	checkFill("100", "ffdb_giver_npcs", []int64{200}, "/ qg NPC giver fill", "server_qg_npc_giver_fill")
	checkFill("106", "ffdb_giver_npcs", []int64{100}, "/ qg NPC giver fill", "server_qg_npc_giver_fill")
	checkFill("100", "ffdb_finisher_npcs", []int64{300}, "/ qe NPC finisher fill", "server_qe_npc_finisher_fill")
	checkFill("103", "ffdb_finisher_npcs", []int64{300}, "/ qe NPC finisher fill", "server_qe_npc_finisher_fill")
	checkFill("106", "ffdb_finisher_npcs", []int64{100}, "/ qe NPC finisher fill", "server_qe_npc_finisher_fill")
}
