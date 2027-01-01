package pgclientitembase

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"

	_ "modernc.org/sqlite"
)

// EncodedRecord is one Vault row ready for CopyFrom.
type EncodedRecord struct {
	RecordKind string
	RecordKey  string
	Payload    string
	SHA256     string
}

func SHA256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// FileSHA256 streams a file hash.
func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// VerifySHA256 checks a file against an expected hex digest.
func VerifySHA256(path, want string) error {
	got, err := FileSHA256(path)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("sqlite sha256 mismatch: got %s want %s", got, want)
	}
	return nil
}

// VerifyPinnedSHA256 checks against PinnedSQLiteSHA256.
func VerifyPinnedSHA256(path string) error {
	return VerifySHA256(path, PinnedSQLiteSHA256)
}

// CheckPinnedSHA256 is an alias kept for call-site readability.
func CheckPinnedSHA256(path string) error { return VerifyPinnedSHA256(path) }

// EncodePayload marshals deterministically and hashes it.
func EncodePayload(m map[string]any) (string, string, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return "", "", err
	}
	ps := string(b)
	return ps, SHA256Hex([]byte(ps)), nil
}

// VaultDigest hashes sorted (record_kind, record_key, sha256) triples.
func VaultDigest(records []EncodedRecord) string {
	sorted := append([]EncodedRecord(nil), records...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].RecordKind != sorted[j].RecordKind {
			return sorted[i].RecordKind < sorted[j].RecordKind
		}
		if sorted[i].RecordKey != sorted[j].RecordKey {
			// Text order mirrors ORDER BY record_kind, record_key in PG.
			return sorted[i].RecordKey < sorted[j].RecordKey
		}
		return sorted[i].SHA256 < sorted[j].SHA256
	})
	h := sha256.New()
	for _, r := range sorted {
		fmt.Fprintf(h, "%s\x1f%s\x1f%s\n", r.RecordKind, r.RecordKey, r.SHA256)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func nullInt(v sql.NullInt64) any {
	if !v.Valid {
		return nil
	}
	return v.Int64
}
func nullStr(v sql.NullString) any {
	if !v.Valid {
		return nil
	}
	return v.String
}

// loadSQLiteVaultRecords reads Item/ItemSparse rows without count assertions
// (used by tests on synthetic files).
func loadSQLiteVaultRecords(path string) ([]EncodedRecord, map[string]int64, error) {
	db, err := sql.Open("sqlite", path+"?mode=ro")
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	// _meta build check if present.
	var metaName sql.NullString
	err = db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='_meta'`).Scan(&metaName)
	if err != nil && err != sql.ErrNoRows {
		return nil, nil, err
	}
	if metaName.Valid {
		var v sql.NullString
		err := db.QueryRow(`SELECT value FROM _meta WHERE key='build_version'`).Scan(&v)
		if err != nil && err != sql.ErrNoRows {
			return nil, nil, err
		}
		if v.Valid && v.String != TargetBuild {
			return nil, nil, fmt.Errorf("_meta build_version = %q, want %q", v.String, TargetBuild)
		}
	}
	counts := map[string]int64{}
	var out []EncodedRecord
	seen := map[string]bool{}
	add := func(kind, key string, payload map[string]any) error {
		sk := kind + "\x1f" + key
		if seen[sk] {
			return fmt.Errorf("duplicate record_key %q for record_kind %q", key, kind)
		}
		seen[sk] = true
		ps, sha, err := EncodePayload(payload)
		if err != nil {
			return err
		}
		out = append(out, EncodedRecord{RecordKind: kind, RecordKey: key, Payload: ps, SHA256: sha})
		counts[kind]++
		return nil
	}
	// Item
	rows, err := db.Query(`SELECT ID, IconFileDataID, ClassID, SubclassID FROM Item ORDER BY ID`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id, icon, classID, subID sql.NullInt64
		if err := rows.Scan(&id, &icon, &classID, &subID); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if !id.Valid {
			rows.Close()
			return nil, nil, fmt.Errorf("Item row with NULL ID")
		}
		payload := map[string]any{
			"ID":             id.Int64,
			"IconFileDataID": nullInt(icon),
			"ClassID":        nullInt(classID),
			"SubclassID":     nullInt(subID),
		}
		if err := add("Item", strconv.FormatInt(id.Int64, 10), payload); err != nil {
			rows.Close()
			return nil, nil, err
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	// ItemSparse
	rows2, err := db.Query(`SELECT ID, Display_lang, Description_lang, OverallQualityID, ItemLevel, RequiredLevel, InventoryType, SellPrice, BuyPrice, AllowableClass FROM ItemSparse ORDER BY ID`)
	if err != nil {
		return nil, nil, err
	}
	for rows2.Next() {
		var id, quality, itemLevel, reqLevel, invType, sell, buy, allow sql.NullInt64
		var display, desc sql.NullString
		if err := rows2.Scan(&id, &display, &desc, &quality, &itemLevel, &reqLevel, &invType, &sell, &buy, &allow); err != nil {
			rows2.Close()
			return nil, nil, err
		}
		if !id.Valid {
			rows2.Close()
			return nil, nil, fmt.Errorf("ItemSparse row with NULL ID")
		}
		payload := map[string]any{
			"ID":               id.Int64,
			"Display_lang":     nullStr(display),
			"Description_lang": nullStr(desc),
			"OverallQualityID": nullInt(quality),
			"ItemLevel":        nullInt(itemLevel),
			"RequiredLevel":    nullInt(reqLevel),
			"InventoryType":    nullInt(invType),
			"SellPrice":        nullInt(sell),
			"BuyPrice":         nullInt(buy),
			"AllowableClass":   nullInt(allow),
		}
		if err := add("ItemSparse", strconv.FormatInt(id.Int64, 10), payload); err != nil {
			rows2.Close()
			return nil, nil, err
		}
	}
	if err := rows2.Err(); err != nil {
		rows2.Close()
		return nil, nil, err
	}
	rows2.Close()
	sort.Slice(out, func(i, j int) bool {
		if out[i].RecordKind != out[j].RecordKind {
			return out[i].RecordKind < out[j].RecordKind
		}
		return out[i].RecordKey < out[j].RecordKey
	})
	return out, counts, nil
}

// LoadSQLiteVault reads the pinned file and asserts exact counts.
func LoadSQLiteVault(path string) ([]EncodedRecord, map[string]int64, string, error) {
	recs, counts, err := loadSQLiteVaultRecords(path)
	if err != nil {
		return nil, nil, "", err
	}
	if counts["Item"] != ExpectedItemCount || counts["ItemSparse"] != ExpectedItemSparseCount || len(recs) != ExpectedVaultTotal {
		return nil, nil, "", fmt.Errorf("vault counts Item=%d ItemSparse=%d total=%d, want %d/%d/%d", counts["Item"], counts["ItemSparse"], len(recs), ExpectedItemCount, ExpectedItemSparseCount, ExpectedVaultTotal)
	}
	return recs, counts, VaultDigest(recs), nil
}
