package pgclientspellbase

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
	"strings"

	_ "modernc.org/sqlite"
)

// ExpectedCounts is the exact per-kind Vault row count for the pinned file.
var ExpectedCounts = map[string]int{
	"Spell":          33197,
	"SpellName":      33200,
	"SpellMisc":      33176,
	"SpellCastTimes": 73,
	"SpellRange":     61,
	"SpellDuration":  137,
	"SpellCooldowns": 4591,
}

// TotalRecords is the exact Vault row total for the pinned file.
const TotalRecords = 104435

// SourceRecord is one row destined for source_records.
type SourceRecord struct {
	RecordKind string
	RecordKey  string
	Payload    string
	SHA256     string
}

// FileSHA256 streams a file and returns its SHA-256 hex digest.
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

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

type kindQuery struct {
	kind string
	sql  string
}

var kindQueries = []kindQuery{
	{"Spell", `SELECT ID, NameSubtext_lang, Description_lang, AuraDescription_lang FROM Spell`},
	{"SpellName", `SELECT ID, Name_lang FROM SpellName`},
	{"SpellMisc", `SELECT ID, SpellID, DifficultyID, SpellIconFileDataID, CastingTimeIndex, DurationIndex, RangeIndex FROM SpellMisc`},
	{"SpellCastTimes", `SELECT ID, Base FROM SpellCastTimes`},
	{"SpellRange", `SELECT ID, RangeMin_0, RangeMax_0 FROM SpellRange`},
	{"SpellDuration", `SELECT ID, Duration FROM SpellDuration`},
	{"SpellCooldowns", `SELECT ID, SpellID, DifficultyID, RecoveryTime, StartRecoveryTime FROM SpellCooldowns`},
}

// ReadSQLite verifies the pinned file hash, then reads all Vault records.
// It fails closed on any hash, build, count, or uniqueness mismatch before
// any database write can occur (the caller has not connected yet).
func ReadSQLite(path string) ([]SourceRecord, map[string]int, string, error) {
	sum, err := FileSHA256(path)
	if err != nil {
		return nil, nil, "", fmt.Errorf("hash sqlite file: %w", err)
	}
	if sum != PinnedSQLiteSHA256 {
		return nil, nil, sum, fmt.Errorf("sqlite sha256 mismatch: got %s want %s", sum, PinnedSQLiteSHA256)
	}
	db, err := sql.Open("sqlite", path+"?mode=ro")
	if err != nil {
		return nil, nil, sum, fmt.Errorf("open sqlite: %w", err)
	}
	defer db.Close()

	// _meta build check when present.
	var build sql.NullString
	err = db.QueryRow(`SELECT value FROM _meta WHERE key = 'build_version'`).Scan(&build)
	if err == nil && build.Valid && build.String != TargetBuild {
		return nil, nil, sum, fmt.Errorf("sqlite build_version %q want %q", build.String, TargetBuild)
	}

	var records []SourceRecord
	counts := make(map[string]int)
	for _, kq := range kindQueries {
		rows, err := db.Query(kq.sql)
		if err != nil {
			return nil, nil, sum, fmt.Errorf("query %s: %w", kq.kind, err)
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return nil, nil, sum, err
		}
		seen := make(map[string]bool)
		for rows.Next() {
			raw := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range raw {
				ptrs[i] = &raw[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				rows.Close()
				return nil, nil, sum, fmt.Errorf("scan %s: %w", kq.kind, err)
			}
			payload := make(map[string]any, len(cols))
			var idVal any
			for i, c := range cols {
				v := normalizeValue(raw[i])
				payload[c] = v
				if c == "ID" {
					idVal = v
				}
			}
			id, ok := toInt64(idVal)
			if !ok {
				rows.Close()
				return nil, nil, sum, fmt.Errorf("%s: malformed ID %v", kq.kind, idVal)
			}
			key := strconv.FormatInt(id, 10)
			if seen[key] {
				rows.Close()
				return nil, nil, sum, fmt.Errorf("%s: duplicate record_key %s", kq.kind, key)
			}
			seen[key] = true
			b, err := json.Marshal(payload)
			if err != nil {
				rows.Close()
				return nil, nil, sum, err
			}
			ps := string(b)
			records = append(records, SourceRecord{
				RecordKind: kq.kind,
				RecordKey:  key,
				Payload:    ps,
				SHA256:     sha256Hex([]byte(ps)),
			})
			counts[kq.kind]++
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, nil, sum, err
		}
		rows.Close()
	}
	for kind, want := range ExpectedCounts {
		if counts[kind] != want {
			return nil, nil, sum, fmt.Errorf("record_kind %s count %d want %d", kind, counts[kind], want)
		}
	}
	if len(records) != TotalRecords {
		return nil, nil, sum, fmt.Errorf("total records %d want %d", len(records), TotalRecords)
	}
	sort.Slice(records, func(i, j int) bool {
		if records[i].RecordKind != records[j].RecordKind {
			return records[i].RecordKind < records[j].RecordKind
		}
		return records[i].RecordKey < records[j].RecordKey
	})
	return records, counts, sum, nil
}

func normalizeValue(v any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case int64:
		return t
	case float64:
		return t
	case string:
		return t
	case []byte:
		return string(t)
	default:
		return fmt.Sprintf("%v", t)
	}
}

func toInt64(v any) (int64, bool) {
	switch t := v.(type) {
	case int64:
		return t, true
	case int:
		return int64(t), true
	case float64:
		return int64(t), true
	case string:
		n, err := strconv.ParseInt(strings.TrimSpace(t), 10, 64)
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

// RecordsDigest hashes sorted record lines deterministically.
func RecordsDigest(records []SourceRecord) string {
	sorted := append([]SourceRecord(nil), records...)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].RecordKind != sorted[j].RecordKind {
			return sorted[i].RecordKind < sorted[j].RecordKind
		}
		return sorted[i].RecordKey < sorted[j].RecordKey
	})
	h := sha256.New()
	for _, r := range sorted {
		fmt.Fprintf(h, "%s|%s|%s\n", r.RecordKind, r.RecordKey, r.Payload)
	}
	return hex.EncodeToString(h.Sum(nil))
}
