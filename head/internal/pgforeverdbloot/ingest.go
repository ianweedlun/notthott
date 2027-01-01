package pgforeverdbloot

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

// ParseStats reports non-assertion skips and raw-source anomalies preserved in Vault.
type ParseStats struct {
	SkippedMalformedRows  int64            `json:"skipped_malformed_rows"`
	InvalidValues         map[string]int64 `json:"skipped_invalid_value"`
	NonPositiveChance     map[string]int64 `json:"non_positive_chance_entries"`
	NonCreaturePrefixRefs map[string]int64 `json:"non_creature_prefix_refs"`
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

// VerifyArtifactPin checks the compressed file sha256 against pin (default PinnedSHA256
// when pin == "") before any decoding.
func VerifyArtifactPin(path string, pin string) (string, error) {
	if pin == "" {
		pin = PinnedSHA256
	}
	got, err := FileSHA256(path)
	if err != nil {
		return "", err
	}
	if got != pin {
		return "", fmt.Errorf("artifact sha256 mismatch for %s: got %s want %s", filepath.Base(path), got, pin)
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

type lootDoc struct {
	Meta struct {
		Hash       string         `json:"hash"`
		Build      string         `json:"build"`
		Counts     map[string]int `json:"counts"`
		SourceList []sourceEntry  `json:"sourceList"`
	} `json:"meta"`
	Drop  map[string]json.RawMessage `json:"drop"`
	Odrop map[string]json.RawMessage `json:"odrop"`
	Idrop map[string]json.RawMessage `json:"idrop"`
	Qrw   map[string]json.RawMessage `json:"qrw"`
	Qg    map[string]json.RawMessage `json:"qg"`
	Qe    map[string]json.RawMessage `json:"qe"`
}

func (doc *lootDoc) table(tbl string) map[string]json.RawMessage {
	switch tbl {
	case "drop":
		return doc.Drop
	case "odrop":
		return doc.Odrop
	case "idrop":
		return doc.Idrop
	case "qrw":
		return doc.Qrw
	case "qg":
		return doc.Qg
	case "qe":
		return doc.Qe
	}
	return nil
}

var lootTables = []string{"drop", "odrop", "idrop", "qrw", "qg", "qe"}

func expectedRowCounts() map[string]int {
	return map[string]int{
		"drop": ExpectedDropRows, "odrop": ExpectedOdropRows, "idrop": ExpectedIdropRows,
		"qrw": ExpectedQrwRows, "qg": ExpectedQgRows, "qe": ExpectedQeRows,
	}
}

func decodeLootDoc(data []byte, enforcePinnedCounts bool) (*lootDoc, error) {
	var doc lootDoc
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
	for _, tbl := range lootTables {
		m := doc.table(tbl)
		if m == nil {
			return nil, fmt.Errorf("missing source table %q", tbl)
		}
		if doc.Meta.Counts[tbl] != len(m) {
			return nil, fmt.Errorf("meta.counts[%s]=%d != len(%s)=%d", tbl, doc.Meta.Counts[tbl], tbl, len(m))
		}
	}
	if enforcePinnedCounts {
		want := expectedRowCounts()
		for _, tbl := range lootTables {
			if len(doc.table(tbl)) != want[tbl] {
				return nil, fmt.Errorf("table size %s=%d, want %d", tbl, len(doc.table(tbl)), want[tbl])
			}
		}
	}
	return &doc, nil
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

func buildVaultFromDoc(doc *lootDoc) ([]EncodedRecord, ParseStats, error) {
	stats := ParseStats{
		InvalidValues:         map[string]int64{},
		NonPositiveChance:     map[string]int64{},
		NonCreaturePrefixRefs: map[string]int64{},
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

	// Full raw nested arrays are preserved verbatim in Vault for all three loot tables.
	for _, spec := range []struct{ tbl, rk string }{
		{"drop", RecordKindDrop}, {"odrop", RecordKindOdrop}, {"idrop", RecordKindIdrop},
	} {
		for _, k := range sortedKeys(doc.table(spec.tbl)) {
			id, ok := canonicalPositiveKey(k)
			if !ok {
				stats.SkippedMalformedRows++
				continue
			}
			tup, ok := decodeTuple(doc.table(spec.tbl)[k])
			if !ok {
				stats.SkippedMalformedRows++
				continue
			}
			for _, e := range tup {
				pair, okP := e.([]any)
				if !okP || len(pair) < 2 {
					stats.InvalidValues[spec.tbl+".pair"]++
					continue
				}
				_, okSrc := intStrict(pair[0])
				ch, okCh := intStrict(pair[1])
				if !okSrc || !okCh {
					stats.InvalidValues[spec.tbl+".pair"]++
					continue
				}
				if ch <= 0 {
					stats.NonPositiveChance[spec.tbl]++
				}
			}
			if err := add(spec.rk, k, map[string]any{"item_id": id, "drops": tup}); err != nil {
				return nil, stats, err
			}
		}
	}

	// qrw: [money_copper, xp, choices_list_or_null, fixed_items_list_or_null]
	for _, k := range sortedKeys(doc.Qrw) {
		id, ok := canonicalPositiveKey(k)
		if !ok {
			stats.SkippedMalformedRows++
			continue
		}
		tup, ok := decodeTuple(doc.Qrw[k])
		if !ok || len(tup) != 4 {
			stats.SkippedMalformedRows++
			continue
		}
		p := map[string]any{"quest_id": id, "choices": tup[2], "fixed": tup[3]}
		if v, okV := nonNegInt(tup[0]); okV {
			p["money"] = v
		} else {
			stats.InvalidValues["qrw.money"]++
		}
		if v, okV := nonNegInt(tup[1]); okV {
			p["xp"] = v
		} else {
			stats.InvalidValues["qrw.xp"]++
		}
		if tup[2] != nil {
			if _, okA := tup[2].([]any); !okA {
				stats.InvalidValues["qrw.choices"]++
			}
		}
		if tup[3] != nil {
			if _, okA := tup[3].([]any); !okA {
				stats.InvalidValues["qrw.fixed"]++
			}
		}
		if err := add(RecordKindQrw, k, p); err != nil {
			return nil, stats, err
		}
	}

	// qg / qe: verbatim string refs ("c..." creature, "o..." object).
	for _, spec := range []struct{ tbl, rk, field string }{
		{"qg", RecordKindQg, "givers"}, {"qe", RecordKindQe, "finishers"},
	} {
		for _, k := range sortedKeys(doc.table(spec.tbl)) {
			id, ok := canonicalPositiveKey(k)
			if !ok {
				stats.SkippedMalformedRows++
				continue
			}
			tup, ok := decodeTuple(doc.table(spec.tbl)[k])
			if !ok {
				stats.SkippedMalformedRows++
				continue
			}
			for _, rv := range tup {
				s, okS := rv.(string)
				if !okS {
					stats.InvalidValues[spec.tbl+".ref"]++
					continue
				}
				if _, okC := creatureNPCID(s); !okC {
					prefix := "other"
					j := 0
					for j < len(s) && ((s[j] >= 'a' && s[j] <= 'z') || (s[j] >= 'A' && s[j] <= 'Z')) {
						j++
					}
					if j > 0 {
						prefix = s[:j]
					}
					stats.NonCreaturePrefixRefs[spec.tbl+"."+prefix]++
				}
			}
			if err := add(spec.rk, k, map[string]any{"quest_id": id, spec.field: tup}); err != nil {
				return nil, stats, err
			}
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
	return LoadVaultWithPin(path, PinnedSHA256, true)
}

// LoadVaultWithPin is LoadVault with an explicit sha256 pin and optional pinned-row-count
// gate (used by hermetic fixture tests with small synthetic tables).
func LoadVaultWithPin(path string, pin string, enforcePinnedCounts bool) ([]EncodedRecord, ParseStats, string, error) {
	sha, err := VerifyArtifactPin(path, pin)
	if err != nil {
		return nil, ParseStats{}, "", err
	}
	data, err := readGzipJSON(path)
	if err != nil {
		return nil, ParseStats{}, sha, err
	}
	doc, err := decodeLootDoc(data, enforcePinnedCounts)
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

// PrepareLicenseEvidence returns attribution + component-license evidence rows
// mirroring pgforeverdbcore plus verbatim Drop Tables attribution from LICENSE-DATA.txt.
// Fails closed on a sha256 mismatch (pin "" defaults to PinnedSHA256).
func PrepareLicenseEvidence(path string, pin string, enforcePinnedCounts bool) ([]LicenseEvidence, error) {
	sha, err := VerifyArtifactPin(path, pin)
	if err != nil {
		return nil, err
	}
	data, err := readGzipJSON(path)
	if err != nil {
		return nil, err
	}
	doc, err := decodeLootDoc(data, enforcePinnedCounts)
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
			SourceFilePath: ap, ArtifactSHA256: sha, RepoURL: RepoURL,
			GitCommit: SourceCommit, BuildPin: ClientBuild, Excerpt: AttributionText, FullText: "",
		},
		{
			OriginKey: OriginKey, ArtifactKind: "license", ArtifactLabel: "meta.sourceList component licences",
			SourceFilePath: ap, ArtifactSHA256: SHA256Hex(excerptBytes), RepoURL: RepoURL,
			GitCommit: SourceCommit, BuildPin: ClientBuild, Excerpt: string(excerptBytes), FullText: string(excerptBytes),
		},
		{
			OriginKey: OriginKey, ArtifactKind: "license", ArtifactLabel: "Drop Tables component attribution (LICENSE-DATA.txt)",
			SourceFilePath: ap, ArtifactSHA256: SHA256Hex([]byte(DropTablesAttribution)), RepoURL: "https://github.com/valcheffnet/DropTables",
			GitCommit: SourceCommit, BuildPin: ClientBuild, Excerpt: DropTablesAttribution, FullText: DropTablesAttribution + "\nLicence: CC BY-SA 4.0 (includes Blackthornes Farmer MIT, EG Link CC BY 4.0, Everloot CC BY-SA 4.0)",
		},
	}, nil
}
