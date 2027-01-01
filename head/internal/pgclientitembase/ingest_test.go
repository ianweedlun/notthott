package pgclientitembase

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestVerifySHA256Mismatch(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.sqlite")
	if err := os.WriteFile(p, []byte("corrupt"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := VerifySHA256(p, PinnedSQLiteSHA256); err == nil {
		t.Fatal("mismatch accepted")
	}
	if err := VerifyPinnedSHA256(p); err == nil {
		t.Fatal("pinned mismatch accepted")
	}
	got, err := FileSHA256(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifySHA256(p, got); err != nil {
		t.Fatalf("matching sha rejected: %v", err)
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
	p1, s1, _ := EncodePayload(map[string]any{"B": int64(2), "A": "x"})
	p2, s2, _ := EncodePayload(map[string]any{"A": "x", "B": int64(2)})
	if p1 != p2 || s1 != s2 {
		t.Errorf("encode mismatch %q %q", p1, p2)
	}
	if p1 != `{"A":"x","B":2}` {
		t.Errorf("payload %q", p1)
	}
	if s1 != SHA256Hex([]byte(p1)) {
		t.Error("sha mismatch")
	}
}

func TestLoadSQLiteVaultSyntheticCountsMismatch(t *testing.T) {
	p := filepath.Join(t.TempDir(), "synth.sqlite")
	db, err := sql.Open("sqlite", p)
	if err != nil {
		t.Fatal(err)
	}
	stmts := []string{
		`CREATE TABLE _meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`INSERT INTO _meta VALUES ('build_version','1.60.1.71619')`,
		`CREATE TABLE Item (ID INTEGER PRIMARY KEY, IconFileDataID INTEGER, ClassID INTEGER, SubclassID INTEGER)`,
		`CREATE TABLE ItemSparse (ID INTEGER PRIMARY KEY, Display_lang TEXT, Description_lang TEXT, OverallQualityID INTEGER, ItemLevel INTEGER, RequiredLevel INTEGER, InventoryType INTEGER, SellPrice INTEGER, BuyPrice INTEGER, AllowableClass INTEGER)`,
		`INSERT INTO Item VALUES (1, 99, 4, 2), (2, NULL, 0, NULL)`,
		`INSERT INTO ItemSparse VALUES (1, 'Name ', 'Desc', 2, 10, 1, 0, 5, 7, -1)`,
	}
	for _, s := range stmts {
		if _, err := db.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()
	recs, counts, err := loadSQLiteVaultRecords(p)
	if err != nil {
		t.Fatal(err)
	}
	if counts["Item"] != 2 || counts["ItemSparse"] != 1 || len(recs) != 3 {
		t.Fatalf("counts %v len %d", counts, len(recs))
	}
	// NULL handling: Item 2 IconFileDataID and SubclassID are JSON null
	found := false
	for _, r := range recs {
		if r.RecordKind == "Item" && r.RecordKey == "2" {
			found = true
			// payload must contain nulls
			if !contains(r.Payload, `"IconFileDataID":null`) {
				t.Errorf("payload %s missing null icon", r.Payload)
			}
		}
	}
	if !found {
		t.Error("item 2 not found")
	}
	// Full loader must reject wrong counts
	if _, _, _, err := LoadSQLiteVault(p); err == nil {
		t.Fatal("LoadSQLiteVault should reject synthetic small counts")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestVaultDigestDeterministic(t *testing.T) {
	a := []EncodedRecord{{RecordKind: "Item", RecordKey: "1", SHA256: "aa"}, {RecordKind: "ItemSparse", RecordKey: "1", SHA256: "bb"}}
	b := []EncodedRecord{a[1], a[0]}
	if VaultDigest(a) != VaultDigest(b) {
		t.Error("digest order dependent")
	}
}
