package pgforeverdbcore

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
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

// ParseStats reports non-assertion skips encountered while building Vault rows.
type ParseStats struct {
	SkippedMalformedRows int64            `json:"skipped_malformed_rows"`
	InvalidValues        map[string]int64 `json:"skipped_invalid_value"`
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

// VerifyArtifactPin checks the compressed file sha256 before any decoding.
func VerifyArtifactPin(path string) (string, error) {
	got, err := FileSHA256(path)
	if err != nil {
		return "", err
	}
	if got != PinnedSHA256 {
		return "", fmt.Errorf("artifact sha256 mismatch for %s: got %s want %s", filepath.Base(path), got, PinnedSHA256)
	}
	return got, nil
}

func EncodePayload(m map[string]any) (string, string, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return "", "", err
	}
	return string(b), SHA256Hex(b), nil
}

func sortRecords(recs []EncodedRecord) {
	sort.Slice(recs, func(i, j int) bool {
		if recs[i].RecordKind != recs[j].RecordKind {
			return recs[i].RecordKind < recs[j].RecordKind
		}
		return recs[i].RecordKey < recs[j].RecordKey
	})
}

func VaultDigest(records []EncodedRecord) string {
	sorted := append([]EncodedRecord(nil), records...)
	sortRecords(sorted)
	h := sha256.New()
	for _, r := range sorted {
		fmt.Fprintf(h, "%s\x1f%s\x1f%s\n", r.RecordKind, r.RecordKey, r.SHA256)
	}
	return hex.EncodeToString(h.Sum(nil))
}

type sourceEntry struct {
	Name    string `json:"name"`
	Licence string `json:"licence"`
	Repo    string `json:"repo"`
}

type coreDoc struct {
	Meta struct {
		Hash       string         `json:"hash"`
		Build      string         `json:"build"`
		Counts     map[string]int `json:"counts"`
		SourceList []sourceEntry  `json:"sourceList"`
	} `json:"meta"`
	Quest map[string]json.RawMessage `json:"quest"`
	Obj   map[string]json.RawMessage `json:"obj"`
	NPC   map[string]json.RawMessage `json:"npc"`
}

func decodeCoreDoc(data []byte, enforcePinnedCounts bool) (*coreDoc, error) {
	var doc coreDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Meta.Hash != ExpectedDataHash {
		return nil, fmt.Errorf("meta.hash mismatch: got %q want %q", doc.Meta.Hash, ExpectedDataHash)
	}
	if doc.Meta.Build != ExpectedMetaBuild {
		return nil, fmt.Errorf("meta.build mismatch: got %q want %q", doc.Meta.Build, ExpectedMetaBuild)
	}
	if len(doc.Meta.SourceList) == 0 {
		return nil, fmt.Errorf("meta.sourceList is empty")
	}
	for _, tbl := range []string{"quest", "obj", "npc"} {
		n := tableLen(&doc, tbl)
		if doc.Meta.Counts[tbl] != n {
			return nil, fmt.Errorf("meta.counts[%s]=%d != len(%s)=%d", tbl, doc.Meta.Counts[tbl], tbl, n)
		}
	}
	if enforcePinnedCounts {
		if len(doc.Quest) != ExpectedQuestRows || len(doc.Obj) != ExpectedObjRows || len(doc.NPC) != ExpectedNPCRows {
			return nil, fmt.Errorf("table sizes quest=%d obj=%d npc=%d, want %d/%d/%d", len(doc.Quest), len(doc.Obj), len(doc.NPC), ExpectedQuestRows, ExpectedObjRows, ExpectedNPCRows)
		}
	}
	return &doc, nil
}

func tableLen(doc *coreDoc, tbl string) int {
	switch tbl {
	case "quest":
		return len(doc.Quest)
	case "obj":
		return len(doc.Obj)
	case "npc":
		return len(doc.NPC)
	}
	return -1
}

func decodeTuple(raw json.RawMessage) ([]any, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	arr, ok := v.([]any)
	return arr, ok
}

