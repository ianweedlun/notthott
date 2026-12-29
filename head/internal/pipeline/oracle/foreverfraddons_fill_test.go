package oracle

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func newSyntheticForeverKV(t *testing.T, vend, start map[string]string) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ff-synthetic.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open synthetic sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE kv (tbl TEXT, entity_key TEXT, value_json TEXT, PRIMARY KEY(tbl, entity_key))`); err != nil {
		t.Fatalf("create kv: %v", err)
	}
	for k, v := range vend {
		if _, err := db.Exec(`INSERT INTO kv(tbl, entity_key, value_json) VALUES ('vend', ?, ?)`, k, v); err != nil {
			t.Fatalf("insert vend %s: %v", k, err)
		}
	}
	for k, v := range start {
		if _, err := db.Exec(`INSERT INTO kv(tbl, entity_key, value_json) VALUES ('start', ?, ?)`, k, v); err != nil {
			t.Fatalf("insert start %s: %v", k, err)
		}
	}
	return db
}

func findStatements(stmts []oracle2.StatementInput, kind, prop string) []oracle2.StatementInput {
	var out []oracle2.StatementInput
	for _, st := range stmts {
		if st.Kind == kind && st.Property == prop {
			out = append(out, st)
		}
	}
	return out
}

func findStatementByEntity(stmts []oracle2.StatementInput, kind, entityID, prop string) *oracle2.StatementInput {
	for i := range stmts {
		if stmts[i].Kind == kind && stmts[i].EntityID == entityID && stmts[i].Property == prop {
			return &stmts[i]
		}
	}
	return nil
}

func TestForeverFraddonsFillDecodeAndJoinGates(t *testing.T) {
	db := newSyntheticForeverKV(t,
		map[string]string{
			"100": `[7,8,999]`,
			"101": `[]`,
			"102": `[7,8]`,
			"103": `[999]`,
			"104": `[8,8,7]`,
		},
		map[string]string{
			"100": `1`,
			"101": `"2"`,
			"102": `1`,
			"105": `3`,
			"106": `1`,
		},
	)
	doc, err := decodeForeverFraddonsFills(db)
	if err != nil {
		t.Fatalf("decodeForeverFraddonsFills: %v", err)
	}
	if doc.Vend.TotalRows != 5 || doc.Vend.EmptyRows != 1 || len(doc.Vend.Items) != 4 || doc.Vend.PairCount != 9 {
		t.Fatalf("vend decode = total %d empty %d items %d pairs %d, want 5/1/4/9",
			doc.Vend.TotalRows, doc.Vend.EmptyRows, len(doc.Vend.Items), doc.Vend.PairCount)
	}
	if doc.StartTotalRows != 5 || len(doc.StartRows) != 5 {
		t.Fatalf("start decode = total %d rows %d, want 5/5", doc.StartTotalRows, len(doc.StartRows))
	}

	b := newBuilder("1.60.1.71619")
	for _, id := range []int64{100, 101, 103, 104, 105, 106} {
		if err := b.addBase("item", id, "name", "Synthetic item", "client"); err != nil {
			t.Fatalf("add item %d: %v", id, err)
		}
	}
	for _, id := range []int64{7, 8} {
		if err := b.addBase("npc", id, "name", "Synthetic NPC", "client"); err != nil {
			t.Fatalf("add npc %d: %v", id, err)
		}
	}
	for _, id := range []int64{1, 2} {
		if err := b.addBase("quest", id, "title", "Synthetic quest", "client"); err != nil {
			t.Fatalf("add quest %d: %v", id, err)
		}
	}
	before := len(b.stmts)
	acct, err := addForeverFraddonsFills(b, doc)
	if err != nil {
		t.Fatalf("addForeverFraddonsFills: %v", err)
	}
	if acct.VendTotal != 5 || acct.VendEmpty != 1 || acct.SoldByEmittedItems != 2 ||
		acct.SoldBySkippedUnknownItem != 1 || acct.SoldBySkippedUnknownNPCIDs != 1 ||
		acct.SoldBySkippedUnknownNPCPairs != 2 || acct.SoldBySkippedNoValidNPC != 1 ||
		acct.SoldByHeldNPCPairs != 4 {
		t.Fatalf("vend accounting = %+v", acct)
	}
	if acct.VendTotal != acct.VendEmpty+acct.SoldByEmittedItems+acct.SoldBySkippedUnknownItem+acct.SoldBySkippedNoValidNPC {
		t.Fatalf("vend arithmetic does not close: %+v", acct)
	}
	if acct.StartTotal != 5 || acct.StartUnknownItem != 1 || acct.StartUnknownQuest != 1 ||
		acct.StartValidPairs != 3 || acct.StarterItemsQuestsEmitted != 2 || acct.StarterItemsEmittedItems != 3 {
		t.Fatalf("start accounting = %+v", acct)
	}
	if acct.StartTotal != acct.StartUnknownItem+acct.StartUnknownQuest+acct.StartValidPairs {
		t.Fatalf("start arithmetic does not close: %+v", acct)
	}

	// Empty vend rows and unknown-item / all-filtered items emit nothing.
	for _, id := range []string{"101", "102", "103"} {
		if st := findStatementByEntity(b.stmts, "item_source", id, "sold_by"); st != nil {
			t.Errorf("unexpected sold_by for item %s: %+v", id, st)
		}
	}
	st100 := findStatementByEntity(b.stmts, "item_source", "100", "sold_by")
	if st100 == nil {
		t.Fatal("missing sold_by for item 100")
	}
	if st100.Layer != foreverFillsLayer || st100.TargetBuild != "1.60.1.71542" {
		t.Errorf("sold_by layer/build = %s/%s", st100.Layer, st100.TargetBuild)
	}
	if st100.SourceCommit != trainerExactSourceCommit {
		t.Errorf("sold_by source_commit = %v, want %s", st100.SourceCommit, trainerExactSourceCommit)
	}
	var v100 foreverSoldByValue
	if err := json.Unmarshal([]byte(st100.ValueJSON), &v100); err != nil {
		t.Fatalf("decode sold_by value: %v", err)
	}
	if !reflect.DeepEqual(v100.NPCIDs, []int64{7, 8}) || v100.Count != 2 {
		t.Errorf("sold_by[100] npc_ids = %v count %d, want [7 8]/2", v100.NPCIDs, v100.Count)
	}
	if v100.Attribution != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" ||
		v100.SliceBuild != "2026-12-29" || v100.SourceCommit != trainerExactSourceCommit ||
		v100.TargetBuild != "1.60.1.71542" {
		t.Errorf("sold_by[100] provenance metadata = %+v", v100)
	}
	st104 := findStatementByEntity(b.stmts, "item_source", "104", "sold_by")
	if st104 == nil {
		t.Fatal("missing sold_by for item 104")
	}
	var v104 foreverSoldByValue
	if err := json.Unmarshal([]byte(st104.ValueJSON), &v104); err != nil {
		t.Fatalf("decode sold_by 104: %v", err)
	}
	if !reflect.DeepEqual(v104.NPCIDs, []int64{7, 8}) || v104.Count != 2 {
		t.Errorf("sold_by[104] = %+v, want sorted unique [7 8]", v104)
	}

	// starter_items: one statement per quest, sorted links, never givers.
	if st := findStatementByEntity(b.stmts, "quest", "3", "starter_items"); st != nil {
		t.Errorf("unexpected starter_items for unknown quest 3: %+v", st)
	}
	q1 := findStatementByEntity(b.stmts, "quest", "1", "starter_items")
	if q1 == nil {
		t.Fatal("missing starter_items for quest 1")
	}
	if q1.Layer != foreverFillsLayer || q1.TargetBuild != "1.60.1.71542" || q1.SourceCommit != trainerExactSourceCommit {
		t.Errorf("starter_items layer/build/commit = %s/%s/%v", q1.Layer, q1.TargetBuild, q1.SourceCommit)
	}
	var links1 []foreverStarterLink
	if err := json.Unmarshal([]byte(q1.ValueJSON), &links1); err != nil {
		t.Fatalf("decode starter_items quest 1: %v", err)
	}
	want1 := []foreverStarterLink{{ID: 100, Kind: "item"}, {ID: 106, Kind: "item"}}
	if !reflect.DeepEqual(links1, want1) {
		t.Errorf("quest 1 starter_items = %+v, want %+v", links1, want1)
	}
	q2 := findStatementByEntity(b.stmts, "quest", "2", "starter_items")
	if q2 == nil {
		t.Fatal("missing starter_items for quest 2")
	}
	var links2 []foreverStarterLink
	if err := json.Unmarshal([]byte(q2.ValueJSON), &links2); err != nil {
		t.Fatalf("decode starter_items quest 2: %v", err)
	}
	if !reflect.DeepEqual(links2, []foreverStarterLink{{ID: 101, Kind: "item"}}) {
		t.Errorf("quest 2 starter_items = %+v", links2)
	}
	if givers := findStatements(b.stmts, "quest", "givers"); len(givers) != 0 {
		t.Errorf("starter_items must never create quest.givers statements: %+v", givers)
	}
	// Only the two sold_by + two starter_items statements were appended.
	if got := len(b.stmts) - before; got != 4 {
		t.Errorf("emitted %d statements, want 4", got)
	}
}

func TestForeverFraddonsFillPreservesExistingStatements(t *testing.T) {
	db := newSyntheticForeverKV(t,
		map[string]string{"100": `[7]`},
		map[string]string{"100": `1`},
	)
	doc, err := decodeForeverFraddonsFills(db)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	b := newBuilder("1.60.1.71619")
	mustAdd := func(kind string, id int64, prop string, val any, src string) {
		t.Helper()
		if err := b.addBase(kind, id, prop, val, src); err != nil {
			t.Fatalf("add %s %d %s: %v", kind, id, prop, err)
		}
	}
	mustAdd("item", 100, "name", "Synthetic item", "client")
	mustAdd("item", 100, "buy_price", int64(1234), "client")
	mustAdd("npc", 7, "name", "Synthetic NPC", "client")
	mustAdd("quest", 1, "title", "Synthetic quest", "client")
	mustAdd("quest", 1, "givers", []map[string]any{{"id": int64(7), "kind": "npc"}}, "world:questie")
	mustAdd("item_source", 100, "designed", []map[string]any{{"chance": float64(12.5), "source_id": int64(7), "source_kind": "npc"}}, "world:polestar item_source")
	mustAdd("item_source", 100, "recorded", []map[string]any{{"chance": float64(4), "source_id": int64(7), "source_kind": "npc"}}, "world:eglink loot")
	mustAdd("item_source", 100, "recorded_base_sources", int64(1), "world:eglink loot")

	snapshot := append([]oracle2.StatementInput(nil), b.stmts...)
	if _, err := addForeverFraddonsFills(b, doc); err != nil {
		t.Fatalf("addForeverFraddonsFills: %v", err)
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
	// BuyPrice and designed/recorded content stay byte-identical.
	if st := findStatementByEntity(b.stmts, "item", "100", "buy_price"); st == nil || st.ValueJSON != "1234" {
		t.Errorf("buy_price changed: %+v", st)
	}
	if st := findStatementByEntity(b.stmts, "item_source", "100", "designed"); st == nil || st.ValueJSON == "" {
		t.Errorf("designed missing/changed: %+v", st)
	}
	if st := findStatementByEntity(b.stmts, "item_source", "100", "sold_by"); st == nil {
		t.Error("sold_by not added alongside designed/recorded")
	}
}

func TestForeverFraddonsFillRealSliceDecode(t *testing.T) {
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
	if doc.Vend.TotalRows != 3849 || doc.Vend.EmptyRows != 273 || len(doc.Vend.Items) != 3576 || doc.Vend.PairCount != 18721 {
		t.Fatalf("vend decode = total %d empty %d items %d pairs %d, want 3849/273/3576/18721",
			doc.Vend.TotalRows, doc.Vend.EmptyRows, len(doc.Vend.Items), doc.Vend.PairCount)
	}
	distinctNPC := map[int64]bool{}
	pairs := 0
	for _, npcs := range doc.Vend.Items {
		pairs += len(npcs)
		for _, nid := range npcs {
			distinctNPC[nid] = true
		}
	}
	if pairs != 18721 || len(distinctNPC) != 1181 {
		t.Errorf("vend pairs=%d distinct NPCs=%d, want 18721/1181", pairs, len(distinctNPC))
	}
	npcs10284 := doc.Vend.Items[10284]
	if len(npcs10284) != 25 {
		t.Fatalf("item 10284 vend NPC count = %d, want 25", len(npcs10284))
	}
	if doc.StartTotalRows != 719 || len(doc.StartRows) != 719 || doc.StartBadItemKey != 0 || doc.StartBadQuestValue != 0 {
		t.Fatalf("start decode = total %d rows %d badItemKey %d badQuestVal %d",
			doc.StartTotalRows, len(doc.StartRows), doc.StartBadItemKey, doc.StartBadQuestValue)
	}
	quests := map[int64]bool{}
	found6497 := false
	for _, p := range doc.StartRows {
		quests[p.QuestID] = true
		if p.ItemID == 6497 && p.QuestID == 1 {
			found6497 = true
		}
	}
	if len(quests) != 701 {
		t.Errorf("distinct start quests = %d, want 701", len(quests))
	}
	if !found6497 {
		t.Error("start decode missing item 6497 -> quest 1")
	}

	// Item 10284 sold_by must carry every NPC id from the pinned sqlite row when
	// all of them are held entities.
	b := newBuilder("1.60.1.71619")
	if err := b.addBase("item", 10284, "name", "Synthetic item", "client"); err != nil {
		t.Fatalf("add item: %v", err)
	}
	for _, nid := range npcs10284 {
		if err := b.addBase("npc", nid, "name", "Synthetic NPC", "client"); err != nil {
			t.Fatalf("add npc %d: %v", nid, err)
		}
	}
	acct, err := addForeverFraddonsFills(b, doc)
	if err != nil {
		t.Fatalf("addForeverFraddonsFills: %v", err)
	}
	st := findStatementByEntity(b.stmts, "item_source", "10284", "sold_by")
	if st == nil {
		t.Fatal("missing sold_by for item 10284")
	}
	var v foreverSoldByValue
	if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil {
		t.Fatalf("decode sold_by 10284: %v", err)
	}
	if len(v.NPCIDs) != len(npcs10284) || v.Count != 25 || !reflect.DeepEqual(v.NPCIDs, npcs10284) {
		t.Errorf("sold_by 10284 npc_ids (%d) != pinned sqlite row (%d)", len(v.NPCIDs), len(npcs10284))
	}
	// Every other vend item was not held in this minimal builder.
	if acct.SoldByEmittedItems != 1 || acct.SoldBySkippedUnknownItem != 3575 {
		t.Errorf("minimal builder accounting = %+v", acct)
	}

	// Quest 1 starter_items must contain item 6497 when item 6497 and quest 1 are held.
	b2 := newBuilder("1.60.1.71619")
	if err := b2.addBase("item", 6497, "name", "Synthetic item", "client"); err != nil {
		t.Fatalf("add item 6497: %v", err)
	}
	if err := b2.addBase("quest", 1, "title", "Synthetic quest", "client"); err != nil {
		t.Fatalf("add quest 1: %v", err)
	}
	if _, err := addForeverFraddonsFills(b2, doc); err != nil {
		t.Fatalf("addForeverFraddonsFills: %v", err)
	}
	q1 := findStatementByEntity(b2.stmts, "quest", "1", "starter_items")
	if q1 == nil {
		t.Fatal("missing starter_items for quest 1")
	}
	var links []foreverStarterLink
	if err := json.Unmarshal([]byte(q1.ValueJSON), &links); err != nil {
		t.Fatalf("decode starter_items quest 1: %v", err)
	}
	has6497 := false
	for _, l := range links {
		if l.ID == 6497 && l.Kind == "item" {
			has6497 = true
		}
	}
	if !has6497 {
		t.Errorf("quest 1 starter_items = %+v, want item 6497", links)
	}
}
