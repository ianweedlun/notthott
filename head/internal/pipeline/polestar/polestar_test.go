package polestar

import (
	"os"
	"testing"
)

func TestLoadPinnedPolestar(t *testing.T) {
	if _, err := os.Stat(DefaultPackageDir); err != nil {
		t.Skipf("pinned polestar dir not present: %v", err)
	}
	d, rep, err := Load(Options{RetrievedAt: "2026-12-25T00:00:00Z"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !rep.IndexCountsMatch {
		t.Fatalf("index counts mismatch: %+v", rep.Counts)
	}
	if len(d.Quests) != 6065 || len(d.NPCs) != 15310 || len(d.Objects) != 10917 || len(d.Items) != 26039 {
		t.Fatalf("unexpected counts: %+v", rep.Counts)
	}
}
