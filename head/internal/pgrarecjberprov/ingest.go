package pgrarecjberprov

import (
	"compress/gzip"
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

type EncodedRecord struct {
	RecordKind string
	RecordKey  string
	Payload    string
	SHA256     string
}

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
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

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

func EncodePayload(m map[string]any) (string, string, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return "", "", err
	}
	return string(b), SHA256Hex(b), nil
}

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

func excerpt240(s string) string {
	r := []rune(s)
	if len(r) > 240 {
		r = r[:240]
	}
	return string(r)
}

// --- Rare ---

type rareSourceEntry struct {
	Name    string `json:"name"`
	Licence string `json:"licence"`
	Repo    string `json:"repo"`
}

type rareDoc struct {
	Meta struct {
		Hash       string            `json:"hash"`
		Build      string            `json:"build"`
		Counts     map[string]int    `json:"counts"`
		SourceList []rareSourceEntry `json:"sourceList"`
	} `json:"meta"`
	Sbuild struct {
		Build string `json:"build"`
	} `json:"sbuild"`
	Rarenpc map[string]struct {
		R  int   `json:"r"`
		Lv []int `json:"lv"`
	} `json:"rarenpc"`
}

func decodeRareDoc(data []byte) (*rareDoc, error) {
	var doc rareDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Meta.Hash != RareDataHash {
		return nil, fmt.Errorf("rare meta.hash mismatch: got %q want %q", doc.Meta.Hash, RareDataHash)
	}
	if doc.Meta.Build != RareMetaBuild {
		return nil, fmt.Errorf("rare meta.build mismatch: got %q want %q", doc.Meta.Build, RareMetaBuild)
	}
	if doc.Sbuild.Build != RareArtifactBuild {
		return nil, fmt.Errorf("rare sbuild.build mismatch: got %q want %q", doc.Sbuild.Build, RareArtifactBuild)
	}
	if doc.Meta.Counts["rarenpc"] != len(doc.Rarenpc) {
		return nil, fmt.Errorf("rare meta.counts[rarenpc]=%d != len(rarenpc)=%d", doc.Meta.Counts["rarenpc"], len(doc.Rarenpc))
	}
	if len(doc.Rarenpc) != RareEntryCount {
		return nil, fmt.Errorf("rare rarenpc count = %d, want %d", len(doc.Rarenpc), RareEntryCount)
	}
	for k, v := range doc.Rarenpc {
		id, err := strconv.ParseInt(k, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("rare rarenpc key %q is not a positive id", k)
		}
		if v.R != 2 && v.R != 4 {
			return nil, fmt.Errorf("rare rarenpc %d r=%d, want 2 or 4", id, v.R)
		}
	}
	return &doc, nil
}

func loadRareRecordsFromDoc(doc *rareDoc) ([]EncodedRecord, error) {
	var recs []EncodedRecord
	seen := map[string]bool{}
	add := func(kind, key string, payload map[string]any) error {
		dup := kind + "\x1f" + key
		if seen[dup] {
			return fmt.Errorf("duplicate record_key %q for record_kind %q", key, kind)
		}
		seen[dup] = true
		ps, sha, err := EncodePayload(payload)
		if err != nil {
			return err
		}
		recs = append(recs, EncodedRecord{RecordKind: kind, RecordKey: key, Payload: ps, SHA256: sha})
		return nil
	}
	// deterministic iteration
	keys := make([]string, 0, len(doc.Rarenpc))
	for k := range doc.Rarenpc {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := doc.Rarenpc[k]
		id, _ := strconv.ParseInt(k, 10, 64)
		lv64 := make([]int64, 0, len(v.Lv))
		for _, x := range v.Lv {
			lv64 = append(lv64, int64(x))
		}
		if err := add("rare:rarenpc", strconv.FormatInt(id, 10), map[string]any{
			"id": id, "r": int64(v.R), "lv": lv64,
		}); err != nil {
			return nil, err
		}
	}
	if err := add("rare:meta", "meta", map[string]any{
		"hash": doc.Meta.Hash, "build": doc.Meta.Build, "sbuild_build": doc.Sbuild.Build, "rarenpc_count": int64(len(doc.Rarenpc)),
	}); err != nil {
		return nil, err
	}
	sortRecords(recs)
	return recs, nil
}

func LoadRareVault(path string) ([]EncodedRecord, map[string]int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, nil, err
	}
	defer gz.Close()
	data, err := io.ReadAll(gz)
	if err != nil {
		return nil, nil, err
	}
	doc, err := decodeRareDoc(data)
	if err != nil {
		return nil, nil, err
	}
	recs, err := loadRareRecordsFromDoc(doc)
	if err != nil {
		return nil, nil, err
	}
	counts := map[string]int64{}
	for _, r := range recs {
		counts[r.RecordKind]++
	}
	if counts["rare:rarenpc"] != 414 || counts["rare:meta"] != 1 || len(recs) != 415 {
		return nil, nil, fmt.Errorf("rare vault counts = %v total %d, want rare:rarenpc=414 rare:meta=1 total 415", counts, len(recs))
	}
	return recs, counts, nil
}

