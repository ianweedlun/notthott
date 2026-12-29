package oracle

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func newSyntheticForeverKVAll(t *testing.T, tables map[string]map[string]string) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ff-drop-synthetic.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open synthetic sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE kv (tbl TEXT, entity_key TEXT, value_json TEXT, PRIMARY KEY(tbl, entity_key))`); err != nil {
		t.Fatalf("create kv: %v", err)
	}
	for tbl, rows := range tables {
		for k, v := range rows {
			if _, err := db.Exec(`INSERT INTO kv(tbl, entity_key, value_json) VALUES (?, ?, ?)`, tbl, k, v); err != nil {
				t.Fatalf("insert %s %s: %v", tbl, k, err)
			}
		}
	}
	return db
}

func TestForeverFraddonsDropDecodeAndJoinGates(t *testing.T) {
	db := newSyntheticForeverKVAll(t, map[string]map[string]string{
		"drop": {
			"7":   `[100, 0, 101, 1250]`,
			"8":   `[100, 3333, 101, 10000]`,
			"9":   `[100, 250]`,
			"10":  `[100, 500, 999, 100]`,
			"11":  `[101, 0]`,
			"12":  `[100, 500, 999]`,
			"13":  `[100, 500, 100, 600]`,
			"14":  `[0, 500]`,
			"15":  `[100, 15000]`,
			"bad": `[100, 100]`,
			"16":  `not json`,
		},
	})
	doc, err := decodeForeverFraddonsFills(db)
	if err != nil {
		t.Fatalf("decodeForeverFraddonsFills: %v", err)
	}
	d := doc.Drop
	if d.TotalRows != 11 || d.SkippedBadKey != 1 || d.SkippedBadValue != 1 || d.SkippedOddLenRows != 1 {
		t.Fatalf("drop row accounting = total %d badKey %d badVal %d oddLen %d, want 11/1/1/1",
			d.TotalRows, d.SkippedBadKey, d.SkippedBadValue, d.SkippedOddLenRows)
	}
	if d.RawPairCount != 12 || d.BadPairs != 2 || d.DuplicatePairs != 1 || len(d.Pairs) != 9 {
		t.Fatalf("drop pair accounting = raw %d bad %d dup %d pairs %d, want 12/2/1/9",
			d.RawPairCount, d.BadPairs, d.DuplicatePairs, len(d.Pairs))
	}
	if doc.DropSourceProvenance != trainerExactProvenanceTemplate+" / drop" {
		t.Errorf("drop source provenance = %q", doc.DropSourceProvenance)
	}

	b := newBuilder("1.60.1.71619")
	for _, id := range []int64{100, 101} {
		if err := b.addBase("item", id, "name", "Synthetic item", "client"); err != nil {
			t.Fatalf("add item %d: %v", id, err)
		}
	}
	for _, id := range []int64{7, 8, 9, 10, 13} {
		if err := b.addBase("npc", id, "name", "Synthetic NPC", "client"); err != nil {
			t.Fatalf("add npc %d: %v", id, err)
		}
	}
	// Pre-existing item_source statements must stay byte-identical.
	mustAdd := func(kind string, id int64, prop string, val any, src string) {
		t.Helper()
		if err := b.addBase(kind, id, prop, val, src); err != nil {
			t.Fatalf("add %s %d %s: %v", kind, id, prop, err)
		}
	}
	mustAdd("item", 100, "buy_price", int64(1234), "client")
	mustAdd("item_source", 100, "designed", []map[string]any{{"chance": float64(12.5), "source_id": int64(7), "source_kind": "npc"}}, "world:polestar item_source")
	mustAdd("item_source", 100, "recorded", []map[string]any{{"chance": float64(4), "source_id": int64(7), "source_kind": "npc"}}, "world:eglink loot")
	mustAdd("item_source", 100, "sold_by", foreverSoldByValue{NPCIDs: []int64{7}, Count: 1}, "annot:foreverfraddons")
	snapshot := append([]oracle2.StatementInput(nil), b.stmts...)
	before := len(b.stmts)

	acct, err := addForeverFraddonsFills(b, doc)
	if err != nil {
		t.Fatalf("addForeverFraddonsFills: %v", err)
	}
	if acct.DropTotalRows != 11 || acct.DropSkippedBadKey != 1 || acct.DropSkippedBadValue != 1 ||
		acct.DropSkippedOddLenRows != 1 || acct.DropRawPairs != 12 || acct.DropBadPairs != 2 ||
		acct.DropDuplicatePairs != 1 {
		t.Fatalf("drop decode accounting = %+v", acct)
	}
	if acct.DroppedByEmittedItems != 2 || acct.DroppedByEmittedPairs != 7 ||
		acct.ChanceZeroPairs != 1 || acct.ChancePositivePairs != 6 ||
		acct.DroppedBySkippedUnknownItems != 1 || acct.DroppedBySkippedUnknownNPCs != 1 ||
		acct.DroppedByContributingNPCs != 5 || acct.DroppedByUnknownItemIDs != 1 ||
		acct.DroppedByUnknownNPCIDs != 1 {
		t.Fatalf("dropped_by accounting = %+v", acct)
	}
	// Arithmetic closes: raw pairs = malformed + duplicates + unknown item +
	// unknown npc + emitted pairs.
	if acct.DropRawPairs != acct.DropBadPairs+acct.DropDuplicatePairs+
		acct.DroppedBySkippedUnknownItems+acct.DroppedBySkippedUnknownNPCs+acct.DroppedByEmittedPairs {
		t.Fatalf("drop pair arithmetic does not close: %+v", acct)
	}
	if acct.DroppedByEmittedPairs != acct.ChanceZeroPairs+acct.ChancePositivePairs {
		t.Fatalf("drop chance arithmetic does not close: %+v", acct)
	}

	// Only the two dropped_by statements were appended.
	if got := len(b.stmts) - before; got != 2 {
		t.Fatalf("emitted %d statements, want 2", got)
	}
	for _, old := range snapshot {
		var kept *oracle2.StatementInput
		for i := range b.stmts {
			if b.stmts[i].GUID == old.GUID {
				kept = &b.stmts[i]
				break
			}
		}
		if kept == nil {
			t.Fatalf("pre-existing statement %s removed", old.GUID)
		}
		if !reflect.DeepEqual(*kept, old) {
			t.Errorf("pre-existing statement %s changed: got %+v want %+v", old.GUID, *kept, old)
		}
	}
	if st := findStatementByEntity(b.stmts, "item", "100", "buy_price"); st == nil || st.ValueJSON != "1234" {
		t.Errorf("buy_price changed: %+v", st)
	}
	for _, prop := range []string{"designed", "recorded", "sold_by"} {
		if st := findStatementByEntity(b.stmts, "item_source", "100", prop); st == nil || st.ValueJSON == "" {
			t.Errorf("existing %s missing/changed: %+v", prop, st)
		}
	}
	if st := findStatementByEntity(b.stmts, "item_source", "999", "dropped_by"); st != nil {
		t.Errorf("unknown item 999 must not emit dropped_by: %+v", st)
	}
	if st := findStatementByEntity(b.stmts, "item_source", "101", "dropped_by"); st == nil {
		t.Fatal("missing dropped_by for item 101")
	}

	st100 := findStatementByEntity(b.stmts, "item_source", "100", "dropped_by")
	if st100 == nil {
		t.Fatal("missing dropped_by for item 100")
	}
	if st100.Layer != foreverFillsLayer || st100.TargetBuild != "1.60.1.71542" ||
		st100.SourceCommit != trainerExactSourceCommit {
		t.Errorf("dropped_by layer/build/commit = %s/%s/%v", st100.Layer, st100.TargetBuild, st100.SourceCommit)
	}
	if src, ok := st100.Source.(string); !ok || src != foreverDropSource {
		t.Errorf("dropped_by source = %v, want %s", st100.Source, foreverDropSource)
	}
	var v100 foreverDroppedByValue
	if err := json.Unmarshal([]byte(st100.ValueJSON), &v100); err != nil {
		t.Fatalf("decode dropped_by value: %v", err)
	}
	want100 := []foreverDropValueEntry{
		{NPCID: 7, ChancePer10000: 0},
		{NPCID: 8, ChancePer10000: 3333},
		{NPCID: 9, ChancePer10000: 250},
		{NPCID: 10, ChancePer10000: 500},
		{NPCID: 13, ChancePer10000: 500},
	}
	if !reflect.DeepEqual(v100.NPCs, want100) || v100.Count != 5 {
		t.Errorf("dropped_by[100] entries = %+v count %d, want %+v/5", v100.NPCs, v100.Count, want100)
	}
	if v100.Attribution != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" ||
		v100.SliceBuild != "2026-12-29" || v100.SourceCommit != trainerExactSourceCommit ||
		v100.TargetBuild != "1.60.1.71542" || v100.Source != foreverDropSource {
		t.Errorf("dropped_by[100] provenance metadata = %+v", v100)
	}

	var v101 foreverDroppedByValue
	if err := json.Unmarshal([]byte(findStatementByEntity(b.stmts, "item_source", "101", "dropped_by").ValueJSON), &v101); err != nil {
		t.Fatalf("decode dropped_by 101: %v", err)
	}
	want101 := []foreverDropValueEntry{{NPCID: 7, ChancePer10000: 1250}, {NPCID: 8, ChancePer10000: 10000}}
	if !reflect.DeepEqual(v101.NPCs, want101) || v101.Count != 2 {
		t.Errorf("dropped_by[101] entries = %+v, want %+v", v101.NPCs, want101)
	}
}

// transcriptMap is a tiny helper so the synthetic sold_by value stays readable.

func TestForeverFraddonsDropRealSliceDecode(t *testing.T) {
	if _, err := os.Stat(DefaultForeverFraddonsDB); err != nil {
		t.Skip("pinned foreverfraddons sqlite not present on this host")
	}
	db, err := openPinnedForeverFraddons("")
	if err != nil {
		t.Fatalf("openPinnedForeverFraddons: %v", err)
	}
	defer db.Close()
	doc, err := decodeForeverFraddonsFills(db)
	if err != nil {
		t.Fatalf("decodeForeverFraddonsFills: %v", err)
	}
	d := doc.Drop
	if d.TotalRows != 11369 || d.SkippedBadKey != 0 || d.SkippedBadValue != 0 || d.SkippedOddLenRows != 0 {
		t.Fatalf("drop decode rows = total %d badKey %d badVal %d oddLen %d, want 11369/0/0/0",
			d.TotalRows, d.SkippedBadKey, d.SkippedBadValue, d.SkippedOddLenRows)
	}
	if d.RawPairCount != 185508 || d.BadPairs != 0 || d.DuplicatePairs != 0 || len(d.Pairs) != 185508 {
		t.Fatalf("drop decode pairs = raw %d bad %d dup %d pairs %d, want 185508/0/0/185508",
			d.RawPairCount, d.BadPairs, d.DuplicatePairs, len(d.Pairs))
	}
	distinctItems := map[int64]bool{}
	distinctNPCs := map[int64]bool{}
	zeroPairs, posPairs := 0, 0
	maxChance := int64(0)
	for _, p := range d.Pairs {
		distinctItems[p.ItemID] = true
		distinctNPCs[p.NPCID] = true
		if p.ChancePer10000 == 0 {
			zeroPairs++
		} else {
			posPairs++
		}
		if p.ChancePer10000 > maxChance {
			maxChance = p.ChancePer10000
		}
	}
	if len(distinctItems) != 5943 || len(distinctNPCs) != 11369 {
		t.Errorf("drop decode distinct items/npcs = %d/%d, want 5943/11369", len(distinctItems), len(distinctNPCs))
	}
	if zeroPairs != 24211 || posPairs != 161297 || zeroPairs+posPairs != 185508 {
		t.Errorf("drop raw chance split = zero %d pos %d, want 24211/161297", zeroPairs, posPairs)
	}
	if maxChance != 10000 {
		t.Errorf("drop max chance_per_10000 = %d, want 10000", maxChance)
	}

	// Item 808: pinned slice holds 7 raw pairs; NPC 159 is not a held npc entity
	// in prod, so 6 emit when the item + its 6 held NPCs are built.
	wantRaw := []foreverDropValueEntry{
		{NPCID: 117, ChancePer10000: 1220},
		{NPCID: 159, ChancePer10000: 585},
		{NPCID: 1367, ChancePer10000: 0},
		{NPCID: 2004, ChancePer10000: 10000},
		{NPCID: 2109, ChancePer10000: 100},
		{NPCID: 2589, ChancePer10000: 2857},
		{NPCID: 2770, ChancePer10000: 430},
	}
	gotRaw := make([]foreverDropValueEntry, 0, len(wantRaw))
	for _, p := range d.Pairs {
		if p.ItemID == 808 {
			gotRaw = append(gotRaw, foreverDropValueEntry{NPCID: p.NPCID, ChancePer10000: p.ChancePer10000})
		}
	}
	sort.Slice(gotRaw, func(i, j int) bool { return gotRaw[i].NPCID < gotRaw[j].NPCID })
	if !reflect.DeepEqual(gotRaw, wantRaw) {
		t.Fatalf("item 808 raw drop entries = %+v, want %+v", gotRaw, wantRaw)
	}

	b := newBuilder("1.60.1.71619")
	if err := b.addBase("item", 808, "name", "Synthetic item", "client"); err != nil {
		t.Fatalf("add item: %v", err)
	}
	for _, e := range wantRaw {
		if e.NPCID == 159 {
			continue // not held in prod npc entities
		}
		if err := b.addBase("npc", e.NPCID, "name", "Synthetic NPC", "client"); err != nil {
			t.Fatalf("add npc %d: %v", e.NPCID, err)
		}
	}
	acct, err := addForeverFraddonsFills(b, doc)
	if err != nil {
		t.Fatalf("addForeverFraddonsFills: %v", err)
	}
	st := findStatementByEntity(b.stmts, "item_source", "808", "dropped_by")
	if st == nil {
		t.Fatal("missing dropped_by for item 808")
	}
	var v foreverDroppedByValue
	if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil {
		t.Fatalf("decode dropped_by 808: %v", err)
	}
	want := []foreverDropValueEntry{
		{NPCID: 117, ChancePer10000: 1220},
		{NPCID: 1367, ChancePer10000: 0},
		{NPCID: 2004, ChancePer10000: 10000},
		{NPCID: 2109, ChancePer10000: 100},
		{NPCID: 2589, ChancePer10000: 2857},
		{NPCID: 2770, ChancePer10000: 430},
	}
	if !reflect.DeepEqual(v.NPCs, want) || v.Count != 6 {
		t.Errorf("item 808 dropped_by entries = %+v count %d, want %+v/6", v.NPCs, v.Count, want)
	}
	// Chance 0 is kept as an entry (never dropped, never normalized to a rate).
	if acct.ChanceZeroPairs != 1 || acct.ChancePositivePairs != 5 || acct.DroppedByEmittedPairs != 6 {
		t.Errorf("item 808 minimal builder drop accounting = zero %d pos %d pairs %d, want 1/5/6",
			acct.ChanceZeroPairs, acct.ChancePositivePairs, acct.DroppedByEmittedPairs)
	}
	// Item 808 minimal builder holds only its 6 known NPCs; NPC 159 is filtered.
	if acct.DroppedBySkippedUnknownNPCs < 1 {
		t.Errorf("item 808 skipped unknown npc pairs = %d, want >= 1", acct.DroppedBySkippedUnknownNPCs)
	}
}
