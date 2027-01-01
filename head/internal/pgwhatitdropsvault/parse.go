// Package pgwhatitdropsvault backfills Vault source_records for the
// whatitdrops-drop-tables and whatitdrops-early snapshots.
//
// sourcedbload inserted the 4,606 whatitdrops_npc_drops raw records only
// for the whatitdrops-cmangos snapshot; the other two snapshots built from
// the same five Lua files never received them. This package reproduces
// sourcedbload's raw-record parsing exactly (pure, in-memory) and appends
// those rows for the two target snapshots only. It never writes Ledger or
// canonical tables.
package pgwhatitdropsvault

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// ProdDBName is the production database guarded by the CLI interlock.
const ProdDBName = "oracle_v3_gqfill_f882c777"

// Origins whose snapshots share the same source pin.
const (
	OriginDropTables = "whatitdrops-drop-tables"
	OriginEarly      = "whatitdrops-early"
	OriginCMaNGOS    = "whatitdrops-cmangos"
)

// TargetOrigins are the only snapshots this package writes to.
var TargetOrigins = []string{OriginDropTables, OriginEarly}

// AllOrigins are the three snapshots validated to share one pin.
var AllOrigins = []string{OriginDropTables, OriginEarly, OriginCMaNGOS}

// ErrSourcePinMismatch is returned when DB snapshot pins disagree with the
// source files / repo head, or with each other.
var ErrSourcePinMismatch = errors.New("source pin mismatch")

// ErrConflict is returned when a pre-existing source_records row differs
// from the row this package would insert.
var ErrConflict = errors.New("existing source_records row conflicts with backfill")

var relFiles = []string{
	"WhatItDrops_EasternKingdoms/WhatItDrops_EasternKingdoms_Vanilla.lua",
	"WhatItDrops_Instances/WhatItDrops_Instances_Vanilla.lua",
	"WhatItDrops_Kalimdor/WhatItDrops_Kalimdor_Vanilla.lua",
	"WhatItDrops_Misc/WhatItDrops_Misc_Vanilla.lua",
	"WhatItDrops_Outland/WhatItDrops_Outland_Vanilla.lua",
}

// RelFiles returns the exact five relative Lua paths in canonical order.
func RelFiles() []string {
	out := make([]string, len(relFiles))
	copy(out, relFiles)
	return out
}

// FilesOrder is an alias for RelFiles.
func FilesOrder() []string { return RelFiles() }

// JoinedFilePath is the source_snapshots.file_path value for these files.
func JoinedFilePath() string { return strings.Join(relFiles, ",") }

// RawRecord mirrors sourcedbload's rawRecord for whatitdrops_npc_drops.
type RawRecord struct {
	Kind    string
	Key     string
	Payload map[string]any
}

var (
	reWIDD = regexp.MustCompile(`^d\[(\d+)\]=\{(.*)\}\s*$`)
	reWIDM = regexp.MustCompile(`^m\[(\d+)\]=(\d+)\s*$`)
)

func parseFloatList(s string) ([]float64, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	out := make([]float64, 0, len(parts))
	for _, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// ParseRawDropRecords reproduces the d[]/m[] raw-record scan of
// cmd/sourcedbload/parse.go exactly, in memory. Per file it collects the
// measured map and d[] entries in file order, then emits one record per
// dentry. e[] lines never create records.
func ParseRawDropRecords(files map[string][]byte) ([]RawRecord, error) {
	var out []RawRecord
	for _, rel := range relFiles {
		content := files[rel]
		measured := map[int64]int64{}
		type dentry struct {
			npc  int64
			vals []float64
		}
		var dents []dentry
		sc := bufio.NewScanner(bytes.NewReader(content))
		sc.Buffer(make([]byte, 0, 1<<20), 1<<22)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "d[") {
				m := reWIDD.FindStringSubmatch(line)
				if m == nil {
					continue
				}
				npc, _ := strconv.ParseInt(m[1], 10, 64)
				vals, err := parseFloatList(m[2])
				if err != nil {
					continue
				}
				dents = append(dents, dentry{npc, vals})
			} else if strings.HasPrefix(line, "m[") {
				if m := reWIDM.FindStringSubmatch(line); m != nil {
					npc, _ := strconv.ParseInt(m[1], 10, 64)
					n, _ := strconv.ParseInt(m[2], 10, 64)
					measured[npc] = n
				}
			}
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
		for _, de := range dents {
			out = append(out, RawRecord{
				Kind: "whatitdrops_npc_drops",
				Key:  fmt.Sprintf("%d:%s", de.npc, rel),
				Payload: map[string]any{
					"npc_id": de.npc, "file": rel, "values": de.vals,
					"measured_corpses": measured[de.npc],
				},
			})
		}
	}
	return out, nil
}

// ComputeFileDigest is sourcedbload's fileDigest: SHA-256 hex of the
// concatenation of the five files' raw bytes in canonical order.
func ComputeFileDigest(files map[string][]byte) string {
	h := sha256.New()
	for _, rel := range relFiles {
		h.Write(files[rel])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// EncodeRecordPayload returns (jsonString, sha256Hex) exactly as
// sourcedbload computes them: json.Marshal of the payload map, then
// lowercase hex SHA-256 of that string.
func EncodeRecordPayload(payload map[string]any) (string, string) {
	b, _ := json.Marshal(payload)
	s := string(b)
	sum := sha256.Sum256([]byte(s))
	return s, hex.EncodeToString(sum[:])
}

// LoadRepoFiles reads the five files commit-pure via
// `git -C <repo> show <HEAD>:<rel>`, returning the bytes keyed by relative
// path plus the trimmed rev-parse HEAD. Working-tree dirt cannot leak in.
func LoadRepoFiles(repoDir string) (map[string][]byte, string, error) {
	out, err := exec.Command("git", "-C", repoDir, "rev-parse", "HEAD").Output()
	if err != nil {
		return nil, "", fmt.Errorf("git rev-parse HEAD in %s: %w", repoDir, err)
	}
	head := strings.TrimSpace(string(out))
	if head == "" {
		return nil, "", fmt.Errorf("git rev-parse HEAD in %s: empty output", repoDir)
	}
	files := make(map[string][]byte, len(relFiles))
	for _, rel := range relFiles {
		b, err := exec.Command("git", "-C", repoDir, "show", head+":"+rel).Output()
		if err != nil {
			return nil, "", fmt.Errorf("git show %s:%s: %w", head, rel, err)
		}
		files[rel] = b
	}
	return files, head, nil
}
