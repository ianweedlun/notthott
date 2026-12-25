package questie

import (
	"os"
	"testing"
)

func TestLoadPinnedQuestie(t *testing.T) {
	dir := "/home/ian/notthott-data/questiedb-clean-5a68449a377a"
	if _, err := os.Stat(dir); err != nil {
		t.Skipf("pinned questie dir not present: %v", err)
	}
	d, rep, err := Load(Options{
		SourceDir:    dir,
		SourceCommit: "5a68449a377a0000000000000000000000000000",
		RetrievedAt:  "2026-12-25T00:00:00Z",
	})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	t.Logf("counts=%v corrections=%d", rep.Counts, rep.CorrectionsApplied)
	if len(d.Quests) != 4244 || len(d.NPCs) != 10119 || len(d.Objects) != 6645 || len(d.Items) != 14889 {
		t.Fatalf("unexpected counts: %+v", rep.Counts)
	}
	stmts, err := d.ToStatements()
	if err != nil {
		t.Fatalf("ToStatements: %v", err)
	}
	if len(stmts) == 0 {
		t.Fatal("expected non-empty statements")
	}
}
