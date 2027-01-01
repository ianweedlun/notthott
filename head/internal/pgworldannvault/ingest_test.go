package pgworldannvault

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
	if err := VerifySHA256(p, PinnedEGLinkSHA256); err == nil {
		t.Fatal("mismatch accepted")
	}
	got, err := FileSHA256(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySHA256(p, got); err != nil {
		t.Fatalf("matching sha rejected: %v", err)
	}
	if _, _, err := VerifyIngestPins(p, p, t.TempDir()); err == nil {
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

func makeEGLinkSynth(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "e.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE import_meta (key TEXT, value TEXT, source TEXT, source_version TEXT, source_commit TEXT, target_build TEXT, retrieved_at TEXT)`,
		`INSERT INTO import_meta VALUES ('source_commit','36695d3301cdd49d4787ae2cca20547ae95e7a7e','world:eglink','36695d33','36695d3301cdd49d4787ae2cca20547ae95e7a7e','1.60.1.71542','x')`,
		`INSERT INTO import_meta VALUES ('target_build','1.60.1.71542','world:eglink','36695d33','36695d3301cdd49d4787ae2cca20547ae95e7a7e','1.60.1.71542','x')`,
		`INSERT INTO import_meta VALUES ('license','CC BY 4.0','world:eglink','36695d33','36695d3301cdd49d4787ae2cca20547ae95e7a7e','1.60.1.71542','x')`,
		`INSERT INTO import_meta VALUES ('attribution','Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0.','world:eglink','36695d33','36695d3301cdd49d4787ae2cca20547ae95e7a7e','1.60.1.71542','x')`,
		`INSERT INTO import_meta VALUES ('manifest_sha256','b839a1336833f99dbce9d8a3f11b662d22509cb0eafc8b9fd30af9c8716956dc','world:eglink','36695d33','36695d3301cdd49d4787ae2cca20547ae95e7a7e','1.60.1.71542','x')`,
		`CREATE TABLE object_details (object_id INTEGER, name TEXT, type INTEGER)`,
		`INSERT INTO object_details VALUES (5,'Obj',2),(6,NULL,NULL)`,
		`CREATE TABLE creature_details (creature_id INTEGER, name TEXT, title TEXT)`,
		`INSERT INTO creature_details VALUES (2,'Npc','Sub')`,
		`CREATE TABLE quests (quest_id INTEGER, title TEXT, level INTEGER, min_level INTEGER, money INTEGER, quest_type INTEGER, race_mask TEXT, zone_area_id INTEGER, description TEXT, objectives_text TEXT)`,
		`INSERT INTO quests VALUES (7,'Title',5,1,NULL,2,'ffffffffffffffff',9,'Hi$BThere',NULL)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	return p
}

func makeFFSynth(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE import_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`INSERT INTO import_meta VALUES ('pinned_commit','4d1999f7a93dd2fa2f6b6a5b24f9eedcef89e381')`,
		`INSERT INTO import_meta VALUES ('slice_build','2026-12-29')`,
		`INSERT INTO import_meta VALUES ('manifest_data_hash','6917e7d13e4248ed')`,
		"INSERT INTO import_meta VALUES ('attribution','Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)\n')",
		`CREATE TABLE kv (tbl TEXT NOT NULL, entity_key TEXT NOT NULL, value_json TEXT NOT NULL, PRIMARY KEY (tbl, entity_key))`,
		`INSERT INTO kv VALUES ('vend','10','[3,2]')`,
		`INSERT INTO kv VALUES ('start','10','20')`,
		`INSERT INTO kv VALUES ('drop','2','[10,0]')`,
		`INSERT INTO kv VALUES ('npc','2','"ignored"')`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	return p
}

func TestLoadEGLinkSynthetic(t *testing.T) {
	p := makeEGLinkSynth(t)
	recs, counts, err := loadEGLinkRecords(p)
	if err != nil {
		t.Fatal(err)
	}
	if counts["eglink:object_details"] != 2 || counts["eglink:quests"] != 1 || counts["eglink:creature_details"] != 1 || len(recs) != 4 {
		t.Fatalf("counts %v len %d", counts, len(recs))
	}
	for _, r := range recs {
		if r.RecordKind == "eglink:quests" && !strings.Contains(r.Payload, `"race_mask":"ffffffffffffffff"`) {
			t.Errorf("race_mask kept as string payload %s", r.Payload)
		}
		if r.RecordKind == "eglink:quests" && !strings.Contains(r.Payload, `"money":null`) {
			t.Errorf("null money payload %s", r.Payload)
		}
		if r.RecordKind == "eglink:object_details" && r.RecordKey == "6" && !strings.Contains(r.Payload, `"name":null`) {
			t.Errorf("null name payload %s", r.Payload)
		}
	}
	if _, _, err := LoadEGLinkVault(p); err == nil {
		t.Fatal("LoadEGLinkVault should reject synthetic small counts")
	}
}

func TestLoadFFSynthetic(t *testing.T) {
	p := makeFFSynth(t)
	recs, counts, err := loadFFRecords(p)
	if err != nil {
		t.Fatal(err)
	}
	if counts["ffdb:vend"] != 1 || counts["ffdb:start"] != 1 || counts["ffdb:drop"] != 1 || len(recs) != 3 {
		t.Fatalf("counts %v len %d", counts, len(recs))
	}
	for _, r := range recs {
		if r.RecordKind == "ffdb:vend" && !strings.Contains(r.Payload, `"value":[3,2]`) {
			t.Errorf("vend payload %s", r.Payload)
		}
		if r.RecordKind == "ffdb:start" && !strings.Contains(r.Payload, `"value":20`) {
			t.Errorf("start payload %s", r.Payload)
		}
		if r.RecordKind == "ffdb:drop" && !strings.Contains(r.Payload, `"value":[10,0]`) {
			t.Errorf("drop payload %s", r.Payload)
		}
	}
	if _, _, err := LoadFFVault(p); err == nil {
		t.Fatal("LoadFFVault should reject synthetic small counts")
	}
}

func TestPrepareLicenseEvidenceSynthetic(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"LICENSE-DATA.txt":  "license data body",
		"README-SOURCE.txt": "readme body",
		"manifest.json":     `{"build":"2026-12-29"}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	ev, err := PrepareLicenseEvidence("/tmp/e.sqlite", "/tmp/f.sqlite", dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(ev) != 5 {
		t.Fatalf("evidence rows %d want 5", len(ev))
	}
	if ev[0].OriginKey != "eglink-world" || ev[0].ArtifactLabel != "world-eglink-36695d33.sqlite" || ev[0].Excerpt != "import_meta license=CC BY 4.0; Data from Efficient Games (https://efficient.games), licensed under CC BY 4.0." {
		t.Errorf("eglink evidence %+v", ev[0])
	}
	if ev[2].FullText != "license data body" || ev[4].ArtifactKind != "manifest" || ev[4].Excerpt != "slice_build 2026-12-29 manifest_data_hash 6917e7d13e4248ed" {
		t.Errorf("ff evidence %+v / %+v", ev[2], ev[4])
	}
}

func TestVaultDigestDeterministic(t *testing.T) {
	a := []EncodedRecord{{RecordKind: "eglink:quests", RecordKey: "1", SHA256: "aa"}, {RecordKind: "ffdb:vend", RecordKey: "1", SHA256: "bb"}}
	b := []EncodedRecord{a[1], a[0]}
	if VaultDigest(a) != VaultDigest(b) {
		t.Error("digest order dependent")
	}
}
