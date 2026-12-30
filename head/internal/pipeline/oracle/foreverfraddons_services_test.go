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

func newSyntheticServicesFF(t *testing.T, rows map[string]string) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ff-services-synthetic.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open synthetic ff sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE kv (tbl TEXT, entity_key TEXT, value_json TEXT, PRIMARY KEY(tbl, entity_key))`); err != nil {
		t.Fatalf("create kv: %v", err)
	}
	for k, v := range rows {
		if _, err := db.Exec(`INSERT INTO kv(tbl, entity_key, value_json) VALUES ('nsvc', ?, ?)`, k, v); err != nil {
			t.Fatalf("insert nsvc %s: %v", k, err)
		}
	}
	return db
}

func TestForeverFraddonsServicesDecodeAndGates(t *testing.T) {
	// All 9 flag letters, duplicates, unknown chars, plain string value, empty
	// value, bad key/value must decode or be counted deterministically.
	ff := newSyntheticServicesFF(t, map[string]string{
		"100": `"vqr"`,    // vendor, repair, quest_giver
		"101": `"itbasf"`, // innkeeper, trainer, banker, auctioneer, stable_master, flight_master
		"102": `"q"`,      // not a held npc entity -> skipped_unknown_npc
		"103": `""`,       // held npc but empty flags -> skipped_empty_flags
		"104": `"vz?"`,    // vendor + 2 unknown chars
		"105": `"vqvt"`,   // duplicates: v,q,t
		"bad": `"v"`,      // bad key
		"106": `{"a":1}`,  // bad value (non-string JSON object)
		"107": `vq`,       // plain unquoted string fallback
	})
	doc, err := decodeForeverFraddonsServices(ff)
	if err != nil {
		t.Fatalf("decodeForeverFraddonsServices: %v", err)
	}
	if doc.TotalRows != 9 || doc.SkippedBadKey != 1 || doc.SkippedBadVal != 1 {
		t.Fatalf("decode totals rows=%d badkey=%d badval=%d, want 9/1/1", doc.TotalRows, doc.SkippedBadKey, doc.SkippedBadVal)
	}
	if doc.EmptyValues != 1 || doc.UnknownChars != 2 {
		t.Fatalf("empty=%d unknown_chars=%d, want 1/2", doc.EmptyValues, doc.UnknownChars)
	}
	if len(doc.Rows) != 6 {
		t.Fatalf("decoded rows = %d, want 6 (100,101,102,104,105,107; empty 103 held separately)", len(doc.Rows))
	}

	// All 9 machine codes must appear across the synthetic rows.
	allCodes := map[string]bool{}
	for _, r := range doc.Rows {
		for _, c := range r.Services {
			allCodes[c] = true
		}
	}
	for _, want := range []string{"vendor", "repair", "innkeeper", "trainer", "banker", "auctioneer", "stable_master", "flight_master", "quest_giver"} {
		if !allCodes[want] {
			t.Errorf("service code %q missing from decoded synthetic rows", want)
		}
	}

	b := newBuilder("1.60.1.71619")
	for _, id := range []int64{100, 101, 103, 104, 105, 107} {
		if err := b.addBase("npc", id, "name", "Synthetic NPC", "client"); err != nil {
			t.Fatalf("add npc %d: %v", id, err)
		}
	}
	// Pre-existing statements must stay byte-identical.
	if err := b.addBase("npc", 100, "zone", 12, "world:questie"); err != nil {
		t.Fatalf("add zone: %v", err)
	}
	snapshot := append([]oracle2.StatementInput(nil), b.stmts...)
	before := len(b.stmts)

	acct, err := addForeverFraddonsServices(b, doc)
	if err != nil {
		t.Fatalf("addForeverFraddonsServices: %v", err)
	}
	if acct.RawNSVCRows != 9 || acct.EmittedNPCRows != 5 || acct.SkippedUnknownNPC != 1 || acct.SkippedEmptyFlags != 1 {
		t.Fatalf("accounting = %+v, want raw 9 / emitted 5 / unknown 1 / empty 1", acct)
	}
	if !reflect.DeepEqual(acct.SkippedUnknownNPCIDs, []int64{102}) {
		t.Errorf("skipped unknown npc ids = %v, want [102]", acct.SkippedUnknownNPCIDs)
	}
	if acct.UnknownFlagChars != 2 {
		t.Errorf("unknown_flag_chars = %d, want 2", acct.UnknownFlagChars)
	}
	wantTotals := map[string]int{"v": 4, "q": 3, "t": 2, "r": 1, "i": 1, "b": 1, "a": 1, "s": 1, "f": 1}
	if !reflect.DeepEqual(acct.FlagTotals, wantTotals) {
		t.Errorf("flag_totals = %v, want %v", acct.FlagTotals, wantTotals)
	}
	if got := len(b.stmts) - before; got != 5 {
		t.Fatalf("emitted %d statements, want 5", got)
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
	// No statement emitted for skipped rows.
	if findStatementByEntity(b.stmts, "npc", "102", "service_flags") != nil ||
		findStatementByEntity(b.stmts, "npc", "103", "service_flags") != nil {
		t.Errorf("skipped NPC rows must not emit service_flags")
	}

	st := findStatementByEntity(b.stmts, "npc", "100", "service_flags")
	if st == nil {
		t.Fatal("missing service_flags for npc 100")
	}
	if st.Layer != "annot:foreverfraddons" || st.TargetBuild != "1.60.1.71542" || st.SourceCommit != trainerExactSourceCommit {
		t.Errorf("service_flags layer/build/commit = %s/%s/%v", st.Layer, st.TargetBuild, st.SourceCommit)
	}
	if !strings.HasSuffix(stValueString(st), "/ nsvc") {
		t.Errorf("service_flags source = %q, want .../ nsvc", stValueString(st))
	}
	if strings.Contains(strings.ToLower(st.ValueJSON), "wowhead") {
		t.Errorf("service_flags value must never mention wowhead: %s", st.ValueJSON)
	}
	if strings.Contains(strings.ToLower(st.ValueJSON), "observed") {
		t.Errorf("service_flags value must never claim observed: %s", st.ValueJSON)
	}
	var v foreverServiceFlagsValue
	if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil {
		t.Fatalf("decode service_flags value: %v", err)
	}
	if !reflect.DeepEqual(v.Flags, []string{"q", "r", "v"}) {
		t.Errorf("npc 100 flags = %v, want sorted [q r v]", v.Flags)
	}
	if !reflect.DeepEqual(v.Services, []string{"quest_giver", "repair", "vendor"}) {
		t.Errorf("npc 100 services = %v, want sorted [quest_giver repair vendor]", v.Services)
	}
	if v.Count != 3 || v.Count != len(v.Services) {
		t.Errorf("npc 100 count=%d len(services)=%d, want 3", v.Count, len(v.Services))
	}
	if v.Derivation != "server_npcflag" {
		t.Errorf("derivation = %q, want server_npcflag", v.Derivation)
	}
	if v.Attribution != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" ||
		v.Source != "foreverfraddons/forever-db 4d1999f slice_build 2026-12-29 / nsvc" ||
		v.TargetBuild != "1.60.1.71542" || v.SliceBuild != "2026-12-29" ||
		v.SourceCommit != "4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381" {
		t.Errorf("npc 100 provenance metadata = %+v", v)
	}

	st105 := findStatementByEntity(b.stmts, "npc", "105", "service_flags")
	if st105 == nil {
		t.Fatal("missing service_flags for npc 105")
	}
	var v105 foreverServiceFlagsValue
	if err := json.Unmarshal([]byte(st105.ValueJSON), &v105); err != nil {
		t.Fatalf("decode 105: %v", err)
	}
	if !reflect.DeepEqual(v105.Flags, []string{"q", "t", "v"}) || !reflect.DeepEqual(v105.Services, []string{"quest_giver", "trainer", "vendor"}) || v105.Count != 3 {
		t.Errorf("npc 105 duplicates not collapsed: flags=%v services=%v count=%d", v105.Flags, v105.Services, v105.Count)
	}

	st107 := findStatementByEntity(b.stmts, "npc", "107", "service_flags")
	if st107 == nil {
		t.Fatal("missing service_flags for plain-string npc 107")
	}
	var v107 foreverServiceFlagsValue
	if err := json.Unmarshal([]byte(st107.ValueJSON), &v107); err != nil {
		t.Fatalf("decode 107: %v", err)
	}
	if !reflect.DeepEqual(v107.Services, []string{"quest_giver", "vendor"}) {
		t.Errorf("npc 107 services = %v, want [quest_giver vendor]", v107.Services)
	}

	st104 := findStatementByEntity(b.stmts, "npc", "104", "service_flags")
	if st104 == nil {
		t.Fatal("missing service_flags for npc 104")
	}
	var v104 foreverServiceFlagsValue
	if err := json.Unmarshal([]byte(st104.ValueJSON), &v104); err != nil {
		t.Fatalf("decode 104: %v", err)
	}
	if !reflect.DeepEqual(v104.Flags, []string{"v"}) || !reflect.DeepEqual(v104.Services, []string{"vendor"}) {
		t.Errorf("unknown letters leaked into npc 104: flags=%v services=%v", v104.Flags, v104.Services)
	}
}

func TestForeverFraddonsServicesRealSliceDecode(t *testing.T) {
	if _, err := os.Stat(DefaultForeverFraddonsDB); err != nil {
		t.Skip("pinned foreverfraddons sqlite not present on this host")
	}
	db, err := openPinnedForeverFraddons("")
	if err != nil {
		t.Fatalf("openPinnedForeverFraddons: %v", err)
	}
	defer db.Close()
	doc, err := decodeForeverFraddonsServices(db)
	if err != nil {
		t.Fatalf("decodeForeverFraddonsServices: %v", err)
	}
	if doc.TotalRows != 3488 || doc.SkippedBadKey != 0 || doc.SkippedBadVal != 0 {
		t.Fatalf("decode rows=%d badkey=%d badval=%d, want 3488/0/0", doc.TotalRows, doc.SkippedBadKey, doc.SkippedBadVal)
	}
	if doc.EmptyValues != 0 || doc.UnknownChars != 0 {
		t.Fatalf("empty=%d unknown_chars=%d, want 0/0 on pinned slice", doc.EmptyValues, doc.UnknownChars)
	}
	if len(doc.Rows) != 3488 {
		t.Fatalf("decoded rows = %d, want 3488", len(doc.Rows))
	}
	// Decode-level invariants only; the PG-join flag totals are pinned by the
	// scratch-build SQL verification (unknown NPC ids are excluded at emit).
	for _, r := range doc.Rows {
		if len(r.Services) == 0 || len(r.Flags) == 0 {
			t.Errorf("decoded row %d has empty flags/services", r.NPCID)
		}
		for _, s := range r.Services {
			if oracle2.NPCServiceLabel(s) == "" {
				t.Errorf("decoded row %d carries unknown service code %q", r.NPCID, s)
			}
		}
	}
}
