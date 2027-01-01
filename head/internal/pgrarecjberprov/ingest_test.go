package pgrarecjberprov

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func goodRareJSON(n int) string {
	var entries []string
	for i := 0; i < n; i++ {
		entries = append(entries, fmt.Sprintf("\"%d\":{\"r\":%d,\"lv\":[11,11]}", 100+i, 2+(i%2)*2))
	}
	return fmt.Sprintf(`{"meta":{"hash":%q,"build":%q,"counts":{"rarenpc":%d},"sourceList":[{"name":"questie","licence":"GPL-3.0 (see LICENSE-DATA.txt)","repo":"Questie/QuestieDB"},{"name":"pfquest","licence":"MIT","repo":"shagu/pfQuest"}]},"sbuild":{"build":%q},"rarenpc":{%s}}`,
		RareDataHash, RareMetaBuild, n, RareArtifactBuild, strings.Join(entries, ","))
}

func TestDecodeRareDocGates(t *testing.T) {
	if _, err := decodeRareDoc([]byte(goodRareJSON(414))); err != nil {
		t.Fatalf("good doc: %v", err)
	}
	bad := strings.Replace(goodRareJSON(414), RareDataHash, "deadbeefdeadbeef", 1)
	if _, err := decodeRareDoc([]byte(bad)); err == nil {
		t.Fatal("wrong meta.hash should error")
	}
	if _, err := decodeRareDoc([]byte(goodRareJSON(413))); err == nil {
		t.Fatal("413 entries should error")
	}
	badR := strings.Replace(goodRareJSON(414), `"r":2`, `"r":7`, 1)
	if _, err := decodeRareDoc([]byte(badR)); err == nil {
		t.Fatal("r=7 should error")
	}
}

func TestLoadCJRecordsSynthetic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cj.sqlite")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE dungeon_zones (instance_map_id INTEGER NOT NULL, zone_ui_map_id INTEGER NOT NULL, zone_index INTEGER NOT NULL, source_name TEXT NOT NULL, source_commit TEXT NOT NULL, source_build TEXT NOT NULL, retrieved_at TEXT NOT NULL, derivation TEXT NOT NULL, confidence TEXT NOT NULL, label TEXT NOT NULL, PRIMARY KEY(instance_map_id, zone_ui_map_id))`,
		`CREATE TABLE dungeon_entrances (instance_map_id INTEGER PRIMARY KEY, ui_map_id INTEGER NOT NULL, x REAL NOT NULL, y REAL NOT NULL, is_raid INTEGER NOT NULL, source_name TEXT NOT NULL, source_commit TEXT NOT NULL, source_build TEXT NOT NULL, retrieved_at TEXT NOT NULL, derivation TEXT NOT NULL, confidence TEXT NOT NULL, label TEXT NOT NULL)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 38; i++ {
		if _, err := db.Exec(`INSERT INTO dungeon_zones VALUES (?,?,?,?,?,?,?,?,?,?)`, 1000+i, 2000+i, 0, "cjber/tweaks-forever", CJCommit, CJBuild, "2026-12-22T00:00:00+00:00", "hand_curated", "curated", "curated_zone_choice"); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 25; i++ {
		if _, err := db.Exec(`INSERT INTO dungeon_entrances VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`, 1000+i, 3000+i, 0.165, 0.11, 0, "cjber/tweaks-forever", CJCommit, CJBuild, "2026-12-22T00:00:00+00:00", "derived_client", "client_projection_verified", "curated_zone_choice"); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	recs, counts, err := LoadCJVault(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 63 || counts["cjber:dungeon_zones"] != 38 || counts["cjber:dungeon_entrances"] != 25 {
		t.Fatalf("recs=%d counts=%v", len(recs), counts)
	}
	// payload shape check for entrance
	found := false
	for _, r := range recs {
		if r.RecordKind == "cjber:dungeon_entrances" && r.RecordKey == "1000" {
			if !strings.Contains(r.Payload, `"x":0.165`) || !strings.Contains(r.Payload, `"y":0.11`) {
				t.Fatalf("entrance payload %s", r.Payload)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("entrance 1000 missing")
	}
}
