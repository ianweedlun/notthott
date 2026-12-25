package eglink

import (
	"os"
	"testing"
)

func TestLoadPinnedEGLink(t *testing.T) {
	if _, err := os.Stat(DefaultSrcDir); err != nil {
		t.Skipf("pinned eglink dir not present: %v", err)
	}
	d, rep, err := Load(Options{RetrievedAt: "2026-12-25T00:00:00Z"})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if rep.DatasetsPresent != 27 || len(d.Quests) != 5378 {
		t.Fatalf("unexpected eglink report: %+v", rep)
	}
}
