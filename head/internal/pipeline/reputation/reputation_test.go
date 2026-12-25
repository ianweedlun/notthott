package reputation

import (
	"os"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestBuildStatementsReputation(t *testing.T) {
	if _, err := os.Stat(DefaultClientDB); err != nil {
		t.Skipf("client db not present: %v", err)
	}
	questStmts := []oracle2.StatementInput{
		{
			GUID:      "quest:1001:title:1",
			Kind:      "quest",
			EntityID:  "1001",
			Property:  "title",
			ValueJSON: `"Test Quest"`,
		},
		{
			GUID:      "quest:1001:reputation_rewards:1",
			Kind:      "quest",
			EntityID:  "1001",
			Property:  "reputation_rewards",
			ValueJSON: `"[{\"amount\":37.5,\"faction\":72}]"`,
		},
	}
	stmts, err := BuildStatements(Options{}, questStmts)
	if err != nil {
		t.Fatalf("BuildStatements: %v", err)
	}
	if len(stmts) == 0 {
		t.Fatal("expected non-zero reputation statements")
	}

	var hasName, hasRepQuests bool
	for _, s := range stmts {
		if s.Kind != "reputation" {
			t.Fatalf("unexpected kind %q", s.Kind)
		}
		if s.EntityID == "72" && s.Property == "name" && s.ValueJSON == `"Stormwind"` {
			hasName = true
		}
		if s.EntityID == "72" && s.Property == "rep_quests" && s.Layer == "world:questie" {
			hasRepQuests = true
		}
	}
	if !hasName || !hasRepQuests {
		t.Fatalf("reputation 72 missing expected statements: name=%v rep_quests=%v", hasName, hasRepQuests)
	}
}
