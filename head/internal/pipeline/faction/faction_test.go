package faction

import (
	"os"
	"testing"

	"github.com/ianweedlun/notthott/head/internal/oracle2"
)

func TestBuildStatementsFaction(t *testing.T) {
	if _, err := os.Stat(DefaultClientDB); err != nil {
		t.Skipf("client db not present: %v", err)
	}
	questStmts := []oracle2.StatementInput{
		{
			GUID:      "quest:1001:reputation_rewards:1",
			Kind:      "quest",
			EntityID:  "1001",
			Property:  "reputation_rewards",
			ValueJSON: `"[{\"amount\":37.5,\"faction\":72}]"`,
		},
		{
			GUID:      "quest:1001:reputation_rewards:c1",
			Kind:      "quest",
			EntityID:  "1001",
			Property:  "reputation_rewards",
			ValueJSON: `"[{\"amount\":50,\"faction\":72}]"`,
		},
	}
	stmts, err := BuildStatements(Options{}, questStmts)
	if err != nil {
		t.Fatalf("BuildStatements: %v", err)
	}
	if len(stmts) == 0 {
		t.Fatal("expected non-zero faction statements")
	}

	var hasStormwindName, hasRepQuestCount, hasConflictCount bool
	for _, s := range stmts {
		if s.Kind != "faction" {
			t.Fatalf("unexpected kind %q", s.Kind)
		}
		if s.EntityID == "72" && s.Property == "name" && s.ValueJSON == `"Stormwind"` {
			hasStormwindName = true
		}
		if s.EntityID == "72" && s.Property == "rep_quest_count" && s.ValueJSON == "1" && s.Layer == "world:questie" {
			hasRepQuestCount = true
		}
		if s.EntityID == "72" && s.Property == "conflict_quest_count" && s.ValueJSON == "1" && s.Layer == "derived" {
			hasConflictCount = true
		}
	}
	if !hasStormwindName || !hasRepQuestCount || !hasConflictCount {
		t.Fatalf("Stormwind (72) missing expected statements: name=%v rep=%v conflict=%v",
			hasStormwindName, hasRepQuestCount, hasConflictCount)
	}
}
