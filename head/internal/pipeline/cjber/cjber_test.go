package cjber

import (
	"os"
	"testing"
)

func TestLoadPinnedCJBEr(t *testing.T) {
	if _, err := os.Stat(DefaultSrcDir); err != nil {
		t.Skipf("pinned cjber dir not present: %v", err)
	}
	d, rep, err := Load(Options{RetrievedAt: "2026-12-25T00:00:00Z"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Logf("counts=%v", rep.Counts)
	if len(d.ZoneLevels) != 42 {
		t.Fatalf("expected 42 zone_levels, got %d", len(d.ZoneLevels))
	}
	stmts, err := d.ToStatements()
	if err != nil {
		t.Fatalf("ToStatements: %v", err)
	}
	if len(stmts) != 42 {
		t.Fatalf("expected 42 statements, got %d", len(stmts))
	}
}
