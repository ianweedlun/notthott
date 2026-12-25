package vendor

import (
	"os"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/pipeline/eglink"
)

func TestLoadPinnedVendors(t *testing.T) {
	if _, err := os.Stat(eglink.DefaultSrcDir); err != nil {
		t.Skipf("pinned eglink dir not present: %v", err)
	}
	rows, err := Load("", nil)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(rows) != 68 {
		t.Fatalf("expected 68 vendors, got %d", len(rows))
	}

	totalStock := 0
	sold2320 := 0
	for _, r := range rows {
		totalStock += len(r.Stock)
		for _, s := range r.Stock {
			if s.ItemID == 2320 {
				sold2320++
			}
		}
	}
	if totalStock != 1062 {
		t.Fatalf("expected 1062 stock entries, got %d", totalStock)
	}
	if sold2320 != 6 {
		t.Fatalf("expected 6 vendors selling item 2320, got %d", sold2320)
	}

	stmts, err := ToStatements(rows, "1.60.1.71619")
	if err != nil {
		t.Fatalf("ToStatements: %v", err)
	}
	if len(stmts) == 0 {
		t.Fatal("expected non-empty statements")
	}
}
