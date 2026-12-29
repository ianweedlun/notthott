package foreverdb

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// syntheticForeverJSON builds a tiny synthetic forever.json.gz carrying every
// declared baseSubsetTables table with exactly one row each. Values are
// synthetic (never real addon/Blizzard/world-layer data).
func writeSyntheticForeverJSON(t *testing.T) string {
	t.Helper()
	raw := map[string]any{
		"meta": map[string]any{
			"hash":  "testhash",
			"build": "2026-12-22",
		},
		"kovrep": map[string]any{
			"999": map[string]any{"excluded": true},
		},
	}
	for i, tbl := range baseSubsetTables {
		raw[tbl] = map[string]any{
			"100001": map[string]any{"synthetic_row": i},
		}
	}
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if err := json.NewEncoder(gz).Encode(raw); err != nil {
		t.Fatalf("encode synthetic fixture: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("close synthetic fixture: %v", err)
	}
	path := filepath.Join(t.TempDir(), "forever.json.gz")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write synthetic fixture: %v", err)
	}
	return path
}

func TestLoadAccountsForEveryDeclaredTable(t *testing.T) {
	src := writeSyntheticForeverJSON(t)
	d, rep, err := Load(Options{
		SrcPath:          src,
		ExpectedSHA256:   "skip",
		ExpectedDataHash: "testhash",
		ExpectedBuild:    "2026-12-22",
		RetrievedAt:      "2026-12-29T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if len(baseSubsetTables) != 34 {
		t.Fatalf("baseSubsetTables = %d, want 34", len(baseSubsetTables))
	}
	if len(rep.ImportedTables) != 34 {
		t.Fatalf("imported tables = %d, want 34", len(rep.ImportedTables))
	}
	wantUnmapped := []string{
		"prank", "ptrn", "recipe", "skt", "sla", "smake", "rmade", "gnode",
		"ftime", "ftimeEst", "tcost", "explore", "repitem", "repkill", "repnpc",
		"repquest",
	}
	sort.Strings(wantUnmapped)

	// Union of emitted and unmapped must account for every declared table,
	// disjointly.
	seen := map[string]int{}
	for _, name := range rep.EmittedTables {
		seen[name]++
	}
	for _, name := range rep.UnmappedTables {
		seen[name]++
	}
	if len(rep.EmittedTables)+len(rep.UnmappedTables) != 34 {
		t.Fatalf("emitted(%d)+unmapped(%d) != 34", len(rep.EmittedTables), len(rep.UnmappedTables))
	}
	for _, tbl := range baseSubsetTables {
		if seen[tbl] != 1 {
			t.Errorf("table %q accounted %d times, want exactly 1", tbl, seen[tbl])
		}
	}
	if len(seen) != 34 {
		t.Errorf("union covers %d tables, want 34", len(seen))
	}

	// The 16 unmapped tables must appear explicitly, not be silently dropped.
	if len(rep.UnmappedTables) != 16 {
		t.Fatalf("unmapped tables = %d (%v), want 16", len(rep.UnmappedTables), rep.UnmappedTables)
	}
	for i, name := range wantUnmapped {
		if rep.UnmappedTables[i] != name {
			t.Errorf("unmapped[%d] = %q, want %q", i, rep.UnmappedTables[i], name)
		}
		if rep.UnmappedRowCounts[name] != 1 {
			t.Errorf("unmapped row count[%q] = %d, want 1", name, rep.UnmappedRowCounts[name])
		}
		if !strings.Contains(rep.Warning, name) {
			t.Errorf("warning does not name unmapped table %q: %s", name, rep.Warning)
		}
	}
	if rep.EmittedTableCount != 18 || rep.UnmappedTableCount != 16 {
		t.Errorf("counts = %d emitted / %d unmapped, want 18/16",
			rep.EmittedTableCount, rep.UnmappedTableCount)
	}
	if rep.UnmappedRowsSkipped != 16 {
		t.Errorf("unmapped rows skipped = %d, want 16", rep.UnmappedRowsSkipped)
	}
	if !strings.Contains(rep.Warning, "NOT emitted") {
		t.Errorf("warning must state rows were NOT emitted: %q", rep.Warning)
	}

	// Statement emission stays exactly the 18 mapped tables (1 row each).
	stmts, acct, err := d.ToStatementsWithReport()
	if err != nil {
		t.Fatalf("ToStatementsWithReport: %v", err)
	}
	if len(stmts) != 18 {
		t.Errorf("statements = %d, want 18", len(stmts))
	}
	if acct.EmittedTableCount != 18 || acct.UnmappedTableCount != 16 ||
		acct.UnmappedRowsSkipped != 16 || acct.Warning != rep.Warning {
		t.Errorf("ToStatementsWithReport accounting mismatch: %+v", acct)
	}

	// Also verify the legacy ToStatements wrapper keeps the same statement set.
	legacy, err := d.ToStatements()
	if err != nil {
		t.Fatalf("ToStatements: %v", err)
	}
	if len(legacy) != len(stmts) {
		t.Errorf("ToStatements = %d statements, want %d", len(legacy), len(stmts))
	}
}

func TestLayerKeyUnchangedAndAttributionNamesSource(t *testing.T) {
	if Layer != "annot:foreverdb-addon" {
		t.Fatalf("Layer = %q, want legacy key annot:foreverdb-addon", Layer)
	}
	if !strings.Contains(SourceAttribution, "foreverfraddons/forever-db") {
		t.Errorf("SourceAttribution %q must name foreverfraddons/forever-db", SourceAttribution)
	}
	if SourceAttribution != "Data from foreverfraddons/forever-db (GPL-3.0; CC BY-SA 4.0 parts)" {
		t.Errorf("SourceAttribution = %q", SourceAttribution)
	}
	if strings.Contains(strings.ToLower(SourceAttribution), "foreverdb.net") {
		t.Errorf("SourceAttribution must not credit ForeverDB.net: %q", SourceAttribution)
	}
	if SourceCommit != "c739c0abd6a98f0e31c386e0c980b3390ca6abd8" {
		t.Errorf("SourceCommit pin changed: %q", SourceCommit)
	}
	if ReleaseTag != "v2026.12.22.302" {
		t.Errorf("ReleaseTag pin changed: %q", ReleaseTag)
	}
	if TargetBuild != "1.60.1.71542" {
		t.Errorf("TargetBuild pin changed: %q", TargetBuild)
	}
}
