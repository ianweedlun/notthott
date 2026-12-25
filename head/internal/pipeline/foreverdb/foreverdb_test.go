package foreverdb

import (
	"os"
	"testing"
)

func TestLoadPinnedForeverDB(t *testing.T) {
	if _, err := os.Stat(DefaultSrc); err != nil {
		t.Skipf("pinned foreverdb artifact not present: %v", err)
	}
	d, rep, err := Load(Options{RetrievedAt: "2026-12-25T00:00:00Z"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Logf("imported_tables=%d excluded=%v", len(rep.ImportedTables), rep.ExcludedTables)
	if len(d.Tables) == 0 {
		t.Fatal("expected non-empty tables")
	}
}
