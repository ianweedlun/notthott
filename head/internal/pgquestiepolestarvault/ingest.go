package pgquestiepolestarvault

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

// VerifyIngestPins checks both SQLite files and all license files before any DB write.
func VerifyIngestPins(questieSQLite, polestarSQLite, questieLicense, polestarDir string) (string, string, error) {
	q, err := FileSHA256(questieSQLite)
	if err != nil {
		return "", "", err
	}
	if q != QuestieSQLiteSHA256 {
		return "", "", fmt.Errorf("questie sqlite sha256 mismatch: got %s want %s", q, QuestieSQLiteSHA256)
	}
	p, err := FileSHA256(polestarSQLite)
	if err != nil {
		return "", "", err
	}
	if p != PolestarSQLiteSHA256 {
		return "", "", fmt.Errorf("polestar sqlite sha256 mismatch: got %s want %s", p, PolestarSQLiteSHA256)
	}
	if err := VerifySHA256(questieLicense, QuestieLicenseSHA256); err != nil {
		return "", "", fmt.Errorf("questie license: %w", err)
	}
	if err := VerifySHA256(filepath.Join(polestarDir, "LICENSE"), PolestarLicenseSHA256); err != nil {
		return "", "", fmt.Errorf("polestar LICENSE: %w", err)
	}
	if err := VerifySHA256(filepath.Join(polestarDir, "LICENSE-CC-BY-4.0.txt"), PolestarLicenseCCSHA256); err != nil {
		return "", "", fmt.Errorf("polestar LICENSE-CC-BY-4.0.txt: %w", err)
	}
	if err := VerifySHA256(filepath.Join(polestarDir, "datapackage.json"), PolestarDatapackageSHA256); err != nil {
		return "", "", fmt.Errorf("polestar datapackage.json: %w", err)
	}
	return q, p, nil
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

func excerpt240(s string) string {
	r := []rune(s)
	if len(r) > 240 {
		r = r[:240]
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

func checkImportMeta(db *sql.DB, wantCommit, wantBuild, wantVersion string) error {
	var name sql.NullString
	err := db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name='import_meta'`).Scan(&name)
	if err != nil || !name.Valid {
		return fmt.Errorf("import_meta table missing")
	}
	var v sql.NullString
	err = db.QueryRow(`SELECT value FROM import_meta WHERE key='source_commit' LIMIT 1`).Scan(&v)
	if err != nil {
		return fmt.Errorf("import_meta source_commit: %w", err)
	}
	if !v.Valid || v.String != wantCommit {
		return fmt.Errorf("import_meta source_commit = %q, want %q", v.String, wantCommit)
	}
	if wantVersion != "" {
		var vv sql.NullString
		err = db.QueryRow(`SELECT value FROM import_meta WHERE key='source_version' LIMIT 1`).Scan(&vv)
		if err != nil {
			return fmt.Errorf("import_meta source_version: %w", err)
		}
		if !vv.Valid || vv.String != wantVersion {
			return fmt.Errorf("import_meta source_version = %q, want %q", vv.String, wantVersion)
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
	if len(builds) != 1 || builds[0] != wantBuild {
		return fmt.Errorf("import_meta target_build = %v, want [%s]", builds, wantBuild)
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

func loadQuestieRecords(path string) ([]EncodedRecord, map[string]int64, error) {
	db, err := openRO(path)
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	if err := checkImportMeta(db, QuestieCommit, QuestieTargetBuild, ""); err != nil {
		return nil, nil, err
	}
	a := &recordAdder{counts: map[string]int64{}, seen: map[string]bool{}}
	// items
	rows, err := db.Query(`SELECT id, name FROM items ORDER BY id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id sql.NullInt64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if !id.Valid {
			rows.Close()
			return nil, nil, fmt.Errorf("questie items row with NULL id")
		}
		if err := a.add("questie:items", strconv.FormatInt(id.Int64, 10), map[string]any{"id": id.Int64, "name": nullStr(name)}); err != nil {
			rows.Close()
			return nil, nil, err
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	// npcs
	rows, err = db.Query(`SELECT id, name, zone, level FROM npcs ORDER BY id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id, zone sql.NullInt64
		var name, level sql.NullString
		if err := rows.Scan(&id, &name, &zone, &level); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if !id.Valid {
			rows.Close()
			return nil, nil, fmt.Errorf("questie npcs row with NULL id")
		}
		if err := a.add("questie:npcs", strconv.FormatInt(id.Int64, 10), map[string]any{"id": id.Int64, "name": nullStr(name), "zone": nullInt(zone), "level": nullStr(level)}); err != nil {
			rows.Close()
			return nil, nil, err
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	// objects
	rows, err = db.Query(`SELECT id, name, zone, quest_ids FROM objects ORDER BY id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id, zone sql.NullInt64
		var name, qids sql.NullString
		if err := rows.Scan(&id, &name, &zone, &qids); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if !id.Valid {
			rows.Close()
			return nil, nil, fmt.Errorf("questie objects row with NULL id")
		}
		var qv any
		if qids.Valid {
			var ids []int64
			if err := json.Unmarshal([]byte(qids.String), &ids); err != nil {
				rows.Close()
				return nil, nil, fmt.Errorf("questie objects id=%d quest_ids unmarshal: %w", id.Int64, err)
			}
			if ids == nil {
				ids = []int64{}
			}
			qv = ids
		} else {
			qv = nil
		}
		if err := a.add("questie:objects", strconv.FormatInt(id.Int64, 10), map[string]any{"id": id.Int64, "name": nullStr(name), "zone": nullInt(zone), "quest_ids": qv}); err != nil {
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
	rows, err = db.Query(`SELECT id, title, level, zone, objective_text, description FROM quests ORDER BY id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id, level, zone sql.NullInt64
		var title, obj, desc sql.NullString
		if err := rows.Scan(&id, &title, &level, &zone, &obj, &desc); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if !id.Valid {
			rows.Close()
			return nil, nil, fmt.Errorf("questie quests row with NULL id")
		}
		if err := a.add("questie:quests", strconv.FormatInt(id.Int64, 10), map[string]any{"id": id.Int64, "title": nullStr(title), "level": nullInt(level), "zone": nullInt(zone), "objective_text": nullStr(obj), "description": nullStr(desc)}); err != nil {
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

func loadPolestarRecords(path string) ([]EncodedRecord, map[string]int64, error) {
	db, err := openRO(path)
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	if err := checkImportMeta(db, PolestarCommit, PolestarTargetBuild, "2026.12.1"); err != nil {
		return nil, nil, err
	}
	a := &recordAdder{counts: map[string]int64{}, seen: map[string]bool{}}
	// item
	rows, err := db.Query(`SELECT id, name FROM item ORDER BY id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id sql.NullInt64
		var name sql.NullString
		if err := rows.Scan(&id, &name); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if !id.Valid {
			rows.Close()
			return nil, nil, fmt.Errorf("polestar item row with NULL id")
		}
		if err := a.add("polestar:item", strconv.FormatInt(id.Int64, 10), map[string]any{"id": id.Int64, "name": nullStr(name)}); err != nil {
			rows.Close()
			return nil, nil, err
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	// npc
	rows, err = db.Query(`SELECT id, name, subname, level_min, level_max FROM npc ORDER BY id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id, lmin, lmax sql.NullInt64
		var name, sub sql.NullString
		if err := rows.Scan(&id, &name, &sub, &lmin, &lmax); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if !id.Valid {
			rows.Close()
			return nil, nil, fmt.Errorf("polestar npc row with NULL id")
		}
		if err := a.add("polestar:npc", strconv.FormatInt(id.Int64, 10), map[string]any{"id": id.Int64, "name": nullStr(name), "subname": nullStr(sub), "level_min": nullInt(lmin), "level_max": nullInt(lmax)}); err != nil {
			rows.Close()
			return nil, nil, err
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	// object
	rows, err = db.Query(`SELECT id, name, type FROM object ORDER BY id`)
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
			return nil, nil, fmt.Errorf("polestar object row with NULL id")
		}
		if err := a.add("polestar:object", strconv.FormatInt(id.Int64, 10), map[string]any{"id": id.Int64, "name": nullStr(name), "type": nullInt(typ)}); err != nil {
			rows.Close()
			return nil, nil, err
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	// quest
	rows, err = db.Query(`SELECT id, title, level, min_level, money_copper, side, type, zone_area, classes, races FROM quest ORDER BY id`)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var id, level, minLevel, money, side, typ, zoneArea, classes, races sql.NullInt64
		var title sql.NullString
		if err := rows.Scan(&id, &title, &level, &minLevel, &money, &side, &typ, &zoneArea, &classes, &races); err != nil {
			rows.Close()
			return nil, nil, err
		}
		if !id.Valid {
			rows.Close()
			return nil, nil, fmt.Errorf("polestar quest row with NULL id")
		}
		if err := a.add("polestar:quest", strconv.FormatInt(id.Int64, 10), map[string]any{
			"id": id.Int64, "title": nullStr(title), "level": nullInt(level), "min_level": nullInt(minLevel),
			"money_copper": nullInt(money), "side": nullInt(side), "type": nullInt(typ), "zone_area": nullInt(zoneArea),
			"classes": nullInt(classes), "races": nullInt(races),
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
	sortRecords(a.out)
	return a.out, a.counts, nil
}

// LoadQuestieVault loads the pinned questie file and asserts exact counts/import_meta.
func LoadQuestieVault(path string) ([]EncodedRecord, map[string]int64, error) {
	recs, counts, err := loadQuestieRecords(path)
	if err != nil {
		return nil, nil, err
	}
	if counts["questie:items"] != 14889 || counts["questie:npcs"] != 10119 || counts["questie:objects"] != 6645 || counts["questie:quests"] != 4244 || len(recs) != ExpectedQuestieVault {
		return nil, nil, fmt.Errorf("questie vault counts items=%d npcs=%d objects=%d quests=%d total=%d, want 14889/10119/6645/4244/%d", counts["questie:items"], counts["questie:npcs"], counts["questie:objects"], counts["questie:quests"], len(recs), ExpectedQuestieVault)
	}
	return recs, counts, nil
}

// LoadPolestarVault loads the pinned polestar file and asserts exact counts/import_meta.
func LoadPolestarVault(path string) ([]EncodedRecord, map[string]int64, error) {
	recs, counts, err := loadPolestarRecords(path)
	if err != nil {
		return nil, nil, err
	}
	if counts["polestar:item"] != 26039 || counts["polestar:npc"] != 15310 || counts["polestar:object"] != 10917 || counts["polestar:quest"] != 6065 || len(recs) != ExpectedPolestarVault {
		return nil, nil, fmt.Errorf("polestar vault counts item=%d npc=%d object=%d quest=%d total=%d, want 26039/15310/10917/6065/%d", counts["polestar:item"], counts["polestar:npc"], counts["polestar:object"], counts["polestar:quest"], len(recs), ExpectedPolestarVault)
	}
	return recs, counts, nil
}

// PrepareLicenseEvidence reads the already-hash-verified license files.
func PrepareLicenseEvidence(questieSQLite, polestarSQLite, questieLicense, polestarDir string) ([]LicenseEvidence, error) {
	abs := func(p string) string {
		a, err := filepath.Abs(p)
		if err != nil {
			return p
		}
		return a
	}
	read := func(p string) ([]byte, error) { return os.ReadFile(p) }
	qLicBytes, err := read(questieLicense)
	if err != nil {
		return nil, err
	}
	pLicPath := filepath.Join(polestarDir, "LICENSE")
	pLicBytes, err := read(pLicPath)
	if err != nil {
		return nil, err
	}
	pCCPath := filepath.Join(polestarDir, "LICENSE-CC-BY-4.0.txt")
	pCCBytes, err := read(pCCPath)
	if err != nil {
		return nil, err
	}
	pDataPath := filepath.Join(polestarDir, "datapackage.json")
	pDataBytes, err := read(pDataPath)
	if err != nil {
		return nil, err
	}
	var dp struct {
		ProducerCommit string          `json:"producerCommit"`
		Licenses       json.RawMessage `json:"licenses"`
	}
	if err := json.Unmarshal(pDataBytes, &dp); err != nil {
		return nil, fmt.Errorf("datapackage.json: %w", err)
	}
	licExcerpt := ""
	if len(dp.Licenses) > 0 {
		var lv any
		if err := json.Unmarshal(dp.Licenses, &lv); err != nil {
			return nil, err
		}
		b, _ := json.Marshal(lv)
		licExcerpt = string(b)
	}
	return []LicenseEvidence{
		{
			OriginKey: "questiedb", ArtifactKind: "source_snapshot", ArtifactLabel: "world-questie-5a68449a377a-v2.sqlite",
			SourceFilePath: abs(questieSQLite), ArtifactSHA256: QuestieSQLiteSHA256, RepoURL: "https://github.com/Questie/QuestieDB.git",
			GitCommit: "5a68449a377a079b5266ded5ce8bcc132586de17", BuildPin: "1.60.1.69893",
			Excerpt: "Pinned QuestieDB staging SQLite; sha256 verified on ingest", FullText: "",
		},
		{
			OriginKey: "questiedb", ArtifactKind: "license", ArtifactLabel: "QuestieDB LICENSE.md",
			SourceFilePath: abs(questieLicense), ArtifactSHA256: SHA256Hex(qLicBytes), RepoURL: "https://github.com/Questie/QuestieDB.git",
			GitCommit: "5a68449a377a079b5266ded5ce8bcc132586de17", BuildPin: "1.60.1.69893",
			Excerpt: excerpt240(string(qLicBytes)), FullText: string(qLicBytes),
		},
		{
			OriginKey: "polestar", ArtifactKind: "source_snapshot", ArtifactLabel: "world-polestar-2026.12.1.sqlite",
			SourceFilePath: abs(polestarSQLite), ArtifactSHA256: PolestarSQLiteSHA256, RepoURL: "https://github.com/Polestar-Guides/polestar.git",
			GitCommit: "ca47a79499df17026c035db02f5f7e173740856e", BuildPin: "1.60.1.71346",
			Excerpt: "Pinned Polestar 2026.12.1 staging SQLite; sha256 verified on ingest", FullText: "",
		},
		{
			OriginKey: "polestar", ArtifactKind: "license", ArtifactLabel: "Polestar LICENSE",
			SourceFilePath: abs(pLicPath), ArtifactSHA256: SHA256Hex(pLicBytes), RepoURL: "https://github.com/Polestar-Guides/polestar.git",
			GitCommit: "ca47a79499df17026c035db02f5f7e173740856e", BuildPin: "1.60.1.71346",
			Excerpt: excerpt240(string(pLicBytes)), FullText: string(pLicBytes),
		},
		{
			OriginKey: "polestar", ArtifactKind: "license", ArtifactLabel: "Polestar LICENSE-CC-BY-4.0.txt",
			SourceFilePath: abs(pCCPath), ArtifactSHA256: SHA256Hex(pCCBytes), RepoURL: "https://github.com/Polestar-Guides/polestar.git",
			GitCommit: "ca47a79499df17026c035db02f5f7e173740856e", BuildPin: "1.60.1.71346",
			Excerpt: excerpt240(string(pCCBytes)), FullText: string(pCCBytes),
		},
		{
			OriginKey: "polestar", ArtifactKind: "datapackage_manifest", ArtifactLabel: "Polestar datapackage.json",
			SourceFilePath: abs(pDataPath), ArtifactSHA256: SHA256Hex(pDataBytes), RepoURL: "https://github.com/Polestar-Guides/polestar.git",
			GitCommit: dp.ProducerCommit, BuildPin: "1.60.1.71346",
			Excerpt: licExcerpt, FullText: string(pDataBytes),
		},
	}, nil
}
