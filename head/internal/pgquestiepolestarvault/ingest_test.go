package pgquestiepolestarvault

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestVerifySHA256Mismatch(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.sqlite")
	if err := os.WriteFile(p, []byte("corrupt"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := VerifySHA256(p, QuestieSQLiteSHA256); err == nil {
		t.Fatal("mismatch accepted")
	}
	got, err := FileSHA256(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySHA256(p, got); err != nil {
		t.Fatalf("matching sha rejected: %v", err)
	}
	// VerifyIngestPins must fail before any DB work on corrupt questie file.
	if _, _, err := VerifyIngestPins(p, p, p, t.TempDir()); err == nil {
		t.Fatal("VerifyIngestPins accepted corrupt files")
	}
}

func TestAllowInterlocks(t *testing.T) {
	cases := []struct {
		db           string
		apply, allow bool
		confirm      string
		wantErr      bool
	}{
		{"scratch", false, false, "", false},
		{"scratch", true, false, "", false},
		{ProdDBName, true, false, "", true},
		{ProdDBName, true, true, "", true},
		{ProdDBName, true, false, ProdDBName, true},
		{ProdDBName, true, true, "wrong", true},
		{ProdDBName, true, true, ProdDBName, false},
		{ProdDBName, false, false, "", false},
	}
	for _, tc := range cases {
		if err := AllowIngestWrite(tc.db, tc.apply, tc.allow, tc.confirm); (err != nil) != tc.wantErr {
			t.Errorf("AllowIngestWrite(%q,%v,%v,%q) err=%v wantErr=%v", tc.db, tc.apply, tc.allow, tc.confirm, err, tc.wantErr)
		}
		if err := AllowRunWrite(tc.db, tc.apply, tc.allow, tc.confirm); (err != nil) != tc.wantErr {
			t.Errorf("AllowRunWrite(%q,%v,%v,%q) err=%v wantErr=%v", tc.db, tc.apply, tc.allow, tc.confirm, err, tc.wantErr)
		}
	}
}

func TestEncodePayloadDeterministic(t *testing.T) {
	p1, s1, _ := EncodePayload(map[string]any{"b": int64(2), "a": "x"})
	p2, s2, _ := EncodePayload(map[string]any{"a": "x", "b": int64(2)})
	if p1 != p2 || s1 != s2 {
		t.Errorf("encode mismatch %q %q", p1, p2)
	}
	if s1 != SHA256Hex([]byte(p1)) {
		t.Error("sha mismatch")
	}
}

func makeQuestieSynth(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "q.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE import_meta (key TEXT, value TEXT, source TEXT, source_commit TEXT, target_build TEXT, retrieved_at TEXT)`,
		`INSERT INTO import_meta VALUES ('source_commit','5a68449a377a079b5266ded5ce8bcc132586de17','world:questie','5a68449a377a079b5266ded5ce8bcc132586de17','1.60.1.69893','2026-01-01')`,
		`CREATE TABLE items (id INTEGER, name TEXT)`,
		`INSERT INTO items VALUES (1,'Sword'),(2,NULL)`,
		`CREATE TABLE npcs (id INTEGER, name TEXT, zone INTEGER, level TEXT)`,
		`INSERT INTO npcs VALUES (3,'Npc',7,'24-25')`,
		`CREATE TABLE objects (id INTEGER, name TEXT, zone INTEGER, quest_ids TEXT)`,
		`INSERT INTO objects VALUES (4,'Obj',2,'[]'),(5,'Obj2',3,'[10,20]')`,
		`CREATE TABLE quests (id INTEGER, title TEXT, level INTEGER, zone INTEGER, objective_text TEXT, description TEXT)`,
		`INSERT INTO quests VALUES (6,'Title',5,9,NULL,'Desc')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	return p
}

func makePolestarSynth(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "p.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE import_meta (key TEXT, value TEXT, source TEXT, source_version TEXT, target_build TEXT, source_commit TEXT, retrieved_at TEXT)`,
		`INSERT INTO import_meta VALUES ('source_commit','ca47a79499df17026c035db02f5f7e173740856e','world:polestar','2026.12.1','1.60.1.71346','ca47a79499df17026c035db02f5f7e173740856e','x')`,
		`INSERT INTO import_meta VALUES ('source_version','2026.12.1','world:polestar','2026.12.1','1.60.1.71346','ca47a79499df17026c035db02f5f7e173740856e','x')`,
		`CREATE TABLE item (id INTEGER, name TEXT)`,
		`INSERT INTO item VALUES (1,'PI')`,
		`CREATE TABLE npc (id INTEGER, name TEXT, subname TEXT, level_min INTEGER, level_max INTEGER)`,
		`INSERT INTO npc VALUES (2,'PN','Sub',3,5)`,
		`CREATE TABLE object (id INTEGER, name TEXT, type INTEGER)`,
		`INSERT INTO object VALUES (3,'PO',2)`,
		`CREATE TABLE quest (id INTEGER, title TEXT, level INTEGER, min_level INTEGER, money_copper INTEGER, side INTEGER, type INTEGER, zone_area INTEGER, classes INTEGER, races INTEGER)`,
		`INSERT INTO quest VALUES (4,'PQ',10,8,123,1,2,44,255,8589934770)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	return p
}

func TestLoadQuestieSynthetic(t *testing.T) {
	p := makeQuestieSynth(t)
	recs, counts, err := loadQuestieRecords(p)
	if err != nil {
		t.Fatal(err)
	}
	if counts["questie:items"] != 2 || counts["questie:npcs"] != 1 || counts["questie:objects"] != 2 || counts["questie:quests"] != 1 || len(recs) != 6 {
		t.Fatalf("counts %v len %d", counts, len(recs))
	}
	for _, r := range recs {
		if r.RecordKind == "questie:objects" && r.RecordKey == "4" && !strings.Contains(r.Payload, `"quest_ids":[]`) {
			t.Errorf("empty quest_ids payload %s", r.Payload)
		}
		if r.RecordKind == "questie:objects" && r.RecordKey == "5" && !strings.Contains(r.Payload, `"quest_ids":[10,20]`) {
			t.Errorf("quest_ids payload %s", r.Payload)
		}
		if r.RecordKind == "questie:items" && r.RecordKey == "2" && !strings.Contains(r.Payload, `"name":null`) {
			t.Errorf("null name payload %s", r.Payload)
		}
		if r.RecordKind == "questie:npcs" && !strings.Contains(r.Payload, `"level":"24-25"`) {
			t.Errorf("npc level string payload %s", r.Payload)
		}
	}
	if _, _, err := LoadQuestieVault(p); err == nil {
		t.Fatal("LoadQuestieVault should reject synthetic small counts")
	}
}

func TestLoadPolestarSynthetic(t *testing.T) {
	p := makePolestarSynth(t)
	recs, counts, err := loadPolestarRecords(p)
	if err != nil {
		t.Fatal(err)
	}
	if counts["polestar:item"] != 1 || counts["polestar:npc"] != 1 || counts["polestar:object"] != 1 || counts["polestar:quest"] != 1 || len(recs) != 4 {
		t.Fatalf("counts %v len %d", counts, len(recs))
	}
	for _, r := range recs {
		if r.RecordKind == "polestar:quest" && !strings.Contains(r.Payload, `"races":8589934770`) {
			t.Errorf("races payload %s", r.Payload)
		}
	}
	if _, _, err := LoadPolestarVault(p); err == nil {
		t.Fatal("LoadPolestarVault should reject synthetic small counts")
	}
}

func TestVaultDigestDeterministic(t *testing.T) {
	a := []EncodedRecord{{RecordKind: "questie:items", RecordKey: "1", SHA256: "aa"}, {RecordKind: "polestar:item", RecordKey: "1", SHA256: "bb"}}
	b := []EncodedRecord{a[1], a[0]}
	if VaultDigest(a) != VaultDigest(b) {
		t.Error("digest order dependent")
	}
}
