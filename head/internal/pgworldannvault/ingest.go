package pgworldannvault

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	_ "modernc.org/sqlite"
)

// EncodedRecord is one Vault row ready for CopyFrom.
type EncodedRecord struct {
	RecordKind string
	RecordKey  string
	Payload    string
	SHA256     string
}

// LicenseEvidence is one source_license_evidence row.
type LicenseEvidence struct {
	OriginKey      string
	ArtifactKind   string
	ArtifactLabel  string
	SourceFilePath string
	ArtifactSHA256 string
	RepoURL        string
	GitCommit      string
	BuildPin       string
	Excerpt        string
	FullText       string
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
		return fmt.Errorf("sha256 mismatch for %s: got %s want %s", filepath.Base(path), got, want)
	}
	return nil
}

// VerifyIngestPins checks both SQLite files and all FF source files before any DB write.
func VerifyIngestPins(eglinkSQLite, ffSQLite, ffSourceDir string) (string, string, error) {
	e, err := FileSHA256(eglinkSQLite)
	if err != nil {
		return "", "", err
	}
	if e != PinnedEGLinkSHA256 {
		return "", "", fmt.Errorf("eglink sqlite sha256 mismatch: got %s want %s", e, PinnedEGLinkSHA256)
	}
	f, err := FileSHA256(ffSQLite)
	if err != nil {
		return "", "", err
	}
	if f != PinnedFFSHA256 {
		return "", "", fmt.Errorf("foreverfraddons sqlite sha256 mismatch: got %s want %s", f, PinnedFFSHA256)
	}
	if err := VerifySHA256(filepath.Join(ffSourceDir, "LICENSE-DATA.txt"), FFLicenseDataSHA256); err != nil {
		return "", "", fmt.Errorf("foreverfraddons LICENSE-DATA.txt: %w", err)
	}
	if err := VerifySHA256(filepath.Join(ffSourceDir, "README-SOURCE.txt"), FFReadmeSourceSHA256); err != nil {
		return "", "", fmt.Errorf("foreverfraddons README-SOURCE.txt: %w", err)
	}
	if err := VerifySHA256(filepath.Join(ffSourceDir, "manifest.json"), FFManifestSHA256); err != nil {
		return "", "", fmt.Errorf("foreverfraddons manifest.json: %w", err)
	}
	return e, f, nil
}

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

func excerpt300(s string) string {
	r := []rune(s)
	if len(r) > 300 {
		r = r[:300]
	}
	return string(r)
}

func openRO(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?mode=ro")
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec(`PRAGMA query_only=ON`); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func metaValue(db *sql.DB, key string) (string, error) {
	var v sql.NullString
	err := db.QueryRow(`SELECT value FROM import_meta WHERE key=? LIMIT 1`, key).Scan(&v)
	if err != nil {
		return "", err
	}
	if !v.Valid {
		return "", fmt.Errorf("import_meta key %q is NULL", key)
	}
	return strings.TrimSpace(v.String), nil
}

func checkEGLinkImportMeta(db *sql.DB) error {
	var name sql.NullString
	err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='import_meta'`).Scan(&name)
	if err != nil || !name.Valid {
		return fmt.Errorf("import_meta table missing")
	}
	for _, tc := range []struct{ key, want string }{
		{"source_commit", EGLinkCommit},
		{"target_build", EGLinkBuild},
		{"license", "CC BY 4.0"},
		{"attribution", EGLinkAttribution},
		{"manifest_sha256", EGLinkManifestSHA256},
	} {
		got, err := metaValue(db, tc.key)
		if err != nil {
			return fmt.Errorf("import_meta %s: %w", tc.key, err)
		}
		if got != tc.want {
			return fmt.Errorf("import_meta %s = %q, want %q", tc.key, got, tc.want)
		}
	}
	rows, err := db.Query(`SELECT DISTINCT target_build FROM import_meta`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var builds []string
	for rows.Next() {
		var b sql.NullString
		if err := rows.Scan(&b); err != nil {
			return err
		}
		if b.Valid {
			builds = append(builds, b.String)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(builds) != 1 || builds[0] != EGLinkBuild {
		return fmt.Errorf("import_meta target_build column = %v, want [%s]", builds, EGLinkBuild)
	}
	return nil
}

func checkFFImportMeta(db *sql.DB) error {
	var name sql.NullString
	err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='import_meta'`).Scan(&name)
	if err != nil || !name.Valid {
		return fmt.Errorf("import_meta table missing")
	}
	for _, tc := range []struct{ key, want string }{
		{"pinned_commit", FFCommit},
		{"slice_build", FFSliceBuild},
		{"manifest_data_hash", FFManifestDataHash},
		{"attribution", FFAttribution},
	} {
		got, err := metaValue(db, tc.key)
		if err != nil {
			return fmt.Errorf("import_meta %s: %w", tc.key, err)
		}
		if got != tc.want {
			return fmt.Errorf("import_meta %s = %q, want %q", tc.key, got, tc.want)
		}
	}
	return nil
}

