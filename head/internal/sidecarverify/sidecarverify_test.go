package sidecarverify

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExitCodeForReportCleanAndViolations(t *testing.T) {
	clean := Report{
		TablesChecked:    []string{"pg_spell_class_options", "pg_spell_level", "pg_item_sparse_faction", "pg_spell_rank_base", "pg_spell_rank_effect"},
		TotalSidecarRows: 10,
		PerTable: []TableReport{
			{Table: "pg_item_sparse_faction", OriginKey: OriginItemSparseFaction, VaultRecordKind: KindItemSparseFaction, SidecarCount: 10, VaultRecordCount: 10},
		},
	}
	if clean.HasViolations() {
		t.Fatalf("clean report HasViolations() = true")
	}
	if clean.OK() != true {
		t.Fatalf("clean report OK() = false")
	}
	if got := ExitCodeForReport(clean); got != 0 {
		t.Fatalf("clean ExitCodeForReport = %d, want 0", got)
	}

	mutators := map[string]func(*Report){
		"missing_snapshot":  func(r *Report) { r.SidecarMissingSnapshotRefs = 1 },
		"origin_mismatch":   func(r *Report) { r.SidecarOriginKeyMismatches = 1 },
		"unregistered":      func(r *Report) { r.SidecarUnregisteredOrigins = 1 },
		"vault_bad_sha256":  func(r *Report) { r.VaultBadSHA256 = 1 },
		"payload_mismatch":  func(r *Report) { r.PayloadValueMismatches = 1 },
		"key_mismatch":      func(r *Report) { r.KeyMismatchCount = 1 },
		"per_table_count":   func(r *Report) { r.PerTable[0].VaultRecordCount = 9 },
		"per_table_xor":     func(r *Report) { r.PerTable[0].SidecarPKSetXORCount = 1 },
		"per_table_payload": func(r *Report) { r.PerTable[0].PayloadValueMismatches = 1 },
		"per_table_missing": func(r *Report) { r.PerTable[0].SidecarMissingSnapshotRefs = 1 },
		"per_table_origin":  func(r *Report) { r.PerTable[0].SidecarOriginKeyMismatches = 1 },
		"per_table_unreg":   func(r *Report) { r.PerTable[0].SidecarUnregisteredOrigins = 1 },
		"per_table_key":     func(r *Report) { r.PerTable[0].KeyMismatchCount = 1 },
	}
	for name, mut := range mutators {
		r := clean
		// deep-copy PerTable slice header contents
		r.PerTable = append([]TableReport(nil), clean.PerTable...)
		mut(&r)
		if !r.HasViolations() {
			t.Fatalf("%s: HasViolations() = false, want true", name)
		}
		if got := ExitCodeForReport(r); got == 0 {
			t.Fatalf("%s: ExitCodeForReport = 0, want non-zero", name)
		}
	}
}

func TestReportJSONTags(t *testing.T) {
	r := Report{
		TablesChecked:              []string{"pg_spell_class_options"},
		TotalSidecarRows:           3,
		SidecarMissingSnapshotRefs: 1,
		SidecarOriginKeyMismatches: 2,
		SidecarUnregisteredOrigins: 3,
		VaultBadSHA256:             4,
		PayloadValueMismatches:     5,
		KeyMismatchCount:           6,
		PerTable: []TableReport{{
			Table: "pg_item_sparse_faction", OriginKey: OriginItemSparseFaction, VaultRecordKind: KindItemSparseFaction,
			SidecarCount: 7, VaultRecordCount: 8, SidecarPKSetXORCount: 9, KeyMismatchCount: 9,
			OrphanInSidecarCount: 4, OrphanInVaultCount: 5, PayloadValueMismatches: 5,
			SidecarMissingSnapshotRefs: 1, SidecarOriginKeyMismatches: 2, SidecarUnregisteredOrigins: 3,
		}},
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	want := []string{"tables_checked", "total_sidecar_rows", "sidecar_missing_snapshot_refs", "sidecar_origin_key_mismatches", "sidecar_unregistered_origins", "per_table", "vault_bad_sha256", "payload_value_mismatches", "key_mismatch_count", "has_violations", "ok"}
	for _, k := range want {
		if _, ok := m[k]; !ok {
			t.Fatalf("report JSON missing %q in %s", k, b)
		}
	}
	if m["has_violations"] != true || m["ok"] != false {
		t.Fatalf("violating report JSON has_violations/ok = %v/%v, want true/false", m["has_violations"], m["ok"])
	}
	pt, ok := m["per_table"].([]any)
	if !ok || len(pt) != 1 {
		t.Fatalf("per_table = %v, want 1 entry", m["per_table"])
	}
	row, _ := pt[0].(map[string]any)
	for _, k := range []string{"table", "origin_key", "vault_record_kind", "sidecar_count", "vault_record_count", "sidecar_pk_set_xor_count", "key_mismatch_count", "orphan_in_sidecar_count", "orphan_in_vault_count", "payload_value_mismatches", "sidecar_missing_snapshot_refs", "sidecar_origin_key_mismatches", "sidecar_unregistered_origins"} {
		if _, ok := row[k]; !ok {
			t.Fatalf("per_table JSON missing %q in %s", k, b)
		}
	}

	cleanB, _ := json.Marshal(Report{TablesChecked: []string{}})
	var cm map[string]any
	_ = json.Unmarshal(cleanB, &cm)
	if cm["has_violations"] != false || cm["ok"] != true {
		t.Fatalf("clean report JSON has_violations/ok = %v/%v, want false/true", cm["has_violations"], cm["ok"])
	}
}

func TestCanonicalSHA256(t *testing.T) {
	// Canonical Go json.Marshal of {"b":2,"a":1} decoded into any is {"a":1,"b":2}.
	const want = "43258cff783fe7036d8a43033f830adfc60ec037382473548ac742b888292777"
	got, err := CanonicalSHA256([]byte(`{"b":2,"a":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("CanonicalSHA256 = %s, want %s", got, want)
	}
	altered, err := CanonicalSHA256([]byte(`{"a":1,"b":3}`))
	if err != nil {
		t.Fatal(err)
	}
	if altered == want {
		t.Fatalf("altered payload sha256 equals original %s", want)
	}
	if _, err := CanonicalSHA256([]byte(`{not json`)); err == nil {
		t.Fatalf("invalid JSON: want error, got nil")
	}
}

func TestNonTestGoFilesHaveNoForbiddenDBReference(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Clean(name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(strings.ToLower(string(b)), "sql"+"ite") {
			t.Fatalf("%s contains forbidden reference", name)
		}
	}
}

func TestSpecsCoverSevenEntriesAndFiveTables(t *testing.T) {
	if len(specs) != 7 {
		t.Fatalf("len(specs) = %d, want 7", len(specs))
	}
	seen := map[string]int{}
	for _, sp := range specs {
		seen[sp.table]++
		if sp.originKey == "" || sp.kind == "" || sp.keyExpr == "" {
			t.Fatalf("spec %+v missing fields", sp)
		}
	}
	for _, table := range []string{"pg_spell_class_options", "pg_spell_level", "pg_item_sparse_faction", "pg_spell_rank_base", "pg_spell_rank_effect"} {
		if seen[table] == 0 {
			t.Fatalf("no spec for %s", table)
		}
	}
	if seen["pg_spell_rank_base"] != 2 || seen["pg_spell_rank_effect"] != 2 {
		t.Fatalf("rank specs = base:%d effect:%d, want 2/2", seen["pg_spell_rank_base"], seen["pg_spell_rank_effect"])
	}
}