func sortedKeys(m map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func buildVaultFromDoc(doc *coreDoc) ([]EncodedRecord, ParseStats, error) {
	stats := ParseStats{InvalidValues: map[string]int64{}}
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

	for _, k := range sortedKeys(doc.Quest) {
		id, err := strconv.ParseInt(k, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != k {
			stats.SkippedMalformedRows++
			continue
		}
		tup, ok := decodeTuple(doc.Quest[k])
		if !ok || len(tup) < 3 {
			stats.SkippedMalformedRows++
			continue
		}
		p := map[string]any{"id": id}
		if v, ok := nonEmptyString(tup[0]); ok {
			p["title"] = v
		} else {
			stats.InvalidValues["quest.title"]++
		}
		if v, ok := nonNegInt(tup[1]); ok {
			p["level"] = v
		} else {
			stats.InvalidValues["quest.level"]++
		}
		if v, ok := nonNegInt(tup[2]); ok {
			p["min_level"] = v
		} else {
			stats.InvalidValues["quest.min_level"]++
		}
		if err := add(RecordKindQuest, k, p); err != nil {
			return nil, stats, err
		}
	}

	for _, k := range sortedKeys(doc.Obj) {
		id, err := strconv.ParseInt(k, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != k {
			stats.SkippedMalformedRows++
			continue
		}
		tup, ok := decodeTuple(doc.Obj[k])
		if !ok || len(tup) < 1 {
			stats.SkippedMalformedRows++
			continue
		}
		p := map[string]any{"id": id}
		if v, ok := nonEmptyString(tup[0]); ok {
			p["name"] = v
		} else {
			stats.InvalidValues["object.name"]++
		}
		if err := add(RecordKindObj, k, p); err != nil {
			return nil, stats, err
		}
	}

	for _, k := range sortedKeys(doc.NPC) {
		id, err := strconv.ParseInt(k, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != k {
			stats.SkippedMalformedRows++
			continue
		}
		tup, ok := decodeTuple(doc.NPC[k])
		if !ok || len(tup) < 5 {
			stats.SkippedMalformedRows++
			continue
		}
		p := map[string]any{"id": id}
		if v, ok := nonEmptyString(tup[0]); ok {
			p["name"] = v
		} else {
			stats.InvalidValues["npc.name"]++
		}
		lo, ok1 := nonNegInt(tup[2])
		hi, ok2 := nonNegInt(tup[3])
		if ok1 && ok2 && lo >= 1 && hi >= 1 {
			p["level"] = []int64{lo, hi}
		} else {
			stats.InvalidValues["npc.level"]++
		}
		if err := add(RecordKindNPC, k, p); err != nil {
			return nil, stats, err
		}
	}
	sortRecords(recs)
	return recs, stats, nil
}

func readGzipJSON(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	return io.ReadAll(gz)
}

// LoadVault verifies the pinned compressed sha256, then builds Vault records.
func LoadVault(path string) ([]EncodedRecord, ParseStats, string, error) {
	sha, err := VerifyArtifactPin(path)
	if err != nil {
		return nil, ParseStats{}, "", err
	}
	data, err := readGzipJSON(path)
	if err != nil {
		return nil, ParseStats{}, sha, err
	}
	doc, err := decodeCoreDoc(data, true)
	if err != nil {
		return nil, ParseStats{}, sha, err
	}
	recs, stats, err := buildVaultFromDoc(doc)
	return recs, stats, sha, err
}

func absPath(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}

// PrepareLicenseEvidence returns the snapshot attribution row and the
// meta.sourceList component-license row. It fails closed on a sha256 mismatch.
func PrepareLicenseEvidence(path string) ([]LicenseEvidence, error) {
	if _, err := VerifyArtifactPin(path); err != nil {
		return nil, err
	}
	data, err := readGzipJSON(path)
	if err != nil {
		return nil, err
	}
	doc, err := decodeCoreDoc(data, true)
	if err != nil {
		return nil, err
	}
	entries := make([]sourceEntry, 0, len(doc.Meta.SourceList))
	for _, s := range doc.Meta.SourceList {
		entries = append(entries, sourceEntry{Name: s.Name, Licence: s.Licence, Repo: s.Repo})
	}
	excerptBytes, err := json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	ap := absPath(path)
	return []LicenseEvidence{
		{
			OriginKey: OriginKey, ArtifactKind: "source_snapshot", ArtifactLabel: "forever.json.gz",
			SourceFilePath: ap, ArtifactSHA256: PinnedSHA256, RepoURL: RepoURL,
			GitCommit: SourceCommit, BuildPin: ClientBuild, Excerpt: AttributionText, FullText: "",
		},
		{
			OriginKey: OriginKey, ArtifactKind: "license", ArtifactLabel: "meta.sourceList component licences",
			SourceFilePath: ap, ArtifactSHA256: SHA256Hex(excerptBytes), RepoURL: RepoURL,
			GitCommit: SourceCommit, BuildPin: ClientBuild, Excerpt: string(excerptBytes), FullText: string(excerptBytes),
		},
	}, nil
}
