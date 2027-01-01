package pgoraclecheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportJSONShape(t *testing.T) {
	c := newCheck("demo", SeverityError, "x > 0")
	c.OffendingCount = 2
	c.TotalChecked = 10
	c.QueryTimeMS = 1.25
	c.addSample(map[string]any{"id": "a", "v": float64(3)})
	c.finish()
	rep := Report{
		SchemaVersion: 1,
		Mode:          "strict",
		Strict:        true,
		Database:      "scratch",
		Checks:        []CheckResult{c},
		Predicates:    map[string]string{"demo": "x > 0"},
	}
	b, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal map: %v", err)
	}
	for _, k := range []string{"checks", "mode", "strict", "summary", "predicates"} {
		if _, ok := m[k]; !ok {
			t.Errorf("report missing top-level key %q", k)
		}
	}
	cm := m["checks"].([]any)[0].(map[string]any)
	for _, k := range []string{"id", "severity", "query_time_ms", "offending_count", "total_checked", "status", "samples"} {
		if _, ok := cm[k]; !ok {
			t.Errorf("check missing key %q", k)
		}
	}
	if cm["status"] != "DEFECT" {
		t.Errorf("status = %v, want DEFECT", cm["status"])
	}
}

func TestExitCodeModes(t *testing.T) {
	mk := func(sev, st string) CheckResult { return CheckResult{ID: sev + st, Severity: sev, Status: st} }
	cases := []struct {
		name   string
		checks []CheckResult
		base   int
		strict int
	}{
		{"all pass", []CheckResult{mk(SeverityError, StatusPass), mk(SeverityWarn, StatusPass)}, 0, 0},
		{"error rule DEFECT fails strict only", []CheckResult{mk(SeverityError, StatusPass), mk(SeverityError, StatusDefect)}, 0, 1},
		{"warn rule WARN never fails strict", []CheckResult{mk(SeverityWarn, StatusWarn)}, 0, 0},
		{"ERROR on warn rule fails BOTH", []CheckResult{mk(SeverityWarn, StatusError)}, 1, 1},
		{"ERROR on error rule fails BOTH", []CheckResult{mk(SeverityError, StatusError), mk(SeverityError, StatusPass)}, 1, 1},
		{"SKIP on error rule fails strict only", []CheckResult{mk(SeverityError, StatusSkip)}, 0, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExitCode(tc.checks, false); got != tc.base {
				t.Errorf("baseline ExitCode = %d, want %d", got, tc.base)
			}
			if got := ExitCode(tc.checks, true); got != tc.strict {
				t.Errorf("strict ExitCode = %d, want %d", got, tc.strict)
			}
		})
	}
}

func TestSampleTruncationPreservesOffendingCount(t *testing.T) {
	c := newCheck("trunc", SeverityError, "true")
	for i := 0; i < 25; i++ {
		c.OffendingCount++
		c.addSample(map[string]any{"i": i})
	}
	c.finish()
	if len(c.Samples) != MaxSamples {
		t.Fatalf("samples len = %d, want %d", len(c.Samples), MaxSamples)
	}
	if c.OffendingCount != 25 {
		t.Fatalf("offending_count = %d, want 25", c.OffendingCount)
	}
	if c.Status != StatusDefect {
		t.Fatalf("status = %s, want DEFECT", c.Status)
	}
}

func TestResolvePinAndSkipSemantics(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing-pin")
	pin, src, err := ResolvePin("", missing)
	if err != nil || pin != "" || src != "" {
		t.Fatalf("missing pin file: got (%q, %q, %v), want empty pin no error", pin, src, err)
	}
	// A SKIP on the required error-severity pin check exits 0 in baseline and 1 in strict.
	c := newCheck("reprohash_pin", SeverityError, predReproHash)
	c.Status = StatusSkip
	c.finish()
	if c.Status != StatusSkip {
		t.Fatalf("finish() overwrote SKIP to %s", c.Status)
	}
	if ExitCode([]CheckResult{c}, false) != 0 || ExitCode([]CheckResult{c}, true) != 1 {
		t.Fatalf("SKIP exit codes wrong: baseline=%d strict=%d", ExitCode([]CheckResult{c}, false), ExitCode([]CheckResult{c}, true))
	}

	const good = "1ebb912efe4db3f65935ef1259280dcbf85e8767ab89314d60ff7c9c91a07341"
	pf := filepath.Join(dir, "canon-reprohash")
	if err := os.WriteFile(pf, []byte("  "+strings.ToUpper(good)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	pin, src, err = ResolvePin("", pf)
	if err != nil || pin != good || src != "file" {
		t.Fatalf("pin file: got (%q, %q, %v)", pin, src, err)
	}
	pin, src, err = ResolvePin(good, pf)
	if err != nil || pin != good || src != "flag" {
		t.Fatalf("flag override: got (%q, %q, %v)", pin, src, err)
	}
	if _, _, err := ResolvePin("not-hex", pf); err == nil {
		t.Fatal("expected error for malformed --expect-reprohash")
	}
}
