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
	"github.com/ianweedlun/notthott/head/internal/pipeline/client"
)

func newSyntheticRecipeTeachFF(t *testing.T, recipes map[string]string) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ff-recipe-teach-synthetic.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open synthetic ff sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE kv (tbl TEXT, entity_key TEXT, value_json TEXT, PRIMARY KEY(tbl, entity_key))`); err != nil {
		t.Fatalf("create kv: %v", err)
	}
	for k, v := range recipes {
		if _, err := db.Exec(`INSERT INTO kv(tbl, entity_key, value_json) VALUES ('recipe', ?, ?)`, k, v); err != nil {
			t.Fatalf("insert recipe %s: %v", k, err)
		}
	}
	return db
}

func newSyntheticClientTeachDB(t *testing.T, pairs [][2]int64) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "client-teach-synthetic.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open synthetic client sqlite: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`CREATE TABLE ItemEffect (ID INTEGER PRIMARY KEY, TriggerType INTEGER, SpellID INTEGER, ChrSpecializationID INTEGER)`); err != nil {
		t.Fatalf("create ItemEffect: %v", err)
	}
	if _, err := db.Exec(`CREATE TABLE ItemXItemEffect (ID INTEGER PRIMARY KEY, ItemID INTEGER, ItemEffectID INTEGER)`); err != nil {
		t.Fatalf("create ItemXItemEffect: %v", err)
	}
	// A few non-teach (TriggerType != 6) rows must never enter the pair set.
	if _, err := db.Exec(`INSERT INTO ItemEffect(ID, TriggerType, SpellID, ChrSpecializationID) VALUES (900, 1, 2543, 0)`); err != nil {
		t.Fatalf("insert non-teach effect: %v", err)
	}
	if _, err := db.Exec(`INSERT INTO ItemXItemEffect(ID, ItemID, ItemEffectID) VALUES (1, 728, 900)`); err != nil {
		t.Fatalf("insert non-teach link: %v", err)
	}
	effectID := int64(1000)
	for i, p := range pairs {
		effectID++
		linkID := i + 10
		if _, err := db.Exec(`INSERT INTO ItemEffect(ID, TriggerType, SpellID, ChrSpecializationID) VALUES (?, 6, ?, 0)`, effectID, p[1]); err != nil {
			t.Fatalf("insert teach effect: %v", err)
		}
		if _, err := db.Exec(`INSERT INTO ItemXItemEffect(ID, ItemID, ItemEffectID) VALUES (?, ?, ?)`, linkID, p[0], effectID); err != nil {
			t.Fatalf("insert teach link: %v", err)
		}
	}
	return path
}

func TestForeverFraddonsRecipeTeachesDecodeAndGates(t *testing.T) {
	// Recipe rows: key is recipe spell id; `i` lists recipe-book item ids.
	// 9001 teaches via books 500 and 501; 9002 via book 500 (dup spell dedupes);
	// 9003 via book 502 (not held); 9004 via book 503 (spell 9004 not held);
	// 9005 via book 504 (pair absent from client cross-check);
	// 9006 carries `i` but no `m` (crafted-item field missing) — pairs still decode.
	ff := newSyntheticRecipeTeachFF(t, map[string]string{
		"9001": `{"s":164,"l":1,"m":500,"i":[500,501]}`,
		"9002": `{"s":164,"l":1,"m":501,"i":[500]}`,
		"9003": `{"s":164,"l":1,"m":502,"i":[502]}`,
		"9004": `{"s":164,"l":1,"m":503,"i":[503]}`,
		"9005": `{"s":164,"l":1,"m":504,"i":[504]}`,
		"9006": `{"s":164,"l":1,"i":[505]}`,
		"bad":  `{"s":164,"l":1,"m":506,"i":[506]}`,
		"9007": `{not json`,
	})
	doc, err := decodeForeverFraddonsRecipeTeaches(ff)
	if err != nil {
		t.Fatalf("decodeForeverFraddonsRecipeTeaches: %v", err)
	}
	if doc.TotalRows != 8 || doc.SkippedBadKey != 1 || doc.SkippedBadValue != 1 {
		t.Fatalf("decode counts = rows %d badkey %d badvalue %d, want 8/1/1", doc.TotalRows, doc.SkippedBadKey, doc.SkippedBadValue)
	}
	if doc.RawPairCount != 7 || len(doc.Pairs) != 7 || doc.DuplicatePairs != 0 {
		t.Fatalf("raw pairs=%d len=%d dups=%d, want 7/7/0", doc.RawPairCount, len(doc.Pairs), doc.DuplicatePairs)
	}
	// Missing `m` row's pair still decodes.
	has505 := false
	for _, p := range doc.Pairs {
		if p.BookItemID == 505 && p.RecipeSpellID == 9006 {
			has505 = true
		}
	}
	if !has505 {
		t.Errorf("pair (505,9006) from row without m must decode: %+v", doc.Pairs)
	}

	clientPath := newSyntheticClientTeachDB(t, [][2]int64{
		{500, 9001}, {501, 9001}, {500, 9002}, {502, 9003}, {503, 9004}, {505, 9006},
		// 504/9005 deliberately absent from client cross-check.
	})
	clientPairs, err := loadClientItemTeachPairs(clientPath)
	if err != nil {
		t.Fatalf("loadClientItemTeachPairs: %v", err)
	}
	if clientPairs.Distinct != 6 || !clientPairs.Pairs[[2]int64{500, 9001}] {
		t.Fatalf("client pairs = %+v", clientPairs)
	}
	if clientPairs.Pairs[[2]int64{728, 2543}] {
		t.Errorf("non-teach TriggerType row leaked into client pair set")
	}

	b := newBuilder("1.60.1.71619")
	for _, id := range []int64{500, 501, 503, 504, 505} {
		if err := b.addBase("item", id, "name", "Synthetic book", "client"); err != nil {
			t.Fatalf("add item %d: %v", id, err)
		}
	}
	for _, id := range []int64{9001, 9002, 9005, 9006} {
		if err := b.addBase("spell", id, "name", "Synthetic recipe", "client"); err != nil {
			t.Fatalf("add spell %d: %v", id, err)
		}
	}
	// Pre-existing statements (including a learned_from_items gate row) must stay byte-identical.
	if err := b.addBase("spell", 9001, "learned_from_items", []map[string]any{{"item_id": 500, "required_level": 4}}, "client:ItemXItemEffect+ItemEffect.TriggerType=6"); err != nil {
		t.Fatalf("add learned_from_items: %v", err)
	}
	snapshot := append([]oracle2.StatementInput(nil), b.stmts...)
	before := len(b.stmts)

	acct, err := addForeverFraddonsRecipeTeaches(b, doc, clientPairs)
	if err != nil {
		t.Fatalf("addForeverFraddonsRecipeTeaches: %v", err)
	}
	if acct.RawPairs != 7 || acct.SkippedItemEntity != 1 || acct.SkippedSpellEntity != 1 || acct.SkippedClientCrosscheck != 1 {
		t.Fatalf("accounting = %+v, want raw 7 / item 1 / spell 1 / client 1", acct)
	}
	if !reflect.DeepEqual(acct.SkippedItemIDs, []int64{502}) {
		t.Errorf("skipped item ids = %v, want [502]", acct.SkippedItemIDs)
	}
	if !reflect.DeepEqual(acct.SkippedSpellIDs, []int64{9004}) {
		t.Errorf("skipped spell ids = %v, want [9004]", acct.SkippedSpellIDs)
	}
	if len(acct.SkippedClientPairs) != 1 || acct.SkippedClientPairs[0] != [2]int64{504, 9005} {
		t.Errorf("skipped client pairs = %v, want [[504 9005]]", acct.SkippedClientPairs)
	}
	if acct.EmittedPairs != 4 || acct.EmittedStatements != 3 {
		t.Fatalf("emitted pairs=%d statements=%d, want 4/3 (books 500, 501, 505)", acct.EmittedPairs, acct.EmittedStatements)
	}
	if got := len(b.stmts) - before; got != 3 {
		t.Fatalf("emitted %d statements, want 3", got)
	}
	if acct.RawPairs != acct.EmittedPairs+acct.SkippedItemEntity+acct.SkippedSpellEntity+acct.SkippedClientCrosscheck+acct.DuplicatePairs {
		t.Errorf("reconciliation does not close: %+v", acct)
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

	st := findStatementByEntity(b.stmts, "item", "500", "recipe_teaches")
	if st == nil {
		t.Fatal("missing recipe_teaches for book item 500")
	}
	if st.Layer != foreverFillsLayer || st.TargetBuild != "1.60.1.71542" || st.SourceCommit != trainerExactSourceCommit {
		t.Errorf("recipe_teaches layer/build/commit = %s/%s/%v", st.Layer, st.TargetBuild, st.SourceCommit)
	}
	if !strings.HasSuffix(stValueString(st), "/ recipe.i") {
		t.Errorf("recipe_teaches source = %q, want .../ recipe.i", stValueString(st))
	}
	if strings.Contains(strings.ToLower(st.ValueJSON), "wowhead") {
		t.Errorf("recipe_teaches value must never mention wowhead: %s", st.ValueJSON)
	}
	var v foreverRecipeTeachesValue
	if err := json.Unmarshal([]byte(st.ValueJSON), &v); err != nil {
		t.Fatalf("decode recipe_teaches value: %v", err)
	}
	if !reflect.DeepEqual(v.SpellIDs, []int64{9001, 9002}) || v.Count != 2 {
		t.Fatalf("book 500 spell_ids=%v count=%d, want [9001 9002]/2 sorted unique", v.SpellIDs, v.Count)
	}
	if v.Attribution != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" ||
		v.TargetBuild != "1.60.1.71542" || v.SliceBuild != "2026-12-29" ||
		v.ClientCorroboration != foreverRecipeTeachCorroboration {
		t.Errorf("book 500 provenance metadata = %+v", v)
	}
	st501 := findStatementByEntity(b.stmts, "item", "501", "recipe_teaches")
	if st501 == nil {
		t.Fatal("missing recipe_teaches for book item 501")
	}
	var v501 foreverRecipeTeachesValue
	if err := json.Unmarshal([]byte(st501.ValueJSON), &v501); err != nil {
		t.Fatalf("decode 501: %v", err)
	}
	if !reflect.DeepEqual(v501.SpellIDs, []int64{9001}) || v501.Count != 1 {
		t.Errorf("book 501 spell_ids=%v count=%d, want [9001]/1", v501.SpellIDs, v501.Count)
	}
	if findStatementByEntity(b.stmts, "item", "504", "recipe_teaches") != nil {
		t.Errorf("book 504 failed client cross-check but a statement was emitted")
	}
	if findStatementByEntity(b.stmts, "item", "505", "recipe_teaches") == nil {
		t.Errorf("book 505 (row without m) must emit its decoded pair")
	}
}

func TestForeverFraddonsRecipeTeachesRealSliceDecode(t *testing.T) {
	if _, err := os.Stat(DefaultForeverFraddonsDB); err != nil {
		t.Skip("pinned foreverfraddons sqlite not present on this host")
	}
	if _, err := os.Stat(client.DefaultClientDB); err != nil {
		t.Skip("pinned client sqlite not present on this host")
	}
	db, err := openPinnedForeverFraddons("")
	if err != nil {
		t.Fatalf("openPinnedForeverFraddons: %v", err)
	}
	defer db.Close()
	doc, err := decodeForeverFraddonsRecipeTeaches(db)
	if err != nil {
		t.Fatalf("decodeForeverFraddonsRecipeTeaches: %v", err)
	}
	if doc.TotalRows != 2255 || doc.SkippedBadKey != 0 || doc.SkippedBadValue != 0 {
		t.Fatalf("decode rows=%d badkey=%d badvalue=%d, want 2255/0/0", doc.TotalRows, doc.SkippedBadKey, doc.SkippedBadValue)
	}
	if doc.RawPairCount != 1820 || len(doc.Pairs) != 1820 || doc.DuplicatePairs != 0 {
		t.Fatalf("raw pairs=%d len=%d dups=%d, want 1820/1820/0", doc.RawPairCount, len(doc.Pairs), doc.DuplicatePairs)
	}
	books := map[int64]bool{}
	has728, has249533, has3090 := false, false, false
	for _, p := range doc.Pairs {
		books[p.BookItemID] = true
		if p.BookItemID == 728 && p.RecipeSpellID == 2543 {
			has728 = true
		}
		if p.BookItemID == 249533 && p.RecipeSpellID == 1248640 {
			has249533 = true
		}
		if p.BookItemID == 3090 {
			has3090 = true
		}
	}
	if len(books) != 1820 {
		t.Errorf("distinct book items = %d, want 1820", len(books))
	}
	if !has728 || !has249533 {
		t.Errorf("expected pairs 728->2543 (%v) and 249533->1248640 (%v)", has728, has249533)
	}
	if has3090 {
		t.Errorf("item 3090 must NOT be in recipe.i pairs")
	}

	clientPairs, err := loadClientItemTeachPairs(client.DefaultClientDB)
	if err != nil {
		t.Fatalf("loadClientItemTeachPairs: %v", err)
	}
	missing := 0
	for _, p := range doc.Pairs {
		if !clientPairs.Pairs[[2]int64{p.BookItemID, p.RecipeSpellID}] {
			missing++
		}
	}
	if missing != 0 {
		t.Errorf("client cross-check skipped %d / %d pairs, want 0", missing, len(doc.Pairs))
	}
}
