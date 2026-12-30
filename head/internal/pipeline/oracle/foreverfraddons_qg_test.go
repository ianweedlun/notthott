package oracle

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func newSyntheticQGFF(t *testing.T, rows map[string]string) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ff-qg-synthetic.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open synthetic ff sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE kv (tbl TEXT, entity_key TEXT, value_json TEXT, PRIMARY KEY(tbl, entity_key))`); err != nil {
		t.Fatalf("create kv: %v", err)
	}
	for k, v := range rows {
		if _, err := db.Exec(`INSERT INTO kv(tbl, entity_key, value_json) VALUES ('qg', ?, ?)`, k, v); err != nil {
			t.Fatalf("insert qg %s: %v", k, err)
		}
	}
	return db
}

func TestForeverFraddonsQGDecodeAndGates(t *testing.T) {
	ff := newSyntheticQGFF(t, map[string]string{
		"100": `["o300","o200","o200","c9"]`, // dup o pair deduped, c ref ignored
		"101": `["o200","c9"]`,
		"102": `["o999"]`,     // held quest, unknown object -> skipped_missing_object
		"103": `["o200"]`,     // unknown quest, held object -> skipped_missing_quest
		"104": `["o","oabc"]`, // malformed o refs skipped
		"105": `["c777"]`,     // c-only row -> no pairs emitted
		"106": `["o999"]`,     // unknown quest AND unknown object -> counted as missing quest only
		"bad": `["o200"]`,     // bad quest key
		"107": `not-json`,     // bad value
	})
	doc, err := decodeForeverFraddonsQG(ff)
	if err != nil {
		t.Fatalf("decodeForeverFraddonsQG: %v", err)
	}
	if doc.TotalRows != 9 || doc.SkippedBadKey != 1 || doc.SkippedBadValue != 1 {
		t.Fatalf("decode totals rows=%d badkey=%d badval=%d, want 9/1/1", doc.TotalRows, doc.SkippedBadKey, doc.SkippedBadValue)
	}
	if doc.RawCRefs != 3 {
		t.Errorf("raw c refs = %d, want 3 (100,101,105)", doc.RawCRefs)
	}
	if doc.RawORefs != 9 || doc.MalformedORefs != 2 {
		t.Errorf("raw o refs = %d malformed = %d, want 9/2", doc.RawORefs, doc.MalformedORefs)
	}
	if doc.DuplicateOPairs != 1 || doc.DistinctRawPairs != 6 {
		t.Errorf("duplicates = %d distinct pairs = %d, want 1/6", doc.DuplicateOPairs, doc.DistinctRawPairs)
	}

	b := newBuilder("1.60.1.71619")
	for _, id := range []int64{100, 101, 102, 104, 105} {
		if err := b.addBase("quest", id, "title", "Synthetic Quest", "client"); err != nil {
			t.Fatalf("add quest %d: %v", id, err)
		}
	}
	for _, id := range []int64{200, 300} {
		if err := b.addBase("object", id, "name", "Synthetic Object", "client"); err != nil {
			t.Fatalf("add object %d: %v", id, err)
		}
	}
	// Pre-existing statements (including quest.givers) must stay byte-identical.
	if err := b.addBase("quest", 100, "givers", []map[string]any{{"id": 9, "kind": "npc"}}, "world:questie"); err != nil {
		t.Fatalf("add givers: %v", err)
	}
	snapshot := append([]oracle2.StatementInput(nil), b.stmts...)
	before := len(b.stmts)

	acct, err := addForeverFraddonsObjectGivers(b, doc)
	if err != nil {
		t.Fatalf("addForeverFraddonsObjectGivers: %v", err)
	}
	if acct.RawQGRows != 9 || acct.RawORefs != 9 || acct.MalformedORefs != 2 ||
		acct.DistinctRawPairs != 6 || acct.DuplicateOPairs != 1 {
		t.Errorf("accounting raw = %+v", acct)
	}
	if acct.EmittedObjectPairs != 3 || acct.SkippedMissingQuest != 2 || acct.SkippedMissingObject != 1 {
		t.Errorf("accounting gates emitted=%d missing_quest=%d missing_object=%d, want 3/2/1",
			acct.EmittedObjectPairs, acct.SkippedMissingQuest, acct.SkippedMissingObject)
	}
	if acct.DistinctRawPairs != acct.EmittedObjectPairs+acct.SkippedMissingQuest+acct.SkippedMissingObject {
		t.Errorf("reconciliation does not close: distinct_raw=%d emitted=%d skipped=%d+%d",
			acct.DistinctRawPairs, acct.EmittedObjectPairs, acct.SkippedMissingQuest, acct.SkippedMissingObject)
	}
	if acct.EmittedQuestStatements != 2 || acct.DistinctQuests != 2 || acct.DistinctObjects != 2 {
		t.Errorf("accounting statements=%d quests=%d objects=%d, want 2/2/2",
			acct.EmittedQuestStatements, acct.DistinctQuests, acct.DistinctObjects)
	}
	if !reflect.DeepEqual(acct.SkippedMissingQuestIDs, []int64{103, 106}) {
		t.Errorf("skipped_missing_quest_ids = %v, want [103 106]", acct.SkippedMissingQuestIDs)
	}
	if !reflect.DeepEqual(acct.SkippedMissingObjectIDs, []int64{999}) {
		t.Errorf("skipped_missing_object_ids = %v, want [999]", acct.SkippedMissingObjectIDs)
	}
	if got := len(b.stmts) - before; got != 2 {
		t.Fatalf("emitted %d statements, want 2 (quest 100, quest 101)", got)
	}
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
	for _, qid := range []string{"102", "103", "104", "105", "106", "107"} {
		if findStatementByEntity(b.stmts, "quest", qid, "object_givers") != nil {
			t.Errorf("quest %s must not emit object_givers (gate/empty)", qid)
		}
	}

	st := findStatementByEntity(b.stmts, "quest", "100", "object_givers")
	if st == nil {
		t.Fatal("missing object_givers for quest 100")
	}
	if st.Layer != "annot:foreverfraddons" || st.TargetBuild != "1.60.1.71542" || st.SourceCommit != trainerExactSourceCommit {
		t.Errorf("object_givers layer/build/commit = %s/%s/%v", st.Layer, st.TargetBuild, st.SourceCommit)
	}
	if !strings.HasSuffix(stValueString(st), "/ qg object refs") {
		t.Errorf("object_givers source = %q, want .../ qg object refs", stValueString(st))
	}
	var v foreverObjectGiverValue
	if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil {
		t.Fatalf("decode object_givers value: %v", err)
	}
	if want := []int64{200, 300}; !reflect.DeepEqual(v.ObjectIDs, want) {
		t.Errorf("object_ids = %v, want sorted unique %v", v.ObjectIDs, want)
	}
	if v.Count != len(v.ObjectIDs) || v.Count != 2 {
		t.Errorf("count = %d, want len(object_ids)=%d=2", v.Count, len(v.ObjectIDs))
	}
	for _, bad := range []int64{9, 777, 999} {
		for _, oid := range v.ObjectIDs {
			if oid == bad {
				t.Errorf("object_ids %v must not include non-o/skipped id %d", v.ObjectIDs, bad)
			}
		}
	}
	if v.Derivation != "server_qg_object_refs" {
		t.Errorf("derivation = %q, want server_qg_object_refs", v.Derivation)
	}
	if v.Attribution != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" ||
		v.Source != "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / qg object refs" ||
		v.TargetBuild != "1.60.1.71542" || v.SliceBuild != "2026-12-29" ||
		v.SourceCommit != "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381" {
		t.Errorf("provenance fields = %+v", v)
	}
	// The two emitted statements cover only 'o' refs, never 'c' refs.
	for _, toward := range b.stmts {
		if toward.Kind == "quest" && toward.Property == "object_givers" {
			var dv foreverObjectGiverValue
			if err := json.Unmarshal([]byte(toward.ValueJSON), &dv); err != nil {
				t.Errorf("decode emitted object_givers: %v", err)
				continue
			}
			for _, oid := range dv.ObjectIDs {
				if oid == 9 || oid == 777 {
					t.Errorf("object_givers must not carry c-ref ids: %s", toward.ValueJSON)
				}
			}
		}
	}
}
