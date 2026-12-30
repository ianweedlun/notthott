package oracle

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func newSyntheticVlimFF(t *testing.T, rows map[string]string) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ff-vlim-synthetic.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open synthetic ff sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE kv (tbl TEXT, entity_key TEXT, value_json TEXT, PRIMARY KEY(tbl, entity_key))`); err != nil {
		t.Fatalf("create kv: %v", err)
	}
	for k, v := range rows {
		if _, err := db.Exec(`INSERT INTO kv(tbl, entity_key, value_json) VALUES ('vlim', ?, ?)`, k, v); err != nil {
			t.Fatalf("insert vlim %s: %v", k, err)
		}
	}
	return db
}

func TestForeverFraddonsVlimDecodeEntryOrderAndGates(t *testing.T) {
	// Distinct pair [3, 43200]: index 0 is max_count, index 1 is
	// restock_seconds — swapped indices would be caught here.
	ff := newSyntheticVlimFF(t, map[string]string{
		"200": `{"500":[3,43200],"400":[1,7200]}`,
		"201": `{"400":[5,60]}`,
		"202": `{"400":[1,7200]}`, // not a held NPC -> skipped_unknown_npc
		"203": `{"999":[1,7200]}`, // held NPC, unknown item -> skipped_unknown_item
		"204": `{}`,               // empty map -> empty
		"bad": `{"400":[1,1]}`,    // bad key
		"205": `not-json`,         // bad value
	})
	doc, err := decodeForeverFraddonsVlim(ff)
	if err != nil {
		t.Fatalf("decodeForeverFraddonsVlim: %v", err)
	}
	if doc.TotalRows != 7 || doc.SkippedBadKey != 1 || doc.SkippedBadVal != 1 {
		t.Fatalf("decode totals rows=%d badkey=%d badval=%d, want 7/1/1", doc.TotalRows, doc.SkippedBadKey, doc.SkippedBadVal)
	}
	if doc.EmptyValues != 1 {
		t.Fatalf("empty_values = %d, want 1", doc.EmptyValues)
	}
	if len(doc.Rows) != 4 {
		t.Fatalf("decoded rows = %d, want 4 (200,201,202,203)", len(doc.Rows))
	}

	b := newBuilder("1.60.1.71619")
	for _, id := range []int64{200, 201, 203} {
		if err := b.addBase("npc", id, "name", "Synthetic NPC", "client"); err != nil {
			t.Fatalf("add npc %d: %v", id, err)
		}
	}
	for _, id := range []int64{400, 500} {
		if err := b.addBase("item", id, "name", "Synthetic Item", "client"); err != nil {
			t.Fatalf("add item %d: %v", id, err)
		}
	}
	// Pre-existing statements must stay byte-identical.
	if err := b.addBase("npc", 200, "zone", 12, "world:questie"); err != nil {
		t.Fatalf("add zone: %v", err)
	}
	snapshot := append([]oracle2.StatementInput(nil), b.stmts...)
	before := len(b.stmts)

	acct, err := addForeverFraddonsVlim(b, doc)
	if err != nil {
		t.Fatalf("addForeverFraddonsVlim: %v", err)
	}
	if acct.RawVlimNPCRows != 7 || acct.EmittedNPCRows != 2 || acct.SkippedUnknownNPC != 1 || acct.SkippedEmptyEntries != 1 {
		t.Fatalf("accounting = %+v, want raw 7 / emitted 2 / unknown npc 1 / empty 1", acct)
	}
	if acct.LimitedItemPairs != 4 || acct.EmittedEntries != 3 || acct.SkippedUnknownItem != 1 {
		t.Fatalf("accounting pairs=%d emitted_entries=%d skipped_item=%d, want 4/3/1",
			acct.LimitedItemPairs, acct.EmittedEntries, acct.SkippedUnknownItem)
	}
	if !reflect.DeepEqual(acct.SkippedUnknownNPCIDs, []int64{202}) {
		t.Errorf("skipped unknown npc ids = %v, want [202]", acct.SkippedUnknownNPCIDs)
	}
	if !reflect.DeepEqual(acct.SkippedUnknownItems, []int64{999}) {
		t.Errorf("skipped unknown item ids = %v, want [999]", acct.SkippedUnknownItems)
	}
	if got := len(b.stmts) - before; got != 2 {
		t.Fatalf("emitted %d statements, want 2 (npc 200, 201)", got)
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
	if findStatementByEntity(b.stmts, "npc", "202", "limited_stock") != nil ||
		findStatementByEntity(b.stmts, "npc", "203", "limited_stock") != nil ||
		findStatementByEntity(b.stmts, "npc", "204", "limited_stock") != nil {
		t.Errorf("skipped/empty NPC rows must not emit limited_stock")
	}

	st := findStatementByEntity(b.stmts, "npc", "200", "limited_stock")
	if st == nil {
		t.Fatal("missing limited_stock for npc 200")
	}
	if st.Layer != "annot:foreverfraddons" || st.TargetBuild != "1.60.1.71542" || st.SourceCommit != trainerExactSourceCommit {
		t.Errorf("limited_stock layer/build/commit = %s/%s/%v", st.Layer, st.TargetBuild, st.SourceCommit)
	}
	if !strings.HasSuffix(stValueString(st), "/ vlim") {
		t.Errorf("limited_stock source = %q, want .../ vlim", stValueString(st))
	}
	lower := strings.ToLower(st.ValueJSON)
	for _, bad := range []string{"wowhead", "live", "countdown", "observed"} {
		if strings.Contains(lower, bad) {
			t.Errorf("limited_stock value must never mention %q: %s", bad, st.ValueJSON)
		}
	}
	var v foreverLimitedStockValue
	if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil {
		t.Fatalf("decode limited_stock value: %v", err)
	}
	wantEntries := []foreverLimitedStockEntry{
		{ItemID: 400, MaxCount: 1, RestockSeconds: 7200},
		{ItemID: 500, MaxCount: 3, RestockSeconds: 43200},
	}
	if !reflect.DeepEqual(v.Entries, wantEntries) {
		t.Errorf("npc 200 entries = %+v, want sorted %+v (index 0 max_count, index 1 restock_seconds)", v.Entries, wantEntries)
	}
	if v.Entries[1].MaxCount != 3 || v.Entries[1].RestockSeconds != 43200 {
		t.Errorf("pair [3,43200] decoded as max_count=%d restock_seconds=%d (swapped?)",
			v.Entries[1].MaxCount, v.Entries[1].RestockSeconds)
	}
	if v.Count != len(v.Entries) || v.Count != 2 {
		t.Errorf("count = %d, want 2 (len(entries)=%d)", v.Count, len(v.Entries))
	}
	if v.Derivation != "server_npc_vendor" {
		t.Errorf("derivation = %q, want server_npc_vendor", v.Derivation)
	}
	if v.Attribution != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" ||
		v.Source != "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / vlim" ||
		v.TargetBuild != "1.60.1.71542" || v.SliceBuild != "2026-12-29" ||
		v.SourceCommit != "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381" {
		t.Errorf("provenance fields = attribution %q source %q build %q slice %q commit %q",
			v.Attribution, v.Source, v.TargetBuild, v.SliceBuild, v.SourceCommit)
	}
}

func TestPinnedForeverFraddonsRejectsWrongSHA(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-pinned.sqlite")
	if err := os.WriteFile(path, []byte("not the pinned slice"), 0o600); err != nil {
		t.Fatalf("write temp db: %v", err)
	}
	if _, err := openPinnedForeverFraddons(path); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("openPinnedForeverFraddons(bad sha) err = %v, want sha256 mismatch", err)
	}
}