type recordAdder struct {
	out    []EncodedRecord
	counts map[string]int64
	seen   map[string]bool
}

func (a *recordAdder) add(kind, key string, payload map[string]any) error {
	sk := kind + "\x1f" + key
	if a.seen[sk] {
		return fmt.Errorf("duplicate record_key %q for record_kind %q", key, kind)
	}
	a.seen[sk] = true
	ps, sha, err := EncodePayload(payload)
	if err != nil {
		return err
	}
	a.out = append(a.out, EncodedRecord{RecordKind: kind, RecordKey: key, Payload: ps, SHA256: sha})
	a.counts[kind]++
	return nil
}

func sortRecords(recs []EncodedRecord) {
	sort.Slice(recs, func(i, j int) bool {
		if recs[i].RecordKind != recs[j].RecordKind {
			return recs[i].RecordKind < recs[j].RecordKind
		}
		if recs[i].RecordKey != recs[j].RecordKey {
			return recs[i].RecordKey < recs[j].RecordKey
		}
		return recs[i].SHA256 < recs[j].SHA256
	})
}

func loadEGLinkRecords(path string) ([]EncodedRecord, map[string]int64, error) {
	db, err := openRO(path)
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	if err := checkEGLinkImportMeta(db); err != nil {
		return nil, nil, err
	}
	a := &recordAdder{counts: map[string]int64{}, seen: map[string]bool{}}
	// object_details
	rows, err := db.Query(`SELECT object_id, name, type FROM object_details ORDER BY object_id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id, typ sql.NullInt64
		var name sql.NullString
		if err := rows.Scan(&id, &name, &typ); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if !id.Valid {
			rows.Close()
			return nil, nil, fmt.Errorf("eglink object_details row with NULL object_id")
		}
		if err := a.add("eglink:object_details", strconv.FormatInt(id.Int64, 10), map[string]any{"object_id": id.Int64, "name": nullStr(name), "type": nullInt(typ)}); err != nil {
			rows.Close()
			return nil, nil, err
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	// quests
	rows, err = db.Query(`SELECT quest_id, title, level, min_level, money, quest_type, race_mask, zone_area_id, description, objectives_text FROM quests ORDER BY quest_id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id, level, minLevel, money, qtype, zone sql.NullInt64
		var title, raceMask, desc, objectives sql.NullString
		if err := rows.Scan(&id, &title, &level, &minLevel, &money, &qtype, &raceMask, &zone, &desc, &objectives); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if !id.Valid {
			rows.Close()
			return nil, nil, fmt.Errorf("eglink quests row with NULL quest_id")
		}
		if err := a.add("eglink:quests", strconv.FormatInt(id.Int64, 10), map[string]any{
			"quest_id": id.Int64, "title": nullStr(title), "level": nullInt(level), "min_level": nullInt(minLevel),
			"money": nullInt(money), "quest_type": nullInt(qtype), "race_mask": nullStr(raceMask), "zone_area_id": nullInt(zone),
			"description": nullStr(desc), "objectives_text": nullStr(objectives),
		}); err != nil {
			rows.Close()
			return nil, nil, err
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	// creature_details
	rows, err = db.Query(`SELECT creature_id, name, title FROM creature_details ORDER BY creature_id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id sql.NullInt64
		var name, title sql.NullString
		if err := rows.Scan(&id, &name, &title); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if !id.Valid {
			rows.Close()
			return nil, nil, fmt.Errorf("eglink creature_details row with NULL creature_id")
		}
		if err := a.add("eglink:creature_details", strconv.FormatInt(id.Int64, 10), map[string]any{"creature_id": id.Int64, "name": nullStr(name), "title": nullStr(title)}); err != nil {
			rows.Close()
			return nil, nil, err
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	sortRecords(a.out)
	return a.out, a.counts, nil
}

func loadFFRecords(path string) ([]EncodedRecord, map[string]int64, error) {
	db, err := openRO(path)
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	if err := checkFFImportMeta(db); err != nil {
		return nil, nil, err
	}
	a := &recordAdder{counts: map[string]int64{}, seen: map[string]bool{}}
	for _, tc := range []struct{ tbl, kind string }{
		{"vend", "ffdb:vend"},
		{"start", "ffdb:start"},
		{"drop", "ffdb:drop"},
	} {
		rows, err := db.Query(`SELECT entity_key, value_json FROM kv WHERE tbl = ? ORDER BY CAST(entity_key AS INTEGER), entity_key`, tc.tbl)
		if err != nil {
			return nil, nil, err
		}
		for rows.Next() {
			var entityKey, valueJSON sql.NullString
			if err := rows.Scan(&entityKey, &valueJSON); err != nil {
				rows.Close()
				return nil, nil, err
			}
			if !entityKey.Valid || !valueJSON.Valid {
				rows.Close()
				return nil, nil, fmt.Errorf("foreverfraddons kv %s row with NULL entity_key/value_json", tc.tbl)
			}
			var v any
			if err := json.Unmarshal([]byte(valueJSON.String), &v); err != nil {
				rows.Close()
				return nil, nil, fmt.Errorf("foreverfraddons kv %s entity_key=%s value_json unmarshal: %w", tc.tbl, entityKey.String, err)
			}
			if err := a.add(tc.kind, entityKey.String, map[string]any{"entity_key": entityKey.String, "value": v}); err != nil {
				rows.Close()
				return nil, nil, err
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, nil, err
		}
		rows.Close()
	}
	sortRecords(a.out)
	return a.out, a.counts, nil
}

// LoadEGLinkVault loads the pinned EGLink file and asserts exact counts/import_meta.
func LoadEGLinkVault(path string) ([]EncodedRecord, map[string]int64, error) {
	recs, counts, err := loadEGLinkRecords(path)
	if err != nil {
		return nil, nil, err
	}
	if counts["eglink:object_details"] != 6212 || counts["eglink:quests"] != 5378 || counts["eglink:creature_details"] != 6398 || len(recs) != ExpectedEGLinkVault {
		return nil, nil, fmt.Errorf("eglink vault counts object_details=%d quests=%d creature_details=%d total=%d, want 6212/5378/6398/%d", counts["eglink:object_details"], counts["eglink:quests"], counts["eglink:creature_details"], len(recs), ExpectedEGLinkVault)
	}
	return recs, counts, nil
}

// LoadFFVault loads the pinned ForeverFrAddons file and asserts exact counts/import_meta.
func LoadFFVault(path string) ([]EncodedRecord, map[string]int64, error) {
	recs, counts, err := loadFFRecords(path)
	if err != nil {
		return nil, nil, err
	}
	if counts["ffdb:vend"] != 3849 || counts["ffdb:start"] != 719 || counts["ffdb:drop"] != 11369 || len(recs) != ExpectedFFVault {
		return nil, nil, fmt.Errorf("foreverfraddons vault counts vend=%d start=%d drop=%d total=%d, want 3849/719/11369/%d", counts["ffdb:vend"], counts["ffdb:start"], counts["ffdb:drop"], len(recs), ExpectedFFVault)
	}
	return recs, counts, nil
}

// PrepareLicenseEvidence reads the already-hash-verified FF source files.
func PrepareLicenseEvidence(eglinkSQLite, ffSQLite, ffSourceDir string) ([]LicenseEvidence, error) {
	abs := func(p string) string {
		a, err := filepath.Abs(p)
		if err != nil {
			return p
		}
		return a
	}
	licDataPath := filepath.Join(ffSourceDir, "LICENSE-DATA.txt")
	licDataBytes, err := os.ReadFile(licDataPath)
	if err != nil {
		return nil, err
	}
	readmePath := filepath.Join(ffSourceDir, "README-SOURCE.txt")
	readmeBytes, err := os.ReadFile(readmePath)
	if err != nil {
		return nil, err
	}
	manifestPath := filepath.Join(ffSourceDir, "manifest.json")
	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, err
	}
	egExcerpt := "import_meta license=CC BY 4.0; " + EGLinkAttribution
	return []LicenseEvidence{
		{
			OriginKey: EGLinkOriginKey, ArtifactKind: "source_snapshot", ArtifactLabel: "world-eglink-36695d33.sqlite",
			SourceFilePath: abs(eglinkSQLite), ArtifactSHA256: PinnedEGLinkSHA256, RepoURL: "https://efficient.games",
			GitCommit: EGLinkCommit, BuildPin: EGLinkBuild,
			Excerpt: egExcerpt, FullText: "",
		},
		{
			OriginKey: FFOriginKey, ArtifactKind: "source_snapshot", ArtifactLabel: "foreverfraddons-4d1999f.sqlite",
			SourceFilePath: abs(ffSQLite), ArtifactSHA256: PinnedFFSHA256, RepoURL: "https://github.com/foreverfraddons/forever-db",
			GitCommit: FFCommit, BuildPin: FFBuild,
			Excerpt: FFAttribution, FullText: "",
		},
		{
			OriginKey: FFOriginKey, ArtifactKind: "license", ArtifactLabel: "ForeverFrAddons LICENSE-DATA.txt",
			SourceFilePath: abs(licDataPath), ArtifactSHA256: SHA256Hex(licDataBytes), RepoURL: "https://github.com/foreverfraddons/forever-db",
			GitCommit: FFCommit, BuildPin: FFBuild,
			Excerpt: excerpt300(string(licDataBytes)), FullText: string(licDataBytes),
		},
		{
			OriginKey: FFOriginKey, ArtifactKind: "license", ArtifactLabel: "ForeverFrAddons README-SOURCE.txt",
			SourceFilePath: abs(readmePath), ArtifactSHA256: SHA256Hex(readmeBytes), RepoURL: "https://github.com/foreverfraddons/forever-db",
			GitCommit: FFCommit, BuildPin: FFBuild,
			Excerpt: excerpt300(string(readmeBytes)), FullText: string(readmeBytes),
		},
		{
			OriginKey: FFOriginKey, ArtifactKind: "manifest", ArtifactLabel: "ForeverFrAddons manifest.json",
			SourceFilePath: abs(manifestPath), ArtifactSHA256: SHA256Hex(manifestBytes), RepoURL: "https://github.com/foreverfraddons/forever-db",
			GitCommit: FFCommit, BuildPin: FFBuild,
			Excerpt: "slice_build " + FFSliceBuild + " manifest_data_hash " + FFManifestDataHash, FullText: string(manifestBytes),
		},
	}, nil
}