// --- CJBEr ---

func openRO(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path+"?mode=ro")
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func distinctStrings(db *sql.DB, query string) ([]string, error) {
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func checkDistinct(db *sql.DB, table, column, want string) error {
	vals, err := distinctStrings(db, fmt.Sprintf("SELECT DISTINCT %s FROM %s", column, table))
	if err != nil {
		return err
	}
	if len(vals) != 1 || vals[0] != want {
		return fmt.Errorf("%s.%s distinct = %v, want [%s]", table, column, vals, want)
	}
	return nil
}

func loadCJRecords(path string) ([]EncodedRecord, map[string]int64, error) {
	db, err := openRO(path)
	if err != nil {
		return nil, nil, err
	}
	defer db.Close()
	for _, tbl := range []string{"dungeon_entrances", "dungeon_zones"} {
		if err := checkDistinct(db, tbl, "source_commit", CJCommit); err != nil {
			return nil, nil, err
		}
		if err := checkDistinct(db, tbl, "source_build", CJBuild); err != nil {
			return nil, nil, err
		}
	}
	var recs []EncodedRecord
	seen := map[string]bool{}
	add := func(kind, key string, payload map[string]any) error {
		dup := kind + "\x1f" + key
		if seen[dup] {
			return fmt.Errorf("duplicate record_key %q for record_kind %q", key, kind)
		}
		seen[dup] = true
		ps, sha, err := EncodePayload(payload)
		if err != nil {
			return err
		}
		recs = append(recs, EncodedRecord{RecordKind: kind, RecordKey: key, Payload: ps, SHA256: sha})
		return nil
	}
	// dungeon_zones
	rows, err := db.Query(`SELECT instance_map_id, zone_ui_map_id FROM dungeon_zones ORDER BY instance_map_id, zone_ui_map_id`)
	if err != nil {
		return nil, nil, err
	}
	type zrow struct{ imap, zumap int64 }
	var zrows []zrow
	for rows.Next() {
		var z zrow
		if err := rows.Scan(&z.imap, &z.zumap); err != nil {
			rows.Close()
			return nil, nil, err
		}
		zrows = append(zrows, z)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, nil, err
	}
	rows.Close()
	for _, z := range zrows {
		key := strconv.FormatInt(z.imap, 10) + ":" + strconv.FormatInt(z.zumap, 10)
		if err := add("cjber:dungeon_zones", key, map[string]any{"instance_map_id": z.imap, "zone_ui_map_id": z.zumap}); err != nil {
			return nil, nil, err
		}
	}
	// dungeon_entrances
	rows2, err := db.Query(`SELECT instance_map_id, ui_map_id, x, y FROM dungeon_entrances ORDER BY instance_map_id`)
	if err != nil {
		return nil, nil, err
	}
	type erow struct {
		imap, uimap int64
		x, y        float64
	}
	var erows []erow
	for rows2.Next() {
		var e erow
		if err := rows2.Scan(&e.imap, &e.uimap, &e.x, &e.y); err != nil {
			rows2.Close()
			return nil, nil, err
		}
		erows = append(erows, e)
	}
	if err := rows2.Err(); err != nil {
		rows2.Close()
		return nil, nil, err
	}
	rows2.Close()
	for _, e := range erows {
		if err := add("cjber:dungeon_entrances", strconv.FormatInt(e.imap, 10), map[string]any{"instance_map_id": e.imap, "ui_map_id": e.uimap, "x": e.x, "y": e.y}); err != nil {
			return nil, nil, err
		}
	}
	sortRecords(recs)
	return recs, nil, nil
}

func LoadCJVault(path string) ([]EncodedRecord, map[string]int64, error) {
	recs, _, err := loadCJRecords(path)
	if err != nil {
		return nil, nil, err
	}
	counts := map[string]int64{}
	for _, r := range recs {
		counts[r.RecordKind]++
	}
	if counts["cjber:dungeon_zones"] != 38 || counts["cjber:dungeon_entrances"] != 25 || len(recs) != 63 {
		return nil, nil, fmt.Errorf("cjber vault counts = %v total %d, want cjber:dungeon_zones=38 cjber:dungeon_entrances=25 total 63", counts, len(recs))
	}
	return recs, counts, nil
}

// --- Pins and evidence ---

func VerifyIngestPins(rareGz, cjSQLite, tweaksDir string) (string, string, error) {
	rareSHA, err := FileSHA256(rareGz)
	if err != nil {
		return "", "", err
	}
	if rareSHA != PinnedRareGzSHA256 {
		return "", "", fmt.Errorf("rare gz sha256 mismatch: got %s want %s", rareSHA, PinnedRareGzSHA256)
	}
	cjSHA, err := FileSHA256(cjSQLite)
	if err != nil {
		return "", "", err
	}
	if cjSHA != PinnedCJSHA256 {
		return "", "", fmt.Errorf("cjber sqlite sha256 mismatch: got %s want %s", cjSHA, PinnedCJSHA256)
	}
	lic, err := os.ReadFile(filepath.Join(tweaksDir, "LICENSE"))
	if err != nil {
		return "", "", err
	}
	if SHA256Hex(lic) != TweaksLicenseSHA256 {
		return "", "", fmt.Errorf("TweaksForever LICENSE sha256 mismatch: got %s want %s", SHA256Hex(lic), TweaksLicenseSHA256)
	}
	toc, err := os.ReadFile(filepath.Join(tweaksDir, "TweaksForever.toc"))
	if err != nil {
		return "", "", err
	}
	if SHA256Hex(toc) != TweaksTocSHA256 {
		return "", "", fmt.Errorf("TweaksForever.toc sha256 mismatch: got %s want %s", SHA256Hex(toc), TweaksTocSHA256)
	}
	if !strings.Contains(string(toc), "GPL-3.0-or-later") {
		return "", "", fmt.Errorf("TweaksForever.toc missing GPL-3.0-or-later")
	}
	return rareSHA, cjSHA, nil
}

func absPath(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}

func PrepareLicenseEvidence(rareGz, cjSQLite, tweaksDir string) ([]LicenseEvidence, error) {
	// Rare: need sourceList excerpt from doc. Re-read gz (caller already verified pins).
	f, err := os.Open(rareGz)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(gz)
	gz.Close()
	if err != nil {
		return nil, err
	}
	doc, err := decodeRareDoc(data)
	if err != nil {
		return nil, err
	}
	// Build compact JSON array of {name,licence,repo}
	type entry struct {
		Name    string `json:"name"`
		Licence string `json:"licence"`
		Repo    string `json:"repo"`
	}
	entries := make([]entry, 0, len(doc.Meta.SourceList))
	for _, s := range doc.Meta.SourceList {
		entries = append(entries, entry{s.Name, s.Licence, s.Repo})
	}
	excerptBytes, err := json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	licPath := filepath.Join(tweaksDir, "LICENSE")
	tocPath := filepath.Join(tweaksDir, "TweaksForever.toc")
	lic, err := os.ReadFile(licPath)
	if err != nil {
		return nil, err
	}
	toc, err := os.ReadFile(tocPath)
	if err != nil {
		return nil, err
	}
	var matching []string
	for _, line := range strings.Split(string(toc), "\n") {
		if strings.Contains(line, "License") || strings.Contains(line, "Version") {
			matching = append(matching, line)
		}
	}
	ev := []LicenseEvidence{
		{
			OriginKey: RareOriginKey, ArtifactKind: "source_snapshot", ArtifactLabel: "forever.json.gz",
			SourceFilePath: absPath(rareGz), ArtifactSHA256: PinnedRareGzSHA256, RepoURL: RareRepoURL,
			GitCommit: RareSourceCommit, BuildPin: RareArtifactBuild, Excerpt: string(excerptBytes), FullText: "",
		},
		{
			OriginKey: CJOriginKey, ArtifactKind: "source_snapshot", ArtifactLabel: "annot-cjber-2026-12-22.sqlite",
			SourceFilePath: absPath(cjSQLite), ArtifactSHA256: PinnedCJSHA256, RepoURL: "https://github.com/cjber/tweaks-forever",
			GitCommit: CJCommit, BuildPin: CJBuild, Excerpt: "Pinned CJBEr SQLite staging artifact", FullText: "",
		},
		{
			OriginKey: CJOriginKey, ArtifactKind: "license", ArtifactLabel: "TweaksForever LICENSE",
			SourceFilePath: absPath(licPath), ArtifactSHA256: SHA256Hex(lic), RepoURL: "https://github.com/cjber/tweaks-forever",
			GitCommit: CJCommit, BuildPin: CJBuild, Excerpt: excerpt240(string(lic)), FullText: string(lic),
		},
		{
			OriginKey: CJOriginKey, ArtifactKind: "addon_manifest", ArtifactLabel: "TweaksForever.toc",
			SourceFilePath: absPath(tocPath), ArtifactSHA256: SHA256Hex(toc), RepoURL: "https://github.com/cjber/tweaks-forever",
			GitCommit: CJCommit, BuildPin: CJBuild, Excerpt: strings.Join(matching, "\n"), FullText: string(toc),
		},
	}
	return ev, nil
}
